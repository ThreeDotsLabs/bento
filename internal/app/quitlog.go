package app

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/perf"
)

const quitFirstStep = "start"

type quitStep struct {
	Name string
	Took time.Duration
}

type quitTabs struct {
	Kept, Ending            int
	History, Screen, Closed time.Duration
}

const (
	quitTabHistory = "history"
	quitTabScreen  = "screen"
	quitTabClose   = "close"
)

func (q *Quitting) Step(name string) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	at := q.now()
	q.closeStep(at)
	q.step, q.stepAt = name, at
}

func (q *Quitting) closeStep(at time.Time) {
	if q.step == "" {
		return
	}
	q.steps = append(q.steps, quitStep{Name: q.step, Took: at.Sub(q.stepAt)})
	q.step = ""
}

func (q *Quitting) clock() time.Time {
	if q == nil {
		return time.Time{}
	}
	return q.now()
}

func (q *Quitting) tab(kind string, since time.Time) time.Time {
	if q == nil {
		return time.Time{}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	at := q.now()
	took := at.Sub(since)
	switch kind {
	case quitTabHistory:
		q.tabs.History += took
	case quitTabScreen:
		q.tabs.Screen += took
	case quitTabClose:
		q.tabs.Closed += took
	}
	return at
}

func (q *Quitting) tabCounts(kept, ending int) {
	if q == nil {
		return
	}
	q.mu.Lock()
	q.tabs.Kept, q.tabs.Ending = kept, ending
	q.mu.Unlock()
}

type quitLine struct {
	At      time.Time      `json:"at"`
	Restart bool           `json:"restart"`
	Ms      float64        `json:"ms"`
	HeldBy  string         `json:"heldBy,omitempty"`
	Steps   []quitLineStep `json:"steps"`
	Tabs    quitLineTabs   `json:"tabs"`
}

type quitLineStep struct {
	Name string  `json:"name"`
	Ms   float64 `json:"ms"`
}

type quitLineTabs struct {
	Kept      int     `json:"kept"`
	Ending    int     `json:"ending"`
	HistoryMs float64 `json:"historyMs"`
	ScreenMs  float64 `json:"screenMs"`
	CloseMs   float64 `json:"closeMs"`
}

func quitMs(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (q *Quitting) line() quitLine {
	q.mu.Lock()
	defer q.mu.Unlock()
	at := q.now()
	l := quitLine{At: at, Restart: q.restart, Ms: quitMs(at.Sub(q.began)), Steps: make([]quitLineStep, 0, len(q.steps)+1)}
	for _, s := range q.steps {
		l.Steps = append(l.Steps, quitLineStep{Name: s.Name, Ms: quitMs(s.Took)})
	}
	if q.step != "" {
		l.Steps = append(l.Steps, quitLineStep{Name: q.step, Ms: quitMs(at.Sub(q.stepAt))})
	}
	l.HeldBy = q.held
	l.Tabs = quitLineTabs{Kept: q.tabs.Kept, Ending: q.tabs.Ending, HistoryMs: quitMs(q.tabs.History), ScreenMs: quitMs(q.tabs.Screen), CloseMs: quitMs(q.tabs.Closed)}
	return l
}

func (a *App) quitLogPath() string {
	if a.QuitLog != "" {
		return a.QuitLog
	}
	if a.Perf == nil {
		return ""
	}
	dir := perf.DefaultFreezeDir(a.Files)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "quits.jsonl")
}

const QuitBound = 10 * time.Second

func (a *App) KeepHeldQuit(q *Quitting) string {
	q.mu.Lock()
	q.held = q.step
	held := q.held
	q.mu.Unlock()
	a.keepQuit(q)
	return held
}

func (a *App) keepQuit(q *Quitting) {
	if q == nil {
		return
	}
	q.mu.Lock()
	kept := q.kept
	q.kept = true
	q.mu.Unlock()
	if kept {
		return
	}
	path := a.quitLogPath()
	if path == "" {
		return
	}
	b, err := json.Marshal(q.line())
	if err != nil {
		log.Printf("quits.jsonl: %v", err)
		return
	}
	f, err := a.Files.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("quits.jsonl: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		log.Printf("quits.jsonl: %v", err)
	}
}
