package marketdata

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func testEvent(seq uint64, snapshot bool) Event {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	return Event{
		Key: StreamKey{Venue: "delta-india", Channel: "ticker", Symbol: "XYZ"},
		Sequence: seq, ExchangeTime: now, ReceivedAt: now,
		Snapshot: snapshot, Payload: []byte(`{"price":"1"}`),
	}
}

func TestSequencerRequiresSnapshotAndContiguousDeltas(t *testing.T) {
	s := NewSequencer()
	if _, err := s.Admit(testEvent(11, false)); !errors.Is(err, ErrUninitialized) {
		t.Fatalf("delta before snapshot: got %v", err)
	}
	if got, err := s.Admit(testEvent(10, true)); err != nil || got != AcceptedSnapshot {
		t.Fatalf("snapshot: got %v, %v", got, err)
	}
	if got, err := s.Admit(testEvent(11, false)); err != nil || got != AcceptedDelta {
		t.Fatalf("contiguous delta: got %v, %v", got, err)
	}
	if !s.Ready(testEvent(1, false).Key) {
		t.Fatal("stream should be ready")
	}
}

func TestGapInvalidatesUntilNewerSnapshot(t *testing.T) {
	s := NewSequencer()
	_, _ = s.Admit(testEvent(20, true))
	if _, err := s.Admit(testEvent(22, false)); !errors.Is(err, ErrSequenceGap) {
		t.Fatalf("gap: got %v", err)
	}
	if s.Ready(testEvent(1, false).Key) {
		t.Fatal("gap must invalidate stream")
	}
	if _, err := s.Admit(testEvent(23, false)); !errors.Is(err, ErrUninitialized) {
		t.Fatalf("delta after gap: got %v", err)
	}
	if got, err := s.Admit(testEvent(22, true)); err != nil || got != AcceptedSnapshot {
		t.Fatalf("resnapshot: got %v, %v", got, err)
	}
}

func TestRejectsDuplicateStaleAndMalformedEvents(t *testing.T) {
	s := NewSequencer()
	if _, err := s.Admit(Event{}); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("empty event: got %v", err)
	}
	_, _ = s.Admit(testEvent(5, true))
	for _, seq := range []uint64{5, 4} {
		if _, err := s.Admit(testEvent(seq, false)); !errors.Is(err, ErrStaleEvent) {
			t.Fatalf("sequence %d: got %v", seq, err)
		}
	}
}

func TestStreamsAreIsolated(t *testing.T) {
	s := NewSequencer()
	a := testEvent(1, true)
	b := testEvent(100, true)
	b.Key.Symbol = "OTHER"
	_, _ = s.Admit(a)
	_, _ = s.Admit(b)
	a.Sequence = 3
	a.Snapshot = false
	if _, err := s.Admit(a); !errors.Is(err, ErrSequenceGap) {
		t.Fatalf("first stream gap: %v", err)
	}
	if !s.Ready(b.Key) {
		t.Fatal("unrelated stream was invalidated")
	}
}

func TestConcurrentDuplicateDeltaOnlyAdmittedOnce(t *testing.T) {
	s := NewSequencer()
	_, _ = s.Admit(testEvent(1, true))
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if decision, err := s.Admit(testEvent(2, false)); err == nil && decision == AcceptedDelta {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 {
		t.Fatalf("accepted duplicate delta %d times; want 1", accepted)
	}
}

func TestSnapshotCannotRollBackReadyStream(t *testing.T) {
	s := NewSequencer()
	_, _ = s.Admit(testEvent(9, true))
	if _, err := s.Admit(testEvent(8, true)); !errors.Is(err, ErrStaleEvent) {
		t.Fatalf("stale snapshot: got %v", err)
	}
	if !s.Ready(testEvent(1, false).Key) {
		t.Fatal("rejected stale snapshot must not invalidate good stream")
	}
}

func TestSnapshotAfterGapCannotRollBackObservedSequence(t *testing.T) {
	s := NewSequencer()
	_, _ = s.Admit(testEvent(100, true))
	if _, err := s.Admit(testEvent(105, false)); !errors.Is(err, ErrSequenceGap) {
		t.Fatalf("gap: got %v", err)
	}
	if _, err := s.Admit(testEvent(104, true)); !errors.Is(err, ErrStaleEvent) {
		t.Fatalf("snapshot behind observed gap sequence: got %v", err)
	}
	if s.Ready(testEvent(1, false).Key) {
		t.Fatal("stale recovery snapshot must not restore readiness")
	}
	if got, err := s.Admit(testEvent(105, true)); err != nil || got != AcceptedSnapshot {
		t.Fatalf("snapshot at observed sequence: got %v, %v", got, err)
	}
}

func TestRejectsWhitespacePaddedStreamKeys(t *testing.T) {
	s := NewSequencer()
	e := testEvent(1, true)
	e.Key.Symbol = " XYZ"
	if _, err := s.Admit(e); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("padded key: got %v", err)
	}
}
