// Package marketdata contains venue-neutral, fail-closed market-data contracts.
package marketdata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxPayloadBytes = 1 << 20

var ErrInvalidEvent = errors.New("invalid market-data event")

// Event is the normalized boundary between venue adapters and downstream consumers.
// Sequence is scoped by (Venue, Channel, Symbol); it is not globally comparable.
type Event struct {
	Venue       string
	Channel     string
	Symbol      string
	Sequence    uint64
	ExchangeAt  time.Time
	ReceivedAt  time.Time
	Payload     json.RawMessage
}

// Validate checks envelope invariants without interpreting venue-specific payload fields.
func (e Event) Validate() error {
	if !validToken(e.Venue, 64) || !validToken(e.Channel, 64) || !validToken(e.Symbol, 128) {
		return fmt.Errorf("%w: invalid venue, channel, or symbol", ErrInvalidEvent)
	}
	if e.Sequence == 0 {
		return fmt.Errorf("%w: sequence must be positive", ErrInvalidEvent)
	}
	if e.ExchangeAt.IsZero() || e.ReceivedAt.IsZero() {
		return fmt.Errorf("%w: both timestamps are required", ErrInvalidEvent)
	}
	if e.ExchangeAt.Location() == nil || e.ReceivedAt.Location() == nil {
		return fmt.Errorf("%w: invalid timestamp location", ErrInvalidEvent)
	}
	if len(e.Payload) == 0 || len(e.Payload) > MaxPayloadBytes || !utf8.Valid(e.Payload) {
		return fmt.Errorf("%w: payload is empty, oversized, or invalid UTF-8", ErrInvalidEvent)
	}
	decoder := json.NewDecoder(bytes.NewReader(e.Payload))
	var object map[string]json.RawMessage
	if err := decoder.Decode(&object); err != nil || object == nil {
		return fmt.Errorf("%w: payload must be a JSON object", ErrInvalidEvent)
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return fmt.Errorf("%w: trailing JSON value", ErrInvalidEvent)
	}
	return nil
}

// Clone returns an event whose mutable payload bytes do not alias the source.
func (e Event) Clone() Event {
	e.Payload = append(json.RawMessage(nil), e.Payload...)
	return e
}

func validToken(value string, max int) bool {
	return value != "" && len(value) <= max && strings.TrimSpace(value) == value &&
		!strings.ContainsAny(value, "\r\n\t") && utf8.ValidString(value)
}
