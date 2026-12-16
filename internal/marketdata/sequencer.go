// Package marketdata contains transport-independent market-data integrity primitives.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidStream = errors.New("marketdata: stream identity is required")
	ErrInvalidSequence = errors.New("marketdata: sequence must be positive")
	ErrSnapshotRequired = errors.New("marketdata: authoritative snapshot required")
	ErrSequenceGap = errors.New("marketdata: non-contiguous sequence")
	ErrStaleSequence = errors.New("marketdata: stale or duplicate sequence")
)

type Stream struct {
	Venue string
	Channel string
	Symbol string
}

func (s Stream) valid() bool {
	return s.Venue != "" && s.Channel != "" && s.Symbol != ""
}

type streamState struct {
	last uint64
	ready bool
}

type Decision struct {
	Accepted bool
	LastSequence uint64
	ResyncRequired bool
}

type Sequencer struct {
	mu sync.Mutex
	streams map[Stream]streamState
	accepted uint64
	rejected uint64
	gaps uint64
}

func NewSequencer() *Sequencer {
	return &Sequencer{streams: make(map[Stream]streamState)}
}

// ApplySnapshot establishes an authoritative sequence watermark. A snapshot
// older than the current watermark is rejected and cannot restore readiness.
func (q *Sequencer) ApplySnapshot(stream Stream, sequence uint64) error {
	if !stream.valid() { return ErrInvalidStream }
	if sequence == 0 { return ErrInvalidSequence }
	q.mu.Lock()
	defer q.mu.Unlock()
	current := q.streams[stream]
	if current.last > sequence { q.rejected++; return ErrStaleSequence }
	q.streams[stream] = streamState{last: sequence, ready: true}
	return nil
}

// Admit accepts only the exact next delta after a valid snapshot. A gap
// invalidates that stream until a sufficiently recent snapshot is applied.
func (q *Sequencer) Admit(stream Stream, sequence uint64) Decision {
	if !stream.valid() || sequence == 0 {
		q.mu.Lock(); q.rejected++; q.mu.Unlock()
		return Decision{ResyncRequired: true}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	state, exists := q.streams[stream]
	if !exists || !state.ready {
		q.rejected++
		return Decision{LastSequence: state.last, ResyncRequired: true}
	}
	if sequence <= state.last {
		q.rejected++
		return Decision{LastSequence: state.last, ResyncRequired: true}
	}
	if sequence != state.last+1 {
		state.ready = false
		q.streams[stream] = state
		q.rejected++
		q.gaps++
		return Decision{LastSequence: state.last, ResyncRequired: true}
	}
	state.last = sequence
	q.streams[stream] = state
	q.accepted++
	return Decision{Accepted: true, LastSequence: sequence}
}

type Metrics struct { Accepted, Rejected, Gaps uint64; Streams int }

func (q *Sequencer) Metrics() Metrics {
	q.mu.Lock()
	defer q.mu.Unlock()
	return Metrics{Accepted:q.accepted, Rejected:q.rejected, Gaps:q.gaps, Streams:len(q.streams)}
}
