// Package marketdata contains venue-neutral market-data integrity primitives.
package marketdata

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrInvalidStream = errors.New("marketdata: stream identity is required")
	ErrInvalidSequence = errors.New("marketdata: sequence must be positive")
	ErrUnsynchronized = errors.New("marketdata: stream requires a snapshot")
	ErrDuplicate = errors.New("marketdata: duplicate or stale sequence")
	ErrGap = errors.New("marketdata: sequence gap")
)

type StreamID struct {
	Venue string
	Channel string
	Symbol string
}

func (id StreamID) Validate() error {
	if id.Venue == "" || id.Channel == "" || id.Symbol == "" {
		return ErrInvalidStream
	}
	return nil
}

type Decision uint8
const (
	Rejected Decision = iota
	AcceptedSnapshot
	AcceptedDelta
)

type State struct {
	Ready bool
	LastSequence uint64
	Gaps uint64
	Duplicates uint64
}

// SequenceGate admits snapshots and strictly contiguous deltas independently
// for each venue/channel/symbol tuple. A gap invalidates only that stream.
type SequenceGate struct {
	mu sync.Mutex
	streams map[StreamID]State
}

func NewSequenceGate() *SequenceGate {
	return &SequenceGate{streams: make(map[StreamID]State)}
}

func (g *SequenceGate) Snapshot(id StreamID, sequence uint64) error {
	if err := id.Validate(); err != nil { return err }
	if sequence == 0 { return ErrInvalidSequence }
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.streams[id]
	if s.Ready && sequence < s.LastSequence {
		s.Ready = false
		g.streams[id] = s
		return fmt.Errorf("%w: snapshot %d behind high-water mark %d", ErrDuplicate, sequence, s.LastSequence)
	}
	s.Ready = true
	s.LastSequence = sequence
	g.streams[id] = s
	return nil
}

func (g *SequenceGate) Delta(id StreamID, sequence uint64) (Decision, error) {
	if err := id.Validate(); err != nil { return Rejected, err }
	if sequence == 0 { return Rejected, ErrInvalidSequence }
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.streams[id]
	if !ok || !s.Ready { return Rejected, ErrUnsynchronized }
	if sequence <= s.LastSequence {
		s.Duplicates++
		g.streams[id] = s
		return Rejected, ErrDuplicate
	}
	if sequence != s.LastSequence+1 {
		s.Ready = false
		s.Gaps++
		g.streams[id] = s
		return Rejected, ErrGap
	}
	s.LastSequence = sequence
	g.streams[id] = s
	return AcceptedDelta, nil
}

func (g *SequenceGate) Get(id StreamID) (State, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.streams[id]
	return s, ok
}
