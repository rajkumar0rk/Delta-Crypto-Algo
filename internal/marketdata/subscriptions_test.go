package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSubscriptionReplaceNormalizesDeduplicatesAndSorts(t *testing.T) {
	r, err := NewSubscriptionRegistry(4)
	if err != nil { t.Fatal(err) }
	got, err := r.Replace([]Subscription{
		{Channel:"v2/trade", Symbol:" eth-usd "},
		{Channel:"v2/ticker", Symbol:"btc-usd"},
		{Channel:"v2/trade", Symbol:"ETH-USD"},
	})
	if err != nil { t.Fatal(err) }
	if got.Revision != 1 || len(got.Items) != 2 { t.Fatalf("unexpected snapshot: %+v", got) }
	if got.Items[0] != (Subscription{Channel:"v2/ticker", Symbol:"BTC-USD"}) ||
		got.Items[1] != (Subscription{Channel:"v2/trade", Symbol:"ETH-USD"}) {
		t.Fatalf("not normalized and deterministic: %+v", got.Items)
	}
}

func TestSubscriptionReplaceInvalidOrOverflowIsAtomic(t *testing.T) {
	r, _ := NewSubscriptionRegistry(1)
	before, err := r.Replace([]Subscription{{Channel:"v2/ticker", Symbol:"BTCUSD"}})
	if err != nil { t.Fatal(err) }
	for _, tc := range []struct{name string; input []Subscription; want error}{
		{"unknown channel", []Subscription{{Channel:"private/orders", Symbol:"BTCUSD"}}, ErrInvalidSubscription},
		{"invalid symbol", []Subscription{{Channel:"v2/trade", Symbol:"BTC/USD"}}, ErrInvalidSubscription},
		{"over capacity", []Subscription{{Channel:"v2/trade", Symbol:"BTCUSD"},{Channel:"v2/trade", Symbol:"ETHUSD"}}, ErrSubscriptionLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := r.Replace(tc.input); !errors.Is(err, tc.want) { t.Fatalf("got %v want %v", err, tc.want) }
			after := r.Snapshot()
			if after.Revision != before.Revision || len(after.Items)!=1 || after.Items[0]!=before.Items[0] {
				t.Fatalf("failed replacement mutated published state: %+v", after)
			}
		})
	}
}

func TestSubscriptionNoopAndDetachedSnapshot(t *testing.T) {
	r, _ := NewSubscriptionRegistry(3)
	first, err := r.Replace([]Subscription{{Channel:"v2/ticker", Symbol:"xbtusd"}})
	if err != nil { t.Fatal(err) }
	second, err := r.Replace([]Subscription{{Channel:"v2/ticker", Symbol:"XBTUSD"}})
	if err != nil { t.Fatal(err) }
	if second.Revision != first.Revision { t.Fatalf("no-op advanced revision: %d -> %d", first.Revision, second.Revision) }
	second.Items[0].Symbol = "MUTATED"
	if r.Snapshot().Items[0].Symbol != "XBTUSD" { t.Fatal("snapshot aliases registry storage") }
}

func TestSubscriptionRevisionOverflowFailsClosed(t *testing.T) {
	r, _ := NewSubscriptionRegistry(2)
	r.revision = ^uint64(0)
	if _, err := r.Replace([]Subscription{{Channel:"v2/trade", Symbol:"BTCUSD"}}); err == nil { t.Fatal("revision overflow accepted") }
	if len(r.Snapshot().Items)!=0 { t.Fatal("overflow changed published set") }
}

func TestSubscriptionConcurrentReplaceAndSnapshot(t *testing.T) {
	r, _ := NewSubscriptionRegistry(32)
	var wg sync.WaitGroup
	for i:=0;i<6;i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j:=0;j<100;j++ {
				_, _ = r.Replace([]Subscription{{Channel:"v2/ticker", Symbol:"BTCUSD"},{Channel:"v2/trade", Symbol:"ETHUSD"}})
				s:=r.Snapshot()
				if len(s.Items)>32 { t.Errorf("snapshot exceeds limit: %d",len(s.Items)); return }
			}
		}(i)
	}
	wg.Wait()
}
