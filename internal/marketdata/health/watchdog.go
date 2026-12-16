package health

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	ErrInvalidStream = errors.New("market data stream identity is required")
	ErrInvalidTime   = errors.New("market data timestamp is invalid")
	ErrInvalidAge    = errors.New("maximum heartbeat age must be positive")
	ErrUnknownStream = errors.New("market data stream is unknown")
	ErrStaleHeartbeat = errors.New("heartbeat is older than the last accepted heartbeat")
)

type State string

const (
	Disconnected State = "disconnected"
	Connected   State = "connected"
	Healthy     State = "healthy"
	Stale       State = "stale"
)

type Snapshot struct {
	Stream       string    `json:"stream"`
	State        State     `json:"state"`
	LastHeartbeat time.Time `json:"last_heartbeat,omitempty"`
	HasHeartbeat bool      `json:"has_heartbeat"`
}

// Watchdog tracks transport liveness independently for each subscribed stream.
// It is observational only: callers must still enforce their own fail-closed
// admission and risk policies when a stream is not Healthy.
type Watchdog struct {
	mu      sync.RWMutex
	streams map[string]Snapshot
}

func New() *Watchdog {
	return &Watchdog{streams: make(map[string]Snapshot)}
}

func validStream(stream string) error {
	if stream == "" {
		return ErrInvalidStream
	}
	return nil
}

func (w *Watchdog) Connect(stream string) error {
	if err := validStream(stream); err != nil { return err }
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.streams[stream]
	s.Stream, s.State = stream, Connected
	w.streams[stream] = s
	return nil
}

func (w *Watchdog) Disconnect(stream string) error {
	if err := validStream(stream); err != nil { return err }
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.streams[stream]
	if !ok { return ErrUnknownStream }
	s.State = Disconnected
	w.streams[stream] = s
	return nil
}

func (w *Watchdog) Heartbeat(stream string, at time.Time) error {
	if err := validStream(stream); err != nil { return err }
	if at.IsZero() { return ErrInvalidTime }
	at = at.UTC()
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.streams[stream]
	if !ok { return ErrUnknownStream }
	if s.HasHeartbeat && at.Before(s.LastHeartbeat) { return ErrStaleHeartbeat }
	s.LastHeartbeat, s.HasHeartbeat = at, true
	if s.State != Disconnected { s.State = Healthy }
	w.streams[stream] = s
	return nil
}

// Snapshot evaluates freshness at the caller-supplied clock instant. It never
// mutates stored state, making repeated reads deterministic and testable.
func (w *Watchdog) Snapshot(stream string, now time.Time, maxAge time.Duration) (Snapshot, error) {
	if err := validStream(stream); err != nil { return Snapshot{}, err }
	if now.IsZero() { return Snapshot{}, ErrInvalidTime }
	if maxAge <= 0 { return Snapshot{}, ErrInvalidAge }
	w.mu.RLock()
	s, ok := w.streams[stream]
	w.mu.RUnlock()
	if !ok { return Snapshot{}, ErrUnknownStream }
	if s.State == Disconnected { return s, nil }
	if !s.HasHeartbeat || now.Before(s.LastHeartbeat) || now.Sub(s.LastHeartbeat) > maxAge {
		s.State = Stale
	} else {
		s.State = Healthy
	}
	return s, nil
}

func (w *Watchdog) Snapshots(now time.Time, maxAge time.Duration) ([]Snapshot, error) {
	if now.IsZero() { return nil, ErrInvalidTime }
	if maxAge <= 0 { return nil, ErrInvalidAge }
	w.mu.RLock()
	out := make([]Snapshot, 0, len(w.streams))
	for _, s := range w.streams {
		if s.State != Disconnected {
			if !s.HasHeartbeat || now.Before(s.LastHeartbeat) || now.Sub(s.LastHeartbeat) > maxAge {
				s.State = Stale
			} else { s.State = Healthy }
		}
		out = append(out, s)
	}
	w.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Stream < out[j].Stream })
	return out, nil
}
