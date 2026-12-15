package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSnapshotThenContiguousAdmission(t *testing.T) {
	s, err := NewSequencer(2)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ApplySnapshot("BTC-PERP", 10); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Admit("BTC-PERP", 11); err != nil || got != Accepted {
		t.Fatalf("admit=%v err=%v", got, err)
	}
	if got, err := s.Admit("BTC-PERP", 11); !errors.Is(err, ErrDuplicate) || got != RejectedDuplicate {
		t.Fatalf("duplicate=%v err=%v", got, err)
	}
	state, _ := s.State("BTC-PERP")
	if state.Sequence != 11 || !state.Ready {
		t.Fatalf("state=%+v", state)
	}
}
func TestGapLatchesUntilStrictlyNewerSnapshot(t *testing.T) {
	s, _ := NewSequencer(1)
	_ = s.ApplySnapshot("ETH-PERP", 5)
	if got, err := s.Admit("ETH-PERP", 7); !errors.Is(err, ErrGap) || got != RejectedGap {
		t.Fatalf("gap=%v err=%v", got, err)
	}
	if _, err := s.Admit("ETH-PERP", 6); !errors.Is(err, ErrDesynchronized) {
		t.Fatalf("latched stream accepted: %v", err)
	}
	if err := s.ApplySnapshot("ETH-PERP", 5); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("equal snapshot healed stream: %v", err)
	}
	if err := s.ApplySnapshot("ETH-PERP", 8); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Admit("ETH-PERP", 9); err != nil || got != Accepted {
		t.Fatalf("post-resync=%v err=%v", got, err)
	}
}
func TestCapacityAndIndependentStreams(t *testing.T) {
	s, _ := NewSequencer(1)
	_ = s.ApplySnapshot("A", 1)
	if err := s.ApplySnapshot("B", 1); !errors.Is(err, ErrCapacity) {
		t.Fatalf("capacity error=%v", err)
	}
	if got, err := s.Admit("A", 2); err != nil || got != Accepted {
		t.Fatalf("stream A=%v %v", got, err)
	}
	if _, err := s.Admit("B", 2); !errors.Is(err, ErrUninitialized) {
		t.Fatalf("unknown stream error=%v", err)
	}
}
func TestConcurrentAdmissionCannotAdvanceTwice(t *testing.T) {
	s, _ := NewSequencer(1)
	_ = s.ApplySnapshot("X", 100)
	var wg sync.WaitGroup
	var accepted int
	var mu sync.Mutex
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, e := s.Admit("X", 101)
			if e == nil && a == Accepted {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 {
		t.Fatalf("accepted same sequence %d times", accepted)
	}
}
func TestRejectEmptyStreamAndInvalidCapacity(t *testing.T) {
	if _, err := NewSequencer(0); !errors.Is(err, ErrCapacity) {
		t.Fatalf("constructor err=%v", err)
	}
	s, _ := NewSequencer(1)
	if err := s.ApplySnapshot("", 1); !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("snapshot err=%v", err)
	}
	if _, err := s.Admit("", 1); !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("admit err=%v", err)
	}
}
