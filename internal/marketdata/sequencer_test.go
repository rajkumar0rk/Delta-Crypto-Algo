package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func testKey(symbol string) StreamKey {
	return StreamKey{Venue: "delta", Channel: "ticker", Symbol: symbol}
}

func TestDeltaRequiresSnapshot(t *testing.T) {
	s := NewSequencer()
	if !errors.Is(s.AdmitDelta(testKey("BTCUSD"), 1), ErrSnapshotRequired) {
		t.Fatal("delta before snapshot must be rejected")
	}
}

func TestSnapshotAndContiguousDeltas(t *testing.T) {
	s := NewSequencer()
	key := testKey("BTCUSD")
	if err := s.ApplySnapshot(key, 40); err != nil { t.Fatal(err) }
	for _, seq := range []uint64{41, 42, 43} {
		if err := s.AdmitDelta(key, seq); err != nil { t.Fatalf("sequence %d: %v", seq, err) }
	}
	state, ok := s.State(key)
	if !ok || !state.Synchronized || state.LastSequence != 43 { t.Fatalf("unexpected state: %+v", state) }
}

func TestDuplicateAndStaleDeltasRejected(t *testing.T) {
	s := NewSequencer()
	key := testKey("ETHUSD")
	if err := s.ApplySnapshot(key, 10); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(key, 10); !errors.Is(err, ErrDuplicate) { t.Fatalf("expected duplicate, got %v", err) }
	if err := s.AdmitDelta(key, 9); !errors.Is(err, ErrDuplicate) { t.Fatalf("expected stale, got %v", err) }
}

func TestGapFailsClosedUntilSnapshot(t *testing.T) {
	s := NewSequencer()
	key := testKey("BTCUSD")
	if err := s.ApplySnapshot(key, 5); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(key, 7); !errors.Is(err, ErrSequenceGap) { t.Fatalf("expected gap, got %v", err) }
	if err := s.AdmitDelta(key, 6); !errors.Is(err, ErrSnapshotRequired) { t.Fatalf("gap must block later deltas, got %v", err) }
	if err := s.ApplySnapshot(key, 100); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(key, 101); err != nil { t.Fatalf("snapshot did not recover stream: %v", err) }
}

func TestStaleSnapshotCannotRollbackStream(t *testing.T) {
	s := NewSequencer()
	key := testKey("BTCUSD")
	if err := s.ApplySnapshot(key, 10); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(key, 12); !errors.Is(err, ErrSequenceGap) { t.Fatalf("expected gap, got %v", err) }
	if err := s.ApplySnapshot(key, 11); !errors.Is(err, ErrStaleSnapshot) { t.Fatalf("expected stale snapshot rejection, got %v", err) }
	state, ok := s.State(key)
	if !ok || state.Synchronized || state.LastSequence != 10 {
		t.Fatalf("stale snapshot must not restore synchronization: %+v", state)
	}
	if err := s.ApplySnapshot(key, 12); err != nil { t.Fatalf("snapshot at observed watermark should recover: %v", err) }
	if err := s.AdmitDelta(key, 13); err != nil { t.Fatalf("delta after recovery: %v", err) }
}

func TestOlderSnapshotCannotReplaceHealthyWatermark(t *testing.T) {
	s := NewSequencer()
	key := testKey("ETHUSD")
	if err := s.ApplySnapshot(key, 50); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(key, 51); err != nil { t.Fatal(err) }
	if err := s.ApplySnapshot(key, 50); !errors.Is(err, ErrStaleSnapshot) { t.Fatalf("expected rollback rejection, got %v", err) }
	state, ok := s.State(key)
	if !ok || !state.Synchronized || state.LastSequence != 51 { t.Fatalf("healthy watermark changed: %+v", state) }
}

func TestStreamsAreIsolated(t *testing.T) {
	s := NewSequencer()
	btc, eth := testKey("BTCUSD"), testKey("ETHUSD")
	if err := s.ApplySnapshot(btc, 1); err != nil { t.Fatal(err) }
	if err := s.ApplySnapshot(eth, 20); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(btc, 3); !errors.Is(err, ErrSequenceGap) { t.Fatal(err) }
	if err := s.AdmitDelta(eth, 21); err != nil { t.Fatalf("unrelated stream was blocked: %v", err) }
}

func TestInvalidInputsDoNotCreateState(t *testing.T) {
	s := NewSequencer()
	if err := s.ApplySnapshot(StreamKey{Venue: "delta"}, 1); !errors.Is(err, ErrInvalidStream) { t.Fatal(err) }
	if err := s.ApplySnapshot(testKey("BTCUSD"), 0); !errors.Is(err, ErrInvalidSequence) { t.Fatal(err) }
	if _, ok := s.State(testKey("BTCUSD")); ok { t.Fatal("invalid snapshot created state") }
}

func TestConcurrentAdmissionHasSingleWinner(t *testing.T) {
	s := NewSequencer()
	key := testKey("BTCUSD")
	if err := s.ApplySnapshot(key, 50); err != nil { t.Fatal(err) }
	const contenders = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.AdmitDelta(key, 51); err == nil { mu.Lock(); accepted++; mu.Unlock() }
		}()
	}
	wg.Wait()
	if accepted != 1 { t.Fatalf("accepted %d copies of one sequence, want exactly one", accepted) }
	state, _ := s.State(key)
	if !state.Synchronized || state.LastSequence != 51 { t.Fatalf("unexpected final state: %+v", state) }
}

func TestSequenceOverflowRequiresNewSnapshot(t *testing.T) {
	s := NewSequencer()
	key := testKey("BTCUSD")
	if err := s.ApplySnapshot(key, ^uint64(0)); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta(key, ^uint64(0)); !errors.Is(err, ErrDuplicate) { t.Fatalf("expected duplicate at max watermark, got %v", err) }
}
