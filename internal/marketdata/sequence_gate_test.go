package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSnapshotAndContiguousDeltas(t *testing.T) {
	g := NewSequenceGate(); s := Stream{"delta","orderbook","BTCUSD"}
	if err:=g.AdmitDelta(s,11); !errors.Is(err,ErrUnsynchronized) { t.Fatalf("before snapshot: %v",err) }
	if err:=g.InstallSnapshot(s,10); err!=nil { t.Fatal(err) }
	for _, n:=range []uint64{11,12,13} { if err:=g.AdmitDelta(s,n); err!=nil { t.Fatalf("%d: %v",n,err) } }
	if !g.Synchronized(s) { t.Fatal("expected synchronized stream") }
	if high,ok:=g.HighWatermark(s); !ok || high!=13 { t.Fatalf("high=%d ok=%v",high,ok) }
}

func TestDuplicateAndGapInvalidateStream(t *testing.T) {
	g:=NewSequenceGate(); s:=Stream{"delta","trades","ETHUSD"}
	if err:=g.InstallSnapshot(s,20); err!=nil { t.Fatal(err) }
	if err:=g.AdmitDelta(s,20); !errors.Is(err,ErrDuplicate) { t.Fatalf("duplicate: %v",err) }
	if err:=g.AdmitDelta(s,22); !errors.Is(err,ErrGap) { t.Fatalf("gap: %v",err) }
	if g.Synchronized(s) { t.Fatal("gap must invalidate stream") }
	if err:=g.AdmitDelta(s,23); !errors.Is(err,ErrUnsynchronized) { t.Fatalf("after gap: %v",err) }
}

func TestRecoverySnapshotMustAdvanceHighWatermark(t *testing.T) {
	g:=NewSequenceGate(); s:=Stream{"delta","ticker","XAUUSD"}
	if err:=g.InstallSnapshot(s,4); err!=nil { t.Fatal(err) }
	if err:=g.AdmitDelta(s,7); !errors.Is(err,ErrGap) { t.Fatal(err) }
	for _,n:=range []uint64{4,6,7} { if err:=g.InstallSnapshot(s,n); !errors.Is(err,ErrStaleSnapshot) { t.Fatalf("snapshot %d: %v",n,err) } }
	if err:=g.InstallSnapshot(s,8); err!=nil { t.Fatal(err) }
	if err:=g.AdmitDelta(s,9); err!=nil { t.Fatal(err) }
}

func TestStreamsAreIsolated(t *testing.T) {
	g:=NewSequenceGate(); a:=Stream{"delta","trades","BTCUSD"}; b:=Stream{"delta","trades","ETHUSD"}
	if err:=g.InstallSnapshot(a,1); err!=nil { t.Fatal(err) }; if err:=g.InstallSnapshot(b,50); err!=nil { t.Fatal(err) }
	if err:=g.AdmitDelta(a,3); !errors.Is(err,ErrGap) { t.Fatal(err) }
	if !g.Synchronized(b) { t.Fatal("unrelated stream invalidated") }
}

func TestRejectsInvalidIdentityAndZeroSequence(t *testing.T) {
	g:=NewSequenceGate(); s:=Stream{"delta","ticker","BTCUSD"}
	if err:=g.InstallSnapshot(Stream{},1); !errors.Is(err,ErrInvalidStream) { t.Fatal(err) }
	if err:=g.InstallSnapshot(s,0); !errors.Is(err,ErrInvalidSequence) { t.Fatal(err) }
}

func TestConcurrentOutOfOrderArrivalFailsClosed(t *testing.T) {
	g:=NewSequenceGate(); s:=Stream{"delta","trades","BTCUSD"}
	if err:=g.InstallSnapshot(s,100); err!=nil { t.Fatal(err) }
	var wg sync.WaitGroup
	for n:=uint64(101); n<=200; n++ { wg.Add(1); go func(seq uint64){ defer wg.Done(); _=g.AdmitDelta(s,seq) }(n) }
	wg.Wait()
	if high,ok:=g.HighWatermark(s); !ok || high<100 { t.Fatalf("high=%d ok=%v",high,ok) }
	if !g.Synchronized(s) { if err:=g.AdmitDelta(s,201); !errors.Is(err,ErrUnsynchronized) { t.Fatalf("invalidated stream accepted delta: %v",err) } }
}

func TestSequenceWrapCannotResumeStream(t *testing.T) {
	g:=NewSequenceGate(); s:=Stream{"delta","trades","BTCUSD"}; max:=^uint64(0)
	if err:=g.InstallSnapshot(s,max-1); err!=nil { t.Fatal(err) }
	if err:=g.AdmitDelta(s,max); err!=nil { t.Fatal(err) }
	if err:=g.AdmitDelta(s,1); !errors.Is(err,ErrDuplicate) { t.Fatalf("wrapped sequence: %v",err) }
}
