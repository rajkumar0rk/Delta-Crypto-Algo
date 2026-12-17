package marketdata

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestBackoffDelayExponentialAndCapped(t *testing.T) {
	p := BackoffPolicy{Base: 100 * time.Millisecond, Max: 500 * time.Millisecond, Multiplier: 2}
	want := []time.Duration{100, 200, 400, 500, 500}
	for i, expected := range want {
		got, err := p.Delay(uint32(i))
		if err != nil || got != expected*time.Millisecond {
			t.Fatalf("attempt %d: got %s, err %v; want %s", i, got, err, expected*time.Millisecond)
		}
	}
}

func TestBackoffJitterIsSymmetricAndBounded(t *testing.T) {
	for _, tc := range []struct{ random float64; want time.Duration }{
		{0, 80 * time.Millisecond}, {0.5, 100 * time.Millisecond}, {1, 120 * time.Millisecond},
	} {
		p := BackoffPolicy{Base: 100 * time.Millisecond, Max: 120 * time.Millisecond, Multiplier: 2, Jitter: .2, Random: func() float64 { return tc.random }}
		got, err := p.Delay(0)
		if err != nil || got != tc.want {
			t.Fatalf("random %v: got %s, err %v; want %s", tc.random, got, err, tc.want)
		}
	}
}

func TestBackoffRejectsInvalidConfigurationAndRandomness(t *testing.T) {
	cases := []BackoffPolicy{
		{Base: 0, Max: time.Second, Multiplier: 2},
		{Base: time.Second, Max: time.Millisecond, Multiplier: 2},
		{Base: time.Millisecond, Max: time.Second, Multiplier: math.NaN()},
		{Base: time.Millisecond, Max: time.Second, Multiplier: .5},
		{Base: time.Millisecond, Max: time.Second, Multiplier: 2, Jitter: .2},
		{Base: time.Millisecond, Max: time.Second, Multiplier: 2, Jitter: 1.1},
	}
	for i, p := range cases {
		if _, err := p.Delay(0); !errors.Is(err, ErrInvalidBackoffPolicy) {
			t.Errorf("case %d: expected invalid policy, got %v", i, err)
		}
	}
	p := BackoffPolicy{Base: time.Millisecond, Max: time.Second, Multiplier: 2, Jitter: .1, Random: func() float64 { return math.NaN() }}
	if _, err := p.Delay(0); !errors.Is(err, ErrInvalidBackoffPolicy) {
		t.Fatalf("expected invalid random value, got %v", err)
	}
}

func TestBackoffLargeAttemptDoesNotOverflow(t *testing.T) {
	p := BackoffPolicy{Base: time.Nanosecond, Max: time.Hour, Multiplier: 10}
	got, err := p.Delay(math.MaxUint32)
	if err != nil || got != time.Hour {
		t.Fatalf("got %s, err %v", got, err)
	}
}
