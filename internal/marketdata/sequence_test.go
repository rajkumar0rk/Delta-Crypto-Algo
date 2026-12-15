package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSequenceTrackerClassifiesAndAdvances(t *testing.T) {
	tr, err := NewSequenceTracker("conn-1")
	if err != nil { t.Fatal(err) }
	cases := []struct{ seq uint64; want SequenceResult; missing uint64; high uint64 }{
		{10, SequenceBaseline, 0, 10},
		{11, SequenceContiguous, 0, 11},
		{11, SequenceDuplicate, 0, 11},
		{9, SequenceOutOfOrder, 0, 11},
		{15, SequenceGap, 3, 15},
		{16, SequenceContiguous, 0, 16},
	}
	for _, tc := range cases {
		got := tr.Observe("conn-1", tc.seq)
		if got.Result != tc.want || got.Missing != tc.missing || got.HighWater != tc.high {
			t.Errorf("seq %d: got %+v; want result=%v missing=%d high=%d", tc.seq, got, tc.want, tc.missing, tc.high)
		}
	}
}

func TestWrongEpochDoesNotMutateState(t *testing.T) {
	tr, _ := NewSequenceTracker("a")
	tr.Observe("a", 42)
	got := tr.Observe("b", 1)
	if got.Result != SequenceOutOfOrder { t.Fatalf("unexpected classification: %v", got.Result) }
	epoch, high, has := tr.Snapshot()
	if epoch != "a" || high != 42 || !has { t.Fatalf("state mutated: %q %d %v", epoch, high, has) }
}

func TestResetEpochRequiresNonEmptyAndClearsBaseline(t *testing.T) {
	tr, _ := NewSequenceTracker("a")
	tr.Observe("a", 900)
	if !errors.Is(tr.ResetEpoch(""), ErrInvalidEpoch) { t.Fatal("expected empty epoch rejection") }
	epoch, high, has := tr.Snapshot()
	if epoch != "a" || high != 900 || !has { t.Fatal("invalid reset changed state") }
	if err := tr.ResetEpoch("b"); err != nil { t.Fatal(err) }
	got := tr.Observe("b", 2)
	if got.Result != SequenceBaseline || got.HighWater != 2 { t.Fatalf("new epoch not baselined: %+v", got) }
}

func TestSequenceTrackerConcurrentObservationsRemainMonotonic(t *testing.T) {
	tr, _ := NewSequenceTracker("e")
	tr.Observe("e", 1)
	var wg sync.WaitGroup
	for i := uint64(2); i < 202; i++ {
		wg.Add(1)
		go func(seq uint64) { defer wg.Done(); tr.Observe("e", seq) }(i)
	}
	wg.Wait()
	epoch, high, has := tr.Snapshot()
	if epoch != "e" || !has || high != 201 { t.Fatalf("unexpected final state: %q %d %v", epoch, high, has) }
}
