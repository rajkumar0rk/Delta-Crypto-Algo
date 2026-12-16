package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestQueueBoundsAndFIFO(t *testing.T) {
	q, err := NewQueue(2)
	if err != nil { t.Fatal(err) }
	first := Event{Venue:"delta", Channel:"trades", Symbol:"ABC", Sequence:1, Payload:[]byte("one")}
	if err := q.Publish(first); err != nil { t.Fatal(err) }
	first.Payload[0] = 'X'
	if err := q.Publish(Event{Sequence:2, Payload:[]byte("two")}); err != nil { t.Fatal(err) }
	if err := q.Publish(Event{Sequence:3}); !errors.Is(err, ErrFull) { t.Fatalf("want ErrFull, got %v", err) }
	got, err := q.Next(context.Background())
	if err != nil { t.Fatal(err) }
	if got.Sequence != 1 || string(got.Payload) != "one" { t.Fatalf("first event mutated or reordered: %#v", got) }
	got, err = q.Next(context.Background())
	if err != nil { t.Fatal(err) }
	if got.Sequence != 2 { t.Fatalf("want sequence 2, got %d", got.Sequence) }
	stats := q.Stats()
	if stats.Accepted != 2 || stats.Delivered != 2 || stats.RejectedFull != 1 || stats.Depth != 0 { t.Fatalf("unexpected stats: %+v", stats) }
}

func TestCloseDrainsAndRejects(t *testing.T) {
	q, _ := NewQueue(1)
	if err := q.Publish(Event{Sequence:7}); err != nil { t.Fatal(err) }
	q.Close()
	q.Close()
	if err := q.Publish(Event{}); !errors.Is(err, ErrClosed) { t.Fatalf("want ErrClosed, got %v", err) }
	event, err := q.Next(context.Background())
	if err != nil || event.Sequence != 7 { t.Fatalf("drain: event=%+v err=%v", event, err) }
	if _, err := q.Next(context.Background()); !errors.Is(err, ErrClosed) { t.Fatalf("want drained ErrClosed, got %v", err) }
}

func TestNextHonorsCancellation(t *testing.T) {
	q, _ := NewQueue(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Next(ctx); !errors.Is(err, context.Canceled) { t.Fatalf("got %v", err) }
}

func TestConcurrentPublishAndDrain(t *testing.T) {
	const producers, each = 4, 100
	q, _ := NewQueue(producers*each)
	var wg sync.WaitGroup
	for p:=0; p<producers; p++ {
		wg.Add(1)
		go func(base int) { defer wg.Done(); for i:=0;i<each;i++ {
			if err:=q.Publish(Event{Sequence:uint64(base*each+i+1)}); err!=nil { t.Errorf("publish: %v",err); return }
		} }(p)
	}
	wg.Wait()
	seen:=make(map[uint64]bool, producers*each)
	for i:=0;i<producers*each;i++ {
		ctx,cancel:=context.WithTimeout(context.Background(),time.Second)
		e,err:=q.Next(ctx); cancel()
		if err!=nil { t.Fatal(err) }
		if seen[e.Sequence] { t.Fatalf("duplicate sequence %d",e.Sequence) }
		seen[e.Sequence]=true
	}
	if got:=q.Stats().Delivered; got!=producers*each { t.Fatalf("delivered=%d",got) }
}

func TestCloseWakesAllWaitingConsumers(t *testing.T) {
	q, _ := NewQueue(2)
	const consumers = 3
	results := make(chan error, consumers)
	started := make(chan struct{}, consumers)
	for i:=0;i<consumers;i++ {
		go func() { started<-struct{}{}; _,err:=q.Next(context.Background()); results<-err }()
	}
	for i:=0;i<consumers;i++ { <-started }
	// Give consumers an opportunity to enter the wait path; Close is a broadcast,
	// so correctness does not depend on how many are already waiting.
	time.Sleep(10*time.Millisecond)
	q.Close()
	for i:=0;i<consumers;i++ {
		select {
		case err:=<-results:
			if !errors.Is(err,ErrClosed) { t.Fatalf("want ErrClosed, got %v",err) }
		case <-time.After(time.Second): t.Fatal("consumer remained blocked after Close")
		}
	}
}

func TestQueueRejectsInvalidCapacityAndNilContext(t *testing.T) {
	if _,err:=NewQueue(0); err==nil { t.Fatal("zero capacity must fail") }
	q,_:=NewQueue(1)
	if _,err:=q.Next(nil); err==nil { t.Fatal("nil context must fail") }
}
