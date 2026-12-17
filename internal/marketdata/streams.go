package marketdata

import (
	"errors"
	"sync"
)

// StreamKey uniquely identifies an exchange feed. Venue, channel and symbol
// are all required so unrelated instruments cannot share sequence state.
type StreamKey struct {
	Venue string
	Channel string
	Symbol string
}

var ErrInvalidStreamKey = errors.New("marketdata: venue, channel and symbol are required")

// Streams owns independent bounded ingress queues for each feed key.
// It is metadata/market-data only and has no order or credential capability.
type Streams struct {
	mu sync.RWMutex
	capacity int
	feeds map[StreamKey]*Ingress
}

// NewStreams creates a registry with a fixed per-stream queue bound.
func NewStreams(capacity int) (*Streams, error) {
	if capacity <= 0 {
		return nil, ErrInvalidConfig
	}
	return &Streams{capacity: capacity, feeds: make(map[StreamKey]*Ingress)}, nil
}

func validateStreamKey(key StreamKey) error {
	if key.Venue == "" || key.Channel == "" || key.Symbol == "" {
		return ErrInvalidStreamKey
	}
	return nil
}

// Register creates a feed exactly once. Re-registering an existing key is
// rejected so callers cannot silently reset sequence continuity.
func (s *Streams) Register(key StreamKey, firstSequence uint64) error {
	if err := validateStreamKey(key); err != nil { return err }
	q, err := NewIngress(firstSequence, s.capacity)
	if err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.feeds[key]; exists { return ErrInvalidConfig }
	s.feeds[key] = q
	return nil
}

// Push routes an event to its exact feed. Unknown streams fail closed.
func (s *Streams) Push(key StreamKey, event Event) error {
	if err := validateStreamKey(key); err != nil { return err }
	s.mu.RLock()
	q := s.feeds[key]
	s.mu.RUnlock()
	if q == nil { return ErrInvalidStreamKey }
	return q.Push(event)
}

// Drain returns only the selected feed's admitted events.
func (s *Streams) Drain(key StreamKey) ([]Event, error) {
	if err := validateStreamKey(key); err != nil { return nil, err }
	s.mu.RLock()
	q := s.feeds[key]
	s.mu.RUnlock()
	if q == nil { return nil, ErrInvalidStreamKey }
	return q.Drain(), nil
}

// Recover replaces one feed's sequence baseline from an authoritative
// snapshot. Other venue/channel/symbol feeds are unaffected.
func (s *Streams) Recover(key StreamKey, snapshotSequence uint64) error {
	if err := validateStreamKey(key); err != nil { return err }
	s.mu.RLock()
	q := s.feeds[key]
	s.mu.RUnlock()
	if q == nil { return ErrInvalidStreamKey }
	return q.RecoverFromSnapshot(snapshotSequence)
}

// Stats returns a detached health snapshot for one registered feed.
func (s *Streams) Stats(key StreamKey) (Stats, error) {
	if err := validateStreamKey(key); err != nil { return Stats{}, err }
	s.mu.RLock()
	q := s.feeds[key]
	s.mu.RUnlock()
	if q == nil { return Stats{}, ErrInvalidStreamKey }
	return q.Stats(), nil
}
