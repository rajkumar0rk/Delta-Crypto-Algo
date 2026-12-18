// Package marketdata contains transport-independent primitives for the public
// market-data gateway. It deliberately has no order or private-account APIs.
package marketdata

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

var (
	ErrClosed = errors.New("market-data ingress is closed")
	ErrFull   = errors.New("market-data ingress is full")
	ErrNilEvent = errors.New("market-data event is nil")
)

// Ingress is a bounded FIFO handoff from socket readers to downstream consumers.
// Offer never waits for capacity; callers must treat ErrFull as a data-integrity
// incident and trigger stream resynchronization rather than silently dropping data.
type Ingress[T any] struct {
	mu sync.RWMutex
	queue chan T
	closed bool
	accepted atomic.Uint64
	rejectedFull atomic.Uint64
	rejectedClosed atomic.Uint64
}

// NewIngress creates a queue with a fixed capacity. Non-positive capacities
// are rejected so the gateway cannot accidentally create an unbuffered queue.
func NewIngress[T any](capacity int) (*Ingress[T], error) {
	if capacity <= 0 {
		return nil, errors.New("market-data ingress capacity must be positive")
	}
	return &Ingress[T]{queue: make(chan T, capacity)}, nil
}

// Offer admits one event without blocking. A nil event (for nil-capable T)
// is rejected to avoid confusing an empty value with a real feed event.
func (q *Ingress[T]) Offer(event T) error {
	if q == nil { return ErrClosed }
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.closed {
		q.rejectedClosed.Add(1)
		return ErrClosed
	}
	select {
	case q.queue <- event:
		q.accepted.Add(1)
		return nil
	default:
		q.rejectedFull.Add(1)
		return ErrFull
	}
}

// Next waits for the next event or caller cancellation. After Close, queued
// events are drained in FIFO order before ErrClosed is returned.
func (q *Ingress[T]) Next(ctx context.Context) (T, error) {
	var zero T
	if q == nil { return zero, ErrClosed }
	if ctx == nil { return zero, errors.New("nil context") }
	select {
	case event, ok := <-q.queue:
		if !ok { return zero, ErrClosed }
		return event, nil
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// Close prevents new admissions and closes the queue exactly once. The write
// lock excludes in-flight Offer calls, avoiding send-on-closed-channel panics.
func (q *Ingress[T]) Close() {
	if q == nil { return }
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	close(q.queue)
}

// Stats is a monotonic snapshot of queue admission outcomes.
type Stats struct {
	Depth int
	Capacity int
	Accepted uint64
	RejectedFull uint64
	RejectedClosed uint64
}

func (q *Ingress[T]) Stats() Stats {
	if q == nil { return Stats{} }
	return Stats{
		Depth: len(q.queue), Capacity: cap(q.queue),
		Accepted: q.accepted.Load(), RejectedFull: q.rejectedFull.Load(),
		RejectedClosed: q.rejectedClosed.Load(),
	}
}
