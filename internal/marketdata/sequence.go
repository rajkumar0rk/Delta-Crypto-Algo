package marketdata

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrInvalidKey       = errors.New("market data stream key is incomplete")
	ErrInvalidSequence  = errors.New("market data sequence must be positive")
	ErrSnapshotTooOld   = errors.New("snapshot is older than the stream high-water mark")
	ErrUnsynchronized   = errors.New("market data stream requires a snapshot")
	ErrDuplicate        = errors.New("duplicate or stale market data update")
	ErrSequenceGap      = errors.New("market data sequence gap")
)

// StreamKey isolates sequence state for one venue/channel/instrument tuple.
type StreamKey struct {
	Venue   string
	Channel string
	Symbol  string
}

func (k StreamKey) validate() error {
	if k.Venue == "" || k.Channel == "" || k.Symbol == "" {
		return ErrInvalidKey
	}
	return nil
}

// Snapshot establishes a new authoritative sequence baseline.
type Snapshot struct {
	Key      StreamKey
	Sequence uint64
}

// Delta is admitted only when it immediately follows the last accepted update.
type Delta struct {
	Key      StreamKey
	Sequence uint64
}

type streamState struct {
	sequence uint64
	ready    bool
}

// SequenceGate serializes snapshot/delta admission independently per stream.
// A gap invalidates the stream until a snapshot at or beyond the observed
// high-water mark is installed. Payload decoding and transport are deliberately
// outside this domain component.
type SequenceGate struct {
	mu      sync.Mutex
	streams map[StreamKey]streamState
}

func NewSequenceGate() *SequenceGate {
	return &SequenceGate{streams: make(map[StreamKey]streamState)}
}

func (g *SequenceGate) ApplySnapshot(s Snapshot) error {
	if err := s.Key.validate(); err != nil {
		return err
	}
	if s.Sequence == 0 {
		return ErrInvalidSequence
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	state := g.streams[s.Key]
	if state.sequence > s.Sequence {
		return fmt.Errorf("%w: have %d, received %d", ErrSnapshotTooOld, state.sequence, s.Sequence)
	}
	g.streams[s.Key] = streamState{sequence: s.Sequence, ready: true}
	return nil
}

// ApplyDelta returns nil only when the update is contiguous and the stream is
// synchronized. A gap records the received high-water mark and fails closed.
func (g *SequenceGate) ApplyDelta(d Delta) error {
	if err := d.Key.validate(); err != nil {
		return err
	}
	if d.Sequence == 0 {
		return ErrInvalidSequence
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	state, ok := g.streams[d.Key]
	if !ok || !state.ready {
		return ErrUnsynchronized
	}
	if d.Sequence <= state.sequence {
		return ErrDuplicate
	}
	if d.Sequence != state.sequence+1 {
		expected := state.sequence + 1
		state.sequence = d.Sequence
		state.ready = false
		g.streams[d.Key] = state
		return fmt.Errorf("%w: expected %d, received %d", ErrSequenceGap, expected, d.Sequence)
	}
	state.sequence = d.Sequence
	g.streams[d.Key] = state
	return nil
}

// Synchronized reports whether a stream can currently accept deltas.
func (g *SequenceGate) Synchronized(key StreamKey) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.streams[key].ready
}

// LastSequence returns the greatest sequence observed, including a gap event.
func (g *SequenceGate) LastSequence(key StreamKey) (uint64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	state, ok := g.streams[key]
	return state.sequence, ok
}
