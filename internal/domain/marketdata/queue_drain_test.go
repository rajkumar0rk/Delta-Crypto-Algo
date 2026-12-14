package marketdata

import (
	"reflect"
	"testing"
)

func TestQueueDrainBoundedFIFOAndDetachedResult(t *testing.T) {
	q := NewQueue[int](3)
	for _, v := range []int{1, 2, 3} {
		if !q.Push(v) { t.Fatalf("push %d failed", v) }
	}
	first := q.Drain(2)
	if !reflect.DeepEqual(first, []int{1, 2}) { t.Fatalf("first drain = %v", first) }
	if !q.Push(4) { t.Fatal("push after drain failed") }
	if got := q.Drain(99); !reflect.DeepEqual(got, []int{3, 4}) { t.Fatalf("remaining drain = %v", got) }
	if depth, failed, _ := q.State(); depth != 0 || failed { t.Fatalf("unexpected state depth=%d failed=%v", depth, failed) }
	first[0] = 99
	if !q.Push(5) { t.Fatal("push after detached mutation failed") }
	if got := q.Drain(1); !reflect.DeepEqual(got, []int{5}) { t.Fatalf("queue storage affected by returned slice: %v", got) }
}

func TestQueueDrainNoopAndOverflowFailClosed(t *testing.T) {
	q := NewQueue[string](1)
	if got := q.Drain(0); got != nil { t.Fatalf("zero-limit drain = %v, want nil", got) }
	if !q.Push("a") { t.Fatal("initial push failed") }
	if q.Push("b") { t.Fatal("overflow must reject") }
	if got := q.Drain(1); got != nil { t.Fatalf("drain exposed invalid backlog: %v", got) }
	if depth, failed, overflows := q.State(); depth != 0 || !failed || overflows != 1 { t.Fatalf("state = (%d,%v,%d)", depth, failed, overflows) }
}

func TestQueueDrainEmpty(t *testing.T) {
	q := NewQueue[int](2)
	if got := q.Drain(4); got != nil { t.Fatalf("empty drain = %v, want nil", got) }
}
