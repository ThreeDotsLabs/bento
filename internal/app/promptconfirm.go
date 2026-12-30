package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

const promptConfirmWait = 15 * time.Second

type unconfirmedPrompt struct {
	agentID core.ID
	text    string
	typed   time.Time
}

func (a *App) awaitPromptHook(s *session, ag core.Agent, text string, idle bool) *unconfirmedPrompt {
	if s == nil || !ag.Ready || !idle || strings.HasPrefix(strings.TrimSpace(text), "/") {
		return nil
	}
	s.unconfirmed = &unconfirmedPrompt{agentID: ag.ID, text: text}
	return s.unconfirmed
}

func (a *App) promptTyped(s *session, u *unconfirmedPrompt, typed time.Time) {
	if u != nil && s.unconfirmed == u {
		u.typed = typed
	}
}

func (a *App) promptNotTyped(s *session, u *unconfirmedPrompt) {
	if u != nil && s.unconfirmed == u {
		s.unconfirmed = nil
	}
}

func (a *App) checkPromptConfirmed(now time.Time, ev agent.Event) {
	s := a.sessions.get(ev.PaneID)
	if s != nil && s.unconfirmed != nil && ev.StopRefused {
		s.unconfirmed = nil
		return
	}
	if s == nil || s.unconfirmed == nil || ev.Hook != agent.HookUserPromptSubmit || ev.AgentID != "" || agent.TaskNotice(ev) {
		return
	}
	u := s.unconfirmed
	s.unconfirmed = nil
	if u.typed.IsZero() {
		u.typed = now
	}
	a.logDelivery(u, "confirmed", now)
}

func (a *App) tickUnconfirmed(now time.Time) {
	for _, s := range a.sessions.each() {
		u := s.unconfirmed
		if u == nil || u.typed.IsZero() || now.Before(u.typed.Add(promptConfirmWait)) {
			continue
		}
		s.unconfirmed = nil
		a.logDelivery(u, "unconfirmed", now)
		ag, ok := a.State.Agent(u.agentID)
		if !ok {
			continue
		}
		sp, wt := a.whereIs(ag)
		a.apply(now, core.AddNotice{Notice: core.Notice{
			Title:      "Not sure " + agentName(ag) + " in " + sp.Name + " / " + wt.DisplayName() + " got the message",
			Body:       "bento typed \"" + messageGist(u.text) + "\" and pressed " + core.ReturnKey() + ", but " + agentName(ag) + " didn't say it started on it. If the message still stands in its input, press " + core.ReturnKey() + " there.",
			Kind:       core.NotSureNoticeKind,
			WorktreeID: wt.ID,
			Actions:    []core.NoticeAction{{Label: "Show Tab", Cmd: core.FocusAgent{ID: ag.ID}}},
		}})
	}
}

func messageGist(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if r := []rune(line); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return line
}

type DeliveryLogEntry struct {
	At       time.Time `json:"at"`
	Agent    string    `json:"agent"`
	Space    string    `json:"space"`
	Worktree string    `json:"worktree"`
	Chars    int       `json:"chars"`
	Outcome  string    `json:"outcome"`
	WaitedMs int64     `json:"waitedMs"`
}

func (a *App) logDelivery(u *unconfirmedPrompt, outcome string, now time.Time) {
	log := a.DeliveryLog
	if log == nil {
		return
	}
	e := DeliveryLogEntry{At: u.typed, Chars: len([]rune(u.text)), Outcome: outcome, WaitedMs: now.Sub(u.typed).Milliseconds()}
	if ag, ok := a.State.Agent(u.agentID); ok {
		sp, wt := a.whereIs(ag)
		e.Agent, e.Space, e.Worktree = agentName(ag), sp.Name, wt.DisplayName()
	}
	a.background(func() { log.Record(e) })
}

func DefaultDeliveryLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "deliveries.jsonl")
}
