package perf

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const SlowEngineCall = time.Second

const maxEngineCallLines = 1000

type EngineCall struct {
	At     time.Time    `json:"at"`
	Call   string       `json:"call"`
	Took   float64      `json:"took"`
	Engine string       `json:"engine"`
	Err    string       `json:"err,omitempty"`
	With   []CallBeside `json:"with,omitempty"`
}

type CallBeside struct {
	Call    string    `json:"call"`
	Engine  string    `json:"engine"`
	Running float64   `json:"running,omitempty"`
	At      time.Time `json:"at,omitzero"`
}

type engineCalls struct {
	mu     sync.Mutex
	next   int
	active map[int]*activeCall
	log    string
	write  sync.Mutex
}

type activeCall struct {
	call, engine string
	began        time.Time
	by           CallBy
	seen         []activeCall
}

func (s *Store) SetEngineCallLog(fsys files.FS, path string) {
	s.mu.Lock()
	s.fsys = fsys
	s.calls.log = path
	s.mu.Unlock()
}

type CallBy struct {
	Start bool
	Space string
}

type callByKey struct{}

func WithCallBy(ctx context.Context, by CallBy) context.Context {
	return context.WithValue(ctx, callByKey{}, by)
}

func CallByOf(ctx context.Context) CallBy {
	if ctx == nil {
		return CallBy{}
	}
	by, _ := ctx.Value(callByKey{}).(CallBy)
	return by
}

type CallUnderWay struct {
	Call, Engine string
	Began        time.Time
	By           CallBy
}

func (s *Store) EngineCallsUnderWay() []CallUnderWay {
	if s == nil {
		return nil
	}
	c := &s.calls
	c.mu.Lock()
	out := make([]CallUnderWay, 0, len(c.active))
	for _, a := range c.active {
		out = append(out, CallUnderWay{Call: a.call, Engine: a.engine, Began: a.began, By: a.by})
	}
	c.mu.Unlock()
	slices.SortFunc(out, func(x, y CallUnderWay) int { return x.Began.Compare(y.Began) })
	return out
}

func (s *Store) BeginEngineCall(call, engine string, now func() time.Time) func(err error) {
	return s.BeginEngineCallFor(call, engine, CallBy{}, now)
}

func (s *Store) BeginEngineCallFor(call, engine string, by CallBy, now func() time.Time) func(err error) {
	if s == nil {
		return func(error) {}
	}
	c := &s.calls
	began := now()
	c.mu.Lock()
	if c.active == nil {
		c.active = map[int]*activeCall{}
	}
	id := c.next
	c.next++
	me := &activeCall{call: call, engine: engine, began: began, by: by}
	for _, other := range c.active {
		me.seen = append(me.seen, activeCall{call: other.call, engine: other.engine, began: other.began})
		other.seen = append(other.seen, activeCall{call: call, engine: engine, began: began})
	}
	c.active[id] = me
	c.mu.Unlock()
	var once sync.Once
	return func(err error) {
		once.Do(func() {
			end := now()
			c.mu.Lock()
			delete(c.active, id)
			seen := me.seen
			c.mu.Unlock()
			slices.SortFunc(seen, func(x, y activeCall) int { return x.began.Compare(y.began) })
			took := end.Sub(began)
			if took < SlowEngineCall {
				return
			}
			line := EngineCall{At: began, Call: call, Took: took.Seconds(), Engine: engine}
			if err != nil {
				line.Err = err.Error()
			}
			for _, o := range seen {
				b := CallBeside{Call: o.call, Engine: o.engine}
				if o.began.After(began) {
					b.At = o.began
				} else {
					b.Running = began.Sub(o.began).Seconds()
				}
				line.With = append(line.With, b)
			}
			s.saveEngineCall(line)
		})
	}
}

func (s *Store) saveEngineCall(c EngineCall) {
	s.mu.RLock()
	path, fsys := s.calls.log, s.fsys
	s.mu.RUnlock()
	if path == "" {
		return
	}
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	s.calls.write.Lock()
	defer s.calls.write.Unlock()
	appendLine(fsys, path, b, maxEngineCallLines)
}

func LoadEngineCalls(fsys files.FS, path string) []EngineCall {
	return loadLines[EngineCall](fsys, path)
}

func DefaultEngineCallLog(fsys files.FS) string {
	dir := DefaultFreezeDir(fsys)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "engine-calls.jsonl")
}
