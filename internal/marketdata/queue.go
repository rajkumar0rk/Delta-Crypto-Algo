// Package marketdata contains bounded primitives for the market-data gateway.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrFull   = errors.New("market-data queue full")
	ErrClosed = errors.New("market-data queue closed")
	ErrInvalidCapacity = errors.New("market-data queue capacity must be positive")
)

// Queue is a bounded FIFO. Push never blocks: when full it rejects the newest
// item and increments Dropped, preserving already-buffered market events.
type Queue[T any] struct {
	mu sync.Mutex
	buf []T
	head, size int
	closed bool
	dropped uint64
}

// NewQueue creates a queue with a fixed positive capacity.
func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}
	return &Queue[T]{buf: make([]T, capacity)}, nil
}

// Push appends v unless the queue is closed or full.
func (q *Queue[T]) Push(v T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrClosed
	}
	if q.size == len(q.buf) {
		q.dropped++
		return ErrFull
	}
	tail := (q.head + q.size) % len(q.buf)
	q.buf[tail] = v
	q.size++
	return nil
}

// Drain removes up to limit oldest values. A non-positive limit drains none.
func (q *Queue[T]) Drain(limit int) []T {
	q.mu.Lock()
	defer q.mu.Unlock()
	if limit <= 0 || q.size == 0 {
		return nil
	}
	if limit > q.size {
		limit = q.size
	}
	out := make([]T, limit)
	for i := range out {
		out[i] = q.buf[q.head]
		var zero T
		q.buf[q.head] = zero // release references promptly
		q.head = (q.head + 1) % len(q.buf)
		q.size--
	}
	return out
}

// Discard atomically removes every queued item and clears references. It is
// intended for invalidating buffered deltas after a sequence gap or feed reset.
// It does not close the queue and does not count intentional invalidation as
// overflow loss. The returned count is the number of items invalidated.
func (q *Queue[T]) Discard() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	count := q.size
	var zero T
	for i := 0; i < count; i++ {
		q.buf[(q.head+i)%len(q.buf)] = zero
	}
	q.head = 0
	q.size = 0
	return count
}

// Close prevents future pushes. Buffered values remain drainable.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
}

// Stats returns a consistent queue snapshot.
func (q *Queue[T]) Stats() (depth, capacity int, dropped uint64, closed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.size, len(q.buf), q.dropped, q.closed
}
