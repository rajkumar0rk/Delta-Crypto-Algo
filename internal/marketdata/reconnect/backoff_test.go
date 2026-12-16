package reconnect

import (
	"testing"
	"time"
)

func TestBackoffDoublesAndCaps(t *testing.T) {
	b, err := NewBackoff(100*time.Millisecond, 750*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{100, 200, 400, 750, 750, 750}
	for i, expected := range want {
		if got := b.Next(); got != expected*time.Millisecond {
			t.Fatalf("attempt %d: got %s, want %s", i+1, got, expected*time.Millisecond)
		}
	}
}

func TestBackoffResetStartsAtBase(t *testing.T) {
	b, err := NewBackoff(25*time.Millisecond, 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	_ = b.Next()
	_ = b.Next()
	b.Reset()
	if got := b.Next(); got != 25*time.Millisecond {
		t.Fatalf("after reset got %s, want 25ms", got)
	}
}

func TestNewBackoffRejectsInvalidBounds(t *testing.T) {
	cases := []struct {
		name string
		base time.Duration
		max  time.Duration
	}{
		{"zero base", 0, time.Second},
		{"negative base", -time.Millisecond, time.Second},
		{"maximum below base", time.Second, time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewBackoff(tc.base, tc.max); err == nil {
				t.Fatal("expected invalid bounds to be rejected")
			}
		})
	}
}

func TestBackoffHandlesMaximumDurationWithoutOverflow(t *testing.T) {
	b, err := NewBackoff(time.Duration(1<<62), time.Duration(1<<63-1))
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Next(); got != time.Duration(1<<62) {
		t.Fatalf("first delay = %s", got)
	}
	if got := b.Next(); got != time.Duration(1<<63-1) {
		t.Fatalf("capped delay = %s", got)
	}
	if got := b.Next(); got != time.Duration(1<<63-1) {
		t.Fatalf("subsequent delay = %s", got)
	}
}

func TestNilBackoffFailsClosed(t *testing.T) {
	var b *Backoff
	if got := b.Next(); got != 0 {
		t.Fatalf("nil policy returned %s, want zero", got)
	}
	b.Reset()
}
