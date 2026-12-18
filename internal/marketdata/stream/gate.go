// Package stream contains deterministic admission primitives for exchange market-data
// streams. It does not perform network I/O or make trading decisions.
package stream

import (
	"errors"
	"sync"
)

var (
	ErrInvalidKey = errors.New("stream key must include venue, channel and symbol")
	ErrInvalidSequence = errors.New("sequence must be positive")
	ErrNeedsSnapshot = errors.New("stream requires a fresh snapshot")
	ErrDuplicateOrStale = errors.New("duplicate or stale sequence")
	ErrSequenceGap = errors.New("sequence gap")
)

type Key struct { Venue, Channel, Symbol string }
func (k Key) valid() bool { return k.Venue != "" && k.Channel != "" && k.Symbol != "" }

type State struct {
	Ready bool
	LastSequence uint64
	HighWatermark uint64
}

type tracker struct { ready bool; last, high uint64 }

// Gate admits only snapshot-initialized, contiguous deltas. A gap invalidates the
// stream until a snapshot at or beyond the observed high-watermark is installed.
type Gate struct { mu sync.Mutex; streams map[Key]tracker }

func NewGate() *Gate { return &Gate{streams: make(map[Key]tracker)} }

func (g *Gate) ApplySnapshot(key Key, sequence uint64) error {
	if !key.valid() { return ErrInvalidKey }
	if sequence == 0 { return ErrInvalidSequence }
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.streams[key]
	if sequence < s.high { return ErrDuplicateOrStale }
	s.ready, s.last, s.high = true, sequence, sequence
	g.streams[key] = s
	return nil
}

func (g *Gate) ApplyDelta(key Key, sequence uint64) error {
	if !key.valid() { return ErrInvalidKey }
	if sequence == 0 { return ErrInvalidSequence }
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.streams[key]
	if !s.ready { return ErrNeedsSnapshot }
	if sequence <= s.last { return ErrDuplicateOrStale }
	if sequence != s.last+1 {
		s.ready = false
		if sequence > s.high { s.high = sequence }
		g.streams[key] = s
		return ErrSequenceGap
	}
	s.last, s.high = sequence, sequence
	g.streams[key] = s
	return nil
}

func (g *Gate) State(key Key) (State, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.streams[key]
	if !ok { return State{}, false }
	return State{Ready:s.ready, LastSequence:s.last, HighWatermark:s.high}, true
}
