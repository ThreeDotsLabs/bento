package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

type CommandLogEntry struct {
	At       time.Time `json:"at"`
	Sentence string    `json:"sentence"`
	What     string    `json:"what"`
	Read     []string  `json:"read,omitempty"`
}

func DefaultCommandLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "commands.jsonl")
}

func (a *App) recordTyped(now time.Time, sentence, what string, read []string) {
	log := a.CommandLog
	if log == nil || a.State.Settings.NoCommandLog {
		return
	}
	e := CommandLogEntry{At: now, Sentence: sentence, What: what, Read: read}
	a.background(func() { log.Record(e) })
}

func (a *App) recordRan(now time.Time, ev core.TypedRan) {
	a.recordTyped(now, ev.Sentence, "ran", ev.Steps)
	if a.FullCommandLog {
		if a.typedRead == nil {
			a.typedRead = map[string][]string{}
		}
		a.typedRead[ev.Sentence] = ev.Steps
	}
}

func (a *App) recordMisread(now time.Time, ev core.TypedMisread) {
	var read []string
	if a.FullCommandLog {
		read = a.typedRead[ev.Sentence]
		if ev.Read != "" {
			read = strings.Split(ev.Read, "\n")
		}
		delete(a.typedRead, ev.Sentence)
	}
	a.recordTyped(now, ev.Sentence, "misread", read)
}

func (a *App) recordNoted(now time.Time, ev core.SentenceNoted) {
	if a.FullCommandLog {
		a.recordTyped(now, ev.Sentence, ev.What, nil)
	}
}
