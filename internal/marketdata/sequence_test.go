package marketdata

import (
	"sync"
	"testing"
)

func TestSequenceTrackerClassifiesAndKeepsHighWater(t *testing.T) {
	var tr SequenceTracker
	cases := []struct{ seq uint64; want SequenceDisposition; missing uint64 }{
		{10, SequenceFirst, 0}, {11, SequenceContiguous, 0},
		{14, SequenceGap, 2}, {14, SequenceDuplicate, 0},
		{12, SequenceOutOfOrder, 0}, {15, SequenceContiguous, 0},
	}
	for _, c := range cases {
		got := tr.Observe(c.seq)
		if got.Disposition != c.want || got.Missing != c.missing {
			t.Fatalf("Observe(%d) = %+v; want disposition %v missing %d", c.seq, got, c.want, c.missing)
		}
	}
	s := tr.Stats()
	if s.Last != 15 || s.Events != 6 || s.Gaps != 1 || s.Missing != 2 || s.Duplicates != 1 || s.OutOfOrder != 1 {
		t.Fatalf("unexpected stats: %+v", s)
	}
}

func TestSequenceTrackerResetCreatesFreshEpoch(t *testing.T) {
	var tr SequenceTracker
	tr.Observe(100)
	tr.Observe(102)
	tr.Reset()
	if s := tr.Stats(); s != (SequenceStats{}) { t.Fatalf("reset stats = %+v", s) }
	if got := tr.Observe(3); got.Disposition != SequenceFirst { t.Fatalf("new epoch = %+v", got) }
}

func TestSequenceTrackerConcurrentObservationsAreRaceSafe(t *testing.T) {
	var tr SequenceTracker
	tr.Observe(0)
	var wg sync.WaitGroup
	for i:=0; i<8; i++ {
		wg.Add(1)
		go func(base uint64) { defer wg.Done(); for n:=uint64(1); n<=500; n++ { tr.Observe(base+n) } }(uint64(i)*1000)
	}
	wg.Wait()
	if s:=tr.Stats(); s.Events != 4001 { t.Fatalf("events = %d", s.Events) }
}
