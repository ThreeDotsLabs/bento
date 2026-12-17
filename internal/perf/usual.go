package perf

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Usual struct {
	mu      sync.Mutex
	runs    map[usualKey][]usualRun
	fsys    files.FS
	file    string
	dirty   bool
	writing bool
	wrote   chan struct{}
}

const ThisMac = "this-mac"

const UsualKept = 20

const (
	ForecastRuns   = 5
	ForecastWithin = time.Hour
)

type usualKey struct{ place, op string }

type usualRun struct {
	took time.Duration
	end  time.Time
}

func (u *Usual) Add(place, op string, took time.Duration, end time.Time) {
	if u == nil || took < 0 {
		return
	}
	u.mu.Lock()
	if u.runs == nil {
		u.runs = map[usualKey][]usualRun{}
	}
	k := usualKey{place, op}
	runs := append(u.runs[k], usualRun{took: took, end: end})
	if len(runs) > UsualKept {
		runs = runs[len(runs)-UsualKept:]
	}
	u.runs[k] = runs
	if u.file != "" {
		u.dirty = true
		if !u.writing {
			u.writing, u.wrote = true, make(chan struct{})
			crash.Go("writing the usual durations", u.write)
		}
	}
	u.mu.Unlock()
}

func (u *Usual) write() {
	for {
		u.mu.Lock()
		if !u.dirty {
			u.writing = false
			close(u.wrote)
			u.mu.Unlock()
			return
		}
		u.dirty = false
		b, fsys, file := u.encode()
		u.mu.Unlock()
		if b != nil {
			_ = fsys.MkdirAll(filepath.Dir(file), 0o755)
			_ = fsys.WriteFile(file, b, 0o644)
		}
	}
}

func (u *Usual) Typical(place, op string) time.Duration {
	if u == nil {
		return 0
	}
	return middleOf(u.runsOf(place, op))
}

func (u *Usual) Forecast(place, op string, now time.Time) time.Duration {
	runs := u.runsOf(place, op)
	if n := len(runs); n >= ForecastRuns {
		last := runs[n-ForecastRuns:]
		recent := !slices.ContainsFunc(last, func(r usualRun) bool {
			return r.end.IsZero() || now.Sub(r.end) > ForecastWithin
		})
		if recent {
			return middleOf(last)
		}
	}
	return middleOf(runs)
}

func (u *Usual) Last(place, op string) time.Duration {
	runs := u.runsOf(place, op)
	if len(runs) == 0 {
		return 0
	}
	return runs[len(runs)-1].took
}

func (u *Usual) runsOf(place, op string) []usualRun {
	if u == nil {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.runs[usualKey{place, op}])
}

func middleOf(runs []usualRun) time.Duration {
	if len(runs) == 0 {
		return 0
	}
	ds := make([]time.Duration, len(runs))
	for i, r := range runs {
		ds[i] = r.took
	}
	slices.Sort(ds)
	return ds[len(ds)/2]
}

func (u *Usual) SetFile(fsys files.FS, file string) {
	if u == nil {
		return
	}
	var kept []usualRuns
	if b, err := fsys.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &kept)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fsys, u.file = fsys, file
	if u.runs == nil {
		u.runs = map[usualKey][]usualRun{}
	}
	for _, r := range kept {
		k := usualKey{r.Place, r.Op}
		was := make([]usualRun, len(r.Runs))
		for i, took := range r.Runs {
			was[i].took = took
			if i < len(r.Ends) {
				was[i].end = r.Ends[i]
			}
		}
		runs := append(was, u.runs[k]...)
		if len(runs) > UsualKept {
			runs = runs[len(runs)-UsualKept:]
		}
		u.runs[k] = runs
	}
}

type usualRuns struct {
	Place string          `json:"place"`
	Op    string          `json:"op"`
	Runs  []time.Duration `json:"runs"`
	Ends  []time.Time     `json:"ends,omitempty"`
}

func (u *Usual) encode() ([]byte, files.FS, string) {
	if u.file == "" {
		return nil, nil, ""
	}
	out := make([]usualRuns, 0, len(u.runs))
	for k, runs := range u.runs {
		r := usualRuns{Place: k.place, Op: k.op, Runs: make([]time.Duration, len(runs)), Ends: make([]time.Time, len(runs))}
		for i, run := range runs {
			r.Runs[i], r.Ends[i] = run.took, run.end
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(x, y usualRuns) int {
		return cmp.Or(strings.Compare(x.Place, y.Place), strings.Compare(x.Op, y.Op))
	})
	b, err := json.Marshal(out)
	if err != nil {
		return nil, nil, ""
	}
	return b, u.fsys, u.file
}

func (s *Store) Usual() *Usual {
	if s == nil {
		return nil
	}
	return &s.usual
}

func DefaultUsualFile(fsys files.FS) string {
	dir := DefaultFreezeDir(fsys)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "usual-times.json")
}

func (u *Usual) Wait() {
	if u == nil {
		return
	}
	u.mu.Lock()
	writing, wrote := u.writing, u.wrote
	u.mu.Unlock()
	if writing {
		<-wrote
	}
}
