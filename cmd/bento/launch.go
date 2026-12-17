package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/typepace"
)

type launch struct {
	At          time.Time    `json:"at"`
	Version     string       `json:"version"`
	Main        float64      `json:"mainMs"`
	Window      float64      `json:"windowMs"`
	FirstFrame  float64      `json:"firstFrameMs"`
	Screen      string       `json:"screen,omitempty"`
	Focused     float64      `json:"focusedMs,omitempty"`
	Fonts       float64      `json:"fontsMs,omitempty"`
	Agents      float64      `json:"agentsMs,omitempty"`
	Queued      int          `json:"queued"`
	Shell       float64      `json:"shellMs,omitempty"`
	Prompt      float64      `json:"promptMs,omitempty"`
	SlowFrames  []launchStep `json:"slowFrames,omitempty"`
	FirstTyping *firstTyping `json:"firstTyping,omitempty"`
	Steps       []launchStep `json:"steps,omitempty"`

	start    time.Time
	written  bool
	agentsIn bool
}

const firstSeconds = 10 * time.Second

const slowFrame = 50 * time.Millisecond

type firstTyping struct {
	AtMs float64 `json:"atMs"`
	typepace.Typing
}

func (l *launch) focused(t time.Time, on bool) {
	if on && l.Focused == 0 {
		l.Focused = l.ms(t)
	}
}

func (l *launch) inFirstSeconds(t time.Time) bool {
	return l.FirstFrame > 0 && l.ms(t) <= l.FirstFrame+float64(firstSeconds/time.Millisecond)
}

func (l *launch) frame(begin, end time.Time, fonts bool) {
	took := end.Sub(begin)
	if took < slowFrame || !l.inFirstSeconds(begin) {
		return
	}
	name := "Frame"
	if fonts {
		name = "Frame (the Mac's fonts)"
	}
	l.SlowFrames = append(l.SlowFrames, launchStep{Name: name, At: l.ms(begin), Ms: float64(took.Microseconds()) / 1000})
}

func (l *launch) bootFrame(begin, end time.Time) {
	if took := end.Sub(begin); took >= slowFrame && l.FirstFrame == 0 {
		l.SlowFrames = append(l.SlowFrames, launchStep{Name: "Frame (empty, the boot runs)", At: l.ms(begin), Ms: float64(took.Microseconds()) / 1000})
	}
}

func (l *launch) typed(t typepace.Typing) {
	if l.FirstTyping != nil || !l.inFirstSeconds(t.At) {
		return
	}
	l.FirstTyping = &firstTyping{AtMs: l.ms(t.At), Typing: t}
}

func (l *launch) done(now time.Time) bool {
	if !l.agentsIn {
		return false
	}
	if l.FirstFrame > 0 && !l.inFirstSeconds(now) {
		return true
	}
	if l.Shell > 0 && l.Prompt == 0 {
		return false
	}
	return l.FirstTyping != nil
}

type launchStep struct {
	Name string  `json:"name"`
	At   float64 `json:"at"`
	Ms   float64 `json:"ms"`
	Live bool    `json:"live,omitempty"`
}

func launchSteps(t telemetry.Timeline, l *launch) []launchStep {
	var out []launchStep
	for _, s := range t.Spans {
		if s.Depth == 0 {
			continue
		}
		out = append(out, launchStep{
			Name: s.Name,
			At:   l.ms(t.Origin.Add(s.Start)),
			Ms:   float64(s.Duration().Microseconds()) / 1000,
			Live: s.Live,
		})
	}
	return out
}

func newLaunch() *launch {
	start := processStart()
	l := &launch{At: time.Now(), Version: version(), start: start}
	if start.IsZero() {
		l.start = launched
	}
	l.Main = l.ms(launched)
	return l
}

func (l *launch) ms(t time.Time) float64 {
	return float64(t.Sub(l.start).Microseconds()) / 1000
}

func (l launch) save() {
	dir := perf.DefaultFreezeDir(macFiles)
	if dir == "" {
		return
	}
	b, err := json.Marshal(l)
	if err != nil {
		return
	}
	path := filepath.Join(filepath.Dir(dir), "launches.jsonl")
	f, err := macFiles.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}
