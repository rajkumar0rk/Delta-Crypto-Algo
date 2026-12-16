package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func validEvent(sequence uint64, payload []byte) Event {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	return Event{
		Source: "delta-india", Channel: "ticker", Symbol: "BTCUSD",
		Sequence: sequence, ExchangeTime: now, ReceivedTime: now.Add(time.Millisecond), Payload: payload,
	}
}

func TestQueueRejectsInvalidEvents(t *testing.T) {
	q, err := NewQueue(1)
	if err != nil {
		t.Fatal(err)
	}
	cases := []Event{
		{},
		func() Event { e := validEvent(0, []byte("{}")); return e }(),
		func() Event { e := validEvent(1, []byte("{}")); e.ExchangeTime = time.Time{}; return e }(),
		func() Event { e := validEvent(1, nil); return e }(),
		func() Event { e := validEvent(1, make([]byte, MaxPayloadBytes+1)); return e }(),
	}
	for _, event := range cases {
		if err := q.Publish(event); !errors.Is(err, ErrInvalidEvent) {
			t.Fatalf("Publish() error = %v, want ErrInvalidEvent", err)
		}
	}
}

func TestQueueIsBoundedFIFOAndCopiesPayload(t *testing.T) {
	q, _ := NewQueue(2)
	payload := []byte("first")
	if err := q.Publish(validEvent(1, payload)); err != nil {
		t.Fatal(err)
	}
	payload[0] = 'X'
	if err := q.Publish(validEvent(2, []byte("second"))); err != nil {
		t.Fatal(err)
	}
	if err := q.Publish(validEvent(3, []byte("third"))); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Publish() = %v, want ErrQueueFull", err)
	}

	first, err := q.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if string(first.Payload) != "first" || first.Sequence != 1 {
		t.Fatalf("first event = %#v", first)
	}
	second, err := q.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if string(second.Payload) != "second" || second.Sequence != 2 {
		t.Fatalf("second event = %#v", second)
	}
	if first.ExchangeTime.Location() != time.UTC {
		t.Fatal("exchange timestamp was not normalized to UTC")
	}
}

func TestQueueCloseDrainsAndRejectsPublish(t *testing.T) {
	q, _ := NewQueue(1)
	if err := q.Publish(validEvent(1, []byte("{}"))); err != nil {
		t.Fatal(err)
	}
	q.Close()
	q.Close()
	if err := q.Publish(validEvent(2, []byte("{}"))); !errors.Is(err, ErrClosed) {
		t.Fatalf("Publish() = %v, want ErrClosed", err)
	}
	if _, err := q.Next(context.Background()); err != nil {
		t.Fatalf("drain: %v", err)
	}
	if _, err := q.Next(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Next() = %v, want ErrClosed", err)
	}
}

func TestQueueNextHonorsContext(t *testing.T) {
	q, _ := NewQueue(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Next() = %v, want context.Canceled", err)
	}
}

func TestQueueConcurrentPublishAndCloseIsRaceSafe(t *testing.T) {
	q, _ := NewQueue(32)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(base uint64) {
			defer wg.Done()
			for n := uint64(1); n <= 100; n++ {
				err := q.Publish(validEvent(base+n, []byte("{}")))
				if err != nil && !errors.Is(err, ErrQueueFull) && !errors.Is(err, ErrClosed) {
					t.Errorf("Publish(): %v", err)
					return
				}
			}
		}(uint64(i) * 1000)
	}
	q.Close()
	wg.Wait()
	for {
		_, err := q.Next(context.Background())
		if errors.Is(err, ErrClosed) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}
