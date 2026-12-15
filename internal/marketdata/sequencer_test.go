package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func newTestSequencer(t *testing.T, capacity int) *Sequencer {
	t.Helper()
	s, err := NewSequencer(capacity, 4)
	if err != nil { t.Fatal(err) }
	if err := s.SetBaseline("BTC-PERP", 1, 10); err != nil { t.Fatal(err) }
	return s
}

func TestSequencerRequiresSnapshotBaseline(t *testing.T) {
	s, _ := NewSequencer(2, 1)
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:1}); got != Invalid {
		t.Fatalf("Push without baseline = %v, want Invalid", got)
	}
	if err := s.SetBaseline("BTC-PERP", 1, 10); err != nil { t.Fatal(err) }
	if err := s.SetBaseline("ETH-PERP", 1, 10); !errors.Is(err, ErrTooManyStreams) {
		t.Fatalf("stream limit error = %v", err)
	}
}

func TestSequencerAcceptsContiguousEventsAndDetachesPayload(t *testing.T) {
	s := newTestSequencer(t, 2)
	payload := []byte("tick")
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:11, Payload:payload}); got != Accepted {
		t.Fatalf("Push = %v", got)
	}
	payload[0] = 'X'
	out := s.Drain(1)
	if len(out) != 1 || string(out[0].Payload) != "tick" { t.Fatalf("drained payload = %#v", out) }
	out[0].Payload[0] = 'Y'
	if s.QueueDepth() != 0 { t.Fatal("queue not empty after drain") }
}

func TestSequencerClassifiesDuplicateAndOutOfOrder(t *testing.T) {
	s := newTestSequencer(t, 4)
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:10}); got != Duplicate { t.Fatalf("duplicate = %v", got) }
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:9}); got != OutOfOrder { t.Fatalf("old event = %v", got) }
	stats, _ := s.Stats("BTC-PERP")
	if stats.Duplicates != 1 || stats.OutOfOrder != 1 { t.Fatalf("stats = %+v", stats) }
}

func TestSequencerGapLatchesUntilNewSnapshotEpoch(t *testing.T) {
	s := newTestSequencer(t, 4)
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:12}); got != Gap { t.Fatalf("gap = %v", got) }
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:11}); got != Desynchronized { t.Fatalf("latched = %v", got) }
	if err := s.SetBaseline("BTC-PERP", 1, 12); !errors.Is(err, ErrEpochNotAdvanced) { t.Fatalf("same epoch recovery = %v", err) }
	if err := s.SetBaseline("BTC-PERP", 2, 12); err != nil { t.Fatal(err) }
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:2, Sequence:13}); got != Accepted { t.Fatalf("post-snapshot = %v", got) }
}

func TestSequencerOverflowFailsClosed(t *testing.T) {
	s := newTestSequencer(t, 1)
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:11}); got != Accepted { t.Fatal(got) }
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:12}); got != Overflow { t.Fatalf("overflow = %v", got) }
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:12}); got != Desynchronized { t.Fatalf("after overflow = %v", got) }
	stats, _ := s.Stats("BTC-PERP")
	if stats.Dropped != 2 || !stats.Desynchronized { t.Fatalf("stats = %+v", stats) }
	if err := s.SetBaseline("BTC-PERP", 2, 12); !errors.Is(err, ErrPendingEvents) { t.Fatalf("recovery with queued event = %v", err) }
	s.Drain(1)
	if err := s.SetBaseline("BTC-PERP", 2, 12); err != nil { t.Fatal(err) }
}

func TestSequencerRejectsWrongEpochAndInvalidEvents(t *testing.T) {
	s := newTestSequencer(t, 2)
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:2, Sequence:11}); got != Desynchronized { t.Fatalf("wrong epoch = %v", got) }
	if got := s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:11}); got != Desynchronized { t.Fatalf("latched = %v", got) }
	if got := s.Push(Event{Stream:"", Epoch:1, Sequence:1}); got != Invalid { t.Fatalf("invalid = %v", got) }
}

func TestSequencerConcurrentPushAndDrain(t *testing.T) {
	s := newTestSequencer(t, 256)
	var wg sync.WaitGroup
	for worker:=0; worker<8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i:=0; i<100; i++ {
				s.QueueDepth()
				s.Stats("BTC-PERP")
				s.Drain(8)
			}
		}()
	}
	wg.Wait()
	if s.QueueDepth() > 256 { t.Fatal("queue exceeded configured capacity") }
}

func TestSequencerDrainLimitAndEmpty(t *testing.T) {
	s := newTestSequencer(t, 4)
	for seq:=uint64(11); seq<=13; seq++ {
		if got:=s.Push(Event{Stream:"BTC-PERP", Epoch:1, Sequence:seq}); got!=Accepted { t.Fatalf("seq %d: %v",seq,got) }
	}
	if got:=len(s.Drain(2)); got!=2 { t.Fatalf("drain count = %d",got) }
	if got:=len(s.Drain(0)); got!=0 { t.Fatalf("zero drain = %d",got) }
	if got:=len(s.Drain(5)); got!=1 { t.Fatalf("final drain = %d",got) }
}
