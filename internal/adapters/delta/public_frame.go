// Package delta provides public, read-only Delta Exchange India adapters.
package delta

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const MaxPublicFrameBytes = 1 << 20

var (
	ErrInvalidPublicFrame = errors.New("invalid public websocket frame")
	ErrPublicFrameTooLarge = errors.New("public websocket frame exceeds size limit")
)

// PublicFrame is a detached, validated envelope from an unauthenticated feed.
// Payload is copied so callers may safely retain it after the input buffer is reused.
type PublicFrame struct {
	Type string
	Symbol string
	Payload json.RawMessage
}

// DecodePublicFrame validates one JSON object and rejects duplicate envelope
// keys, trailing documents and oversized frames. Control messages may omit symbol.
func DecodePublicFrame(input []byte) (PublicFrame, error) {
	var out PublicFrame
	if len(input) == 0 {
		return out, fmt.Errorf("%w: empty frame", ErrInvalidPublicFrame)
	}
	if len(input) > MaxPublicFrameBytes {
		return out, ErrPublicFrameTooLarge
	}

	dec := json.NewDecoder(bytes.NewReader(input))
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return out, fmt.Errorf("%w: expected object", ErrInvalidPublicFrame)
	}
	seen := make(map[string]struct{}, 4)
	var rawType, rawSymbol, rawPayload json.RawMessage
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return out, fmt.Errorf("%w: invalid key", ErrInvalidPublicFrame)
		}
		key, ok := keyToken.(string)
		if !ok {
			return out, ErrInvalidPublicFrame
		}
		if _, duplicate := seen[key]; duplicate {
			return out, fmt.Errorf("%w: duplicate field %q", ErrInvalidPublicFrame, key)
		}
		seen[key] = struct{}{}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return out, fmt.Errorf("%w: invalid field %q", ErrInvalidPublicFrame, key)
		}
		switch key {
		case "type":
			rawType = value
		case "symbol":
			rawSymbol = value
		case "payload":
			rawPayload = value
		}
	}
	if _, err := dec.Token(); err != nil {
		return out, fmt.Errorf("%w: unterminated object", ErrInvalidPublicFrame)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return out, fmt.Errorf("%w: trailing data", ErrInvalidPublicFrame)
	}

	if len(rawType) == 0 || json.Unmarshal(rawType, &out.Type) != nil || strings.TrimSpace(out.Type) == "" {
		return PublicFrame{}, fmt.Errorf("%w: missing or invalid type", ErrInvalidPublicFrame)
	}
	if len(rawSymbol) != 0 {
		if json.Unmarshal(rawSymbol, &out.Symbol) != nil || !validPublicSymbol(out.Symbol) {
			return PublicFrame{}, fmt.Errorf("%w: invalid symbol", ErrInvalidPublicFrame)
		}
	}
	out.Payload = append(json.RawMessage(nil), rawPayload...)
	return out, nil
}

func validPublicSymbol(symbol string) bool {
	if symbol == "" || len(symbol) > 128 {
		return false
	}
	for _, r := range symbol {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
			!(r >= '0' && r <= '9') && r != '_' && r != '-' && r != '.' {
			return false
		}
	}
	return true
}
