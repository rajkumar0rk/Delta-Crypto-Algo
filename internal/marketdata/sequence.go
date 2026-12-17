package marketdata
import("errors";"strings";"sync")
var(ErrInvalidStream=errors.New("marketdata: invalid stream key");ErrInvalidSequence=errors.New("marketdata: sequence must be positive");ErrSnapshotRequired=errors.New("marketdata: authoritative snapshot required");ErrStaleSnapshot=errors.New("marketdata: snapshot is older than observed sequence");ErrDuplicate=errors.New("marketdata: duplicate or stale update");ErrSequenceGap=errors.New("marketdata: sequence gap"))
type StreamKey struct{Venue,Channel,Symbol string}
func(k StreamKey)Validate()error{if strings.TrimSpace(k.Venue)!=k.Venue||k.Venue==""||strings.TrimSpace(k.Channel)!=k.Channel||k.Channel==""||strings.TrimSpace(k.Symbol)!=k.Symbol||k.Symbol==""{return ErrInvalidStream};return nil}
type State struct{Ready bool;LastSequence,HighestObserved uint64}
type Gate struct{mu sync.Mutex;streams map[StreamKey]State}
func NewGate()*Gate{return &Gate{streams:make(map[StreamKey]State)}}
func(g *Gate)ApplySnapshot(k StreamKey,n uint64)error{if e:=k.Validate();e!=nil{return e};if n==0{return ErrInvalidSequence};g.mu.Lock();defer g.mu.Unlock();s:=g.streams[k];if n<s.HighestObserved{return ErrStaleSnapshot};s.Ready=true;s.LastSequence=n;s.HighestObserved=n;g.streams[k]=s;return nil}
func(g *Gate)ApplyDelta(k StreamKey,n uint64)error{if e:=k.Validate();e!=nil{return e};if n==0{return ErrInvalidSequence};g.mu.Lock();defer g.mu.Unlock();s:=g.streams[k];if n<=s.HighestObserved{return ErrDuplicate};if !s.Ready{s.HighestObserved=n;g.streams[k]=s;return ErrSnapshotRequired};if s.LastSequence==^uint64(0)||n!=s.LastSequence+1{s.Ready=false;s.HighestObserved=n;g.streams[k]=s;return ErrSequenceGap};s.LastSequence=n;s.HighestObserved=n;g.streams[k]=s;return nil}
func(g *Gate)State(k StreamKey)(State,bool){if k.Validate()!=nil{return State{},false};g.mu.Lock();defer g.mu.Unlock();s,ok:=g.streams[k];return s,ok}
