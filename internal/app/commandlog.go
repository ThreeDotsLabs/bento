package app

import (
	"time"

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
