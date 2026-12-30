package core

import (
	"slices"
	"strings"
	"time"
)

const (
	SuggestFirstTask         = "first-task"
	SuggestFirstTaskInFolder = "first-task-in-folder"
	SuggestBackground        = "background-task"
	SuggestMissedWait        = "missed-wait"
	SuggestSandbox           = "sandbox"
	SuggestOverview          = "overview"
	SuggestOverviewDeck      = "overview-deck"
)

const (
	MissedWait        = 2 * time.Minute
	overviewAgents    = 4
	actionOverview    = "nav.overview"
	actionNewWorktree = "worktree.new"
)

type OpenNewWorktree struct{ SpaceID ID }

func (OpenNewWorktree) isCommand() {}

type OpenSandboxSettings struct{ SpaceID ID }

func (OpenSandboxSettings) isCommand() {}

type WindowBack struct{ Away, At time.Time }

func (WindowBack) isEvent() {}

type BackgroundTaskStarted struct{ AgentID ID }

func (BackgroundTaskStarted) isEvent() {}

const StartAndOpenKey = "‹start and open›"

const NewWorktreeKey = "‹new worktree›"

var firstTaskSuggestion = firstTaskOf(false, Suggestion{
	Rank:      0,
	ID:        SuggestFirstTask,
	Line:      "Press " + NewWorktreeKey + ", or + in the title bar, and say what you want done.",
	LaterLine: "Press New Worktree… and say what you want done.",
	Buttons:   []SuggestionButton{{Label: "New Worktree…", Key: actionNewWorktree, Do: openFirstTask}},
})

var firstTaskInFolderSuggestion = firstTaskOf(true, Suggestion{
	Rank:    1,
	ID:      SuggestFirstTaskInFolder,
	Line:    "Press " + NewTaskLabel + " and say what you want done.",
	Buttons: []SuggestionButton{{Label: NewTaskLabel, Do: openFirstTask}},
})

const NewTaskLabel = "New Task…"

func openFirstTask(sub SuggestionSubject) Command { return OpenNewWorktree{SpaceID: sub.SpaceID} }

func firstTaskOf(noGit bool, sg Suggestion) Suggestion {
	sg.AtOnce, sg.PerSpace = true, true
	sg.Title = "‹space› is ready for its first task"
	sg.DueNow = func(s *State) (SuggestionSubject, bool) {
		sp := s.space(s.ActiveSpaceID)
		if sp == nil || sp.FirstSheet == "" || sp.NoGit != noGit || sp.FirstTaskSaid || len(sp.Worktrees) == 0 {
			return SuggestionSubject{}, false
		}
		return SuggestionSubject{SpaceID: sp.ID, Space: sp.Name}, true
	}
	sg.Holds = func(s *State, sub SuggestionSubject) bool { return s.ActiveSpaceID == sub.SpaceID }
	sg.Retired = func(s *State, sub SuggestionSubject) bool {
		sp := s.space(sub.SpaceID)
		return sp != nil && sp.FirstSheet == ""
	}
	sg.Replaces = func(_ *State, _ SuggestionSubject, n Notice) bool {
		return n.Suggestion == SuggestFirstTask || n.Suggestion == SuggestFirstTaskInFolder
	}
	return sg
}

