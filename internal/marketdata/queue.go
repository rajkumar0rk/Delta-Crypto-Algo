// Package marketdata provides bounded, non-blocking ingress primitives for public
// exchange market-data streams. It deliberately has no order or account capability.
package marketdata

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidEvent = errors.New("invalid market-data event")
	ErrQueueFull    = errors.New("market-data queue is full")
	ErrClosed       = errors.New("market-data queue is closed")
)

const MaxPayloadBytes = 1 << 20

// Event is the transport-neutral envelope delivered to downstream consumers.
// Sequence is scoped to (Source, Channel, Symbol), not globally.
type Event struct {
	Source       string
	Channel      string
	Symbol       string
	Sequence     uint64
	ExchangeTime time.Time
	ReceivedTime time.Time
	Payload      []byte
}

// QueueMetrics is a point-in-time, race-safe view of queue activity.
// Counters are cumulative for the lifetime of the queue.
type QueueMetrics struct {
	Accepted     uint64
	Delivered    uint64
	Invalid      uint64
	Full         uint64
	ClosedReject uint64
	Depth        int
	Capacity     int
	IsClosed     bool
}

// Queue is a bounded FIFO. Publish never waits for capacity: callers must treat
// ErrQueueFull as data loss and initiate stream resynchronization upstream.
type Queue struct {
	mu      sync.Mutex
	items   chan Event
	closed  bool
	metrics QueueMetrics
}

func NewQueue(capacity int) (*Queue, error) {
	if capacity < 1 {
		return nil, fmt.Errorf("capacity must be positive")
	}
	return &Queue{items: make(chan Event, capacity), metrics: QueueMetrics{Capacity: capacity}}, nil
}

func (e Event) validate() error {
	if strings.TrimSpace(e.Source) == "" || strings.TrimSpace(e.Channel) == "" || strings.TrimSpace(e.Symbol) == "" {
		return fmt.Errorf("%w: source, channel and symbol are required", ErrInvalidEvent)
	}
	if e.Sequence == 0 {
		return fmt.Errorf("%w: sequence must be positive", ErrInvalidEvent)
	}
	if e.ExchangeTime.IsZero() || e.ReceivedTime.IsZero() {
		return fmt.Errorf("%w: exchange and receive timestamps are required", ErrInvalidEvent)
	}
	if len(e.Payload) == 0 || len(e.Payload) > MaxPayloadBytes {
		return fmt.Errorf("%w: payload size must be between 1 and %d bytes", ErrInvalidEvent, MaxPayloadBytes)
	}
	return nil
}

func (e Event) detached() Event {
	e.ExchangeTime = e.ExchangeTime.UTC()
	e.ReceivedTime = e.ReceivedTime.UTC()
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}

// Publish validates and copies an event before admitting it to the queue.
func (q *Queue) Publish(event Event) error {
	if q == nil {
		return ErrClosed
	}
	if err := event.validate(); err != nil {
		q.mu.Lock()
		q.metrics.Invalid++
		q.mu.Unlock()
		return err
	}
	event = event.detached()

	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		q.metrics.ClosedReject++
		return ErrClosed
	}
	select {
	case q.items <- event:
		q.metrics.Accepted++
		return nil
	default:
		q.metrics.Full++
		return ErrQueueFull
	}
}

// Next returns the next FIFO event, or the context/closed error. Closing a
// queue drains already admitted events before returning ErrClosed.
func (q *Queue) Next(ctx context.Context) (Event, error) {
	if q == nil {
		return Event{}, ErrClosed
	}
	if ctx == nil {
		return Event{}, errors.New("context must not be nil")
	}
	select {
	case <-ctx.Done():
		return Event{}, ctx.Err()
	case event, ok := <-q.items:
		if !ok {
			return Event{}, ErrClosed
		}
		q.mu.Lock()
		q.metrics.Delivered++
		q.mu.Unlock()
		return event.detached(), nil
	}
}

// Metrics returns a consistent snapshot; callers cannot mutate queue counters.
func (q *Queue) Metrics() QueueMetrics {
	if q == nil {
		return QueueMetrics{IsClosed: true}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	snapshot := q.metrics
	snapshot.Depth = len(q.items)
	snapshot.IsClosed = q.closed
	return snapshot
}

// Close prevents further publications and allows consumers to drain queued events.
func (q *Queue) Close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		close(q.items)
	}
}
