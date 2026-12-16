package delta

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
)

var ErrInvalidSubscription = errors.New("invalid public market-data subscription")

// PublicChannel is a Delta public WebSocket channel identifier. Channel names
// are explicit: unknown names are rejected rather than silently subscribed.
type PublicChannel string

const (
	ChannelTicker     PublicChannel = "v2/ticker"
	ChannelTrades     PublicChannel = "all_trades"
	ChannelL1Orderbook PublicChannel = "l1_orderbook"
)

func (c PublicChannel) valid() bool {
	switch c {
	case ChannelTicker, ChannelTrades, ChannelL1Orderbook:
		return true
	default:
		return false
	}
}

type subscriptionKey struct {
	channel PublicChannel
	symbol  string
}

// PublicSubscriptions is a concurrency-safe desired-subscription registry.
// It does not open sockets or imply that a subscription was accepted by Delta;
// callers must reconcile this desired state with server acknowledgements.
type PublicSubscriptions struct {
	mu sync.RWMutex
	owners map[string]map[subscriptionKey]struct{}
	limit int
}

// NewPublicSubscriptions creates a registry with a strict cap on unique
// channel/symbol pairs. A non-positive limit is rejected.
func NewPublicSubscriptions(maxUnique int) (*PublicSubscriptions, error) {
	if maxUnique < 1 {
		return nil, ErrInvalidSubscription
	}
	return &PublicSubscriptions{owners: make(map[string]map[subscriptionKey]struct{}), limit: maxUnique}, nil
}

func validSubscriptionPart(s string) bool {
	if s == "" || len(s) > 64 || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

// Add assigns a channel/symbol pair to an owner. Repeated additions are
// idempotent. Capacity counts unique pairs, not the number of owners.
func (s *PublicSubscriptions) Add(owner string, channel PublicChannel, symbol string) error {
	if s == nil || !validSubscriptionPart(owner) || !channel.valid() || !validSubscriptionPart(symbol) {
		return ErrInvalidSubscription
	}
	key := subscriptionKey{channel: channel, symbol: symbol}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.owners[owner]; ok {
		if _, exists := s.owners[owner][key]; exists { return nil }
	}
	if !s.containsLocked(key) && s.uniqueLocked() >= s.limit {
		return ErrInvalidSubscription
	}
	if s.owners[owner] == nil { s.owners[owner] = make(map[subscriptionKey]struct{}) }
	s.owners[owner][key] = struct{}{}
	return nil
}

// Remove drops only the named owner's interest. Other owners remain subscribed.
func (s *PublicSubscriptions) Remove(owner string, channel PublicChannel, symbol string) error {
	if s == nil || !validSubscriptionPart(owner) || !channel.valid() || !validSubscriptionPart(symbol) {
		return ErrInvalidSubscription
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entries := s.owners[owner]; entries != nil {
		delete(entries, subscriptionKey{channel: channel, symbol: symbol})
		if len(entries) == 0 { delete(s.owners, owner) }
	}
	return nil
}

func (s *PublicSubscriptions) containsLocked(key subscriptionKey) bool {
	for _, entries := range s.owners { if _, ok := entries[key]; ok { return true } }
	return false
}

func (s *PublicSubscriptions) uniqueLocked() int {
	all := make(map[subscriptionKey]struct{})
	for _, entries := range s.owners { for key := range entries { all[key] = struct{}{} } }
	return len(all)
}

// Snapshot returns sorted unique desired pairs, detached from internal state.
func (s *PublicSubscriptions) Snapshot() []Subscription {
	if s == nil { return nil }
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := make(map[subscriptionKey]struct{})
	for _, entries := range s.owners { for key := range entries { all[key] = struct{}{} } }
	out := make([]Subscription, 0, len(all))
	for key := range all { out = append(out, Subscription{Channel: key.channel, Symbol: key.symbol}) }
	sort.Slice(out, func(i, j int) bool {
		if out[i].Channel != out[j].Channel { return out[i].Channel < out[j].Channel }
		return out[i].Symbol < out[j].Symbol
	})
	return out
}

type Subscription struct {
	Channel PublicChannel `json:"name"`
	Symbol string `json:"symbolsItem"`
}

// MarshalSubscribeMessage produces a deterministic desired-state message.
// It is deliberately not sent by this package; a transport must wait for the
// exchange acknowledgement before marking a stream active.
func MarshalSubscribeMessage(subscriptions []Subscription) ([]byte, error) {
	if len(subscriptions) == 0 { return nil, ErrInvalidSubscription }
	type channel struct {
		Name string `json:"name"`
		Symbols []string `json:"symbols"`
	}
	grouped := make(map[PublicChannel][]string)
	for _, sub := range subscriptions {
		if !sub.Channel.valid() || !validSubscriptionPart(sub.Symbol) { return nil, ErrInvalidSubscription }
		grouped[sub.Channel] = append(grouped[sub.Channel], sub.Symbol)
	}
	channels := make([]channel, 0, len(grouped))
	names := make([]string, 0, len(grouped))
	for name := range grouped { names = append(names, string(name)) }
	sort.Strings(names)
	for _, name := range names {
		symbols := grouped[PublicChannel(name)]
		sort.Strings(symbols)
		unique := symbols[:0]
		for _, symbol := range symbols { if len(unique)==0 || unique[len(unique)-1]!=symbol { unique=append(unique,symbol) } }
		channels = append(channels, channel{Name:name, Symbols:unique})
	}
	return json.Marshal(struct {
		Type string `json:"type"`
		Payload struct { Channels []channel `json:"channels"` } `json:"payload"`
	}{Type:"subscribe", Payload:struct { Channels []channel `json:"channels"` }{Channels:channels}})
}
