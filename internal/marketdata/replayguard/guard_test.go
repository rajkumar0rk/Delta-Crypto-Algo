package replayguard

import (
	"sync"
	"testing"
)

func TestAdmitSequenceAndEpochTransitions(t *testing.T) {
	g := New(4)
	cases := []struct{ frame Stream; want Verdict }{
		{Stream{"trades",1,1},Accepted},
		{Stream{"trades",1,1},Duplicate},
		{Stream{"trades",1,3},Gap},
		{Stream{"trades",1,2},Accepted},
		{Stream{"trades",2,2},Gap},
		{Stream{"trades",2,1},Accepted},
		{Stream{"trades",1,4},StaleEpoch},
		{Stream{"trades",2,2},Accepted},
	}
	for i,c := range cases { if got:=g.Admit(c.frame); got!=c.want { t.Fatalf("case %d: got %v want %v",i,got,c.want) } }
}

func TestInvalidAndBoundedEviction(t *testing.T) {
	g:=New(1)
	if g.Admit(Stream{"",1,1})!=Invalid || g.Admit(Stream{"x",0,1})!=Invalid { t.Fatal("invalid frame admitted") }
	if g.Admit(Stream{"a",1,1})!=Accepted || g.Admit(Stream{"b",1,1})!=Accepted { t.Fatal("baseline rejected") }
	// Evicted channel is intentionally forgotten; sequence continuity cannot
	// be inferred after eviction, so it is admitted only as a new baseline.
	if g.Admit(Stream{"a",1,9})!=Accepted { t.Fatal("evicted channel should require external baseline policy") }
}

func TestConcurrentAdmissionIsSerialized(t *testing.T) {
	g:=New(2)
	g.Admit(Stream{"c",1,1})
	var wg sync.WaitGroup
	for i:=0;i<64;i++ { wg.Add(1); go func(){ defer wg.Done(); g.Admit(Stream{"c",1,2}) }() }
	wg.Wait()
	// Exactly one contender can advance from sequence 1 to 2.
	if got:=g.Admit(Stream{"c",1,3}); got!=Accepted { t.Fatalf("expected next contiguous sequence, got %v",got) }
}

func TestReset(t *testing.T) {
	g:=New(2); g.Admit(Stream{"c",7,1}); g.Reset()
	if got:=g.Admit(Stream{"c",1,1}); got!=Accepted { t.Fatalf("after reset: %v",got) }
}
