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
