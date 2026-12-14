package marketdata

import "time"

// Drain returns up to limit fresh events from the active generation in FIFO
// order. The operation is serialized with Push/Pop/Disconnect. If any event
// in the selected batch is stale or from the future, the generation is
// invalidated and no batch is delivered. A nil result means no admissible
// batch; it is not a trading-readiness signal.
func (s *BufferedStream[T]) Drain(g uint64, now time.Time, limit int) []T {
	if limit <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if g != s.generation || !s.ready || !s.healthyBacklog(g, now) {
		if g == s.generation && s.ready {
			s.invalidate()
		}
		return nil
	}
	events := s.queue.Drain(limit)
	if len(events) == 0 {
		return nil
	}
	out := make([]T, len(events))
	for i, event := range events {
		if event.received.IsZero() || now.Before(event.received) || now.Sub(event.received) >= s.maxAge {
			s.invalidate()
			return nil
		}
		out[i] = event.value
	}
	return out
}
