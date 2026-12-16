package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestIngressCopiesPayloadAndPreservesOtherStreams(t *testing.T) {
	q, err := NewIngress(4)
	if err != nil { t.Fatal(err) }
	payload := []byte("one")
	if err := q.Push(Event{Stream:"BTC-PERP", Sequence:10, Payload:payload}); err != nil { t.Fatal(err) }
	payload[0] = 'X'
	if err := q.Push(Event{Stream:"ETH-PERP", Sequence:20, Payload:[]byte("eth")}); err != nil { t.Fatal(err) }
	if err := q.Push(Event{Stream:"BTC-PERP", Sequence:12, Payload:[]byte("gap")}); !errors.Is(err, ErrDesynchronized) { t.Fatalf("gap: %v", err) }
	if _, err := q.Pop(); err == false { t.Fatal("unaffected stream was discarded") }
}

func TestIngressRequiresSnapshotAfterGap(t *testing.T) {
	q, _ := NewIngress(2)
	_ = q.Push(Event{Stream:"S", Sequence:5, Payload:[]byte("a")})
	if err := q.Push(Event{Stream:"S", Sequence:7, Payload:[]byte("gap")}); !errors.Is(err, ErrDesynchronized) { t.Fatalf("got %v", err) }
	if err := q.Push(Event{Stream:"S", Sequence:6, Payload:[]byte("late")}); !errors.Is(err, ErrDesynchronized) { t.Fatalf("must remain blocked: %v", err) }
	if err := q.Recover("S", 8); err != nil { t.Fatal(err) }
	if err := q.Push(Event{Stream:"S", Sequence:9, Payload:[]byte("fresh")}); err != nil { t.Fatal(err) }
	e, ok := q.Pop()
	if !ok || e.Sequence != 9 { t.Fatalf("unexpected recovered event: %+v %v", e, ok) }
}

func TestIngressRejectsStaleAndQueueOverflowWithoutAdvancing(t *testing.T) {
	q, _ := NewIngress(1)
	if err := q.Push(Event{Stream:"S", Sequence:1, Payload:[]byte("a")}); err != nil { t.Fatal(err) }
	if err := q.Push(Event{Stream:"S", Sequence:2, Payload:[]byte("b")}); !errors.Is(err, ErrQueueFull) { t.Fatalf("got %v", err) }
	_, _ = q.Pop()
	if err := q.Push(Event{Stream:"S", Sequence:2, Payload:[]byte("b")}); err != nil { t.Fatalf("retry after capacity frees: %v", err) }
	if err := q.Push(Event{Stream:"S", Sequence:1, Payload:[]byte("old")}); !errors.Is(err, ErrInvalidEvent) { t.Fatalf("stale: %v", err) }
}

func TestIngressConcurrentIndependentStreams(t *testing.T) {
	q, _ := NewIngress(256)
	var wg sync.WaitGroup
	for n:=0; n<8; n++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			stream := string(rune('A'+id))
			for seq:=uint64(1); seq<=20; seq++ {
				if err:=q.Push(Event{Stream:stream, Sequence:seq, Payload:[]byte{byte(seq)}}); err!=nil { t.Errorf("stream %s seq %d: %v",stream,seq,err); return }
			}
		}(n)
	}
	wg.Wait()
	if got:=q.Stats().Accepted; got!=160 { t.Fatalf("accepted=%d",got) }
}
