// Package marketdata contains transport-independent primitives for the M3 gateway.
package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrFull = errors.New("market data queue is full")
	ErrClosed = errors.New("market data queue is closed")
)

// Event is an owned copy of a normalized market-data message.
type Event struct {
	Venue string
	Channel string
	Symbol string
	Sequence uint64
	Payload []byte
}

// Clone returns an event whose payload is independent of the original.
func (e Event) Clone() Event {
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}

// Queue is a bounded, non-blocking producer queue with context-aware consumers.
// Close rejects new events but allows already accepted events to drain.
type Queue struct {
	mu sync.Mutex
	items []Event
	head int
	size int
	closed bool
	changed chan struct{}
	accepted uint64
	delivered uint64
	rejectedFull uint64
}

type QueueStats struct {
	Capacity int
	Depth int
	Accepted uint64
	Delivered uint64
	RejectedFull uint64
	Closed bool
}

func NewQueue(capacity int) (*Queue, error) {
	if capacity < 1 { return nil, errors.New("queue capacity must be positive") }
	return &Queue{items: make([]Event, capacity), changed: make(chan struct{})}, nil
}

// signalLocked broadcasts a state change to every waiting consumer.
func (q *Queue) signalLocked() {
	close(q.changed)
	q.changed = make(chan struct{})
}

// Publish never waits for capacity. The event is copied before ownership transfers.
func (q *Queue) Publish(event Event) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return ErrClosed }
	if q.size == len(q.items) { q.rejectedFull++; return ErrFull }
	index := (q.head + q.size) % len(q.items)
	q.items[index] = event.Clone()
	q.size++
	q.accepted++
	q.signalLocked()
	return nil
}

// Next returns the oldest accepted event, waiting until one arrives, the queue
// is closed and drained, or the caller's context is canceled.
func (q *Queue) Next(ctx context.Context) (Event, error) {
	if ctx == nil { return Event{}, errors.New("context must not be nil") }
	for {
		q.mu.Lock()
		if q.size > 0 {
			event := q.items[q.head]
			q.items[q.head] = Event{}
			q.head = (q.head + 1) % len(q.items)
			q.size--
			q.delivered++
			q.signalLocked()
			q.mu.Unlock()
			return event, nil
		}
		if q.closed { q.mu.Unlock(); return Event{}, ErrClosed }
		changed := q.changed
		q.mu.Unlock()
		select {
		case <-ctx.Done(): return Event{}, ctx.Err()
		case <-changed:
		}
	}
}

// Close is idempotent and wakes all blocked consumers. Pending events remain readable.
func (q *Queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	q.signalLocked()
}

func (q *Queue) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{Capacity:len(q.items), Depth:q.size, Accepted:q.accepted,
		Delivered:q.delivered, RejectedFull:q.rejectedFull, Closed:q.closed}
}
