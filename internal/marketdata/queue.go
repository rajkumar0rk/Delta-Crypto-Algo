package marketdata

import (
	"context"
	"sync"
)

// Queue is a bounded, thread-safe FIFO for market-data events. It never blocks
// producers: callers must handle a false Push result as backpressure.
type Queue[T any] struct {
	mu       sync.Mutex
	items    []T
	head     int
	capacity int
	closed   bool
	changed  chan struct{}
	dropped  uint64
}

// NewQueue creates a queue with a strictly positive maximum capacity.
func NewQueue[T any](capacity int) *Queue[T] {
	if capacity <= 0 {
		panic("marketdata: queue capacity must be positive")
	}
	return &Queue[T]{items: make([]T, 0, capacity), capacity: capacity, changed: make(chan struct{})}
}

// Push admits an event without waiting. It returns false when full or closed.
func (q *Queue[T]) Push(item T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || len(q.items)-q.head >= q.capacity {
		q.dropped++
		return false
	}
	q.items = append(q.items, item)
	q.signal()
	return true
}

// Pop waits for an event, cancellation, or closure. Buffered events are drained
// after Close; the zero value of T is returned only when no event is available.
func (q *Queue[T]) Pop(ctx context.Context) (T, bool) {
	var zero T
	for {
		q.mu.Lock()
		if q.head < len(q.items) {
			item := q.items[q.head]
			q.items[q.head] = zero
			q.head++
			if q.head == len(q.items) {
				q.items = q.items[:0]
				q.head = 0
			} else if q.head >= q.capacity/2 {
				q.items = append([]T(nil), q.items[q.head:]...)
				q.head = 0
			}
			q.mu.Unlock()
			return item, true
		}
		if q.closed {
			q.mu.Unlock()
			return zero, false
		}
		changed := q.changed
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return zero, false
		case <-changed:
		}
	}
}

// Close prevents further admission and wakes all waiting consumers.
// Existing events remain available to Pop.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		q.signal()
	}
}

// Stats returns the current depth, fixed capacity, rejected admission count,
// and closure state.
func (q *Queue[T]) Stats() (depth, capacity int, dropped uint64, closed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items) - q.head, q.capacity, q.dropped, q.closed
}

func (q *Queue[T]) signal() {
	close(q.changed)
	q.changed = make(chan struct{})
}
