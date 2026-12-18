// Package marketdata contains venue-neutral public market-data integrity primitives.
package marketdata

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrInvalidStream = errors.New("marketdata: invalid stream identity")
	ErrInvalidSequence = errors.New("marketdata: sequence must be positive")
	ErrUnsynchronized = errors.New("marketdata: stream is not synchronized")
	ErrDuplicate = errors.New("marketdata: duplicate or stale sequence")
	ErrGap = errors.New("marketdata: sequence gap")
	ErrStaleSnapshot = errors.New("marketdata: snapshot does not advance stream")
)

type Stream struct { Venue, Channel, Symbol string }

// SequenceGate admits a snapshot followed by contiguous deltas independently
// for each stream. A gap invalidates only the affected stream.
type SequenceGate struct {
	mu sync.Mutex
	streams map[Stream]streamState
}
type streamState struct { initialized, valid bool; high uint64 }

func NewSequenceGate() *SequenceGate { return &SequenceGate{streams: make(map[Stream]streamState)} }

func validateStream(s Stream, seq uint64) error {
	if s.Venue == "" || s.Channel == "" || s.Symbol == "" { return ErrInvalidStream }
	if seq == 0 { return ErrInvalidSequence }
	return nil
}

// InstallSnapshot establishes or recovers a baseline. A recovery snapshot must
// advance beyond the last observed sequence, including the sequence that exposed
// a gap, so stale snapshots cannot erase evidence of missed events.
func (g *SequenceGate) InstallSnapshot(s Stream, seq uint64) error {
	if g == nil { return errors.New("marketdata: nil sequence gate") }
	if err := validateStream(s, seq); err != nil { return err }
	g.mu.Lock()
	defer g.mu.Unlock()
	old := g.streams[s]
	if old.initialized && seq <= old.high { return fmt.Errorf("%w: got %d, high watermark %d", ErrStaleSnapshot, seq, old.high) }
	g.streams[s] = streamState{initialized:true, valid:true, high:seq}
	return nil
}

// AdmitDelta admits only the next contiguous sequence. A forward gap advances
// the high watermark and invalidates the stream until a newer snapshot arrives.
func (g *SequenceGate) AdmitDelta(s Stream, seq uint64) error {
	if g == nil { return errors.New("marketdata: nil sequence gate") }
	if err := validateStream(s, seq); err != nil { return err }
	g.mu.Lock()
	defer g.mu.Unlock()
	st, ok := g.streams[s]
	if !ok || !st.initialized || !st.valid { return ErrUnsynchronized }
	if seq <= st.high { return ErrDuplicate }
	if st.high == ^uint64(0) || seq != st.high+1 {
		st.valid = false
		st.high = seq
		g.streams[s] = st
		return ErrGap
	}
	st.high = seq
	g.streams[s] = st
	return nil
}

func (g *SequenceGate) Synchronized(s Stream) bool {
	if g == nil { return false }
	g.mu.Lock(); defer g.mu.Unlock()
	st, ok := g.streams[s]
	return ok && st.initialized && st.valid
}

func (g *SequenceGate) HighWatermark(s Stream) (uint64, bool) {
	if g == nil { return 0, false }
	g.mu.Lock(); defer g.mu.Unlock()
	st, ok := g.streams[s]
	return st.high, ok && st.initialized
}
