package marketdata

import (
	"bytes"
	"errors"
	"testing"
)

func TestDecodePublicMessagePreservesOpaquePayload(t *testing.T) {
	input := []byte(`{"type":"ticker","symbol":"XAUUSD","mark_price":"2034.25","sequence_no":17}`)
	got, err := DecodePublicMessage(input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != "ticker" || got.Symbol != "XAUUSD" || !bytes.Equal(got.Payload, input) {
		t.Fatalf("unexpected decoded message: %#v", got)
	}
	// The returned raw payload must not alias the caller's frame.
	input[0] = '!'
	if got.Payload[0] != '{' {
		t.Fatal("payload aliases caller memory")
	}
}

func TestDecodePublicMessageRejectsMalformedEnvelopes(t *testing.T) {
	cases := [][]byte{
		nil,
		[]byte(`null`),
		[]byte(`[]`),
		[]byte(`{}`),
		[]byte(`{"type":""}`),
		[]byte(`{"type":"ticker","symbol":42}`),
		[]byte(`{"type":"ticker"} {"type":"trades"}`),
		[]byte(`{"type":"ticker","symbol":"BAD SYMBOL"}`),
	}
	for _, input := range cases {
		if _, err := DecodePublicMessage(input); !errors.Is(err, ErrInvalidFrame) {
			t.Errorf("DecodePublicMessage(%q) error = %v, want ErrInvalidFrame", input, err)
		}
	}
}

func TestDecodePublicMessageEnforcesFrameLimit(t *testing.T) {
	input := append([]byte(`{"type":"ticker","data":"`), bytes.Repeat([]byte("x"), MaxPublicFrameBytes)...)
	input = append(input, []byte(`"}`)...)
	if _, err := DecodePublicMessage(input); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("got %v, want ErrFrameTooLarge", err)
	}
}

func TestDecodePublicMessageAllowsControlEnvelopeWithoutSymbol(t *testing.T) {
	got, err := DecodePublicMessage([]byte(`{"type":"subscriptions","channels":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != "subscriptions" || got.Symbol != "" {
		t.Fatalf("unexpected control message: %#v", got)
	}
}
