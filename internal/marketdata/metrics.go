// Package marketdata contains transport-independent market-data gateway primitives.
package marketdata

import "sync/atomic"

// GatewayMetrics records bounded, low-cardinality gateway health signals.
// It deliberately contains no product, account, credential, or payload data.
type GatewayMetrics struct {
	received    atomic.Uint64
	dropped     atomic.Uint64
	gaps        atomic.Uint64
	reconnects  atomic.Uint64
	stale       atomic.Uint64
	queueDepth  atomic.Int64
	peakDepth   atomic.Int64
}

// MetricsSnapshot is an immutable point-in-time view of gateway counters.
type MetricsSnapshot struct {
	Received       uint64
	Dropped        uint64
	SequenceGaps   uint64
	Reconnects     uint64
	StaleEvents    uint64
	QueueDepth     int64
	PeakQueueDepth int64
}

// RecordReceived records one accepted market-data event.
func (m *GatewayMetrics) RecordReceived() { m.received.Add(1) }

// RecordDropped records an event rejected by a bounded downstream queue.
func (m *GatewayMetrics) RecordDropped() { m.dropped.Add(1) }

// RecordSequenceGap records one detected discontinuity.
func (m *GatewayMetrics) RecordSequenceGap() { m.gaps.Add(1) }

// RecordReconnect records one completed transport reconnect.
func (m *GatewayMetrics) RecordReconnect() { m.reconnects.Add(1) }

// RecordStale records one event rejected by freshness validation.
func (m *GatewayMetrics) RecordStale() { m.stale.Add(1) }

// SetQueueDepth publishes the current non-negative queue depth and its lifetime peak.
func (m *GatewayMetrics) SetQueueDepth(depth int64) {
	if depth < 0 {
		depth = 0
	}
	m.queueDepth.Store(depth)
	for peak := m.peakDepth.Load(); depth > peak; peak = m.peakDepth.Load() {
		if m.peakDepth.CompareAndSwap(peak, depth) {
			break
		}
	}
}

// Snapshot returns counters without exposing mutable internal state.
func (m *GatewayMetrics) Snapshot() MetricsSnapshot {
	return MetricsSnapshot{
		Received:       m.received.Load(),
		Dropped:        m.dropped.Load(),
		SequenceGaps:   m.gaps.Load(),
		Reconnects:     m.reconnects.Load(),
		StaleEvents:    m.stale.Load(),
		QueueDepth:     m.queueDepth.Load(),
		PeakQueueDepth: m.peakDepth.Load(),
	}
}
