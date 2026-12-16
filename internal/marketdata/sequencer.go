package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrInvalidStream = errors.New("market data stream identity is required")
	ErrInvalidSequence = errors.New("market data sequence must be positive")
	ErrDuplicate = errors.New("duplicate or stale market data sequence")
	ErrGap = errors.New("market data sequence gap; snapshot required")
	ErrDesynchronized = errors.New("market data stream requires snapshot recovery")
)

// Stream identifies one independently sequenced venue channel and instrument.
type Stream struct {
	Venue string
	Channel string
	Symbol string
}

// Sequencer admits only contiguous updates. A gap permanently blocks that
// stream until an explicit snapshot watermark is installed.
type Sequencer struct {
	mu sync.Mutex
	last map[Stream]uint64
	blocked map[Stream]bool
}

func NewSequencer() *Sequencer {
	return &Sequencer{last: make(map[Stream]uint64), blocked: make(map[Stream]bool)}
}

func validStream(s Stream) bool {
	return s.Venue != "" && s.Channel != "" && s.Symbol != ""
}

// Admit returns true only when sequence is exactly the next sequence for the
// stream. The first event must be sequence 1; callers starting from a snapshot
// must call Recover with that snapshot's sequence watermark first.
func (q *Sequencer) Admit(s Stream, sequence uint64) error {
	if !validStream(s) { return ErrInvalidStream }
	if sequence == 0 { return ErrInvalidSequence }
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.blocked[s] { return ErrDesynchronized }
	last := q.last[s]
	if sequence <= last { return ErrDuplicate }
	if sequence != last+1 {
		q.blocked[s] = true
		return ErrGap
	}
	q.last[s] = sequence
	return nil
}

// Recover installs a trusted snapshot watermark and unblocks the stream.
// A watermark may not move backwards, preventing stale snapshots from reviving
// an older order-book state.
func (q *Sequencer) Recover(s Stream, watermark uint64) error {
	if !validStream(s) { return ErrInvalidStream }
	if watermark == 0 { return ErrInvalidSequence }
	q.mu.Lock()
	defer q.mu.Unlock()
	if watermark < q.last[s] { return ErrDuplicate }
	q.last[s] = watermark
	delete(q.blocked, s)
	return nil
}

// Last returns the last admitted sequence and whether the stream is blocked.
func (q *Sequencer) Last(s Stream) (uint64, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.last[s], q.blocked[s]
}
