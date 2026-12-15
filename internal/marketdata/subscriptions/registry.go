// Package subscriptions provides a bounded, deterministic registry for public
// market-data subscriptions. It does not open sockets or authorize private feeds.
package subscriptions

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidLimit = errors.New("subscription limit must be positive")
	ErrInvalidChannel = errors.New("unsupported public channel")
	ErrInvalidSymbol = errors.New("invalid product symbol")
	ErrCapacity = errors.New("subscription capacity exceeded")
)

type Channel string

const (
	Ticker Channel = "ticker"
	Trades Channel = "trades"
	OrderBook Channel = "orderbook"
)

type Subscription struct {
	Channel Channel `json:"channel"`
	Symbol string `json:"symbol"`
}

type Registry struct {
	mu sync.RWMutex
	limit int
	items map[string]Subscription
}

func New(limit int) (*Registry, error) {
	if limit <= 0 { return nil, ErrInvalidLimit }
	return &Registry{limit: limit, items: make(map[string]Subscription)}, nil
}

func normalize(s Subscription) (Subscription, error) {
	switch s.Channel {
	case Ticker, Trades, OrderBook:
	default:
		return Subscription{}, fmt.Errorf("%w: %q", ErrInvalidChannel, s.Channel)
	}
	s.Symbol = strings.ToUpper(strings.TrimSpace(s.Symbol))
	if len(s.Symbol) == 0 || len(s.Symbol) > 32 {
		return Subscription{}, ErrInvalidSymbol
	}
	for _, r := range s.Symbol {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return Subscription{}, ErrInvalidSymbol
		}
	}
	return s, nil
}

func key(s Subscription) string { return string(s.Channel) + "/" + s.Symbol }

// Replace validates and canonicalizes the complete desired set before
// publishing it. Invalid input or over-capacity requests leave prior state intact.
func (r *Registry) Replace(desired []Subscription) error {
	next := make(map[string]Subscription, len(desired))
	for _, raw := range desired {
		s, err := normalize(raw)
		if err != nil { return err }
		next[key(s)] = s // duplicates are idempotent
	}
	if len(next) > r.limit { return ErrCapacity }
	r.mu.Lock()
	r.items = next
	r.mu.Unlock()
	return nil
}

func (r *Registry) Add(raw Subscription) error {
	s, err := normalize(raw)
	if err != nil { return err }
	k := key(s)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.items[k]; exists { return nil }
	if len(r.items) >= r.limit { return ErrCapacity }
	r.items[k] = s
	return nil
}

func (r *Registry) Remove(raw Subscription) error {
	s, err := normalize(raw)
	if err != nil { return err }
	r.mu.Lock()
	delete(r.items, key(s))
	r.mu.Unlock()
	return nil
}

// Snapshot returns a detached, stable ordering suitable for reconciliation.
func (r *Registry) Snapshot() []Subscription {
	r.mu.RLock()
	out := make([]Subscription, 0, len(r.items))
	for _, s := range r.items { out = append(out, s) }
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Channel == out[j].Channel { return out[i].Symbol < out[j].Symbol }
		return out[i].Channel < out[j].Channel
	})
	return out
}

func (r *Registry) Limit() int { return r.limit }
