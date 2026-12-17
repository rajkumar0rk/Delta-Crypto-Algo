package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestDeltaRequiresSnapshotAndContiguousSequence(t *testing.T) {
	g := NewSequencer()
	stream := Stream{Venue:"delta", Channel:"ticker", Symbol:"BTCUSD"}
	if _, err := g.Delta(stream, 1); !errors.Is(err, ErrSnapshotRequired) { t.Fatalf("before snapshot: %v", err) }
	if got, err := g.Snapshot(stream, 40); err != nil || got != SnapshotAccepted { t.Fatalf("snapshot = %v, %v", got, err) }
	if got, err := g.Delta(stream, 41); err != nil || got != DeltaAccepted { t.Fatalf("next delta = %v, %v", got, err) }
	if _, err := g.Delta(stream, 41); !errors.Is(err, ErrDuplicateOrStale) { t.Fatalf("duplicate: %v", err) }
	if _, err := g.Delta(stream, 43); !errors.Is(err, ErrSequenceGap) { t.Fatalf("gap: %v", err) }
	if g.Ready(stream) { t.Fatal("gap must invalidate stream") }
	if _, err := g.Delta(stream, 44); !errors.Is(err, ErrSnapshotRequired) { t.Fatalf("after gap: %v", err) }
	if _, err := g.Snapshot(stream, 43); err != nil || !g.Ready(stream) { t.Fatalf("recovery snapshot: %v", err) }
}

func TestStreamsAreIndependent(t *testing.T) {
	g := NewSequencer()
	a := Stream{Venue:"delta", Channel:"ticker", Symbol:"BTCUSD"}
	b := Stream{Venue:"delta", Channel:"ticker", Symbol:"ETHUSD"}
	_, _ = g.Snapshot(a, 1)
	_, _ = g.Snapshot(b, 9)
	if _, err := g.Delta(a, 3); !errors.Is(err, ErrSequenceGap) { t.Fatalf("a gap: %v", err) }
	if !g.Ready(b) { t.Fatal("BTC gap invalidated ETH stream") }
	if _, err := g.Delta(b, 10); err != nil { t.Fatalf("ETH next delta: %v", err) }
}

func TestInvalidIdentityAndSequenceDoNotMutateState(t *testing.T) {
	g := NewSequencer()
	stream := Stream{Venue:"delta", Channel:"book", Symbol:"BTCUSD"}
	if _, err := g.Snapshot(Stream{}, 1); !errors.Is(err, ErrInvalidStream) { t.Fatalf("identity: %v", err) }
	if _, err := g.Snapshot(stream, -1); !errors.Is(err, ErrInvalidSequence) { t.Fatalf("sequence: %v", err) }
	if g.Ready(stream) { t.Fatal("invalid snapshot made stream ready") }
}

func TestConcurrentDuplicateDeliveryHasSingleAdmission(t *testing.T) {
	g := NewSequencer()
	stream := Stream{Venue:"delta", Channel:"trades", Symbol:"BTCUSD"}
	_, _ = g.Snapshot(stream, 100)
	const n = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i:=0; i<n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := g.Delta(stream, 101)
			if err == nil && got == DeltaAccepted { mu.Lock(); accepted++; mu.Unlock() }
		}()
	}
	wg.Wait()
	if accepted != 1 { t.Fatalf("accepted %d copies; want exactly one", accepted) }
}
