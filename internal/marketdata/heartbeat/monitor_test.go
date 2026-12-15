package heartbeat

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestFreshnessFailsClosedUntilHeartbeatAndAtTimeout(t *testing.T) {
	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	m, err := New(5 * time.Second)
	if err != nil { t.Fatal(err) }
	if m.Healthy(base) { t.Fatal("uninitialized monitor reported healthy") }
	if err := m.Observe(base); err != nil { t.Fatal(err) }
	if !m.Healthy(base.Add(5*time.Second)) { t.Fatal("timeout boundary should be healthy") }
	if m.Healthy(base.Add(5*time.Second + time.Nanosecond)) { t.Fatal("expired heartbeat reported healthy") }
	if m.Healthy(base.Add(-time.Nanosecond)) { t.Fatal("future heartbeat reported healthy") }
	if m.Healthy(time.Time{}) { t.Fatal("zero evaluation time reported healthy") }
}

func TestRejectsInvalidTimeoutAndHeartbeatTimes(t *testing.T) {
	for _, timeout := range []time.Duration{0, -time.Second} {
		if _, err := New(timeout); !errors.Is(err, ErrInvalidTimeout) { t.Fatalf("timeout %v: %v", timeout, err) }
	}
	m, _ := New(time.Second)
	if err := m.Observe(time.Time{}); !errors.Is(err, ErrZeroTime) { t.Fatalf("zero timestamp: %v", err) }
}

func TestOutOfOrderHeartbeatCannotRefreshMonitor(t *testing.T) {
	start := time.Unix(100, 0)
	m, _ := New(10*time.Second)
	if err := m.Observe(start); err != nil { t.Fatal(err) }
	if err := m.Observe(start.Add(-time.Second)); !errors.Is(err, ErrOutOfOrder) { t.Fatalf("got %v", err) }
	last, ok := m.LastSeen()
	if !ok || !last.Equal(start) { t.Fatalf("last seen changed: %v %v", last, ok) }
	if !m.Healthy(start.Add(time.Second)) { t.Fatal("valid prior heartbeat lost freshness") }
}

func TestConcurrentObserveAndHealthChecks(t *testing.T) {
	m, _ := New(time.Minute)
	start := time.Unix(1000, 0)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for n := 0; n < 100; n++ {
				at := start.Add(time.Duration(offset*100+n) * time.Millisecond)
				_ = m.Observe(at)
				_ = m.Healthy(at.Add(time.Millisecond))
				_, _ = m.LastSeen()
			}
		}(i)
	}
	wg.Wait()
}
