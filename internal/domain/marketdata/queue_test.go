package marketdata

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

func newTestQueue(t *testing.T, capacity int) *Queue[int] {
	t.Helper()
	q, err := NewQueue[int](capacity)
	if err != nil { t.Fatal(err) }
	return q
}

func TestQueueRejectsInvalidCapacity(t *testing.T) {
	if _, err := NewQueue[int](0); !errors.Is(err, ErrInvalidCapacity) { t.Fatalf("got %v", err) }
}

func TestQueueFIFOAndOverflow(t *testing.T) {
	q := newTestQueue(t, 2)
	if !q.TryPush(1) || !q.TryPush(2) { t.Fatal("expected admission") }
	if q.TryPush(3) { t.Fatal("full queue admitted event") }
	if got := q.Stats(); got.Depth != 2 || got.Dropped != 1 { t.Fatalf("stats = %+v", got) }
	for _, want := range []int{1, 2} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
}

func TestQueueCloseDrainsThenReturnsEOF(t *testing.T) {
	q := newTestQueue(t, 2)
	q.TryPush(7)
	q.Close()
	q.Close()
	if q.TryPush(8) { t.Fatal("closed queue admitted event") }
	if got, err := q.Pop(context.Background()); err != nil || got != 7 { t.Fatalf("Pop() = %d, %v", got, err) }
	if _, err := q.Pop(context.Background()); !errors.Is(err, io.EOF) { t.Fatalf("got %v, want EOF", err) }
}

func TestQueuePopCancellation(t *testing.T) {
	q := newTestQueue(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("got %v", err) }
}

func TestQueueCloseWakesBlockedConsumer(t *testing.T) {
	q := newTestQueue(t, 1)
	done := make(chan error, 1)
	go func() { _, err := q.Pop(context.Background()); done <- err }()
	time.Sleep(10 * time.Millisecond)
	q.Close()
	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) { t.Fatalf("got %v", err) }
	case <-time.After(time.Second):
		t.Fatal("consumer was not woken")
	}
}

func TestQueueConcurrentProducers(t *testing.T) {
	const producers, each = 8, 50
	q := newTestQueue(t, producers*each)
	var wg sync.WaitGroup
	for p := 0; p < producers; p++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if !q.TryPush(base*each+i) { t.Errorf("unexpected rejection") }
			}
		}(p)
	}
	wg.Wait()
	if got := q.Stats().Depth; got != producers*each { t.Fatalf("depth = %d", got) }
	seen := make(map[int]bool, producers*each)
	for i := 0; i < producers*each; i++ {
		v, err := q.Pop(context.Background())
		if err != nil { t.Fatal(err) }
		if seen[v] { t.Fatalf("duplicate value %d", v) }
		seen[v] = true
	}
}


func TestQueueBackingStorageRemainsBounded(t *testing.T) {
	q := newTestQueue(t, 3)
	for i := 0; i < 1000; i++ {
		if !q.TryPush(i) { t.Fatalf("push %d rejected", i) }
		if _, err := q.Pop(context.Background()); err != nil { t.Fatal(err) }
	}
	if len(q.items) > q.capacity || cap(q.items) > q.capacity {
		t.Fatalf("storage grew beyond capacity: len=%d cap=%d limit=%d", len(q.items), cap(q.items), q.capacity)
	}
}
