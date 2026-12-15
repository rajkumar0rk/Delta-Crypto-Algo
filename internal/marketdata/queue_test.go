package marketdata

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestQueueRejectsInvalidCapacity(t *testing.T) {
	if _, err := NewQueue[int](0); !errors.Is(err, ErrInvalidCapacity) { t.Fatalf("err=%v", err) }
	if _, err := NewQueue[int](-1); !errors.Is(err, ErrInvalidCapacity) { t.Fatalf("err=%v", err) }
}

func TestQueueBoundedFIFOAndDropNewest(t *testing.T) {
	q, _ := NewQueue[int](2)
	if err := q.Push(1); err != nil { t.Fatal(err) }
	if err := q.Push(2); err != nil { t.Fatal(err) }
	if err := q.Push(3); !errors.Is(err, ErrFull) { t.Fatalf("err=%v", err) }
	if got := q.Drain(1); !reflect.DeepEqual(got, []int{1}) { t.Fatalf("got %v", got) }
	if err := q.Push(3); err != nil { t.Fatal(err) }
	if got := q.Drain(8); !reflect.DeepEqual(got, []int{2,3}) { t.Fatalf("got %v", got) }
	depth, capacity, dropped, closed := q.Stats()
	if depth != 0 || capacity != 2 || dropped != 1 || closed { t.Fatalf("stats %d %d %d %v", depth, capacity, dropped, closed) }
}

func TestQueueDrainLimitAndClose(t *testing.T) {
	q, _ := NewQueue[string](3)
	_ = q.Push("a"); _ = q.Push("b")
	if got := q.Drain(0); got != nil { t.Fatalf("nonpositive drain: %v", got) }
	q.Close()
	if err := q.Push("c"); !errors.Is(err, ErrClosed) { t.Fatalf("err=%v", err) }
	if got := q.Drain(1); !reflect.DeepEqual(got, []string{"a"}) { t.Fatalf("got %v", got) }
	if got := q.Drain(5); !reflect.DeepEqual(got, []string{"b"}) { t.Fatalf("got %v", got) }
	q.Close() // idempotent
}

func TestQueueConcurrentPushDrainMaintainsBounds(t *testing.T) {
	q, _ := NewQueue[int](32)
	var wg sync.WaitGroup
	for p := 0; p < 4; p++ {
		wg.Add(1)
		go func(base int) { defer wg.Done(); for i:=0;i<1000;i++ { _ = q.Push(base+i) } }(p*1000)
	}
	for c := 0; c < 2; c++ {
		wg.Add(1)
		go func() { defer wg.Done(); for i:=0;i<500;i++ { _ = q.Drain(7) } }()
	}
	wg.Wait()
	depth, capacity, _, _ := q.Stats()
	if depth < 0 || depth > capacity { t.Fatalf("invalid bounds: %d/%d", depth, capacity) }
}

func TestQueueDiscardInvalidatesWrappedBufferAtomically(t *testing.T) {
	q, err := NewQueue[*int](4)
	if err != nil { t.Fatal(err) }
	a, b, c, d, e := 1, 2, 3, 4, 5
	for _, v := range []*int{&a, &b, &c} {
		if err := q.Push(v); err != nil { t.Fatal(err) }
	}
	if got := q.Drain(1); len(got) != 1 || *got[0] != 1 { t.Fatalf("drain=%v", got) }
	for _, v := range []*int{&d, &e} {
		if err := q.Push(v); err != nil { t.Fatal(err) }
	}
	if got := q.Discard(); got != 4 { t.Fatalf("discarded=%d, want 4", got) }
	if got := q.Discard(); got != 0 { t.Fatalf("second discard=%d, want 0", got) }
	for i, slot := range q.buf {
		if slot != nil { t.Fatalf("slot %d retained invalidated pointer", i) }
	}
	depth, capacity, dropped, closed := q.Stats()
	if depth != 0 || capacity != 4 || dropped != 0 || closed { t.Fatalf("stats=%d/%d dropped=%d closed=%v", depth, capacity, dropped, closed) }
	if err := q.Push(&a); err != nil { t.Fatalf("discard closed queue: %v", err) }
	if got := q.Drain(1); len(got) != 1 || *got[0] != 1 { t.Fatalf("post-discard drain=%v", got) }
}
