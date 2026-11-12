package perf

import (
	"fmt"
	"time"
)

const (
	peggedPercent = 85
	peggedFor     = 5 * time.Second
)

type Pegged struct {
	Start, End time.Time
	Thread     string
	ThreadID   uint64
	Peak       float64
	Band       string
	Seconds    int
}

func (p Pegged) Duration() time.Duration { return p.End.Sub(p.Start) }

type pegDetector struct {
	started time.Time
	last    time.Time
	open    bool
	peak    float64
	seconds int
	threads map[uint64]threadRun
	bands   map[string]float64
	terms   map[string]float64
}

type threadRun struct {
	name  string
	count int
}

func (d *pegDetector) feed(sm Sample) (Pegged, bool) {
	if sm.Busiest.CPU >= peggedPercent {
		if d.started.IsZero() {
			d.started = sm.At
			d.threads, d.bands, d.terms = map[uint64]threadRun{}, map[string]float64{}, map[string]float64{}
		}
		d.last = sm.At
		d.seconds++
		d.peak = max(d.peak, sm.Busiest.CPU)
		t := d.threads[sm.Busiest.ID]
		t.count++
		if t.name == "" {
			t.name = threadName(sm)
		}
		d.threads[sm.Busiest.ID] = t
		d.bands[sm.CPU.Band()] += cpuOfBand(sm.CPU)
		for _, ts := range sm.Terminals {
			d.terms[ts.Worktree+" · "+ts.Program] += ts.EmuCPU
		}
		if !d.open && sm.At.Sub(d.started) >= peggedFor-time.Second {
			d.open = true
		}
		return Pegged{}, false
	}
	if !d.open {
		d.reset()
		return Pegged{}, false
	}
	p := d.record()
	d.reset()
	return p, true
}

func (d *pegDetector) record() Pegged {
	p := Pegged{Start: d.started, End: d.last, Peak: d.peak, Seconds: d.seconds}
	best := 0
	for id, t := range d.threads {
		if t.count > best {
			best, p.ThreadID, p.Thread = t.count, id, t.name
		}
	}
	band, share := "", 0.0
	for b, v := range d.bands {
		if v > share {
			band, share = b, v
		}
	}
	p.Band = band
	if band == "terminal emulation" {
		term, busiest := "", 0.0
		for name, v := range d.terms {
			if v > busiest {
				term, busiest = name, v
			}
		}
		if term != "" {
			p.Band = fmt.Sprintf("%s · %s", band, term)
		}
	}
	return p
}

func (d *pegDetector) reset() {
	*d = pegDetector{}
}

func threadName(sm Sample) string {
	switch {
	case sm.Busiest.ID == sm.Main.ID:
		return "main"
	case sm.Busiest.Name != "":
		return sm.Busiest.Name
	default:
		return fmt.Sprintf("thread %d", sm.Busiest.ID)
	}
}

func cpuOfBand(c CPUSplit) float64 {
	return max(c.Draw, max(c.Emulation, max(c.GC, c.Other)))
}
