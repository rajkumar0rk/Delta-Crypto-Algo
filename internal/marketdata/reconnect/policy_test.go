package reconnect

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestDelayUsesCappedExponentialFullJitter(t *testing.T) {
	p := Policy{Base: 100 * time.Millisecond, Max: 500 * time.Millisecond}
	tests := []struct {
		attempt uint
		jitter float64
		want time.Duration
	}{
		{0, 1, 100 * time.Millisecond},
		{1, .5, 100 * time.Millisecond},
		{2, .25, 100 * time.Millisecond},
		{3, 1, 500 * time.Millisecond},
		{1000, .5, 250 * time.Millisecond},
		{1000, 0, 0},
	}
	for _, tt := range tests {
		got, err := p.Delay(tt.attempt, tt.jitter)
		if err != nil || got != tt.want {
			t.Fatalf("Delay(%d, %v) = %v, %v; want %v", tt.attempt, tt.jitter, got, err, tt.want)
		}
	}
}

func TestDelayRejectsInvalidPolicyAndJitter(t *testing.T) {
	cases := []struct {
		name string
		p Policy
		jitter float64
	}{
		{"zero base", Policy{Max: time.Second}, .5},
		{"zero max", Policy{Base: time.Millisecond}, .5},
		{"base exceeds max", Policy{Base: time.Second, Max: time.Millisecond}, .5},
		{"negative jitter", Policy{Base: time.Millisecond, Max: time.Second}, -.1},
		{"jitter above one", Policy{Base: time.Millisecond, Max: time.Second}, 1.1},
		{"nan jitter", Policy{Base: time.Millisecond, Max: time.Second}, math.NaN()},
		{"infinite jitter", Policy{Base: time.Millisecond, Max: time.Second}, math.Inf(1)},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.p.Delay(0, tt.jitter); !errors.Is(err, ErrInvalidBackoffInput) {
				t.Fatalf("expected ErrInvalidBackoffInput, got %v", err)
			}
		})
	}
}

func TestDelayNeverExceedsCapAtLargeAttempt(t *testing.T) {
	p := Policy{Base: time.Nanosecond, Max: time.Duration(math.MaxInt64)}
	got, err := p.Delay(^uint(0), 1)
	if err != nil || got != p.Max {
		t.Fatalf("large attempt = %v, %v; want %v", got, err, p.Max)
	}
}
