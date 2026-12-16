package marketdata

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func queueEvent(sequence uint64, payload string) Event {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	event, err := NewEvent("delta", "ticker", "BTCUSD", sequence, now, now, []byte(payload))
	if err != nil {
		panic(err)
	}
	return event
}

func TestNewQueueRequiresPositiveCapacity(t *testing.T) {
	for _, capacity := range []int{0, -1} {
		if _, err := NewQueue(capacity); err == nil {
			t.Fatalf("NewQueue(%d) unexpectedly succeeded", capacity)
		}
	}
}

func TestQueueIsBoundedAndPreservesFIFO(t *testing.T) {
	q, err := NewQueue(2)
	if err != nil {
		t.Fatal(err)
	}
	first, second := queueEvent(1, `{"n":1}`), queueEvent(2, `{"n":2}`)
	if err := q.Push(first); err != nil { t.Fatal(err) }
	if err := q.Push(second); err != nil { t.Fatal(err) }
	if err := q.Push(queueEvent(3, `{"n":3}`)); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Push on full queue = %v, want ErrQueueFull", err)
	}
	if q.Len() != 2 || q.Capacity() != 2 {
		t.Fatalf("Len/Capacity = %d/%d, want 2/2", q.Len(), q.Capacity())
	}
	for _, want := range []uint64{1, 2} {
		got, ok := q.Pop()
		if !ok || got.Sequence != want {
			t.Fatalf("Pop = (%d, %v), want (%d, true)", got.Sequence, ok, want)
		}
	}
	if _, ok := q.Pop(); ok { t.Fatal("Pop on empty queue succeeded") }
}

func TestQueueDetachesPayloadAtBothBoundaries(t *testing.T) {
	q, _ := NewQueue(1)
	input := queueEvent(1, `{"price":123}`)
	if err := q.Push(input); err != nil { t.Fatal(err) }
	input.Payload[9] = '9'
	got, ok := q.Pop()
	if !ok { t.Fatal("Pop returned no event") }
	if string(got.Payload) != `{"price":123}` { t.Fatalf("queued payload changed: %s", got.Payload) }
	got.Payload[9] = '8'
	if string(input.Payload) != `{"price":923}` { t.Fatalf("unexpected input mutation: %s", input.Payload) }
}

func TestClosedQueueDrainsButRejectsNewEvents(t *testing.T) {
	q, _ := NewQueue(1)
	if err := q.Push(queueEvent(1, `{}`)); err != nil { t.Fatal(err) }
	q.Close()
	if err := q.Push(queueEvent(2, `{}`)); !errors.Is(err, ErrQueueClosed) {
		t.Fatalf("Push after Close = %v, want ErrQueueClosed", err)
	}
	if event, ok := q.Pop(); !ok || event.Sequence != 1 {
		t.Fatalf("drain Pop = (%v, %v)", event.Sequence, ok)
	}
	if _, ok := q.Pop(); ok { t.Fatal("closed empty queue returned an event") }
}

func TestQueueConcurrentProducersNeverExceedCapacity(t *testing.T) {
	q, _ := NewQueue(64)
	var wg sync.WaitGroup
	for i := 0; i < 128; i++ {
		wg.Add(1)
		go func(sequence uint64) {
			defer wg.Done()
			_ = q.Push(queueEvent(sequence+1, `{}`))
		}(uint64(i))
	}
	wg.Wait()
	if got := q.Len(); got > q.Capacity() {
		t.Fatalf("queue length %d exceeds capacity %d", got, q.Capacity())
	}
}
