package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func stream(symbol string) StreamID { return StreamID{Venue:"delta", Channel:"l2_orderbook", Symbol:symbol} }

func TestSnapshotThenContiguousDeltas(t *testing.T) {
	g := NewSequenceGate(); id := stream("BTCUSD")
	if _, err := g.Delta(id, 11); !errors.Is(err, ErrUnsynchronized) { t.Fatalf("want unsynchronized, got %v", err) }
	if err := g.Snapshot(id, 10); err != nil { t.Fatal(err) }
	if got, err := g.Delta(id, 11); err != nil || got != AcceptedDelta { t.Fatalf("delta: %v %v", got, err) }
	if got, err := g.Delta(id, 12); err != nil || got != AcceptedDelta { t.Fatalf("delta: %v %v", got, err) }
}

func TestGapInvalidatesOnlyAffectedStream(t *testing.T) {
	g := NewSequenceGate(); a,b := stream("BTCUSD"),stream("ETHUSD")
	_ = g.Snapshot(a, 5); _ = g.Snapshot(b, 20)
	if _, err := g.Delta(a, 7); !errors.Is(err, ErrGap) { t.Fatalf("want gap, got %v", err) }
	if s,_ := g.Get(a); s.Ready || s.Gaps != 1 { t.Fatalf("bad invalidated state: %+v", s) }
	if _, err := g.Delta(b, 21); err != nil { t.Fatalf("unrelated stream invalidated: %v", err) }
}

func TestDuplicateDoesNotAdvanceSequence(t *testing.T) {
	g := NewSequenceGate(); id := stream("BTCUSD"); _ = g.Snapshot(id, 9)
	if _,err := g.Delta(id,9); !errors.Is(err,ErrDuplicate) { t.Fatalf("got %v",err) }
	s,_:=g.Get(id); if s.LastSequence != 9 || s.Duplicates != 1 || !s.Ready { t.Fatalf("bad state: %+v",s) }
}

func TestOlderSnapshotCannotRestoreStream(t *testing.T) {
	g:=NewSequenceGate(); id:=stream("BTCUSD"); _=g.Snapshot(id,10)
	if err:=g.Snapshot(id,8); !errors.Is(err,ErrDuplicate) { t.Fatalf("got %v",err) }
	s,_:=g.Get(id); if s.Ready { t.Fatalf("stale snapshot restored stream: %+v",s) }
}

func TestStreamIdentityAndSequenceValidation(t *testing.T) {
	g:=NewSequenceGate()
	if err:=g.Snapshot(StreamID{},1); !errors.Is(err,ErrInvalidStream) { t.Fatalf("got %v",err) }
	if err:=g.Snapshot(stream("BTCUSD"),0); !errors.Is(err,ErrInvalidSequence) { t.Fatalf("got %v",err) }
}

func TestConcurrentStreams(t *testing.T) {
	g:=NewSequenceGate(); id:=stream("BTCUSD"); _=g.Snapshot(id,1)
	var wg sync.WaitGroup
	for i:=0;i<100;i++ { wg.Add(1); go func(){ defer wg.Done(); _,_ = g.Get(id) }() }
	wg.Wait()
}
