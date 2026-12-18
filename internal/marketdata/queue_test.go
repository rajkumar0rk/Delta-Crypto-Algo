package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestQueueFIFOAndCapacityAfterPop(t *testing.T) {
	q, err := NewQueue[int](2)
	if err != nil { t.Fatal(err) }
	if err := q.Push(1); err != nil { t.Fatal(err) }
	if err := q.Push(2); err != nil { t.Fatal(err) }
	got, err := q.Pop(context.Background())
	if err != nil || got != 1 { t.Fatalf("Pop() = %d, %v", got, err) }
	if err := q.Push(3); err != nil { t.Fatalf("slot should be reusable: %v", err) }
	for _, want := range []int{2, 3} {
		got, err = q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
}

func TestQueueOverflowAndStats(t *testing.T) {
	q, err := NewQueue[string](1)
	if err != nil { t.Fatal(err) }
	if err := q.Push("first"); err != nil { t.Fatal(err) }
	if err := q.Push("overflow"); !errors.Is(err, ErrQueueFull) { t.Fatalf("Push error = %v", err) }
	depth, capacity, accepted, rejected, closed := q.Stats()
	if depth != 1 || capacity != 1 || accepted != 1 || rejected != 1 || closed { t.Fatalf("unexpected stats: %d %d %d %d %v", depth, capacity, accepted, rejected, closed) }
}

func TestQueueCloseDrainsAndRejects(t *testing.T) {
	q, _ := NewQueue[int](2)
	_ = q.Push(7)
	q.Close()
	q.Close()
	if err := q.Push(8); !errors.Is(err, ErrQueueClosed) { t.Fatalf("Push after Close = %v", err) }
	got, err := q.Pop(context.Background())
	if err != nil || got != 7 { t.Fatalf("drain = %d, %v", got, err) }
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrQueueClosed) { t.Fatalf("Pop after drain = %v", err) }
}

func TestQueuePopCancellation(t *testing.T) {
	q, _ := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("Pop error = %v", err) }
}

func TestQueueCloseWakesBlockedConsumer(t *testing.T) {
	q, _ := NewQueue[int](1)
	result := make(chan error, 1)
	go func() { _, err := q.Pop(context.Background()); result <- err }()
	q.Close()
	select {
	case err := <-result:
		if !errors.Is(err, ErrQueueClosed) { t.Fatalf("Pop error = %v", err) }
	case <-time.After(time.Second):
		t.Fatal("blocked consumer was not woken")
	}
}

func TestQueueConcurrentProducers(t *testing.T) {
	const producers, each = 8, 50
	q, _ := NewQueue[int](producers * each)
	var wg sync.WaitGroup
	for p := 0; p < producers; p++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if err := q.Push(base*each+i); err != nil { t.Errorf("Push: %v", err); return }
			}
		}(p)
	}
	wg.Wait()
	seen := 0
	for {
		_, err := q.Pop(context.Background())
		if errors.Is(err, ErrQueueClosed) { break }
		if err != nil { t.Fatal(err) }
		seen++
		if seen == producers*each { break }
	}
	if seen != producers*each { t.Fatalf("consumed %d events", seen) }
}
