package reconnect

import (
	"errors"
	"math"
	"testing"
	"time"
)

func fixed(n uint64) func(uint64) (uint64, error) {
	return func(upper uint64) (uint64, error) {
		if n >= upper { return n, nil }
		return n, nil
	}
}

func TestDelayFullJitterAndCaps(t *testing.T) {
	p := Policy{Base: 100*time.Millisecond, Max: 500*time.Millisecond}
	cases := []struct{ attempt, draw uint64; want time.Duration }{
		{1, 0, 0}, {1, 99, 99*time.Millisecond},
		{2, 199, 199*time.Millisecond}, {3, 399, 399*time.Millisecond},
		{4, 499, 499*time.Millisecond}, {40, 250, 250*time.Millisecond},
	}
	for _, tc := range cases {
		got, err := p.Delay(tc.attempt, fixed(tc.draw))
		if err != nil || got != tc.want { t.Fatalf("attempt %d: got %v err %v want %v", tc.attempt, got, err, tc.want) }
	}
}

func TestDelayRejectsInvalidInputsAndDraw(t *testing.T) {
	p := Policy{Base: time.Millisecond, Max: time.Second}
	if _, err := p.Delay(0, fixed(0)); !errors.Is(err, ErrInvalidAttempt) { t.Fatalf("attempt: %v", err) }
	for _, bad := range []Policy{{}, {Base: 0, Max: time.Second}, {Base: time.Second, Max: time.Millisecond}} {
		if _, err := bad.Delay(1, fixed(0)); !errors.Is(err, ErrInvalidPolicy) { t.Fatalf("policy: %v", err) }
	}
	if _, err := p.Delay(1, nil); !errors.Is(err, ErrInvalidPolicy) { t.Fatalf("nil draw: %v", err) }
	if _, err := p.Delay(1, fixed(1)); !errors.Is(err, ErrInvalidDraw) { t.Fatalf("out of range draw accepted") }
}

func TestDelayPropagatesEntropyFailure(t *testing.T) {
	want := errors.New("entropy unavailable")
	_, err := (Policy{Base: time.Millisecond, Max: time.Second}).Delay(1, func(uint64) (uint64,error) { return 0,want })
	if !errors.Is(err, want) { t.Fatalf("got %v", err) }
}

func TestHugeAttemptSaturatesWithoutOverflow(t *testing.T) {
	p := Policy{Base: time.Nanosecond, Max: time.Duration(math.MaxInt64)}
	got, err := p.Delay(math.MaxUint64, fixed(uint64(math.MaxInt64)-1))
	if err != nil || got != time.Duration(math.MaxInt64)-1 { t.Fatalf("got %v err %v", got, err) }
}

func TestCounterOnlyResetsAfterStableSignal(t *testing.T) {
	var c Counter
	if c.Failed()!=1 || c.Failed()!=2 || c.Attempts()!=2 { t.Fatal("failure count not monotonic") }
	c.Stable()
	if c.Attempts()!=0 || c.Failed()!=1 { t.Fatal("stable reset failed") }
	c.failures=math.MaxUint64
	if c.Failed()!=math.MaxUint64 { t.Fatal("counter wrapped") }
}
