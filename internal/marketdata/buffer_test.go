package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func newReady(t *testing.T, capacity int) *Buffer {
	t.Helper()
	b, err := NewBuffer(capacity)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Reset("ticker:XYZ", 1, 40); err != nil {
		t.Fatal(err)
	}
	return b
}

func ev(seq uint64, payload string) Event {
	return Event{Stream: "ticker:XYZ", Epoch: 1, Sequence: seq, Payload: []byte(payload)}
}

func TestBufferRequiresValidCapacityAndSnapshotBaseline(t *testing.T) {
	for _, n := range []int{0, -1} {
		if _, err := NewBuffer(n); !errors.Is(err, ErrInvalidCapacity) {
			t.Fatalf("capacity %d: %v", n, err)
		}
	}
	b, _ := NewBuffer(2)
	if err := b.Push(ev(41, "x")); !errors.Is(err, ErrUnhealthy) {
		t.Fatalf("pre-baseline push: %v", err)
	}
	if err := b.Reset(" ticker:XYZ", 1, 40); !errors.Is(err, ErrInvalidReset) {
		t.Fatalf("bad stream accepted: %v", err)
	}
}

func TestBufferAdmitsContiguousSequenceAndDetachedFIFO(t *testing.T) {
	b := newReady(t, 3)
	for _, e := range []Event{ev(41, "a"), ev(42, "b"), ev(43, "c")} {
		if err := b.Push(e); err != nil {
			t.Fatal(err)
		}
	}
	state := b.State()
	if !state.Healthy || state.Queued != 3 || state.LastSequence != 43 {
		t.Fatalf("state: %+v", state)
	}
	batch := b.Drain(2)
	if len(batch) != 2 || string(batch[0].Payload) != "a" || string(batch[1].Payload) != "b" {
		t.Fatalf("batch: %+v", batch)
	}
	batch[0].Payload[0] = 'z'
	remaining := b.Drain(10)
	if len(remaining) != 1 || string(remaining[0].Payload) != "c" {
		t.Fatalf("remaining: %+v", remaining)
	}
	if b.Drain(0) != nil {
		t.Fatal("nonpositive drain must be no-op")
	}
}

func TestGapPoisonsUntilNewEpochSnapshot(t *testing.T) {
	b := newReady(t, 4)
	if err := b.Push(ev(42, "skip")); !errors.Is(err, ErrGap) {
		t.Fatalf("gap: %v", err)
	}
	if err := b.Push(ev(41, "late")); !errors.Is(err, ErrUnhealthy) {
		t.Fatalf("accepted after gap: %v", err)
	}
	if s := b.State(); s.Healthy || s.Failure != "sequence gap" {
		t.Fatalf("state: %+v", s)
	}
	if err := b.Reset("ticker:XYZ", 2, 900); err != nil {
		t.Fatal(err)
	}
	next := Event{Stream: "ticker:XYZ", Epoch: 2, Sequence: 901, Payload: []byte("snapshot+delta")}
	if err := b.Push(next); err != nil {
		t.Fatal(err)
	}
}

func TestDuplicateWrongStreamEpochAndOverflowFailClosed(t *testing.T) {
	b := newReady(t, 1)
	if err := b.Push(ev(41, "one")); err != nil {
		t.Fatal(err)
	}
	if err := b.Push(ev(41, "dup")); !errors.Is(err, ErrSequence) {
		t.Fatalf("duplicate: %v", err)
	}
	wrong := ev(42, "wrong")
	wrong.Stream = "book:XYZ"
	if err := b.Push(wrong); !errors.Is(err, ErrStream) {
		t.Fatalf("stream: %v", err)
	}
	wrong = ev(42, "wrong")
	wrong.Epoch = 0
	if err := b.Push(wrong); !errors.Is(err, ErrEpoch) {
		t.Fatalf("epoch: %v", err)
	}
	if err := b.Push(ev(42, "overflow")); !errors.Is(err, ErrOverflow) {
		t.Fatalf("overflow: %v", err)
	}
	if b.State().Healthy {
		t.Fatal("overflow must poison stream")
	}
	if err := b.Reset("ticker:XYZ", 1, 42); !errors.Is(err, ErrInvalidReset) {
		t.Fatalf("epoch rollback accepted: %v", err)
	}
	if err := b.Reset("ticker:XYZ", 2, 42); err != nil {
		t.Fatal(err)
	}
}

func TestBufferConcurrentPushAndDrainBounds(t *testing.T) {
	b := newReady(t, 64)
	var wg sync.WaitGroup
	for p := 0; p < 4; p++ {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			for i := 1; i <= 100; i++ {
				_ = b.Push(ev(uint64(40+p*100+i), "x"))
			}
		}(p)
	}
	for i := 0; i < 200; i++ {
		_ = b.Drain(7)
	}
	wg.Wait()
	if s := b.State(); s.Queued < 0 || s.Queued > s.Capacity {
		t.Fatalf("invalid bounds: %+v", s)
	}
}
