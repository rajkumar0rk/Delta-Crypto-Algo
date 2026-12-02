package marketdata

import (
	"sync"
	"time"
)

// Freshness tracks receipt times for one connection generation. It uses
// caller-supplied local clock values, never exchange timestamps. A stale
// generation must be replaced before it can become healthy again.
type Freshness struct {
	mu         sync.Mutex
	generation uint64
	last       time.Time
	active     bool
}

// Begin invalidates previous observations and starts a newer generation.
func (f *Freshness) Begin(generation uint64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if generation == 0 || generation <= f.generation {
		return false
	}
	f.generation = generation
	f.last = time.Time{}
	f.active = true
	return true
}

// Observe records a validated event from the current connection.
func (f *Freshness) Observe(generation uint64, received time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active || generation != f.generation || received.IsZero() || received.Before(f.last) {
		return false
	}
	f.last = received
	return true
}

// Healthy checks freshness and latches expiry or clock regression. Callers
// must check before consuming data; this is not trading authorization.
func (f *Freshness) Healthy(generation uint64, now time.Time, maxAge time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active || generation != f.generation || f.last.IsZero() || maxAge <= 0 {
		return false
	}
	if now.Before(f.last) || now.Sub(f.last) >= maxAge {
		f.active = false
		return false
	}
	return true
}

// Disconnect ignores callbacks from superseded connections.
func (f *Freshness) Disconnect(generation uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if generation == f.generation {
		f.active = false
	}
}
