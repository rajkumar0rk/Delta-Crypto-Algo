package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestQueueFIFOAndOverflow(t *testing.T) {
	q, err := NewQueue[int](2)
	if err != nil { t.Fatal(err) }
	if err := q.TryPush(1); err != nil { t.Fatal(err) }
	if err := q.TryPush(2); err != nil { t.Fatal(err) }
	if err := q.TryPush(3); !errors.Is(err, ErrQueueFull) { t.Fatalf("expected full, got %v", err) }
	for _, want := range []int{1, 2} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
	stats := q.Stats()
	if stats.Accepted != 2 || stats.Dropped != 1 || stats.Depth != 0 { t.Fatalf("unexpected stats: %+v", stats) }
}

func TestQueueCloseDrainsAndRejectsWrites(t *testing.T) {
	q, _ := NewQueue[string](1)
	if err := q.TryPush("buffered"); err != nil { t.Fatal(err) }
	q.Close()
	q.Close()
	got, err := q.Pop(context.Background())
	if err != nil || got != "buffered" { t.Fatalf("drain = %q, %v", got, err) }
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrQueueClosed) { t.Fatalf("expected closed, got %v", err) }
	if err := q.TryPush("late"); !errors.Is(err, ErrQueueClosed) { t.Fatalf("expected closed write, got %v", err) }
}

func TestQueueCancellation(t *testing.T) {
	q, _ := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("expected cancellation, got %v", err) }
}

func TestQueueCloseWakesBlockedConsumer(t *testing.T) {
	q, _ := NewQueue[int](1)
	result := make(chan error, 1)
	go func() { _, err := q.Pop(context.Background()); result <- err }()
	q.Close()
	select {
	case err := <-result:
		if !errors.Is(err, ErrQueueClosed) { t.Fatalf("unexpected result: %v", err) }
	case <-time.After(time.Second):
		t.Fatal("consumer was not woken by Close")
	}
}

func TestQueueConcurrentProducers(t *testing.T) {
	const producers, each = 8, 100
	q, _ := NewQueue[int](producers * each)
	var wg sync.WaitGroup
	for p := 0; p < producers; p++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if err := q.TryPush(base*each + i); err != nil { t.Errorf("TryPush: %v", err); return }
			}
		}(p)
	}
	wg.Wait()
	stats := q.Stats()
	if stats.Accepted != producers*each || stats.Dropped != 0 || stats.Depth != producers*each {
		t.Fatalf("unexpected concurrent stats: %+v", stats)
	}
}
