// Package marketdata contains transport-independent market-data integrity gates.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidStream = errors.New("market data stream identity is incomplete")
	ErrInvalidSequence = errors.New("market data sequence must be non-negative")
	ErrSnapshotRequired = errors.New("authoritative snapshot required")
	ErrDuplicateOrStale = errors.New("duplicate or stale market data update")
	ErrSequenceGap = errors.New("market data sequence gap")
)

// Stream identifies one independently sequenced venue feed.
type Stream struct {
	Venue string
	Channel string
	Symbol string
}

func (s Stream) valid() bool {
	return s.Venue != "" && s.Channel != "" && s.Symbol != ""
}

// Admission is the result of applying an event to a stream.
type Admission uint8

const (
	Rejected Admission = iota
	SnapshotAccepted
	DeltaAccepted
)

// Sequencer requires an authoritative snapshot before deltas and invalidates
// a stream on any gap. A new snapshot is the only recovery mechanism.
type Sequencer struct {
	mu sync.Mutex
	streams map[Stream]streamState
}

type streamState struct {
	sequence int64
	ready bool
}

func NewSequencer() *Sequencer {
	return &Sequencer{streams: make(map[Stream]streamState)}
}

// Snapshot establishes the sequence baseline for exactly one stream.
func (s *Sequencer) Snapshot(stream Stream, sequence int64) (Admission, error) {
	if !stream.valid() { return Rejected, ErrInvalidStream }
	if sequence < 0 { return Rejected, ErrInvalidSequence }
	s.mu.Lock()
	defer s.mu.Unlock()
	s.streams[stream] = streamState{sequence: sequence, ready: true}
	return SnapshotAccepted, nil
}

// Delta accepts only the exact next sequence. A gap invalidates the stream;
// duplicate and stale events are rejected without changing its state.
func (s *Sequencer) Delta(stream Stream, sequence int64) (Admission, error) {
	if !stream.valid() { return Rejected, ErrInvalidStream }
	if sequence < 0 { return Rejected, ErrInvalidSequence }
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[stream]
	if !ok || !state.ready { return Rejected, ErrSnapshotRequired }
	if sequence <= state.sequence { return Rejected, ErrDuplicateOrStale }
	if state.sequence == int64(^uint64(0)>>1) || sequence != state.sequence+1 {
		state.ready = false
		s.streams[stream] = state
		return Rejected, ErrSequenceGap
	}
	state.sequence = sequence
	s.streams[stream] = state
	return DeltaAccepted, nil
}

// Ready reports whether a stream has a valid snapshot baseline.
func (s *Sequencer) Ready(stream Stream) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[stream]
	return ok && state.ready
}
