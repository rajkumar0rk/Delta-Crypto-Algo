package marketdata

// Drain removes up to limit queued values in FIFO order under one lock.
// It returns no values while recovery is required. A non-positive limit is
// a no-op. The returned slice is caller-owned and cannot mutate queue storage.
func (q *Queue[T]) Drain(limit int) []T {
	if limit <= 0 {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.failed || q.size == 0 {
		return nil
	}
	if limit > q.size {
		limit = q.size
	}
	out := make([]T, limit)
	for i := range out {
		out[i] = q.items[q.head]
		var zero T
		q.items[q.head] = zero
		q.head = (q.head + 1) % len(q.items)
		q.size--
	}
	return out
}
