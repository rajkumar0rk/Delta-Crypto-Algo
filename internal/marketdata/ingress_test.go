package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestIngressSnapshotSequenceAndDetachedPayload(t *testing.T) {
	g, err := NewIngress(2)
	if err != nil { t.Fatal(err) }
	if err := g.Push(Event{Epoch: 1, Sequence: 1}); !errors.Is(err, ErrNotInitialized) { t.Fatalf("push before snapshot: %v", err) }
	if err := g.InstallSnapshot(1, 10); err != nil { t.Fatal(err) }
	payload := []byte("tick")
	if err := g.Push(Event{Epoch: 1, Sequence: 11, Payload: payload}); err != nil { t.Fatal(err) }
	payload[0] = 'X'
	got := g.Drain(1)
	if string(got[0].Payload) != "tick" { t.Fatalf("payload alias: %q", got[0].Payload) }
	got[0].Payload[0] = 'Y'
	if err := g.Push(Event{Epoch: 1, Sequence: 12, Payload: []byte("next")}); err != nil { t.Fatal(err) }
	if string(g.Drain(1)[0].Payload) != "next" { t.Fatal("drain result mutated internal state") }
}

func TestIngressGapDiscardsUndeliveredDeltasUntilSnapshot(t *testing.T) {
	g, _ := NewIngress(4)
	_ = g.InstallSnapshot(1, 20)
	if err := g.Push(Event{Epoch: 1, Sequence: 21, Payload: []byte("must-not-escape")}); err != nil { t.Fatal(err) }
	if err := g.Push(Event{Epoch: 1, Sequence: 23}); !errors.Is(err, ErrSequenceGap) { t.Fatalf("gap: %v", err) }
	if got := g.Drain(10); got != nil { t.Fatalf("drained deltas from desynchronized stream: %+v", got) }
	if s := g.Stats(); !s.Desynchronized || s.Depth != 0 { t.Fatalf("gap did not clear queue: %+v", s) }
	if err := g.Push(Event{Epoch: 1, Sequence: 22}); !errors.Is(err, ErrDesynchronized) { t.Fatalf("latched state: %v", err) }
	if err := g.InstallSnapshot(1, 23); !errors.Is(err, ErrStaleEpoch) { t.Fatalf("same epoch recovery: %v", err) }
	if err := g.InstallSnapshot(2, 23); err != nil { t.Fatal(err) }
	if err := g.Push(Event{Epoch: 2, Sequence: 24}); err != nil { t.Fatal(err) }
}

func TestIngressOverflowDiscardsQueuedDeltasUntilSnapshot(t *testing.T) {
	g, _ := NewIngress(1)
	_ = g.InstallSnapshot(1, 0)
	if err := g.Push(Event{Epoch: 1, Sequence: 1, Payload: []byte("stale")}); err != nil { t.Fatal(err) }
	if err := g.Push(Event{Epoch: 1, Sequence: 2}); !errors.Is(err, ErrQueueFull) { t.Fatalf("overflow: %v", err) }
	if got := g.Drain(10); got != nil { t.Fatalf("drained after overflow: %+v", got) }
	if s := g.Stats(); !s.Desynchronized || s.Overflows != 1 || s.Depth != 0 { t.Fatalf("overflow stats: %+v", s) }
	if err := g.InstallSnapshot(2, 50); err != nil { t.Fatal(err) }
	if s := g.Stats(); s.Desynchronized || s.Depth != 0 { t.Fatalf("resync: %+v", s) }
}

func TestIngressDuplicateAndClose(t *testing.T) {
	g, _ := NewIngress(2)
	_ = g.InstallSnapshot(1, 4)
	if err := g.Push(Event{Epoch: 1, Sequence: 5}); err != nil { t.Fatal(err) }
	if err := g.Push(Event{Epoch: 1, Sequence: 5}); !errors.Is(err, ErrInvalidEvent) { t.Fatalf("duplicate: %v", err) }
	g.Close()
	if err := g.Push(Event{Epoch: 1, Sequence: 6}); !errors.Is(err, ErrClosed) { t.Fatalf("closed: %v", err) }
	if got := g.Drain(10); got != nil { t.Fatalf("closed queue not cleared: %+v", got) }
}

func TestIngressRejectsSequenceWraparound(t *testing.T) {
	g, _ := NewIngress(2)
	_ = g.InstallSnapshot(1, ^uint64(0))
	if err := g.Push(Event{Epoch: 1, Sequence: 0}); !errors.Is(err, ErrInvalidEvent) { t.Fatalf("wrapped sequence accepted: %v", err) }
	if s := g.Stats(); !s.Desynchronized || s.Gaps != 1 { t.Fatalf("wraparound did not fail closed: %+v", s) }
}

func TestIngressConcurrentAdmissionAndDrain(t *testing.T) {
	g, _ := NewIngress(256)
	_ = g.InstallSnapshot(1, 0)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); for j := 0; j < 100; j++ { _ = g.Stats(); _ = g.Drain(8) } }()
	}
	for i := uint64(1); i <= 100; i++ { _ = g.Push(Event{Epoch: 1, Sequence: i}) }
	wg.Wait()
	if s := g.Stats(); s.Depth > s.Capacity { t.Fatalf("unbounded queue: %+v", s) }
}
