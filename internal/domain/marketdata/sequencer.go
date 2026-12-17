// Package marketdata contains deterministic, venue-independent market-data admission rules.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrInvalidStream = errors.New("invalid market-data stream")
	ErrUnsynchronized = errors.New("market-data stream is not synchronized")
	ErrStaleSequence = errors.New("stale market-data sequence")
	ErrSequenceGap = errors.New("market-data sequence gap")
	ErrSequenceExhausted = errors.New("market-data sequence exhausted")
)

// StreamKey identifies one independently sequenced exchange feed.
type StreamKey struct {
	Venue   string
	Channel string
	Symbol  string
}

func (k StreamKey) Validate() error {
	for _, value := range []string{k.Venue, k.Channel, k.Symbol} {
		if value == "" || strings.TrimSpace(value) != value {
			return ErrInvalidStream
		}
		for _, r := range value {
			if r < 0x21 || r == 0x7f {
				return ErrInvalidStream
			}
		}
	}
	return nil
}

// State is a detached view of one stream's synchronization state.
type State struct {
	Synchronized bool
	Sequence     uint64
	HighWater    uint64
}

// Tracker admits snapshots and contiguous deltas. A gap invalidates the
// stream until a snapshot at or beyond every sequence already observed.
type Tracker struct {
	mu     syncMutex
	states map[StreamKey]State
}

// syncMutex is kept as an alias to make the synchronization primitive explicit.
type syncMutex struct { lock chan struct{} }

func (m *syncMutex) Lock() {
	if m.lock == nil { m.lock = make(chan struct{}, 1) }
	m.lock <- struct{}{}
}
func (m *syncMutex) Unlock() { <-m.lock }

// NewTracker returns an empty tracker.
func NewTracker() *Tracker { return &Tracker{states: make(map[StreamKey]State)} }

func (t *Tracker) ensure() {
	if t.states == nil { t.states = make(map[StreamKey]State) }
}

func (t *Tracker) Snapshot(key StreamKey, sequence uint64) error {
	if err := key.Validate(); err != nil { return err }
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensure()
	state := t.states[key]
	if state.Synchronized && sequence < state.Sequence {
		return fmt.Errorf("%w: snapshot %d behind current %d", ErrStaleSequence, sequence, state.Sequence)
	}
	if sequence < state.HighWater {
		return fmt.Errorf("%w: snapshot %d behind observed %d", ErrStaleSequence, sequence, state.HighWater)
	}
	state.Synchronized = true
	state.Sequence = sequence
	state.HighWater = sequence
	t.states[key] = state
	return nil
}

// Delta admits exactly the next sequence. Any discontinuity fails closed,
// records the highest observed sequence and requires an authoritative snapshot.
func (t *Tracker) Delta(key StreamKey, sequence uint64) error {
	if err := key.Validate(); err != nil { return err }
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensure()
	state := t.states[key]
	if sequence > state.HighWater { state.HighWater = sequence }
	if !state.Synchronized {
		t.states[key] = state
		return ErrUnsynchronized
	}
	if sequence <= state.Sequence {
		t.states[key] = state
		return ErrStaleSequence
	}
	if state.Sequence == ^uint64(0) {
		state.Synchronized = false
		t.states[key] = state
		return ErrSequenceExhausted
	}
	if sequence != state.Sequence+1 {
		state.Synchronized = false
		t.states[key] = state
		return ErrSequenceGap
	}
	state.Sequence = sequence
	t.states[key] = state
	return nil
}

func (t *Tracker) State(key StreamKey) (State, bool) {
	if key.Validate() != nil { return State{}, false }
	t.mu.Lock()
	defer t.mu.Unlock()
	state, ok := t.states[key]
	return state, ok
}
