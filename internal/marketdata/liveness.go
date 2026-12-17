// Package marketdata contains transport-independent market-data health primitives.
package marketdata

import (
	"errors"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidStreamKey = errors.New("marketdata: venue, channel and symbol are required")
	ErrInvalidTTL       = errors.New("marketdata: freshness TTL must be positive")
)

type StreamKey struct {
	Venue   string
	Channel string
	Symbol  string
}

func (k StreamKey) valid() bool {
	return strings.TrimSpace(k.Venue) != "" && strings.TrimSpace(k.Channel) != "" && strings.TrimSpace(k.Symbol) != "" &&
		k.Venue == strings.TrimSpace(k.Venue) && k.Channel == strings.TrimSpace(k.Channel) && k.Symbol == strings.TrimSpace(k.Symbol)
}

type FeedHealth struct {
	Key       StreamKey
	LastSeen  time.Time
	Healthy   bool
	StaleFor  time.Duration
	HasSignal bool
}

// LivenessTracker tracks independent feed activity. It does not establish sequence
// synchronization: callers must combine this signal with snapshot/delta integrity.
type LivenessTracker struct {
	mu       sync.RWMutex
	ttl      time.Duration
	lastSeen map[StreamKey]time.Time
	now      func() time.Time
}

func NewLivenessTracker(ttl time.Duration) (*LivenessTracker, error) {
	if ttl <= 0 {
		return nil, ErrInvalidTTL
	}
	return &LivenessTracker{ttl: ttl, lastSeen: make(map[StreamKey]time.Time), now: time.Now}, nil
}

// Observe records an authenticated transport-level heartbeat or market event.
// A timestamp from the exchange is deliberately not accepted; local receipt time
// prevents clock skew and future-dated payloads from masking a dead connection.
func (t *LivenessTracker) Observe(key StreamKey) error {
	if !key.valid() {
		return ErrInvalidStreamKey
	}
	now := t.now()
	t.mu.Lock()
	t.lastSeen[key] = now
	t.mu.Unlock()
	return nil
}

func (t *LivenessTracker) Health(key StreamKey) (FeedHealth, error) {
	if !key.valid() {
		return FeedHealth{}, ErrInvalidStreamKey
	}
	now := t.now()
	t.mu.RLock()
	last, ok := t.lastSeen[key]
	t.mu.RUnlock()
	if !ok {
		return FeedHealth{Key: key, Healthy: false}, nil
	}
	age := now.Sub(last)
	// A clock moving backwards must fail closed rather than report fresh data.
	if age < 0 {
		age = t.ttl
	}
	return FeedHealth{Key: key, LastSeen: last, HasSignal: true, Healthy: age <= t.ttl, StaleFor: maxDuration(0, age-t.ttl)}, nil
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b { return a }
	return b
}
