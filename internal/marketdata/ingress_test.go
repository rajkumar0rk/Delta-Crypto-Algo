package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestIngressContiguousAdmissionAndDetachedPayload(t *testing.T) {
	q, err := NewIngress(10, 2)
	if err != nil { t.Fatal(err) }
	payload := []byte("tick")
	if err := q.Push(Event{Sequence: 10, Payload: payload}); err != nil { t.Fatal(err) }
	payload[0] = 'X'
	got := q.Drain()
	if len(got) != 1 || got[0].Sequence != 10 || string(got[0].Payload) != "tick" { t.Fatalf("unexpected drain: %#v", got) }
	got[0].Payload[0] = 'Y'
	if s := q.Stats(); s.Queued != 0 || s.Accepted != 1 { t.Fatalf("unexpected stats: %+v", s) }
}

func TestGapInvalidatesQueueUntilSnapshotRecovery(t *testing.T) {
	q, _ := NewIngress(1, 4)
	if err := q.Push(Event{Sequence: 1, Payload: []byte("one")}); err != nil { t.Fatal(err) }
	if err := q.Push(Event{Sequence: 3, Payload: []byte("three")}); !errors.Is(err, ErrGap) { t.Fatalf("want gap, got %v", err) }
	if got := q.Drain(); len(got) != 0 { t.Fatalf("stale buffered deltas survived gap: %#v", got) }
	if err := q.Push(Event{Sequence: 4, Payload: []byte("four")}); !errors.Is(err, ErrDesynchronized) { t.Fatalf("want desynchronized, got %v", err) }
	if err := q.RecoverFromSnapshot(8); err != nil { t.Fatal(err) }
	if err := q.Push(Event{Sequence: 9, Payload: []byte("nine")}); err != nil { t.Fatal(err) }
	if s := q.Stats(); s.Gaps != 1 || s.Recoveries != 1 || s.Desynchronized { t.Fatalf("unexpected stats: %+v", s) }
}

func TestDuplicateAndCapacityOverflowFailClosed(t *testing.T) {
	q, _ := NewIngress(5, 1)
	if err := q.Push(Event{Sequence: 5, Payload: []byte("five")}); err != nil { t.Fatal(err) }
	if err := q.Push(Event{Sequence: 5, Payload: []byte("duplicate")}); !errors.Is(err, ErrStale) { t.Fatalf("want stale, got %v", err) }
	if err := q.Push(Event{Sequence: 6, Payload: []byte("six")}); !errors.Is(err, ErrCapacity) { t.Fatalf("want overflow, got %v", err) }
	if s := q.Stats(); s.Overflows != 1 || !s.Desynchronized || s.Queued != 0 { t.Fatalf("unexpected stats: %+v", s) }
}

func TestInvalidConfigurationAndSnapshotBoundaries(t *testing.T) {
	for _, tc := range []struct{ seq uint64; capacity int }{{0, 1}, {1, 0}, {1, -1}} {
		if _, err := NewIngress(tc.seq, tc.capacity); !errors.Is(err, ErrInvalidConfig) { t.Fatalf("config %+v: %v", tc, err) }
	}
	q, _ := NewIngress(1, 1)
	for _, seq := range []uint64{0, ^uint64(0)} {
		if err := q.RecoverFromSnapshot(seq); !errors.Is(err, ErrInvalidSnapshot) { t.Fatalf("snapshot %d: %v", seq, err) }
	}
}

func TestSequenceExhaustionFailsClosed(t *testing.T) {
	q, _ := NewIngress(^uint64(0), 1)
	if err := q.Push(Event{Sequence: ^uint64(0), Payload: []byte("last")}); !errors.Is(err, ErrSequenceExhausted) { t.Fatalf("want exhaustion, got %v", err) }
	if !q.Stats().Desynchronized { t.Fatal("sequence exhaustion must desynchronize ingress") }
}

func TestConcurrentDuplicateAdmissionIsSingleWinner(t *testing.T) {
	q, _ := NewIngress(42, 8)
	const workers = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := q.Push(Event{Sequence: 42, Payload: []byte("same")}); err == nil {
				mu.Lock(); accepted++; mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 { t.Fatalf("accepted %d copies, want exactly one", accepted) }
	if s := q.Stats(); s.Accepted != 1 || s.RejectedStale != workers-1 { t.Fatalf("unexpected stats: %+v", s) }
}
