package core

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

const (
	grantAllowed = "allowed"
	grantAsks    = "asks"
)

func GrantKey(g GrantRef) string {
	holder := g.Caller
	if g.Scope == ScopeTask {
		holder = g.WorktreeID
	}
	k := "grants." + string(g.Scope) + "." + string(holder) + "."
	switch {
	case g.Show:
		return k + "show"
	case g.Change != nil:
		return k + "change." + g.Change.key()
	case g.Kind != "":
		return k + "kind." + string(g.Kind)
	case g.Read != nil:
		return k + "github." + readKey(*g.Read)
	}
	return k + g.Server + "." + g.Tool
}

func ShellGrantKey(g ShellGrant) string {
	return "grants.shell." + string(g.AgentID) + "." + string(g.PaneID) + "." + strconv.Itoa(g.Seq)
}

func readKey(g GitHubGrant) string {
	k := g.Repo + "." + cmpOr(string(g.Area), "all")
	if g.Number > 0 {
		k += "." + strconv.Itoa(g.Number)
	}
	return k
}

func (s *State) heldGrantWords(g GrantRef) (space ID, name string, w PermWords) {
	switch {
	case g.Show:
		if sp, _, _, ok := s.Pane(g.Caller); ok {
			space, name = sp.ID, sp.Name
		}
		return space, name, s.showGrantWords(g.Caller, false)
	case g.Change != nil:
		if sp, _, _, ok := s.Pane(g.Caller); ok {
			space, name = sp.ID, sp.Name
		}
		return space, name, s.changeGrantWords(g.Caller, *g.Change, false)
	case g.Kind != "":
		return "", "", sessionAllowWords([]ApprovalKind{g.Kind})
	case g.Scope == ScopeSession && g.Caller == CallerConcierge:
		w = PermissionWords(PermSubject{Scope: ScopeSession, Agent: "the Concierge", Server: g.Server, Tool: g.Tool, Read: g.Read})
		w.Who, w.Where, w.Until = "the Concierge", "in every space it works in", "until you quit bento"
		return "", "", w
	case g.Scope == ScopeSession:
		ps := PermSubject{Scope: ScopeSession, Agent: "the agent", Server: g.Server, Tool: g.Tool, Read: g.Read}
		if ag, ok := s.AgentForPane(g.Caller); ok && ag.Name != "" {
			ps.Agent = ag.Name
		}
		if sp, wt, _, ok := s.Pane(g.Caller); ok {
			ps.Worktree, ps.Space, space, name = wt.DisplayName(), sp.Name, sp.ID, sp.Name
		}
		return space, name, PermissionWords(ps)
	case g.Scope == ScopeTask:
		ps := PermSubject{Scope: ScopeTask, Read: g.Read}
		if sp, wt := s.worktree(g.WorktreeID); wt != nil {
			ps.Worktree, ps.Space, space, name = wt.DisplayName(), sp.Name, sp.ID, sp.Name
		}
		return space, name, PermissionWords(ps)
	}
	return "", "", PermWords{}
}

func heldChange(space ID, name, key, label, none, held string, given bool, on string) SettingsChange {
	ch := SettingsChange{Kind: ChangeOfPermission, SpaceID: space, SpaceName: name, Key: key, Label: label, By: SetByYou, On: on}
	if space != "" {
		ch.Side = SideMac
	}
	if given {
		ch.After, ch.BeforeLabel, ch.AfterLabel = grantAllowed, none, held
	} else {
		ch.Before, ch.BeforeLabel, ch.AfterLabel = grantAllowed, held, none
	}
	return ch
}

func (s *State) grantChange(g GrantRef, given bool, on string) SettingsChange {
	ref := g
	if g.Read != nil {
		ref.Read = &GitHubGrant{Repo: g.Read.Repo, Area: g.Read.Area, Number: g.Read.Number}
	}
	space, name, w := s.heldGrantWords(ref)
	what := strings.TrimSuffix(w.What, " without asking")
	ch := heldChange(space, name, GrantKey(ref), w.Who+" "+what, grantAsks, grantAllowed+", "+w.Until, given, on)
	ch.Grant = &ref
	return ch
}

func (s *State) shellChange(g ShellGrant, given bool, on string) SettingsChange {
	who := "the agent"
	if ag := s.agent(g.AgentID); ag != nil && ag.Name != "" {
		who = ag.Name
	}
	var space ID
	var name string
	if sp, wt, _, ok := s.Pane(g.PaneID); ok {
		who += " in " + wt.DisplayName()
		space, name = sp.ID, sp.Name
	}
	ch := heldChange(space, name, ShellGrantKey(g), who+" reads the output of "+g.Line+", read-only", "not allowed",
		grantAllowed+", until you close the shell's tab", given, on)
	ch.Shell = &ShellGrant{AgentID: g.AgentID, PaneID: g.PaneID, Seq: g.Seq, Line: g.Line, End: g.End}
	return ch
}

func everywhereReadChange(g GitHubGrant, given bool, on string) SettingsChange {
	r := GitHubGrant{Repo: g.Repo, Area: g.Area, Number: g.Number}
	ch := heldChange("", "", "permissions.everywhere.github."+readKey(r), "Every space: GitHub › "+r.Words(), grantAsks, "reads without asking", given, on)
	return ch
}

