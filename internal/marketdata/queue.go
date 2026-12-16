package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrQueueFull   = errors.New("market-data queue is full")
	ErrQueueClosed = errors.New("market-data queue is closed")
)

// Queue is a bounded, concurrency-safe FIFO for normalized market-data events.
// It never blocks producers: overload is explicit so the gateway can mark the
// affected stream unhealthy and request a fresh snapshot instead of hiding lag.
type Queue struct {
	mu     sync.Mutex
	items  []Event
	head   int
	size   int
	closed bool
}

// NewQueue creates a queue with a strictly positive capacity.
func NewQueue(capacity int) (*Queue, error) {
	if capacity <= 0 {
		return nil, errors.New("market-data queue capacity must be positive")
	}
	return &Queue{items: make([]Event, capacity)}, nil
}

// Push appends a detached event or returns immediately when the queue is full.
func (q *Queue) Push(event Event) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return ErrQueueClosed
	}
	if q.size == len(q.items) {
		return ErrQueueFull
	}
	tail := (q.head + q.size) % len(q.items)
	q.items[tail] = event.Clone()
	q.size++
	return nil
}

// Pop removes the oldest event. The boolean is false when no event is available.
// A closed queue remains drainable; after draining, Pop returns false.
func (q *Queue) Pop() (Event, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.size == 0 {
		return Event{}, false
	}
	event := q.items[q.head]
	q.items[q.head] = Event{}
	q.head = (q.head + 1) % len(q.items)
	q.size--
	return event, true
}

// Close prevents future pushes while allowing already accepted events to drain.
func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
}

// Len returns the number of queued events.
func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.size
}

// Capacity returns the immutable queue capacity.
func (q *Queue) Capacity() int {
	return len(q.items)
}
