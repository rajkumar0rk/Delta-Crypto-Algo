package delta

import (
	"errors"
	"math"
	"time"
)

var ErrInvalidReconnectPolicy = errors.New("invalid reconnect policy")

// ReconnectPolicy bounds retry delays for public market-data transports.
// JitterSample must be in [0,1]; callers should supply a fresh independent
// sample for each retry. A value of 1 yields the full-jitter interval [0, cap].
type ReconnectPolicy struct {
	BaseDelay time.Duration
	MaxDelay  time.Duration
	Jitter    float64
}

// Delay returns a capped exponential delay with downward jitter. Attempt is
// zero-based. Invalid policies and non-finite/out-of-range samples fail closed.
func (p ReconnectPolicy) Delay(attempt uint, jitterSample float64) (time.Duration, error) {
	if p.BaseDelay <= 0 || p.MaxDelay <= 0 || p.MaxDelay < p.BaseDelay ||
		math.IsNaN(p.Jitter) || math.IsInf(p.Jitter, 0) || p.Jitter < 0 || p.Jitter > 1 ||
		math.IsNaN(jitterSample) || math.IsInf(jitterSample, 0) || jitterSample < 0 || jitterSample > 1 {
		return 0, ErrInvalidReconnectPolicy
	}

	capDelay := p.BaseDelay
	for i := uint(0); i < attempt && capDelay < p.MaxDelay; i++ {
		// Compare before doubling to avoid duration overflow.
		if capDelay > p.MaxDelay/2 {
			capDelay = p.MaxDelay
			break
		}
		capDelay *= 2
		if capDelay > p.MaxDelay {
			capDelay = p.MaxDelay
		}
	}

	factor := 1 - p.Jitter + p.Jitter*jitterSample
	if factor == 1 {
		return capDelay, nil
	}
	delay := time.Duration(float64(capDelay) * factor)
	if delay < 0 {
		return 0, ErrInvalidReconnectPolicy
	}
	return delay, nil
}