var backgroundSuggestion = Suggestion{
	ID: SuggestBackground, Rank: 2, AtOnce: true,
	DueOn: func(s *State, ev Event) (SuggestionSubject, bool) {
		started, ok := ev.(BackgroundTaskStarted)
		if !ok || !s.Settings.AgentTabUnopened {
			return SuggestionSubject{}, false
		}
		ag, ok := s.Agent(started.AgentID)
		if tab, front := s.ActiveTab(); front && tab.ID == ag.TabID {
			return SuggestionSubject{}, false
		}
		return SuggestionSubject{SpaceID: ag.SpaceID, AgentID: ag.ID, Agent: ag.Name}, ok
	},
	Now: func(s *State, sub SuggestionSubject) (SuggestionSubject, bool) {
		ag, ok := s.Agent(sub.AgentID)
		return sub, ok && !ag.Exited && !ag.Asleep && s.AgentStatus(&ag) != Blocked && s.TaskStageOf(ag.PaneID).Runs
	},
	Holds: func(s *State, sub SuggestionSubject) bool {
		ag, ok := s.Agent(sub.AgentID)
		return ok && s.AgentStatus(&ag) == Working && !s.MayBeDone(&ag)
	},
	Retired: func(s *State, _ SuggestionSubject) bool { return !s.Settings.AgentTabUnopened },
	Replaces: func(s *State, sub SuggestionSubject, n Notice) bool {
		ag, ok := s.Agent(sub.AgentID)
		if !ok || n.Kind != CreateKind || !n.Info || n.Progress != nil && n.Progress.Running {
			return false
		}
		wt, ok := s.Worktree(ag.WorktreeID)
		return ok && n.SpaceID == ag.SpaceID && n.Branch == wt.Branch
	},
	Title:      "‹agent› is working in the background",
	LaterTitle: "‹agent› started in the background",
	Line:       "Its row is on the left, under ‹space›. bento counts it in Needs you when it asks for something or is done.",
	LineWhen:   agentRowOnTheLeft,
	Third:      "To open a task as it starts, choose Start and Open (" + StartAndOpenKey + ").",
	Buttons:    []SuggestionButton{{Label: "Open ‹agent›", Do: func(sub SuggestionSubject) Command { return FocusAgent{ID: sub.AgentID} }}},
}

func (s *State) BackgroundBubble(agent ID) (Notice, bool) {
	if s.Settings.Suggestions.ByID[SuggestBackground].Subject.AgentID != agent {
		return Notice{}, false
	}
	i := slices.IndexFunc(s.Notices, func(n Notice) bool { return n.Suggestion == SuggestBackground })
	if i < 0 {
		return Notice{}, false
	}
	return s.Notices[i], true
}

func agentRowOnTheLeft(s *State, _ SuggestionSubject) bool {
	for _, w := range SizedWindows {
		if w.Key != "spaces" && (w.Key != "agents" || !s.Sidebar.AgentsGrouped) {
			continue
		}
		if c := s.WindowColumnOf(w); c.Open && !c.InRow && !c.Right {
			return true
		}
	}
	return false
}

func (a *applier) openedAgentTab(tabID ID) {
	if !a.s.Settings.AgentTabUnopened || a.navLanding || a.madeNow(tabID) {
		return
	}
	if tabID == a.s.opensItself {
		a.s.opensItself = ""
		return
	}
	if _, t := a.s.tabHome(tabID); t != nil && slices.ContainsFunc(t.Panes, func(p Pane) bool { return p.Kind == PaneAgent }) {
		a.s.Settings.AgentTabUnopened = false
	}
}

func (a *applier) madeNow(tab ID) bool {
	return slices.ContainsFunc(a.events, func(ev Event) bool { o, ok := ev.(TabOpened); return ok && o.ID == tab })
}

var missedWaitSuggestion = Suggestion{
	ID: SuggestMissedWait, Rank: 3,
	DueOn: func(s *State, ev Event) (SuggestionSubject, bool) {
		back, ok := ev.(WindowBack)
		if !ok || s.NotifyPermission == NotifyNoQuestion || s.Settings.ToastOff || s.Settings.Muted(back.At) {
			return SuggestionSubject{}, false
		}
		return s.longestMissedWait(back)
	},
	Retired: func(s *State, _ SuggestionSubject) bool {
		return s.NotifyPermission == NotifyAllowed || s.Settings.ToastOff
	},
	Title:      "‹agent› waited ‹wait› for you",
	Line:       "bento wasn't in front. A notification can tell you when an agent needs you.",
	LaterTitle: "A notification can tell you when an agent needs you",
	LaterLine:  "It comes when bento isn't in front.",
	Third:      "macOS has notifications turned off for bento. The button opens bento's page in System Settings.",
	ThirdWhen: func(s *State) bool {
		return s.NotifyPermission == NotifyDenied
	},
	Buttons: []SuggestionButton{{Label: TurnOnNotificationsLabel, Do: func(SuggestionSubject) Command { return TurnOnNotifications{} }}},
}

