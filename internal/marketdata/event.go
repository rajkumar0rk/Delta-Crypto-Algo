package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidEvent = errors.New("invalid market data event")
	ErrSequence     = errors.New("market data sequence must be positive")
)

// Event is the transport-neutral envelope emitted by a public market-data feed.
// Payload is an opaque, immutable-by-contract copy of the venue message.
type Event struct {
	Venue       string
	Channel     string
	Symbol      string
	Sequence    uint64
	ExchangeAt  time.Time
	ReceivedAt  time.Time
	Payload     []byte
}

// NewEvent validates and detaches an incoming event from the caller's buffer.
// Timestamps are normalized to UTC; exchange and receive times must be present.
func NewEvent(venue, channel, symbol string, sequence uint64, exchangeAt, receivedAt time.Time, payload []byte) (Event, error) {
	venue, channel, symbol = strings.TrimSpace(venue), strings.TrimSpace(channel), strings.TrimSpace(symbol)
	if venue == "" || channel == "" || symbol == "" || exchangeAt.IsZero() || receivedAt.IsZero() || len(payload) == 0 {
		return Event{}, ErrInvalidEvent
	}
	if sequence == 0 {
		return Event{}, ErrSequence
	}
	if receivedAt.Before(exchangeAt.Add(-5 * time.Minute)) {
		return Event{}, fmt.Errorf("%w: receive time precedes exchange time beyond tolerance", ErrInvalidEvent)
	}
	return Event{
		Venue: venue, Channel: channel, Symbol: symbol, Sequence: sequence,
		ExchangeAt: exchangeAt.UTC(), ReceivedAt: receivedAt.UTC(),
		Payload: append([]byte(nil), payload...),
	}, nil
}

// Clone returns a detached event suitable for handing to another consumer.
func (e Event) Clone() Event {
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}
