// Package marketdata defines transport-neutral contracts for normalized public market events.
package marketdata

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidEvent = errors.New("invalid market-data event")
	ErrInvalidPayload = errors.New("invalid market-data payload")
)

// Event is an immutable-by-convention envelope. Use NewEvent and Clone at
// ownership boundaries so callers cannot mutate a published payload.
type Event struct {
	Venue       string
	Channel     string
	Symbol      string
	Sequence    uint64
	ExchangeAt  time.Time
	ReceivedAt  time.Time
	Payload     json.RawMessage
}

// NewEvent validates and copies an event before it crosses a subsystem boundary.
func NewEvent(event Event) (Event, error) {
	event.Venue = strings.TrimSpace(event.Venue)
	event.Channel = strings.TrimSpace(event.Channel)
	event.Symbol = strings.TrimSpace(event.Symbol)
	if event.Venue == "" || event.Channel == "" || event.Symbol == "" || event.Sequence == 0 {
		return Event{}, fmt.Errorf("%w: venue, channel, symbol and positive sequence are required", ErrInvalidEvent)
	}
	if event.ExchangeAt.IsZero() || event.ReceivedAt.IsZero() {
		return Event{}, fmt.Errorf("%w: exchange and receive timestamps are required", ErrInvalidEvent)
	}
	if len(event.Payload) == 0 || !json.Valid(event.Payload) {
		return Event{}, fmt.Errorf("%w: payload must contain one valid JSON value", ErrInvalidPayload)
	}
	event.ExchangeAt = event.ExchangeAt.UTC()
	event.ReceivedAt = event.ReceivedAt.UTC()
	event.Payload = append(json.RawMessage(nil), event.Payload...)
	return event, nil
}

// Clone returns a detached copy suitable for delivery to another subscriber.
func (event Event) Clone() Event {
	event.Payload = append(json.RawMessage(nil), event.Payload...)
	return event
}
