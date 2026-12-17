package marketdata
import("errors";"sync";"testing")
func key(s string)StreamKey{return StreamKey{"delta-india","ticker",s}}
func TestContiguous(t *testing.T){g:=NewGate();k:=key("BTCUSD");if e:=g.ApplySnapshot(k,10);e!=nil{t.Fatal(e)};if e:=g.ApplyDelta(k,11);e!=nil{t.Fatal(e)};s,ok:=g.State(k);if !ok||!s.Ready||s.LastSequence!=11{t.Fatalf("%+v",s)}}
func TestGapAndSnapshotRecovery(t *testing.T){g:=NewGate();k:=key("ETHUSD");_=g.ApplySnapshot(k,20);if e:=g.ApplyDelta(k,22);!errors.Is(e,ErrSequenceGap){t.Fatal(e)};if e:=g.ApplySnapshot(k,21);!errors.Is(e,ErrStaleSnapshot){t.Fatal(e)};if e:=g.ApplySnapshot(k,22);e!=nil{t.Fatal(e)};if e:=g.ApplyDelta(k,23);e!=nil{t.Fatal(e)}}
func TestSnapshotRequiredAndDuplicate(t *testing.T){g:=NewGate();k:=key("XAUUSD");if e:=g.ApplyDelta(k,5);!errors.Is(e,ErrSnapshotRequired){t.Fatal(e)};if e:=g.ApplyDelta(k,5);!errors.Is(e,ErrDuplicate){t.Fatal(e)};if e:=g.ApplySnapshot(k,4);!errors.Is(e,ErrStaleSnapshot){t.Fatal(e)}}
func TestIsolation(t *testing.T){g:=NewGate();a,b:=key("BTCUSD"),key("ETHUSD");_=g.ApplySnapshot(a,1);_=g.ApplySnapshot(b,100);if e:=g.ApplyDelta(a,3);!errors.Is(e,ErrSequenceGap){t.Fatal(e)};s,_:=g.State(b);if !s.Ready||s.LastSequence!=100{t.Fatalf("%+v",s)}}
func TestInvalidKeyAndZero(t *testing.T){g:=NewGate();if e:=g.ApplySnapshot(StreamKey{" delta","ticker","BTC"},1);!errors.Is(e,ErrInvalidStream){t.Fatal(e)};if e:=g.ApplySnapshot(key("BTC"),0);!errors.Is(e,ErrInvalidSequence){t.Fatal(e)}}
func TestConcurrentDuplicateAdmittedOnce(t *testing.T){g:=NewGate();k:=key("BTCUSD");_=g.ApplySnapshot(k,40);var wg sync.WaitGroup;var mu sync.Mutex;n:=0;for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();if g.ApplyDelta(k,41)==nil{mu.Lock();n++;mu.Unlock()}}()};wg.Wait();if n!=1{t.Fatalf("admitted %d",n)}}
