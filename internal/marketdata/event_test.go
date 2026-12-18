package marketdata

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func validEvent() Event {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	return Event{
		Venue: "delta_india", Channel: "ticker", Symbol: "BTCUSD", Sequence: 1,
		ExchangeAt: now, ReceivedAt: now.Add(time.Millisecond),
		Payload: json.RawMessage(`{"mark_price":"90000"}`),
	}
}

func TestEventValidateAcceptsNormalizedEvent(t *testing.T) {
	if err := validEvent().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEventValidateRejectsInvalidEnvelope(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Event)
	}{
		{"empty venue", func(e *Event) { e.Venue = "" }},
		{"whitespace token", func(e *Event) { e.Symbol = " BTCUSD" }},
		{"zero sequence", func(e *Event) { e.Sequence = 0 }},
		{"missing exchange time", func(e *Event) { e.ExchangeAt = time.Time{} }},
		{"missing receive time", func(e *Event) { e.ReceivedAt = time.Time{} }},
		{"empty payload", func(e *Event) { e.Payload = nil }},
		{"array payload", func(e *Event) { e.Payload = json.RawMessage(`[]`) }},
		{"scalar payload", func(e *Event) { e.Payload = json.RawMessage(`42`) }},
		{"trailing value", func(e *Event) { e.Payload = json.RawMessage(`{} {}`) }},
		{"malformed trailing bytes", func(e *Event) { e.Payload = json.RawMessage(`{} garbage`) }},
		{"invalid json", func(e *Event) { e.Payload = json.RawMessage(`{`) }},
		{"oversized payload", func(e *Event) {
			e.Payload = json.RawMessage(`{"x":"` + strings.Repeat("a", MaxPayloadBytes) + `"}`)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := validEvent()
			tc.edit(&e)
			if err := e.Validate(); !errors.Is(err, ErrInvalidEvent) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestEventCloneIsolatesPayload(t *testing.T) {
	original := validEvent()
	cloned := original.Clone()
	cloned.Payload[2] = 'x'
	if string(original.Payload) == string(cloned.Payload) {
		t.Fatal("clone payload aliases original")
	}
	if err := original.Validate(); err != nil {
		t.Fatalf("original mutated: %v", err)
	}
}

func TestEventCloneHandlesNilPayload(t *testing.T) {
	if got := (Event{}).Clone(); got.Payload != nil {
		t.Fatal("nil payload must remain nil")
	}
}
