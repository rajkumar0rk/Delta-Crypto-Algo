// Package marketdata contains bounded, transport-independent market-data primitives.
package marketdata

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrQueueFull   = errors.New("market-data queue is full")
	ErrQueueClosed = errors.New("market-data queue is closed")
	ErrEmptyEvent  = errors.New("market-data event payload is empty")
)

// Queue is a bounded FIFO. Publish never waits for capacity; consumers may wait
// for data or closure. Close is idempotent and allows queued events to drain.
type Queue struct {
	mu sync.Mutex
	items [][]byte
	capacity int
	closed bool
	notify chan struct{}
	dropped uint64
}

func NewQueue(capacity int) (*Queue, error) {
	if capacity <= 0 { return nil, errors.New("queue capacity must be positive") }
	return &Queue{capacity: capacity, notify: make(chan struct{})}, nil
}

func (q *Queue) signalLocked() {
	close(q.notify)
	q.notify = make(chan struct{})
}

func (q *Queue) Publish(payload []byte) error {
	if len(payload) == 0 { return ErrEmptyEvent }
	copyOfPayload := append([]byte(nil), payload...)
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return ErrQueueClosed }
	if len(q.items) == q.capacity {
		q.dropped++
		return ErrQueueFull
	}
	q.items = append(q.items, copyOfPayload)
	q.signalLocked()
	return nil
}

// Next returns the oldest event, or waits until an event or closure is observed.
// Returned bytes are owned by the caller.
func (q *Queue) Next(ctx context.Context) ([]byte, error) {
	if ctx == nil { return nil, errors.New("context is nil") }
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			item := q.items[0]
			q.items[0] = nil
			q.items = q.items[1:]
			q.mu.Unlock()
			return item, nil
		}
		if q.closed { q.mu.Unlock(); return nil, ErrQueueClosed }
		notify := q.notify
		q.mu.Unlock()
		select {
		case <-ctx.Done(): return nil, ctx.Err()
		case <-notify:
		}
	}
}

// Close prevents future publication and wakes all waiting consumers.
func (q *Queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed { return }
	q.closed = true
	q.signalLocked()
}

type QueueStats struct {
	Depth int
	Capacity int
	Dropped uint64
	Closed bool
}

func (q *Queue) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{Depth: len(q.items), Capacity: q.capacity, Dropped: q.dropped, Closed: q.closed}
}
