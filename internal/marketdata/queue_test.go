package marketdata

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestQueueFIFOAndOverflow(t *testing.T) {
	q, err := NewQueue[int](2)
	if err != nil { t.Fatal(err) }
	if err := q.TryPush(1); err != nil { t.Fatal(err) }
	if err := q.TryPush(2); err != nil { t.Fatal(err) }
	if err := q.TryPush(3); !errors.Is(err, ErrQueueFull) { t.Fatalf("overflow = %v", err) }
	for _, want := range []int{1, 2} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
	depth, capacity, dropped, closed := q.Stats()
	if depth != 0 || capacity != 2 || dropped != 1 || closed { t.Fatalf("unexpected stats: %d %d %d %v", depth, capacity, dropped, closed) }
}

func TestQueueSupportsNonComparableValues(t *testing.T) {
	q, err := NewQueue[[]byte](1)
	if err != nil { t.Fatal(err) }
	want := []byte{1, 2, 3}
	if err := q.TryPush(want); err != nil { t.Fatal(err) }
	got, err := q.Pop(context.Background())
	if err != nil || !reflect.DeepEqual(got, want) { t.Fatalf("Pop() = %v, %v", got, err) }
}

func TestQueueCloseDrainsAndWakesConsumer(t *testing.T) {
	q, _ := NewQueue[string](1)
	if err := q.TryPush("pending"); err != nil { t.Fatal(err) }
	q.Close()
	q.Close()
	got, err := q.Pop(context.Background())
	if err != nil || got != "pending" { t.Fatalf("drain = %q, %v", got, err) }
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrQueueClosed) { t.Fatalf("after drain = %v", err) }
	if err := q.TryPush("late"); !errors.Is(err, ErrQueueClosed) { t.Fatalf("push after close = %v", err) }

	q2, _ := NewQueue[int](1)
	done := make(chan error, 1)
	go func() { _, err := q2.Pop(context.Background()); done <- err }()
	q2.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrQueueClosed) { t.Fatalf("blocked Pop() = %v", err) }
	case <-time.After(time.Second):
		t.Fatal("Close did not wake blocked consumer")
	}
}

func TestQueueCancellationDoesNotConsume(t *testing.T) {
	q, _ := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("Pop() = %v", err) }
	if err := q.TryPush(7); err != nil { t.Fatal(err) }
	got, err := q.Pop(context.Background())
	if err != nil || got != 7 { t.Fatalf("event lost after cancellation: %d, %v", got, err) }
}

func TestQueueConcurrentProducersAndConsumer(t *testing.T) {
	const producers, each = 4, 100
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
	if _, err := NewQueue[int](0); err == nil { t.Fatal("expected capacity error") }
	if _, err := NewQueue[int](-1); err == nil { t.Fatal("expected capacity error") }
}
