package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSnapshotThenContiguousDeltas(t *testing.T) {
	q := NewSequencer()
	stream := Stream{Venue:"delta", Channel:"ticker", Symbol:"X"}
	if err := q.Delta(stream, 11); !errors.Is(err, ErrNeedsSnapshot) { t.Fatalf("delta before snapshot: %v", err) }
	if err := q.Snapshot(stream, 10); err != nil { t.Fatal(err) }
	if err := q.Delta(stream, 11); err != nil { t.Fatal(err) }
	if got, ok := q.Last(stream); !ok || got != 11 { t.Fatalf("Last() = %d, %v", got, ok) }
}

func TestDuplicateDoesNotAdvance(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta", Channel:"trades", Symbol:"ABC"}
	if err := q.Snapshot(s, 7); err != nil { t.Fatal(err) }
	if err := q.Delta(s, 7); !errors.Is(err, ErrDuplicate) { t.Fatalf("got %v", err) }
	if got, ok := q.Last(s); !ok || got != 7 { t.Fatalf("Last() = %d, %v", got, ok) }
}

func TestGapRequiresSnapshotAtHighWatermark(t *testing.T) {
	q := NewSequencer()
	s := Stream{Venue:"delta", Channel:"book", Symbol:"ABC"}
	if err := q.Snapshot(s, 100); err != nil { t.Fatal(err) }
	if err := q.Delta(s, 102); !errors.Is(err, ErrGap) { t.Fatalf("got %v", err) }
	if q.Synchronized(s) { t.Fatal("gap left stream synchronized") }
	if err := q.Snapshot(s, 101); !errors.Is(err, ErrSnapshotTooOld) { t.Fatalf("stale recovery: %v", err) }
	if err := q.Delta(s, 103); !errors.Is(err, ErrNeedsSnapshot) { t.Fatalf("delta during resync: %v", err) }
	if err := q.Snapshot(s, 102); err != nil { t.Fatal(err) }
	if err := q.Delta(s, 103); err != nil { t.Fatal(err) }
}

func TestStreamsAreIndependent(t *testing.T) {
	q := NewSequencer()
	a := Stream{Venue:"delta", Channel:"book", Symbol:"A"}
	b := Stream{Venue:"delta", Channel:"book", Symbol:"B"}
	if err := q.Snapshot(a, 1); err != nil { t.Fatal(err) }
	if err := q.Snapshot(b, 20); err != nil { t.Fatal(err) }
	if err := q.Delta(a, 3); !errors.Is(err, ErrGap) { t.Fatalf("got %v", err) }
	if !q.Synchronized(b) { t.Fatal("unrelated stream was invalidated") }
}

func TestInvalidIdentityAndSequence(t *testing.T) {
	q := NewSequencer()
	if err := q.Snapshot(Stream{Venue:"delta"}, 1); !errors.Is(err, ErrInvalidStream) { t.Fatalf("got %v", err) }
	s := Stream{Venue:"delta", Channel:"ticker", Symbol:"A"}
	if err := q.Snapshot(s, 0); !errors.Is(err, ErrInvalidSequence) { t.Fatalf("got %v", err) }
	if q.Synchronized(s) { t.Fatal("invalid snapshot initialized stream") }
}

func TestConcurrentStreamsAndReads(t *testing.T) {
	q := NewSequencer()
	const workers = 32
	var wg sync.WaitGroup
	for i:=0; i<workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := Stream{Venue:"delta", Channel:"ticker", Symbol:string(rune('A'+i))}
			if err:=q.Snapshot(s, 1); err != nil { t.Errorf("snapshot: %v", err); return }
			for n:=uint64(2); n<100; n++ {
				if err:=q.Delta(s,n); err != nil { t.Errorf("delta: %v", err); return }
				q.Synchronized(s)
				q.Last(s)
			}
		}(i)
	}
	wg.Wait()
}
