package marketdata

import (
	"errors"
	"math"
	"sync"
	"time"
)

var ErrInvalidBackoff = errors.New("invalid reconnect backoff configuration")

// BackoffConfig bounds reconnect pressure. MaxAttempts must be positive;
// jitter is a fraction in [0,1]. Random must return a value in [0,1).
type BackoffConfig struct {
	Initial time.Duration
	Maximum time.Duration
	Multiplier float64
	Jitter float64
	MaxAttempts uint32
	Random func() float64
}

// ReconnectBackoff produces bounded exponential delays.
type ReconnectBackoff struct {
	mu sync.Mutex
	config BackoffConfig
	attempt uint32
}

func NewReconnectBackoff(c BackoffConfig) (*ReconnectBackoff, error) {
	if c.Initial <= 0 || c.Maximum < c.Initial || c.Multiplier < 1 ||
		math.IsNaN(c.Multiplier) || math.IsInf(c.Multiplier, 0) ||
		c.Jitter < 0 || c.Jitter > 1 || math.IsNaN(c.Jitter) ||
		math.IsInf(c.Jitter, 0) || c.MaxAttempts == 0 || c.Random == nil {
		return nil, ErrInvalidBackoff
	}
	return &ReconnectBackoff{config:c}, nil
}

// Next returns the next delay or false when the retry budget is exhausted.
// Invalid random samples fail closed without consuming an attempt.
func (b *ReconnectBackoff) Next() (time.Duration, bool) {
	if b == nil { return 0, false }
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.attempt >= b.config.MaxAttempts { return 0, false }
	base := float64(b.config.Initial)
	for i:=uint32(0); i<b.attempt; i++ {
		base *= b.config.Multiplier
		if base >= float64(b.config.Maximum) || math.IsInf(base,0) {
			base = float64(b.config.Maximum)
			break
		}
	}
	if base > float64(b.config.Maximum) { base = float64(b.config.Maximum) }
	sample := b.config.Random()
	if math.IsNaN(sample) || sample < 0 || sample >= 1 { return 0, false }
	delay := base * (1 + (2*sample-1)*b.config.Jitter)
	if delay > float64(b.config.Maximum) { delay = float64(b.config.Maximum) }
	if delay < 1 { delay = 1 }
	b.attempt++
	return time.Duration(delay), true
}

// Reset starts a fresh retry budget after a connection is established.
func (b *ReconnectBackoff) Reset() {
	if b == nil { return }
	b.mu.Lock(); b.attempt = 0; b.mu.Unlock()
}

// Attempts reports delays issued since the last reset.
func (b *ReconnectBackoff) Attempts() uint32 {
	if b == nil { return 0 }
	b.mu.Lock(); defer b.mu.Unlock()
	return b.attempt
}
