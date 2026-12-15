// Package marketdata contains transport-independent public feed safeguards.
package marketdata

import "sync"

// Sequence tracks one independently sequenced stream. A gap invalidates the
// stream until a fresh snapshot explicitly establishes a new baseline.
type Sequence struct {
	mu    sync.Mutex
	last  uint64
	ready bool
	gaps      uint64
	duplicates uint64
	stale      uint64
}

// Snapshot establishes a baseline after the caller validates a full snapshot.
// It is retained as a convenience wrapper; rejected baselines leave state
// unchanged. Prefer EstablishSnapshot when the caller needs rejection feedback.
func (s *Sequence) Snapshot(last uint64) {
	_ = s.EstablishSnapshot(last)
}

// EstablishSnapshot accepts a baseline only while invalidated and never lets
// a stream's sequence watermark move backwards. Recovery must be monotonic;
// connection restarts that reset sequence numbers require a new Sequence.
func (s *Sequence) EstablishSnapshot(last uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready || last < s.last {
		return false
	}
	s.last = last
	s.ready = true
	return true
}

// Accept admits only the next contiguous sequence. Duplicate or older events
// are ignored; a forward gap invalidates the baseline.
func (s *Sequence) Accept(next uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready {
		return false
	}
	if next == s.last {
		s.duplicates++
		return false
	}
	if next < s.last {
		s.stale++
		return false
	}
	if next-s.last != 1 {
		s.ready = false
		s.gaps++
		return false
	}
	s.last = next
	return true
}

// Disconnect invalidates the baseline before reconnect or resubscription.
func (s *Sequence) Disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ready = false
}

// Metrics returns cumulative duplicate, stale and gap diagnostics. These are
// operational counters only and never imply trading authorization.
func (s *Sequence) Metrics() (duplicates, stale, gaps uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.duplicates, s.stale, s.gaps
}

// State returns a consistent diagnostic snapshot, not trading authorization.
func (s *Sequence) State() (last uint64, ready bool, gaps uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.ready, s.gaps
}

// SessionSequence isolates callbacks from superseded connections. Each stream
// owns one instance; Begin invalidates the previous baseline before returning
// a new generation. Zero is never a valid generation.
type SessionSequence struct {
	mu         sync.Mutex
	generation uint64
	active     bool
	sequence   Sequence
}

// Begin starts a new connection generation. Exhaustion fails closed.
func (s *SessionSequence) Begin() (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence.Disconnect()
	s.active = false
	if s.generation == ^uint64(0) {
		return 0, false
	}
	s.generation++
	s.active = true
	return s.generation, true
}

// Snapshot admits a caller-validated snapshot only for the current connection.
func (s *SessionSequence) Snapshot(generation, last uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active || generation != s.generation {
		return false
	}
	return s.sequence.EstablishSnapshot(last)
}

// Accept rejects late callbacks without modifying the current baseline.
func (s *SessionSequence) Accept(generation, next uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active && generation == s.generation && s.sequence.Accept(next)
}

// Disconnect invalidates only the connection that actually disconnected.
func (s *SessionSequence) Disconnect(generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active && generation == s.generation {
		s.active = false
		s.sequence.Disconnect()
	}
}

// State reports the current generation and sequence diagnostics atomically.
func (s *SessionSequence) State() (generation, last uint64, ready bool, gaps uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	last, ready, gaps = s.sequence.State()
	return s.generation, last, ready, gaps
}
