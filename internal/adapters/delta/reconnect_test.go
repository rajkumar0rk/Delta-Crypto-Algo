package delta

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestReconnectPolicyCapsExponentialGrowth(t *testing.T) {
	p := ReconnectPolicy{BaseDelay: 100 * time.Millisecond, MaxDelay: 500 * time.Millisecond}
	for attempt, want := range []time.Duration{100, 200, 400, 500, 500, 500} {
		got, err := p.Delay(uint(attempt), 1)
		if err != nil || got != want*time.Millisecond {
			t.Fatalf("attempt %d: got %v, err %v; want %v", attempt, got, err, want*time.Millisecond)
		}
	}
}

func TestReconnectPolicyJitterBounds(t *testing.T) {
	p := ReconnectPolicy{BaseDelay: time.Second, MaxDelay: 8 * time.Second, Jitter: 0.5}
	low, err := p.Delay(2, 0)
	if err != nil { t.Fatal(err) }
	high, err := p.Delay(2, 1)
	if err != nil { t.Fatal(err) }
	if low != 2*time.Second || high != 4*time.Second {
		t.Fatalf("jitter range = [%v,%v], want [2s,4s]", low, high)
	}
}

func TestReconnectPolicyRejectsInvalidInputs(t *testing.T) {
	cases := []struct {
		name string
		p ReconnectPolicy
		sample float64
	}{
		{"zero base", ReconnectPolicy{MaxDelay: time.Second}, 0.5},
		{"max below base", ReconnectPolicy{BaseDelay: time.Second, MaxDelay: time.Millisecond}, 0.5},
		{"negative jitter", ReconnectPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second, Jitter: -0.1}, 0.5},
		{"jitter over one", ReconnectPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second, Jitter: 1.1}, 0.5},
		{"nan sample", ReconnectPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second}, math.NaN()},
		{"infinite sample", ReconnectPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second}, math.Inf(1)},
		{"sample below zero", ReconnectPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second}, -0.01},
		{"sample above one", ReconnectPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second}, 1.01},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.p.Delay(0, tc.sample)
			if !errors.Is(err, ErrInvalidReconnectPolicy) { t.Fatalf("got %v", err) }
		})
	}
}

func TestReconnectPolicyLargeAttemptDoesNotOverflow(t *testing.T) {
	p := ReconnectPolicy{BaseDelay: time.Nanosecond, MaxDelay: time.Duration(math.MaxInt64)}
	got, err := p.Delay(^uint(0), 1)
	if err != nil { t.Fatal(err) }
	if got != p.MaxDelay { t.Fatalf("got %v, want cap %v", got, p.MaxDelay) }
}

func TestReconnectPolicyZeroJitterIsStable(t *testing.T) {
	p := ReconnectPolicy{BaseDelay: 250 * time.Millisecond, MaxDelay: time.Second}
	for _, sample := range []float64{0, 0.25, 0.5, 1} {
		got, err := p.Delay(1, sample)
		if err != nil || got != 500*time.Millisecond {
			t.Fatalf("sample %v: got %v, err %v", sample, got, err)
		}
	}
}
