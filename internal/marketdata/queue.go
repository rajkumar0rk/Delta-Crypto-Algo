// Package marketdata contains bounded, non-blocking primitives for market-data ingress.
package marketdata

import "sync"

// Queue is a bounded FIFO. Producers never block: a full queue rejects the
// incoming event so callers can count the loss and trigger resynchronization.
type Queue[T any] struct {
	mu sync.Mutex
	items []T
	head int
	size int
	closed bool
	dropped uint64
}

func NewQueue[T any](capacity int) *Queue[T] {
	if capacity < 1 { panic("marketdata: queue capacity must be positive") }
	return &Queue[T]{items: make([]T, capacity)}
}

// TryPush returns false when the queue is full or closed.
func (q *Queue[T]) TryPush(v T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || q.size == len(q.items) {
		if !q.closed { q.dropped++ }
		return false
	}
	idx := (q.head + q.size) % len(q.items)
	q.items[idx] = v
	q.size++
	return true
}

// TryPop removes the oldest item. The boolean is false when empty.
func (q *Queue[T]) TryPop() (T, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var zero T
	if q.size == 0 { return zero, false }
	v := q.items[q.head]
	q.items[q.head] = zero
	q.head = (q.head + 1) % len(q.items)
	q.size--
	return v, true
}

// Close rejects future writes while allowing already queued items to drain.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
}

func (q *Queue[T]) Len() int {
	q.mu.Lock(); defer q.mu.Unlock()
	return q.size
}

func (q *Queue[T]) Dropped() uint64 {
	q.mu.Lock(); defer q.mu.Unlock()
	return q.dropped
}

func (q *Queue[T]) Closed() bool {
	q.mu.Lock(); defer q.mu.Unlock()
	return q.closed
}
