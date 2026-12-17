package marketdata

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestFeedHealthStartsFailClosedAndExpires(t *testing.T) {
	h, err := NewFeedHealth(5*time.Second); if err != nil { t.Fatal(err) }
	now := time.Date(2026,12,17,4,0,0,0,time.UTC)
	if h.Snapshot(now).Healthy { t.Fatal("uninitialized feed must be unhealthy") }
	if err := h.Heartbeat(now); err != nil { t.Fatal(err) }
	if !h.Snapshot(now.Add(5*time.Second)).Healthy { t.Fatal("timeout boundary should be healthy") }
	if h.Snapshot(now.Add(5*time.Second+time.Nanosecond)).Healthy { t.Fatal("expired heartbeat must be unhealthy") }
}

func TestFeedHealthRejectsZeroAndOutOfOrderHeartbeat(t *testing.T) {
	h,_ := NewFeedHealth(time.Second); now := time.Now().UTC()
	if !errors.Is(h.Heartbeat(time.Time{}),ErrInvalidHeartbeat) { t.Fatal("zero heartbeat accepted") }
	if err:=h.Heartbeat(now); err!=nil { t.Fatal(err) }
	if !errors.Is(h.Heartbeat(now.Add(-time.Nanosecond)),ErrInvalidHeartbeat) { t.Fatal("out-of-order heartbeat accepted") }
	got:=h.Snapshot(now)
	if got.Received!=1 || got.Invalidated!=1 || !got.Healthy { t.Fatalf("unexpected snapshot: %+v",got) }
}

func TestFeedHealthFutureHeartbeatFailsClosed(t *testing.T) {
	h,_:=NewFeedHealth(time.Minute); now:=time.Now().UTC()
	if err:=h.Heartbeat(now.Add(time.Second)); err!=nil { t.Fatal(err) }
	if h.Snapshot(now).Healthy { t.Fatal("future heartbeat must not establish health") }
}

func TestFeedHealthConcurrentHeartbeats(t *testing.T) {
	h,_:=NewFeedHealth(time.Minute); base:=time.Now().UTC()
	const workers=32
	var wg sync.WaitGroup
	for i:=0;i<workers;i++ { wg.Add(1); go func(i int) { defer wg.Done(); _=h.Heartbeat(base.Add(time.Duration(i)*time.Nanosecond)) }(i) }
	wg.Wait()
	got:=h.Snapshot(base.Add(time.Second))
	if got.Received+got.Invalidated!=workers { t.Fatalf("lost heartbeat accounting: %+v",got) }
}

func TestNewFeedHealthRejectsNonPositiveTimeout(t *testing.T) {
	for _,timeout:=range []time.Duration{0,-time.Second} {
		if _,err:=NewFeedHealth(timeout); !errors.Is(err,ErrInvalidHealthConfig) { t.Fatalf("timeout %v: got %v",timeout,err) }
	}
}
