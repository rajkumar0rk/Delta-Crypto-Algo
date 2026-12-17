package marketdata

import (
	"errors"
	"math"
	"time"
)

var ErrInvalidBackoffPolicy = errors.New("invalid reconnect backoff policy")

// BackoffPolicy bounds reconnect delays and applies symmetric jitter.
// Jitter must return a value in [0,1]; 0.5 means no adjustment.
type BackoffPolicy struct {
	Base       time.Duration
	Max        time.Duration
	Multiplier float64
	Jitter     float64
	Random     func() float64
}

func (p BackoffPolicy) Validate() error {
	if p.Base <= 0 || p.Max < p.Base || math.IsNaN(p.Multiplier) || math.IsInf(p.Multiplier, 0) || p.Multiplier < 1 || math.IsNaN(p.Jitter) || math.IsInf(p.Jitter, 0) || p.Jitter < 0 || p.Jitter > 1 {
		return ErrInvalidBackoffPolicy
	}
	if p.Jitter > 0 && p.Random == nil {
		return ErrInvalidBackoffPolicy
	}
	return nil
}

// Delay returns the delay for a zero-based retry attempt. The result is always
// positive and never exceeds Max, including after jitter is applied.
func (p BackoffPolicy) Delay(attempt uint32) (time.Duration, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	d := float64(p.Base)
	for i := uint32(0); i < attempt && d < float64(p.Max); i++ {
		d *= p.Multiplier
		if math.IsInf(d, 0) || d > float64(p.Max) {
			d = float64(p.Max)
		}
	}
	if d > float64(p.Max) {
		d = float64(p.Max)
	}
	if p.Jitter > 0 {
		r := p.Random()
		if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 || r > 1 {
			return 0, ErrInvalidBackoffPolicy
		}
		factor := 1 + (2*r-1)*p.Jitter
		d *= factor
	}
	if d > float64(p.Max) {
		d = float64(p.Max)
	}
	if d < 1 {
		d = 1
	}
	return time.Duration(d), nil
}
