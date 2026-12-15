package marketdata

import (
	"sync"
	"testing"
)

func TestGatewayMetricsSnapshotAndQueuePeak(t *testing.T) {
	var metrics GatewayMetrics
	metrics.RecordReceived()
	metrics.RecordReceived()
	metrics.RecordDropped()
	metrics.RecordSequenceGap()
	metrics.RecordReconnect()
	metrics.RecordStale()
	metrics.SetQueueDepth(4)
	metrics.SetQueueDepth(2)
	metrics.SetQueueDepth(-1)

	got := metrics.Snapshot()
	if got.Received != 2 || got.Dropped != 1 || got.SequenceGaps != 1 ||
		got.Reconnects != 1 || got.StaleEvents != 1 {
		t.Fatalf("unexpected counters: %+v", got)
	}
	if got.QueueDepth != 0 || got.PeakQueueDepth != 4 {
		t.Fatalf("unexpected queue depths: %+v", got)
	}
}

func TestGatewayMetricsConcurrentUpdates(t *testing.T) {
	var metrics GatewayMetrics
	const workers, iterations = 16, 1000
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				metrics.RecordReceived()
				metrics.RecordDropped()
				metrics.RecordSequenceGap()
				metrics.RecordReconnect()
				metrics.RecordStale()
				metrics.SetQueueDepth(int64(j % 32))
			}
		}()
	}
	wg.Wait()

	got := metrics.Snapshot()
	want := uint64(workers * iterations)
	if got.Received != want || got.Dropped != want || got.SequenceGaps != want ||
		got.Reconnects != want || got.StaleEvents != want {
		t.Fatalf("lost concurrent counter updates: %+v", got)
	}
	if got.QueueDepth < 0 || got.PeakQueueDepth < 31 {
		t.Fatalf("invalid concurrent queue metrics: %+v", got)
	}
}
