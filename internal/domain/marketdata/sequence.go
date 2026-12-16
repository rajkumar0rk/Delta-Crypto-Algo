package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrUninitialized = errors.New("market data sequence is uninitialized")
	ErrDesynchronized = errors.New("market data stream requires snapshot recovery")
	ErrInvalidSequence = errors.New("market data sequence must be positive")
	ErrSequenceGap = errors.New("market data sequence gap detected")
	ErrDuplicate = errors.New("duplicate market data sequence")
	ErrStale = errors.New("stale market data sequence")
)

// Admission is the result of accepting a contiguous public-feed event.
type Admission struct {
	Accepted bool
	Gap bool
	LastSequence uint64
}

// SequenceGuard admits only strictly contiguous events. A gap permanently
// blocks deltas until an explicit, non-regressing snapshot is installed.
// It is a data-integrity primitive, not an order or risk authorization.
type SequenceGuard struct {
	mu sync.Mutex
	last uint64
	initialized bool
	desynchronized bool
}

func (g *SequenceGuard) Apply(sequence uint64) (Admission, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if sequence == 0 {
		return Admission{LastSequence:g.last}, ErrInvalidSequence
	}
	if !g.initialized {
		return Admission{LastSequence:g.last}, ErrUninitialized
	}
	if g.desynchronized {
		return Admission{LastSequence:g.last}, ErrDesynchronized
	}
	if sequence <= g.last {
		if sequence == g.last {
			return Admission{LastSequence:g.last}, ErrDuplicate
		}
		return Admission{LastSequence:g.last}, ErrStale
	}
	if g.last == ^uint64(0) || sequence != g.last+1 {
		g.desynchronized = true
		return Admission{Gap:true, LastSequence:g.last}, ErrSequenceGap
	}
	g.last = sequence
	return Admission{Accepted:true, LastSequence:g.last}, nil
}

// Recover installs a complete externally validated snapshot watermark.
// Regressing or zero watermarks are rejected; callers must validate snapshot
// contents and provenance before invoking this method.
func (g *SequenceGuard) Recover(sequence uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if sequence == 0 {
		return ErrInvalidSequence
	}
	if g.initialized && sequence < g.last {
		return ErrStale
	}
	g.last = sequence
	g.initialized = true
	g.desynchronized = false
	return nil
}

func (g *SequenceGuard) State() (last uint64, initialized, desynchronized bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.last, g.initialized, g.desynchronized
}
