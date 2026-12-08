package marketdata

import "sync"

// Queue is a bounded FIFO for one feed generation. Overflow invalidates the
// entire backlog; consumers must recover from a fresh snapshot before Reset.
// Values must be immutable after admission.
type Queue[T any] struct {
	mu         sync.Mutex
	items      []T
	head, size int
	failed     bool
	overflows  uint64
}

// NewQueue rejects invalid or excessive capacities before allocating memory.
func NewQueue[T any](capacity int) *Queue[T] {
	if capacity <= 0 || capacity > 65536 {
		return nil
	}
	return &Queue[T]{items: make([]T, capacity)}
}

// Push never waits for consumer capacity. A full queue fails closed.
func (q *Queue[T]) Push(value T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.failed || len(q.items) == 0 {
		return false
	}
	if q.size == len(q.items) {
		q.failed = true
		q.overflows++
		q.clear()
		return false
	}
	q.items[(q.head+q.size)%len(q.items)] = value
	q.size++
	return true
}

// Peek returns the oldest admitted item without consuming it.
func (q *Queue[T]) Peek() (T, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var zero T
	if q.failed || q.size == 0 {
		return zero, false
	}
	return q.items[q.head], true
}

// Pop returns the oldest admitted item, unless recovery is required.
func (q *Queue[T]) Pop() (T, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var zero T
	if q.failed || q.size == 0 {
		return zero, false
	}
	value := q.items[q.head]
	q.items[q.head] = zero
	q.head = (q.head + 1) % len(q.items)
	q.size--
	return value, true
}

// Reset discards queued events. Call only after external snapshot recovery,
// with the previous producer and consumer generation stopped.
func (q *Queue[T]) Reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.clear()
	q.failed = false
}

func (q *Queue[T]) clear() {
	clear(q.items)
	q.head, q.size = 0, 0
}

// State exposes queue depth, recovery requirement and cumulative overflows.
func (q *Queue[T]) State() (depth int, failed bool, overflows uint64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.size, q.failed, q.overflows
}
