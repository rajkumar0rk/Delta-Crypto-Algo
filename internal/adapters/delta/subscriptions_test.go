package delta

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func TestPublicSubscriptionsDeduplicateAcrossOwners(t *testing.T) {
	s, err := NewPublicSubscriptions(1)
	if err != nil { t.Fatal(err) }
	if err := s.Add("strategy-a", ChannelTicker, "BTCUSD"); err != nil { t.Fatal(err) }
	if err := s.Add("strategy-b", ChannelTicker, "BTCUSD"); err != nil { t.Fatal(err) }
	if got := s.Snapshot(); len(got) != 1 { t.Fatalf("want one unique subscription, got %#v", got) }
	if err := s.Remove("strategy-a", ChannelTicker, "BTCUSD"); err != nil { t.Fatal(err) }
	if got := s.Snapshot(); len(got) != 1 { t.Fatalf("removing one owner removed shared interest: %#v", got) }
	if err := s.Remove("strategy-b", ChannelTicker, "BTCUSD"); err != nil { t.Fatal(err) }
	if got := s.Snapshot(); len(got) != 0 { t.Fatalf("subscription still present: %#v", got) }
}

func TestPublicSubscriptionsCapacityAndValidation(t *testing.T) {
	if _, err := NewPublicSubscriptions(0); !errors.Is(err, ErrInvalidSubscription) { t.Fatalf("zero capacity: %v", err) }
	s, _ := NewPublicSubscriptions(1)
	if err := s.Add("owner", ChannelTicker, "BTCUSD"); err != nil { t.Fatal(err) }
	for _, tc := range []struct{ owner string; channel PublicChannel; symbol string }{
		{"owner", "unknown", "ETHUSD"},
		{"", ChannelTicker, "ETHUSD"},
		{"owner", ChannelTicker, "bad symbol"},
		{"owner", ChannelTicker, "ETHUSD"},
	} {
		if err := s.Add(tc.owner, tc.channel, tc.symbol); !errors.Is(err, ErrInvalidSubscription) { t.Fatalf("accepted invalid/capacity overflow %#v: %v", tc, err) }
	}
}

func TestMarshalSubscribeMessageDeterministicAndGrouped(t *testing.T) {
	input := []Subscription{{Channel:ChannelTicker, Symbol:"ETHUSD"}, {Channel:ChannelTicker, Symbol:"BTCUSD"}, {Channel:ChannelTicker, Symbol:"BTCUSD"}, {Channel:ChannelTrades, Symbol:"BTCUSD"}}
	got, err := MarshalSubscribeMessage(input)
	if err != nil { t.Fatal(err) }
	var decoded struct {
		Type string `json:"type"`
		Payload struct { Channels []struct { Name string `json:"name"`; Symbols []string `json:"symbols"` } `json:"channels"` } `json:"payload"`
	}
	if err := json.Unmarshal(got, &decoded); err != nil { t.Fatal(err) }
	if decoded.Type != "subscribe" || len(decoded.Payload.Channels) != 2 { t.Fatalf("unexpected message: %s", got) }
	if decoded.Payload.Channels[0].Name != string(ChannelTrades) || decoded.Payload.Channels[1].Symbols[0] != "BTCUSD" || decoded.Payload.Channels[1].Symbols[1] != "ETHUSD" { t.Fatalf("not sorted/grouped: %s", got) }
	again, _ := MarshalSubscribeMessage(input)
	if string(got) != string(again) { t.Fatalf("message is not deterministic: %s != %s", got, again) }
}

func TestPublicSubscriptionsConcurrentAddRemove(t *testing.T) {
	s, _ := NewPublicSubscriptions(20)
	var wg sync.WaitGroup
	for i:=0; i<20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			owner := "owner" + string(rune('A'+i))
			if err := s.Add(owner, ChannelL1Orderbook, "BTCUSD"); err != nil { t.Error(err); return }
			_ = s.Snapshot()
			if err := s.Remove(owner, ChannelL1Orderbook, "BTCUSD"); err != nil { t.Error(err) }
		}(i)
	}
	wg.Wait()
	if got:=s.Snapshot(); len(got)!=0 { t.Fatalf("leaked subscriptions: %#v", got) }
}

func TestMarshalSubscribeMessageRejectsEmptyOrInvalid(t *testing.T) {
	for _, input := range [][]Subscription{nil, {{Channel:"unknown", Symbol:"BTCUSD"}}, {{Channel:ChannelTicker, Symbol:""}}} {
		if _, err := MarshalSubscribeMessage(input); !errors.Is(err, ErrInvalidSubscription) { t.Fatalf("accepted %#v: %v", input, err) }
	}
}
