package marketdata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
)

const MaxPublicFrameBytes = 1 << 20

var (
	ErrFrameTooLarge = errors.New("market-data frame exceeds size limit")
	ErrInvalidFrame = errors.New("invalid public market-data frame")
)

// PublicMessage is a validated envelope. Payload is copied from the input and
// intentionally left opaque because Delta channel payloads have different schemas.
type PublicMessage struct {
	Type    string
	Symbol  string
	Payload json.RawMessage
}

// DecodePublicMessage validates a single bounded JSON object without assuming
// product-specific price, quantity, or timestamp units.
func DecodePublicMessage(frame []byte) (PublicMessage, error) {
	if len(frame) == 0 {
		return PublicMessage{}, ErrInvalidFrame
	}
	if len(frame) > MaxPublicFrameBytes {
		return PublicMessage{}, ErrFrameTooLarge
	}

	decoder := json.NewDecoder(bytes.NewReader(frame))
	var fields map[string]json.RawMessage
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		return PublicMessage{}, ErrInvalidFrame
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return PublicMessage{}, ErrInvalidFrame
	}

	var typ string
	if raw, ok := fields["type"]; !ok || json.Unmarshal(raw, &typ) != nil || !validFrameToken(typ, 64) {
		return PublicMessage{}, fmt.Errorf("%w: missing or invalid type", ErrInvalidFrame)
	}
	var symbol string
	if raw, ok := fields["symbol"]; ok {
		if err := json.Unmarshal(raw, &symbol); err != nil || (symbol != "" && !validFrameToken(symbol, maxSymbolLength)) {
			return PublicMessage{}, fmt.Errorf("%w: invalid symbol", ErrInvalidFrame)
		}
	}
	payload := append(json.RawMessage(nil), frame...)
	return PublicMessage{Type: typ, Symbol: symbol, Payload: payload}, nil
}

func validFrameToken(value string, max int) bool {
	if value == "" || len(value) > max || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
