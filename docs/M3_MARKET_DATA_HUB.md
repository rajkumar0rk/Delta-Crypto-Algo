# M3 bounded market-data fan-out

The in-process hub validates timestamped events and fans them out to bounded
subscriber queues. Publishing does not wait for consumer speed. Every subscriber
receives independent payload storage.

If a subscriber queue fills, that subscriber is detached and its channel is
closed after preserving buffered events. Publish returns ErrQueueFull when any
subscriber overflows. Other subscribers continue receiving events. Consumers
must treat channel closure as a feed discontinuity and recover from an
authoritative snapshot/replay before using that stream again.

The package is transport-neutral: it does not open sockets, authenticate, place
orders, or enable live trading. Venue adapters must validate exchange sequence
continuity before publishing.
