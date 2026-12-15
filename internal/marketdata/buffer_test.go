package marketdata

import (
	"errors"
	"testing"
)

func TestGapLatchesDesyncUntilBaseline(t *testing.T) {
	b, _ := NewBuffer[int](4)
	if err := b.Push(Event[int]{Sequence: 10}); err != nil { t.Fatal(err) }
	if !errors.Is(b.Push(Event[int]{Sequence: 12}), ErrSequenceGap) { t.Fatal("gap accepted") }
	if !b.Stats().Desynced { t.Fatal("gap did not latch desync") }
	if !errors.Is(b.Push(Event[int]{Sequence: 11}), ErrSequenceGap) { t.Fatal("accepted event before snapshot") }
	if got := b.Stats(); got.Gaps != 1 || got.Depth != 1 { t.Fatalf("unexpected stats: %+v", got) }
	b.Drain(1)
	if err := b.ResetBaseline(12); err != nil { t.Fatal(err) }
	if err := b.Push(Event[int]{Sequence: 13}); err != nil { t.Fatal(err) }
}

func TestPeakDepthAndOverflowAreObservable(t *testing.T) {
	b, _ := NewBuffer[int](2)
	for i := uint64(1); i <= 2; i++ {
		if err := b.Push(Event[int]{Sequence: i}); err != nil { t.Fatal(err) }
	}
	if !errors.Is(b.Push(Event[int]{Sequence: 3}), ErrSequenceGap) { t.Fatal("overflow accepted") }
	got := b.Stats()
	if got.PeakDepth != 2 || got.Overflows != 1 || got.Dropped != 1 || !got.Desynced {
		t.Fatalf("unexpected overflow metrics: %+v", got)
	}
	b.Drain(2)
	if got := b.Stats(); got.PeakDepth != 2 || got.Depth != 0 { t.Fatalf("peak was not lifetime-monotonic: %+v", got) }
}

func TestZeroSequenceAlsoLatchesDesync(t *testing.T) {
	b, _ := NewBuffer[int](1)
	if !errors.Is(b.Push(Event[int]{}), ErrSequenceGap) { t.Fatal("zero sequence accepted") }
	if !b.Stats().Desynced { t.Fatal("zero sequence did not latch desync") }
	if !errors.Is(b.ResetBaseline(0), ErrInvalidBaseline) { t.Fatal("zero baseline accepted") }
}

func TestResetRejectsPendingAndClosed(t *testing.T) {
	b, _ := NewBuffer[int](2)
	_ = b.Push(Event[int]{Sequence: 1})
	if !errors.Is(b.ResetBaseline(5), ErrPendingEvents) { t.Fatal("pending event discarded") }
	b.Drain(1)
	if err := b.ResetBaseline(5); err != nil { t.Fatal(err) }
	b.Close()
	if !errors.Is(b.ResetBaseline(6), ErrClosed) { t.Fatal("reset after close accepted") }
}
