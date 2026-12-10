package perf

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type StartTrace struct {
	Pane      string      `json:"pane"`
	Space     string      `json:"space"`
	Worktree  string      `json:"worktree"`
	Kind      string      `json:"kind"`
	Engine    string      `json:"engine"`
	Place     string      `json:"place,omitempty"`
	Start     time.Time   `json:"start"`
	End       time.Time   `json:"end"`
	Err       string      `json:"err,omitempty"`
	Steps     []TraceStep `json:"steps"`
	MacCPU    float64     `json:"macCPU"`
	VMCPU     float64     `json:"vmCPU"`
	Alongside int         `json:"alongside"`
	Pressure  string      `json:"pressure,omitempty"`
}

type TraceStep struct {
	Name   string    `json:"name"`
	Detail string    `json:"detail,omitempty"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Parent int       `json:"parent"`
	Err    string    `json:"err,omitempty"`
}

func (t StartTrace) Duration(now time.Time) time.Duration {
	if t.End.IsZero() {
		return now.Sub(t.Start)
	}
	return t.End.Sub(t.Start)
}

func (t StartTrace) Slowest() (TraceStep, bool) {
	var best TraceStep
	found := false
	for _, s := range t.Steps {
		if s.Parent != -1 || s.End.IsZero() {
			continue
		}
		if !found || s.End.Sub(s.Start) > best.End.Sub(best.Start) {
			best, found = s, true
		}
	}
	return best, found
}

type Tracer struct {
	mu    sync.Mutex
	t     StartTrace
	store *Store
	now   func() time.Time
	done  bool
}

func (s *Store) StartTrace(t StartTrace, now func() time.Time) *Tracer {
	if s == nil {
		return nil
	}
	if now == nil {
		now = time.Now
	}
	if t.Start.IsZero() {
		t.Start = now()
	}
	if last, ok := s.Last(); ok {
		t.MacCPU, t.VMCPU = last.MachineCPU, last.Engine.CPU
	}
	t.Alongside = s.underWay()
	if t.Pressure == "" {
		t.Pressure = MemoryPressure()
	}
	tr := &Tracer{t: t, store: s, now: now}
	s.putStart(tr)
	return tr
}

func (tr *Tracer) Step(name string) func(err error) {
	return tr.StepIn(-1, name)
}

func (tr *Tracer) StepIn(parent int, name string) func(err error) {
	if tr == nil {
		return func(error) {}
	}
	tr.mu.Lock()
	i := len(tr.t.Steps)
	tr.t.Steps = append(tr.t.Steps, TraceStep{Name: name, Start: tr.now(), Parent: parent})
	tr.mu.Unlock()
	return func(err error) {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		if tr.t.Steps[i].End.IsZero() {
			tr.t.Steps[i].End = tr.now()
			if err != nil {
				tr.t.Steps[i].Err = err.Error()
			}
		}
	}
}

func (tr *Tracer) Detail(name, detail string) {
	if tr == nil {
		return
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for i := len(tr.t.Steps) - 1; i >= 0; i-- {
		if tr.t.Steps[i].Name == name {
			tr.t.Steps[i].Detail = detail
			return
		}
	}
}

func (tr *Tracer) Open() int {
	if tr == nil {
		return -1
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for i := len(tr.t.Steps) - 1; i >= 0; i-- {
		if tr.t.Steps[i].End.IsZero() {
			return i
		}
	}
	return -1
}

func (tr *Tracer) SetEngine(name string) {
	if tr == nil {
		return
	}
	tr.mu.Lock()
	tr.t.Engine = name
	tr.mu.Unlock()
}

func (tr *Tracer) Finish(err error) {
	if tr == nil {
		return
	}
	tr.mu.Lock()
	if tr.done {
		tr.mu.Unlock()
		return
	}
	tr.done = true
	now := tr.now()
	tr.t.End = now
	if err != nil {
		tr.t.Err = err.Error()
	}
	for i := range tr.t.Steps {
		if tr.t.Steps[i].End.IsZero() {
			tr.t.Steps[i].End = now
		}
	}
	t := tr.t
	tr.mu.Unlock()
	tr.store.saveStart(t)
}

func (tr *Tracer) Snapshot() StartTrace {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	t := tr.t
	t.Steps = append([]TraceStep(nil), tr.t.Steps...)
	return t
}

const maxStarts = 50

func (s *Store) putStart(tr *Tracer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starts = append(s.starts, tr)
	if len(s.starts) > maxStarts {
		s.starts = s.starts[len(s.starts)-maxStarts:]
	}
}

func (s *Store) underWay() int {
	s.mu.RLock()
	trs := append([]*Tracer(nil), s.starts...)
	s.mu.RUnlock()
	n := 0
	for _, tr := range trs {
		tr.mu.Lock()
		if !tr.done {
			n++
		}
		tr.mu.Unlock()
	}
	return n
}

func (s *Store) Starts() []StartTrace {
	s.mu.RLock()
	trs := append([]*Tracer(nil), s.starts...)
	s.mu.RUnlock()
	out := make([]StartTrace, 0, len(trs))
	for i := len(trs) - 1; i >= 0; i-- {
		out = append(out, trs[i].Snapshot())
	}
	return out
}

func (s *Store) SetStartLog(fsys files.FS, path string) {
	s.mu.Lock()
	s.fsys = fsys
	s.startLog = path
	s.mu.Unlock()
}

const maxStartLines = 500

func (s *Store) saveStart(t StartTrace) {
	s.mu.RLock()
	path, fsys := s.startLog, s.fsys
	s.mu.RUnlock()
	if path == "" {
		return
	}
	b, err := json.Marshal(t)
	if err != nil {
		return
	}
	appendLine(fsys, path, b, maxStartLines)
}

func appendLine(fsys files.FS, path string, line []byte, max int) {
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	old, _ := fsys.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(old), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	lines = append(lines, string(line))
	if len(lines) > max {
		lines = lines[len(lines)-max:]
	}
	_ = fsys.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func LoadStarts(fsys files.FS, path string) []StartTrace {
	return loadLines[StartTrace](fsys, path)
}

func loadLines[T any](fsys files.FS, path string) []T {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []T
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		var v T
		if json.Unmarshal([]byte(line), &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

func DefaultStartLog(fsys files.FS) string {
	dir := DefaultFreezeDir(fsys)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "sandbox-starts.jsonl")
}
