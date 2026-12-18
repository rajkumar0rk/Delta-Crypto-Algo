// Package marketdata defines the validated, venue-neutral market event boundary.
package marketdata

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxPayloadBytes = 1 << 20

var ErrInvalidEvent = errors.New("invalid market-data event")

// Event is an immutable-by-convention envelope. Payload is copied at the
// boundary so callers cannot mutate bytes retained by downstream consumers.
type Event struct {
	Venue            string
	Channel          string
	Symbol           string
	Sequence         uint64
	ExchangeTime     time.Time
	ReceivedTime     time.Time
	Payload          []byte
}

func (e Event) Validate() error {
	if !validIdentifier(e.Venue) || !validIdentifier(e.Channel) || !validIdentifier(e.Symbol) {
		return fmt.Errorf("%w: venue, channel and symbol are required identifiers", ErrInvalidEvent)
	}
	if e.Sequence == 0 {
		return fmt.Errorf("%w: sequence must be positive", ErrInvalidEvent)
	}
	if e.ExchangeTime.IsZero() || e.ReceivedTime.IsZero() {
		return fmt.Errorf("%w: exchange and receipt timestamps are required", ErrInvalidEvent)
	}
	if len(e.Payload) == 0 || len(e.Payload) > MaxPayloadBytes || !utf8.Valid(e.Payload) {
		return fmt.Errorf("%w: payload must be non-empty UTF-8 and at most %d bytes", ErrInvalidEvent, MaxPayloadBytes)
	}
	return nil
}

// Clone returns a detached event suitable for handing across goroutine
// boundaries. The time values and scalar fields are immutable value types.
func (e Event) Clone() Event {
	e.Payload = append([]byte(nil), e.Payload...)
	return e
}

func validIdentifier(value string) bool {
	if value == "" || len(value) > 128 || strings.TrimSpace(value) != value || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
