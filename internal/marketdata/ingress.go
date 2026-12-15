// Package marketdata provides bounded, fail-closed primitives for public market feeds.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrNotInitialized = errors.New("market data snapshot not initialized")
	ErrDesynchronized = errors.New("market data stream is desynchronized")
	ErrInvalidEvent = errors.New("market data event sequence is invalid")
	ErrSequenceGap = errors.New("market data sequence gap")
	ErrQueueFull = errors.New("market data queue is full")
	ErrStaleEpoch = errors.New("market data snapshot epoch is stale")
	ErrClosed = errors.New("market data ingress is closed")
)

type Event struct {
	Epoch uint64
	Sequence uint64
	Payload []byte
}

type Stats struct {
	Accepted uint64
	Duplicates uint64
	Gaps uint64
	Overflows uint64
	Depth int
	Capacity int
	Desynchronized bool
	Initialized bool
	Closed bool
}

type Ingress struct {
	mu sync.Mutex
	queue []Event
	capacity int
	epoch uint64
	last uint64
	initialized bool
	desynchronized bool
	closed bool
	stats Stats
}

func NewIngress(capacity int) (*Ingress, error) {
	if capacity <= 0 {
		return nil, errors.New("capacity must be positive")
	}
	return &Ingress{queue: make([]Event, 0, capacity), capacity: capacity}, nil
}

func (g *Ingress) clearQueue() {
	for i := range g.queue {
		g.queue[i] = Event{}
	}
	g.queue = g.queue[:0]
}

// InstallSnapshot establishes the next expected sequence. A newer epoch is
// required to recover from gaps/overflow; queued deltas are discarded atomically.
func (g *Ingress) InstallSnapshot(epoch, sequence uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return ErrClosed
	}
	if epoch == 0 || (g.initialized && epoch <= g.epoch) {
		return ErrStaleEpoch
	}
	g.epoch, g.last, g.initialized = epoch, sequence, true
	g.desynchronized = false
	g.clearQueue()
	return nil
}

func (g *Ingress) Push(event Event) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return ErrClosed
	}
	if !g.initialized {
		return ErrNotInitialized
	}
	if g.desynchronized {
		return ErrDesynchronized
	}
	if event.Epoch != g.epoch {
		return ErrStaleEpoch
	}
	if event.Sequence <= g.last {
		g.stats.Duplicates++
		return ErrInvalidEvent
	}
	if g.last == ^uint64(0) || event.Sequence != g.last+1 {
		g.stats.Gaps++
		g.desynchronized = true
		g.clearQueue()
		return ErrSequenceGap
	}
	if len(g.queue) == g.capacity {
		g.stats.Overflows++
		g.desynchronized = true
		g.clearQueue()
		return ErrQueueFull
	}
	g.queue = append(g.queue, Event{
		Epoch: event.Epoch, Sequence: event.Sequence,
		Payload: append([]byte(nil), event.Payload...),
	})
	g.last = event.Sequence
	g.stats.Accepted++
	return nil
}

// Drain never exposes queued deltas after a gap or overflow. A newer
// authoritative snapshot is required before any subsequent event can be read.
func (g *Ingress) Drain(max int) []Event {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || g.desynchronized || max <= 0 || len(g.queue) == 0 {
		return nil
	}
	if max > len(g.queue) {
		max = len(g.queue)
	}
	out := make([]Event, max)
	for i := 0; i < max; i++ {
		e := g.queue[i]
		out[i] = Event{Epoch: e.Epoch, Sequence: e.Sequence, Payload: append([]byte(nil), e.Payload...)}
		g.queue[i] = Event{}
	}
	g.queue = g.queue[max:]
	return out
}

func (g *Ingress) Stats() Stats {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.stats
	s.Depth, s.Capacity = len(g.queue), g.capacity
	s.Desynchronized, s.Initialized, s.Closed = g.desynchronized, g.initialized, g.closed
	return s
}

func (g *Ingress) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return
	}
	g.clearQueue()
	g.queue = nil
	g.closed = true
}
