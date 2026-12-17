// Package marketdata contains transport-independent admission primitives for
// exchange market-data streams. It deliberately does not connect to an exchange.
package marketdata

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrInvalidStream = errors.New("marketdata: invalid stream identity")
	ErrInvalidSequence = errors.New("marketdata: sequence must be positive")
	ErrNeedsSnapshot = errors.New("marketdata: stream requires a fresh snapshot")
	ErrDuplicate = errors.New("marketdata: duplicate or stale sequence")
	ErrGap = errors.New("marketdata: sequence gap")
	ErrSnapshotTooOld = errors.New("marketdata: snapshot predates observed sequence")
)

// Stream identifies one independently sequenced venue channel and instrument.
type Stream struct { Venue, Channel, Symbol string }

func (s Stream) validate() error {
	if s.Venue == "" || s.Channel == "" || s.Symbol == "" { return ErrInvalidStream }
	return nil
}

type state struct { initialized, synced bool; last, high uint64 }

// Sequencer admits an initial snapshot followed only by contiguous deltas.
// A gap invalidates the stream until a snapshot catches up to every sequence
// already observed, preventing a delayed snapshot from rolling state backward.
type Sequencer struct { mu sync.Mutex; streams map[Stream]state }

func NewSequencer() *Sequencer { return &Sequencer{streams: make(map[Stream]state)} }

// Snapshot admits an authoritative snapshot. It may recover a gapped stream
// only when its sequence is at least the highest sequence observed for it.
func (q *Sequencer) Snapshot(stream Stream, sequence uint64) error {
	if err := stream.validate(); err != nil { return err }
	if sequence == 0 { return ErrInvalidSequence }
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.streams[stream]
	if s.initialized && sequence < s.high {
		return fmt.Errorf("%w: got %d, observed %d", ErrSnapshotTooOld, sequence, s.high)
	}
	s.initialized, s.synced, s.last, s.high = true, true, sequence, sequence
	q.streams[stream] = s
	return nil
}

// Delta admits exactly last+1. Duplicates/stale messages are rejected without
// changing state; a forward gap advances the high-water mark and requires resync.
func (q *Sequencer) Delta(stream Stream, sequence uint64) error {
	if err := stream.validate(); err != nil { return err }
	if sequence == 0 { return ErrInvalidSequence }
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.streams[stream]
	if !s.initialized || !s.synced { return ErrNeedsSnapshot }
	if sequence <= s.last { return ErrDuplicate }
	if sequence != s.last+1 {
		s.synced = false
		if sequence > s.high { s.high = sequence }
		q.streams[stream] = s
		return fmt.Errorf("%w: expected %d, got %d", ErrGap, s.last+1, sequence)
	}
	s.last, s.high = sequence, sequence
	q.streams[stream] = s
	return nil
}

// Synchronized reports whether a stream has an admitted snapshot and an
// uninterrupted contiguous delta sequence.
func (q *Sequencer) Synchronized(stream Stream) bool {
	if stream.validate() != nil { return false }
	q.mu.Lock(); defer q.mu.Unlock()
	s := q.streams[stream]
	return s.initialized && s.synced
}

// Last returns the last admitted sequence only while synchronized.
func (q *Sequencer) Last(stream Stream) (uint64, bool) {
	if stream.validate() != nil { return 0, false }
	q.mu.Lock(); defer q.mu.Unlock()
	s := q.streams[stream]
	return s.last, s.initialized && s.synced
}
