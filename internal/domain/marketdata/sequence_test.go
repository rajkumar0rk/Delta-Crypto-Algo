package marketdata

import "testing"

func TestSequenceReplay(t *testing.T) {
	var s Sequence
	if s.Accept(1) {
		t.Fatal("accepted before snapshot")
	}
	s.Snapshot(10)
	for _, event := range []struct {
		next uint64
		want bool
	}{
		{11, true},
		{11, false},
		{10, false},
		{13, false},
		{12, false},
		{14, false},
	} {
		if got := s.Accept(event.next); got != event.want {
			t.Fatalf("sequence %d: got %v, want %v", event.next, got, event.want)
		}
	}
	if last, ready, gaps := s.State(); last != 11 || ready || gaps != 1 {
		t.Fatalf("unexpected state: %d %v %d", last, ready, gaps)
	}
	s.Snapshot(20)
	if !s.Accept(21) {
		t.Fatal("fresh snapshot did not recover stream")
	}
	s.Disconnect()
	if s.Accept(22) {
		t.Fatal("accepted after disconnect")
	}
}

func TestSequenceBoundary(t *testing.T) {
	var s Sequence
	s.Snapshot(^uint64(0))
	if s.Accept(0) {
		t.Fatal("accepted wrapped sequence")
	}
}

func TestSessionSequenceReplay(t *testing.T) {
	var s SessionSequence
	if s.Snapshot(0, 10) || s.Accept(0, 11) {
		t.Fatal("zero generation admitted")
	}
	first, ok := s.Begin()
	if !ok || !s.Snapshot(first, 10) || !s.Accept(first, 11) {
		t.Fatal("first connection failed")
	}
	second, ok := s.Begin()
	if !ok || second == first || s.Accept(second, 12) {
		t.Fatal("reconnect reused baseline")
	}
	if s.Snapshot(first, 100) || s.Accept(first, 12) {
		t.Fatal("superseded callback admitted")
	}
	if !s.Snapshot(second, 20) {
		t.Fatal("current snapshot rejected")
	}
	s.Disconnect(first)
	if !s.Accept(second, 21) || s.Accept(second, 23) {
		t.Fatal("current sequence admission incorrect")
	}
	if generation, last, ready, gaps := s.State(); generation != second || last != 21 || ready || gaps != 1 {
		t.Fatalf("unexpected state: %d %d %v %d", generation, last, ready, gaps)
	}
	s.Disconnect(second)
	if s.Snapshot(second, 30) || s.Accept(second, 31) {
		t.Fatal("disconnected callback admitted")
	}
}

func TestSessionSequenceGenerationExhaustion(t *testing.T) {
	s := SessionSequence{generation: ^uint64(0) - 1}
	last, ok := s.Begin()
	if !ok || !s.Snapshot(last, 10) {
		t.Fatal("last generation failed")
	}
	if generation, ok := s.Begin(); ok || generation != 0 {
		t.Fatal("generation wrapped")
	}
	if s.Snapshot(last, 20) || s.Accept(last, 11) {
		t.Fatal("exhausted generation admitted")
	}
}
