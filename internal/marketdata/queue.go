// Package marketdata contains bounded, venue-neutral market-data ingress primitives.
package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull = errors.New("market-data ingress queue is full")
	ErrQueueClosed = errors.New("market-data ingress queue is closed")
)

// Queue is a bounded FIFO. Producers never wait for capacity; overload is explicit.
type Queue[T any] struct {
	mu sync.Mutex
	items []T
	head int
	size int
	closed bool
	wake chan struct{}
	done chan struct{}
	accepted uint64
	dropped uint64
}

// QueueStats is a point-in-time, internally consistent queue snapshot.
type QueueStats struct {
	Capacity int
	Depth int
	Accepted uint64
	Dropped uint64
	Closed bool
}

func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, errors.New("market-data queue capacity must be positive")
	}
	return &Queue[T]{items: make([]T, capacity), wake: make(chan struct{}, 1), done: make(chan struct{})}, nil
}

// TryPush admits an event without blocking. A full queue drops the incoming event.
func (q *Queue[T]) TryPush(value T) error {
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
	q.items[tail] = value
	q.size++
	q.accepted++
	select { case q.wake <- struct{}{}: default: }
	return nil
}

// Pop waits for an event or cancellation. Close drains already accepted events.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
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
		closed := q.closed
		q.mu.Unlock()
		if closed { return zero, ErrQueueClosed }
		select {
		case <-ctx.Done(): return zero, ctx.Err()
		case <-q.wake:
		case <-q.done: // Re-check the queue so buffered events are drained first.
		}
	}
}

// Close is idempotent and wakes blocked consumers. No new events are admitted.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	close(q.done)
	select { case q.wake <- struct{}{}: default: }
}

func (q *Queue[T]) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{Capacity: len(q.items), Depth: q.size, Accepted: q.accepted, Dropped: q.dropped, Closed: q.closed}
}
