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
