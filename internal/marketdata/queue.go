// Package marketdata contains transport-independent primitives for the public
// market-data gateway. It deliberately has no exchange or order capabilities.
package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull   = errors.New("market-data queue is full")
	ErrQueueClosed = errors.New("market-data queue is closed")
	ErrEmptyEvent  = errors.New("market-data event is empty")
)

// Queue is a bounded FIFO for normalized market-data events. A zero value is
// not usable; construct it with NewQueue. Close rejects new events but permits
// consumers to drain events already accepted.
type Queue[T any] struct {
	mu       sync.Mutex
	items    []T
	head     int
	size     int
	closed   bool
	dropped  uint64
	changed  chan struct{}
}

// NewQueue creates a queue with a fixed positive capacity.
func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, errors.New("market-data queue capacity must be positive")
	}
	return &Queue[T]{items: make([]T, capacity), changed: make(chan struct{})}, nil
}

// TryPush admits an event without waiting. On overflow the event is rejected
// and the dropped counter is incremented; accepted events are never overwritten.
func (q *Queue[T]) TryPush(event T) error {
	if q == nil {
		return ErrQueueClosed
	}
	var zero T
	if any(event) == nil || any(event) == any(zero) {
		// Comparable zero values are rejected without imposing comparability on T
		// by using the conservative nil-interface check below only for pointers.
		// Non-pointer value events are allowed, including their zero value.
		if any(event) == nil {
			return ErrEmptyEvent
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrQueueClosed
	}
	if q.size == len(q.items) {
		q.dropped++
		return ErrQueueFull
	}
	tail := (q.head + q.size) % len(q.items)
	q.items[tail] = event
	q.size++
	q.signalLocked()
	return nil
}

// Pop waits for an event or context cancellation. Once closed and drained it
// returns ErrQueueClosed. Cancellation never consumes an event.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if q == nil {
		return zero, ErrQueueClosed
	}
	if ctx == nil {
		return zero, errors.New("market-data queue context is nil")
	}
	for {
		q.mu.Lock()
		if q.size > 0 {
			value := q.items[q.head]
			q.items[q.head] = zero
			q.head = (q.head + 1) % len(q.items)
			q.size--
			q.mu.Unlock()
			return value, nil
		}
		if q.closed {
			q.mu.Unlock()
			return zero, ErrQueueClosed
		}
		changed := q.changed
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-changed:
		}
	}
}

// Close is idempotent, wakes blocked consumers and preserves queued events.
func (q *Queue[T]) Close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	q.signalLocked()
}

// Stats returns a consistent snapshot of queue occupancy, capacity, drops
// and closure state.
func (q *Queue[T]) Stats() (depth, capacity int, dropped uint64, closed bool) {
	if q == nil {
		return 0, 0, 0, true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.size, len(q.items), q.dropped, q.closed
}

func (q *Queue[T]) signalLocked() {
	close(q.changed)
	q.changed = make(chan struct{})
}
