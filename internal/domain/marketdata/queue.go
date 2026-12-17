// Package marketdata contains bounded, venue-agnostic market-data primitives.
package marketdata

import (
	"context"
	"errors"
	"io"
	"sync"
)

var (
	ErrInvalidCapacity = errors.New("marketdata: capacity must be positive")
	ErrQueueClosed     = errors.New("marketdata: queue is closed")
)

// Queue is a bounded FIFO. Producers never block: TryPush rejects events when
// full or closed. Close prevents new events but allows consumers to drain items.
type Queue[T any] struct {
	mu       sync.Mutex
	items    []T
	head     int
	capacity int
	dropped  uint64
	closed   bool
	changed  chan struct{}
}

type QueueStats struct {
	Depth    int
	Capacity int
	Dropped  uint64
	Closed   bool
}

func NewQueue[T any](capacity int) (*Queue[T], error) {
	if capacity < 1 {
		return nil, ErrInvalidCapacity
	}
	return &Queue[T]{items: make([]T, 0, capacity), capacity: capacity, changed: make(chan struct{})}, nil
}

// TryPush appends event if capacity remains. A false result is never ambiguous:
// the event was not admitted and the caller retains responsibility for it.
func (q *Queue[T]) TryPush(event T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || len(q.items)-q.head >= q.capacity {
		q.dropped++
		return false
	}
	// Compact consumed slots before append so backing storage remains bounded
	// by the configured capacity even under sustained producer/consumer churn.
	if q.head > 0 && len(q.items) == cap(q.items) {
		remaining := copy(q.items, q.items[q.head:])
		clear(q.items[remaining:])
		q.items = q.items[:remaining]
		q.head = 0
	}
	q.items = append(q.items, event)
	q.signalLocked()
	return true
}

// Pop waits for an event, context cancellation, or closure. After Close it
// returns queued events first, then io.EOF.
func (q *Queue[T]) Pop(ctx context.Context) (T, error) {
	var zero T
	if ctx == nil {
		return zero, errors.New("marketdata: nil context")
	}
	for {
		q.mu.Lock()
		if q.head < len(q.items) {
			value := q.items[q.head]
			q.items[q.head] = zero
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
			return zero, io.EOF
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

// Close is idempotent and wakes all waiting consumers.
func (q *Queue[T]) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		q.signalLocked()
	}
}

func (q *Queue[T]) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{Depth: len(q.items) - q.head, Capacity: q.capacity, Dropped: q.dropped, Closed: q.closed}
}

func (q *Queue[T]) signalLocked() {
	close(q.changed)
	q.changed = make(chan struct{})
}
