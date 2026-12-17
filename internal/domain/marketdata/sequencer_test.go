package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func testKey(symbol string) StreamKey {
	return StreamKey{Venue: "delta-india", Channel: "ticker", Symbol: symbol}
}

func TestSnapshotAndContiguousDeltas(t *testing.T) {
	tracker := NewTracker()
	key := testKey("BTCUSD")
	if err := tracker.Snapshot(key, 10); err != nil { t.Fatal(err) }
	if err := tracker.Delta(key, 11); err != nil { t.Fatal(err) }
	if err := tracker.Delta(key, 12); err != nil { t.Fatal(err) }
	state, ok := tracker.State(key)
	if !ok || !state.Synchronized || state.Sequence != 12 || state.HighWater != 12 {
		t.Fatalf("unexpected state: %+v, found=%v", state, ok)
	}
}

func TestGapRequiresSnapshotAtObservedHighWater(t *testing.T) {
	tracker := NewTracker()
	key := testKey("ETHUSD")
	if err := tracker.Snapshot(key, 20); err != nil { t.Fatal(err) }
	if err := tracker.Delta(key, 22); !errors.Is(err, ErrSequenceGap) { t.Fatalf("got %v", err) }
	if err := tracker.Delta(key, 21); !errors.Is(err, ErrUnsynchronized) { t.Fatalf("got %v", err) }
	if err := tracker.Snapshot(key, 21); !errors.Is(err, ErrStaleSequence) { t.Fatalf("stale recovery accepted: %v", err) }
	if err := tracker.Snapshot(key, 22); err != nil { t.Fatal(err) }
	if err := tracker.Delta(key, 23); err != nil { t.Fatal(err) }
}

func TestStreamsAreIsolated(t *testing.T) {
	tracker := NewTracker()
	a, b := testKey("BTCUSD"), testKey("ETHUSD")
	if err := tracker.Snapshot(a, 1); err != nil { t.Fatal(err) }
	if err := tracker.Snapshot(b, 100); err != nil { t.Fatal(err) }
	if err := tracker.Delta(a, 3); !errors.Is(err, ErrSequenceGap) { t.Fatalf("got %v", err) }
	if state, _ := tracker.State(b); !state.Synchronized || state.Sequence != 100 {
		t.Fatalf("unrelated stream changed: %+v", state)
	}
}

func TestRejectsMalformedKeys(t *testing.T) {
	tracker := NewTracker()
	for _, key := range []StreamKey{
		{}, {Venue: "delta", Channel: "ticker", Symbol: " BTC"},
		{Venue: "delta", Channel: "tick\ner", Symbol: "BTC"},
	} {
		if err := tracker.Snapshot(key, 1); !errors.Is(err, ErrInvalidStream) {
			t.Fatalf("key %+v: got %v", key, err)
		}
	}
}

func TestConcurrentDeltasRemainConsistent(t *testing.T) {
	tracker := NewTracker()
	key := testKey("SOLUSD")
	if err := tracker.Snapshot(key, 0); err != nil { t.Fatal(err) }
	const count = 128
	var wg sync.WaitGroup
	wg.Add(count)
	for i := uint64(1); i <= count; i++ {
		go func(sequence uint64) {
			defer wg.Done()
			_ = tracker.Delta(key, sequence)
		}(i)
	}
	wg.Wait()
	state, _ := tracker.State(key)
	if state.Synchronized && state.Sequence > count {
		t.Fatalf("sequence advanced beyond submitted events: %+v", state)
	}
	// Concurrent arrival may legitimately create a gap. It must never claim
	// synchronization beyond the contiguous prefix it actually admitted.
	if state.Synchronized && state.HighWater != state.Sequence {
		t.Fatalf("synchronized state has divergent watermark: %+v", state)
	}
}
