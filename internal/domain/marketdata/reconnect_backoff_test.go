package marketdata

import (
	"math"
	"sync"
	"testing"
	"time"
)

func fixedRandom(v float64) func() float64 { return func() float64 { return v } }

func TestReconnectBackoffExponentialCapAndBudget(t *testing.T) {
	b, err := NewReconnectBackoff(BackoffConfig{Initial:100*time.Millisecond, Maximum:350*time.Millisecond, Multiplier:2, MaxAttempts:4, Random:fixedRandom(.5)})
	if err != nil { t.Fatal(err) }
	want := []time.Duration{100*time.Millisecond,200*time.Millisecond,350*time.Millisecond,350*time.Millisecond}
	for i, expected := range want { got,ok:=b.Next(); if !ok || got!=expected { t.Fatalf("attempt %d: got %v,%v want %v",i,got,ok,expected) } }
	if _,ok:=b.Next(); ok { t.Fatal("retry budget must be finite") }
	if b.Attempts()!=4 { t.Fatalf("attempts=%d want 4",b.Attempts()) }
	b.Reset()
	if got,ok:=b.Next(); !ok || got!=100*time.Millisecond { t.Fatalf("reset: %v,%v",got,ok) }
}

func TestReconnectBackoffJitterBoundsAndInvalidSamples(t *testing.T) {
	for _,tc:=range []struct{sample float64; want time.Duration}{{0,50*time.Millisecond},{.5,100*time.Millisecond},{.999,199*time.Millisecond}} {
		b,err:=NewReconnectBackoff(BackoffConfig{Initial:100*time.Millisecond,Maximum:time.Second,Multiplier:2,Jitter:1,MaxAttempts:1,Random:fixedRandom(tc.sample)})
		if err!=nil { t.Fatal(err) }
		got,ok:=b.Next(); if !ok || got!=tc.want { t.Fatalf("sample %v: got %v,%v want %v",tc.sample,got,ok,tc.want) }
	}
	for _,sample:=range []float64{-1,1,2,math.NaN(),math.Inf(1)} {
		b,_:=NewReconnectBackoff(BackoffConfig{Initial:time.Millisecond,Maximum:time.Second,Multiplier:2,MaxAttempts:1,Random:fixedRandom(sample)})
		if _,ok:=b.Next(); ok { t.Fatalf("invalid sample %v accepted",sample) }
		if b.Attempts()!=0 { t.Fatal("invalid sample consumed retry budget") }
	}
}

func TestNewReconnectBackoffRejectsUnsafeConfiguration(t *testing.T) {
	base:=BackoffConfig{Initial:time.Second,Maximum:time.Minute,Multiplier:2,MaxAttempts:3,Random:fixedRandom(.5)}
	cases:=[]func(*BackoffConfig){
		func(c *BackoffConfig){c.Initial=0},func(c *BackoffConfig){c.Maximum=time.Millisecond},
		func(c *BackoffConfig){c.Multiplier=.5},func(c *BackoffConfig){c.Multiplier=math.NaN()},
		func(c *BackoffConfig){c.Jitter=1.1},func(c *BackoffConfig){c.MaxAttempts=0},func(c *BackoffConfig){c.Random=nil},
	}
	for i,mutate:=range cases { c:=base; mutate(&c); if _,err:=NewReconnectBackoff(c); err==nil { t.Errorf("case %d accepted",i) } }
}

func TestReconnectBackoffConcurrentBudgetIsBounded(t *testing.T) {
	b,err:=NewReconnectBackoff(BackoffConfig{Initial:time.Millisecond,Maximum:time.Second,Multiplier:2,MaxAttempts:50,Random:fixedRandom(.5)})
	if err!=nil { t.Fatal(err) }
	var wg sync.WaitGroup
	var mu sync.Mutex
	success:=0
	for i:=0;i<100;i++ { wg.Add(1); go func(){ defer wg.Done(); if _,ok:=b.Next(); ok { mu.Lock(); success++; mu.Unlock() } }() }
	wg.Wait()
	if success!=50 || b.Attempts()!=50 { t.Fatalf("issued=%d attempts=%d want 50",success,b.Attempts()) }
}
