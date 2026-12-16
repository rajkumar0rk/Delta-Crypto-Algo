package marketdata

import (
	"errors"
	"sync"
)

var (
	ErrReplayWindowExpired = errors.New("market data replay window expired")
	ErrReplayCursorAhead   = errors.New("market data replay cursor is ahead of latest sequence")
	ErrInvalidCapacity     = errors.New("replay capacity must be positive")
)

// Record is an immutable market-data message retained for bounded recovery.
type Record struct {
	Sequence uint64
	Payload  []byte
}

// ReplayBuffer retains the most recent records in sequence order.
// It is intentionally in-memory: callers must treat an expired cursor as a
// signal to obtain a fresh venue snapshot rather than silently replaying a gap.
type ReplayBuffer struct {
	mu       sync.RWMutex
	records  []Record
	next     int
	count    int
	latest   uint64
	capacity int
}

func NewReplayBuffer(capacity int) (*ReplayBuffer, error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}
	return &ReplayBuffer{records: make([]Record, capacity), capacity: capacity}, nil
}

// Append requires strictly increasing, contiguous sequence numbers after the
// first record. A gap is rejected so the buffer never advertises false continuity.
func (b *ReplayBuffer) Append(sequence uint64, payload []byte) error {
	if sequence == 0 {
		return errors.New("sequence must be positive")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.latest != 0 && sequence != b.latest+1 {
		return errors.New("sequence must be contiguous")
	}
	copyOfPayload := append([]byte(nil), payload...)
	b.records[b.next] = Record{Sequence: sequence, Payload: copyOfPayload}
	b.next = (b.next + 1) % b.capacity
	if b.count < b.capacity {
		b.count++
	}
	b.latest = sequence
	return nil
}

// ReplayAfter returns records strictly newer than cursor. Returned payloads
// are copied so consumers cannot mutate retained history.
func (b *ReplayBuffer) ReplayAfter(cursor uint64) ([]Record, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if cursor > b.latest {
		return nil, ErrReplayCursorAhead
	}
	if b.count == 0 {
		return []Record{}, nil
	}
	oldestIndex := (b.next - b.count + b.capacity) % b.capacity
	oldest := b.records[oldestIndex].Sequence
	if cursor+1 < oldest {
		return nil, ErrReplayWindowExpired
	}
	out := make([]Record, 0, b.count)
	for i := 0; i < b.count; i++ {
		record := b.records[(oldestIndex+i)%b.capacity]
		if record.Sequence > cursor {
			out = append(out, Record{Sequence: record.Sequence, Payload: append([]byte(nil), record.Payload...)})
		}
	}
	return out, nil
}

func (b *ReplayBuffer) LatestSequence() uint64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.latest
}

func (b *ReplayBuffer) Len() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.count
}
