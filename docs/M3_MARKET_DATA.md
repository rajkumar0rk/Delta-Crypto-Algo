# M3 market-data sequence admission

Streams are isolated by exact venue/channel/symbol. An authoritative snapshot is required before deltas. Only contiguous sequence numbers are accepted. A gap invalidates that stream while retaining its observed high-water mark, preventing stale snapshot rollback. Other streams remain independent.

This is a deterministic admission primitive, not a WebSocket client, protocol decoder, persistence layer or trading authorization. WebSocket lifecycle, bounded ingress, reconnect supervision and metrics remain separate M3 slices. Order execution is not enabled.
