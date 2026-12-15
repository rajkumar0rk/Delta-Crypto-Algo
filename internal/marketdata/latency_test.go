package marketdata

import (
	"sync"
	"testing"
	"time"
)

func TestLatencyHistogramBucketsAndRejectsNegative(t *testing.T) {
	var h LatencyHistogram
	values := []time.Duration{
		0,
		100 * time.Microsecond,
		101 * time.Microsecond,
		100 * time.Millisecond,
		100*time.Millisecond + time.Nanosecond,
	}
	for _, value := range values {
		if err := h.Observe(value); err != nil {
			t.Fatalf("Observe(%s): %v", value, err)
		}
	}
	if err := h.Observe(-time.Nanosecond); err == nil {
		t.Fatal("negative latency was accepted")
	}
	got := h.Snapshot()
	if got.Count != uint64(len(values)) {
		t.Fatalf("count = %d, want %d", got.Count, len(values))
	}
	if got.Max != values[len(values)-1] {
		t.Fatalf("max = %s, want %s", got.Max, values[len(values)-1])
	}
	var bucketTotal uint64
	for _, count := range got.BucketCounts {
		bucketTotal += count
	}
	if bucketTotal != got.Count {
		t.Fatalf("bucket total = %d, count = %d", bucketTotal, got.Count)
	}
	if got.BucketCounts[0] != 2 || got.BucketCounts[len(got.BucketCounts)-1] != 1 {
		t.Fatalf("unexpected boundary buckets: %+v", got.BucketCounts)
	}
}

func TestLatencyHistogramConcurrentObservations(t *testing.T) {
	var h LatencyHistogram
	const workers, iterations = 12, 500
	var wg sync.WaitGroup
	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				if err := h.Observe(time.Duration(i%150) * time.Millisecond); err != nil {
					t.Errorf("Observe: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	got := h.Snapshot()
	want := uint64(workers * iterations)
	if got.Count != want {
		t.Fatalf("count = %d, want %d", got.Count, want)
	}
	var total uint64
	for _, count := range got.BucketCounts {
		total += count
	}
	if total != want {
		t.Fatalf("bucket total = %d, want %d", total, want)
	}
	if got.Max != 149*time.Millisecond {
		t.Fatalf("max = %s, want 149ms", got.Max)
	}
}
