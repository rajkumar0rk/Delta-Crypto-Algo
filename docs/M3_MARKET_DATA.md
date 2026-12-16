# M3 market-data event contract

The gateway normalizes public feed messages into a transport-neutral envelope before
queueing or dispatching them. Identity is venue + channel + exchange symbol; sequence
numbers are scoped to that stream and must be validated by the stream sequencer.
Exchange and local receive timestamps are retained separately and normalized to UTC.
Payload bytes are detached at ingress and when cloning for another consumer.

Ingress rejects missing identity, zero sequence, missing timestamps, empty payloads,
and receive timestamps more than five minutes earlier than exchange time. The five
minute tolerance is a defensive clock-skew sanity bound, not a latency SLO. This
contract does not claim exchange schema validation, sequence continuity, replay,
subscription management, or a connected WebSocket client.
