// Package marketdata contains transport-independent public feed safeguards.
package marketdata

import "sync"

// Sequence tracks one independently sequenced stream. A gap invalidates the
// stream until a fresh snapshot explicitly establishes a new baseline.
type Sequence struct {
	mu sync.Mutex
	last  uint64
	ready bool
	gaps  uint64
}

// Snapshot establishes a baseline after the caller validates a full snapshot.
func (s *Sequence) Snapshot(last uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = last
	s.ready = true
}

// Accept admits only the next contiguous sequence. Duplicate or older events
// are ignored; a forward gap invalidates the baseline.
func (s *Sequence) Accept(next uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready || next <= s.last {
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

// State returns a consistent diagnostic snapshot, not trading authorization.
func (s *Sequence) State() (last uint64, ready bool, gaps uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.ready, s.gaps
}
