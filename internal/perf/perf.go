package perf

import (
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Sample struct {
	At              time.Time
	CPU             CPUSplit
	Mem             MemSplit
	Goroutines      int
	FrameP95        time.Duration
	GPU, GPUMachine float64
	GPUKnown        bool
	Busiest, Main   Thread
	MachineCPU      float64
	Terminals       []TerminalSample
	Engine          EngineSample
}

type EngineSample struct {
	Known   bool
	Name    string
	CPU     float64
	Mem     uint64
	Bento   float64
	Latency time.Duration
	Silent  time.Duration
}

type CPUSplit struct {
	Total, Draw, Emulation, GC, Other float64
}

func (c CPUSplit) Band() string {
	switch {
	case c.Draw >= c.Emulation && c.Draw >= c.GC && c.Draw >= c.Other:
		return "drawing the window"
	case c.Emulation >= c.GC && c.Emulation >= c.Other:
		return "terminal emulation"
	case c.GC >= c.Other:
		return "garbage collection"
	default:
		return "git, GitHub, everything else"
	}
}

type MemSplit struct {
	Footprint, GoHeap, GoRuntime, Outside uint64
}

type Thread struct {
	ID   uint64
	Name string
	CPU  float64
}

type TerminalSample struct {
	ID                  string
	Space               string
	Worktree            string
	Program             string
	SpaceID, WorktreeID string
	CPU                 float64
	Mem                 uint64
	Procs               int
	EmuCPU              float64
	Output              float64
	Buffer              uint64
	Sandboxed           bool
	MemLimit            uint64
	PidsLimit           uint64
	Throttled           float64
	NetIn, NetOut       float64
	DiskRead, DiskWrite float64
}

type Store struct {
	fsys     files.FS
	mu       sync.RWMutex
	samples  []Sample
	keep     time.Duration
	pegged   []Pegged
	freezes  []Freeze
	events   []Event
	starts   []*Tracer
	startLog string
	calls    engineCalls
	ooms     []OOM
	heat     heat
	usual    Usual
}

type Event struct {
	At     time.Time
	Name   string
	Detail string
}

const DefaultKeep = time.Hour

func NewStore(d time.Duration) *Store {
	if d <= 0 {
		d = time.Hour
	}
	return &Store{keep: d}
}

func (s *Store) Keep() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.keep
}

func (s *Store) SetKeep(d time.Duration) {
	if d <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keep = d
	if len(s.samples) > 0 {
		s.trim(s.samples[len(s.samples)-1].At)
	}
}

func (s *Store) Add(sm Sample) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.samples = append(s.samples, sm)
	s.trim(sm.At)
	return s.updateHeat()
}

func (s *Store) trim(now time.Time) {
	cut := now.Add(-s.keep)
	i := 0
	for i < len(s.samples) && s.samples[i].At.Before(cut) {
		i++
	}
	if i == 0 {
		return
	}
	if i > len(s.samples)/2 {
		rest := make([]Sample, len(s.samples)-i)
		copy(rest, s.samples[i:])
		s.samples = rest
		return
	}
	s.samples = s.samples[i:]
}

func (s *Store) Samples(d time.Duration) []Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.samples) == 0 {
		return nil
	}
	cut := s.samples[len(s.samples)-1].At.Add(-d)
	i := len(s.samples)
	for i > 0 && !s.samples[i-1].At.Before(cut) {
		i--
	}
	out := make([]Sample, len(s.samples)-i)
	copy(out, s.samples[i:])
	return out
}

func (s *Store) Last() (Sample, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.samples) == 0 {
		return Sample{}, false
	}
	return s.samples[len(s.samples)-1], true
}

func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.samples)
}

func (s *Store) AddEvent(at time.Time, name, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, Event{At: at, Name: name, Detail: detail})
	cut := at.Add(-s.keep)
	i := 0
	for i < len(s.events) && s.events[i].At.Before(cut) {
		i++
	}
	s.events = s.events[i:]
}

func (s *Store) EventsBetween(from, to time.Time) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Event
	for _, e := range s.events {
		if !e.At.Before(from) && !e.At.After(to) {
			out = append(out, e)
		}
	}
	return out
}

func (s *Store) Events(d time.Duration) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.events) == 0 {
		return nil
	}
	last := s.events[len(s.events)-1].At
	if sm, ok := s.lastLocked(); ok {
		last = sm.At
	}
	cut := last.Add(-d)
	out := make([]Event, 0, len(s.events))
	for _, e := range s.events {
		if !e.At.Before(cut) {
			out = append(out, e)
		}
	}
	return out
}

func (s *Store) lastLocked() (Sample, bool) {
	if len(s.samples) == 0 {
		return Sample{}, false
	}
	return s.samples[len(s.samples)-1], true
}

func (s *Store) addPegged(p Pegged) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pegged = append(s.pegged, p)
	if len(s.pegged) > maxRecords {
		s.pegged = s.pegged[len(s.pegged)-maxRecords:]
	}
}

func (s *Store) Pegged() []Pegged {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return reversed(s.pegged)
}

func (s *Store) LastPegged() (Pegged, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.pegged) == 0 {
		return Pegged{}, false
	}
	return s.pegged[len(s.pegged)-1], true
}

func (s *Store) LastFreeze() (Freeze, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.freezes) == 0 {
		return Freeze{}, false
	}
	return s.freezes[len(s.freezes)-1], true
}

func (s *Store) addFreeze(f Freeze) {
	f = f.light()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.freezes = append(s.freezes, f)
	if len(s.freezes) > maxRecords {
		s.freezes = s.freezes[len(s.freezes)-maxRecords:]
	}
}

func (s *Store) SetFreezes(f []Freeze) {
	found := reversed(f)
	for i := range found {
		found[i] = found[i].light()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.freezes = append(found, s.freezes...)
	if len(s.freezes) > maxRecords {
		s.freezes = s.freezes[len(s.freezes)-maxRecords:]
	}
}

func (s *Store) Freezes() []Freeze {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return reversed(s.freezes)
}

const maxRecords = 50

func reversed[T any](in []T) []T {
	out := make([]T, len(in))
	for i, v := range in {
		out[len(in)-1-i] = v
	}
	return out
}

type OOM struct {
	At       time.Time
	Pane     string
	Worktree string
	Program  string
	Limit    uint64
}

func (s *Store) AddOOM(o OOM) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ooms = append(s.ooms, o)
	if len(s.ooms) > maxRecords {
		s.ooms = s.ooms[len(s.ooms)-maxRecords:]
	}
}

func (s *Store) OOMs() []OOM {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return reversed(s.ooms)
}
