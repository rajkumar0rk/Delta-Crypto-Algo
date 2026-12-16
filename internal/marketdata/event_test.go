package marketdata

import (
	"errors"
	"testing"
	"time"
)

func TestNewEventNormalizesTimesAndCopiesPayload(t *testing.T) {
	exchange := time.Date(2026, 12, 16, 12, 0, 0, 0, time.FixedZone("exchange", 5*60*60+30*60))
	received := exchange.Add(time.Second)
	raw := []byte("quote")
	event, err := NewEvent(" delta ", " ticker ", "XAUUSD", 7, exchange, received, raw)
	if err != nil { t.Fatal(err) }
	if event.Venue != "delta" || event.Channel != "ticker" || event.Symbol != "XAUUSD" { t.Fatalf("unexpected identity: %+v", event) }
	if event.ExchangeAt.Location() != time.UTC || event.ReceivedAt.Location() != time.UTC { t.Fatal("timestamps were not normalized to UTC") }
	raw[0] = 'X'
	if string(event.Payload) != "quote" { t.Fatal("event aliases caller payload") }
	clone := event.Clone()
	clone.Payload[0] = 'Y'
	if string(event.Payload) != "quote" { t.Fatal("clone aliases original payload") }
}

func TestNewEventRejectsInvalidInput(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	cases := []struct{name string; venue, channel, symbol string; seq uint64; exchange, received time.Time; payload []byte; want error}{
		{"venue", "", "ticker", "BTCUSD", 1, now, now, []byte("x"), ErrInvalidEvent},
		{"channel", "delta", "", "BTCUSD", 1, now, now, []byte("x"), ErrInvalidEvent},
		{"symbol", "delta", "ticker", " ", 1, now, now, []byte("x"), ErrInvalidEvent},
		{"sequence", "delta", "ticker", "BTCUSD", 0, now, now, []byte("x"), ErrSequence},
		{"exchange time", "delta", "ticker", "BTCUSD", 1, time.Time{}, now, []byte("x"), ErrInvalidEvent},
		{"receive time", "delta", "ticker", "BTCUSD", 1, now, time.Time{}, []byte("x"), ErrInvalidEvent},
		{"payload", "delta", "ticker", "BTCUSD", 1, now, now, nil, ErrInvalidEvent},
		{"clock skew", "delta", "ticker", "BTCUSD", 1, now, now.Add(-6*time.Minute), []byte("x"), ErrInvalidEvent},
	}
	for _, tc := range cases { t.Run(tc.name, func(t *testing.T) {
		_, err := NewEvent(tc.venue, tc.channel, tc.symbol, tc.seq, tc.exchange, tc.received, tc.payload)
		if !errors.Is(err, tc.want) { t.Fatalf("got %v, want %v", err, tc.want) }
	}) }
}

func TestNewEventAcceptsReceiveTimeWithinClockSkewTolerance(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if _, err := NewEvent("delta", "ticker", "BTCUSD", 1, now, now.Add(-5*time.Minute), []byte("x")); err != nil { t.Fatal(err) }
}
