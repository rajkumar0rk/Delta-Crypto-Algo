package marketdata

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func testEvent(seq uint64) Event {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	return Event{Venue:"delta-india", Channel:"ticker", Symbol:"TEST", Sequence:seq,
		ExchangeTime:now, ReceivedAt:now, Payload:[]byte("price")}
}

func TestPublishCopiesPayloadPerSubscriber(t *testing.T) {
	h := NewHub()
	a, _ := h.Subscribe(1); b, _ := h.Subscribe(1)
	e := testEvent(1)
	if err := h.Publish(e); err != nil { t.Fatal(err) }
	e.Payload[0] = 'X'
	gotA, gotB := <-a.C, <-b.C
	if string(gotA.Payload) != "price" || string(gotB.Payload) != "price" { t.Fatal("payload alias escaped") }
	gotA.Payload[0] = 'Y'
	if string(gotB.Payload) != "price" { t.Fatal("subscribers share payload storage") }
}

func TestOverflowDetachesOnlySlowSubscriber(t *testing.T) {
	h := NewHub()
	slow, _ := h.Subscribe(1); fast, _ := h.Subscribe(2)
	if err := h.Publish(testEvent(1)); err != nil { t.Fatal(err) }
	if !errors.Is(h.Publish(testEvent(2)), ErrQueueFull) { t.Fatal("expected explicit overflow") }
	if slow.Dropped() != 1 { t.Fatalf("dropped=%d", slow.Dropped()) }
	if got, ok := <-slow.C; !ok || got.Sequence != 1 { t.Fatal("buffered event should remain drainable") }
	if _, ok := <-slow.C; ok { t.Fatal("overflowed subscription must close") }
	if h.SubscriberCount() != 1 { t.Fatalf("subscribers=%d", h.SubscriberCount()) }
	if got := <-fast.C; got.Sequence != 1 { t.Fatal("fast subscriber lost FIFO event") }
	if got := <-fast.C; got.Sequence != 2 { t.Fatal("fast subscriber lost second event") }
}

func TestUnsubscribeAndCloseAreIdempotent(t *testing.T) {
	h := NewHub(); s, _ := h.Subscribe(1)
	h.Unsubscribe(s); h.Unsubscribe(s); h.Close(); h.Close()
	if _, ok := <-s.C; ok { t.Fatal("channel should be closed") }
	if _, err := h.Subscribe(1); !errors.Is(err, ErrClosed) { t.Fatal("subscribe after close must fail") }
	if !errors.Is(h.Publish(testEvent(1)), ErrClosed) { t.Fatal("publish after close must fail") }
}

func TestRejectInvalidEvent(t *testing.T) {
	if !errors.Is(NewHub().Publish(Event{}), ErrInvalidEvent) { t.Fatal("invalid event accepted") }
}

func TestConcurrentPublishAndUnsubscribe(t *testing.T) {
	h := NewHub(); s, _ := h.Subscribe(256)
	var wg sync.WaitGroup
	for i:=0; i<4; i++ {
		wg.Add(1)
		go func(offset int) { defer wg.Done(); for n:=1; n<=50; n++ { _ = h.Publish(testEvent(uint64(offset*50+n))) } }(i)
	}
	wg.Wait()
	h.Unsubscribe(s)
}
