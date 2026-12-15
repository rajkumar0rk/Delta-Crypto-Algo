// Package marketdata contains bounded, fail-closed primitives for market-data ingestion.
package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidCapacity = errors.New("market data buffer capacity must be positive")
	ErrClosed = errors.New("market data buffer is closed")
	ErrSequenceGap = errors.New("market data sequence gap")
	ErrDuplicate = errors.New("duplicate or out-of-order market data sequence")
	ErrPendingEvents = errors.New("cannot reset sequence with queued events")
	ErrInvalidBaseline = errors.New("baseline sequence must be positive")
)

// Event is an exchange event with a monotonically increasing sequence number.
type Event[T any] struct {
	Sequence uint64
	Value T
}

// Buffer is a bounded FIFO. Sequence discontinuities and overflow latch the
// stream into a desynchronized state until an authoritative baseline is set.
type Buffer[T any] struct {
	mu sync.Mutex
	items []Event[T]
	head int
	capacity int
	last uint64
	initialized bool
	closed bool
	desynced bool
	dropped uint64
	overflows uint64
	gaps uint64
	duplicates uint64
	peakDepth int
}

type Stats struct {
	Depth int
	Capacity int
	PeakDepth int
	LastSequence uint64
	Initialized bool
	Closed bool
	Desynced bool
	Dropped uint64
	Overflows uint64
	Gaps uint64
	Duplicates uint64
}

func NewBuffer[T any](capacity int) (*Buffer[T], error) {
	if capacity <= 0 { return nil, ErrInvalidCapacity }
	return &Buffer[T]{items: make([]Event[T], 0, capacity), capacity: capacity}, nil
}

// Push accepts only the next contiguous sequence. Rejected gaps and overflow
// latch desynchronization; no later event is accepted until ResetBaseline.
func (b *Buffer[T]) Push(event Event[T]) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed { return ErrClosed }
	if b.desynced { return ErrSequenceGap }
	if event.Sequence == 0 {
		b.gaps++
		b.desynced = true
		return ErrSequenceGap
	}
	if b.initialized {
		if event.Sequence <= b.last { b.duplicates++; return ErrDuplicate }
		if event.Sequence != b.last+1 {
			b.gaps++
			b.desynced = true
			return ErrSequenceGap
		}
	}
	if len(b.items)-b.head >= b.capacity {
		b.dropped++
		b.overflows++
		b.desynced = true
		return ErrSequenceGap
	}
	b.items = append(b.items, event)
	b.last = event.Sequence
	b.initialized = true
	if depth := len(b.items)-b.head; depth > b.peakDepth { b.peakDepth = depth }
	return nil
}

// Drain removes at most limit events in FIFO order and clears retained references.
func (b *Buffer[T]) Drain(limit int) []Event[T] {
	if limit <= 0 { return nil }
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.items)-b.head
	if n > limit { n = limit }
	if n == 0 { return nil }
	out := append([]Event[T](nil), b.items[b.head:b.head+n]...)
	for i := b.head; i < b.head+n; i++ { var zero Event[T]; b.items[i] = zero }
	b.head += n
	if b.head == len(b.items) { b.items = b.items[:0]; b.head = 0 }
	return out
}

func (b *Buffer[T]) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for i := range b.items { var zero Event[T]; b.items[i] = zero }
	b.items = nil
	b.head = 0
}

func (b *Buffer[T]) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Stats{Depth: len(b.items)-b.head, Capacity: b.capacity, PeakDepth: b.peakDepth,
		LastSequence: b.last, Initialized: b.initialized, Closed: b.closed,
		Desynced: b.desynced, Dropped: b.dropped, Overflows: b.overflows,
		Gaps: b.gaps, Duplicates: b.duplicates}
}

// ResetBaseline establishes a trusted sequence after the caller has validated
// an authoritative snapshot. Pending events are never silently discarded.
func (b *Buffer[T]) ResetBaseline(sequence uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed { return ErrClosed }
	if len(b.items)-b.head != 0 { return ErrPendingEvents }
	if sequence == 0 { return ErrInvalidBaseline }
	b.last = sequence
	b.initialized = true
	b.desynced = false
	return nil
}
