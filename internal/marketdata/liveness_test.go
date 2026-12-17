package marketdata

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestLivenessTrackerFreshnessAndIndependentStreams(t *testing.T) {
	tracker, err := NewLivenessTracker(time.Second)
	if err != nil { t.Fatal(err) }
	now := time.Unix(100, 0)
	tracker.now = func() time.Time { return now }
	a := StreamKey{Venue:"delta", Channel:"ticker", Symbol:"BTCUSD"}
	b := StreamKey{Venue:"delta", Channel:"ticker", Symbol:"ETHUSD"}

	if h, err := tracker.Health(a); err != nil || h.Healthy || h.HasSignal { t.Fatalf("unknown stream must fail closed: %+v, %v", h, err) }
	if err := tracker.Observe(a); err != nil { t.Fatal(err) }
	if h, _ := tracker.Health(a); !h.Healthy || !h.HasSignal { t.Fatalf("observed stream should be fresh: %+v", h) }
	if h, _ := tracker.Health(b); h.Healthy || h.HasSignal { t.Fatalf("activity leaked between symbols: %+v", h) }

	now = now.Add(time.Second)
	if h, _ := tracker.Health(a); !h.Healthy { t.Fatalf("exact TTL boundary should remain fresh: %+v", h) }
	now = now.Add(time.Nanosecond)
	if h, _ := tracker.Health(a); h.Healthy || h.StaleFor != time.Nanosecond { t.Fatalf("expired stream should be stale: %+v", h) }
}

func TestLivenessTrackerRejectsInvalidConfigurationAndKeys(t *testing.T) {
	if _, err := NewLivenessTracker(0); !errors.Is(err, ErrInvalidTTL) { t.Fatalf("expected invalid TTL, got %v", err) }
	tracker, _ := NewLivenessTracker(time.Second)
	for _, key := range []StreamKey{{}, {Venue:" delta", Channel:"ticker", Symbol:"BTCUSD"}, {Venue:"delta", Channel:" ", Symbol:"BTCUSD"}} {
		if err := tracker.Observe(key); !errors.Is(err, ErrInvalidStreamKey) { t.Fatalf("expected invalid key for %+v, got %v", key, err) }
		if _, err := tracker.Health(key); !errors.Is(err, ErrInvalidStreamKey) { t.Fatalf("expected invalid key health error, got %v", err) }
	}
}

func TestLivenessTrackerClockRollbackFailsClosed(t *testing.T) {
	tracker, _ := NewLivenessTracker(time.Second)
	now := time.Unix(100, 0)
	tracker.now = func() time.Time { return now }
	key := StreamKey{Venue:"delta", Channel:"trades", Symbol:"BTCUSD"}
	if err := tracker.Observe(key); err != nil { t.Fatal(err) }
	now = now.Add(-time.Nanosecond)
	if h, _ := tracker.Health(key); h.Healthy { t.Fatalf("clock rollback must not report healthy: %+v", h) }
}

func TestLivenessTrackerConcurrentObserveAndHealth(t *testing.T) {
	tracker, _ := NewLivenessTracker(time.Minute)
	key := StreamKey{Venue:"delta", Channel:"book", Symbol:"BTCUSD"}
	var wg sync.WaitGroup
	for i:=0; i<8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j:=0; j<200; j++ {
				if err := tracker.Observe(key); err != nil { t.Error(err); return }
				if _, err := tracker.Health(key); err != nil { t.Error(err); return }
			}
		}()
	}
	wg.Wait()
	if h, _ := tracker.Health(key); !h.Healthy { t.Fatalf("stream should remain healthy: %+v", h) }
}
