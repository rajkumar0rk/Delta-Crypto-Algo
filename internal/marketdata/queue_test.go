package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestQueueFIFOAndCopiesPayload(t *testing.T) {
	q, err := NewQueue(2); if err != nil { t.Fatal(err) }
	input := []byte("first")
	if err := q.Publish(input); err != nil { t.Fatal(err) }
	input[0] = 'X'
	if err := q.Publish([]byte("second")); err != nil { t.Fatal(err) }
	first, err := q.Next(context.Background()); if err != nil { t.Fatal(err) }
	if string(first) != "first" { t.Fatalf("got %q", first) }
	first[0] = 'Y'
	second, err := q.Next(context.Background()); if err != nil { t.Fatal(err) }
	if string(second) != "second" { t.Fatalf("got %q", second) }
}

func TestQueueRejectsOverflowAndCountsDrops(t *testing.T) {
	q, _ := NewQueue(1)
	if err := q.Publish([]byte("one")); err != nil { t.Fatal(err) }
	if err := q.Publish([]byte("two")); !errors.Is(err, ErrQueueFull) { t.Fatalf("got %v", err) }
	if got := q.Stats(); got.Depth != 1 || got.Dropped != 1 { t.Fatalf("stats: %+v", got) }
}

func TestQueueCloseDrainsThenRejects(t *testing.T) {
	q, _ := NewQueue(1)
	_ = q.Publish([]byte("pending"))
	q.Close(); q.Close()
	if err := q.Publish([]byte("late")); !errors.Is(err, ErrQueueClosed) { t.Fatalf("got %v", err) }
	if _, err := q.Next(context.Background()); err != nil { t.Fatal(err) }
	if _, err := q.Next(context.Background()); !errors.Is(err, ErrQueueClosed) { t.Fatalf("got %v", err) }
}

func TestQueueContextCancellation(t *testing.T) {
	q, _ := NewQueue(1)
	ctx, cancel := context.WithCancel(context.Background()); cancel()
	if _, err := q.Next(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("got %v", err) }
}

func TestQueueCloseWakesAllConsumers(t *testing.T) {
	q, _ := NewQueue(1)
	const consumers = 8
	var wg sync.WaitGroup
	wg.Add(consumers)
	errs := make(chan error, consumers)
	for i := 0; i < consumers; i++ { go func(){ defer wg.Done(); _, err := q.Next(context.Background()); errs <- err }() }
	time.Sleep(10 * time.Millisecond)
	q.Close(); wg.Wait(); close(errs)
	for err := range errs { if !errors.Is(err, ErrQueueClosed) { t.Fatalf("got %v", err) } }
}

func TestQueueRejectsInvalidCapacityAndEmptyPayload(t *testing.T) {
	if _, err := NewQueue(0); err == nil { t.Fatal("expected capacity error") }
	q, _ := NewQueue(1)
	if err := q.Publish(nil); !errors.Is(err, ErrEmptyEvent) { t.Fatalf("got %v", err) }
}
