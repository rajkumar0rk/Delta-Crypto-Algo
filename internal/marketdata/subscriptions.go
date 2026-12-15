// Package marketdata contains bounded, deterministic primitives for the public
// market-data gateway. It has no exchange credentials or order capabilities.
package marketdata

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"unicode"
)

const (
	MaxSubscriptions = 512
	maxSymbolLength  = 64
)

var (
	ErrInvalidSubscription = errors.New("invalid market-data subscription")
	ErrSubscriptionLimit   = errors.New("market-data subscription limit exceeded")
)

// Subscription identifies one public feed for one exchange product.
// Symbols are opaque venue identifiers; they are never inferred from asset names.
type Subscription struct {
	Symbol  string
	Channel string
}

// SubscriptionSnapshot is an immutable-by-convention detached view.
type SubscriptionSnapshot struct {
	Revision uint64
	Items    []Subscription
}

// SubscriptionRegistry atomically replaces a bounded desired subscription set.
// A failed replacement never changes the active set or its revision.
type SubscriptionRegistry struct {
	mu       sync.RWMutex
	revision uint64
	items    []Subscription
}

func validToken(s string, max int) bool {
	if s == "" || len(s) > max || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func normalizeSubscriptions(input []Subscription) ([]Subscription, error) {
	if len(input) > MaxSubscriptions {
		return nil, ErrSubscriptionLimit
	}
	seen := make(map[Subscription]struct{}, len(input))
	out := make([]Subscription, 0, len(input))
	for _, item := range input {
		if !validToken(item.Symbol, maxSymbolLength) ||
			!validToken(item.Channel, 32) {
			return nil, ErrInvalidSubscription
		}
		switch item.Channel {
		case "ticker", "trades", "l1_orderbook", "orderbook":
		default:
			return nil, ErrInvalidSubscription
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Symbol == out[j].Symbol {
			return out[i].Channel < out[j].Channel
		}
		return out[i].Symbol < out[j].Symbol
	})
	return out, nil
}

// Replace validates the complete desired set before publishing it. Duplicate
// entries are collapsed, and an equivalent set does not advance the revision.
func (r *SubscriptionRegistry) Replace(input []Subscription) (SubscriptionSnapshot, error) {
	if r == nil {
		return SubscriptionSnapshot{}, ErrInvalidSubscription
	}
	next, err := normalizeSubscriptions(input)
	if err != nil {
		return SubscriptionSnapshot{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if equalSubscriptions(r.items, next) {
		return cloneSnapshot(r.revision, r.items), nil
	}
	r.items = next
	r.revision++
	return cloneSnapshot(r.revision, r.items), nil
}

func (r *SubscriptionRegistry) Snapshot() SubscriptionSnapshot {
	if r == nil {
		return SubscriptionSnapshot{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneSnapshot(r.revision, r.items)
}

func cloneSnapshot(revision uint64, items []Subscription) SubscriptionSnapshot {
	return SubscriptionSnapshot{
		Revision: revision,
		Items:    append([]Subscription(nil), items...),
	}
}

func equalSubscriptions(a, b []Subscription) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
