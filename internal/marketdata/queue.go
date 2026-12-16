// Package marketdata contains bounded primitives for the public market-data gateway.
package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull = errors.New("market-data queue is full")
	ErrQueueClosed = errors.New("market-data queue is closed")
)

// Queue is a bounded FIFO. Push never blocks; Close prevents new writes while
// allowing consumers to drain items already accepted.
type Queue[T any] struct {
	mu sync.RWMutex
	ch chan T
	closed bool
	dropped uint64
}

func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, errors.New("queue capacity must be positive")
	}
	return &Queue[T]{ch: make(chan T, capacity)}, nil
}

func (q *Queue[T]) Push(item T) error {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.closed {
		return ErrQueueClosed
	}
	select {
	case q.ch <- item:
		return nil
	default:
		q.mu.RUnlock()
		q.mu.Lock()
		q.dropped++
		q.mu.Unlock()
		q.mu.RLock()
		return ErrQueueFull
	}
}

// Pop waits for an item, cancellation, or closure. Buffered items are returned
// before the closed-channel result, preserving accepted FIFO work.
func (q *Queue[T]) Pop(ctx context.Context) (T, bool, error) {
	var zero T
	select {
	case <-ctx.Done():
		return zero, false, ctx.Err()
	case item, ok := <-q.ch:
		if !ok {
			return zero, false, nil
		}
		return item, true, nil
	}
}

func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		close(q.ch)
	}
}

func (q *Queue[T]) Dropped() uint64 {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.dropped
}
