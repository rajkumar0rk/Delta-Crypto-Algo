# M3 market-data ingress slice

This slice implements the in-process sequencing and bounded-ingress contract used by a future Delta public WebSocket adapter. It is deliberately transport-agnostic and does not claim to connect to an exchange.

## Contract
- A stream must be initialized from a trusted snapshot baseline before deltas are admitted.
- Only contiguous sequence numbers in the same connection epoch are queued.
- Duplicate and old events are classified separately; a gap or unexpected epoch latches the stream desynchronized.
- A desynchronized stream rejects further deltas until an operator/adapter supplies a strictly newer snapshot epoch.
- The FIFO has a fixed global capacity. Overflow drops the incoming event and latches that stream desynchronized; queued events are never silently treated as complete.
- Payloads are copied on admission and queue storage is cleared on drain. Queue and stream counts are bounded.

## Acceptance tests
Unit tests cover baseline admission, sequence continuity, duplicate/out-of-order classification, gap latching, epoch recovery, overflow, payload ownership, FIFO draining and concurrent access.

## Not included
No WebSocket transport, authentication/private channels, heartbeat scheduler, REST snapshot fetcher, persistence, replay file format or production/live trading integration is included in this slice.
