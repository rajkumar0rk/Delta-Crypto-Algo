package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestStreamsIsolateSequenceAndRecovery(t *testing.T) {
	streams, err := NewStreams(2)
	if err != nil { t.Fatal(err) }
	a := StreamKey{Venue:"delta", Channel:"ticker", Symbol:"AAA"}
	b := StreamKey{Venue:"delta", Channel:"ticker", Symbol:"BBB"}
	if err := streams.Register(a, 10); err != nil { t.Fatal(err) }
	if err := streams.Register(b, 50); err != nil { t.Fatal(err) }
	if err := streams.Register(a, 1); !errors.Is(err, ErrInvalidConfig) { t.Fatalf("duplicate registration: %v", err) }
	if err := streams.Push(a, Event{Sequence:10, Payload:[]byte("a")}); err != nil { t.Fatal(err) }
	if err := streams.Push(b, Event{Sequence:50, Payload:[]byte("b")}); err != nil { t.Fatal(err) }
	if err := streams.Push(a, Event{Sequence:12, Payload:[]byte("gap")}); !errors.Is(err, ErrGap) { t.Fatalf("gap: %v", err) }
	if got, _ := streams.Drain(a); len(got) != 0 { t.Fatalf("gap left stale events: %+v", got) }
	if got, _ := streams.Drain(b); len(got) != 1 || string(got[0].Payload) != "b" { t.Fatalf("unrelated stream affected: %+v", got) }
	if err := streams.Recover(a, 20); err != nil { t.Fatal(err) }
	if err := streams.Push(a, Event{Sequence:21, Payload:[]byte("recovered")}); err != nil { t.Fatal(err) }
	if s, _ := streams.Stats(b); s.Desynchronized || s.Accepted != 1 { t.Fatalf("other feed state changed: %+v", s) }
}

func TestStreamsRejectUnknownAndMalformedKeys(t *testing.T) {
	streams, _ := NewStreams(1)
	for _, key := range []StreamKey{{}, {Venue:"delta", Channel:"ticker"}, {Venue:"delta", Symbol:"AAA"}} {
		if err := streams.Register(key, 1); !errors.Is(err, ErrInvalidStreamKey) { t.Fatalf("register %+v: %v", key, err) }
	}
	key := StreamKey{Venue:"delta", Channel:"ticker", Symbol:"AAA"}
	if err := streams.Push(key, Event{Sequence:1, Payload:[]byte("x")}); !errors.Is(err, ErrInvalidStreamKey) { t.Fatalf("unknown feed: %v", err) }
	if _, err := streams.Drain(key); !errors.Is(err, ErrInvalidStreamKey) { t.Fatalf("unknown drain: %v", err) }
	if _, err := streams.Stats(key); !errors.Is(err, ErrInvalidStreamKey) { t.Fatalf("unknown stats: %v", err) }
}

func TestStreamsConcurrentSameSequenceHasSingleAdmission(t *testing.T) {
	streams, _ := NewStreams(8)
	key := StreamKey{Venue:"delta", Channel:"trades", Symbol:"AAA"}
	if err := streams.Register(key, 7); err != nil { t.Fatal(err) }
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := streams.Push(key, Event{Sequence:7, Payload:[]byte("trade")}); err == nil {
				mu.Lock(); accepted++; mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 { t.Fatalf("accepted %d duplicates, want 1", accepted) }
	stats, err := streams.Stats(key)
	if err != nil || stats.Accepted != 1 || stats.RejectedStale != 23 { t.Fatalf("stats=%+v err=%v", stats, err) }
}
