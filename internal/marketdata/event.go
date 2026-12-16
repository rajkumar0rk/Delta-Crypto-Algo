package marketdata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const MaxPayloadBytes = 1 << 20

var (
	ErrInvalidEnvelope = errors.New("invalid market-data envelope")
	ErrPayloadTooLarge = errors.New("market-data payload exceeds limit")
)

// Event is a normalized, immutable-by-convention public market-data message.
// Sequence is scoped to (Source, Channel, Symbol); adapters must not compare
// sequence numbers across different stream keys.
type Event struct {
	Source      string          `json:"source"`
	Channel     string          `json:"channel"`
	Symbol      string          `json:"symbol"`
	Sequence    uint64          `json:"sequence"`
	EventTime   time.Time       `json:"event_time"`
	ReceivedAt  time.Time       `json:"received_at"`
	Payload     json.RawMessage `json:"payload"`
}

// NewEvent validates and defensively copies a normalized event. The caller
// retains ownership of payload and may safely reuse or mutate its buffer.
func NewEvent(source, channel, symbol string, sequence uint64, eventTime, receivedAt time.Time, payload []byte) (Event, error) {
	if source == "" || channel == "" || symbol == "" || sequence == 0 || eventTime.IsZero() || receivedAt.IsZero() {
		return Event{}, fmt.Errorf("%w: missing stream identity, sequence, or timestamp", ErrInvalidEnvelope)
	}
	if len(payload) == 0 {
		return Event{}, fmt.Errorf("%w: empty payload", ErrInvalidEnvelope)
	}
	if len(payload) > MaxPayloadBytes {
		return Event{}, ErrPayloadTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return Event{}, fmt.Errorf("%w: payload is not JSON: %v", ErrInvalidEnvelope, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return Event{}, fmt.Errorf("%w: trailing JSON value", ErrInvalidEnvelope)
	}
	return Event{
		Source: source, Channel: channel, Symbol: symbol, Sequence: sequence,
		EventTime: eventTime.UTC(), ReceivedAt: receivedAt.UTC(),
		Payload: append(json.RawMessage(nil), payload...),
	}, nil
}

// Clone returns a detached copy suitable for handing across goroutine boundaries.
func (e Event) Clone() Event {
	e.Payload = append(json.RawMessage(nil), e.Payload...)
	return e
}
