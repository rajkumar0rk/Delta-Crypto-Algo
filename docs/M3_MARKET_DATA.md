# M3 market data gateway — sequence admission

Initial transport-independent slice: one sequence tracker per independently
sequenced stream. A validated snapshot establishes the baseline; contiguous
updates advance it, duplicates and older updates are discarded, and forward
gaps or disconnects invalidate it. Recovery requires a new validated snapshot.
The gap counter is cumulative across recovery. State is synchronized and uses
constant memory. No UI changes or trading authorization are introduced.

Acceptance cases: deterministic replay of duplicate, out-of-order, missing,
post-disconnect and post-snapshot events; unsigned sequence wrap is rejected.
This primitive is only suitable for channels with documented contiguous
sequence numbers. Venue-specific snapshot validation, connection generation
isolation, subscription transport, bounded queues and reconnect orchestration
remain to be implemented. No exchange connectivity or live credentials.
Tests are included; execution and CI have not yet been verified.

Bounded FIFO primitive: capacity is validated before allocation; overflow clears
all queued events and rejects further admission until explicit recovery. Queue
metrics expose depth and cumulative overflow count. The caller must stop the
old generation and recover a snapshot before resetting; transport integration
is pending. Regression tests cover FIFO wrap, overflow, reset and invalid
capacity. No UI or trading permission changes. CI execution pending.


Sequence observability also separates rejected duplicate events, stale/out-of-order
events and forward gaps. These cumulative counters survive snapshot recovery and
are exposed through the stream's diagnostic metrics; they are not readiness or
trading authorization signals. Regression tests assert each category and counter
persistence across recovery.
