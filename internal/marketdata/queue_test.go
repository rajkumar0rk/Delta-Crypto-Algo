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
		validEvent(0, []byte("{}")),
		func() Event { e := validEvent(1, []byte("{}")); e.ExchangeTime = time.Time{}; return e }(),
		validEvent(1, nil),
		validEvent(1, make([]byte, MaxPayloadBytes+1)),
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

func TestQueueMetricsCountAdmissionDeliveryAndRejections(t *testing.T) {
	q, err := NewQueue(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Publish(validEvent(1, []byte("{}"))); err != nil {
		t.Fatal(err)
	}
	if err := q.Publish(validEvent(2, []byte("{}"))); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Publish() = %v, want ErrQueueFull", err)
	}
	if err := q.Publish(Event{}); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("Publish() = %v, want ErrInvalidEvent", err)
	}

	before := q.Metrics()
	if before.Accepted != 1 || before.Delivered != 0 || before.Full != 1 ||
		before.Invalid != 1 || before.Depth != 1 || before.Capacity != 1 || before.IsClosed {
		t.Fatalf("unexpected metrics before delivery: %+v", before)
	}
	if _, err := q.Next(context.Background()); err != nil {
		t.Fatal(err)
	}
	q.Close()
	if err := q.Publish(validEvent(3, []byte("{}"))); !errors.Is(err, ErrClosed) {
		t.Fatalf("Publish() = %v, want ErrClosed", err)
	}
	after := q.Metrics()
	if after.Accepted != 1 || after.Delivered != 1 || after.ClosedReject != 1 ||
		after.Depth != 0 || !after.IsClosed {
		t.Fatalf("unexpected metrics after close: %+v", after)
	}
	// A returned snapshot is a value and cannot mutate the queue's counters.
	before.Accepted = 999
	if got := q.Metrics().Accepted; got != 1 {
		t.Fatalf("metrics snapshot mutated queue: Accepted = %d", got)
	}
}

func TestQueueMetricsConcurrentSnapshotIsRaceSafe(t *testing.T) {
	q, _ := NewQueue(16)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(base uint64) {
			defer wg.Done()
			for n := uint64(1); n <= 200; n++ {
				_ = q.Publish(validEvent(base+n, []byte("{}")))
				_ = q.Metrics()
			}
		}(uint64(i) * 1000)
	}
	wg.Wait()
	q.Close()
	for {
		_, err := q.Next(context.Background())
		if errors.Is(err, ErrClosed) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	metrics := q.Metrics()
	if metrics.Accepted != metrics.Delivered+uint64(metrics.Depth) {
		t.Fatalf("accounting invariant failed: %+v", metrics)
	}
}
