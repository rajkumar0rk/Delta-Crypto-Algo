package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestAcquireSharesStreamUntilLastOwnerReleases(t *testing.T) {
	r := NewSubscriptionRegistry()
	s := Subscription{Venue:"delta-india", Channel:"ticker", Symbol:"ABC"}
	releaseA, err := r.Acquire("strategy-a", s); if err != nil { t.Fatal(err) }
	releaseB, err := r.Acquire("strategy-b", s); if err != nil { t.Fatal(err) }
	releaseA()
	if got := r.Snapshot(); len(got) != 1 { t.Fatalf("stream removed while second owner remains: %#v", got) }
	releaseA() // idempotent; must not decrement strategy-b's reference.
	if got := r.Snapshot(); len(got) != 1 { t.Fatalf("repeated release changed references: %#v", got) }
	releaseB()
	if got := r.Snapshot(); len(got) != 0 { t.Fatalf("stream still active after final release: %#v", got) }
}

func TestAcquireIsIdempotentPerOwner(t *testing.T) {
	r := NewSubscriptionRegistry()
	s := Subscription{Venue:"delta-india", Channel:"trades", Symbol:"XYZ"}
	one, err := r.Acquire("worker", s); if err != nil { t.Fatal(err) }
	two, err := r.Acquire("worker", s); if err != nil { t.Fatal(err) }
	one()
	if got := r.Snapshot(); len(got) != 0 { t.Fatalf("duplicate owner acquisition leaked a reference: %#v", got) }
	two()
}

func TestInvalidSubscriptionRejected(t *testing.T) {
	r := NewSubscriptionRegistry()
	_, err := r.Acquire("worker", Subscription{Venue:"delta-india", Channel:"ticker", Symbol:" "})
	if !errors.Is(err, ErrInvalidSubscription) { t.Fatalf("expected validation error, got %v", err) }
	_, err = r.Acquire(" worker", Subscription{Venue:"delta-india", Channel:"ticker", Symbol:"ABC"})
	if !errors.Is(err, ErrInvalidSubscription) { t.Fatalf("expected owner validation error, got %v", err) }
}

func TestOwnerViewsAreIsolatedAndSorted(t *testing.T) {
	r := NewSubscriptionRegistry()
	a := Subscription{Venue:"delta", Channel:"ticker", Symbol:"B"}
	b := Subscription{Venue:"delta", Channel:"ticker", Symbol:"A"}
	_, _ = r.Acquire("owner", a); _, _ = r.Acquire("owner", b)
	view := r.OwnerStreams("owner")
	if len(view) != 2 || view[0].Symbol != "A" { t.Fatalf("unexpected stable ordering: %#v", view) }
	view[0].Symbol = "MUTATED"
	if got := r.OwnerStreams("owner"); got[0].Symbol != "A" { t.Fatalf("caller mutated registry: %#v", got) }
}

func TestConcurrentAcquireRelease(t *testing.T) {
	r := NewSubscriptionRegistry()
	s := Subscription{Venue:"delta", Channel:"book", Symbol:"ABC"}
	var wg sync.WaitGroup
	for i:=0; i<64; i++ { wg.Add(1); go func(i int) { defer wg.Done(); release, err := r.Acquire(string(rune('A'+i)), s); if err != nil { t.Error(err); return }; release() }(i) }
	wg.Wait()
	if got := r.Snapshot(); len(got) != 0 { t.Fatalf("leaked subscriptions after concurrent release: %#v", got) }
}
