package typepace

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/scrollpace"
)

const (
	gap            = time.Second
	echoWait       = time.Second
	lateWait       = time.Minute
	defaultRefresh = 60
)

type Typing struct {
	At       time.Time         `json:"at"`
	AtOnce   bool              `json:"atOnce"`
	Keys     int               `json:"keys"`
	Frames   int               `json:"frames"`
	Ms       int               `json:"ms"`
	TakenMs  scrollpace.Spread `json:"takenMs"`
	EchoMs   scrollpace.Spread `json:"echoMs"`
	DrawnMs  scrollpace.Spread `json:"drawnMs"`
	FrameMs  scrollpace.Spread `json:"frameMs"`
	LateKeys int               `json:"lateKeys,omitempty"`
	LateMs   scrollpace.Spread `json:"lateMs,omitzero"`
}

type Target struct {
	Pane string
	Out  uint64
}

type typed struct {
	left, taken time.Time
	to          Target
}

type Recorder struct {
	Done func(Typing)

	mu      sync.Mutex
	atOnce  bool
	refresh time.Duration

	lastOut time.Time

	last, prev            time.Time
	lastKey, keyed, asked bool
	quiet                 bool

	waiting, sent, echoed, drawing []typed
	frameStart                     time.Time
	inFrame                        bool
	lastTyped                      time.Time
	cur                            *Typing
	takens, echoes, drawns, frames []time.Duration
	lates                          []time.Duration
}

func (r *Recorder) SetAtOnce(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.atOnce = on
}

func (r *Recorder) SetRefresh(fps int) {
	if fps <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refresh = time.Second / time.Duration(fps)
}

func (r *Recorder) SetQuiet(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quiet = on
}

func (r *Recorder) Key(now time.Time, age time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.quiet {
		return
	}
	r.endIfOver(now)
	if r.cur == nil {
		r.cur = &Typing{At: now, AtOnce: r.atOnce}
		r.takens, r.echoes, r.drawns, r.frames = r.takens[:0], r.echoes[:0], r.drawns[:0], r.frames[:0]
		r.lates = r.lates[:0]
		r.sent, r.echoed, r.drawing = r.sent[:0], r.echoed[:0], r.drawing[:0]
	}
	r.cur.Keys++
	r.keyed = true
	r.waiting = append(r.waiting, typed{left: now.Add(-age)})
	r.lastTyped = now
}

func (r *Recorder) Output(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastOut = now
	if !r.atOnce || r.asked {
		return false
	}
	refresh := r.refresh
	if refresh <= 0 {
		refresh = time.Second / defaultRefresh
	}
	quiet := now.Sub(r.last) >= refresh
	afterKey := r.lastKey && r.last.Sub(r.prev) >= refresh
	if !quiet && !afterKey {
		return false
	}
	r.asked = true
	return true
}

func (r *Recorder) FrameStart(now time.Time, to Target) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prev, r.last = r.last, now
	r.lastKey, r.keyed, r.asked = r.keyed, false, false
	r.inFrame = false
	r.answer(now, to)
	if len(r.waiting) == 0 {
		r.endIfOver(now)
	}
	if r.cur == nil {
		return
	}
	r.inFrame, r.frameStart = true, now
	r.cur.Frames++
	for _, k := range r.waiting {
		r.takens = append(r.takens, now.Sub(k.left))
		if to.Pane == "" {
			continue
		}
		k.taken, k.to = now, to
		r.sent = append(r.sent, k)
	}
	r.waiting = r.waiting[:0]
	r.drawing, r.echoed = append(r.drawing[:0], r.echoed...), r.echoed[:0]
}

func (r *Recorder) answer(now time.Time, to Target) {
	left := r.sent[:0]
	for _, k := range r.sent {
		switch {
		case k.to.Pane != to.Pane:
			continue
		case to.Out == k.to.Out:
			left = append(left, k)
			continue
		}
		at := now
		if r.lastOut.After(k.taken) {
			at = r.lastOut
		}
		if at.Sub(k.taken) > echoWait {
			r.lates = append(r.lates, at.Sub(k.left))
			continue
		}
		r.echoes = append(r.echoes, at.Sub(k.left))
		r.echoed = append(r.echoed, k)
	}
	r.sent = left
}

func (r *Recorder) FrameEnd(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.inFrame || r.cur == nil {
		return
	}
	r.inFrame = false
	r.frames = append(r.frames, now.Sub(r.frameStart))
	for _, k := range r.drawing {
		r.drawns = append(r.drawns, now.Sub(k.left))
	}
	r.drawing = r.drawing[:0]
}

func (r *Recorder) endIfOver(now time.Time) {
	if r.cur == nil || now.Sub(r.lastTyped) < gap {
		return
	}
	if n := len(r.sent); n > 0 && now.Sub(r.sent[n-1].taken) < lateWait {
		return
	}
	for _, k := range r.sent {
		r.lates = append(r.lates, now.Sub(k.left))
	}
	r.sent = r.sent[:0]
	t := r.cur
	r.cur = nil
	t.Ms = int(r.lastTyped.Sub(t.At).Milliseconds())
	t.TakenMs, t.EchoMs = scrollpace.SpreadOf(r.takens), scrollpace.SpreadOf(r.echoes)
	t.DrawnMs, t.FrameMs = scrollpace.SpreadOf(r.drawns), scrollpace.SpreadOf(r.frames)
	t.LateKeys, t.LateMs = len(r.lates), scrollpace.SpreadOf(r.lates)
	if r.Done != nil {
		r.Done(*t)
	}
}

func line(t Typing) string {
	b, err := json.Marshal(t)
	if err != nil {
		return ""
	}
	return string(b) + "\n"
}
