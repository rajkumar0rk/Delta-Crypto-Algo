package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func key(v string) StreamKey { return StreamKey{Venue:v, Channel:"ticker", Symbol:"BTCUSD"} }

func TestSnapshotThenContiguousDeltas(t *testing.T) {
	s := NewSequencer(); k := key("delta")
	if r, err := s.ApplyDelta(k, 10); r != RejectedUnsynchronized || !errors.Is(err, ErrUnsynchronized) { t.Fatalf("pre-snapshot: %v %v", r, err) }
	if _, err := s.ApplySnapshot(k, 10); err != nil { t.Fatal(err) }
	for _, n := range []uint64{11,12,13} { if r, err := s.ApplyDelta(k,n); r != Accepted || err != nil { t.Fatalf("delta %d: %v %v",n,r,err) } }
	if !s.Synchronized(k) { t.Fatal("expected synchronized stream") }
}

func TestGapInvalidatesAndRequiresNonStaleSnapshot(t *testing.T) {
	s := NewSequencer(); k := key("delta")
	_, _ = s.ApplySnapshot(k, 20)
	if r, err := s.ApplyDelta(k,22); r != RejectedGap || !errors.Is(err,ErrSequenceGap) { t.Fatalf("gap: %v %v",r,err) }
	if s.Synchronized(k) { t.Fatal("gap must invalidate stream") }
	if r, err := s.ApplySnapshot(k,21); r != RejectedStaleSnapshot || !errors.Is(err,ErrStaleSnapshot) { t.Fatalf("stale recovery: %v %v",r,err) }
	if _, err := s.ApplySnapshot(k,22); err != nil { t.Fatal(err) }
	if !s.Synchronized(k) { t.Fatal("fresh snapshot should recover stream") }
}

func TestDuplicateAndStreamIsolation(t *testing.T) {
	s := NewSequencer(); a,b := key("delta"),key("other")
	_, _ = s.ApplySnapshot(a,5)
	if r,err:=s.ApplyDelta(a,5); r!=RejectedDuplicate || !errors.Is(err,ErrDuplicate) { t.Fatalf("duplicate: %v %v",r,err) }
	if s.Synchronized(b) { t.Fatal("streams must be isolated") }
	_, _ = s.ApplySnapshot(b,1)
	if !s.Synchronized(a) || !s.Synchronized(b) { t.Fatal("one stream changed the other") }
}

func TestRejectInvalidKeysAndZeroSequences(t *testing.T) {
	s:=NewSequencer()
	for _,k:=range []StreamKey{{Venue:" delta",Channel:"ticker",Symbol:"BTC"},{Venue:"delta",Channel:"",Symbol:"BTC"},{Venue:"delta",Channel:"ticker",Symbol:"BTC "}} {
		if _,err:=s.ApplySnapshot(k,1); !errors.Is(err,ErrInvalidStream) { t.Fatalf("key %#v: %v",k,err) }
	}
	if _,err:=s.ApplySnapshot(key("delta"),0); err==nil { t.Fatal("zero snapshot accepted") }
	if _,err:=s.ApplyDelta(key("delta"),0); err==nil { t.Fatal("zero delta accepted") }
}

func TestConcurrentContiguousAdmissionHasSingleWinner(t *testing.T) {
	s:=NewSequencer(); k:=key("delta"); _,_ = s.ApplySnapshot(k,100)
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted:=0
	for i:=0;i<32;i++ { wg.Add(1); go func(){ defer wg.Done(); if r,err:=s.ApplyDelta(k,101); r==Accepted && err==nil { mu.Lock(); accepted++; mu.Unlock() } }() }
	wg.Wait()
	if accepted!=1 { t.Fatalf("accepted %d duplicate concurrent deltas",accepted) }
	if got:=s.Stats().Duplicates; got!=31 { t.Fatalf("duplicate metric=%d want 31",got) }
}

func TestSequenceOverflowInvalidates(t *testing.T) {
	s:=NewSequencer(); k:=key("delta")
	_,_ = s.ApplySnapshot(k,^uint64(0))
	if r,err:=s.ApplyDelta(k,^uint64(0)); r!=RejectedDuplicate || !errors.Is(err,ErrDuplicate) { t.Fatalf("same max sequence: %v %v",r,err) }
	if s.Synchronized(k)==false { t.Fatal("duplicate must not invalidate") }
}
