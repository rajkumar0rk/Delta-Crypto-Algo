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
)

// Queue is a bounded FIFO for transferring normalized market events between
// feed readers and downstream consumers. Push never blocks on a consumer.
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

// NewQueue creates a queue with a fixed maximum number of pending events.
func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}
	return &Queue[T]{
		items: make([]T, 0, capacity),
		capacity: capacity,
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}, nil
}

// Push admits an event immediately or reports backpressure/closure.
func (q *Queue[T]) Push(event T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrQueueClosed
	}
	if len(q.items) == q.capacity {
		q.rejected++
		return ErrQueueFull
	}
	q.items = append(q.items, event)
	q.accepted++
	select { case q.wake <- struct{}{}: default: }
	return nil
}

// Pop waits for an event or context cancellation. Accepted events are drained
// before ErrQueueClosed is returned after Close.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if ctx == nil { return zero, errors.New("context must not be nil") }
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
		case <-q.done: // Re-check the queue so buffered events drain first.
		case <-q.wake:
		}
	}
}

// Close is idempotent and wakes blocked consumers without discarding events.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	close(q.done)
}

// Stats returns a consistent snapshot of queue pressure counters.
func (q *Queue[T]) Stats() (depth, capacity int, accepted, rejected uint64, closed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)-q.head, q.capacity, q.accepted, q.rejected, q.closed
}
