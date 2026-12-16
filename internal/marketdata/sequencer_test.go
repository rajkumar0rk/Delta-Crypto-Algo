package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func testStream() Stream { return Stream{Venue:"delta", Channel:"ticker", Symbol:"BTCUSD"} }

func TestAdmitRequiresContiguousSequence(t *testing.T) {
	q:=NewSequencer(); s:=testStream()
	if err:=q.Admit(s,1); err!=nil { t.Fatal(err) }
	if err:=q.Admit(s,1); !errors.Is(err,ErrDuplicate) { t.Fatalf("duplicate: %v",err) }
	if err:=q.Admit(s,3); !errors.Is(err,ErrGap) { t.Fatalf("gap: %v",err) }
	if err:=q.Admit(s,2); !errors.Is(err,ErrDesynchronized) { t.Fatalf("blocked stream accepted update: %v",err) }
	if got,blocked:=q.Last(s); got!=1 || !blocked { t.Fatalf("state=(%d,%v)",got,blocked) }
}

func TestRecoveryRequiresNonRegressingWatermark(t *testing.T) {
	q:=NewSequencer(); s:=testStream()
	if err:=q.Recover(s,10); err!=nil { t.Fatal(err) }
	if err:=q.Admit(s,11); err!=nil { t.Fatal(err) }
	if err:=q.Recover(s,9); !errors.Is(err,ErrDuplicate) { t.Fatalf("stale snapshot: %v",err) }
	if err:=q.Admit(s,13); !errors.Is(err,ErrGap) { t.Fatalf("expected gap: %v",err) }
	if err:=q.Recover(s,12); err!=nil { t.Fatal(err) }
	if err:=q.Admit(s,13); err!=nil { t.Fatal(err) }
}

func TestStreamsAreIsolated(t *testing.T) {
	q:=NewSequencer(); a:=testStream(); b:=a; b.Symbol="ETHUSD"
	if err:=q.Admit(a,1); err!=nil { t.Fatal(err) }
	if err:=q.Admit(a,3); !errors.Is(err,ErrGap) { t.Fatal(err) }
	if err:=q.Admit(b,1); err!=nil { t.Fatalf("other stream blocked: %v",err) }
}

func TestConcurrentAdmissionAcceptsEachSequenceOnce(t *testing.T) {
	q:=NewSequencer(); s:=testStream()
	const n=64
	var wg sync.WaitGroup
	wg.Add(n)
	for i:=1;i<=n;i++ { go func(v uint64){ defer wg.Done(); _=q.Admit(s,v) }(uint64(i)) }
	wg.Wait()
	last,_:=q.Last(s)
	// Concurrent out-of-order arrival may intentionally trip the gap gate.
	if last>n { t.Fatalf("sequence advanced beyond submitted range: %d",last) }
	if last==n { return }
	if _,blocked:=q.Last(s); !blocked { t.Fatal("out-of-order concurrent delivery must fail closed") }
}

func TestRejectsInvalidIdentityAndZeroSequence(t *testing.T) {
	q:=NewSequencer()
	if err:=q.Admit(Stream{},1); !errors.Is(err,ErrInvalidStream) { t.Fatalf("identity: %v",err) }
	if err:=q.Admit(testStream(),0); !errors.Is(err,ErrInvalidSequence) { t.Fatalf("sequence: %v",err) }
	if err:=q.Recover(testStream(),0); !errors.Is(err,ErrInvalidSequence) { t.Fatalf("watermark: %v",err) }
}
