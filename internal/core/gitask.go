package core

import (
	"slices"
	"strings"
	"time"
)

type GitAsk struct {
	ID            ID
	PaneID        ID
	SpaceID       ID
	WorktreeID    ID
	Command       string
	Folder, Where string
	At            time.Time
}

type MainGitAnswer string

const (
	MainGitAsks    MainGitAnswer = ""
	MainGitAllowed MainGitAnswer = "allowed"
	MainGitRefused MainGitAnswer = "refused"
)

type GitAnswer string

const (
	GitAllowSession GitAnswer = "session"
	GitAllowSpace   GitAnswer = "space"
	GitDontAllow    GitAnswer = "dont"
	GitDontAskAgain GitAnswer = "dont-again"
)

const (
	GitAskedReason       = "bento asked the user to let git write here; wait for the answer."
	GitRefusedNote       = "bento: git stays read-only in the main checkout here; bento's commit tool puts the commit on a card for the user."
	GitRefusedForTabNote = "bento: git stays read-only in the main checkout here until the user closes your tab; bento's commit tool puts the commit on a card for the user."
	GitAllowedPrompt     = "git can write in the main checkout now: run it again"
)

type AskGit struct {
	Ask  GitAsk
	Tell bool
}

type AnswerGit struct {
	ID     ID
	Answer GitAnswer
	At     time.Time
}

type GitAsksChanged struct{ PaneID ID }

type GitAnswered struct {
	Ask    GitAsk
	Answer GitAnswer
}

func (AskGit) isCommand()         {}
func (AnswerGit) isCommand()      {}
func (GitAsksChanged) isEvent()   {}
func (GitAnswered) isEvent()      {}
func (a GitAnswer) allows() bool  { return a == GitAllowSession || a == GitAllowSpace }
func (a GitAnswer) refuses() bool { return a == GitDontAllow || a == GitDontAskAgain }

func (s *State) GitAsksOf(pane ID) []GitAsk {
	var out []GitAsk
	for _, x := range s.GitAsks {
		if x.PaneID == pane {
			out = append(out, x)
		}
	}
	return out
}

func (s *State) GitAskByID(id ID) (GitAsk, bool) {
	i := slices.IndexFunc(s.GitAsks, func(x GitAsk) bool { return x.ID == id })
	if i < 0 {
		return GitAsk{}, false
	}
	return s.GitAsks[i], true
}

func (s *State) waitsOnGit(pane ID) bool { return len(s.GitAsksOf(pane)) > 0 }

func (a *applier) applyGitAsks(cmd Command) error {
	switch c := cmd.(type) {
	case AskGit:
		ask := c.Ask
		p := a.s.pane(ask.PaneID)
		if p == nil {
			return NotFoundError{"pane", ask.PaneID}
		}
		if strings.TrimSpace(ask.Command) == "" {
			return ValidationError{"which git command"}
		}
		if p.MainGit != MainGitAsks || a.s.waitsOnGit(ask.PaneID) {
			return nil
		}
		ask.ID, ask.At = a.s.newID("gitask"), a.now
		if sp, wt, _, ok := a.s.Pane(ask.PaneID); ok {
			ask.SpaceID, ask.WorktreeID = sp.ID, wt.ID
		}
		a.s.GitAsks = append(a.s.GitAsks, ask)
		if ag := a.s.agentByPane(ask.PaneID); ag != nil && c.Tell {
			ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: "bento: " + GitAskedReason, Note: true, Created: a.now})
			a.emit(OutboxChanged{ag.ID})
		}
		a.emit(GitAsksChanged{PaneID: ask.PaneID})
		return nil
	case AnswerGit:
		ask, ok := a.s.GitAskByID(c.ID)
		if !ok {
			return NotFoundError{"git ask", c.ID}
		}
		if !c.Answer.allows() && !c.Answer.refuses() {
			return ValidationError{"unknown answer " + string(c.Answer)}
		}
		answered := []GitAsk{ask}
		if c.Answer == GitAllowSpace {
			answered = nil
			for _, x := range a.s.GitAsks {
				if x.SpaceID == ask.SpaceID {
					answered = append(answered, x)
				}
			}
		}
		for _, x := range answered {
			a.s.GitAsks = slices.DeleteFunc(a.s.GitAsks, func(y GitAsk) bool { return y.ID == x.ID })
			p := a.s.pane(x.PaneID)
			switch {
			case p == nil:
			case c.Answer == GitAllowSession && x.PaneID == ask.PaneID:
				p.MainGit = MainGitAllowed
			case c.Answer == GitDontAskAgain:
				p.MainGit = MainGitRefused
			}
			if ag := a.s.agentByPane(x.PaneID); ag != nil && c.Answer.refuses() {
				text := GitRefusedNote
				if c.Answer == GitDontAskAgain {
					text = GitRefusedForTabNote
				}
				ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: text, Note: true, Created: a.now})
				a.emit(OutboxChanged{ag.ID})
			}
			a.emit(GitAsksChanged{PaneID: x.PaneID})
			a.emit(GitAnswered{Ask: x, Answer: c.Answer})
		}
		return nil
	}
	return ErrUnknownCommand
}

func GitAskTitle(agent, space string) string {
	return agent + " wants to commit with git in " + space + "'s main checkout"
}

func MainCheckoutRisk(who string) string {
	return "Config and hooks stay read-only, but by redirecting config " + who + " could still add a hook that runs when you use git here."
}

func GitAnswerLine(answer GitAnswer, agent, space string, inTurn bool) string {
	restarts := agent + "'s sandbox restarts; the conversation goes on. "
	if inTurn {
		restarts = agent + "'s sandbox restarts when " + agent + "'s turn ends; the conversation goes on. "
	}
	switch answer {
	case GitAllowSession:
		return restarts + MainCheckoutRisk(agent)
	case GitAllowSpace:
		return "Every agent in " + space + ", now and later, until you take it back in Settings › " + space + " › Sandbox. " + restarts + MainCheckoutRisk(agent)
	case GitDontAllow:
		return "git stays read-only here; " + agent + " hears it can put the commit on a card for you instead."
	case GitDontAskAgain:
		return "git stays read-only here until you close " + agent + "'s tab; its git writes there are refused with no ask."
	}
	return ""
}
