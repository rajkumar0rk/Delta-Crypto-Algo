// Package marketdata contains venue-neutral market-data integrity primitives.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidEvent  = errors.New("invalid market-data event")
	ErrUninitialized = errors.New("market-data stream requires a snapshot")
	ErrSequenceGap   = errors.New("market-data sequence gap")
	ErrStaleEvent    = errors.New("stale market-data event")
)

// StreamKey isolates ordering state for each venue/channel/instrument tuple.
type StreamKey struct {
	Venue   string
	Channel string
	Symbol  string
}

// Event is a normalized snapshot or incremental update. Sequence is venue-scoped
// and must be monotonically contiguous within one StreamKey.
type Event struct {
	Key         StreamKey
	Sequence    uint64
	ExchangeTime time.Time
	ReceivedAt  time.Time
	Snapshot    bool
	Payload     []byte
}

// Decision describes whether an event may be applied to a local book/cache.
type Decision uint8

const (
	Rejected Decision = iota
	AcceptedSnapshot
	AcceptedDelta
)

// Sequencer admits only validated snapshots and contiguous deltas. Any gap
// invalidates that stream until an authoritative snapshot catches up to the
// highest sequence observed on that stream.
type Sequencer struct {
	mu      sync.Mutex
	streams map[StreamKey]streamState
}

type streamState struct {
	sequence uint64
	ready    bool
}

func NewSequencer() *Sequencer {
	return &Sequencer{streams: make(map[StreamKey]streamState)}
}

// Admit validates and advances one stream atomically. It never retains or
// mutates Event.Payload; callers remain responsible for applying admitted data.
func (s *Sequencer) Admit(event Event) (Decision, error) {
	if s == nil {
		return Rejected, fmt.Errorf("%w: nil sequencer", ErrInvalidEvent)
	}
	if !validKeyPart(event.Key.Venue) || !validKeyPart(event.Key.Channel) ||
		!validKeyPart(event.Key.Symbol) || event.Sequence == 0 ||
		event.ExchangeTime.IsZero() || event.ReceivedAt.IsZero() || len(event.Payload) == 0 {
		return Rejected, ErrInvalidEvent
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.streams[event.Key]
	if event.Snapshot {
		// A resnapshot after a gap may equal the highest observed sequence,
		// but must never move the stream's high-water mark backwards.
		if (state.ready && event.Sequence <= state.sequence) ||
			(!state.ready && event.Sequence < state.sequence) {
			return Rejected, ErrStaleEvent
		}
		s.streams[event.Key] = streamState{sequence: event.Sequence, ready: true}
		return AcceptedSnapshot, nil
	}
	if !state.ready {
		return Rejected, ErrUninitialized
	}
	if event.Sequence <= state.sequence {
		return Rejected, ErrStaleEvent
	}
	if state.sequence == ^uint64(0) || event.Sequence != state.sequence+1 {
		// Preserve the highest sequence seen even while invalid. Recovery must
		// provide a snapshot at or beyond this point.
		if event.Sequence > state.sequence {
			state.sequence = event.Sequence
		}
		state.ready = false
		s.streams[event.Key] = state
		return Rejected, ErrSequenceGap
	}
	state.sequence = event.Sequence
	s.streams[event.Key] = state
	return AcceptedDelta, nil
}

func validKeyPart(value string) bool {
	return value != "" && strings.TrimSpace(value) == value
}

// Ready reports whether the stream has a valid snapshot and uninterrupted
// sequence. Unknown streams are not ready.
func (s *Sequencer) Ready(key StreamKey) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.streams[key].ready
}
