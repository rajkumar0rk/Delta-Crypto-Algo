package marketdata

import (
	"sync"
	"time"
)

// BufferedStream combines sequence, freshness and queue admission under one
// lock. A gap, overflow or expiry discards all pending data and requires a
// new connection generation and validated snapshot. Values must be immutable.
type BufferedStream[T any] struct {
	mu                sync.Mutex
	queue             *Queue[bufferedEvent[T]]
	sequence          SessionSequence
	freshness         Freshness
	generation        uint64
	maxAge            time.Duration
	ready             bool
	acceptedSnapshots uint64
	acceptedEvents    uint64
	invalidations     uint64
	highWaterMark     int
}

type bufferedEvent[T any] struct {
	value    T
	received time.Time
}

// StreamMetrics is a point-in-time diagnostic snapshot. It is not a
// readiness authorization and must never be used to bypass risk controls.
type StreamMetrics struct {
	AcceptedSnapshots uint64
	AcceptedEvents    uint64
	Invalidations     uint64
	QueueOverflows    uint64
	SequenceGaps      uint64
	SequenceDuplicates uint64
	SequenceStaleEvents uint64
	QueueDepth        int
	MaxQueueDepth     int
	Ready             bool
}

// NewBufferedStream bounds memory and requires a positive freshness budget.
func NewBufferedStream[T any](capacity int, maxAge time.Duration) *BufferedStream[T] {
	q := NewQueue[bufferedEvent[T]](capacity)
	if q == nil || maxAge <= 0 {
		return nil
	}
	return &BufferedStream[T]{queue: q, maxAge: maxAge}
}

// Begin replaces the connection and discards all old pending events.
func (s *BufferedStream[T]) Begin() (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ready = false
	s.queue.Reset()
	g, ok := s.sequence.Begin()
	if !ok || !s.freshness.Begin(g) {
		return 0, false
	}
	s.generation = g
	return g, true
}

// Snapshot establishes a baseline once per connection after external validation.
func (s *BufferedStream[T]) Snapshot(g, last uint64, received time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g != s.generation || s.ready || !s.freshness.Observe(g, received) {
		return false
	}
	s.ready = s.sequence.Snapshot(g, last)
	if s.ready {
		s.acceptedSnapshots++
	}
	return s.ready
}

// Push admits a contiguous update only while the previous observation is fresh.
func (s *BufferedStream[T]) Push(g, next uint64, received time.Time, value T) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g != s.generation || !s.ready {
		return false
	}
	if received.IsZero() || !s.healthyBacklog(g, received) {
		s.invalidate()
		return false
	}
	if !s.sequence.Accept(g, next) {
		_, _, ready, _ := s.sequence.State()
		if !ready {
			s.invalidate()
		}
		return false
	}
	if !s.freshness.Observe(g, received) || !s.queue.Push(bufferedEvent[T]{value: value, received: received}) {
		s.invalidate()
		return false
	}
	s.acceptedEvents++
	if depth, _, _ := s.queue.State(); depth > s.highWaterMark {
		s.highWaterMark = depth
	}
	return true
}

// Pop rejects superseded consumers and checks freshness before delivery.
func (s *BufferedStream[T]) Pop(g uint64, now time.Time) (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero T
	if g != s.generation || !s.ready {
		return zero, false
	}
	if !s.healthyBacklog(g, now) {
		s.invalidate()
		return zero, false
	}
	event, ok := s.queue.Pop()
	if !ok {
		return zero, false
	}
	if now.Before(event.received) || now.Sub(event.received) >= s.maxAge {
		s.invalidate()
		return zero, false
	}
	return event.value, true
}

// healthyBacklog checks both the latest observation and oldest pending event.
// Receipt times are nondecreasing, so checking the head is sufficient.
func (s *BufferedStream[T]) healthyBacklog(g uint64, now time.Time) bool {
	if !s.freshness.Healthy(g, now, s.maxAge) {
		return false
	}
	if event, ok := s.queue.Peek(); ok {
		return !now.Before(event.received) && now.Sub(event.received) < s.maxAge
	}
	return true
}

// Disconnect invalidates only the current generation.
func (s *BufferedStream[T]) Disconnect(g uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g == s.generation {
		s.invalidate()
	}
}

func (s *BufferedStream[T]) invalidate() {
	if s.ready {
		s.invalidations++
	}
	s.ready = false
	s.sequence.Disconnect(s.generation)
	s.freshness.Disconnect(s.generation)
	s.queue.Reset()
}

// Health reports current generation readiness and queue metrics without
// consuming an event. Expiry invalidates the backlog just as Pop does.
// A superseded observer cannot invalidate the current connection.
func (s *BufferedStream[T]) Health(g uint64, now time.Time) (ready bool, depth int, overflows uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g != s.generation || g == 0 {
		return false, 0, 0
	}
	if s.ready && !s.healthyBacklog(g, now) {
		s.invalidate()
	}
	depth, _, overflows = s.queue.State()
	return s.ready, depth, overflows
}

// Counters returns cumulative admission and invalidation diagnostics. These
// values are operational telemetry only and never imply trading authorization.
func (s *BufferedStream[T]) Counters() (snapshots, events, invalidations uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.acceptedSnapshots, s.acceptedEvents, s.invalidations
}

// Metrics returns cumulative stream counters and current bounded-queue state.
// Queue overflow is reported separately from general stream invalidations.
func (s *BufferedStream[T]) Metrics() StreamMetrics {
	s.mu.Lock()
	defer s.mu.Unlock()
	depth, _, overflows := s.queue.State()
	_, _, _, gaps := s.sequence.State()
	duplicates, stale, _ := s.sequence.Metrics()
	return StreamMetrics{
		AcceptedSnapshots: s.acceptedSnapshots,
		AcceptedEvents:    s.acceptedEvents,
		Invalidations:     s.invalidations,
		QueueOverflows:    overflows,
		SequenceGaps:      gaps,
		SequenceDuplicates: duplicates,
		SequenceStaleEvents: stale,
		QueueDepth:        depth,
		MaxQueueDepth:     s.highWaterMark,
		Ready:             s.ready,
	}
}
