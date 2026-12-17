package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestQueueRejectsInvalidCapacity(t *testing.T) {
	if _, err := NewQueue[int](0); !errors.Is(err, ErrInvalidSize) {
		t.Fatalf("expected ErrInvalidSize, got %v", err)
	}
}

func TestQueueFIFOAndExplicitOverflow(t *testing.T) {
	q, err := NewQueue[int](2)
	if err != nil { t.Fatal(err) }
	if err := q.TryPush(1); err != nil { t.Fatal(err) }
	if err := q.TryPush(2); err != nil { t.Fatal(err) }
	if err := q.TryPush(3); !errors.Is(err, ErrQueueFull) { t.Fatalf("expected overflow, got %v", err) }
	if got := q.Stats(); got.Depth != 2 || got.Dropped != 1 || got.Capacity != 2 { t.Fatalf("unexpected stats: %+v", got) }
	for _, want := range []int{1, 2} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
}

func TestQueueCloseDrainsAndRejectsWrites(t *testing.T) {
	q, _ := NewQueue[string](2)
	_ = q.TryPush("pending")
	q.Close()
	if err := q.TryPush("late"); !errors.Is(err, ErrQueueClosed) { t.Fatalf("expected closed error, got %v", err) }
	got, err := q.Pop(context.Background())
	if err != nil || got != "pending" { t.Fatalf("drain = %q, %v", got, err) }
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrQueueClosed) { t.Fatalf("expected closed after drain, got %v", err) }
	q.Close()
}

func TestQueuePopHonorsCancellation(t *testing.T) {
	q, _ := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("expected cancellation, got %v", err) }
}

func TestQueueConcurrentProducersAndConsumers(t *testing.T) {
	const producers, each = 4, 100
	q, _ := NewQueue[int](producers * each)
	var push sync.WaitGroup
	for p := 0; p < producers; p++ {
		push.Add(1)
		go func(base int) {
			defer push.Done()
			for i := 0; i < each; i++ {
				if err := q.TryPush(base*each+i); err != nil { t.Errorf("unexpected push error: %v", err); return }
			}
		}(p)
	}
	push.Wait()
	q.Close()
	seen := make(map[int]bool, producers*each)
	for i := 0; i < producers*each; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		value, err := q.Pop(ctx)
		cancel()
		if err != nil { t.Fatalf("pop %d: %v", i, err) }
		if seen[value] { t.Fatalf("duplicate value %d", value) }
		seen[value] = true
	}
	if len(seen) != producers*each { t.Fatalf("received %d values", len(seen)) }
}

func TestQueueWakesBlockedConsumerOnClose(t *testing.T) {
	q, _ := NewQueue[int](1)
	done := make(chan error, 1)
	go func() { _, err := q.Pop(context.Background()); done <- err }()
	q.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrQueueClosed) { t.Fatalf("expected close, got %v", err) }
	case <-time.After(time.Second):
		t.Fatal("blocked consumer was not woken")
	}
}

func TestQueueCloseWakesAllBlockedConsumers(t *testing.T) {
	q, _ := NewQueue[int](1)
	const consumers = 3
	results := make(chan error, consumers)
	for i := 0; i < consumers; i++ {
		go func() { _, err := q.Pop(context.Background()); results <- err }()
	}
	time.Sleep(10 * time.Millisecond)
	q.Close()
	for i := 0; i < consumers; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrQueueClosed) { t.Fatalf("consumer %d: expected close, got %v", i, err) }
		case <-time.After(time.Second):
			t.Fatalf("consumer %d was not woken", i)
		}
	}
}
