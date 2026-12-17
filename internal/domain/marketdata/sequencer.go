// Package marketdata contains venue-independent market stream integrity primitives.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrInvalidStream = errors.New("invalid market data stream")
	ErrUnsynchronized = errors.New("market data stream is not synchronized")
	ErrStale = errors.New("stale market data sequence")
	ErrGap = errors.New("market data sequence gap")
	ErrSequenceExhausted = errors.New("market data sequence exhausted")
)

type Stream struct {
	Venue string
	Channel string
	Symbol string
}

func (s Stream) Validate() error {
	if strings.TrimSpace(s.Venue) != s.Venue || s.Venue == "" ||
		strings.TrimSpace(s.Channel) != s.Channel || s.Channel == "" ||
		strings.TrimSpace(s.Symbol) != s.Symbol || s.Symbol == "" {
		return ErrInvalidStream
	}
	return nil
}

type State struct {
	Synchronized bool
	LastSequence uint64
	HighWatermark uint64
}

type Sequencer struct {
	mu sync.Mutex
	streams map[Stream]State
}

func NewSequencer() *Sequencer {
	return &Sequencer{streams: make(map[Stream]State)}
}

// Snapshot establishes a stream baseline. A snapshot older than any observed
// sequence is rejected; an equal-sequence snapshot may recover a detected gap.
func (q *Sequencer) Snapshot(stream Stream, sequence uint64) error {
	if err := stream.Validate(); err != nil { return fmt.Errorf("%w: %v", ErrInvalidStream, err) }
	q.mu.Lock()
	defer q.mu.Unlock()
	state := q.streams[stream]
	if sequence < state.HighWatermark { return ErrStale }
	state.LastSequence = sequence
	state.HighWatermark = sequence
	state.Synchronized = true
	q.streams[stream] = state
	return nil
}

// Delta admits only the next contiguous sequence. A gap invalidates the stream
// and retains the highest observed sequence until a sufficiently new snapshot.
func (q *Sequencer) Delta(stream Stream, sequence uint64) error {
	if err := stream.Validate(); err != nil { return fmt.Errorf("%w: %v", ErrInvalidStream, err) }
	q.mu.Lock()
	defer q.mu.Unlock()
	state, ok := q.streams[stream]
	if !ok || !state.Synchronized { return ErrUnsynchronized }
	if sequence <= state.HighWatermark { return ErrStale }
	if state.LastSequence == ^uint64(0) { state.Synchronized = false; q.streams[stream] = state; return ErrSequenceExhausted }
	if sequence != state.LastSequence+1 {
		state.HighWatermark = sequence
		state.Synchronized = false
		q.streams[stream] = state
		return ErrGap
	}
	state.LastSequence = sequence
	state.HighWatermark = sequence
	q.streams[stream] = state
	return nil
}

func (q *Sequencer) State(stream Stream) (State, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	state, ok := q.streams[stream]
	return state, ok
}
