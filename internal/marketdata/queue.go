package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrFull   = errors.New("market data queue is full")
	ErrClosed = errors.New("market data queue is closed")
)

// Queue is a bounded FIFO for normalized public market events.
// Push never blocks: callers must treat ErrFull as data loss and trigger
// the gateway's resynchronization policy rather than silently dropping data.
type Queue[T any] struct {
	mu       sync.Mutex
	items    []T
	capacity int
	closed   bool
	notify   chan struct{}
	dropped  uint64
}

// NewQueue creates a queue with a strictly positive capacity.
func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, errors.New("queue capacity must be positive")
	}
	return &Queue[T]{capacity: capacity, notify: make(chan struct{})}, nil
}

// Push appends an event or returns immediately when the queue is full.
func (q *Queue[T]) Push(item T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrClosed
	}
	if len(q.items) == q.capacity {
		q.dropped++
		return ErrFull
	}
	q.items = append(q.items, item)
	q.wakeLocked()
	return nil
}

// Pop waits for an event, cancellation, or closure. Events already admitted
// are drained before ErrClosed is returned.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if ctx == nil {
		return zero, errors.New("context must not be nil")
	}
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			item := q.items[0]
			var empty T
			q.items[0] = empty
			q.items = q.items[1:]
			q.mu.Unlock()
			return item, nil
		}
		if q.closed {
			q.mu.Unlock()
			return zero, ErrClosed
		}
		notify := q.notify
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-notify:
		}
	}
}

// Close prevents future admission and wakes all waiting consumers.
// It is safe to call more than once.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	q.wakeLocked()
}

// Stats returns a consistent snapshot of queue depth, capacity and drops.
func (q *Queue[T]) Stats() (depth, capacity int, dropped uint64, closed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items), q.capacity, q.dropped, q.closed
}

func (q *Queue[T]) wakeLocked() {
	close(q.notify)
	q.notify = make(chan struct{})
}
