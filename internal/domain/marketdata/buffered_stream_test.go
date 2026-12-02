package marketdata

import (
	"testing"
	"time"
)

func TestBufferedStreamRecovery(t *testing.T) {
	now := time.Unix(100, 0)
	for _, failure := range []string{"gap", "overflow", "expiry", "disconnect"} {
		t.Run(failure, func(t *testing.T) {
			s := NewBufferedStream[int](1, time.Second)
			g, ok := s.Begin()
			if !ok || s.Push(g, 1, now, 1) || !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) {
				t.Fatal("initial admission failed")
			}
			switch failure {
			case "gap":
				if s.Push(g, 13, now, 13) {
					t.Fatal("gap accepted")
				}
			case "overflow":
				if s.Push(g, 12, now, 12) {
					t.Fatal("overflow accepted")
				}
			case "expiry":
				if _, ok := s.Pop(g, now.Add(time.Second)); ok {
					t.Fatal("expired event delivered")
				}
			case "disconnect":
				s.Disconnect(g)
			}
			if _, ok := s.Pop(g, now); ok || s.Snapshot(g, 20, now) {
				t.Fatal("invalid generation recovered without reconnect")
			}
			next, ok := s.Begin()
			if !ok || next == g || !s.Snapshot(next, 20, now) {
				t.Fatal("reconnect failed")
			}
			s.Disconnect(g)
			if s.Push(g, 21, now, 99) || !s.Push(next, 21, now, 21) {
				t.Fatal("generation isolation failed")
			}
			if _, ok := s.Pop(g, now); ok {
				t.Fatal("old consumer admitted")
			}
			if value, ok := s.Pop(next, now); !ok || value != 21 {
				t.Fatal("new event not delivered")
			}
		})
	}
}

func TestBufferedStreamDuplicate(t *testing.T) {
	now := time.Unix(100, 0)
	s := NewBufferedStream[int](2, time.Second)
	g, _ := s.Begin()
	if !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) || s.Push(g, 11, now, 99) || !s.Push(g, 12, now, 12) {
		t.Fatal("duplicate corrupted sequence")
	}
	for _, want := range []int{11, 12} {
		if got, ok := s.Pop(g, now); !ok || got != want {
			t.Fatalf("want %d, got %d", want, got)
		}
	}
}
