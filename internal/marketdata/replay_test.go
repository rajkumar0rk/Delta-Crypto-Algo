package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestReplayBufferRetainsNewestContiguousWindow(t *testing.T) {
	b, err := NewReplayBuffer(3)
	if err != nil { t.Fatal(err) }
	for i := uint64(1); i <= 5; i++ {
		if err := b.Append(i, []byte{byte(i)}); err != nil { t.Fatal(err) }
	}
	got, err := b.ReplayAfter(2)
	if err != nil { t.Fatal(err) }
	if len(got) != 3 || got[0].Sequence != 3 || got[2].Sequence != 5 {
		t.Fatalf("unexpected replay window: %#v", got)
	}
	if _, err := b.ReplayAfter(1); !errors.Is(err, ErrReplayWindowExpired) {
		t.Fatalf("expected expired cursor, got %v", err)
	}
}

func TestReplayBufferRejectsGapsAndFutureCursor(t *testing.T) {
	b, _ := NewReplayBuffer(2)
	if err := b.Append(1, []byte("one")); err != nil { t.Fatal(err) }
	if err := b.Append(3, []byte("three")); err == nil { t.Fatal("accepted sequence gap") }
	if _, err := b.ReplayAfter(2); !errors.Is(err, ErrReplayCursorAhead) {
		t.Fatalf("expected future cursor error, got %v", err)
	}
}

func TestReplayBufferCopiesPayloadOnWriteAndRead(t *testing.T) {
	b, _ := NewReplayBuffer(2)
	payload := []byte("tick")
	if err := b.Append(1, payload); err != nil { t.Fatal(err) }
	payload[0] = 'X'
	got, err := b.ReplayAfter(0)
	if err != nil { t.Fatal(err) }
	got[0].Payload[0] = 'Y'
	again, err := b.ReplayAfter(0)
	if err != nil { t.Fatal(err) }
	if string(again[0].Payload) != "tick" { t.Fatalf("retained payload mutated: %q", again[0].Payload) }
}

func TestReplayBufferConcurrentReadersAndWriter(t *testing.T) {
	b, _ := NewReplayBuffer(64)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := uint64(1); i <= 500; i++ {
			if err := b.Append(i, []byte("x")); err != nil { t.Errorf("append: %v", err); return }
		}
	}()
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				_, err := b.ReplayAfter(0)
				if err != nil && !errors.Is(err, ErrReplayWindowExpired) {
					t.Errorf("replay: %v", err); return
				}
			}
		}()
	}
	wg.Wait()
	if b.LatestSequence() != 500 { t.Fatalf("latest = %d", b.LatestSequence()) }
}

func TestReplayBufferRequiresPositiveCapacityAndSequence(t *testing.T) {
	if _, err := NewReplayBuffer(0); !errors.Is(err, ErrInvalidCapacity) { t.Fatalf("capacity error = %v", err) }
	b, _ := NewReplayBuffer(1)
	if err := b.Append(0, nil); err == nil { t.Fatal("accepted zero sequence") }
}
