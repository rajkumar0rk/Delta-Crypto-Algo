package marketdata

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func validEvent(t *testing.T, payload []byte) Event {
	t.Helper()
	now := time.Date(2026, 12, 16, 7, 0, 0, 0, time.UTC)
	event, err := NewEvent("delta", "ticker", "BTCUSD", 1, now, now, payload)
	if err != nil { t.Fatalf("NewEvent() error = %v", err) }
	return event
}

func TestNewEventRejectsMissingIdentityAndSequence(t *testing.T) {
	now := time.Now()
	cases := []struct{name, source, channel, symbol string; sequence uint64}{
		{"source", "", "ticker", "BTCUSD", 1},
		{"channel", "delta", "", "BTCUSD", 1},
		{"symbol", "delta", "ticker", "", 1},
		{"sequence", "delta", "ticker", "BTCUSD", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewEvent(tc.source, tc.channel, tc.symbol, tc.sequence, now, now, []byte(`{}`))
			if !errors.Is(err, ErrInvalidEnvelope) { t.Fatalf("error = %v, want ErrInvalidEnvelope", err) }
		})
	}
}

func TestNewEventRejectsInvalidAndTrailingJSON(t *testing.T) {
	now := time.Now()
	for _, payload := range [][]byte{[]byte(`{`), []byte(`{} {}`), []byte(`null true`)} {
		if _, err := NewEvent("delta", "ticker", "BTCUSD", 1, now, now, payload); !errors.Is(err, ErrInvalidEnvelope) {
			t.Fatalf("payload %q: error = %v, want ErrInvalidEnvelope", payload, err)
		}
	}
}

func TestNewEventEnforcesPayloadLimit(t *testing.T) {
	now := time.Now()
	payload := bytes.Repeat([]byte(" "), MaxPayloadBytes+1)
	if _, err := NewEvent("delta", "ticker", "BTCUSD", 1, now, now, payload); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("error = %v, want ErrPayloadTooLarge", err)
	}
}

func TestNewEventCopiesPayloadAndNormalizesTimes(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 30, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	payload := []byte(`{"price":123}`)
	event := validEvent(t, payload)
	payload[9] = '9'
	if string(event.Payload) != `{"price":123}` { t.Fatalf("payload aliased caller buffer: %s", event.Payload) }
	if event.EventTime.Location() != time.UTC || event.ReceivedAt.Location() != time.UTC {
		t.Fatal("timestamps must be normalized to UTC")
	}
	clone := event.Clone()
	clone.Payload[9] = '8'
	if string(event.Payload) != `{"price":123}` { t.Fatal("Clone payload aliases original") }
}
