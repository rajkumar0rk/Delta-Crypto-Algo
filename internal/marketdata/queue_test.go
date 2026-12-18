package marketdata

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestQueueFIFOAndBoundedAdmission(t *testing.T) {
	q := NewQueue[int](2)
	if !q.Push(1) || !q.Push(2) || q.Push(3) {
		t.Fatal("expected exactly two admitted events")
	}
	if depth, capacity, dropped, closed := q.Stats(); depth != 2 || capacity != 2 || dropped != 1 || closed {
		t.Fatalf("unexpected stats: %d %d %d %v", depth, capacity, dropped, closed)
	}
	for _, want := range []int{1, 2} {
		got, ok := q.Pop(context.Background())
		if !ok || got != want {
			t.Fatalf("Pop() = %d, %v; want %d, true", got, ok, want)
		}
	}
}

func TestCloseDrainsAndRejects(t *testing.T) {
	q := NewQueue[string](2)
	q.Push("pending")
	q.Close()
	q.Close()
	if q.Push("late") {
		t.Fatal("Push succeeded after Close")
	}
	if got, ok := q.Pop(context.Background()); !ok || got != "pending" {
		t.Fatalf("pending event lost: %q, %v", got, ok)
	}
	if got, ok := q.Pop(context.Background()); ok || got != "" {
		t.Fatalf("closed empty queue returned %q, %v", got, ok)
	}
}

func TestPopCancellation(t *testing.T) {
	q := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := q.Pop(ctx); ok {
		t.Fatal("Pop succeeded with cancelled context and empty queue")
	}
}

func TestCloseWakesBlockedConsumer(t *testing.T) {
	q := NewQueue[int](1)
	done := make(chan bool, 1)
	go func() {
		_, ok := q.Pop(context.Background())
		done <- ok
	}()
	q.Close()
	select {
	case ok := <-done:
		if ok { t.Fatal("empty closed queue returned an event") }
	case <-time.After(time.Second):
		t.Fatal("Close did not wake blocked consumer")
	}
}

func TestConcurrentProducersNeverExceedCapacity(t *testing.T) {
	const capacity, producers, each = 64, 12, 100
	q := NewQueue[int](capacity)
	var wg sync.WaitGroup
	for p := 0; p < producers; p++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				q.Push(base*each + i)
			}
		}(p)
	}
	wg.Wait()
	depth, gotCapacity, _, _ := q.Stats()
	if gotCapacity != capacity || depth > capacity {
		t.Fatalf("depth/capacity = %d/%d", depth, gotCapacity)
	}
}
