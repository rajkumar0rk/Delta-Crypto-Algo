package marketdata

import (
	"reflect"
	"testing"
	"time"
)

func TestBufferedStreamDrainBoundedFIFOAndGenerationIsolation(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewBufferedStream[int](4, time.Second)
	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 10, now) { t.Fatal("failed to establish baseline") }
	for i := 1; i <= 3; i++ {
		if !s.Push(g, uint64(10+i), now.Add(time.Duration(i)*time.Millisecond), i) { t.Fatalf("push %d failed", i) }
	}
	got := s.Drain(g, now.Add(10*time.Millisecond), 2)
	if !reflect.DeepEqual(got, []int{1, 2}) { t.Fatalf("drain = %v", got) }
	if got := s.Drain(g, now.Add(10*time.Millisecond), 9); !reflect.DeepEqual(got, []int{3}) { t.Fatalf("remaining = %v", got) }
	if got := s.Drain(g+1, now.Add(10*time.Millisecond), 1); got != nil { t.Fatalf("superseded generation drained %v", got) }
}

func TestBufferedStreamDrainInvalidatesExpiredBatchWithoutDelivery(t *testing.T) {
	now := time.Unix(2000, 0)
	s := NewBufferedStream[int](3, 100*time.Millisecond)
	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 0, now) { t.Fatal("failed to establish baseline") }
	if !s.Push(g, 1, now.Add(time.Millisecond), 1) || !s.Push(g, 2, now.Add(2*time.Millisecond), 2) { t.Fatal("push failed") }
	if got := s.Drain(g, now.Add(102*time.Millisecond), 2); got != nil { t.Fatalf("expired batch delivered: %v", got) }
	ready, depth, _ := s.Health(g, now.Add(103*time.Millisecond))
	if ready || depth != 0 { t.Fatalf("after expiry ready=%v depth=%d", ready, depth) }
}

func TestBufferedStreamDrainNonPositiveLimitIsNoop(t *testing.T) {
	now := time.Unix(3000, 0)
	s := NewBufferedStream[int](2, time.Second)
	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 0, now) || !s.Push(g, 1, now.Add(time.Millisecond), 7) { t.Fatal("setup failed") }
	if got := s.Drain(g, now.Add(2*time.Millisecond), 0); got != nil { t.Fatalf("zero limit returned %v", got) }
	if got, ok := s.Pop(g, now.Add(2*time.Millisecond)); !ok || got != 7 { t.Fatalf("no-op consumed item: %d %v", got, ok) }
}
