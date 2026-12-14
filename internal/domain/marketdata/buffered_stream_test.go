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

func TestBufferedStreamHealth(t *testing.T) {
	now := time.Unix(100, 0)
	s := NewBufferedStream[int](1, time.Second)
	old, _ := s.Begin()
	g, _ := s.Begin()
	if !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) {
		t.Fatal("setup failed")
	}
	if ready, _, _ := s.Health(old, now.Add(time.Hour)); ready {
		t.Fatal("superseded generation healthy")
	}
	if ready, depth, overflows := s.Health(g, now); !ready || depth != 1 || overflows != 0 {
		t.Fatal("incorrect healthy queue metrics")
	}
	if ready, depth, _ := s.Health(g, now.Add(time.Second)); ready || depth != 0 {
		t.Fatal("expiry did not clear backlog")
	}
	if s.Snapshot(g, 20, now) {
		t.Fatal("expired generation recovered")
	}
	g, _ = s.Begin()
	if !s.Snapshot(g, 20, now) || !s.Push(g, 21, now, 21) || s.Push(g, 22, now, 22) {
		t.Fatal("overflow setup failed")
	}
	if ready, depth, overflows := s.Health(g, now); ready || depth != 0 || overflows != 1 {
		t.Fatal("incorrect overflow metrics")
	}
}

// A fresh tail must not hide an expired head or permit partial replay.
func TestBufferedStreamExpiredBacklog(t *testing.T) {
	now := time.Unix(100, 0)
	s := NewBufferedStream[int](3, time.Second)
	g, _ := s.Begin()
	if !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) || !s.Push(g, 12, now.Add(750*time.Millisecond), 12) {
		t.Fatal("setup failed")
	}
	if value, ok := s.Pop(g, now.Add(time.Second)); ok || value != 0 {
		t.Fatal("expired backlog delivered")
	}
	if ready, depth, _ := s.Health(g, now.Add(time.Second)); ready || depth != 0 {
		t.Fatal("expired backlog did not invalidate stream")
	}
	if s.Snapshot(g, 20, now.Add(time.Second)) {
		t.Fatal("expired generation recovered without reconnect")
	}
}

func TestBufferedStreamBacklogAdmissionAndHealth(t *testing.T) {
	now := time.Unix(100, 0)
	for _, operation := range []string{"health", "push"} {
		t.Run(operation, func(t *testing.T) {
			s := NewBufferedStream[int](4, time.Second)
			g, _ := s.Begin()
			if !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) || !s.Push(g, 12, now.Add(750*time.Millisecond), 12) {
				t.Fatal("setup failed")
			}
			if ready, depth, _ := s.Health(g, now.Add(999*time.Millisecond)); !ready || depth != 2 {
				t.Fatal("fresh backlog rejected")
			}
			expiry := now.Add(time.Second)
			if operation == "push" && s.Push(g, 13, expiry, 13) {
				t.Fatal("push accepted with expired backlog")
			}
			if ready, depth, _ := s.Health(g, expiry); ready || depth != 0 {
				t.Fatal("expired backlog reported healthy")
			}
			if s.Snapshot(g, 20, expiry) {
				t.Fatal("expired generation recovered without reconnect")
			}
		})
	}
}

func TestBufferedStreamZeroReceiptInvalidatesBeforeSequenceAdmission(t *testing.T) {
	// A pre-epoch clock makes the zero time appear to be a forward timestamp.
	now := time.Time{}.Add(-time.Millisecond)
	s := NewBufferedStream[int](2, time.Second)
	g, _ := s.Begin()
	if !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) {
		t.Fatal("setup failed")
	}
	if s.Push(g, 11, time.Time{}, 99) {
		t.Fatal("zero receipt accepted")
	}
	if ready, depth, _ := s.Health(g, now); ready || depth != 0 {
		t.Fatal("invalid duplicate receipt did not invalidate backlog")
	}
	if s.Snapshot(g, 20, now) {
		t.Fatal("invalid generation recovered without reconnect")
	}
}

