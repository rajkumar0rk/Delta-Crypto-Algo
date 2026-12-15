// Package reconnect contains deterministic, bounded reconnect timing policy
// for public market-data transports. It has no network or trading capabilities.
package reconnect

import (
	"errors"
	"time"
)

var (
	ErrInvalidPolicy = errors.New("invalid reconnect policy")
	ErrInvalidAttempt = errors.New("attempt must be >= 1")
	ErrInvalidDraw = errors.New("random draw must be in [0, upper)")
)

// Policy uses capped exponential full jitter. Base and Max are strictly
// positive; Max must be >= Base. Full jitter reduces synchronized reconnect
// storms while preserving a hard upper bound.
type Policy struct {
	Base time.Duration
	Max  time.Duration
}

// Delay returns a uniformly selected delay in [0, exponentialCap].
// attempt is 1-based. draw must return an integer in [0, upper); injecting it
// keeps behavior reproducible in tests and avoids hidden global RNG state.
func (p Policy) Delay(attempt uint64, draw func(upper uint64) (uint64, error)) (time.Duration, error) {
	if p.Base <= 0 || p.Max < p.Base || draw == nil {
		return 0, ErrInvalidPolicy
	}
	if attempt == 0 {
		return 0, ErrInvalidAttempt
	}

	cap := uint64(p.Base)
	max := uint64(p.Max)
	// Saturating doubling avoids overflow even for adversarially large attempts.
	for i := uint64(1); i < attempt && cap < max; i++ {
		if cap > max/2 {
			cap = max
		} else {
			cap *= 2
		}
	}
	if cap > max {
		cap = max
	}
	n, err := draw(cap)
	if err != nil {
		return 0, err
	}
	if n >= cap {
		return 0, ErrInvalidDraw
	}
	return time.Duration(n), nil
}

// Counter tracks consecutive failed connection attempts. Reset it only after
// the transport has remained healthy for the caller's chosen stability window;
// merely completing a handshake must not erase retry history.
type Counter struct{ failures uint64 }

func (c *Counter) Failed() uint64 {
	if c.failures != ^uint64(0) {
		c.failures++
	}
	return c.failures
}

func (c *Counter) Stable() { c.failures = 0 }

func (c Counter) Attempts() uint64 { return c.failures }
