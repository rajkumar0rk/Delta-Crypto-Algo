package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestIngressFIFOAndDrainAfterClose(t *testing.T) {
	q, err := NewIngress[int](3)
	if err != nil { t.Fatal(err) }
	for _, v := range []int{1,2,3} {
		if err := q.Offer(v); err != nil { t.Fatalf("Offer(%d): %v", v, err) }
	}
	if err := q.Offer(4); !errors.Is(err, ErrFull) { t.Fatalf("expected ErrFull, got %v", err) }
	q.Close()
	q.Close()
	if err := q.Offer(5); !errors.Is(err, ErrClosed) { t.Fatalf("expected ErrClosed, got %v", err) }
	for _, want := range []int{1,2,3} {
		got, err := q.Next(context.Background())
		if err != nil || got != want { t.Fatalf("Next = %d, %v; want %d", got, err, want) }
	}
	if _, err := q.Next(context.Background()); !errors.Is(err, ErrClosed) { t.Fatalf("expected drained ErrClosed, got %v", err) }
	s := q.Stats()
	if s.Accepted != 3 || s.RejectedFull != 1 || s.RejectedClosed != 1 || s.Depth != 0 || s.Capacity != 3 {
		t.Fatalf("unexpected stats: %+v", s)
	}
}

func TestIngressNextHonorsCancellation(t *testing.T) {
	q, _ := NewIngress[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Next(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("got %v", err) }
	q.Close()
}

func TestIngressConcurrentOfferAndClose(t *testing.T) {
	q, _ := NewIngress[int](64)
	var wg sync.WaitGroup
	for i:=0; i<8; i++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for j:=0; j<1000; j++ {
				err := q.Offer(base+j)
				if err != nil && !errors.Is(err, ErrFull) && !errors.Is(err, ErrClosed) {
					t.Errorf("unexpected Offer error: %v", err)
					return
				}
			}
		}(i*1000)
	}
	time.Sleep(time.Millisecond)
	q.Close()
	wg.Wait()
	if _, err := q.Next(context.Background()); err != nil && !errors.Is(err, ErrClosed) {
		t.Fatalf("unexpected drain result: %v", err)
	}
	if q.Stats().Capacity != 64 { t.Fatal("capacity changed") }
}

func TestNewIngressRejectsInvalidCapacity(t *testing.T) {
	for _, capacity := range []int{0,-1} {
		if _, err := NewIngress[int](capacity); err == nil { t.Fatalf("capacity %d accepted", capacity) }
	}
}
