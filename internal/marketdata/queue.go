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
	Source           string
	Channel          string
	Symbol           string
	Sequence         uint64
	ExchangeTime     time.Time
	ReceivedTime     time.Time
	Payload          []byte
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

// Queue is a bounded FIFO. Publish never waits for capacity: callers must treat
// ErrQueueFull as data loss and initiate stream resynchronization upstream.
type Queue struct {
	mu     sync.Mutex
	items  chan Event
	closed bool
}

func NewQueue(capacity int) (*Queue, error) {
	if capacity < 1 {
		return nil, fmt.Errorf("capacity must be positive")
	}
	return &Queue{items: make(chan Event, capacity)}, nil
}

// Publish validates and copies an event before admitting it to the queue.
func (q *Queue) Publish(event Event) error {
	if q == nil {
		return ErrClosed
	}
	if err := event.validate(); err != nil {
		return err
	}
	event = event.detached()

	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrClosed
	}
	select {
	case q.items <- event:
		return nil
	default:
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
		return event.detached(), nil
	}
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
