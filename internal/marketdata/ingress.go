// Package marketdata contains bounded, deterministic public-feed primitives.
// It has no credentials, private channels, or order execution capabilities.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidEvent = errors.New("invalid market-data event")
	ErrDesynchronized = errors.New("market-data stream requires a fresh snapshot")
	ErrQueueFull = errors.New("market-data queue full")
)

type Event struct {
	Stream string
	Sequence uint64
	Payload []byte
}

type Stats struct {
	Accepted uint64
	DuplicateOrStale uint64
	Gaps uint64
	QueueFull uint64
	Desynchronized uint64
}

type streamState struct {
	last uint64
	initialized bool
	desynchronized bool
}

// Ingress enforces contiguous per-stream sequences before admitting immutable
// event copies to a bounded FIFO. A gap invalidates only that stream's queued
// events; callers must obtain a fresh snapshot before resuming that stream.
type Ingress struct {
	mu sync.Mutex
	capacity int
	queue []Event
	states map[string]streamState
	stats Stats
}

func NewIngress(capacity int) (*Ingress, error) {
	if capacity < 1 { return nil, ErrInvalidEvent }
	return &Ingress{capacity: capacity, states: make(map[string]streamState)}, nil
}

func (q *Ingress) Push(e Event) error {
	if e.Stream == "" || e.Sequence == 0 || len(e.Payload) == 0 { return ErrInvalidEvent }
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.states[e.Stream]
	if s.desynchronized { return ErrDesynchronized }
	if s.initialized {
		if e.Sequence <= s.last { q.stats.DuplicateOrStale++; return ErrInvalidEvent }
		if s.last == ^uint64(0) || e.Sequence != s.last+1 {
			s.desynchronized = true
			q.states[e.Stream] = s
			q.removeStream(e.Stream)
			q.stats.Gaps++
			q.stats.Desynchronized++
			return ErrDesynchronized
		}
	}
	if len(q.queue) >= q.capacity {
		q.stats.QueueFull++
		return ErrQueueFull
	}
	copyPayload := append([]byte(nil), e.Payload...)
	q.queue = append(q.queue, Event{Stream:e.Stream, Sequence:e.Sequence, Payload:copyPayload})
	s.last, s.initialized = e.Sequence, true
	q.states[e.Stream] = s
	q.stats.Accepted++
	return nil
}

// Recover installs a snapshot watermark and clears the stream's desynchronized
// state. Events at or below the watermark are stale and cannot be replayed.
func (q *Ingress) Recover(stream string, watermark uint64) error {
	if stream == "" || watermark == 0 { return ErrInvalidEvent }
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.states[stream]
	if s.initialized && watermark < s.last { return ErrInvalidEvent }
	q.removeStream(stream)
	q.states[stream] = streamState{last:watermark, initialized:true}
	return nil
}

func (q *Ingress) removeStream(stream string) {
	out := q.queue[:0]
	for _, e := range q.queue {
		if e.Stream != stream { out = append(out, e) }
	}
	for i := len(out); i < len(q.queue); i++ { q.queue[i] = Event{} }
	q.queue = out
}

// Pop returns the next event with detached payload storage.
func (q *Ingress) Pop() (Event, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.queue) == 0 { return Event{}, false }
	e := q.queue[0]
	copy(q.queue, q.queue[1:])
	q.queue[len(q.queue)-1] = Event{}
	q.queue = q.queue[:len(q.queue)-1]
	e.Payload = append([]byte(nil), e.Payload...)
	return e, true
}

func (q *Ingress) Stats() Stats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.stats
}
