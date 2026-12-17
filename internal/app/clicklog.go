package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

func DefaultClickLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "clicks.jsonl")
}

type ClickLogEntry struct {
	At       time.Time `json:"at"`
	Pane     string    `json:"pane"`
	PaneKind string    `json:"paneKind,omitempty"`
	Step     string    `json:"step"`
	Col      int       `json:"col"`
	Row      int       `json:"row"`
	Link     string    `json:"link,omitempty"`
	Kind     string    `json:"kind,omitempty"`
	Around   string    `json:"around,omitempty"`
}

var linkKindWords = map[core.LinkKind]string{
	core.LinkOSC8:   "osc8",
	core.LinkURL:    "url",
	core.LinkPath:   "path",
	core.LinkRemEnv: "address",
	core.LinkImage:  "image",
	core.LinkCommit: "commit",
}

func (a *App) TermClicked(c core.TermClick) {
	log := a.ClickLog
	if log == nil {
		return
	}
	e := ClickLogEntry{
		At: a.now(), Pane: string(c.Pane), Step: c.Step, Col: c.Col, Row: c.Row,
		Link: c.Link, Kind: linkKindWords[c.Kind], Around: c.Around,
	}
	if _, _, p, ok := a.State.Pane(c.Pane); ok {
		e.PaneKind = string(p.Kind)
	}
	a.background(func() { log.Record(e) })
}

func (a *App) noteOpen(ev core.OpenLinkRequested, step, target string) {
	a.TermClicked(core.TermClick{Pane: ev.PaneID, Step: step, Link: target, Kind: ev.Kind})
}

func (a *App) openTargetNoted(ev core.OpenLinkRequested, target string) {
	a.openBehind(target, func(step string) { a.noteOpen(ev, step, target) })
}

func (a *App) openBehind(target string, said func(step string)) {
	open := a.OpenTarget
	a.background(func() {
		step := "opened"
		if err := open(target); err != nil {
			step = "open failed: " + err.Error()
		}
		a.post(func() { said(step) })
	})
}
