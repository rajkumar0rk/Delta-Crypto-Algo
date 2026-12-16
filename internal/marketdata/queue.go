package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrQueueClosed = errors.New("market data queue is closed")
	ErrQueueFull   = errors.New("market data queue is full")
	ErrQueueEmpty  = errors.New("market data queue is empty")
)

// Event is an immutable queue value. Payload is copied on admission and delivery.
type Event struct {
	Stream   string
	Sequence uint64
	Payload  []byte
}

type QueueStats struct {
	Capacity  int
	Depth     int
	Enqueued  uint64
	Dequeued  uint64
	Rejected  uint64
	Closed    bool
}

// Queue is a bounded, non-blocking FIFO. It never silently drops an admitted event.
type Queue struct {
	mu       sync.Mutex
	items    []Event
	head     int
	size     int
	closed   bool
	enqueued uint64
	dequeued uint64
	rejected uint64
}

func NewQueue(capacity int) (*Queue, error) {
	if capacity <= 0 {
		return nil, errors.New("queue capacity must be positive")
	}
	return &Queue{items: make([]Event, capacity)}, nil
}

func cloneEvent(e Event) Event {
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}

func (q *Queue) Enqueue(e Event) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		q.rejected++
		return ErrQueueClosed
	}
	if q.size == len(q.items) {
		q.rejected++
		return ErrQueueFull
	}
	tail := (q.head + q.size) % len(q.items)
	q.items[tail] = cloneEvent(e)
	q.size++
	q.enqueued++
	return nil
}

// Dequeue returns ErrQueueEmpty while open and empty. After Close, queued
// events remain readable; ErrQueueClosed is returned only after they drain.
func (q *Queue) Dequeue() (Event, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.size == 0 {
		if q.closed {
			return Event{}, ErrQueueClosed
		}
		return Event{}, ErrQueueEmpty
	}
	e := q.items[q.head]
	q.items[q.head] = Event{}
	q.head = (q.head + 1) % len(q.items)
	q.size--
	q.dequeued++
	return cloneEvent(e), nil
}

func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
}

func (q *Queue) Stats() QueueStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueStats{
		Capacity: len(q.items), Depth: q.size,
		Enqueued: q.enqueued, Dequeued: q.dequeued,
		Rejected: q.rejected, Closed: q.closed,
	}
}
