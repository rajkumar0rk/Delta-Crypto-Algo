package marketdata

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestSubscriptionSetValidationAndIdempotency(t *testing.T) {
	set := NewSubscriptionSet(2)
	if set == nil {
		t.Fatal("positive capacity should construct a set")
	}
	for _, topic := range []Subscription{{}, {Channel: "ticker"}, {Symbol: "BTCUSD"}} {
		if err := set.Add(topic); !errors.Is(err, ErrInvalidSubscription) {
			t.Fatalf("expected invalid topic error, got %v", err)
		}
	}
	topic := Subscription{Channel: " ticker ", Symbol: " BTCUSD "}
	if err := set.Add(topic); err != nil {
		t.Fatal(err)
	}
	if err := set.Add(Subscription{Channel: "ticker", Symbol: "BTCUSD"}); err != nil {
		t.Fatalf("duplicate should be idempotent: %v", err)
	}
	if set.Len() != 1 {
		t.Fatalf("duplicate consumed capacity: %d", set.Len())
	}
	if err := set.Add(Subscription{Channel: "orderbook", Symbol: "BTCUSD"}); err != nil {
		t.Fatal(err)
	}
	if err := set.Add(Subscription{Channel: "trades", Symbol: "ETHUSD"}); !errors.Is(err, ErrSubscriptionLimit) {
		t.Fatalf("expected bounded admission, got %v", err)
	}
}

func TestSubscriptionSetSnapshotIsSortedAndDetached(t *testing.T) {
	set := NewSubscriptionSet(4)
	for _, topic := range []Subscription{
		{Channel: "trades", Symbol: "ETHUSD"},
		{Channel: "ticker", Symbol: "BTCUSD"},
		{Channel: "ticker", Symbol: "ADAUSD"},
	} {
		if err := set.Add(topic); err != nil {
			t.Fatal(err)
		}
	}
	want := []Subscription{
		{Channel: "ticker", Symbol: "ADAUSD"},
		{Channel: "ticker", Symbol: "BTCUSD"},
		{Channel: "trades", Symbol: "ETHUSD"},
	}
	got := set.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected deterministic snapshot: %#v", got)
	}
	got[0].Symbol = "MUTATED"
	if !reflect.DeepEqual(set.Snapshot(), want) {
		t.Fatal("caller mutation changed desired subscriptions")
	}
}

func TestSubscriptionSetRemoveAndReconnectReplay(t *testing.T) {
	set := NewSubscriptionSet(2)
	first := Subscription{Channel: "ticker", Symbol: "BTCUSD"}
	second := Subscription{Channel: "trades", Symbol: "BTCUSD"}
	if err := set.Add(first); err != nil { t.Fatal(err) }
	if err := set.Add(second); err != nil { t.Fatal(err) }
	if !set.Remove(first) || set.Remove(first) {
		t.Fatal("remove must report only an actual deletion")
	}
	if got := set.Snapshot(); !reflect.DeepEqual(got, []Subscription{second}) {
		t.Fatalf("reconnect replay contains removed topic: %#v", got)
	}
	if err := set.Add(Subscription{Channel: "ticker", Symbol: "ETHUSD"}); err != nil {
		t.Fatalf("removed capacity was not reusable: %v", err)
	}
}

func TestSubscriptionSetConcurrentAdmissionIsBounded(t *testing.T) {
	set := NewSubscriptionSet(8)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = set.Add(Subscription{Channel: "ticker", Symbol: string(rune('A' + i))})
		}(i)
	}
	wg.Wait()
	if set.Len() > 8 {
		t.Fatalf("concurrent admission exceeded capacity: %d", set.Len())
	}
	if len(set.Snapshot()) != set.Len() {
		t.Fatal("snapshot and length disagree")
	}
}

func TestSubscriptionSetRejectsNonPositiveCapacity(t *testing.T) {
	if NewSubscriptionSet(0) != nil || NewSubscriptionSet(-1) != nil {
		t.Fatal("non-positive capacity must fail construction")
	}
}

// A transport detects desired-subscription changes that race reconnect replay.
func TestSubscriptionSetSnapshotRevisionTracksEffectiveChanges(t *testing.T) {
	set := NewSubscriptionSet(1)
	first := Subscription{Channel: "ticker", Symbol: "BTCUSD"}
	second := Subscription{Channel: "trades", Symbol: "ETHUSD"}

	initial, revision := set.SnapshotWithRevision()
	if len(initial) != 0 || revision != 0 {
		t.Fatalf("unexpected empty snapshot: %#v revision=%d", initial, revision)
	}
	if err := set.Add(first); err != nil {
		t.Fatal(err)
	}
	added, afterAdd := set.SnapshotWithRevision()
	if afterAdd != revision+1 || !reflect.DeepEqual(added, []Subscription{first}) {
		t.Fatalf("add was not captured atomically: %#v revision=%d", added, afterAdd)
	}
	if err := set.Add(first); err != nil {
		t.Fatal(err)
	}
	if _, duplicateRevision := set.SnapshotWithRevision(); duplicateRevision != afterAdd {
		t.Fatalf("duplicate changed revision: before=%d after=%d", afterAdd, duplicateRevision)
	}
	if err := set.Add(second); !errors.Is(err, ErrSubscriptionLimit) {
		t.Fatalf("expected capacity rejection, got %v", err)
	}
	if _, rejectedRevision := set.SnapshotWithRevision(); rejectedRevision != afterAdd {
		t.Fatalf("rejected add changed revision: before=%d after=%d", afterAdd, rejectedRevision)
	}
	if !set.Remove(first) {
		t.Fatal("expected removal")
	}
	remaining, afterRemove := set.SnapshotWithRevision()
	if afterRemove != afterAdd+1 || len(remaining) != 0 {
		t.Fatalf("remove was not reflected in revisioned snapshot: %#v revision=%d", remaining, afterRemove)
	}
	if set.Remove(first) {
		t.Fatal("removing absent topic should be a no-op")
	}
	if _, noOpRevision := set.SnapshotWithRevision(); noOpRevision != afterRemove {
		t.Fatalf("no-op removal changed revision: before=%d after=%d", afterRemove, noOpRevision)
	}
}


