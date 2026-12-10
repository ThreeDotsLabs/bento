package scrollpace

import (
	"encoding/json"
	"math"
	"slices"
	"sync"
	"time"
)

const gap = 150 * time.Millisecond

type Gesture struct {
	At           time.Time `json:"at"`
	AtOnce       bool      `json:"atOnce"`
	Events       int       `json:"events"`
	Frames       int       `json:"frames"`
	Ms           int       `json:"ms"`
	Carried      [4]int    `json:"carried"`
	WaitMs       Spread    `json:"waitMs"`
	FrameMs      Spread    `json:"frameMs"`
	Build        string    `json:"build,omitempty"`
	Where        string    `json:"where,omitempty"`
	Screen       string    `json:"screen,omitempty"`
	SinceFocusMs int       `json:"sinceFocusMs"`
	BentoCPU     float64   `json:"bentoCPU,omitempty"`
	MachineCPU   float64   `json:"machineCPU,omitempty"`
	Faults       int64     `json:"faults,omitempty"`
	TickMs       Spread    `json:"tickMs"`
	LayoutMs     Spread    `json:"layoutMs"`
	AfterMs      Spread    `json:"afterMs"`
	SubmitMs     Spread    `json:"submitMs"`
	DrawableMs   Spread    `json:"drawableMs"`
	CollectMs    Spread    `json:"collectMs"`
	GPUWaitMs    Spread    `json:"gpuWaitMs"`
	EncodeMs     Spread    `json:"encodeMs"`
	RouterMs     Spread    `json:"routerMs"`
	PresentMs    Spread    `json:"presentMs"`
	GPUMs        Spread    `json:"gpuMs"`
	Display      string    `json:"display,omitempty"`
}

type Frame struct {
	Tick, Layout, After, Submit                              time.Duration
	Drawable, Collect, GPUWait, Encode, Router, Present, GPU time.Duration
	Where, Screen                                            string
	Display                                                  string
}

const parts = 11

func (f Frame) durations() [parts]time.Duration {
	return [parts]time.Duration{f.Tick, f.Layout, f.After, f.Submit, f.Drawable, f.Collect, f.GPUWait, f.Encode, f.Router, f.Present, f.GPU}
}

type Counters struct {
	BentoCPU, MachineCPU time.Duration
	Faults               uint32
	Known                bool
}

type Spread struct {
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
	Max float64 `json:"max"`
}

type Recorder struct {
	Done  func(Gesture)
	Build string
	Probe func() Counters

	mu                     sync.Mutex
	atOnce                 bool
	waiting                []time.Time
	drawing                []time.Time
	frameStart             time.Time
	inFrame                bool
	last                   time.Time
	cur                    *Gesture
	waits                  []time.Duration
	frames                 []time.Duration
	parts                  [parts][]time.Duration
	where, screen, display string
	focused                bool
	focusedAt              time.Time
	began                  Counters
}

func (r *Recorder) Focus(at time.Time, on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.focused, r.focusedAt = on, at
}

func (r *Recorder) SetAtOnce(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.atOnce = on
}

func (r *Recorder) Event(now time.Time, age time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.endIfOver(now)
	if r.cur == nil {
		r.cur = &Gesture{At: now, AtOnce: r.atOnce, Build: r.Build, Where: r.where, Screen: r.screen, Display: r.display, SinceFocusMs: -1}
		if r.focused {
			r.cur.SinceFocusMs = int(now.Sub(r.focusedAt).Milliseconds())
		}
		r.waits, r.frames = r.waits[:0], r.frames[:0]
		for i := range r.parts {
			r.parts[i] = r.parts[i][:0]
		}
		r.began = Counters{}
		if r.Probe != nil {
			r.began = r.Probe()
		}
	}
	r.cur.Events++
	r.waiting = append(r.waiting, now.Add(-age))
	r.last = now
}

func (r *Recorder) FrameStart(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inFrame = false
	if len(r.waiting) == 0 {
		r.endIfOver(now)
	}
	if r.cur == nil {
		return
	}
	r.inFrame, r.frameStart = true, now
	r.drawing, r.waiting = append(r.drawing[:0], r.waiting...), r.waiting[:0]
	r.cur.Frames++
	r.cur.Carried[min(len(r.drawing), len(r.cur.Carried)-1)]++
}

func (r *Recorder) FrameEnd(now time.Time, f Frame) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.where, r.screen, r.display = f.Where, f.Screen, f.Display
	if !r.inFrame || r.cur == nil {
		return
	}
	r.inFrame = false
	r.frames = append(r.frames, now.Sub(r.frameStart))
	for i, d := range f.durations() {
		r.parts[i] = append(r.parts[i], d)
	}
	for _, left := range r.drawing {
		r.waits = append(r.waits, now.Sub(left))
	}
}

func (r *Recorder) endIfOver(now time.Time) {
	if r.cur == nil || now.Sub(r.last) < gap {
		return
	}
	g := r.cur
	r.cur = nil
	g.Ms = int(r.last.Sub(g.At).Milliseconds())
	g.WaitMs, g.FrameMs = spread(r.waits), spread(r.frames)
	g.TickMs, g.LayoutMs, g.AfterMs, g.SubmitMs = spread(r.parts[0]), spread(r.parts[1]), spread(r.parts[2]), spread(r.parts[3])
	g.DrawableMs, g.CollectMs, g.GPUWaitMs, g.EncodeMs = spread(r.parts[4]), spread(r.parts[5]), spread(r.parts[6]), spread(r.parts[7])
	g.RouterMs, g.PresentMs, g.GPUMs = spread(r.parts[8]), spread(r.parts[9]), spread(r.parts[10])
	if r.Probe != nil && r.began.Known {
		if end := r.Probe(); end.Known {
			if took := now.Sub(g.At); took > 0 {
				g.BentoCPU = percent(end.BentoCPU-r.began.BentoCPU, took)
				g.MachineCPU = percent(end.MachineCPU-r.began.MachineCPU, took)
			}
			g.Faults = int64(end.Faults - r.began.Faults)
		}
	}
	if r.Done != nil {
		r.Done(*g)
	}
}

func percent(cpu, took time.Duration) float64 {
	return math.Round(float64(cpu)/float64(took)*1000) / 10
}

func SpreadOf(d []time.Duration) Spread { return spread(d) }

func spread(d []time.Duration) Spread {
	if len(d) == 0 {
		return Spread{}
	}
	slices.Sort(d)
	at := func(q float64) float64 {
		return float64(d[int(float64(len(d)-1)*q)].Round(100*time.Microsecond).Microseconds()) / 1000
	}
	return Spread{P50: at(.5), P90: at(.9), Max: at(1)}
}

func line(g Gesture) string {
	b, err := json.Marshal(g)
	if err != nil {
		return ""
	}
	return string(b) + "\n"
}