func (s *State) longestMissedWait(back WindowBack) (SuggestionSubject, bool) {
	var longest SuggestionSubject
	for _, n := range s.NeedsYou() {
		ag, ok := s.Agent(n.AgentID)
		if !ok || n.For == WaitPR || n.Status == Interrupted || n.Since.Before(back.Away) {
			continue
		}
		if wait := back.At.Sub(n.Since); wait >= MissedWait && wait > longest.Wait {
			longest = SuggestionSubject{Agent: ag.Name, Wait: wait}
		}
	}
	return longest, longest.Wait > 0
}

const SandboxSuggestionLine = "Without one, a command from an agent can accidentally modify or delete anything on this Mac."

const SandboxSuggestionThird = "The sandbox is built into bento. A command stops at the agent's worktree, and agents work as before."

const SandboxSuggestionCaption = "The Concierge can set it up automatically, based on the project's tools and dependencies."

var sandboxSuggestion = Suggestion{
	ID: SuggestSandbox, Rank: 4,
	DueOn: func(s *State, ev Event) (SuggestionSubject, bool) {
		ag, ok := s.newAgentOf(ev)
		if !ok {
			return SuggestionSubject{}, false
		}
		return agentsOutside(s, SuggestionSubject{SpaceID: ag.SpaceID})
	},
	Now:        agentsOutside,
	Can:        func(s *State) bool { return s.SandboxRuns != SandboxRunsNowhere },
	Retired:    func(s *State, _ SuggestionSubject) bool { return s.Settings.SandboxUsed },
	Title:      "Agents in ‹space› can run in a sandbox",
	Line:       SandboxSuggestionLine,
	LaterTitle: "Agents in ‹space› can run in a sandbox",
	LaterLine:  SandboxSuggestionLine,
	Lead:       true,
	Third:      SandboxSuggestionThird,
	Caption:    SandboxSuggestionCaption,
	Buttons: []SuggestionButton{
		{Label: "Set Up with the Concierge…", Do: func(sub SuggestionSubject) Command {
			return ConciergeType{Text: SetUpSandboxMessage(sub.Space), Submit: true, Typed: TypedSandboxSetUp, NewChat: true}
		}},
		{Label: "Set Up by Hand…", Do: func(sub SuggestionSubject) Command { return OpenSandboxSettings{SpaceID: sub.SpaceID} }},
	},
	Docs: "/docs/guides/sandboxes/", DocsWords: "How sandboxes work ›",
}

func SetUpSandboxMessage(space string) string { return "Set up a sandbox for " + space + "." }

type SandboxRuns uint8

const (
	SandboxRunsUnknown SandboxRuns = iota
	SandboxRunsHere
	SandboxRunsNowhere
)

type SetSandboxRuns struct{ To SandboxRuns }

func (SetSandboxRuns) isCommand() {}

func (a *applier) noteSandboxUsed() {
	if a.s.Settings.SandboxUsed {
		return
	}
	for i := range a.s.Spaces {
		if a.s.Spaces[i].Sandbox.On() {
			a.s.Settings.SandboxUsed = true
			return
		}
	}
}

func (s *State) newAgentOf(ev Event) (Agent, bool) {
	id := ID("")
	switch ev := ev.(type) {
	case TabOpened:
		if !ev.Resume && !ev.Parked {
			id = ev.AgentID
		}
	case PaneOpened:
		if !ev.Resume && !ev.Parked {
			id = ev.AgentID
		}
	case AgentAttached:
		id = ev.AgentID
	}
	if id == "" {
		return Agent{}, false
	}
	return s.Agent(id)
}

func agentsOutside(s *State, sub SuggestionSubject) (SuggestionSubject, bool) {
	sp, ok := s.Space(sub.SpaceID)
	if !ok || sp.Sandbox.On() || sp.Team.namesSandbox() {
		return sub, false
	}
	var worktrees []ID
	sub.Space = sp.Name
	for _, ag := range s.Agents {
		if ag.SpaceID != sp.ID || ag.Asleep || ag.Exited {
			continue
		}
		_, wt, _, ok := s.Pane(ag.PaneID)
		if !ok || s.WorktreePlace(wt).SandboxFixedWhy() != "" || s.RunsSandboxed(ag.PaneID) {
			continue
		}
		if !slices.Contains(worktrees, wt.ID) {
			worktrees = append(worktrees, wt.ID)
		}
	}
	return sub, len(worktrees) >= 2
}

