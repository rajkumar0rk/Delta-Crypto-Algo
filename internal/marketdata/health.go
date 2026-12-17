// Package marketdata contains transport-independent market-data health primitives.
package marketdata

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrInvalidHealthConfig = errors.New("market-data health timeout must be positive")
	ErrInvalidHeartbeat    = errors.New("heartbeat time must be non-zero and monotonic")
)

// FeedHealth tracks transport liveness without triggering trading actions.
type FeedHealth struct {
	mu          sync.RWMutex
	timeout     time.Duration
	lastSeen    time.Time
	received    uint64
	invalidated uint64
}

// HealthSnapshot is an immutable point-in-time liveness view.
type HealthSnapshot struct {
	Healthy       bool
	LastHeartbeat time.Time
	Age           time.Duration
	Received      uint64
	Invalidated   uint64
}

// NewFeedHealth creates a fail-closed tracker, unhealthy until first heartbeat.
func NewFeedHealth(timeout time.Duration) (*FeedHealth, error) {
	if timeout <= 0 { return nil, ErrInvalidHealthConfig }
	return &FeedHealth{timeout: timeout}, nil
}

// Heartbeat records a monotonic heartbeat; delayed frames cannot revive a feed.
func (h *FeedHealth) Heartbeat(at time.Time) error {
	if at.IsZero() { return ErrInvalidHeartbeat }
	at = at.UTC()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.lastSeen.IsZero() && at.Before(h.lastSeen) {
		h.invalidated++
		return ErrInvalidHeartbeat
	}
	h.lastSeen = at
	h.received++
	return nil
}

// Snapshot evaluates freshness. Uninitialized and future-dated feeds fail closed.
func (h *FeedHealth) Snapshot(now time.Time) HealthSnapshot {
	now = now.UTC()
	h.mu.RLock()
	defer h.mu.RUnlock()
	s := HealthSnapshot{LastHeartbeat:h.lastSeen, Received:h.received, Invalidated:h.invalidated}
	if h.lastSeen.IsZero() || now.Before(h.lastSeen) { return s }
	s.Age = now.Sub(h.lastSeen)
	s.Healthy = s.Age <= h.timeout
	return s
}
