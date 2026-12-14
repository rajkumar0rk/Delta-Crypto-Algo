// Package queue provides bounded, loss-accounted buffering for market-data
// consumers. It deliberately never blocks producers: a full queue rejects the
// newest event and records the loss so callers can invalidate/recover a stream.
package queue

import (
	"errors"
	"sync"
)

var ErrInvalidCapacity = errors.New("market-data queue capacity must be positive")

// Stats is an instantaneous, internally consistent queue snapshot.
type Stats struct {
	Capacity  int
	Depth     int
	PeakDepth int
	Dropped   uint64
}

// Queue is a bounded FIFO. Push never overwrites unread events.
type Queue[T any] struct {
	mu        sync.Mutex
	buf       []T
	head      int
	size      int
	peakDepth int
	dropped   uint64
}

func New[T any](capacity int) (*Queue[T], error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}
	return &Queue[T]{buf: make([]T, capacity)}, nil
}

// Push appends an event. If full, it rejects the event and increments Dropped.
func (q *Queue[T]) Push(value T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.size == len(q.buf) {
		q.dropped++
		return false
	}
	tail := (q.head + q.size) % len(q.buf)
	q.buf[tail] = value
	q.size++
	if q.size > q.peakDepth {
		q.peakDepth = q.size
	}
	return true
}

// Drain removes at most limit oldest events. A non-positive limit is a no-op.
func (q *Queue[T]) Drain(limit int) []T {
	q.mu.Lock()
	defer q.mu.Unlock()
	if limit <= 0 || q.size == 0 {
		return nil
	}
	if limit > q.size {
		limit = q.size
	}
	out := make([]T, limit)
	for i := range out {
		out[i] = q.buf[q.head]
		var zero T
		q.buf[q.head] = zero // release references held by consumed slots
		q.head = (q.head + 1) % len(q.buf)
		q.size--
	}
	if q.size == 0 {
		q.head = 0
	}
	return out
}

func (q *Queue[T]) Stats() Stats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return Stats{Capacity: len(q.buf), Depth: q.size, PeakDepth: q.peakDepth, Dropped: q.dropped}
}
