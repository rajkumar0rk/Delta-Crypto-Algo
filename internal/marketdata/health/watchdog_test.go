package health

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestWatchdogTracksIndependentStreamFreshness(t *testing.T) {
	w := New()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for _, stream := range []string{"venue/trades:ABC", "venue/book:ABC"} {
		if err := w.Connect(stream); err != nil { t.Fatal(err) }
	}
	if err := w.Heartbeat("venue/trades:ABC", now); err != nil { t.Fatal(err) }

	trades, err := w.Snapshot("venue/trades:ABC", now.Add(time.Second), 2*time.Second)
	if err != nil || trades.State != Healthy { t.Fatalf("trades: %+v %v", trades, err) }
	book, err := w.Snapshot("venue/book:ABC", now.Add(time.Second), 2*time.Second)
	if err != nil || book.State != Stale { t.Fatalf("book without heartbeat must be stale: %+v %v", book, err) }

	book, err = w.Snapshot("venue/book:ABC", now.Add(2*time.Second), 2*time.Second)
	if err != nil || book.State != Stale { t.Fatalf("missing heartbeat changed state: %+v %v", book, err) }
	if err := w.Heartbeat("venue/book:ABC", now.Add(time.Second)); err != nil { t.Fatal(err) }
	book, err = w.Snapshot("venue/book:ABC", now.Add(3*time.Second), 2*time.Second)
	if err != nil || book.State != Healthy { t.Fatalf("book heartbeat: %+v %v", book, err) }
}

func TestWatchdogStaleBoundaryAndDisconnect(t *testing.T) {
	w := New()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if err := w.Connect("ticker:X"); err != nil { t.Fatal(err) }
	if err := w.Heartbeat("ticker:X", now); err != nil { t.Fatal(err) }

	atBoundary, err := w.Snapshot("ticker:X", now.Add(5*time.Second), 5*time.Second)
	if err != nil || atBoundary.State != Healthy { t.Fatalf("boundary: %+v %v", atBoundary, err) }
	afterBoundary, err := w.Snapshot("ticker:X", now.Add(5*time.Second+time.Nanosecond), 5*time.Second)
	if err != nil || afterBoundary.State != Stale { t.Fatalf("stale boundary: %+v %v", afterBoundary, err) }

	if err := w.Disconnect("ticker:X"); err != nil { t.Fatal(err) }
	disconnected, err := w.Snapshot("ticker:X", now.Add(time.Hour), time.Second)
	if err != nil || disconnected.State != Disconnected { t.Fatalf("disconnect: %+v %v", disconnected, err) }
}

func TestWatchdogRejectsInvalidAndOutOfOrderInput(t *testing.T) {
	w := New()
	now := time.Now().UTC()
	if err := w.Connect(""); !errors.Is(err, ErrInvalidStream) { t.Fatalf("empty stream: %v", err) }
	if _, err := w.Snapshot("missing", now, time.Second); !errors.Is(err, ErrUnknownStream) { t.Fatalf("unknown: %v", err) }
	if _, err := w.Snapshot("missing", now, 0); !errors.Is(err, ErrInvalidAge) { t.Fatalf("age: %v", err) }
	if err := w.Connect("trades:X"); err != nil { t.Fatal(err) }
	if err := w.Heartbeat("trades:X", time.Time{}); !errors.Is(err, ErrInvalidTime) { t.Fatalf("zero heartbeat: %v", err) }
	if err := w.Heartbeat("trades:X", now); err != nil { t.Fatal(err) }
	if err := w.Heartbeat("trades:X", now.Add(-time.Nanosecond)); !errors.Is(err, ErrStaleHeartbeat) { t.Fatalf("out of order: %v", err) }
}

func TestWatchdogSnapshotsAreSortedAndDetached(t *testing.T) {
	w := New()
	now := time.Now().UTC()
	for _, stream := range []string{"z/book", "a/trades"} {
		if err := w.Connect(stream); err != nil { t.Fatal(err) }
	}
	got, err := w.Snapshots(now, time.Second)
	if err != nil { t.Fatal(err) }
	if len(got) != 2 || got[0].Stream != "a/trades" || got[1].Stream != "z/book" {
		t.Fatalf("unexpected deterministic order: %+v", got)
	}
	got[0].State = Healthy
	again, err := w.Snapshot("a/trades", now, time.Second)
	if err != nil || again.State != Stale { t.Fatalf("snapshot mutated watchdog: %+v %v", again, err) }
}

func TestWatchdogConcurrentHeartbeatAndSnapshot(t *testing.T) {
	w := New()
	now := time.Now().UTC()
	if err := w.Connect("trades:X"); err != nil { t.Fatal(err) }
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if err := w.Heartbeat("trades:X", now.Add(time.Duration(j)*time.Nanosecond)); err != nil { t.Error(err); return }
				if _, err := w.Snapshot("trades:X", now.Add(time.Second), 2*time.Second); err != nil { t.Error(err); return }
			}
		}()
	}
	wg.Wait()
}
