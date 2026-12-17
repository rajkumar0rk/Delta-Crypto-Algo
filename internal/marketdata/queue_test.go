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
	if err := q.Push(1); err != nil { t.Fatal(err) }
	if err := q.Push(2); err != nil { t.Fatal(err) }
	if err := q.Push(3); !errors.Is(err, ErrFull) { t.Fatalf("want ErrFull, got %v", err) }
	for _, want := range []int{1, 2} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
	_, _, dropped, _ := q.Stats()
	if dropped != 1 { t.Fatalf("dropped = %d, want 1", dropped) }
}

func TestQueueCloseDrainsAndRejectsWrites(t *testing.T) {
	q, _ := NewQueue[string](1)
	_ = q.Push("accepted")
	q.Close()
	q.Close()
	if err := q.Push("late"); !errors.Is(err, ErrClosed) { t.Fatalf("Push after close = %v", err) }
	got, err := q.Pop(context.Background())
	if err != nil || got != "accepted" { t.Fatalf("drain = %q, %v", got, err) }
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrClosed) { t.Fatalf("empty closed Pop = %v", err) }
}

func TestQueueCancellation(t *testing.T) {
	q, _ := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("Pop = %v", err) }
}

func TestQueueWakesBlockedConsumerOnPushAndClose(t *testing.T) {
	q, _ := NewQueue[int](1)
	result := make(chan error, 1)
	go func() { v, err := q.Pop(context.Background()); if err == nil && v != 9 { result <- errors.New("wrong event") } else { result <- err } }()
	if err := q.Push(9); err != nil { t.Fatal(err) }
	select { case err := <-result: if err != nil { t.Fatal(err) }; case <-time.After(time.Second): t.Fatal("consumer was not woken") }

	go func() { _, err := q.Pop(context.Background()); result <- err }()
	q.Close()
	select { case err := <-result: if !errors.Is(err, ErrClosed) { t.Fatalf("want ErrClosed, got %v", err) }; case <-time.After(time.Second): t.Fatal("close did not wake consumer") }
}

func TestQueueConcurrentProducersAndConsumers(t *testing.T) {
	const producers, each = 4, 100
	q, _ := NewQueue[int](producers * each)
	var wg sync.WaitGroup
	for p := 0; p < producers; p++ {
		wg.Add(1)
		go func(base int) { defer wg.Done(); for i := 0; i < each; i++ { if err := q.Push(base*each+i); err != nil { t.Errorf("Push: %v", err) } } }(p)
	}
	wg.Wait()
	seen := make(map[int]bool, producers*each)
	for i := 0; i < producers*each; i++ {
		v, err := q.Pop(context.Background())
		if err != nil { t.Fatal(err) }
		if seen[v] { t.Fatalf("duplicate value %d", v) }
		seen[v] = true
	}
	if len(seen) != producers*each { t.Fatalf("received %d events", len(seen)) }
}

func TestNewQueueRejectsInvalidCapacity(t *testing.T) {
	if _, err := NewQueue[int](0); err == nil { t.Fatal("expected capacity validation error") }
	if _, err := NewQueue[int](-1); err == nil { t.Fatal("expected capacity validation error") }
}
