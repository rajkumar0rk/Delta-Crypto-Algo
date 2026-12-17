// Package marketdata contains bounded, exchange-agnostic market-data primitives.
package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull   = errors.New("market data queue full")
	ErrQueueClosed = errors.New("market data queue closed")
	ErrInvalidSize = errors.New("market data queue capacity must be positive")
)

// Queue is a bounded FIFO for normalized market events. Push never blocks:
// overload is explicit and counted so upstream adapters can mark a feed
// unhealthy rather than silently accumulating latency or dropping data.
type Queue[T any] struct {
	mu      sync.Mutex
	items   []T
	head    int
	limit   int
	dropped uint64
	closed  bool
	changed chan struct{}
}

type QueueStats struct {
	Depth   int
	Capacity int
	Dropped uint64
	Closed  bool
}

func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity < 1 {
		return nil, ErrInvalidSize
	}
	return &Queue[T]{items: make([]T, 0, capacity), limit: capacity, changed: make(chan struct{})}, nil
}

func (q *Queue[T]) signal() {
	close(q.changed)
	q.changed = make(chan struct{})
}

// TryPush admits one event without waiting. ErrQueueFull means the caller
// must treat the stream as degraded and initiate its recovery policy.
func (q *Queue[T]) TryPush(value T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrQueueClosed
	}
	if len(q.items)-q.head >= q.limit {
		q.dropped++
		return ErrQueueFull
	}
	q.items = append(q.items, value)
	q.signal()
	return nil
}

// Pop waits for an event or cancellation. Closing rejects future pushes but
// allows already-admitted events to be drained before ErrQueueClosed.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if ctx == nil {
		return zero, errors.New("nil context")
	}
	for {
		q.mu.Lock()
		if q.head < len(q.items) {
			value := q.items[q.head]
			var empty T
			q.items[q.head] = empty
			q.head++
			if q.head == len(q.items) {
				q.items = q.items[:0]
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

func (q *Queue[T]) Close() {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		q.signal()
	}
	q.mu.Unlock()
}

func (q *Queue[T]) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{Depth: len(q.items)-q.head, Capacity: q.limit, Dropped: q.dropped, Closed: q.closed}
}
