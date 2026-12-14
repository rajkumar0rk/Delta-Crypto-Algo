package queue

import (
	"errors"
	"sync"
	"testing"
)

func TestNewRejectsNonPositiveCapacity(t *testing.T) {
	for _, capacity := range []int{0, -1} {
		if _, err := New[int](capacity); !errors.Is(err, ErrInvalidCapacity) {
			t.Fatalf("capacity %d: expected ErrInvalidCapacity, got %v", capacity, err)
		}
	}
}

func TestPushRejectsNewestWhenFullAndCountsLoss(t *testing.T) {
	q, _ := New[int](2)
	if !q.Push(10) || !q.Push(20) {
		t.Fatal("initial pushes unexpectedly rejected")
	}
	if q.Push(30) {
		t.Fatal("full queue accepted newest event")
	}
	if got := q.Drain(2); len(got) != 2 || got[0] != 10 || got[1] != 20 {
		t.Fatalf("queue overwrote or reordered unread events: %v", got)
	}
	stats := q.Stats()
	if stats.Dropped != 1 || stats.Depth != 0 || stats.Capacity != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestDrainLimitAndWraparoundPreserveFIFO(t *testing.T) {
	q, _ := New[int](3)
	for _, v := range []int{1, 2, 3} {
		q.Push(v)
	}
	if got := q.Drain(2); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("first drain: %v", got)
	}
	q.Push(4)
	q.Push(5)
	if got := q.Drain(10); len(got) != 3 || got[0] != 3 || got[1] != 4 || got[2] != 5 {
		t.Fatalf("wrapped drain: %v", got)
	}
}

func TestNonPositiveDrainIsNoop(t *testing.T) {
	q, _ := New[int](1)
	q.Push(7)
	if got := q.Drain(0); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
	if got := q.Drain(-3); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
	if s := q.Stats(); s.Depth != 1 {
		t.Fatalf("no-op changed queue: %+v", s)
	}
}

func TestPeakDepthIsMonotonicAcrossDrainAndRefill(t *testing.T) {
	q, _ := New[int](4)
	for _, v := range []int{1, 2, 3} {
		q.Push(v)
	}
	if got := q.Stats().PeakDepth; got != 3 {
		t.Fatalf("peak after initial fill = %d, want 3", got)
	}
	q.Drain(3)
	q.Push(4)
	q.Push(5)
	if stats := q.Stats(); stats.Depth != 2 || stats.PeakDepth != 3 {
		t.Fatalf("peak should survive drain/refill: %+v", stats)
	}
	q.Push(6)
	q.Push(7)
	if stats := q.Stats(); stats.Depth != 4 || stats.PeakDepth != 4 {
		t.Fatalf("peak should increase on new high-water mark: %+v", stats)
	}
	q.Drain(4)
	if stats := q.Stats(); stats.Depth != 0 || stats.PeakDepth != 4 {
		t.Fatalf("drain must not reset lifetime peak: %+v", stats)
	}
}

func TestConcurrentPushAndDrainRemainBounded(t *testing.T) {
	q, _ := New[int](64)
	var wg sync.WaitGroup
	for p := 0; p < 4; p++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				q.Push(base*2000 + i)
			}
		}(p)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			q.Drain(8)
			_ = q.Stats()
		}
	}()
	wg.Wait()
	s := q.Stats()
	if s.Depth < 0 || s.Depth > s.Capacity || s.PeakDepth < s.Depth || s.PeakDepth > s.Capacity {
		t.Fatalf("queue escaped bounds or peak invariant: %+v", s)
	}
}
