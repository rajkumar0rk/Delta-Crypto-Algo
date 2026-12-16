// Package marketdata contains transport-independent primitives for the public
// market-data gateway. It deliberately does not open sockets or place orders.
package marketdata

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidSubscription = errors.New("invalid market-data subscription")
	ErrSubscriptionLimit   = errors.New("market-data subscription limit reached")
)

type Subscription struct {
	Channel string `json:"channel"`
	Symbol  string `json:"symbol"`
}

type subscriptionKey struct {
	channel string
	symbol  string
}

// Registry tracks desired subscriptions independently of a WebSocket session.
// Multiple consumers may request the same topic; it is emitted once until the
// final consumer releases it.
type Registry struct {
	mu      sync.RWMutex
	limit   int
	owners  map[string]map[subscriptionKey]struct{}
	counts  map[subscriptionKey]uint32
}

func NewRegistry(limit int) (*Registry, error) {
	if limit < 1 {
		return nil, ErrSubscriptionLimit
	}
	return &Registry{limit: limit, owners: make(map[string]map[subscriptionKey]struct{}), counts: make(map[subscriptionKey]uint32)}, nil
}

func validPart(s string) bool {
	if s == "" || strings.TrimSpace(s) != s || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if r < 0x21 || r > 0x7e || r == ',' || r == '"' || r == '\\\\' {
			return false
		}
	}
	return true
}

func (r *Registry) Subscribe(owner, channel, symbol string) (bool, error) {
	if r == nil || !validPart(owner) || !validPart(channel) || !validPart(symbol) {
		return false, ErrInvalidSubscription
	}
	key := subscriptionKey{channel: channel, symbol: symbol}
	r.mu.Lock()
	defer r.mu.Unlock()
	set := r.owners[owner]
	if set != nil {
		if _, exists := set[key]; exists {
			return false, nil
		}
	}
	if _, exists := r.counts[key]; !exists && len(r.counts) >= r.limit {
		return false, ErrSubscriptionLimit
	}
	if set == nil {
		set = make(map[subscriptionKey]struct{})
		r.owners[owner] = set
	}
	set[key] = struct{}{}
	r.counts[key]++
	return r.counts[key] == 1, nil
}

// Unsubscribe reports true only when the topic is no longer needed by any owner.
func (r *Registry) Unsubscribe(owner, channel, symbol string) (bool, error) {
	if r == nil || !validPart(owner) || !validPart(channel) || !validPart(symbol) {
		return false, ErrInvalidSubscription
	}
	key := subscriptionKey{channel: channel, symbol: symbol}
	r.mu.Lock()
	defer r.mu.Unlock()
	set := r.owners[owner]
	if _, exists := set[key]; !exists {
		return false, nil
	}
	delete(set, key)
	if len(set) == 0 {
		delete(r.owners, owner)
	}
	if r.counts[key] > 1 {
		r.counts[key]--
		return false, nil
	}
	delete(r.counts, key)
	return true, nil
}

func (r *Registry) Snapshot() []Subscription {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	out := make([]Subscription, 0, len(r.counts))
	for key := range r.counts {
		out = append(out, Subscription{Channel: key.channel, Symbol: key.symbol})
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Channel == out[j].Channel {
			return out[i].Symbol < out[j].Symbol
		}
		return out[i].Channel < out[j].Channel
	})
	return out
}
