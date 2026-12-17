// Package marketdata contains fail-closed primitives for admitting ordered
// exchange market-data events. It deliberately has no exchange credentials or
// network client; transport adapters can feed decoded snapshots and deltas.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrInvalidStream = errors.New("invalid market-data stream key")
	ErrUnsynchronized = errors.New("market-data stream is not synchronized")
	ErrStaleSnapshot = errors.New("snapshot is older than observed stream sequence")
	ErrDuplicate = errors.New("duplicate or stale market-data sequence")
	ErrSequenceGap = errors.New("market-data sequence gap")
)

type StreamKey struct { Venue, Channel, Symbol string }

func (k StreamKey) valid() bool {
	for _, v := range []string{k.Venue, k.Channel, k.Symbol} {
		if v == "" || strings.TrimSpace(v) != v { return false }
	}
	return true
}

type Event struct { Key StreamKey; Sequence uint64; Payload []byte }

type Result uint8
const (
	Accepted Result = iota + 1
	RejectedDuplicate
	RejectedGap
	RejectedUnsynchronized
	RejectedStaleSnapshot
)

type streamState struct {
	sequence uint64
	observed uint64
	synchronized bool
}

type Stats struct { Accepted, Duplicates, Gaps, Unsynchronized, StaleSnapshots uint64 }

// Sequencer admits only snapshots followed by strictly contiguous deltas.
// State is isolated by venue/channel/symbol and all methods are concurrency-safe.
type Sequencer struct {
	mu sync.Mutex
	streams map[StreamKey]streamState
	stats Stats
}

func NewSequencer() *Sequencer { return &Sequencer{streams: make(map[StreamKey]streamState)} }

func (s *Sequencer) ApplySnapshot(key StreamKey, sequence uint64) (Result, error) {
	if !key.valid() { return 0, ErrInvalidStream }
	if sequence == 0 { return 0, fmt.Errorf("snapshot sequence must be positive") }
	s.mu.Lock(); defer s.mu.Unlock()
	st := s.streams[key]
	if sequence < st.observed || (st.synchronized && sequence < st.sequence) {
		s.stats.StaleSnapshots++
		return RejectedStaleSnapshot, ErrStaleSnapshot
	}
	st.sequence, st.observed, st.synchronized = sequence, sequence, true
	s.streams[key] = st
	s.stats.Accepted++
	return Accepted, nil
}

func (s *Sequencer) ApplyDelta(key StreamKey, sequence uint64) (Result, error) {
	if !key.valid() { return 0, ErrInvalidStream }
	if sequence == 0 { return 0, fmt.Errorf("delta sequence must be positive") }
	s.mu.Lock(); defer s.mu.Unlock()
	st := s.streams[key]
	if !st.synchronized {
		if sequence > st.observed { st.observed = sequence }
		s.streams[key] = st
		s.stats.Unsynchronized++
		return RejectedUnsynchronized, ErrUnsynchronized
	}
	if sequence <= st.sequence {
		s.stats.Duplicates++
		return RejectedDuplicate, ErrDuplicate
	}
	if st.sequence == ^uint64(0) || sequence != st.sequence+1 {
		if sequence > st.observed { st.observed = sequence }
		st.synchronized = false
		s.streams[key] = st
		s.stats.Gaps++
		return RejectedGap, ErrSequenceGap
	}
	st.sequence, st.observed = sequence, sequence
	s.streams[key] = st
	s.stats.Accepted++
	return Accepted, nil
}

func (s *Sequencer) Synchronized(key StreamKey) bool {
	s.mu.Lock(); defer s.mu.Unlock()
	return key.valid() && s.streams[key].synchronized
}

func (s *Sequencer) Stats() Stats {
	s.mu.Lock(); defer s.mu.Unlock()
	return s.stats
}
