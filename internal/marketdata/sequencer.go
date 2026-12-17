// Package marketdata contains fail-closed primitives for normalized public
// market-data streams. It deliberately has no exchange or order dependencies.
package marketdata

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrInvalidStream = errors.New("marketdata: stream key is required")
	ErrInvalidSequence = errors.New("marketdata: sequence must be positive")
	ErrSnapshotRequired = errors.New("marketdata: authoritative snapshot required")
	ErrDuplicateOrStale = errors.New("marketdata: duplicate or stale sequence")
	ErrSequenceGap = errors.New("marketdata: sequence gap; stream invalidated")
)

// Sequencer tracks independent exchange sequence domains. A stream becomes
// usable only after a snapshot, and every subsequent delta must be contiguous.
type Sequencer struct {
	mu sync.Mutex
	streams map[string]streamState
}

type streamState struct {
	sequence uint64
	valid bool
}

// NewSequencer constructs an empty, fail-closed sequence tracker.
func NewSequencer() *Sequencer {
	return &Sequencer{streams: make(map[string]streamState)}
}

// ApplySnapshot establishes a new authoritative baseline for one stream.
// Snapshot replacement is explicit and may recover an invalidated stream.
func (s *Sequencer) ApplySnapshot(stream string, sequence uint64) error {
	if stream == "" { return ErrInvalidStream }
	if sequence == 0 { return ErrInvalidSequence }
	s.mu.Lock()
	defer s.mu.Unlock()
	s.streams[stream] = streamState{sequence: sequence, valid: true}
	return nil
}

// AdmitDelta admits only the exact next sequence. A gap invalidates the
// stream; no later delta is admitted until ApplySnapshot succeeds.
func (s *Sequencer) AdmitDelta(stream string, sequence uint64) error {
	if stream == "" { return ErrInvalidStream }
	if sequence == 0 { return ErrInvalidSequence }
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[stream]
	if !ok || !state.valid { return ErrSnapshotRequired }
	if sequence <= state.sequence { return ErrDuplicateOrStale }
	if state.sequence == ^uint64(0) || sequence != state.sequence+1 {
		state.valid = false
		s.streams[stream] = state
		return fmt.Errorf("%w: expected %d, received %d", ErrSequenceGap, state.sequence+1, sequence)
	}
	state.sequence = sequence
	s.streams[stream] = state
	return nil
}

// State returns the last observed sequence and whether deltas may be admitted.
func (s *Sequencer) State(stream string) (sequence uint64, valid bool, exists bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, exists := s.streams[stream]
	return state.sequence, state.valid, exists
}
