package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

type MoveLogEntry struct {
	At        time.Time `json:"at"`
	Move      string    `json:"move"`
	Agent     string    `json:"agent,omitempty"`
	Pane      core.ID   `json:"pane,omitempty"`
	From      core.ID   `json:"from,omitempty"`
	FromPlace string    `json:"fromPlace,omitempty"`
	FromPath  string    `json:"fromPath,omitempty"`
	To        core.ID   `json:"to,omitempty"`
	ToPlace   string    `json:"toPlace,omitempty"`
	ToPath    string    `json:"toPath,omitempty"`
	Step      string    `json:"step"`
	Outcome   string    `json:"outcome"`
	Error     string    `json:"error,omitempty"`
	Kept      string    `json:"kept,omitempty"`
	MoveID    core.ID   `json:"moveId,omitempty"`
	Keys      []string  `json:"keys,omitempty"`
}

func DefaultMoveLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "moves.jsonl")
}

func (a *App) logMove(run *continueRun, step string, err error) {
	if a.MoveLog == nil || run == nil {
		return
	}
	a.background(a.MoveLog.Next(a.moveLogEntry(run, step, err)))
}

func (a *App) logMoveOnUsersWord(ev core.MoveOnUsersWord) {
	a.logWaitingMove(ev.PaneID, "moved on the user's word: "+ev.Place+" listed nothing")
}

func (a *App) logWaitingMove(pane core.ID, step string) { a.logWaitingMoveErr(pane, step, nil) }

func (a *App) logWaitingMoveErr(pane core.ID, step string, err error) {
	run := a.continues[pane]
	if run == nil {
		_, _, p, ok := a.State.MovePane(pane)
		if !ok || p.ContinueNext == nil {
			return
		}
		run = &continueRun{caller: pane, pc: *p.ContinueNext, agent: a.callerAgentName(pane)}
	}
	a.logMove(run, step, err)
}

func (a *App) moveLogEntry(run *continueRun, step string, err error) MoveLogEntry {
	e := MoveLogEntry{At: a.now(), Agent: run.agent, Pane: run.caller, From: run.pc.From, To: run.pc.WorktreeID, Step: step, Outcome: "ok", MoveID: run.pc.ID, Keys: run.keys}
	e.Move = string(run.caller) + "@" + run.pc.Since.UTC().Format(time.RFC3339)
	if ag, ok := a.State.AgentForPane(run.caller); ok && e.Agent == "" {
		e.Agent = ag.Name
	}
	if _, wt, ok := a.worktreeOf(run.pc.From); ok {
		e.FromPlace, e.FromPath = a.State.PlaceName(wt.RemEnv), wt.Path
	}
	if _, wt, ok := a.worktreeOf(run.pc.WorktreeID); ok {
		e.ToPlace, e.ToPath = a.State.PlaceName(wt.RemEnv), wt.Path
	}
	if err != nil {
		e.Outcome, e.Error = "failed", err.Error()
	}
	return e
}
