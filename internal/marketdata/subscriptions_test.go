package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestRegistryDeduplicatesAcrossOwners(t *testing.T) {
	r, _ := NewRegistry(2)
	if changed, err := r.Subscribe("strategy-a", "ticker", "BTCUSD"); err != nil || !changed {
		t.Fatalf("first subscribe = %v, %v", changed, err)
	}
	if changed, err := r.Subscribe("strategy-b", "ticker", "BTCUSD"); err != nil || changed {
		t.Fatalf("shared subscribe = %v, %v", changed, err)
	}
	if len(r.Snapshot()) != 1 {
		t.Fatalf("snapshot = %#v", r.Snapshot())
	}
	if removed, _ := r.Unsubscribe("strategy-a", "ticker", "BTCUSD"); removed {
		t.Fatal("topic removed while another owner still needs it")
	}
	if removed, _ := r.Unsubscribe("strategy-b", "ticker", "BTCUSD"); !removed {
		t.Fatal("final unsubscribe did not release topic")
	}
	if got := r.Snapshot(); len(got) != 0 {
		t.Fatalf("expected empty snapshot, got %#v", got)
	}
}

func TestRegistryIdempotencyAndLimit(t *testing.T) {
	r, _ := NewRegistry(1)
	for i := 0; i < 2; i++ {
		changed, err := r.Subscribe("a", "ticker", "BTCUSD")
		if err != nil || changed != (i == 0) {
			t.Fatalf("subscribe %d = %v, %v", i, changed, err)
		}
	}
	if _, err := r.Subscribe("a", "trades", "ETHUSD"); !errors.Is(err, ErrSubscriptionLimit) {
		t.Fatalf("limit error = %v", err)
	}
	if len(r.Snapshot()) != 1 {
		t.Fatal("failed subscription changed registry")
	}
}

func TestRegistryRejectsMalformedIdentifiers(t *testing.T) {
	r, _ := NewRegistry(4)
	for _, symbol := range []string{"", " BTCUSD", "BTC,ETH", "BTC\nUSD", string(make([]byte, 129))} {
		if _, err := r.Subscribe("owner", "ticker", symbol); !errors.Is(err, ErrInvalidSubscription) {
			t.Errorf("symbol %q: expected validation error, got %v", symbol, err)
		}
	}
}

func TestRegistryConcurrentOwners(t *testing.T) {
	r, _ := NewRegistry(1)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			owner := string(rune('A' + i))
			if _, err := r.Subscribe(owner, "ticker", "BTCUSD"); err != nil {
				t.Errorf("subscribe: %v", err)
			}
			r.Snapshot()
			if _, err := r.Unsubscribe(owner, "ticker", "BTCUSD"); err != nil {
				t.Errorf("unsubscribe: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if got := r.Snapshot(); len(got) != 0 {
		t.Fatalf("leaked subscriptions: %#v", got)
	}
}

func TestRegistryRequiresPositiveLimit(t *testing.T) {
	if _, err := NewRegistry(0); !errors.Is(err, ErrSubscriptionLimit) {
		t.Fatalf("got %v", err)
	}
}
