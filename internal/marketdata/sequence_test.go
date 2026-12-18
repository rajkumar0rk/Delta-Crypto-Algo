package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func testKey(symbol string) StreamKey {
	return StreamKey{Venue: "delta-india", Channel: "orderbook", Symbol: symbol}
}

func TestSequenceGateRequiresSnapshotAndContiguousDeltas(t *testing.T) {
	g := NewSequenceGate()
	key := testKey("X")

	if !errors.Is(g.ApplyDelta(Delta{Key: key, Sequence: 11}), ErrUnsynchronized) {
		t.Fatal("delta before snapshot must be rejected")
	}
	if err := g.ApplySnapshot(Snapshot{Key: key, Sequence: 10}); err != nil {
		t.Fatal(err)
	}
	if err := g.ApplyDelta(Delta{Key: key, Sequence: 11}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(g.ApplyDelta(Delta{Key: key, Sequence: 11}), ErrDuplicate) {
		t.Fatal("duplicate must be rejected")
	}
	if !errors.Is(g.ApplyDelta(Delta{Key: key, Sequence: 13}), ErrSequenceGap) {
		t.Fatal("gap must invalidate stream")
	}
	if g.Synchronized(key) {
		t.Fatal("stream must remain invalid after gap")
	}
	if !errors.Is(g.ApplyDelta(Delta{Key: key, Sequence: 14}), ErrUnsynchronized) {
		t.Fatal("deltas must be rejected until resnapshot")
	}
	if !errors.Is(g.ApplySnapshot(Snapshot{Key: key, Sequence: 12}), ErrSnapshotTooOld) {
		t.Fatal("snapshot below observed high-water mark must be rejected")
	}
	if err := g.ApplySnapshot(Snapshot{Key: key, Sequence: 13}); err != nil {
		t.Fatal(err)
	}
	if err := g.ApplyDelta(Delta{Key: key, Sequence: 14}); err != nil {
		t.Fatal(err)
	}
}

func TestSequenceGateIsolatesStreams(t *testing.T) {
	g := NewSequenceGate()
	a, b := testKey("A"), testKey("B")
	if err := g.ApplySnapshot(Snapshot{Key: a, Sequence: 4}); err != nil { t.Fatal(err) }
	if err := g.ApplySnapshot(Snapshot{Key: b, Sequence: 90}); err != nil { t.Fatal(err) }
	if err := g.ApplyDelta(Delta{Key: a, Sequence: 6}); !errors.Is(err, ErrSequenceGap) {
		t.Fatalf("expected A gap, got %v", err)
	}
	if !g.Synchronized(b) {
		t.Fatal("gap in A must not invalidate B")
	}
	if got, _ := g.LastSequence(b); got != 90 {
		t.Fatalf("B sequence changed: %d", got)
	}
}

func TestSequenceGateRejectsInvalidInputs(t *testing.T) {
	g := NewSequenceGate()
	if !errors.Is(g.ApplySnapshot(Snapshot{Key: StreamKey{Venue:"v"}, Sequence:1}), ErrInvalidKey) {
		t.Fatal("incomplete key accepted")
	}
	key := testKey("X")
	if !errors.Is(g.ApplySnapshot(Snapshot{Key:key}), ErrInvalidSequence) {
		t.Fatal("zero snapshot sequence accepted")
	}
	if !errors.Is(g.ApplyDelta(Delta{Key:key}), ErrInvalidSequence) {
		t.Fatal("zero delta sequence accepted")
	}
}

func TestSequenceGateConcurrentDeltasAdmitOnlyOneNextSequence(t *testing.T) {
	g := NewSequenceGate()
	key := testKey("X")
	if err := g.ApplySnapshot(Snapshot{Key:key, Sequence:100}); err != nil { t.Fatal(err) }

	const contenders = 64
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	wg.Add(contenders)
	for i:=0; i<contenders; i++ {
		go func() {
			defer wg.Done()
			if g.ApplyDelta(Delta{Key:key, Sequence:101}) == nil {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 {
		t.Fatalf("accepted %d copies of same sequence, want 1", accepted)
	}
}
