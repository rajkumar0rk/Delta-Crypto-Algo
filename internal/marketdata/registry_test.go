package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestAcquireSharesStreamUntilLastLeaseReleased(t *testing.T) {
	r := NewRegistry()
	key := Key{Venue: "delta-india", Channel: "ticker", Symbol: "XRPUSD"}
	releaseA, err := r.Acquire(key, "strategy-a")
	if err != nil { t.Fatal(err) }
	releaseB, err := r.Acquire(key, "strategy-b")
	if err != nil { t.Fatal(err) }

	if got := r.LeaseCount(key); got != 2 { t.Fatalf("leases = %d, want 2", got) }
	if got := r.Snapshot(); len(got) != 1 || got[0].Owners != 2 {
		t.Fatalf("unexpected snapshot: %#v", got)
	}
	releaseA()
	releaseA() // release is idempotent
	if got := r.LeaseCount(key); got != 1 { t.Fatalf("leases after first release = %d", got) }
	if got := len(r.Snapshot()); got != 1 { t.Fatalf("stream disappeared while still leased") }
	releaseB()
	if got := len(r.Snapshot()); got != 0 { t.Fatalf("stream remains after last release: %#v", r.Snapshot()) }
}

func TestSameOwnerCanHoldIndependentLeases(t *testing.T) {
	r := NewRegistry()
	key := Key{Venue: "delta-india", Channel: "trades", Symbol: "ABC"}
	a, _ := r.Acquire(key, "worker")
	b, _ := r.Acquire(key, "worker")
	if got := r.Snapshot()[0].Owners; got != 1 { t.Fatalf("owners = %d, want one", got) }
	a()
	if got := r.LeaseCount(key); got != 1 { t.Fatalf("leases = %d, want one", got) }
	b()
	if got := len(r.Snapshot()); got != 0 { t.Fatalf("expected empty registry") }
}

func TestAcquireRejectsIncompleteIdentity(t *testing.T) {
	r := NewRegistry()
	for _, tc := range []struct{ key Key; owner string }{
		{Key{}, "owner"},
		{Key{Venue:"delta", Channel:"ticker"}, "owner"},
		{Key{Venue:"delta", Channel:"ticker", Symbol:"BTCUSD"}, " "},
	} {
		if _, err := r.Acquire(tc.key, tc.owner); !errors.Is(err, ErrInvalidSubscription) {
			t.Fatalf("Acquire(%+v, %q) error = %v", tc.key, tc.owner, err)
		}
	}
}

func TestConcurrentAcquireAndRelease(t *testing.T) {
	r := NewRegistry()
	key := Key{Venue:"delta-india", Channel:"orderbook", Symbol:"XYZ"}
	const workers = 64
	releases := make([]func(), workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			release, err := r.Acquire(key, "consumer")
			if err != nil { t.Errorf("Acquire: %v", err); return }
			releases[i] = release
		}(i)
	}
	wg.Wait()
	if got := r.LeaseCount(key); got != workers { t.Fatalf("leases = %d, want %d", got, workers) }
	for _, release := range releases { release() }
	if got := r.LeaseCount(key); got != 0 { t.Fatalf("leases after release = %d", got) }
}
