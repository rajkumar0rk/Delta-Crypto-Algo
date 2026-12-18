package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull = errors.New("market-data queue is full")
	ErrQueueClosed = errors.New("market-data queue is closed")
	ErrInvalidCapacity = errors.New("market-data queue capacity must be positive")
	ErrNilContext = errors.New("context must not be nil")
)

// Queue is a bounded FIFO for normalized events. Push never waits for a consumer.
type Queue[T any] struct {
	mu sync.Mutex
	items []T
	head int
	capacity int
	closed bool
	wake chan struct{}
	done chan struct{}
	accepted uint64
	rejected uint64
}

func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 { return nil, ErrInvalidCapacity }
	return &Queue[T]{items: make([]T, 0, capacity), capacity: capacity, wake: make(chan struct{}, 1), done: make(chan struct{})}, nil
}

// Push either admits the event immediately or reports explicit backpressure.
func (q *Queue[T]) Push(event T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return ErrQueueClosed }
	depth := len(q.items) - q.head
	if depth == q.capacity {
		q.rejected++
		return ErrQueueFull
	}
	// Reclaim consumed prefix before appending, keeping storage bounded by capacity.
	if q.head > 0 {
		copy(q.items, q.items[q.head:])
		q.items = q.items[:depth]
		q.head = 0
	}
	q.items = append(q.items, event)
	q.accepted++
	select { case q.wake <- struct{}{}: default: }
	return nil
}

// Pop waits for data or cancellation. Close preserves and drains accepted events.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if ctx == nil { return zero, ErrNilContext }
	for {
		q.mu.Lock()
		if q.head < len(q.items) {
			event := q.items[q.head]
			q.items[q.head] = zero
			q.head++
			if q.head == len(q.items) {
				q.items = q.items[:0]
				q.head = 0
			}
			q.mu.Unlock()
			return event, nil
		}
		if q.closed {
			q.mu.Unlock()
			return zero, ErrQueueClosed
		}
		q.mu.Unlock()
		select {
		case <-ctx.Done(): return zero, ctx.Err()
		case <-q.done:
		case <-q.wake:
		}
	}
}

// Close is idempotent and wakes all blocked consumers.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	close(q.done)
}

// Stats returns a consistent pressure and lifecycle snapshot.
func (q *Queue[T]) Stats() (depth, capacity int, accepted, rejected uint64, closed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)-q.head, q.capacity, q.accepted, q.rejected, q.closed
}
