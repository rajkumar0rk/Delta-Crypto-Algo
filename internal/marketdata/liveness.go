package marketdata

import (
	"errors"
	"sync"
	"time"
)

var ErrInvalidTimeout = errors.New("heartbeat timeout must be positive")

// FeedHealth is a point-in-time view of a public market-data connection.
type FeedHealth struct {
	Connected bool
	Healthy   bool
	LastSeen  time.Time
	Age       time.Duration
}

// Liveness tracks transport and heartbeat freshness independently of the
// websocket implementation. Callers must supply exchange/receipt event time
// consistently; out-of-order observations never move the watermark backward.
type Liveness struct {
	mu        sync.RWMutex
	connected bool
	lastSeen  time.Time
}

func (l *Liveness) Connected() {
	l.mu.Lock()
	l.connected = true
	l.mu.Unlock()
}

func (l *Liveness) Disconnected() {
	l.mu.Lock()
	l.connected = false
	l.mu.Unlock()
}

// ObserveHeartbeat records a heartbeat or valid market event. Zero timestamps
// are rejected so an uninitialized clock cannot make a feed appear fresh.
func (l *Liveness) ObserveHeartbeat(at time.Time) bool {
	if at.IsZero() {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if at.After(l.lastSeen) {
		l.lastSeen = at
		return true
	}
	return false
}

// Health is fail-closed: a disconnected or stale feed is never healthy.
func (l *Liveness) Health(now time.Time, timeout time.Duration) (FeedHealth, error) {
	if timeout <= 0 {
		return FeedHealth{}, ErrInvalidTimeout
	}
	l.mu.RLock()
	connected, last := l.connected, l.lastSeen
	l.mu.RUnlock()
	age := time.Duration(0)
	fresh := false
	if !last.IsZero() && !now.Before(last) {
		age = now.Sub(last)
		fresh = age <= timeout
	}
	return FeedHealth{Connected: connected, Healthy: connected && fresh, LastSeen: last, Age: age}, nil
}
