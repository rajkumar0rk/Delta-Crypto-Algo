package subscriptions

import (
	"errors"
	"sync"
	"testing"
)

func TestReplaceCanonicalizesDeduplicatesAndSorts(t *testing.T) {
	r, _ := New(3)
	err := r.Replace([]Subscription{{Ticker," btcusd "},{Ticker,"BTCUSD"},{Trades,"ETHUSD"},{OrderBook,"ETHUSD"}})
	if !errors.Is(err, ErrCapacity) { t.Fatalf("expected capacity error, got %v", err) }
	if got := len(r.Snapshot()); got != 0 { t.Fatalf("partial publish: %d", got) }
	if err := r.Replace([]Subscription{{Ticker," btcusd "},{Ticker,"BTCUSD"},{Trades,"ETHUSD"}}); err != nil { t.Fatal(err) }
	got := r.Snapshot()
	if len(got)!=2 || got[0].Channel!=Ticker || got[0].Symbol!="BTCUSD" || got[1].Channel!=Trades { t.Fatalf("unexpected snapshot: %#v",got) }
}

func TestReplaceFailurePreservesPreviousState(t *testing.T) {
	r,_:=New(2)
	_ = r.Add(Subscription{Ticker,"BTCUSD"})
	before:=r.Snapshot()
	if err:=r.Replace([]Subscription{{Ticker,"BTCUSD"},{Channel("private"),"ETHUSD"}}); !errors.Is(err,ErrInvalidChannel) { t.Fatalf("got %v",err) }
	if got:=r.Snapshot(); len(got)!=len(before) || got[0]!=before[0] { t.Fatalf("state changed: %#v",got) }
	if err:=r.Replace([]Subscription{{Ticker,"BAD.SYMBOL"}}); !errors.Is(err,ErrInvalidSymbol) { t.Fatalf("got %v",err) }
}

func TestAddRemoveAndIdempotency(t *testing.T) {
	r,_:=New(1)
	s:=Subscription{Ticker,"BTCUSD"}
	if err:=r.Add(s); err!=nil {t.Fatal(err)}
	if err:=r.Add(Subscription{Ticker," btcusd "}); err!=nil {t.Fatal(err)}
	if err:=r.Add(Subscription{Trades,"BTCUSD"}); !errors.Is(err,ErrCapacity) {t.Fatalf("got %v",err)}
	if err:=r.Remove(s); err!=nil {t.Fatal(err)}
	if len(r.Snapshot())!=0 {t.Fatal("remove did not clear")}
}

func TestSnapshotDetachedAndConcurrentAccess(t *testing.T) {
	r,_:=New(64)
	_ = r.Add(Subscription{Ticker,"BTCUSD"})
	s:=r.Snapshot(); s[0].Symbol="CORRUPTED"
	if r.Snapshot()[0].Symbol!="BTCUSD" {t.Fatal("snapshot aliases internal state")}
	var wg sync.WaitGroup
	for i:=0;i<8;i++ { wg.Add(1); go func(i int){defer wg.Done(); for j:=0;j<100;j++ { _=r.Add(Subscription{Trades, "SYM"+string(rune('A'+i))}); _=r.Snapshot(); _=r.Remove(Subscription{Trades,"SYMA"}) }}(i) }
	wg.Wait()
}

func TestInvalidCapacity(t *testing.T) {
	if _,err:=New(0); !errors.Is(err,ErrInvalidLimit) {t.Fatalf("got %v",err)}
}
