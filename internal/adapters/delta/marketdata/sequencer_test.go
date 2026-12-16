package marketdata

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSequencerRequiresSnapshotAndContiguousUpdates(t *testing.T) {
	var s Sequencer
	if err := s.Admit(1); !errors.Is(err, ErrUninitialized) {
		t.Fatalf("Admit before snapshot = %v", err)
	}
	if err := s.ResetFromSnapshot(10); err != nil {
		t.Fatal(err)
	}
	if err := s.Admit(11); err != nil {
		t.Fatal(err)
	}
	if err := s.Admit(11); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate = %v", err)
	}
	if err := s.Admit(10); !errors.Is(err, ErrStale) {
		t.Fatalf("stale = %v", err)
	}
	if err := s.Admit(13); !errors.Is(err, ErrGap) {
		t.Fatalf("gap = %v", err)
	}
	if _, ready := s.State(); ready {
		t.Fatal("gap must desynchronize stream")
	}
	if err := s.Admit(12); !errors.Is(err, ErrDesynchronized) {
		t.Fatalf("update after gap = %v", err)
	}
	if err := s.ResetFromSnapshot(12); err != nil {
		t.Fatalf("newer snapshot recovery: %v", err)
	}
	if err := s.Admit(13); err != nil {
		t.Fatalf("post-recovery update: %v", err)
	}
}

func TestSequencerRejectsInvalidAndOldSnapshots(t *testing.T) {
	var s Sequencer
	if err := s.ResetFromSnapshot(0); !errors.Is(err, ErrInvalidSequence) {
		t.Fatalf("zero snapshot = %v", err)
	}
	if err := s.ResetFromSnapshot(5); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetFromSnapshot(5); !errors.Is(err, ErrStale) {
		t.Fatalf("same snapshot = %v", err)
	}
	if err := s.ResetFromSnapshot(4); !errors.Is(err, ErrStale) {
		t.Fatalf("older snapshot = %v", err)
	}
}

func TestSequencerConcurrentDuplicateAdmission(t *testing.T) {
	var s Sequencer
	if err := s.ResetFromSnapshot(100); err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.Admit(101) == nil {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := accepted.Load(); got != 1 {
		t.Fatalf("accepted duplicate sequence %d times, want 1", got)
	}
	last, ready := s.State()
	if last != 101 || !ready {
		t.Fatalf("state = (%d, %v), want (101, true)", last, ready)
	}
}

func TestSequencerSequenceOverflowFailsClosed(t *testing.T) {
	var s Sequencer
	if err := s.ResetFromSnapshot(^uint64(0)); err != nil {
		t.Fatal(err)
	}
	if err := s.Admit(1); !errors.Is(err, ErrGap) {
		t.Fatalf("wrapped sequence = %v", err)
	}
	if _, ready := s.State(); ready {
		t.Fatal("overflow must desynchronize stream")
	}
}
