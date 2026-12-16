// Package reconnect provides bounded retry timing for public market-data feeds.
package reconnect

import (
	"errors"
	"time"
)

var ErrInvalidBackoffInput = errors.New("invalid reconnect backoff input")

// Policy computes capped exponential full-jitter delays. Attempt is zero-based;
// jitter must be in [0,1]. Supplying jitter explicitly keeps behavior testable.
type Policy struct {
	Base time.Duration
	Max  time.Duration
}

// Delay returns a delay in [0, min(Base*2^attempt, Max)].
func (p Policy) Delay(attempt uint, jitter float64) (time.Duration, error) {
	if p.Base <= 0 || p.Max <= 0 || p.Base > p.Max || jitter < 0 || jitter > 1 || jitter != jitter {
		return 0, ErrInvalidBackoffInput
	}

	ceiling := p.Base
	for i := uint(0); i < attempt && ceiling < p.Max; i++ {
		if ceiling > p.Max/2 {
			ceiling = p.Max
			break
		}
		ceiling *= 2
	}
	if ceiling > p.Max {
		ceiling = p.Max
	}
	if jitter == 1 {
		return ceiling, nil
	}
	return time.Duration(float64(ceiling) * jitter), nil
}
