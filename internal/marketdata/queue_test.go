package marketdata

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestBoundedQueueFIFOAndOverflow(t *testing.T) {
	q, err := NewBoundedQueue[int](2)
	if err != nil { t.Fatal(err) }
	if err := q.TryPush(1); err != nil { t.Fatal(err) }
	if err := q.TryPush(2); err != nil { t.Fatal(err) }
	if err := q.TryPush(3); !errors.Is(err, ErrQueueFull) { t.Fatalf("overflow = %v", err) }
	for _, want := range []int{1,2} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %d, %v; want %d", got, err, want) }
	}
	stats := q.Stats()
	if stats.Accepted != 2 || stats.Rejected != 1 || stats.Depth != 0 || stats.Capacity != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestBoundedQueueCloseDrainsAndRejectsWrites(t *testing.T) {
	q, _ := NewBoundedQueue[string](2)
	_ = q.TryPush("first")
	_ = q.TryPush("second")
	q.Close()
	q.Close()
	if err := q.TryPush("late"); !errors.Is(err, ErrQueueClosed) { t.Fatalf("push after close = %v", err) }
	for _, want := range []string{"first","second"} {
		got, err := q.Pop(context.Background())
		if err != nil || got != want { t.Fatalf("Pop() = %q, %v", got, err) }
	}
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrQueueClosed) { t.Fatalf("drained pop = %v", err) }
}

func TestBoundedQueueCancellationAndWakeup(t *testing.T) {
	q, _ := NewBoundedQueue[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("cancelled pop = %v", err) }

	done := make(chan error, 1)
	go func() { _, err := q.Pop(context.Background()); done <- err }()
	time.Sleep(10*time.Millisecond)
	q.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrQueueClosed) { t.Fatalf("woken pop = %v", err) }
	case <-time.After(time.Second):
		t.Fatal("Close did not wake blocked consumer")
	}
}

func TestBoundedQueueConcurrentProducersConsumers(t *testing.T) {
	const producers, each = 4, 100
	q, _ := NewBoundedQueue[int](producers*each)
	var writers sync.WaitGroup
	for p:=0; p<producers; p++ {
		writers.Add(1)
		go func(base int) {
			defer writers.Done()
			for i:=0; i<each; i++ {
				if err:=q.TryPush(base*each+i); err!=nil { t.Errorf("push: %v", err) }
			}
		}(p)
	}
	writers.Wait()
	q.Close()
	var got []int
	for {
		v, err := q.Pop(context.Background())
		if errors.Is(err, ErrQueueClosed) { break }
		if err!=nil { t.Fatal(err) }
		got=append(got,v)
	}
	if len(got)!=producers*each { t.Fatalf("received %d values",len(got)) }
	seen:=make(map[int]bool,len(got))
	for _,v:=range got { if seen[v] { t.Fatalf("duplicate value %d",v) }; seen[v]=true }
	if !reflect.DeepEqual(q.Stats().Depth,0) { t.Fatal("queue not empty") }
}

func TestBoundedQueueRejectsInvalidCapacity(t *testing.T) {
	if _,err:=NewBoundedQueue[int](0); !errors.Is(err,ErrInvalidCapacity) { t.Fatalf("capacity zero = %v",err) }
}
