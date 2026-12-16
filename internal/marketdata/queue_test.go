package marketdata

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestQueueIsBoundedFIFOAndCountsDrops(t *testing.T) {
	q, err := NewQueue[int](2)
	if err != nil { t.Fatal(err) }
	if err := q.Push(1); err != nil { t.Fatal(err) }
	if err := q.Push(2); err != nil { t.Fatal(err) }
	if err := q.Push(3); !errors.Is(err, ErrQueueFull) { t.Fatalf("got %v, want ErrQueueFull", err) }
	if got := q.Dropped(); got != 1 { t.Fatalf("dropped=%d, want 1", got) }
	ctx := context.Background()
	for _, want := range []int{1, 2} {
		got, ok, err := q.Pop(ctx)
		if err != nil || !ok || got != want { t.Fatalf("Pop()=(%d,%v,%v), want (%d,true,nil)", got, ok, err, want) }
	}
}

func TestQueueCloseDrainsAndRejectsWrites(t *testing.T) {
	q, _ := NewQueue[string](1)
	if err := q.Push("accepted"); err != nil { t.Fatal(err) }
	q.Close()
	if err := q.Push("late"); !errors.Is(err, ErrQueueClosed) { t.Fatalf("got %v, want ErrQueueClosed", err) }
	got, ok, err := q.Pop(context.Background())
	if err != nil || !ok || got != "accepted" { t.Fatalf("drain=(%q,%v,%v)", got, ok, err) }
	_, ok, err = q.Pop(context.Background())
	if err != nil || ok { t.Fatalf("closed Pop()=(%v,%v), want false,nil", ok, err) }
}

func TestQueuePopHonorsCancellation(t *testing.T) {
	q, _ := NewQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := q.Pop(ctx)
	if !errors.Is(err, context.Canceled) { t.Fatalf("got %v, want context.Canceled", err) }
}

func TestQueueConcurrentPushAndCloseDoesNotPanic(t *testing.T) {
	q, _ := NewQueue[int](64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ { _ = q.Push(i) }
	}()
	time.Sleep(time.Millisecond)
	q.Close()
	<-done
}
