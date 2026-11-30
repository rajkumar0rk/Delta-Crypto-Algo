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
