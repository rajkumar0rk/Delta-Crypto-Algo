package marketdata

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidSubscription = errors.New("invalid market-data subscription")
	ErrSubscriptionLimit   = errors.New("subscription capacity exceeded")
)

const MaxSubscriptions = 512

// Subscription identifies one public feed channel for one exchange symbol.
// Symbols are exchange product symbols; the registry deliberately has no
// BTC/ETH-specific assumptions.
type Subscription struct {
	Channel string `json:"channel"`
	Symbol  string `json:"symbol"`
}

// SubscriptionSnapshot is a detached, revisioned view of desired subscriptions.
type SubscriptionSnapshot struct {
	Revision uint64
	Items    []Subscription
}

// SubscriptionRegistry atomically stores the desired public feed set.
// A caller can diff snapshots against its socket's acknowledged set.
type SubscriptionRegistry struct {
	mu       sync.RWMutex
	items    []Subscription
	revision uint64
	limit    int
}

func NewSubscriptionRegistry(limit int) (*SubscriptionRegistry, error) {
	if limit <= 0 || limit > MaxSubscriptions {
		return nil, ErrSubscriptionLimit
	}
	return &SubscriptionRegistry{limit: limit, items: make([]Subscription, 0)}, nil
}

func validChannel(channel string) bool {
	switch channel {
	case "v2/ticker", "v2/l2_orderbook", "v2/trade":
		return true
	default:
		return false
	}
}

func normalizeSubscription(s Subscription) (Subscription, error) {
	s.Channel = strings.TrimSpace(s.Channel)
	s.Symbol = strings.ToUpper(strings.TrimSpace(s.Symbol))
	if !validChannel(s.Channel) || len(s.Symbol) == 0 || len(s.Symbol) > 64 {
		return Subscription{}, ErrInvalidSubscription
	}
	for _, r := range s.Symbol {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return Subscription{}, ErrInvalidSubscription
		}
	}
	return s, nil
}

// Replace validates and deduplicates the complete set before publishing it.
// Any invalid item or capacity overflow leaves the prior state untouched.
func (r *SubscriptionRegistry) Replace(requested []Subscription) (SubscriptionSnapshot, error) {
	next := make([]Subscription, 0, len(requested))
	seen := make(map[Subscription]struct{}, len(requested))
	for _, raw := range requested {
		s, err := normalizeSubscription(raw)
		if err != nil {
			return SubscriptionSnapshot{}, err
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		next = append(next, s)
		if len(next) > r.limit {
			return SubscriptionSnapshot{}, ErrSubscriptionLimit
		}
	}
	sort.Slice(next, func(i, j int) bool {
		if next[i].Channel == next[j].Channel {
			return next[i].Symbol < next[j].Symbol
		}
		return next[i].Channel < next[j].Channel
	})

	r.mu.Lock()
	defer r.mu.Unlock()
	if equalSubscriptions(r.items, next) {
		return snapshotOf(r.revision, r.items), nil
	}
	if r.revision == ^uint64(0) {
		return SubscriptionSnapshot{}, errors.New("subscription revision exhausted")
	}
	r.items = next
	r.revision++
	return snapshotOf(r.revision, r.items), nil
}

func (r *SubscriptionRegistry) Snapshot() SubscriptionSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return snapshotOf(r.revision, r.items)
}

func snapshotOf(revision uint64, items []Subscription) SubscriptionSnapshot {
	return SubscriptionSnapshot{Revision: revision, Items: append([]Subscription(nil), items...)}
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
