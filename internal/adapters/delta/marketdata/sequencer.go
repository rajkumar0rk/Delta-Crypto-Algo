// Package marketdata contains bounded, deterministic admission primitives for
// public exchange market-data streams. It does not submit orders or access credentials.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidSequence = errors.New("marketdata: sequence must be positive")
	ErrUninitialized   = errors.New("marketdata: stream has no snapshot")
	ErrDuplicate      = errors.New("marketdata: duplicate sequence")
	ErrStale          = errors.New("marketdata: stale sequence")
	ErrGap            = errors.New("marketdata: sequence gap; snapshot required")
	ErrDesynchronized = errors.New("marketdata: stream is desynchronized")
)

// Sequencer admits only contiguous updates after an authoritative snapshot.
// A gap permanently blocks updates until ResetFromSnapshot succeeds.
type Sequencer struct {
	mu       sync.Mutex
	last     uint64
	ready    bool
}

func (s *Sequencer) Admit(sequence uint64) error {
	if sequence == 0 {
		return ErrInvalidSequence
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.ready {
		if s.last == 0 {
			return ErrUninitialized
		}
		return ErrDesynchronized
	}
	if sequence == s.last {
		return ErrDuplicate
	}
	if sequence < s.last {
		return ErrStale
	}
	if s.last == ^uint64(0) || sequence != s.last+1 {
		s.ready = false
		return ErrGap
	}
	s.last = sequence
	return nil
}

// ResetFromSnapshot establishes a new sequence baseline. Older or equal
// snapshots are rejected so a delayed snapshot cannot roll state backwards.
func (s *Sequencer) ResetFromSnapshot(sequence uint64) error {
	if sequence == 0 {
		return ErrInvalidSequence
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ready && sequence <= s.last {
		return ErrStale
	}
	if !s.ready && s.last != 0 && sequence <= s.last {
		return ErrStale
	}
	s.last = sequence
	s.ready = true
	return nil
}

// State returns a consistent, read-only view for diagnostics.
func (s *Sequencer) State() (last uint64, synchronized bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.ready
}
