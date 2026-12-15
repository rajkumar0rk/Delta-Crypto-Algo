// Package marketdata provides fail-closed admission primitives for exchange feeds.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidStream = errors.New("marketdata: stream id is empty")
	ErrUninitialized = errors.New("marketdata: stream has no snapshot baseline")
	ErrDesynchronized = errors.New("marketdata: stream is desynchronized")
	ErrDuplicate = errors.New("marketdata: duplicate or stale sequence")
	ErrGap = errors.New("marketdata: sequence gap")
	ErrCapacity = errors.New("marketdata: stream capacity reached")
	ErrSequenceOverflow = errors.New("marketdata: sequence overflow")
)

// Admission is the outcome of applying a feed event to a stream.
type Admission uint8

const (
	Accepted Admission = iota
	RejectedDuplicate
	RejectedGap
	RejectedDesynchronized
)

// StreamState is a detached diagnostic view. It contains no mutable internals.
type StreamState struct {
	Sequence uint64
	Ready    bool
}

// Sequencer validates contiguous per-stream event sequences. A gap latches the
// stream closed until a newer authoritative snapshot establishes a baseline.
type Sequencer struct {
	mu sync.Mutex
	streams map[string]StreamState
	maxStreams int
}

func NewSequencer(maxStreams int) (*Sequencer, error) {
	if maxStreams < 1 {
		return nil, ErrCapacity
	}
	return &Sequencer{streams: make(map[string]StreamState), maxStreams: maxStreams}, nil
}

// ApplySnapshot establishes/re-establishes a baseline. Existing streams may only
// move forward; equal or older snapshots cannot silently heal a gap.
func (s *Sequencer) ApplySnapshot(stream string, sequence uint64) error {
	if stream == "" { return ErrInvalidStream }
	s.mu.Lock()
	defer s.mu.Unlock()
	old, exists := s.streams[stream]
	if !exists && len(s.streams) >= s.maxStreams { return ErrCapacity }
	if exists && sequence <= old.Sequence { return ErrDuplicate }
	s.streams[stream] = StreamState{Sequence: sequence, Ready: true}
	return nil
}

// Admit returns Accepted only for the exact next sequence on a synchronized
// stream. Sequence gaps latch desynchronization; callers must discard the event
// and request a fresh snapshot rather than applying partial state.
func (s *Sequencer) Admit(stream string, sequence uint64) (Admission, error) {
	if stream == "" { return RejectedDesynchronized, ErrInvalidStream }
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[stream]
	if !ok { return RejectedDesynchronized, ErrUninitialized }
	if !state.Ready { return RejectedDesynchronized, ErrDesynchronized }
	if sequence <= state.Sequence { return RejectedDuplicate, ErrDuplicate }
	if state.Sequence == ^uint64(0) { state.Ready = false; s.streams[stream] = state; return RejectedDesynchronized, ErrSequenceOverflow }
	if sequence != state.Sequence+1 {
		state.Ready = false
		s.streams[stream] = state
		return RejectedGap, ErrGap
	}
	state.Sequence = sequence
	s.streams[stream] = state
	return Accepted, nil
}

func (s *Sequencer) State(stream string) (StreamState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[stream]
	return state, ok
}
