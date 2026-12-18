package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull = errors.New("marketdata: bounded queue is full")
	ErrQueueClosed = errors.New("marketdata: bounded queue is closed")
	ErrInvalidCapacity = errors.New("marketdata: queue capacity must be positive")
)

// BoundedQueue is a non-blocking multi-producer, multi-consumer FIFO.
// It owns its storage and never grows beyond its configured capacity.
type BoundedQueue[T any] struct {
	mu sync.Mutex
	items []T
	head int
	capacity int
	closed bool
	changed chan struct{}
	accepted uint64
	rejected uint64
}

type QueueStats struct {
	Capacity int
	Depth int
	Accepted uint64
	Rejected uint64
	Closed bool
}

func NewBoundedQueue[T any](capacity int) (*BoundedQueue[T], error) {
	if capacity <= 0 { return nil, ErrInvalidCapacity }
	return &BoundedQueue[T]{items: make([]T, 0, capacity), capacity: capacity, changed: make(chan struct{})}, nil
}

// signal wakes all consumers waiting for either data or closure.
func (q *BoundedQueue[T]) signal() {
	close(q.changed)
	q.changed = make(chan struct{})
}

// TryPush never waits for capacity. Rejected values are not retained.
func (q *BoundedQueue[T]) TryPush(value T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return ErrQueueClosed }
	if len(q.items)-q.head >= q.capacity {
		q.rejected++
		return ErrQueueFull
	}
	q.items = append(q.items, value)
	q.accepted++
	q.signal()
	return nil
}

// Pop waits for an item or context cancellation. After Close, accepted items
// remain readable; ErrQueueClosed is returned only after the queue is drained.
func (q *BoundedQueue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if ctx == nil { return zero, errors.New("marketdata: nil context") }
	for {
		q.mu.Lock()
		if q.head < len(q.items) {
			value := q.items[q.head]
			q.items[q.head] = zero
			q.head++
			if q.head == len(q.items) {
				q.items = q.items[:0]
				q.head = 0
			} else if q.head >= q.capacity && q.head*2 >= len(q.items) {
				q.items = append([]T(nil), q.items[q.head:]...)
				q.head = 0
			}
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

// Close is idempotent and wakes all blocked consumers.
func (q *BoundedQueue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	q.signal()
}

func (q *BoundedQueue[T]) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{Capacity:q.capacity, Depth:len(q.items)-q.head, Accepted:q.accepted, Rejected:q.rejected, Closed:q.closed}
}
