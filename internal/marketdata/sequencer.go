// Package marketdata contains transport-independent market-data integrity primitives.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrInvalidStream = errors.New("invalid market-data stream")
	ErrInvalidSequence = errors.New("sequence must be positive")
	ErrSnapshotRequired = errors.New("a fresh snapshot is required")
	ErrDuplicate = errors.New("duplicate or stale market-data update")
	ErrSequenceGap = errors.New("market-data sequence gap")
)

type StreamKey struct {
	Venue string
	Channel string
	Symbol string
}

func (k StreamKey) Validate() error {
	if strings.TrimSpace(k.Venue) == "" || strings.TrimSpace(k.Channel) == "" || strings.TrimSpace(k.Symbol) == "" {
		return ErrInvalidStream
	}
	if k.Venue != strings.TrimSpace(k.Venue) || k.Channel != strings.TrimSpace(k.Channel) || k.Symbol != strings.TrimSpace(k.Symbol) {
		return ErrInvalidStream
	}
	return nil
}

type StreamState struct {
	Synchronized bool
	LastSequence uint64
}

type Sequencer struct {
	mu sync.RWMutex
	streams map[StreamKey]StreamState
}

func NewSequencer() *Sequencer {
	return &Sequencer{streams: make(map[StreamKey]StreamState)}
}

// ApplySnapshot atomically establishes a new sequence watermark for one stream.
// A snapshot is the only operation that can recover a stream after a gap.
func (s *Sequencer) ApplySnapshot(key StreamKey, sequence uint64) error {
	if s == nil { return errors.New("nil sequencer") }
	if err := key.Validate(); err != nil { return err }
	if sequence == 0 { return ErrInvalidSequence }
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams == nil { s.streams = make(map[StreamKey]StreamState) }
	s.streams[key] = StreamState{Synchronized:true, LastSequence:sequence}
	return nil
}

// AdmitDelta accepts only the exact next sequence. A gap permanently blocks
// deltas until ApplySnapshot supplies a new authoritative watermark.
func (s *Sequencer) AdmitDelta(key StreamKey, sequence uint64) error {
	if s == nil { return errors.New("nil sequencer") }
	if err := key.Validate(); err != nil { return err }
	if sequence == 0 { return ErrInvalidSequence }
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[key]
	if !ok || !state.Synchronized { return ErrSnapshotRequired }
	if sequence <= state.LastSequence { return ErrDuplicate }
	if state.LastSequence == ^uint64(0) || sequence != state.LastSequence+1 {
		state.Synchronized = false
		s.streams[key] = state
		return fmt.Errorf("%w: expected %d, received %d", ErrSequenceGap, state.LastSequence+1, sequence)
	}
	state.LastSequence = sequence
	s.streams[key] = state
	return nil
}

func (s *Sequencer) State(key StreamKey) (StreamState, bool) {
	if s == nil { return StreamState{}, false }
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.streams[key]
	return state, ok
}
