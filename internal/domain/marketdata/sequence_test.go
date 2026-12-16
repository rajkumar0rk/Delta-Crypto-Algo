package marketdata

import (
	"errors"
	"sync"
	"testing"
)

func TestSequenceGuardRequiresSnapshotAndContiguousDeltas(t *testing.T) {
	var g SequenceGuard
	if _, err := g.Apply(1); !errors.Is(err, ErrUninitialized) { t.Fatalf("uninitialized: %v", err) }
	if err := g.Recover(40); err != nil { t.Fatal(err) }
	for _, tc := range []struct{ seq uint64; want error }{{40,ErrDuplicate},{39,ErrStale},{42,ErrSequenceGap}} {
		_, err := g.Apply(tc.seq)
		if !errors.Is(err,tc.want) { t.Fatalf("sequence %d: got %v want %v",tc.seq,err,tc.want) }
	}
	if _, err := g.Apply(41); !errors.Is(err,ErrDesynchronized) { t.Fatalf("delta admitted after gap: %v",err) }
	last, initialized, desync := g.State()
	if last != 40 || !initialized || !desync { t.Fatalf("state %d %v %v",last,initialized,desync) }
	if err := g.Recover(39); !errors.Is(err,ErrStale) { t.Fatalf("regressing recovery: %v",err) }
	if err := g.Recover(42); err != nil { t.Fatal(err) }
	if got, err := g.Apply(43); err != nil || !got.Accepted || got.LastSequence != 43 { t.Fatalf("post recovery: %+v %v",got,err) }
}

func TestSequenceGuardRejectsZeroWithoutMutation(t *testing.T) {
	var g SequenceGuard
	if err := g.Recover(7); err != nil { t.Fatal(err) }
	if _, err := g.Apply(0); !errors.Is(err,ErrInvalidSequence) { t.Fatalf("zero delta: %v",err) }
	if err := g.Recover(0); !errors.Is(err,ErrInvalidSequence) { t.Fatalf("zero snapshot: %v",err) }
	last, _, desync := g.State()
	if last != 7 || desync { t.Fatalf("invalid input mutated state: %d %v",last,desync) }
}

func TestSequenceGuardConcurrentContiguousAdmission(t *testing.T) {
	var g SequenceGuard
	if err := g.Recover(100); err != nil { t.Fatal(err) }
	const n=64
	var wg sync.WaitGroup
	errs:=make(chan error,n)
	for i:=uint64(1); i<=n; i++ {
		wg.Add(1)
		go func(seq uint64) {
			defer wg.Done()
			_,err:=g.Apply(100+seq)
			if err!=nil { errs<-err }
		}(i)
	}
	wg.Wait()
	close(errs)
	for err:=range errs { t.Logf("out-of-order concurrent event correctly rejected: %v",err) }
	last,_,desync:=g.State()
	if last<100 || last>100+n { t.Fatalf("invalid watermark: %d",last) }
	// Concurrent arrival is not ordered; the first observed gap must fail closed.
	if !desync && last != 100+n { t.Fatalf("unexpected synchronized partial stream: last=%d",last) }
}
