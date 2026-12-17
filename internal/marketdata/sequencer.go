// Package marketdata contains transport-independent market-data integrity primitives.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrInvalidStream    = errors.New("invalid market-data stream")
	ErrInvalidSequence  = errors.New("sequence must be positive")
	ErrSnapshotRequired = errors.New("a fresh snapshot is required")
	ErrStaleSnapshot    = errors.New("snapshot is older than the observed stream watermark")
	ErrDuplicate        = errors.New("duplicate or stale market-data update")
	ErrSequenceGap      = errors.New("market-data sequence gap")
)

type StreamKey struct {
	Venue   string
	Channel string
	Symbol  string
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
	mu       sync.RWMutex
	streams  map[StreamKey]StreamState
	observed map[StreamKey]uint64
}

func NewSequencer() *Sequencer {
	return &Sequencer{
		streams:  make(map[StreamKey]StreamState),
		observed: make(map[StreamKey]uint64),
	}
}

// ApplySnapshot atomically establishes a new sequence watermark for one stream.
// A snapshot older than any sequence already observed on that stream is rejected;
// a snapshot at the observed watermark is sufficient to recover after a gap.
func (s *Sequencer) ApplySnapshot(key StreamKey, sequence uint64) error {
	if s == nil {
		return errors.New("nil sequencer")
	}
	if err := key.Validate(); err != nil {
		return err
	}
	if sequence == 0 {
		return ErrInvalidSequence
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.streams == nil {
		s.streams = make(map[StreamKey]StreamState)
	}
	if s.observed == nil {
		s.observed = make(map[StreamKey]uint64)
	}
	if watermark, ok := s.observed[key]; ok && sequence < watermark {
		return fmt.Errorf("%w: observed %d, snapshot %d", ErrStaleSnapshot, watermark, sequence)
	}
	s.streams[key] = StreamState{Synchronized: true, LastSequence: sequence}
	s.observed[key] = sequence
	return nil
}

// AdmitDelta accepts only the exact next sequence. A gap blocks further deltas
// until ApplySnapshot supplies an authoritative snapshot at or beyond the
// highest sequence observed for that stream.
func (s *Sequencer) AdmitDelta(key StreamKey, sequence uint64) error {
	if s == nil {
		return errors.New("nil sequencer")
	}
	if err := key.Validate(); err != nil {
		return err
	}
	if sequence == 0 {
		return ErrInvalidSequence
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[key]
	if !ok || !state.Synchronized {
		if sequence > s.observed[key] {
			s.observed[key] = sequence
		}
		return ErrSnapshotRequired
	}
	if sequence <= state.LastSequence {
		return ErrDuplicate
	}
	if state.LastSequence == ^uint64(0) || sequence != state.LastSequence+1 {
		state.Synchronized = false
		s.streams[key] = state
		if sequence > s.observed[key] {
			s.observed[key] = sequence
		}
		return fmt.Errorf("%w: expected %d, received %d", ErrSequenceGap, state.LastSequence+1, sequence)
	}
	state.LastSequence = sequence
	s.streams[key] = state
	s.observed[key] = sequence
	return nil
}

func (s *Sequencer) State(key StreamKey) (StreamState, bool) {
	if s == nil {
		return StreamState{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.streams[key]
	return state, ok
}
