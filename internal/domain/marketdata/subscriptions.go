package marketdata

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidSubscription = errors.New("market data subscription must include a channel and symbol")
	ErrSubscriptionLimit   = errors.New("market data subscription limit reached")
)

// Subscription identifies one public-feed topic. Channel and Symbol are
// deliberately opaque venue identifiers; product coverage is discovered
// dynamically rather than hardcoded in the gateway.
type Subscription struct {
	Channel string
	Symbol  string
}

// SubscriptionSet is a concurrency-safe, bounded desired-subscription set.
// It contains no socket or authentication state and is safe to use while a
// transport reconnects. Snapshot returns a deterministic copy for replay.
type SubscriptionSet struct {
	mu       sync.RWMutex
	max      int
	items    map[Subscription]struct{}
	revision uint64
}

func NewSubscriptionSet(max int) *SubscriptionSet {
	if max <= 0 {
		return nil
	}
	return &SubscriptionSet{max: max, items: make(map[Subscription]struct{})}
}

func normalizeSubscription(s Subscription) (Subscription, error) {
	s.Channel = strings.TrimSpace(s.Channel)
	s.Symbol = strings.TrimSpace(s.Symbol)
	if s.Channel == "" || s.Symbol == "" {
		return Subscription{}, ErrInvalidSubscription
	}
	return s, nil
}

// Add is idempotent. A duplicate does not consume capacity.
func (s *SubscriptionSet) Add(topic Subscription) error {
	if s == nil {
		return ErrInvalidSubscription
	}
	topic, err := normalizeSubscription(topic)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.items[topic]; exists {
		return nil
	}
	if len(s.items) >= s.max {
		return ErrSubscriptionLimit
	}
	s.items[topic] = struct{}{}
	s.revision++
	return nil
}

// Remove is idempotent and reports whether a topic was present.
func (s *SubscriptionSet) Remove(topic Subscription) bool {
	if s == nil {
		return false
	}
	topic, err := normalizeSubscription(topic)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.items[topic]; !exists {
		return false
	}
	delete(s.items, topic)
	s.revision++
	return true
}

// Snapshot returns a sorted detached view suitable for reconnect replay.
func (s *SubscriptionSet) Snapshot() []Subscription {
	out, _ := s.SnapshotWithRevision()
	return out
}

// SnapshotWithRevision atomically captures desired topics and their revision.
// A reconnecting transport compares the revision after replay; if it changed,
// it takes another snapshot before declaring replay caught up.
func (s *SubscriptionSet) SnapshotWithRevision() ([]Subscription, uint64) {
	if s == nil {
		return nil, 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Subscription, 0, len(s.items))
	for topic := range s.items {
		out = append(out, topic)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Channel == out[j].Channel {
			return out[i].Symbol < out[j].Symbol
		}
		return out[i].Channel < out[j].Channel
	})
	return out, s.revision
}

// Len reports the current number of desired topics.
func (s *SubscriptionSet) Len() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.items)
}
