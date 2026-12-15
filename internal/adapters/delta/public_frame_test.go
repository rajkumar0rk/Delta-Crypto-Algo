package delta

import (
	"bytes"
	"errors"
	"testing"
)

func TestDecodePublicFrameValidMarketAndControlMessages(t *testing.T) {
	cases := []struct {
		name, input, typ, symbol string
	}{
		{"market", `{"type":"ticker","symbol":"BTCUSD","payload":{"mark_price":"100"}}`, "ticker", "BTCUSD"},
		{"control", `{"type":"heartbeat","payload":{"ts":123}}`, "heartbeat", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodePublicFrame([]byte(tc.input))
			if err != nil { t.Fatal(err) }
			if got.Type != tc.typ || got.Symbol != tc.symbol { t.Fatalf("got %+v", got) }
		})
	}
}

func TestDecodePublicFrameRejectsMalformedOrAmbiguousEnvelope(t *testing.T) {
	cases := []string{
		"", "[]", `{"type":"ticker"} trailing`,
		`{"type":"ticker","type":"heartbeat"}`,
		`{"type":1}`, `{"type":"ticker","symbol":null}`,
		`{"type":"ticker","symbol":"BTC/USD"}`,
		`{"type":" "}`, `{"symbol":"BTCUSD"}`,
	}
	for _, input := range cases {
		if _, err := DecodePublicFrame([]byte(input)); !errors.Is(err, ErrInvalidPublicFrame) {
			t.Errorf("input %q: got %v", input, err)
		}
	}
}

func TestDecodePublicFrameEnforcesLimit(t *testing.T) {
	input := bytes.Repeat([]byte(" "), MaxPublicFrameBytes+1)
	if _, err := DecodePublicFrame(input); !errors.Is(err, ErrPublicFrameTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestDecodePublicFramePayloadDoesNotAliasInput(t *testing.T) {
	input := []byte(`{"type":"ticker","symbol":"BTCUSD","payload":{"price":123}}`)
	got, err := DecodePublicFrame(input)
	if err != nil { t.Fatal(err) }
	before := append([]byte(nil), got.Payload...)
	for i := range input { input[i] = 'x' }
	if !bytes.Equal(got.Payload, before) {
		t.Fatalf("payload aliased input: got %q want %q", got.Payload, before)
	}
}
