package app

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

type StateLogEntry struct {
	At    time.Time `json:"at"`
	What  string    `json:"what"`
	Error string    `json:"error,omitempty"`
}

func DefaultStateLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "state.jsonl")
}

const (
	StateRefusedTitle = "bento stopped saving its state"
	StateRefusedBody  = "Another bento saved the state after this one read it. To keep what that one saved, this one wrote nothing over it and saves nothing more: quit the other bento, then restart this one."
)

func savesRefused(err error) bool {
	var r interface{ WrittenByAnother() bool }
	return errors.As(err, &r) && r.WrittenByAnother()
}

func (a *App) saveSaid(err error) error {
	if !savesRefused(err) {
		return err
	}
	if !a.savesStopped {
		a.savesStopped = true
		log, entry := a.StateLog, StateLogEntry{At: a.now(), What: "stopped saving", Error: err.Error()}
		a.background(func() { log.Record(entry) })
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: StateRefusedTitle, Body: StateRefusedBody}})
	}
	return nil
}
