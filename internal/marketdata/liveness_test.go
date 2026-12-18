package marketdata

import (
	"sync"
	"testing"
	"time"
)

func TestLivenessFailsClosedUntilConnectedAndFresh(t *testing.T) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	var feed Liveness
	if h, err := feed.Health(now, time.Second); err != nil || h.Healthy {
		t.Fatalf("uninitialized feed must be unhealthy: %+v %v", h, err)
	}
	feed.Connected()
	if h, _ := feed.Health(now, time.Second); h.Healthy {
		t.Fatal("connection without heartbeat must be unhealthy")
	}
	if !feed.ObserveHeartbeat(now) {
		t.Fatal("first heartbeat rejected")
	}
	if h, _ := feed.Health(now.Add(time.Second), time.Second); !h.Healthy {
		t.Fatalf("heartbeat at timeout boundary should be fresh: %+v", h)
	}
	if h, _ := feed.Health(now.Add(time.Second+time.Nanosecond), time.Second); h.Healthy {
		t.Fatalf("stale feed marked healthy: %+v", h)
	}
	feed.Disconnected()
	if h, _ := feed.Health(now, time.Hour); h.Healthy || h.Connected {
		t.Fatalf("disconnected feed marked healthy: %+v", h)
	}
}

func TestLivenessRejectsZeroAndOutOfOrderHeartbeat(t *testing.T) {
	var feed Liveness
	first := time.Unix(100, 0)
	if feed.ObserveHeartbeat(time.Time{}) {
		t.Fatal("zero heartbeat accepted")
	}
	if !feed.ObserveHeartbeat(first) {
		t.Fatal("valid heartbeat rejected")
	}
	if feed.ObserveHeartbeat(first.Add(-time.Second)) {
		t.Fatal("out-of-order heartbeat accepted")
	}
	feed.Connected()
	h, err := feed.Health(first.Add(time.Millisecond), time.Second)
	if err != nil || !h.Healthy || !h.LastSeen.Equal(first) {
		t.Fatalf("watermark moved backward: %+v %v", h, err)
	}
}

func TestLivenessRejectsInvalidTimeout(t *testing.T) {
	var feed Liveness
	for _, d := range []time.Duration{0, -time.Second} {
		if _, err := feed.Health(time.Now(), d); err != ErrInvalidTimeout {
			t.Fatalf("timeout %v: got %v", d, err)
		}
	}
}

func TestLivenessConcurrentHeartbeatAndHealth(t *testing.T) {
	var feed Liveness
	feed.Connected()
	base := time.Unix(1000, 0)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				feed.ObserveHeartbeat(base.Add(time.Duration(n*100+j) * time.Millisecond))
				if _, err := feed.Health(base.Add(time.Hour), time.Hour); err != nil {
					t.Error(err)
				}
			}
		}(i)
	}
	wg.Wait()
	h, err := feed.Health(base.Add(time.Hour), time.Hour)
	if err != nil || !h.Healthy || h.LastSeen.Before(base.Add(1599*time.Millisecond)) {
		t.Fatalf("concurrent watermark incorrect: %+v %v", h, err)
	}
}
