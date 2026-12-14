package marketdata

import "sync"

// SequenceDisposition describes how an exchange event relates to the last accepted sequence.
type SequenceDisposition uint8

const (
	SequenceFirst SequenceDisposition = iota
	SequenceContiguous
	SequenceGap
	SequenceDuplicate
	SequenceOutOfOrder
)

// SequenceObservation is a detached result of observing one sequence number.
type SequenceObservation struct {
	Disposition SequenceDisposition
	Previous   uint64
	Current    uint64
	Missing    uint64
}

// SequenceStats contains monotonic integrity counters.
type SequenceStats struct {
	Initialized bool
	Last        uint64
	Events      uint64
	Gaps        uint64
	Missing     uint64
	Duplicates  uint64
	OutOfOrder  uint64
}

// SequenceTracker validates monotonically increasing stream sequence numbers.
// It does not advance its high-water mark for duplicate or out-of-order events.
type SequenceTracker struct {
	mu sync.Mutex
	stats SequenceStats
}

func (t *SequenceTracker) Observe(seq uint64) SequenceObservation {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stats.Events++
	if !t.stats.Initialized {
		t.stats.Initialized = true
		t.stats.Last = seq
		return SequenceObservation{Disposition: SequenceFirst, Current: seq}
	}
	prev := t.stats.Last
	if seq == prev {
		t.stats.Duplicates++
		return SequenceObservation{Disposition: SequenceDuplicate, Previous: prev, Current: seq}
	}
	if seq < prev {
		t.stats.OutOfOrder++
		return SequenceObservation{Disposition: SequenceOutOfOrder, Previous: prev, Current: seq}
	}
	t.stats.Last = seq
	if seq == prev+1 {
		return SequenceObservation{Disposition: SequenceContiguous, Previous: prev, Current: seq}
	}
	missing := seq - prev - 1
	t.stats.Gaps++
	t.stats.Missing += missing
	return SequenceObservation{Disposition: SequenceGap, Previous: prev, Current: seq, Missing: missing}
}

// Stats returns a consistent value snapshot.
func (t *SequenceTracker) Stats() SequenceStats {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stats
}

// Reset starts a new stream epoch. Call only after the caller has established
// a new snapshot/connection baseline; counters intentionally reset as well.
func (t *SequenceTracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stats = SequenceStats{}
}
