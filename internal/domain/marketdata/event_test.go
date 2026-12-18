package marketdata

import (
	"errors"
	"testing"
	"time"
)

func validEvent() Event {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	return Event{Venue:"delta-india", Channel:"ticker", Symbol:"BTCUSD", Sequence:1,
		ExchangeTime:now, ReceivedTime:now.Add(time.Millisecond), Payload:[]byte(`{"price":"1"}`)}
}

func TestEventValidateAcceptsCompleteEnvelope(t *testing.T) {
	if err := validEvent().Validate(); err != nil { t.Fatalf("valid event rejected: %v", err) }
}

func TestEventValidateRejectsMissingOrUnsafeFields(t *testing.T) {
	tests := []struct{name string; mutate func(*Event)}{
		{"missing venue", func(e *Event){e.Venue=""}},
		{"whitespace identifier", func(e *Event){e.Symbol="BTC USD"}},
		{"control identifier", func(e *Event){e.Channel="ticker\n"}},
		{"zero sequence", func(e *Event){e.Sequence=0}},
		{"missing exchange time", func(e *Event){e.ExchangeTime=time.Time{}}},
		{"missing receipt time", func(e *Event){e.ReceivedTime=time.Time{}}},
		{"empty payload", func(e *Event){e.Payload=nil}},
		{"oversized payload", func(e *Event){e.Payload=make([]byte, MaxPayloadBytes+1)}},
		{"invalid utf8", func(e *Event){e.Payload=[]byte{0xff}}},
	}
	for _, tt := range tests { t.Run(tt.name, func(t *testing.T){ e:=validEvent(); tt.mutate(&e); if err:=e.Validate(); !errors.Is(err, ErrInvalidEvent) { t.Fatalf("expected ErrInvalidEvent, got %v", err) } }) }
}

func TestEventCloneDetachesPayload(t *testing.T) {
	original:=validEvent()
	cloned:=original.Clone()
	cloned.Payload[0]='['
	if original.Payload[0]=='[' { t.Fatal("clone shares payload backing memory") }
}

func TestEventClonePreservesMetadata(t *testing.T) {
	e:=validEvent(); got:=e.Clone()
	if got.Venue!=e.Venue || got.Channel!=e.Channel || got.Symbol!=e.Symbol || got.Sequence!=e.Sequence || !got.ExchangeTime.Equal(e.ExchangeTime) || !got.ReceivedTime.Equal(e.ReceivedTime) {
		t.Fatal("clone changed envelope metadata")
	}
}
