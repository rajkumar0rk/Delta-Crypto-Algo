package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSnapshotAndContiguousDeltas(t *testing.T) {
	q := NewSequencer()
	s := Stream{"delta", "ticker", "ABC"}
	if err := q.Delta(s, 1); !errors.Is(err, ErrUnsynchronized) { t.Fatalf("expected unsynchronized, got %v", err) }
	if err := q.Snapshot(s, 10); err != nil { t.Fatal(err) }
	for _, n := range []uint64{11, 12, 13} { if err := q.Delta(s, n); err != nil { t.Fatalf("delta %d: %v", n, err) } }
	state, ok := q.State(s)
	if !ok || !state.Synchronized || state.LastSequence != 13 { t.Fatalf("unexpected state: %+v", state) }
}

func TestDuplicateAndStaleRejected(t *testing.T) {
	q := NewSequencer(); s := Stream{"delta", "trades", "ABC"}
	if err := q.Snapshot(s, 5); err != nil { t.Fatal(err) }
	for _, n := range []uint64{5, 4} { if err := q.Delta(s, n); !errors.Is(err, ErrStale) { t.Fatalf("sequence %d: %v", n, err) } }
}

func TestGapRequiresNonStaleSnapshotRecovery(t *testing.T) {
	q := NewSequencer(); s := Stream{"delta", "book", "ABC"}
	_ = q.Snapshot(s, 20)
	if err := q.Delta(s, 22); !errors.Is(err, ErrGap) { t.Fatalf("expected gap, got %v", err) }
	if err := q.Delta(s, 23); !errors.Is(err, ErrUnsynchronized) { t.Fatalf("expected unsynchronized, got %v", err) }
	if err := q.Snapshot(s, 21); !errors.Is(err, ErrStale) { t.Fatalf("stale recovery accepted: %v", err) }
	if err := q.Snapshot(s, 22); err != nil { t.Fatal(err) }
	if err := q.Delta(s, 23); err != nil { t.Fatal(err) }
}

func TestStreamsAreIsolated(t *testing.T) {
	q := NewSequencer(); a := Stream{"delta", "ticker", "A"}; b := Stream{"delta", "ticker", "B"}
	_ = q.Snapshot(a, 1); _ = q.Snapshot(b, 50)
	if err := q.Delta(a, 3); !errors.Is(err, ErrGap) { t.Fatal(err) }
	state, _ := q.State(b)
	if !state.Synchronized || state.LastSequence != 50 { t.Fatalf("unrelated stream changed: %+v", state) }
}

func TestInvalidStreamIdentifiers(t *testing.T) {
	q := NewSequencer()
	for _, s := range []Stream{{"", "ticker", "A"}, {"delta", " ticker", "A"}, {"delta", "ticker", " "}} {
		if err := q.Snapshot(s, 1); !errors.Is(err, ErrInvalidStream) { t.Fatalf("accepted %+v: %v", s, err) }
	}
}

func TestConcurrentDuplicateDeltaOnlyAdmittedOnce(t *testing.T) {
	q := NewSequencer(); s := Stream{"delta", "trades", "ABC"}
	_ = q.Snapshot(s, 100)
	var wg sync.WaitGroup; var mu sync.Mutex; accepted := 0
	for i:=0;i<32;i++ { wg.Add(1); go func(){ defer wg.Done(); if q.Delta(s,101)==nil { mu.Lock(); accepted++; mu.Unlock() } }() }
	wg.Wait()
	if accepted != 1 { t.Fatalf("accepted %d duplicate deltas", accepted) }
}

func TestSequenceOverflowFailsClosed(t *testing.T) {
	q := NewSequencer(); s := Stream{"delta", "ticker", "ABC"}
	if err := q.Snapshot(s, ^uint64(0)); err != nil { t.Fatal(err) }
	if err := q.Delta(s, 0); !errors.Is(err, ErrStale) { t.Fatalf("expected stale, got %v", err) }
}
