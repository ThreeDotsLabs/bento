package scrollpace

import (
	"encoding/json"
	"slices"
	"sync"
	"time"
)

const gap = 150 * time.Millisecond

type Gesture struct {
	At      time.Time `json:"at"`
	AtOnce  bool      `json:"atOnce"`
	Events  int       `json:"events"`
	Frames  int       `json:"frames"`
	Ms      int       `json:"ms"`
	Carried [4]int    `json:"carried"`
	WaitMs  Spread    `json:"waitMs"`
	FrameMs Spread    `json:"frameMs"`
}

type Spread struct {
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
	Max float64 `json:"max"`
}

type Recorder struct {
	Done func(Gesture)

	mu         sync.Mutex
	atOnce     bool
	waiting    []time.Time
	drawing    []time.Time
	frameStart time.Time
	inFrame    bool
	last       time.Time
	cur        *Gesture
	waits      []time.Duration
	frames     []time.Duration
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
		r.cur = &Gesture{At: now, AtOnce: r.atOnce}
		r.waits, r.frames = r.waits[:0], r.frames[:0]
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

func (r *Recorder) FrameEnd(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.inFrame || r.cur == nil {
		return
	}
	r.inFrame = false
	r.frames = append(r.frames, now.Sub(r.frameStart))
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
	if r.Done != nil {
		r.Done(*g)
	}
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
