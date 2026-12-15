package marketdata

import (
	"errors"
	"sync/atomic"
	"time"
)

// LatencyBuckets are inclusive upper bounds for gateway processing latency.
// The final bucket counts observations above the largest bound as well.
var LatencyBuckets = [...]time.Duration{
	100 * time.Microsecond,
	250 * time.Microsecond,
	500 * time.Microsecond,
	time.Millisecond,
	2 * time.Millisecond,
	5 * time.Millisecond,
	10 * time.Millisecond,
	25 * time.Millisecond,
	50 * time.Millisecond,
	100 * time.Millisecond,
}

// LatencyHistogram is a fixed-memory, lock-free histogram suitable for hot paths.
// It records durations only; it never stores event or instrument identifiers.
type LatencyHistogram struct {
	buckets [len(LatencyBuckets) + 1]atomic.Uint64
	count   atomic.Uint64
	sumNS   atomic.Uint64
	maxNS   atomic.Uint64
}

// Observe records a non-negative processing duration. Negative values are rejected.
func (h *LatencyHistogram) Observe(d time.Duration) error {
	if d < 0 {
		return errors.New("marketdata: negative latency")
	}
	ns := uint64(d)
	h.count.Add(1)
	h.sumNS.Add(ns)
	for max := h.maxNS.Load(); ns > max; max = h.maxNS.Load() {
		if h.maxNS.CompareAndSwap(max, ns) {
			break
		}
	}
	for i, bound := range LatencyBuckets {
		if d <= bound {
			h.buckets[i].Add(1)
			return nil
		}
	}
	h.buckets[len(LatencyBuckets)].Add(1)
	return nil
}

// LatencySnapshot is a detached cumulative view. Bucket counts are mutually exclusive.
type LatencySnapshot struct {
	Count       uint64
	Sum         time.Duration
	Max         time.Duration
	BucketCounts [len(LatencyBuckets) + 1]uint64
}

// Snapshot returns a point-in-time approximation safe during concurrent observations.
func (h *LatencyHistogram) Snapshot() LatencySnapshot {
	s := LatencySnapshot{
		Count: h.count.Load(),
		Sum: time.Duration(h.sumNS.Load()),
		Max: time.Duration(h.maxNS.Load()),
	}
	for i := range h.buckets {
		s.BucketCounts[i] = h.buckets[i].Load()
	}
	return s
}
