package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSnapshotAndContiguousDeltas(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta-india", Channel:"ticker", Symbol:"BTCUSD"}
	if err := q.ApplySnapshot(s, 10); err != nil { t.Fatal(err) }
	for _, seq := range []uint64{11,12,13} {
		got := q.Admit(s, seq)
		if !got.Accepted || got.LastSequence != seq { t.Fatalf("sequence %d: %+v", seq, got) }
	}
}

func TestGapFailsClosedUntilSnapshot(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta-india", Channel:"orderbook", Symbol:"ETHUSD"}
	if err := q.ApplySnapshot(s, 4); err != nil { t.Fatal(err) }
	if got := q.Admit(s, 6); !got.ResyncRequired || got.Accepted { t.Fatalf("gap accepted: %+v", got) }
	if got := q.Admit(s, 5); !got.ResyncRequired || got.Accepted { t.Fatalf("stream recovered without snapshot: %+v", got) }
	if err := q.ApplySnapshot(s, 6); err != nil { t.Fatal(err) }
	if got := q.Admit(s, 7); !got.Accepted { t.Fatalf("delta after snapshot rejected: %+v", got) }
}

func TestDuplicateAndOlderSnapshotRejected(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta-india", Channel:"trades", Symbol:"XAUUSD"}
	if err := q.ApplySnapshot(s, 8); err != nil { t.Fatal(err) }
	if got := q.Admit(s, 8); !got.ResyncRequired { t.Fatalf("duplicate accepted: %+v", got) }
	if err := q.ApplySnapshot(s, 7); !errors.Is(err, ErrStaleSequence) { t.Fatalf("expected stale snapshot error, got %v", err) }
	if got := q.Admit(s, 9); !got.Accepted { t.Fatalf("valid stream was damaged: %+v", got) }
}

func TestStreamIsolationAndValidation(t *testing.T) {
	q := NewSequencer()
	a := Stream{Venue:"delta-india", Channel:"ticker", Symbol:"BTCUSD"}
	b := Stream{Venue:"delta-india", Channel:"ticker", Symbol:"ETHUSD"}
	if got := q.Admit(a, 1); !got.ResyncRequired { t.Fatal("delta without snapshot admitted") }
	if err := q.ApplySnapshot(a, 2); err != nil { t.Fatal(err) }
	if err := q.ApplySnapshot(b, 20); err != nil { t.Fatal(err) }
	if got := q.Admit(a, 3); !got.Accepted { t.Fatal(got) }
	if got := q.Admit(b, 21); !got.Accepted { t.Fatal(got) }
	if err := q.ApplySnapshot(Stream{}, 1); !errors.Is(err, ErrInvalidStream) { t.Fatalf("got %v", err) }
	if err := q.ApplySnapshot(a, 0); !errors.Is(err, ErrInvalidSequence) { t.Fatalf("got %v", err) }
}

func TestConcurrentDuplicateDeliveryAdmitsOnce(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta-india", Channel:"ticker", Symbol:"BTCUSD"}
	if err := q.ApplySnapshot(s, 100); err != nil { t.Fatal(err) }
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i:=0; i<64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if q.Admit(s, 101).Accepted { mu.Lock(); accepted++; mu.Unlock() }
		}()
	}
	wg.Wait()
	if accepted != 1 { t.Fatalf("accepted %d duplicate deltas, want 1", accepted) }
	m := q.Metrics()
	if m.Accepted != 1 || m.Rejected != 63 { t.Fatalf("unexpected metrics: %+v", m) }
}

func TestGapMetricsArePerObservedFailure(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta-india", Channel:"ticker", Symbol:"BTCUSD"}
	if err := q.ApplySnapshot(s, 1); err != nil { t.Fatal(err) }
	q.Admit(s, 3)
	m := q.Metrics()
	if m.Gaps != 1 || m.Accepted != 0 || m.Rejected != 1 || m.Streams != 1 { t.Fatalf("unexpected metrics: %+v", m) }
}
