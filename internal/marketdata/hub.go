package marketdata

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrInvalidEvent = errors.New("invalid market-data event")
	ErrClosed       = errors.New("market-data hub is closed")
	ErrQueueFull    = errors.New("subscriber queue is full")
)

type Event struct {
	Venue string
	Channel string
	Symbol string
	Sequence uint64
	ExchangeTime time.Time
	ReceivedAt time.Time
	Payload []byte
}

func (e Event) clone() Event {
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}

func (e Event) validate() error {
	if e.Venue == "" || e.Channel == "" || e.Symbol == "" || e.Sequence == 0 ||
		e.ExchangeTime.IsZero() || e.ReceivedAt.IsZero() || len(e.Payload) == 0 {
		return ErrInvalidEvent
	}
	return nil
}

type Subscription struct {
	C <-chan Event
	queue chan Event
	dropped atomic.Uint64
}

func (s *Subscription) Dropped() uint64 { return s.dropped.Load() }

type Hub struct {
	mu sync.Mutex
	subs map[*Subscription]struct{}
	closed bool
}

func NewHub() *Hub { return &Hub{subs: make(map[*Subscription]struct{})} }

func (h *Hub) Subscribe(capacity int) (*Subscription, error) {
	if capacity < 1 { return nil, ErrInvalidEvent }
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed { return nil, ErrClosed }
	q := make(chan Event, capacity)
	s := &Subscription{C:q, queue:q}
	h.subs[s] = struct{}{}
	return s, nil
}

// Publish is non-blocking with respect to consumer speed. An overflowing
// subscriber is detached and closed to make the resulting feed gap explicit.
func (h *Hub) Publish(e Event) error {
	if err := e.validate(); err != nil { return err }
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed { return ErrClosed }
	var overflow bool
	for s := range h.subs {
		select {
		case s.queue <- e.clone():
		default:
			s.dropped.Add(1)
			close(s.queue)
			delete(h.subs, s)
			overflow = true
		}
	}
	if overflow { return ErrQueueFull }
	return nil
}

func (h *Hub) Unsubscribe(s *Subscription) {
	if s == nil { return }
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[s]; ok {
		delete(h.subs, s)
		close(s.queue)
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed { return }
	h.closed = true
	for s := range h.subs {
		close(s.queue)
		delete(h.subs, s)
	}
}

func (h *Hub) SubscriberCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
