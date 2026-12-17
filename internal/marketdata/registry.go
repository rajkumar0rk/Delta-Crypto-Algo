package marketdata

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidSubscription = errors.New("invalid market-data subscription")
	ErrUnknownLease        = errors.New("unknown market-data lease")
)

// Key identifies one public exchange stream. Values are deliberately venue-neutral.
type Key struct {
	Venue   string
	Channel string
	Symbol  string
}

func (k Key) valid() bool {
	return strings.TrimSpace(k.Venue) != "" &&
		strings.TrimSpace(k.Channel) != "" &&
		strings.TrimSpace(k.Symbol) != ""
}

// Subscription is an immutable view of active owners for a stream.
type Subscription struct {
	Key    Key
	Owners int
}

// Registry reference-counts stream ownership without opening sockets or placing orders.
// The transport layer can subscribe on the first lease and unsubscribe on the last.
type Registry struct {
	mu     sync.Mutex
	nextID uint64
	leases map[uint64]Key
	owners map[Key]map[string]int
}

func NewRegistry() *Registry {
	return &Registry{
		leases: make(map[uint64]Key),
		owners: make(map[Key]map[string]int),
	}
}

// Acquire creates a lease for owner. Multiple consumers owned by the same owner
// are counted independently; releasing one cannot tear down the others' stream.
func (r *Registry) Acquire(key Key, owner string) (func(), error) {
	owner = strings.TrimSpace(owner)
	if !key.valid() || owner == "" {
		return nil, ErrInvalidSubscription
	}

	r.mu.Lock()
	r.nextID++
	id := r.nextID
	r.leases[id] = key
	if r.owners[key] == nil {
		r.owners[key] = make(map[string]int)
	}
	r.owners[key][owner]++
	r.mu.Unlock()

	var once sync.Once
	release := func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			leasedKey, ok := r.leases[id]
			if !ok {
				return
			}
			delete(r.leases, id)
			ownerCounts := r.owners[leasedKey]
			ownerCounts[owner]--
			if ownerCounts[owner] == 0 {
				delete(ownerCounts, owner)
			}
			if len(ownerCounts) == 0 {
				delete(r.owners, leasedKey)
			}
		})
	}
	return release, nil
}

// Snapshot returns a stable, detached view; map iteration order is not exposed.
func (r *Registry) Snapshot() []Subscription {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]Subscription, 0, len(r.owners))
	for key, owners := range r.owners {
		result = append(result, Subscription{Key: key, Owners: len(owners)})
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i].Key, result[j].Key
		if a.Venue != b.Venue { return a.Venue < b.Venue }
		if a.Channel != b.Channel { return a.Channel < b.Channel }
		return a.Symbol < b.Symbol
	})
	return result
}

// LeaseCount reports the number of active consumer leases for a stream.
func (r *Registry) LeaseCount(key Key) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := 0
	for _, count := range r.owners[key] {
		total += count
	}
	return total
}
