package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestReplaceSortsDeduplicatesAndPreservesRevisionForNoop(t *testing.T) {
	var registry SubscriptionRegistry
	first, err := registry.Replace([]Subscription{
		{Symbol: "ETHUSD", Channel: "trades"},
		{Symbol: "BTCUSD", Channel: "ticker"},
		{Symbol: "ETHUSD", Channel: "trades"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Revision != 1 || len(first.Items) != 2 {
		t.Fatalf("unexpected first snapshot: %#v", first)
	}
	if first.Items[0] != (Subscription{Symbol: "BTCUSD", Channel: "ticker"}) {
		t.Fatalf("snapshot is not deterministically sorted: %#v", first.Items)
	}
	second, err := registry.Replace([]Subscription{
		{Symbol: "BTCUSD", Channel: "ticker"},
		{Symbol: "ETHUSD", Channel: "trades"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Revision != first.Revision {
		t.Fatalf("no-op replacement advanced revision: %d -> %d", first.Revision, second.Revision)
	}
}

func TestInvalidReplacementLeavesPublishedSetUntouched(t *testing.T) {
	var registry SubscriptionRegistry
	before, err := registry.Replace([]Subscription{{Symbol: "BTCUSD", Channel: "ticker"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = registry.Replace([]Subscription{
		{Symbol: "ETHUSD", Channel: "trades"},
		{Symbol: "BAD SYMBOL", Channel: "ticker"},
	})
	if !errors.Is(err, ErrInvalidSubscription) {
		t.Fatalf("expected invalid subscription, got %v", err)
	}
	after := registry.Snapshot()
	if after.Revision != before.Revision || len(after.Items) != 1 || after.Items[0] != before.Items[0] {
		t.Fatalf("invalid replacement changed active set: %#v", after)
	}
}

func TestUnsupportedChannelAndOversizedSetFailClosed(t *testing.T) {
	var registry SubscriptionRegistry
	if _, err := registry.Replace([]Subscription{{Symbol: "BTCUSD", Channel: "private_orders"}}); !errors.Is(err, ErrInvalidSubscription) {
		t.Fatalf("expected unsupported channel rejection, got %v", err)
	}
	tooMany := make([]Subscription, MaxSubscriptions+1)
	for i := range tooMany {
		tooMany[i] = Subscription{Symbol: "BTCUSD", Channel: "ticker"}
	}
	if _, err := registry.Replace(tooMany); !errors.Is(err, ErrSubscriptionLimit) {
		t.Fatalf("expected capacity rejection, got %v", err)
	}
	if got := registry.Snapshot(); got.Revision != 0 || len(got.Items) != 0 {
		t.Fatalf("failed request published state: %#v", got)
	}
}

func TestSnapshotDoesNotExposeInternalStorage(t *testing.T) {
	var registry SubscriptionRegistry
	if _, err := registry.Replace([]Subscription{{Symbol: "BTCUSD", Channel: "ticker"}}); err != nil {
		t.Fatal(err)
	}
	snapshot := registry.Snapshot()
	snapshot.Items[0].Symbol = "MUTATED"
	if got := registry.Snapshot(); got.Items[0].Symbol != "BTCUSD" {
		t.Fatalf("caller mutated registry state: %#v", got)
	}
}

func TestConcurrentReplacementAndSnapshots(t *testing.T) {
	var registry SubscriptionRegistry
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if worker%2 == 0 {
					_, _ = registry.Replace([]Subscription{
						{Symbol: "BTCUSD", Channel: "ticker"},
						{Symbol: "ETHUSD", Channel: "trades"},
					})
				} else {
					s := registry.Snapshot()
					for _, item := range s.Items {
						if item.Symbol == "" || item.Channel == "" {
							t.Errorf("observed partial subscription: %#v", item)
							return
						}
					}
				}
			}
		}(worker)
	}
	wg.Wait()
}
