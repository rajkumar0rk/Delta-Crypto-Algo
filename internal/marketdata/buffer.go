// Package marketdata contains fail-closed primitives for the M3 market-data gateway.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrInvalidCapacity = errors.New("market data buffer capacity must be positive")
	ErrInvalidReset    = errors.New("invalid market data reset")
	ErrStream          = errors.New("event belongs to a different stream")
	ErrEpoch           = errors.New("event belongs to a stale or unexpected epoch")
	ErrSequence        = errors.New("duplicate or out-of-order sequence")
	ErrGap             = errors.New("sequence gap detected; buffer requires snapshot reset")
	ErrOverflow         = errors.New("market data buffer overflow; buffer requires snapshot reset")
	ErrUnhealthy        = errors.New("market data buffer is unhealthy; reset required")
)

// Event is a normalized, sequenced public market-data message. Payload is opaque
// JSON or another adapter-defined encoding; the gateway never mutates it.
type Event struct {
	Stream   string
	Epoch    uint64
	Sequence uint64
	Payload  []byte
}

// State is a detached diagnostic view. Healthy is false after any detected gap
// or local overflow; callers must resynchronize from a trusted snapshot before
// admitting more deltas.
type State struct {
	Stream       string
	Epoch        uint64
	LastSequence uint64
	Queued       int
	Capacity     int
	Healthy      bool
	Failure      string
}

// Buffer is a bounded single-stream FIFO. It deliberately stops accepting data
// after loss rather than silently presenting a discontinuous stream as healthy.
type Buffer struct {
	mu      sync.Mutex
	items   []Event
	head    int
	size    int
	stream  string
	epoch   uint64
	last    uint64
	ready   bool
	healthy bool
	failure string
}

func NewBuffer(capacity int) (*Buffer, error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}
	return &Buffer{items: make([]Event, capacity)}, nil
}

// Reset establishes a snapshot baseline and a strictly newer connection epoch.
// The first admitted delta must have sequence baseline+1. Existing queued events
// are discarded because they belong to the previous synchronization boundary.
func (b *Buffer) Reset(stream string, epoch, baseline uint64) error {
	if b == nil || strings.TrimSpace(stream) == "" || stream != strings.TrimSpace(stream) || epoch == 0 || baseline == ^uint64(0) {
		return ErrInvalidReset
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ready && epoch <= b.epoch {
		return fmt.Errorf("%w: epoch must increase", ErrInvalidReset)
	}
	for i := range b.items {
		b.items[i] = Event{}
	}
	b.head, b.size = 0, 0
	b.stream, b.epoch, b.last = stream, epoch, baseline
	b.ready, b.healthy, b.failure = true, true, ""
	return nil
}

// Push admits exactly the next sequence. A gap or capacity loss poisons the
// buffer until Reset; duplicates and stale epochs are rejected without mutation.
func (b *Buffer) Push(event Event) error {
	if b == nil {
		return ErrUnhealthy
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.ready || !b.healthy {
		return ErrUnhealthy
	}
	if event.Stream != b.stream {
		return ErrStream
	}
	if event.Epoch != b.epoch {
		return ErrEpoch
	}
	if event.Sequence <= b.last {
		return ErrSequence
	}
	if b.last == ^uint64(0) || event.Sequence != b.last+1 {
		b.healthy, b.failure = false, "sequence gap"
		return ErrGap
	}
	if b.size == len(b.items) {
		b.healthy, b.failure = false, "queue overflow"
		return ErrOverflow
	}
	index := (b.head + b.size) % len(b.items)
	event.Payload = append([]byte(nil), event.Payload...)
	b.items[index] = event
	b.size++
	b.last = event.Sequence
	return nil
}

// Drain removes up to limit events in FIFO order. Returned payloads are detached
// from internal storage; a non-positive limit is a no-op.
func (b *Buffer) Drain(limit int) []Event {
	if b == nil || limit <= 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit > b.size {
		limit = b.size
	}
	out := make([]Event, 0, limit)
	for len(out) < limit {
		event := b.items[b.head]
		b.items[b.head] = Event{}
		event.Payload = append([]byte(nil), event.Payload...)
		out = append(out, event)
		b.head = (b.head + 1) % len(b.items)
		b.size--
	}
	if b.size == 0 {
		b.head = 0
	}
	return out
}

func (b *Buffer) State() State {
	if b == nil {
		return State{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return State{Stream: b.stream, Epoch: b.epoch, LastSequence: b.last, Queued: b.size, Capacity: len(b.items), Healthy: b.ready && b.healthy, Failure: b.failure}
}
