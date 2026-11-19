package perf

import (
	"math"
	"runtime"
	"slices"
	"strings"
	"time"
)

const HeatWindow = 10 * time.Second

const heatWarm = HeatWindow - time.Second

const heatHold = 20 * time.Second

const heatShowEvery = 5 * time.Second

const heatRankedFrom = 1

const (
	busyOn  = 0.85
	busyOff = 0.70
)

type HeatSettings struct {
	Threshold float64
	Busy      bool
	Cores     int
}

type HeatMark struct {
	CPU               float64
	Cores             int
	Since, Shown, Low time.Time
}

func (m HeatMark) OfMac() float64 { return ofMac(m.CPU, m.Cores) }

func ofMac(cpu float64, cores int) float64 {
	if cores <= 0 {
		return 0
	}
	return cpu / float64(cores)
}

type HeatRank struct {
	ID, SpaceID, WorktreeID string
	CPU                     float64
	Sandboxed               bool
}

type MacLoad struct {
	CPU, Bento          float64
	Terminals           float64
	Engine, EngineBento float64
	EngineName          string
	Cores               int
	Busy                bool
	Since               time.Time
	Shown               float64
	ShownAt             time.Time
}

func (l MacLoad) OfMac() float64 { return ofMac(l.Shown, l.Cores) }

func (l MacLoad) OfMacNow() float64 { return ofMac(l.CPU, l.Cores) }

func (l MacLoad) Share(cpu float64) float64 { return ofMac(cpu, l.Cores) }

func HeatTerminal(id string) string { return "t:" + id }
func HeatWorktree(id string) string { return "w:" + id }
func HeatSpace(id string) string    { return "s:" + id }

type heat struct {
	settings HeatSettings
	marks    map[string]HeatMark
	ranked   []HeatRank
	mac      MacLoad
	warm     bool
	before   map[string]HeatMark
	terms    map[string]int
	sums     map[string]float64
	rows     []HeatRank
}

func (s *Store) SetHeat(h HeatSettings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heat.settings = h
	clear(s.heat.marks)
	s.updateHeat()
}

func (s *Store) HeatOf(key string) (HeatMark, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.heat.marks[key]
	return m, ok
}

func (s *Store) HeatMarked() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.heat.marks) > 0 || s.heat.mac.Busy
}

func (s *Store) HeatRanked(dst []HeatRank) []HeatRank {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append(dst, s.heat.ranked...)
}

func (s *Store) MacLoad() (MacLoad, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.heat.mac, s.heat.warm
}

func (s *Store) MacBusy() (MacLoad, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.heat.mac, s.heat.mac.Busy
}

func (s *Store) Heat() HeatSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.heat.settings
}

func (s *Store) updateHeat() bool {
	h := &s.heat
	if h.marks == nil {
		h.marks, h.before = map[string]HeatMark{}, map[string]HeatMark{}
		h.terms, h.sums = map[string]int{}, map[string]float64{}
	}
	h.marks, h.before = h.before, h.marks
	clear(h.marks)
	before, beforeMac := h.before, h.mac
	h.ranked, h.mac, h.warm = h.ranked[:0], MacLoad{}, false
	if len(s.samples) == 0 {
		return len(before) > 0 || beforeMac.Busy
	}
	newest := s.samples[len(s.samples)-1].At
	if s.samples[0].At.After(newest.Add(-heatWarm)) {
		return len(before) > 0 || beforeMac.Busy
	}
	h.warm = true
	from := newest.Add(-HeatWindow)
	i := len(s.samples)
	for i > 0 && s.samples[i-1].At.After(from) {
		i--
	}
	window := s.samples[i:]
	n := float64(len(window))

	cores := h.settings.Cores
	if cores <= 0 {
		cores = runtime.NumCPU()
	}
	mac := MacLoad{Cores: cores}
	clear(h.terms)
	h.rows = h.rows[:0]
	for _, sm := range window {
		mac.CPU += sm.MachineCPU / n
		mac.Bento += sm.CPU.Total / n
		mac.Engine += sm.Engine.CPU / n
		mac.EngineBento += sm.Engine.Bento / n
		if sm.Engine.Name != "" {
			mac.EngineName = sm.Engine.Name
		}
		for _, t := range sm.Terminals {
			at, ok := h.terms[t.ID]
			if !ok {
				at = len(h.rows)
				h.terms[t.ID] = at
				h.rows = append(h.rows, HeatRank{ID: t.ID})
			}
			r := &h.rows[at]
			r.SpaceID, r.WorktreeID, r.Sandboxed = t.SpaceID, t.WorktreeID, t.Sandboxed
			r.CPU += t.CPU / n
			if !t.Sandboxed {
				mac.Terminals += t.CPU / n
			}
		}
	}
	clear(h.sums)
	for _, t := range window[len(window)-1].Terminals {
		r := h.rows[h.terms[t.ID]]
		if r.CPU >= heatRankedFrom {
			h.ranked = append(h.ranked, r)
		}
		if h.settings.Threshold <= 0 {
			continue
		}
		h.sums[HeatTerminal(t.ID)] += r.CPU
		if t.WorktreeID != "" {
			h.sums[HeatWorktree(t.WorktreeID)] += r.CPU
		}
		if t.SpaceID != "" {
			h.sums[HeatSpace(t.SpaceID)] += r.CPU
		}
	}
	slices.SortFunc(h.ranked, func(a, b HeatRank) int {
		switch {
		case a.CPU > b.CPU:
			return -1
		case a.CPU < b.CPU:
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})

	if t := h.settings.Threshold; t > 0 {
		for key, cpu := range h.sums {
			was, marked := before[key]
			if !marked {
				if cpu < t {
					continue
				}
				h.marks[key] = HeatMark{CPU: cpu, Cores: cores, Since: newest, Shown: newest}
				continue
			}
			m := was
			switch {
			case cpu >= t/2:
				m.Low = time.Time{}
			case m.Low.IsZero():
				m.Low = newest
			case newest.Sub(m.Low) > heatHold:
				continue
			}
			if newest.Sub(m.Shown) >= heatShowEvery {
				m.CPU, m.Shown = cpu, newest
			}
			m.Cores = cores
			h.marks[key] = m
		}
	}

	if h.settings.Busy {
		share := mac.CPU / float64(100*cores)
		mac.Busy = share >= busyOn || beforeMac.Busy && share >= busyOff
		mac.Since = newest
		if beforeMac.Busy {
			mac.Since = beforeMac.Since
		}
	}
	mac.Shown, mac.ShownAt = mac.CPU, newest
	if !beforeMac.ShownAt.IsZero() && newest.Sub(beforeMac.ShownAt) < heatShowEvery {
		mac.Shown, mac.ShownAt = beforeMac.Shown, beforeMac.ShownAt
	}
	h.mac = mac

	if len(before) != len(h.marks) || beforeMac.Busy != mac.Busy {
		return true
	}
	if mac.Busy && math.Round(beforeMac.OfMac()) != math.Round(mac.OfMac()) {
		return true
	}
	for key, m := range h.marks {
		if was, ok := before[key]; !ok || was.CPU != m.CPU {
			return true
		}
	}
	return false
}