func TestBufferedStreamCumulativeCounters(t *testing.T) {
	now := time.Unix(100, 0)
	s := NewBufferedStream[int](1, time.Second)
	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 5, now) || !s.Push(g, 6, now, 6) {
		t.Fatal("initial admission failed")
	}
	if s.Push(g, 8, now, 8) {
		t.Fatal("sequence gap accepted")
	}
	g, ok = s.Begin()
	if !ok || !s.Snapshot(g, 20, now) || !s.Push(g, 21, now, 21) {
		t.Fatal("recovery admission failed")
	}
	s.Disconnect(g)
	snapshots, events, invalidations := s.Counters()
	if snapshots != 2 || events != 2 || invalidations != 1 {
		t.Fatalf("unexpected cumulative counters: snapshots=%d events=%d invalidations=%d", snapshots, events, invalidations)
	}
}


func TestBufferedStreamMetricsIncludeQueueOverflow(t *testing.T) {
	now := time.Unix(100, 0)
	s := NewBufferedStream[int](1, time.Second)
	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) {
		t.Fatal("initial admission failed")
	}
	if s.Push(g, 12, now, 12) {
		t.Fatal("overflow event accepted")
	}

	metrics := s.Metrics()
	if metrics.AcceptedSnapshots != 1 || metrics.AcceptedEvents != 1 {
		t.Fatalf("unexpected admission metrics: %+v", metrics)
	}
	if metrics.Invalidations != 1 || metrics.QueueOverflows != 1 {
		t.Fatalf("overflow diagnostics missing: %+v", metrics)
	}
	if metrics.QueueDepth != 0 || metrics.Ready {
		t.Fatalf("overflow did not clear and invalidate stream: %+v", metrics)
	}

	// Metrics are cumulative across recovery, while queue depth/readiness are
	// current-generation state.
	next, ok := s.Begin()
	if !ok || !s.Snapshot(next, 20, now) || !s.Push(next, 21, now, 21) {
		t.Fatal("recovery admission failed")
	}
	metrics = s.Metrics()
	if metrics.AcceptedSnapshots != 2 || metrics.AcceptedEvents != 2 ||
		metrics.Invalidations != 1 || metrics.QueueOverflows != 1 ||
		metrics.QueueDepth != 1 || !metrics.Ready {
		t.Fatalf("unexpected post-recovery metrics: %+v", metrics)
	}
}


func TestBufferedStreamMaxQueueDepthIsCumulativeAcrossRecovery(t *testing.T) {
	now := time.Unix(200, 0)
	s := NewBufferedStream[int](3, time.Second)
	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 1, now) ||
		!s.Push(g, 2, now, 2) || !s.Push(g, 3, now, 3) {
		t.Fatal("initial stream setup failed")
	}
	if got := s.Metrics().MaxQueueDepth; got != 2 {
		t.Fatalf("want high-water depth 2, got %d", got)
	}
	if _, ok := s.Pop(g, now); !ok {
		t.Fatal("expected first event")
	}
	if !s.Push(g, 4, now, 4) {
		t.Fatal("expected queue refill")
	}
	if got := s.Metrics().MaxQueueDepth; got != 2 {
		t.Fatalf("high-water depth must not fall after consumption, got %d", got)
	}
	s.Disconnect(g)
	next, ok := s.Begin()
	if !ok || !s.Snapshot(next, 10, now) || !s.Push(next, 11, now, 11) {
		t.Fatal("recovery setup failed")
	}
	metrics := s.Metrics()
	if metrics.QueueDepth != 1 || metrics.MaxQueueDepth != 2 {
		t.Fatalf("current depth and cumulative high-water mark diverged: %+v", metrics)
	}
}


func TestBufferedStreamSequenceGapMetricIsCumulativeAcrossRecovery(t *testing.T) {
	now := time.Unix(300, 0)
	s := NewBufferedStream[int](2, time.Second)

	g, ok := s.Begin()
	if !ok || !s.Snapshot(g, 10, now) || !s.Push(g, 11, now, 11) {
		t.Fatal("initial stream setup failed")
	}
	if s.Push(g, 13, now, 13) {
		t.Fatal("sequence gap was accepted")
	}
	if got := s.Metrics().SequenceGaps; got != 1 {
		t.Fatalf("want one sequence gap, got %d", got)
	}

	next, ok := s.Begin()
	if !ok || !s.Snapshot(next, 20, now) || !s.Push(next, 21, now, 21) {
		t.Fatal("recovery setup failed")
	}
	if got := s.Metrics().SequenceGaps; got != 1 {
		t.Fatalf("sequence gap counter reset after reconnect: %d", got)
	}
}