func TestSubscriptionSetReplaceAllIsAtomicNormalizedAndRevisioned(t *testing.T) {
	set := NewSubscriptionSet(2)
	old := Subscription{Channel: "ticker", Symbol: "BTCUSD"}
	if err := set.Add(old); err != nil { t.Fatal(err) }
	_, before := set.SnapshotWithRevision()

	// Deduplication and normalization happen before the bounded admission.
	input := []Subscription{
		{Channel: " trades ", Symbol: " ETHUSD "},
		{Channel: "trades", Symbol: "ETHUSD"},
	}
	if err := set.ReplaceAll(input); err != nil { t.Fatal(err) }
	got, after := set.SnapshotWithRevision()
	want := []Subscription{{Channel: "trades", Symbol: "ETHUSD"}}
	if !reflect.DeepEqual(got, want) || after != before+1 {
		t.Fatalf("got=%#v revision=%d, want=%#v revision=%d", got, after, want, before+1)
	}

	// Equivalent replacement must not churn the revision.
	if err := set.ReplaceAll([]Subscription{{Channel: "trades", Symbol: "ETHUSD"}}); err != nil { t.Fatal(err) }
	_, unchanged := set.SnapshotWithRevision()
	if unchanged != after { t.Fatalf("semantic no-op advanced revision: %d -> %d", after, unchanged) }
}

func TestSubscriptionSetReplaceAllRejectsInvalidOrOversizedWithoutMutation(t *testing.T) {
	set := NewSubscriptionSet(2)
	seed := []Subscription{{Channel: "ticker", Symbol: "BTCUSD"}}
	if err := set.ReplaceAll(seed); err != nil { t.Fatal(err) }
	before, revision := set.SnapshotWithRevision()

	cases := [][]Subscription{
		{{Channel: "ticker", Symbol: "ETHUSD"}, {}},
		{{Channel: "ticker", Symbol: "ETHUSD"}, {Channel: "trades", Symbol: "ETHUSD"}, {Channel: "book", Symbol: "ETHUSD"}},
	}
	for i, input := range cases {
		err := set.ReplaceAll(input)
		if i == 0 && !errors.Is(err, ErrInvalidSubscription) { t.Fatalf("invalid input error=%v", err) }
		if i == 1 && !errors.Is(err, ErrSubscriptionLimit) { t.Fatalf("oversize input error=%v", err) }
		got, gotRevision := set.SnapshotWithRevision()
		if !reflect.DeepEqual(got, before) || gotRevision != revision {
			t.Fatalf("failed replacement mutated state: %#v revision=%d", got, gotRevision)
		}
	}
	if (*SubscriptionSet)(nil).ReplaceAll(seed) == nil {
		t.Fatal("nil receiver must fail closed")
	}
}


func TestSubscriptionSetRevisionExhaustionFailsClosed(t *testing.T) {
	set := NewSubscriptionSet(3)
	first := Subscription{Channel: "ticker", Symbol: "BTCUSD"}
	second := Subscription{Channel: "trades", Symbol: "ETHUSD"}
	if err := set.Add(first); err != nil {
		t.Fatal(err)
	}
	set.mu.Lock()
	set.revision = ^uint64(0)
	set.mu.Unlock()

	before, revision := set.SnapshotWithRevision()
	if err := set.Add(second); !errors.Is(err, ErrSubscriptionRevisionExhausted) {
		t.Fatalf("Add error = %v, want revision exhaustion", err)
	}
	if set.Remove(first) {
		t.Fatal("Remove must not mutate when revision cannot advance")
	}
	if err := set.ReplaceAll([]Subscription{second}); !errors.Is(err, ErrSubscriptionRevisionExhausted) {
		t.Fatalf("ReplaceAll error = %v, want revision exhaustion", err)
	}
	after, afterRevision := set.SnapshotWithRevision()
	if !reflect.DeepEqual(after, before) || afterRevision != revision {
		t.Fatalf("exhaustion mutated state: before=%#v/%d after=%#v/%d", before, revision, after, afterRevision)
	}
}

func TestSubscriptionSetNoOpRemainsAllowedAtRevisionExhaustion(t *testing.T) {
	set := NewSubscriptionSet(1)
	topic := Subscription{Channel: "ticker", Symbol: "BTCUSD"}
	if err := set.Add(topic); err != nil {
		t.Fatal(err)
	}
	set.mu.Lock()
	set.revision = ^uint64(0)
	set.mu.Unlock()
	if err := set.Add(topic); err != nil {
		t.Fatalf("idempotent Add should remain safe: %v", err)
	}
	if err := set.ReplaceAll([]Subscription{topic}); err != nil {
		t.Fatalf("semantic no-op replacement should remain safe: %v", err)
	}
}
