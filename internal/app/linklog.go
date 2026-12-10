package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

type LinkLogEntry struct {
	At       time.Time `json:"at"`
	RemEnv   string    `json:"remoteEnvironment"`
	Terminal string    `json:"terminal,omitempty"`
	Event    string    `json:"event"`
	Error    string    `json:"error,omitempty"`
	Tries    int       `json:"tries,omitempty"`
	WaitedMs int       `json:"waitedMs,omitempty"`
}

func (a *App) logLink(remEnv, terminal, event string, err error, tries int) {
	log := a.LinkLog
	if log == nil {
		return
	}
	e := LinkLogEntry{At: a.now(), RemEnv: remEnv, Terminal: terminal, Event: event, Tries: tries}
	if err != nil {
		e.Error = err.Error()
	}
	a.background(func() { log.Record(e) })
}

func (a *App) logRemEnvReads(id core.ID, event string, err error) {
	name := string(id)
	if h, ok := a.State.RemEnv(id); ok {
		name = h.Name
	}
	a.logLink(name, "", event, err, 0)
}

func DefaultLinkLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "links.jsonl")
}
