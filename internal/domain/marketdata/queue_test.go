package marketdata

import "testing"

func TestQueueOverflowRecovery(t *testing.T) {
	q := NewQueue[int](2)
	if !q.Push(1) || !q.Push(2) {
		t.Fatal("initial admission failed")
	}
	if v, ok := q.Pop(); !ok || v != 1 {
		t.Fatal("FIFO order violated")
	}
	if !q.Push(3) || q.Push(4) || q.Push(5) {
		t.Fatal("overflow did not fail closed")
	}
	if _, ok := q.Pop(); ok {
		t.Fatal("invalid backlog escaped")
	}
	if depth, failed, count := q.State(); depth != 0 || !failed || count != 1 {
		t.Fatalf("unexpected state: %d %v %d", depth, failed, count)
	}
	q.Reset()
	if !q.Push(6) {
		t.Fatal("recovery failed")
	}
	if v, ok := q.Pop(); !ok || v != 6 {
		t.Fatal("recovered queue returned wrong value")
	}
	if depth, failed, count := q.State(); depth != 0 || failed || count != 1 {
		t.Fatalf("unexpected recovered state: %d %v %d", depth, failed, count)
	}
}

func TestQueueCapacityAndZeroValue(t *testing.T) {
	for _, capacity := range []int{-1, 0, 65537} {
		if NewQueue[int](capacity) != nil {
			t.Fatal("invalid capacity admitted")
		}
	}
	var q Queue[int]
	if q.Push(1) {
		t.Fatal("zero-value queue admitted event")
	}
	if _, ok := q.Pop(); ok {
		t.Fatal("empty queue returned event")
	}
}
