package perf

import (
	"runtime/metrics"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

type Meters struct {
	mu      sync.Mutex
	draw    time.Duration
	frames  []time.Duration
	started atomic.Int64

	screen  string
	screens []ScreenChange
}

type ScreenChange struct {
	At     time.Time
	Screen string
}

const screenKeep = 3 * time.Second

var meterOrigin = time.Now()

const maxFrames = 512

func (m *Meters) FrameStart(now time.Time) {
	m.started.Store(m.since(now))
}

func (m *Meters) FrameEnd(now time.Time) {
	started := m.started.Swap(0)
	if started == 0 {
		return
	}
	d := time.Duration(m.since(now) - started)
	if d <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.draw += d
	if len(m.frames) < maxFrames {
		m.frames = append(m.frames, d)
	}
}

func (m *Meters) SetScreen(now time.Time, screen string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if screen == m.screen {
		return
	}
	m.screen = screen
	cut := 0
	for cut < len(m.screens) && now.Sub(m.screens[cut].At) > screenKeep {
		cut++
	}
	m.screens = append(m.screens[cut:], ScreenChange{At: now, Screen: screen})
}

func (m *Meters) Screen(at time.Time) (string, []ScreenChange) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var recent []ScreenChange
	for _, c := range m.screens {
		if at.Sub(c.At) <= screenKeep && !c.At.After(at) {
			recent = append(recent, c)
		}
	}
	return m.screen, recent
}

func (m *Meters) FrameAge(now time.Time) (time.Duration, bool) {
	started := m.started.Load()
	if started == 0 {
		return 0, false
	}
	return time.Duration(m.since(now) - started), true
}

func (m *Meters) since(now time.Time) int64 {
	return int64(now.Sub(meterOrigin)) + 1
}

func (m *Meters) drain() (time.Duration, []time.Duration) {
	m.mu.Lock()
	draw, frames := m.draw, m.frames
	m.draw, m.frames = 0, nil
	m.mu.Unlock()
	slices.Sort(frames)
	return draw, frames
}

var goMetrics = []metrics.Sample{
	{Name: "/memory/classes/heap/objects:bytes"},
	{Name: "/memory/classes/total:bytes"},
	{Name: "/memory/classes/heap/released:bytes"},
	{Name: "/cpu/classes/gc/total:cpu-seconds"},
	{Name: "/sched/goroutines:goroutines"},
}

var goMetricsMu sync.Mutex

type GCStat struct {
	Cycles uint64
	CPU    time.Duration
}

var gcMetrics = []metrics.Sample{
	{Name: "/gc/cycles/total:gc-cycles"},
	{Name: "/cpu/classes/gc/total:cpu-seconds"},
}

func ReadGC() GCStat {
	goMetricsMu.Lock()
	defer goMetricsMu.Unlock()
	metrics.Read(gcMetrics)
	return GCStat{
		Cycles: gcMetrics[0].Value.Uint64(),
		CPU:    time.Duration(gcMetrics[1].Value.Float64() * float64(time.Second)),
	}
}

func ReadGoStats() GoStats {
	goMetricsMu.Lock()
	defer goMetricsMu.Unlock()
	metrics.Read(goMetrics)
	var gs GoStats
	var total, released uint64
	for _, s := range goMetrics {
		switch s.Name {
		case "/memory/classes/heap/objects:bytes":
			gs.Heap = s.Value.Uint64()
		case "/memory/classes/total:bytes":
			total = s.Value.Uint64()
		case "/memory/classes/heap/released:bytes":
			released = s.Value.Uint64()
		case "/cpu/classes/gc/total:cpu-seconds":
			gs.GCCPU = time.Duration(s.Value.Float64() * float64(time.Second))
		case "/sched/goroutines:goroutines":
			gs.Goroutines = int(s.Value.Uint64())
		}
	}
	held := total - min(released, total)
	gs.Runtime = held - min(gs.Heap, held)
	return gs
}
