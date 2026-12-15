// Package heartbeat provides fail-closed freshness tracking for public market-data
// heartbeat frames. It deliberately has no transport or trading side effects.
package heartbeat

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrInvalidTimeout = errors.New("heartbeat timeout must be positive")
	ErrZeroTime       = errors.New("heartbeat timestamp must be non-zero")
	ErrOutOfOrder     = errors.New("heartbeat timestamp moved backwards")
)

// Monitor considers a stream healthy only after a heartbeat has been observed
// and its age is within Timeout. All methods are safe for concurrent use.
type Monitor struct {
	mu      sync.RWMutex
	timeout time.Duration
	last    time.Time
	seen    bool
}

// New constructs a freshness monitor. A zero or negative timeout is rejected.
func New(timeout time.Duration) (*Monitor, error) {
	if timeout <= 0 {
		return nil, ErrInvalidTimeout
	}
	return &Monitor{timeout: timeout}, nil
}

// Observe records a heartbeat's receive timestamp. Older frames are rejected
// rather than allowing delayed traffic to make a dead connection appear fresh.
func (m *Monitor) Observe(at time.Time) error {
	if at.IsZero() {
		return ErrZeroTime
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen && at.Before(m.last) {
		return ErrOutOfOrder
	}
	m.last, m.seen = at, true
	return nil
}

// Healthy reports freshness at now. Uninitialized, future-dated, and expired
// observations all fail closed. The timeout boundary itself is healthy.
func (m *Monitor) Healthy(now time.Time) bool {
	if now.IsZero() {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.seen || now.Before(m.last) {
		return false
	}
	return now.Sub(m.last) <= m.timeout
}

// LastSeen returns the last accepted timestamp and whether one exists.
func (m *Monitor) LastSeen() (time.Time, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.last, m.seen
}
