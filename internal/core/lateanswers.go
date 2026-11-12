package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const GitHubPassFor = 10 * time.Minute

type GitHubPass struct {
	Caller ID
	Repo   string
	Area   GitHubArea
	What   string
	Tool   string
	Until  time.Time
}

func (p GitHubPass) covers(caller ID, repo string, area GitHubArea, what, tool string, at time.Time) bool {
	return p.Caller == caller && strings.EqualFold(p.Repo, repo) && p.Area == area && p.What == what && p.Tool == tool && at.Before(p.Until)
}

func (s *State) GitHubPassOf(caller ID, repo string, area GitHubArea, what, tool string, at time.Time) bool {
	return slices.ContainsFunc(s.MCP.Passes, func(p GitHubPass) bool { return p.covers(caller, repo, area, what, tool, at) })
}

type TellLateAnswer struct {
	Caller ID
	Text   string
	Pass   *GitHubPass
	At     time.Time
}

type UseGitHubPass struct {
	Caller ID
	Repo   string
	Area   GitHubArea
	What   string
	Tool   string
	At     time.Time
}

type GitHubReadCallEnded struct{ ID ID }

type MCPSignInCallEnded struct {
	Caller ID
	URL    string
}

func (TellLateAnswer) isCommand()      {}
func (UseGitHubPass) isCommand()       {}
func (GitHubReadCallEnded) isCommand() {}
func (MCPSignInCallEnded) isCommand()  {}

func (a *applier) applyLate(cmd Command) error {
	switch c := cmd.(type) {
	case TellLateAnswer:
		if c.Pass != nil {
			a.s.MCP.Passes = slices.DeleteFunc(a.s.MCP.Passes, func(p GitHubPass) bool { return !c.At.Before(p.Until) })
			a.s.MCP.Passes = append(a.s.MCP.Passes, *c.Pass)
		}
		ag := a.s.agentByPane(c.Caller)
		if ag == nil || strings.TrimSpace(c.Text) == "" {
			return nil
		}
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: c.Text, Late: true, Created: c.At})
		a.emit(OutboxChanged{ag.ID})
		return nil
	case UseGitHubPass:
		i := slices.IndexFunc(a.s.MCP.Passes, func(p GitHubPass) bool { return p.covers(c.Caller, c.Repo, c.Area, c.What, c.Tool, c.At) })
		if i < 0 {
			return NotFoundError{"pass for the read", c.Caller}
		}
		a.s.MCP.Passes = slices.Delete(a.s.MCP.Passes, i, i+1)
		return nil
	case GitHubReadCallEnded:
		for i := range a.s.MCP.GitHubReads {
			if r := &a.s.MCP.GitHubReads[i]; r.ID == c.ID && !r.CallGone {
				r.CallGone = true
				a.emit(MCPChanged{})
			}
		}
		return nil
	case MCPSignInCallEnded:
		for i := range a.s.MCP.SignIns {
			if w := &a.s.MCP.SignIns[i]; w.Caller == c.Caller && w.URL == c.URL && !w.CallGone {
				w.CallGone = true
				a.emit(MCPChanged{})
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) asksRestarted() {
	for i := range a.s.MCP.GitHubReads {
		a.s.MCP.GitHubReads[i].CallGone = true
	}
	for i := range a.s.MCP.SignIns {
		a.s.MCP.SignIns[i].CallGone = true
	}
}

func (s *State) GitHubReadLate(r GitHubRead, allow GitHubAllow) string {
	if r.Caller == CallerConcierge {
		return ""
	}
	call, again := "Your read", "make the read again"
	if r.Tool != "" {
		call, again = "Your "+r.Tool+" call", "call "+r.Tool+" again"
	}
	switch allow {
	case DontAllow:
		return "bento: the user didn't allow you to read " + r.Object() + ". " + call + " had ended before they answered."
	case AllowOnce:
		return "bento: the user allowed you to read " + r.Object() + " once. " + call + " had ended before they answered: " +
			again + " within " + strconv.Itoa(int(GitHubPassFor/time.Minute)) + " minutes and it goes through, once."
	}
	return "bento: the user allowed you to read " + s.grantWords(r, allow) + ". " + call + " had ended before they answered: " + again + ", it goes through now."
}

func (s *State) GitHubReadLateAt(r GitHubRead, scope GrantScope, g GitHubGrant) string {
	if r.Caller == CallerConcierge {
		return ""
	}
	call, again := "Your read", "make the read again"
	if r.Tool != "" {
		call, again = "Your "+r.Tool+" call", "call "+r.Tool+" again"
	}
	how := ""
	switch scope {
	case ScopeSession:
		how = " for this session, until the user closes your tab"
	case ScopeTask:
		if _, wt := s.worktree(r.WorktreeID); wt != nil {
			how = " in " + wt.DisplayName() + ", until " + wt.DisplayName() + " is removed"
		}
	case ScopeSpace:
		if sp := s.space(r.SpaceID); sp != nil {
			how = ", as every agent of " + sp.Name + " may, until the user takes it back in its Space Settings"
		}
	case ScopeEverywhere:
		how = ", as every agent in every space may, until the user takes it back in Settings › Permissions"
	}
	return "bento: the user allowed you to read " + g.Words() + how + ". " + call + " had ended before they answered: " + again + ", it goes through now."
}

func (s *State) grantWords(r GitHubRead, allow GitHubAllow) string {
	what := r.Area.Reading() + " of " + r.Repo
	switch allow {
	case AllowObjectForTask:
		what = r.Object()
	case AllowRepoForTask:
		what = "everything readable in " + r.Repo
	case AllowInSpace:
		if sp := s.space(r.SpaceID); sp != nil {
			return what + ", as every agent of " + sp.Name + " may, until the user takes it back in its Space Settings"
		}
	}
	if _, wt := s.worktree(r.WorktreeID); wt != nil {
		return what + " in " + wt.DisplayName() + ", until " + wt.DisplayName() + " is removed"
	}
	return what
}

func SignInLate(w MCPSignIn, signedIn bool) string {
	call := "Your call of " + w.Server
	if w.Tool != "" {
		call = "Your " + w.Server + " · " + w.Tool + " call"
	}
	switch {
	case !signedIn:
		return "bento: the user chose not to use " + w.Server + " now: go on without it. " + call + " had ended before they answered."
	case w.Tool == "":
		return "bento: the user signed in to " + w.Server + " in bento: its tools are listed now. " + call + " had ended before that."
	}
	return "bento: the user signed in to " + w.Server + " in bento. " + call + " had ended before that: call " + w.Tool + " again, it goes through now."
}
