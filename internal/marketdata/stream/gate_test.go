package stream

import (
	"errors"
	"sync"
	"testing"
)

func key() Key { return Key{Venue:"delta-india", Channel:"orderbook", Symbol:"PRODUCT-1"} }

func TestSnapshotRequiredAndContiguousDeltas(t *testing.T) {
	g := NewGate(); k := key()
	if !errors.Is(g.ApplyDelta(k, 1), ErrNeedsSnapshot) { t.Fatal("delta admitted before snapshot") }
	if err := g.ApplySnapshot(k, 10); err != nil { t.Fatal(err) }
	if err := g.ApplyDelta(k, 11); err != nil { t.Fatal(err) }
	if !errors.Is(g.ApplyDelta(k, 13), ErrSequenceGap) { t.Fatal("gap was not rejected") }
	if !errors.Is(g.ApplyDelta(k, 12), ErrNeedsSnapshot) { t.Fatal("invalidated stream accepted delta") }
	if err := g.ApplySnapshot(k, 13); err != nil { t.Fatalf("fresh snapshot did not recover: %v", err) }
	if !errors.Is(g.ApplySnapshot(k, 12), ErrDuplicateOrStale) { t.Fatal("stale snapshot rolled state back") }
}

func TestStreamsAreIsolated(t *testing.T) {
	g := NewGate(); a, b := key(), key(); b.Symbol = "PRODUCT-2"
	if err := g.ApplySnapshot(a, 5); err != nil { t.Fatal(err) }
	if !errors.Is(g.ApplyDelta(b, 6), ErrNeedsSnapshot) { t.Fatal("other symbol inherited readiness") }
	if err := g.ApplySnapshot(b, 20); err != nil { t.Fatal(err) }
	if err := g.ApplyDelta(a, 6); err != nil { t.Fatal(err) }
}

func TestInvalidInputsDoNotMutateState(t *testing.T) {
	g := NewGate()
	if !errors.Is(g.ApplySnapshot(Key{}, 1), ErrInvalidKey) { t.Fatal("accepted empty key") }
	k := key()
	if !errors.Is(g.ApplySnapshot(k, 0), ErrInvalidSequence) { t.Fatal("accepted zero snapshot") }
	if _, ok := g.State(k); ok { t.Fatal("invalid input created state") }
}

func TestConcurrentIndependentStreams(t *testing.T) {
	g := NewGate(); const n=32
	var wg sync.WaitGroup
	for i:=0; i<n; i++ { i:=i; wg.Add(1); go func(){ defer wg.Done(); k:=key(); k.Symbol += string(rune('A'+i)); if err:=g.ApplySnapshot(k, 1); err!=nil { t.Error(err); return }; if err:=g.ApplyDelta(k, 2); err!=nil { t.Error(err) } }() }
	wg.Wait()
}
