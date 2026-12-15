// Package marketdata contains transport-independent integrity primitives for
// Delta public market-data streams. It deliberately does not authorize trading.
package marketdata

import (
	"errors"
	"sync"
)

var ErrInvalidEpoch = errors.New("market-data epoch must be non-empty")

// SequenceResult describes how a sequence number relates to the stream high-water mark.
type SequenceResult uint8

const (
	SequenceBaseline SequenceResult = iota
	SequenceContiguous
	SequenceGap
	SequenceDuplicate
	SequenceOutOfOrder
)

// SequenceObservation is an immutable result of observing one exchange event.
type SequenceObservation struct {
	Epoch      string
	Sequence   uint64
	Result     SequenceResult
	Missing    uint64
	HighWater  uint64
	HasBaseline bool
}

// SequenceTracker maintains independent monotonic sequence state for one stream.
// ResetEpoch must be called after reconnect/resubscription before accepting a new
// connection's sequence space. All methods are safe for concurrent callers.
type SequenceTracker struct {
	mu sync.Mutex
	epoch string
	high uint64
	has bool
}

func NewSequenceTracker(epoch string) (*SequenceTracker, error) {
	if epoch == "" { return nil, ErrInvalidEpoch }
	return &SequenceTracker{epoch: epoch}, nil
}

// Observe classifies an event. Duplicate and out-of-order events never move the
// high-water mark. A gap advances it but reports the exact missing count so the
// caller can trigger snapshot recovery and suppress downstream decisions.
func (t *SequenceTracker) Observe(epoch string, seq uint64) SequenceObservation {
	t.mu.Lock()
	defer t.mu.Unlock()
	o := SequenceObservation{Epoch: epoch, Sequence: seq, HighWater: t.high, HasBaseline: t.has}
	if epoch == "" || epoch != t.epoch {
		o.Result = SequenceOutOfOrder
		return o
	}
	if !t.has {
		t.high, t.has = seq, true
		o.Result, o.HighWater, o.HasBaseline = SequenceBaseline, t.high, true
		return o
	}
	switch {
	case seq == t.high:
		o.Result = SequenceDuplicate
	case seq < t.high:
		o.Result = SequenceOutOfOrder
	case seq == t.high+1:
		t.high = seq
		o.Result = SequenceContiguous
	default:
		o.Missing = seq - t.high - 1
		t.high = seq
		o.Result = SequenceGap
	}
	o.HighWater = t.high
	o.HasBaseline = t.has
	return o
}

// ResetEpoch clears sequence state and binds the tracker to a new connection
// epoch. An empty epoch is rejected without modifying current state.
func (t *SequenceTracker) ResetEpoch(epoch string) error {
	if epoch == "" { return ErrInvalidEpoch }
	t.mu.Lock()
	defer t.mu.Unlock()
	t.epoch, t.high, t.has = epoch, 0, false
	return nil
}

// Snapshot returns the current epoch and high-water state without exposing
// mutable internal storage.
func (t *SequenceTracker) Snapshot() (epoch string, high uint64, hasBaseline bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.epoch, t.high, t.has
}
