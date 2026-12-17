package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSnapshotRequiredAndContiguousDeltas(t *testing.T) {
	s := NewSequencer()
	if !errors.Is(s.AdmitDelta("BTC-PERP:book", 1), ErrSnapshotRequired) { t.Fatal("delta admitted before snapshot") }
	if err := s.ApplySnapshot("BTC-PERP:book", 10); err != nil { t.Fatal(err) }
	for _, seq := range []uint64{11, 12, 13} {
		if err := s.AdmitDelta("BTC-PERP:book", seq); err != nil { t.Fatalf("sequence %d: %v", seq, err) }
	}
	got, valid, exists := s.State("BTC-PERP:book")
	if !exists || !valid || got != 13 { t.Fatalf("state = %d, %v, %v", got, valid, exists) }
}

func TestDuplicateDoesNotAdvanceOrInvalidate(t *testing.T) {
	s := NewSequencer()
	_ = s.ApplySnapshot("ETH-PERP:trades", 7)
	if !errors.Is(s.AdmitDelta("ETH-PERP:trades", 7), ErrDuplicateOrStale) { t.Fatal("expected duplicate rejection") }
	if !errors.Is(s.AdmitDelta("ETH-PERP:trades", 6), ErrDuplicateOrStale) { t.Fatal("expected stale rejection") }
	got, valid, _ := s.State("ETH-PERP:trades")
	if got != 7 || !valid { t.Fatalf("duplicate changed state: %d %v", got, valid) }
}

func TestGapFailsClosedUntilFreshSnapshot(t *testing.T) {
	s := NewSequencer()
	_ = s.ApplySnapshot("XAUTUSD:book", 100)
	if !errors.Is(s.AdmitDelta("XAUTUSD:book", 102), ErrSequenceGap) { t.Fatal("expected gap") }
	if !errors.Is(s.AdmitDelta("XAUTUSD:book", 101), ErrSnapshotRequired) { t.Fatal("delta admitted after gap") }
	seq, valid, _ := s.State("XAUTUSD:book")
	if seq != 100 || valid { t.Fatalf("gap state = %d %v", seq, valid) }
	if err := s.ApplySnapshot("XAUTUSD:book", 150); err != nil { t.Fatal(err) }
	if err := s.AdmitDelta("XAUTUSD:book", 151); err != nil { t.Fatal(err) }
}

func TestStreamsAreIndependent(t *testing.T) {
	s := NewSequencer()
	_ = s.ApplySnapshot("BTC:book", 4)
	_ = s.ApplySnapshot("BTC:trades", 90)
	if err := s.AdmitDelta("BTC:book", 6); !errors.Is(err, ErrSequenceGap) { t.Fatalf("book: %v", err) }
	if err := s.AdmitDelta("BTC:trades", 91); err != nil { t.Fatalf("trades affected by book gap: %v", err) }
}

func TestInvalidInputsDoNotCreateState(t *testing.T) {
	s := NewSequencer()
	if !errors.Is(s.ApplySnapshot("", 1), ErrInvalidStream) { t.Fatal("empty stream accepted") }
	if !errors.Is(s.ApplySnapshot("BTC", 0), ErrInvalidSequence) { t.Fatal("zero snapshot accepted") }
	if !errors.Is(s.AdmitDelta("BTC", 0), ErrInvalidSequence) { t.Fatal("zero delta accepted") }
	if _, _, exists := s.State("BTC"); exists { t.Fatal("invalid input created state") }
}

func TestConcurrentDuplicateSequenceOnlyAdmittedOnce(t *testing.T) {
	s := NewSequencer()
	_ = s.ApplySnapshot("BTC:book", 20)
	const workers = 64
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.AdmitDelta("BTC:book", 21) == nil {
				mu.Lock(); admitted++; mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if admitted != 1 { t.Fatalf("admitted %d copies; want exactly one", admitted) }
}
