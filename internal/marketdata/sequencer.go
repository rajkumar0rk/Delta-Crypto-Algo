// Package marketdata contains bounded, fail-closed primitives for public market feeds.
package marketdata

import (
	"errors"
	"fmt"
	"math"
	"sync"
)

var (
	ErrInvalidCapacity = errors.New("marketdata: capacity and max streams must be positive")
	ErrInvalidBaseline = errors.New("marketdata: baseline requires a stream, epoch and sequence")
	ErrUnknownStream = errors.New("marketdata: stream has no baseline")
	ErrEpochNotAdvanced = errors.New("marketdata: recovery epoch must advance")
	ErrPendingEvents = errors.New("marketdata: cannot replace baseline while events are queued")
	ErrTooManyStreams = errors.New("marketdata: stream limit reached")
)

type Event struct {
	Stream   string
	Epoch    uint64
	Sequence uint64
	Payload  []byte
}

type Outcome uint8

const (
	Accepted Outcome = iota
	Duplicate
	OutOfOrder
	Gap
	Overflow
	Desynchronized
	Invalid
)

type StreamStats struct {
	Epoch       uint64
	LastSequence uint64
	Desynchronized bool
	Accepted    uint64
	Duplicates  uint64
	OutOfOrder  uint64
	Gaps        uint64
	Dropped     uint64
}

type streamState struct {
	StreamStats
}

type Sequencer struct {
	mu sync.Mutex
	capacity int
	maxStreams int
	queue []Event
	streams map[string]*streamState
}

func NewSequencer(capacity, maxStreams int) (*Sequencer, error) {
	if capacity <= 0 || maxStreams <= 0 {
		return nil, ErrInvalidCapacity
	}
	return &Sequencer{
		capacity: capacity,
		maxStreams: maxStreams,
		queue: make([]Event, 0, capacity),
		streams: make(map[string]*streamState, maxStreams),
	}, nil
}

// SetBaseline initializes a stream from a trusted REST snapshot. Recovery requires
// a strictly newer connection epoch and no undrained events from that stream.
func (s *Sequencer) SetBaseline(stream string, epoch, sequence uint64) error {
	if stream == "" || epoch == 0 || sequence == 0 {
		return ErrInvalidBaseline
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	state, exists := s.streams[stream]
	if !exists {
		if len(s.streams) >= s.maxStreams {
			return ErrTooManyStreams
		}
		s.streams[stream] = &streamState{StreamStats: StreamStats{Epoch: epoch, LastSequence: sequence}}
		return nil
	}
	if epoch <= state.Epoch {
		return ErrEpochNotAdvanced
	}
	for _, event := range s.queue {
		if event.Stream == stream {
			return ErrPendingEvents
		}
	}
	state.Epoch = epoch
	state.LastSequence = sequence
	state.Desynchronized = false
	return nil
}

func (s *Sequencer) Push(event Event) Outcome {
	if event.Stream == "" || event.Epoch == 0 || event.Sequence == 0 {
		return Invalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	state, exists := s.streams[event.Stream]
	if !exists {
		return Invalid // A snapshot baseline is mandatory before deltas.
	}
	if state.Desynchronized {
		state.Dropped++
		return Desynchronized
	}
	if event.Epoch != state.Epoch {
		state.Desynchronized = true
		state.Dropped++
		s.discardStreamLocked(event.Stream)
		return Desynchronized
	}
	if event.Sequence <= state.LastSequence {
		if event.Sequence == state.LastSequence {
			state.Duplicates++
			return Duplicate
		}
		state.OutOfOrder++
		return OutOfOrder
	}
	if state.LastSequence == math.MaxUint64 || event.Sequence != state.LastSequence+1 {
		state.Gaps++
		state.Desynchronized = true
		state.Dropped++
		s.discardStreamLocked(event.Stream)
		return Gap
	}
	if len(s.queue) >= s.capacity {
		state.Dropped++
		state.Desynchronized = true
		s.discardStreamLocked(event.Stream)
		return Overflow
	}

	event.Payload = append([]byte(nil), event.Payload...)
	s.queue = append(s.queue, event)
	state.LastSequence = event.Sequence
	state.Accepted++
	return Accepted
}

// Drain removes up to limit events in FIFO arrival order and returns detached payloads.
func (s *Sequencer) Drain(limit int) []Event {
	if limit <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit > len(s.queue) {
		limit = len(s.queue)
	}
	out := make([]Event, limit)
	copy(out, s.queue[:limit])
	for i := 0; i < limit; i++ {
		s.queue[i].Payload = nil
	}
	copy(s.queue, s.queue[limit:])
	remaining := len(s.queue) - limit
	for i := remaining; i < len(s.queue); i++ {
		s.queue[i] = Event{}
	}
	s.queue = s.queue[:remaining]
	return out
}

func (s *Sequencer) Stats(stream string) (StreamStats, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.streams[stream]
	if !ok {
		return StreamStats{}, false
	}
	return state.StreamStats, true
}

func (s *Sequencer) QueueDepth() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue)
}

func (s *Sequencer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("marketdata sequencer: streams=%d queued=%d/%d", len(s.streams), len(s.queue), s.capacity)
}

// discardStreamLocked invalidates queued deltas for a stream whose continuity
// can no longer be trusted. It preserves the relative order of other streams.
func (s *Sequencer) discardStreamLocked(stream string) {
	kept := s.queue[:0]
	for i := range s.queue {
		if s.queue[i].Stream == stream {
			s.queue[i] = Event{}
			continue
		}
		kept = append(kept, s.queue[i])
	}
	for i := len(kept); i < len(s.queue); i++ {
		s.queue[i] = Event{}
	}
	s.queue = kept
}
