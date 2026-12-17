package marketdata

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func validEvent() Event {
	return Event{
		Venue: " delta-india ", Channel: " trades ", Symbol: " BTCUSD ",
		Sequence: 1,
		ExchangeAt: time.Date(2026, 12, 17, 0, 0, 0, 0, time.FixedZone("exchange", 5*60*60+30*60)),
		ReceivedAt: time.Date(2026, 12, 16, 18, 30, 1, 0, time.UTC),
		Payload: json.RawMessage(`{"price":"100"}`),
	}
}

func TestNewEventNormalizesAndOwnsPayload(t *testing.T) {
	input := validEvent()
	got, err := NewEvent(input)
	if err != nil { t.Fatal(err) }
	if got.Venue != "delta-india" || got.Channel != "trades" || got.Symbol != "BTCUSD" {
		t.Fatalf("identifiers not normalized: %+v", got)
	}
	if got.ExchangeAt.Location() != time.UTC || got.ReceivedAt.Location() != time.UTC {
		t.Fatal("timestamps must be normalized to UTC")
	}
	input.Payload[2] = 'X'
	if string(got.Payload) != `{"price":"100"}` {
		t.Fatalf("constructor retained caller payload: %s", got.Payload)
	}
}

func TestNewEventRejectsMissingIdentitySequenceAndTimestamps(t *testing.T) {
	tests := map[string]func(*Event){
		"venue": func(e *Event) { e.Venue = " " },
		"channel": func(e *Event) { e.Channel = "" },
		"symbol": func(e *Event) { e.Symbol = "" },
		"sequence": func(e *Event) { e.Sequence = 0 },
		"exchange timestamp": func(e *Event) { e.ExchangeAt = time.Time{} },
		"receive timestamp": func(e *Event) { e.ReceivedAt = time.Time{} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			event := validEvent()
			mutate(&event)
			if _, err := NewEvent(event); !errors.Is(err, ErrInvalidEvent) {
				t.Fatalf("expected ErrInvalidEvent, got %v", err)
			}
		})
	}
}

func TestNewEventRejectsInvalidJSON(t *testing.T) {
	for _, payload := range []json.RawMessage{nil, {}, []byte(`{"price":`)} {
		event := validEvent()
		event.Payload = payload
		if _, err := NewEvent(event); !errors.Is(err, ErrInvalidPayload) {
			t.Fatalf("payload %q: expected ErrInvalidPayload, got %v", payload, err)
		}
	}
}

func TestCloneDetachesPayload(t *testing.T) {
	event, err := NewEvent(validEvent())
	if err != nil { t.Fatal(err) }
	clone := event.Clone()
	clone.Payload[2] = 'X'
	if string(event.Payload) != `{"price":"100"}` {
		t.Fatalf("clone mutated original payload: %s", event.Payload)
	}
}
