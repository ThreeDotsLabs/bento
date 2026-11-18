package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
)

type launch struct {
	At         time.Time    `json:"at"`
	Version    string       `json:"version"`
	Main       float64      `json:"mainMs"`
	Window     float64      `json:"windowMs"`
	FirstFrame float64      `json:"firstFrameMs"`
	Fonts      float64      `json:"fontsMs,omitempty"`
	Agents     float64      `json:"agentsMs,omitempty"`
	Queued     int          `json:"queued"`
	Steps      []launchStep `json:"steps,omitempty"`

	start   time.Time
	written bool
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
