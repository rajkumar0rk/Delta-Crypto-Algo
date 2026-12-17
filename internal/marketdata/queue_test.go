package marketdata

import (
	"sync"
	"testing"
)

func TestQueueFIFOAndOverflow(t *testing.T) {
	q := NewQueue[int](2)
	if !q.TryPush(1) || !q.TryPush(2) { t.Fatal("push into available capacity failed") }
	if q.TryPush(3) { t.Fatal("full queue accepted event") }
	if q.Dropped() != 1 { t.Fatalf("dropped=%d, want 1", q.Dropped()) }
	for _, want := range []int{1, 2} {
		got, ok := q.TryPop()
		if !ok || got != want { t.Fatalf("pop=(%d,%v), want (%d,true)", got, ok, want) }
	}
	if _, ok := q.TryPop(); ok { t.Fatal("empty queue returned an item") }
}

func TestCloseDrainsAndRejectsWrites(t *testing.T) {
	q := NewQueue[string](1)
	if !q.TryPush("pending") { t.Fatal("push failed") }
	q.Close()
	if !q.Closed() { t.Fatal("queue not marked closed") }
	if q.TryPush("late") { t.Fatal("closed queue accepted event") }
	got, ok := q.TryPop()
	if !ok || got != "pending" { t.Fatalf("drain=(%q,%v)", got, ok) }
	if _, ok := q.TryPop(); ok { t.Fatal("queue should be empty") }
}

func TestConcurrentProducersStayWithinCapacity(t *testing.T) {
	q := NewQueue[int](64)
	var wg sync.WaitGroup
	for p := 0; p < 8; p++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 100; i++ { q.TryPush(base*100+i) }
		}(p)
	}
	wg.Wait()
	if got := q.Len(); got > 64 { t.Fatalf("length=%d exceeds capacity", got) }
	if q.Dropped() != 736 { t.Fatalf("dropped=%d, want 736", q.Dropped()) }
}
