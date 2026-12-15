// Package replayguard provides bounded, fail-closed sequence admission for
// replayed market-data frames. It deliberately does not repair gaps.
package replayguard

import "sync"

type Verdict uint8

const (
	Accepted Verdict = iota
	Duplicate
	Gap
	StaleEpoch
	Invalid
)

type Stream struct {
	Channel string
	Epoch   uint64
	Sequence uint64
}

type Guard struct {
	mu sync.Mutex
	capacity int
	order []string
	states map[string]state
}
type state struct { epoch, last uint64 }

// New creates a guard with a fixed maximum number of tracked channels.
func New(capacity int) *Guard {
	if capacity < 1 { capacity = 1 }
	return &Guard{capacity: capacity, states: make(map[string]state), order: make([]string,0,capacity)}
}

// Admit accepts only the first frame of an epoch or its exact next sequence.
// Channel eviction is FIFO; callers should size capacity to their subscription
// set because re-admission after eviction requires a fresh baseline.
func (g *Guard) Admit(f Stream) Verdict {
	if f.Channel == "" || f.Epoch == 0 || f.Sequence == 0 { return Invalid }
	g.mu.Lock()
	defer g.mu.Unlock()
	old, ok := g.states[f.Channel]
	if !ok {
		g.remember(f.Channel, state{f.Epoch,f.Sequence})
		return Accepted
	}
	if f.Epoch < old.epoch { return StaleEpoch }
	if f.Epoch > old.epoch {
		// A new epoch is not implicitly trusted: sequence 1 is its baseline.
		if f.Sequence != 1 { return Gap }
		g.states[f.Channel] = state{f.Epoch,1}
		return Accepted
	}
	if f.Sequence <= old.last { return Duplicate }
	if f.Sequence != old.last+1 { return Gap }
	old.last = f.Sequence
	g.states[f.Channel] = old
	return Accepted
}

func (g *Guard) remember(channel string, s state) {
	if len(g.order) == g.capacity {
		victim := g.order[0]
		copy(g.order, g.order[1:])
		g.order = g.order[:len(g.order)-1]
		delete(g.states, victim)
	}
	g.order = append(g.order, channel)
	g.states[channel] = s
}

// Reset forgets all channel state. Use only after the caller has established
// a new authoritative snapshot baseline.
func (g *Guard) Reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.states)
	g.order = g.order[:0]
}
