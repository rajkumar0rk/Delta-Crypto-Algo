// Package marketdata provides bounded, fail-closed primitives for public
// market-data ingestion. It deliberately contains no exchange credentials or
// order-execution capability.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidConfig = errors.New("marketdata: invalid ingress configuration")
	ErrInvalidEvent = errors.New("marketdata: event sequence and payload are required")
	ErrStale = errors.New("marketdata: stale or duplicate event")
	ErrGap = errors.New("marketdata: sequence gap; snapshot recovery required")
	ErrDesynchronized = errors.New("marketdata: ingress requires snapshot recovery")
	ErrCapacity = errors.New("marketdata: queue capacity exceeded; snapshot recovery required")
	ErrInvalidSnapshot = errors.New("marketdata: invalid recovery snapshot")
	ErrSequenceExhausted = errors.New("marketdata: sequence exhausted; snapshot recovery required")
)

// Event is an immutable-by-contract exchange event. Ingress copies Payload on
// admission and when returning events so callers cannot mutate queued data.
type Event struct {
	Sequence uint64
	Payload []byte
}

// Stats is a detached snapshot of ingress health counters.
type Stats struct {
	Accepted uint64
	RejectedStale uint64
	Gaps uint64
	Overflows uint64
	Recoveries uint64
	Queued int
	Desynchronized bool
}

// Ingress admits only a contiguous sequence into a bounded FIFO. A gap or
// overflow discards buffered deltas and blocks admission until a newer
// authoritative snapshot establishes the next expected sequence.
type Ingress struct {
	mu sync.Mutex
	queue []Event
	head int
	capacity int
	next uint64
	desynchronized bool
	stats Stats
}

// NewIngress creates an ingress that expects firstSequence. Capacity must be
// positive; sequence zero is reserved as invalid.
func NewIngress(firstSequence uint64, capacity int) (*Ingress, error) {
	if firstSequence == 0 || capacity <= 0 {
		return nil, ErrInvalidConfig
	}
	return &Ingress{queue: make([]Event, 0, capacity), capacity: capacity, next: firstSequence}, nil
}

// Push admits one event. Any gap or capacity overflow invalidates all queued
// deltas: consumers must not apply a partial stream after losing continuity.
func (q *Ingress) Push(event Event) error {
	if event.Sequence == 0 || len(event.Payload) == 0 {
		return ErrInvalidEvent
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.desynchronized {
		return ErrDesynchronized
	}
	if event.Sequence < q.next {
		q.stats.RejectedStale++
		return ErrStale
	}
	if event.Sequence > q.next {
		q.stats.Gaps++
		q.invalidateLocked()
		return ErrGap
	}
	if q.next == ^uint64(0) {
		q.invalidateLocked()
		return ErrSequenceExhausted
	}
	if len(q.queue)-q.head >= q.capacity {
		q.stats.Overflows++
		q.invalidateLocked()
		return ErrCapacity
	}
	q.queue = append(q.queue, Event{Sequence: event.Sequence, Payload: append([]byte(nil), event.Payload...)})
	q.next++
	q.stats.Accepted++
	return nil
}

// Drain returns all currently admitted events and detaches their payloads.
// Draining does not restore a desynchronized stream.
func (q *Ingress) Drain() []Event {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Event, 0, len(q.queue)-q.head)
	for _, event := range q.queue[q.head:] {
		out = append(out, Event{Sequence: event.Sequence, Payload: append([]byte(nil), event.Payload...)})
	}
	q.clearLocked()
	return out
}

// RecoverFromSnapshot discards buffered deltas and expects snapshotSequence+1.
// It rejects zero and MaxUint64 to avoid sequence wraparound.
func (q *Ingress) RecoverFromSnapshot(snapshotSequence uint64) error {
	if snapshotSequence == 0 || snapshotSequence == ^uint64(0) {
		return ErrInvalidSnapshot
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.clearLocked()
	q.next = snapshotSequence + 1
	q.desynchronized = false
	q.stats.Recoveries++
	return nil
}

// Stats returns a race-safe value copy of current counters and state.
func (q *Ingress) Stats() Stats {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.stats
	s.Queued = len(q.queue)-q.head
	s.Desynchronized = q.desynchronized
	return s
}

func (q *Ingress) invalidateLocked() {
	q.clearLocked()
	q.desynchronized = true
}

func (q *Ingress) clearLocked() {
	for i := q.head; i < len(q.queue); i++ {
		q.queue[i] = Event{}
	}
	q.queue = q.queue[:0]
	q.head = 0
}