func (s *State) grantStands(g GrantRef) bool {
	same := func(x GitHubGrant) bool {
		return strings.EqualFold(x.Repo, g.Read.Repo) && x.Area == g.Read.Area && x.Number == g.Read.Number
	}
	switch {
	case g.Show:
		return s.ShowsWithoutAsking(g.Caller)
	case g.Change != nil:
		p := s.pane(g.Caller)
		return p != nil && slices.ContainsFunc(p.Grants, func(x PaneGrant) bool { return x.Change != nil && sameChangeGrant(*x.Change, *g.Change) })
	case g.Kind != "":
		return s.SessionAllow[g.Kind]
	case g.Scope == ScopeTask:
		_, wt := s.worktree(g.WorktreeID)
		return wt != nil && g.Read != nil && slices.ContainsFunc(wt.GitHubGrants, same)
	case g.Scope != ScopeSession:
		return false
	case g.Read != nil && g.Caller == CallerConcierge:
		return slices.ContainsFunc(s.MCP.Concierge, same)
	}
	grants := s.sessionToolGrants(g.Caller)
	if grants == nil {
		return false
	}
	return slices.ContainsFunc(*grants, func(x PaneGrant) bool {
		if g.Read != nil {
			return x.Read != nil && same(*x.Read)
		}
		return x.coversTool(g.Server, g.Tool)
	})
}

func (c SettingsChange) endsAtQuit() bool {
	return c.Shell != nil || c.Grant != nil && (c.Grant.Kind != "" || c.Grant.Caller == CallerConcierge)
}

func (s *State) SettingsUndoWhy(c SettingsChange) string {
	if why := c.UndoWhy(); why != "" {
		return why
	}
	if (c.Grant != nil || c.Shell != nil) && c.After == "" {
		return s.giveAgainWhy(c)
	}
	if pane, _, ok := ParseForwardKey(c.Key); ok {
		if pane != "" && s.pane(pane) == nil {
			return "its tab is closed: its forwards ended with it"
		}
		if later, ok := s.LaterChange(c); ok && later.After == c.Before {
			switch {
			case pane == "" && c.Before == "":
				return "the rule was removed since"
			case pane == "":
				return "the rule is back since"
			case c.Before == "":
				return "it is not forwarded now"
			}
			return "it is at " + c.Before + " now"
		}
	}
	switch {
	case c.Grant != nil && !s.grantStands(*c.Grant):
	case c.Shell != nil && !s.ShellGranted(c.Shell.PaneID, c.Shell.Seq, c.Shell.AgentID):
	default:
		return ""
	}
	if later, ok := s.LaterChange(c); ok && later.After == "" {
		return "it was taken back"
	}
	switch g := c.Grant; {
	case c.Shell != nil && s.pane(c.Shell.PaneID) == nil:
		return "it ended with the shell's tab"
	case c.Shell != nil && s.agent(c.Shell.AgentID) == nil:
		return "it ended with its agent"
	case c.Shell != nil:
		return "it ended when bento quit"
	case g.Kind != "" || g.Caller == CallerConcierge:
		return "it ended when bento quit"
	case g.Scope == ScopeTask:
		if _, wt := s.worktree(g.WorktreeID); wt == nil {
			return "it ended with its worktree"
		}
	case g.Scope == ScopeSession:
		if s.pane(g.Caller) == nil {
			return "it ended with its tab"
		}
	}
	return "it was taken back"
}

func (a *applier) grantMade(g GrantRef, given bool, on string) {
	a.made(a.s.grantChange(g, given, on))
}

func (a *applier) gitHubCellsMade(sp *Space, was []GitHubGrantRow, on string) {
	for _, ch := range gitHubGrantChanges(*sp, was, sp.GitHub) {
		ch.By, ch.On = SetByYou, on
		a.made(ch)
	}
}

func cloneGitHubRows(rows []GitHubGrantRow) []GitHubGrantRow {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Areas = maps.Clone(out[i].Areas)
		out[i].Writes = maps.Clone(out[i].Writes)
	}
	return out
}

func takeBackOn(quiet bool) string {
	if quiet {
		return onBalloonUndo
	}
	return "with Revoke"
}

const onBalloonUndo = "with Undo on the balloon"

func (s *State) giveAgainWhy(c SettingsChange) string {
	if later, ok := s.LaterChange(c); ok && later.After != "" {
		return "it was given again"
	}
	if c.Shell != nil {
		switch g := c.Shell; {
		case s.ShellGranted(g.PaneID, g.Seq, g.AgentID):
			return "it was given again"
		case s.pane(g.PaneID) == nil:
			return "it ended with the shell's tab"
		case s.agent(g.AgentID) == nil:
			return "it ended with its agent"
		case !s.TakenBackThisRun[c.ID]:
			return "it would have ended when bento quit"
		}
		return ""
	}
	g := *c.Grant
	switch {
	case s.grantStands(g):
		return "it was given again"
	case c.endsAtQuit():
		if !s.TakenBackThisRun[c.ID] {
			return "it would have ended when bento quit"
		}
	case g.Scope == ScopeTask:
		if _, wt := s.worktree(g.WorktreeID); wt == nil {
			return "it would have ended with its worktree, which is removed"
		}
	case g.Scope == ScopeSession:
		if s.pane(g.Caller) == nil {
			return "it would have ended with its tab, which is closed"
		}
	}
	return ""
}
