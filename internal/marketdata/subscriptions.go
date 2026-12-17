// Package marketdata contains transport-independent public market-data contracts.
package marketdata

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidSubscription = errors.New("invalid market-data subscription")
	ErrUnknownOwner        = errors.New("unknown subscription owner")
)

// Subscription identifies one exchange public-feed stream. Symbols are venue-native.
type Subscription struct {
	Venue   string
	Channel string
	Symbol  string
}

func (s Subscription) Validate() error {
	if strings.TrimSpace(s.Venue) == "" || strings.TrimSpace(s.Channel) == "" || strings.TrimSpace(s.Symbol) == "" {
		return ErrInvalidSubscription
	}
	if s.Venue != strings.TrimSpace(s.Venue) || s.Channel != strings.TrimSpace(s.Channel) || s.Symbol != strings.TrimSpace(s.Symbol) {
		return ErrInvalidSubscription
	}
	return nil
}

// SubscriptionRegistry multiplexes identical streams across independent consumers.
// It deliberately does not open sockets: a transport adapter can reconcile Snapshot
// against the exchange connection without coupling domain ownership to network I/O.
type SubscriptionRegistry struct {
	mu     sync.RWMutex
	owners map[string]map[Subscription]struct{}
	counts map[Subscription]int
}

func NewSubscriptionRegistry() *SubscriptionRegistry {
	return &SubscriptionRegistry{owners: make(map[string]map[Subscription]struct{}), counts: make(map[Subscription]int)}
}

// Acquire registers owner for stream. Re-acquiring the same pair is idempotent.
// The returned release function is safe to call repeatedly.
func (r *SubscriptionRegistry) Acquire(owner string, stream Subscription) (release func(), err error) {
	if r == nil || strings.TrimSpace(owner) == "" || owner != strings.TrimSpace(owner) {
		return nil, fmt.Errorf("%w: owner is empty or malformed", ErrInvalidSubscription)
	}
	if err := stream.Validate(); err != nil {
		return nil, err
	}

	r.mu.Lock()
	if r.owners == nil { r.owners = make(map[string]map[Subscription]struct{}) }
	if r.counts == nil { r.counts = make(map[Subscription]int) }
	set := r.owners[owner]
	if set == nil { set = make(map[Subscription]struct{}); r.owners[owner] = set }
	if _, exists := set[stream]; !exists {
		set[stream] = struct{}{}
		r.counts[stream]++
	}
	r.mu.Unlock()

	var once sync.Once
	return func() { once.Do(func() { r.release(owner, stream) }) }, nil
}

func (r *SubscriptionRegistry) release(owner string, stream Subscription) {
	r.mu.Lock()
	defer r.mu.Unlock()
	set := r.owners[owner]
	if _, ok := set[stream]; !ok { return }
	delete(set, stream)
	if len(set) == 0 { delete(r.owners, owner) }
	r.counts[stream]--
	if r.counts[stream] <= 0 { delete(r.counts, stream) }
}

// Snapshot returns each active stream exactly once in stable order.
func (r *SubscriptionRegistry) Snapshot() []Subscription {
	if r == nil { return nil }
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Subscription, 0, len(r.counts))
	for stream := range r.counts { out = append(out, stream) }
	sort.Slice(out, func(i, j int) bool {
		if out[i].Venue != out[j].Venue { return out[i].Venue < out[j].Venue }
		if out[i].Channel != out[j].Channel { return out[i].Channel < out[j].Channel }
		return out[i].Symbol < out[j].Symbol
	})
	return out
}

// OwnerStreams returns a detached, deterministically ordered owner view.
func (r *SubscriptionRegistry) OwnerStreams(owner string) []Subscription {
	if r == nil { return nil }
	r.mu.RLock()
	defer r.mu.RUnlock()
	set := r.owners[owner]
	out := make([]Subscription, 0, len(set))
	for stream := range set { out = append(out, stream) }
	sort.Slice(out, func(i, j int) bool {
		if out[i].Venue != out[j].Venue { return out[i].Venue < out[j].Venue }
		if out[i].Channel != out[j].Channel { return out[i].Channel < out[j].Channel }
		return out[i].Symbol < out[j].Symbol
	})
	return out
}