const runsInKey = "sandbox.runs-in"

func (t TeamSettings) namesSandbox() bool {
	names := func(value string) bool {
		value = strings.Trim(value, `"'`)
		return value != "" && value != "none"
	}
	return names(t.Applied[runsInKey]) ||
		slices.ContainsFunc(t.Waiting, func(c TeamChange) bool { return c.Key == runsInKey && names(c.Now) })
}

func (s *State) AsksOnItsScreen(ag *Agent) bool {
	if ag.Status == Done && ag.Verdict != "" {
		read := *ag
		read.Verdict = ""
		ag = &read
	}
	if _, kind, waits, ok := s.needsIn(ag, cardCallers{}); ok && waits && kind != WaitPR {
		return true
	}
	if ag.Ready || ag.Exited || ag.Asleep || !ag.HasTask() {
		return false
	}
	st := s.TaskStageOf(ag.PaneID)
	return st.Runs || st.You
}

var overviewSuggestion = Suggestion{
	ID: SuggestOverview, Rank: 5,
	DueOn: func(s *State, ev Event) (SuggestionSubject, bool) {
		if ch, ok := ev.(AgentStatusChanged); !ok || ch.To != Working {
			return SuggestionSubject{}, false
		}
		return workingAgents(s, SuggestionSubject{})
	},
	Now:        workingAgents,
	Retired:    func(s *State, _ SuggestionSubject) bool { return s.Overview.EverOpened() },
	Title:      "‹Count› agents are working ‹in space›",
	LaterTitle: "The Overview shows every agent",
	LaterLine:  "When one needs you, it comes forward and asks.",
	Line:       "The Overview shows them all. When one needs you, it comes forward and asks.",
	Buttons:    []SuggestionButton{{Label: "Open the Overview", Key: actionOverview, Do: func(SuggestionSubject) Command { return RunKeyAction{Action: actionOverview} }}},
	Docs:       overviewDocs, DocsWords: overviewDocsWords,
}

const (
	overviewDocs      = "/docs/start/keyboard/#start-agents-and-answer-them"
	overviewDocsWords = "How the Overview works ›"
)

var overviewDeckSuggestion = Suggestion{
	ID: SuggestOverviewDeck, Rank: 6, AtOnce: true,
	DueNow: func(s *State) (SuggestionSubject, bool) {
		came := !s.Settings.Suggestions.ByID[SuggestOverviewDeck].Shown.IsZero()
		return SuggestionSubject{}, s.Overview.New && !came && s.OverviewBoardOpen()
	},
	Place: func(s *State) bool { return s.Overview.Open },
	Title: "An agent that needs you comes to the front",
	Line:  "Its card stands over the board with its terminal, and the keyboard is in it. Answer there and the next one comes.",
	Docs:  overviewDocs, DocsWords: overviewDocsWords,
}

func (s *State) OverviewBoardOpen() bool { return s.Overview.Open && !s.Overview.Deck.Up }

func workingAgents(s *State, _ SuggestionSubject) (SuggestionSubject, bool) {
	var sub SuggestionSubject
	for i := range s.Agents {
		ag := &s.Agents[i]
		if s.AgentStatus(ag) != Working {
			continue
		}
		if sub.Count++; sub.Count == 1 {
			sub.SpaceID = ag.SpaceID
		} else if sub.SpaceID != ag.SpaceID {
			sub.SpaceID = ""
		}
	}
	if sp, ok := s.Space(sub.SpaceID); ok {
		sub.Space = sp.Name
	}
	return sub, sub.Count >= overviewAgents
}

func (o Overview) EverOpened() bool {
	return o.Opened || o.Open || !o.Deck.IsZero() || o.Selected != "" || o.Shells || o.Zoom != 0 || o.Fit ||
		len(o.Hidden) > 0 || len(o.HiddenSpaces) > 0 || len(o.Balloons) > 0 || len(o.Grids) > 0
}
