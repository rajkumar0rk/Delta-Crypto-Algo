package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestQueueCapacityFIFOAndAccounting(t *testing.T) {
	q, err := NewQueue(2)
	if err != nil { t.Fatal(err) }
	if !errors.Is(q.DequeueErrorForTest(), ErrQueueEmpty) { t.Fatal("expected empty") }
	for i := uint64(1); i <= 2; i++ {
		if err := q.Enqueue(Event{Stream:"BTC-USD", Sequence:i}); err != nil { t.Fatal(err) }
	}
	if err := q.Enqueue(Event{}); !errors.Is(err, ErrQueueFull) { t.Fatalf("got %v", err) }
	for i := uint64(1); i <= 2; i++ {
		e, err := q.Dequeue()
		if err != nil || e.Sequence != i { t.Fatalf("event=%+v err=%v", e, err) }
	}
	s := q.Stats()
	if s.Enqueued != 2 || s.Dequeued != 2 || s.Rejected != 1 || s.Depth != 0 { t.Fatalf("stats: %+v", s) }
}

func (q *Queue) DequeueErrorForTest() error { _, err := q.Dequeue(); return err }

func TestQueueCopiesPayloadAtBothBoundaries(t *testing.T) {
	q, _ := NewQueue(1)
	payload := []byte("original")
	if err := q.Enqueue(Event{Payload:payload}); err != nil { t.Fatal(err) }
	payload[0] = 'X'
	got, err := q.Dequeue()
	if err != nil { t.Fatal(err) }
	if string(got.Payload) != "original" { t.Fatalf("payload mutated: %q", got.Payload) }
	got.Payload[0] = 'Y'
	if string(got.Payload) != "Yriginal" { t.Fatal("unexpected local mutation") }
}

func TestQueueCloseDrainsAndRejects(t *testing.T) {
	q, _ := NewQueue(1)
	_ = q.Enqueue(Event{Sequence:7})
	q.Close()
	e, err := q.Dequeue()
	if err != nil || e.Sequence != 7 { t.Fatalf("event=%+v err=%v", e, err) }
	if _, err := q.Dequeue(); !errors.Is(err, ErrQueueClosed) { t.Fatalf("got %v", err) }
	if err := q.Enqueue(Event{}); !errors.Is(err, ErrQueueClosed) { t.Fatalf("got %v", err) }
	if !q.Stats().Closed { t.Fatal("closed state not reported") }
}

func TestQueueRejectsInvalidCapacity(t *testing.T) {
	if _, err := NewQueue(0); err == nil { t.Fatal("expected error") }
	if _, err := NewQueue(-1); err == nil { t.Fatal("expected error") }
}

func TestQueueConcurrentAdmissionAndDrain(t *testing.T) {
	const producers, each = 8, 100
	q, _ := NewQueue(producers*each)
	var wg sync.WaitGroup
	for p:=0; p<producers; p++ {
		wg.Add(1)
		go func(p int) { defer wg.Done(); for i:=0; i<each; i++ {
			if err:=q.Enqueue(Event{Sequence:uint64(p*each+i+1)}); err!=nil { t.Errorf("enqueue: %v",err); return }
		} }(p)
	}
	wg.Wait()
	seen:=make(map[uint64]bool, producers*each)
	for i:=0; i<producers*each; i++ {
		e,err:=q.Dequeue(); if err!=nil { t.Fatal(err) }
		if seen[e.Sequence] { t.Fatalf("duplicate sequence %d",e.Sequence) }; seen[e.Sequence]=true
	}
	if len(seen)!=producers*each { t.Fatalf("got %d events",len(seen)) }
}
