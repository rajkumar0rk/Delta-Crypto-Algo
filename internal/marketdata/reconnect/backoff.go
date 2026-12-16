// Package reconnect contains bounded policies for recovering public market-data
// transports. It deliberately does not perform network I/O.
package reconnect

import (
	"errors"
	"time"
)

// Backoff computes capped exponential delays. A zero-value Backoff is invalid;
// construct policies with NewBackoff so accidental unbounded retry loops fail
// at configuration time.
type Backoff struct {
	base    time.Duration
	max     time.Duration
	attempt uint32
}

// NewBackoff creates a deterministic exponential backoff policy.
func NewBackoff(base, max time.Duration) (*Backoff, error) {
	if base <= 0 {
		return nil, errors.New("reconnect base delay must be positive")
	}
	if max < base {
		return nil, errors.New("reconnect maximum delay must be at least the base delay")
	}
	return &Backoff{base: base, max: max}, nil
}

// Next returns the next delay, capped at the configured maximum. Once capped,
// the internal attempt counter stops increasing.
func (b *Backoff) Next() time.Duration {
	if b == nil || b.base <= 0 || b.max < b.base {
		return 0
	}
	delay := b.base
	for i := uint32(0); i < b.attempt && delay < b.max; i++ {
		if delay > b.max/2 {
			delay = b.max
			break
		}
		delay *= 2
	}
	if delay > b.max {
		delay = b.max
	}
	if delay < b.max {
		b.attempt++
	}
	return delay
}

// Reset starts a new retry sequence after the transport has recovered.
func (b *Backoff) Reset() {
	if b != nil {
		b.attempt = 0
	}
}
