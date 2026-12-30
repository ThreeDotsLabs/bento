package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) findSpace(sc toolScope, ref string) (core.Space, error) {
	if strings.TrimSpace(ref) == "" {
		return findSpaceIn(a.spacesIn(sc), ref)
	}
	sp, err := a.findKnownSpace(sc, ref)
	if err != nil {
		return sp, err
	}
	if !sc.sees(sp.ID) {
		return core.Space{}, cantSee(sp)
	}
	return sp, nil
}

func (a *App) findKnownSpace(sc toolScope, ref string) (core.Space, error) {
	return findSpaceIn(a.knownSpaces(sc), ref)
}

func (a *App) startSpace(sc toolScope, ref string) (core.Space, error) {
	if strings.TrimSpace(ref) == "" {
		return a.findSpace(sc, ref)
	}
	return a.findKnownSpace(sc, ref)
}

func (a *App) prNumber(wt core.ID) int {
	if pr, ok := a.PRForBranch(wt); ok {
		return pr.Number
	}
	return 0
}

func otherAccess(sc toolScope, space core.ID) string {
	switch {
	case sc.mounted[space]:
		return "read"
	case sc.reach[space].Read:
		return "read after your restart"
	}
	return "none"
}

func (a *App) seenSpace(sc toolScope, ref string) (core.Space, error) {
	return a.findSpace(sc, ref)
}

func cantSee(sp core.Space) error {
	return noAccess(fmt.Errorf("you can't see what is in progress in %s: the user lets this space's agents know it exists, nothing more (Space Settings › Sandbox › Your other spaces)", sp.Name))
}

func findSpaceIn(spaces []core.Space, ref string) (core.Space, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		if len(spaces) == 1 {
			return spaces[0], nil
		}
		return core.Space{}, badArguments(errors.New("which space? pass space (see list_spaces)"))
	}
	for _, sp := range spaces {
		if string(sp.ID) == ref {
			return sp, nil
		}
	}
	var found []core.Space
	for _, sp := range spaces {
		if strings.EqualFold(sp.Name, ref) || strings.EqualFold(lastPathPart(sp.Path), ref) {
			found = append(found, sp)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return core.Space{}, notThere(fmt.Errorf("no space %q (see list_spaces)", ref))
	}
	return core.Space{}, badArguments(fmt.Errorf("%q names %d spaces; pass the id", ref, len(found)))
}

func lastPathPart(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (a *App) findWorktree(sc toolScope, ref string) (core.Space, core.Worktree, error) {
	return a.findWorktreeIn(sc.sees, ref)
}

func (a *App) findSeenWorktree(sc toolScope, ref string) (core.Space, core.Worktree, error) {
	return a.findWorktreeIn(sc.sees, ref)
}

func (a *App) findWorktreeIn(in func(core.ID) bool, ref string) (core.Space, core.Worktree, error) {
	ref = strings.TrimSpace(ref)
	if sp, wt, ok := a.worktreeOf(core.ID(ref)); ok && in(sp.ID) {
		return sp, wt, nil
	}
	if space, branch, ok := strings.Cut(ref, "/"); ok {
		var spaces []core.Space
		for _, sp := range a.State.Spaces {
			if in(sp.ID) {
				spaces = append(spaces, sp)
			}
		}
		if sp, err := findSpaceIn(spaces, space); err == nil {
			var twins []core.Worktree
			for _, wt := range sp.Worktrees {
				if wt.Branch == branch {
					twins = append(twins, wt)
				}
			}
			if len(twins) > 1 {
				return core.Space{}, core.Worktree{}, a.twinsRefused(branch, twins)
			}
			if len(twins) == 1 {
				return sp, twins[0], nil
			}
			for i := range sp.Worktrees {
				if wt := &sp.Worktrees[i]; wt.Name != "" && wt.DisplayName() == branch {
					return sp, *wt, nil
				}
			}
		}
	}
	var found [][2]int
	spaces := map[core.ID]bool{}
	for i, sp := range a.State.Spaces {
		if !in(sp.ID) {
			continue
		}
		for j, wt := range sp.Worktrees {
			if wt.Branch == ref {
				found = append(found, [2]int{i, j})
				spaces[sp.ID] = true
			}
		}
	}
	if len(found) == 1 {
		sp := a.State.Spaces[found[0][0]]
		return sp, sp.Worktrees[found[0][1]], nil
	}
	if len(found) > 1 && len(spaces) == 1 {
		var twins []core.Worktree
		for _, f := range found {
			twins = append(twins, a.State.Spaces[f[0]].Worktrees[f[1]])
		}
		return core.Space{}, core.Worktree{}, a.twinsRefused(ref, twins)
	}
	if len(found) > 1 {
		return core.Space{}, core.Worktree{}, badArguments(fmt.Errorf("branch %q is in %d spaces; pass space/branch", ref, len(spaces)))
	}
	var named [][2]int
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		if !in(sp.ID) {
			continue
		}
		for j := range sp.Worktrees {
			if wt := &sp.Worktrees[j]; wt.Name != "" && wt.DisplayName() == ref {
				named = append(named, [2]int{i, j})
			}
		}
	}
	if len(named) == 1 {
		sp := a.State.Spaces[named[0][0]]
		return sp, sp.Worktrees[named[0][1]], nil
	}
	if len(named) > 1 {
		return core.Space{}, core.Worktree{}, badArguments(fmt.Errorf("worktree %q is in %d spaces; pass space/name", ref, len(named)))
	}
	return core.Space{}, core.Worktree{}, notThere(fmt.Errorf("no worktree %q (see list_worktrees)", ref))
}

func (a *App) twinsRefused(branch string, twins []core.Worktree) error {
	var each []string
	for _, wt := range twins {
		each = append(each, string(wt.ID)+" on "+a.State.PlaceName(wt.RemEnv))
	}
	return badArguments(fmt.Errorf("%s is in %s places: %s. Name it by its id.", branch, countWord(len(twins)), strings.Join(each, ", ")))
}

func countWord(n int) string {
	if words := []string{"no", "one", "two", "three", "four", "five"}; n < len(words) {
		return words[n]
	}
	return fmt.Sprint(n)
}

func (a *App) findAgent(sc toolScope, ref string) (core.Agent, error) {
	return a.findSeenAgent(sc, ref)
}

func (a *App) promptTarget(sc toolScope, ref string) (core.Agent, error) {
	return a.findSeenAgent(sc, ref)
}

func (a *App) findSeenAgent(sc toolScope, ref string) (core.Agent, error) {
	return a.findAgentIn(a.seenAgents(sc), ref)
}

func (a *App) findAgentIn(agents []core.Agent, ref string) (core.Agent, error) {
	ref = strings.TrimSpace(ref)
	for _, ag := range agents {
		if string(ag.ID) == ref || string(ag.PaneID) == ref {
			return ag, nil
		}
	}
	var found []core.Agent
	for _, ag := range agents {
		if strings.EqualFold(a.tabTitle(ag.TabID), ref) {
			found = append(found, ag)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		return core.Agent{}, fmt.Errorf("%d agents are called %q; pass the id", len(found), ref)
	}
	return core.Agent{}, fmt.Errorf("no agent %q (see list_agents)", ref)
}

func (a *App) tabTitle(tabID core.ID) string {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == tabID {
					return t.Title
				}
			}
		}
	}
	return ""
}

func (a *App) whereIs(ag core.Agent) (core.Space, core.Worktree) {
	sp, wt, _ := a.worktreeOf(ag.WorktreeID)
	return sp, wt
}

type spaceOut struct {
	ID            core.ID      `json:"id"`
	Name          string       `json:"name"`
	Path          string       `json:"path"`
	Git           bool         `json:"git"`
	Runs          string       `json:"runs"`
	Account       string       `json:"account"`
	DefaultBranch string       `json:"default_branch"`
	Worktrees     int          `json:"worktrees"`
	Remotes       []remoteFact `json:"remotes"`
	YouCan        string       `json:"you_can,omitempty"`
	FetchFailed   string       `json:"fetch_failed,omitempty"`
}

type agentOut struct {
	ID core.ID `json:"id"`
	core.AgentRow
	Worktree         core.ID    `json:"worktree"`
	Activity         string     `json:"activity,omitempty"`
	Waiting          bool       `json:"question_on_screen,omitempty"`
	SubagentsRunning []string   `json:"subagents_running,omitempty"`
	ShellsRunning    []string   `json:"shells_running,omitempty"`
	APITrouble       string     `json:"api_trouble,omitempty"`
	Parent           *parentOut `json:"parent,omitempty"`
	Stayed           string     `json:"stayed,omitempty"`
	StartStopped     string     `json:"start_stopped,omitempty"`
	StartWaitsOn     []string   `json:"start_waits_on,omitempty"`
	StartWhen        string     `json:"start_when,omitempty"`
	StartHeld        []string   `json:"start_held,omitempty"`
	Moving           []string   `json:"moving,omitempty"`
	LinkDown         string     `json:"link_down,omitempty"`
	StoppedWith      string     `json:"stopped_with,omitempty"`
	Engine           string     `json:"engine,omitempty"`
	Rolling          string     `json:"rolling_restart,omitempty"`
	RestartLacks     []string   `json:"restart_lacks,omitempty"`
	Reminds          string     `json:"interrupted_reminds,omitempty"`
	MayBeDone        string     `json:"may_be_done,omitempty"`
}

func (a *App) stoppedWith(out *agentOut, ag core.Agent) {
	f, ok := a.State.StoppedWith(&ag)
	if !ok {
		return
	}
	out.StoppedWith = core.EngineHover(f)
	if l, ok := a.State.EngineLineOf(f.Key, a.clock()); ok {
		out.Engine = strings.Join(append([]string{l.Title}, append(l.Lines, l.Error)...), " · ")
		out.Engine = strings.TrimSuffix(out.Engine, " · ")
	}
}

type worktreeOut struct {
	ID            core.ID     `json:"id"`
	Space         string      `json:"space"`
	Name          string      `json:"name"`
	Branch        string      `json:"branch"`
	Path          string      `json:"path"`
	Main          bool        `json:"main,omitempty"`
	PR            int         `json:"pull_request,omitempty"`
	Access        string      `json:"access,omitempty"`
	Parent        *parentOut  `json:"parent,omitempty"`
	Agents        []agentOut  `json:"agents"`
	Shells        []shellOut  `json:"shells,omitempty"`
	Gone          string      `json:"gone,omitempty"`
	CountFailed   string      `json:"uncommitted_count_failed,omitempty"`
	Place         string      `json:"place"`
	PlaceGone     string      `json:"place_gone,omitempty"`
	MadeForMoveOf core.ID     `json:"made_for_move_of,omitempty"`
	Removed       *removedOut `json:"removed,omitempty"`
	MainDiffers   string      `json:"main_differs,omitempty"`
}

type removedOut struct {
	By             string    `json:"by"`
	At             time.Time `json:"at"`
	Waits          string    `json:"waits"`
	Trash          string    `json:"trash,omitempty"`
	Size           string    `json:"size,omitempty"`
	DaysLeft       string    `json:"days_left,omitempty"`
	Undeleted      string    `json:"undeleted,omitempty"`
	RestoreRefused string    `json:"restore_refused,omitempty"`
	SpaceClosed    bool      `json:"space_closed,omitempty"`
	Restore        string    `json:"restore_item,omitempty"`
}

func (a *App) removedWorktreesOut(sc toolScope, spaces []core.Space, all bool) []worktreeOut {
	a.readKeptSizes()
	listed := map[core.ID]bool{}
	for _, sp := range spaces {
		listed[sp.ID] = true
	}
	var out []worktreeOut
	now := a.now()
	for _, r := range a.State.RemovedList() {
		if r.Closed && !(all && sc.space == "") || !r.Closed && !listed[r.SpaceID] {
			continue
		}
		place := a.State.WorktreePlace(r.Worktree)
		ro := &removedOut{By: strings.TrimPrefix(core.RemovedByWords(r.By), "by "), At: r.At, Waits: "comes back from its branch",
			SpaceClosed: r.Closed, Restore: "worktree:" + string(r.Worktree.ID)}
		if r.Waits() {
			ro.Waits, ro.Trash, ro.Size = "in bento's trash", place.FolderThere(r.LeftIn()), a.State.RemovedSizeWords(r.RemovedWorktree)
		}
		if until, ok := r.WaitsUntil(); ok && r.Undeleted == "" {
			ro.DaysLeft = core.DaysLeftWords(until, now)
		}
		ro.Undeleted = r.Undeleted
		if why := r.RestoreRefused(); why != "" {
			ro.RestoreRefused, ro.Restore = why, ""
		}
		out = append(out, worktreeOut{ID: r.Worktree.ID, Space: r.Space, Name: r.Worktree.DisplayName(), Branch: r.Worktree.Branch, Path: r.Worktree.Path, Place: a.State.PlaceName(r.Worktree.RemEnv), Agents: []agentOut{}, Removed: ro})
	}
	for _, f := range a.State.SetAsideNow(now) {
		sp, ok := a.State.Space(f.SpaceID)
		if !ok || !f.Ended || !listed[f.SpaceID] {
			continue
		}
		place := a.State.PlaceIn(f.RemEnv)
		ro := &removedOut{By: "the move of " + cmpOr(f.Agent, string(core.AgentClaude)) + " to " + a.State.PlaceName(f.To), At: f.At, Waits: "in bento's trash",
			Trash: place.FolderThere(f.Trash), DaysLeft: core.DaysLeftWords(f.At.Add(core.SetAsideFor), now), Restore: setAsideItem(f.ID)}
		out = append(out, worktreeOut{ID: f.ID, Space: sp.Name, Branch: f.Branch, Path: f.Path, Place: a.State.PlaceName(f.RemEnv), Agents: []agentOut{}, Removed: ro})
	}
	return out
}

type shellOut struct {
	Shell   core.ID `json:"shell"`
	Title   string  `json:"title"`
	Rolling string  `json:"rolling_restart,omitempty"`
}

func (a *App) agentOut(ag core.Agent) agentOut {
	_, wt := a.whereIs(ag)
	out := agentOut{ID: ag.ID, AgentRow: a.State.AgentRowOf(&ag, a.clock()), Worktree: wt.ID, Activity: ag.Activity, Waiting: ag.Prompting, Parent: a.parentOf(wt)}
	if ag.Status == core.Working {
		out.APITrouble = ag.API.Words(a.clock())
	}
	if out.Subagents > 0 {
		out.SubagentsRunning = core.SubagentLines(ag.SubagentList, a.clock())
	}
	if out.Shells > 0 {
		out.ShellsRunning = core.ShellLines(ag.ShellCommands)
	}
	if st, ok := a.State.Stayed(ag.PaneID); ok {
		out.Stayed = st.Hover() + " · move_agent with place " + strconv.Quote(st.To) + " moves it into " + st.Name + " there"
		if _, own, _, ok := a.State.Pane(ag.PaneID); ok {
			if line, _ := a.MoveFacts(ag.PaneID, st.ToRemEnv).StayedCommitsLine(st, own.Branch); line != "" {
				out.Stayed += " · " + line
			}
		}
	}
	out.StartStopped = a.paneStartFailed(ag.PaneID)
	out.StartWaitsOn = a.startWaitsOn(ag.PaneID)
	out.StartWhen, out.StartHeld = a.startWhenWords(ag.PaneID)
	if pc, ok := a.State.MoveUnderway(ag.PaneID); ok && (pc.Starting || a.State.MoveOnToast(ag.PaneID) && len(pc.Steps) > 0) {
		out.Moving = moveStepsWords(pc.Steps, a.clock())
	}
	if to, from, ok := a.State.MoveLeft(ag.PaneID); ok {
		out.Moving = []string{core.MoveLeftWords(agentName(ag), to) + " · " + core.MoveLeftNote(agentName(ag), to, from) + " · Finish the Move on its tab's bar (move_agent with this agent finishes it)"}
	} else if to, since, ok := a.State.MoveWaits(ag.PaneID); ok {
		when, buttons, _ := a.State.MoveWaitSays(ag.PaneID, a.now())
		out.Moving = []string{"moves to " + to + " " + when + " · asked " + since.Local().Format("15:04") + " · " + buttons + " on its tab's bar"}
	}
	if _, wt, p, ok := a.State.Pane(ag.PaneID); ok && p.RemEnvLinkDown {
		name := string(wt.RemEnv)
		if h, ok := a.State.RemEnv(wt.RemEnv); ok {
			name = h.Name
		}
		since, next := p.RemEnvLinkSince, p.RemEnvLinkNextTry
		if f, ok := a.State.PaneNotReached(p); ok {
			since, next = f.Since, f.NextTry
		}
		out.LinkDown = core.CantReachWords(name, since, next, a.now())
	}
	if st, ok := a.startOf(ag.PaneID); ok && st.Waits != "" && !st.Down.IsZero() {
		out.LinkDown = core.CantReachWords(st.Waits, st.Down, st.NextTry, a.now())
	}
	a.stoppedWith(&out, ag)
	if a.State.MayBeDone(&ag) {
		out.MayBeDone = core.MayBeDoneWords(ag.Name, ag.StillSince, a.now())
	}
	out.Rolling = a.paneRollingWords(ag.PaneID)
	out.RestartLacks = a.restartLacks(ag)
	if r, ok := a.State.ReminderOf(core.RemindInterrupted, ag.ID); ok && ag.Status == core.Interrupted {
		out.Reminds = core.RemindsWords(r.Due, a.now())
	}
	return out
}

func (a *App) paneRollingWords(pane core.ID) string {
	p, v, ok := a.State.PaneRolling(pane)
	if !ok {
		return ""
	}
	return a.rollingWords(v).Tool(p)
}

func (a *App) rollingWords(v core.RollingView) core.RollingWords {
	return core.RollingWords{S: a.State, View: v, App: a.AppVersion, Home: a.State.MacHome, Now: a.now()}
}

func (a *App) agentOutFor(sc toolScope, ag core.Agent) agentOut {
	if sc.allows(ag.SpaceID) {
		return a.agentOut(ag)
	}
	_, wt := a.whereIs(ag)
	out := agentOut{ID: ag.ID, AgentRow: a.State.AgentRowOf(&ag, a.clock()), Worktree: wt.ID, Parent: a.parentOf(wt)}
	a.stoppedWith(&out, ag)
	return out
}

func decode(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return badArguments(fmt.Errorf("arguments: %w", err))
	}
	return nil
}

func (a *App) readTool(caller concierge.Caller, tool string, raw json.RawMessage) (any, error) {
	switch tool {
	case "list_mcp_servers":
		return a.listMCPServers(caller.ID)
	case "request_mcp_server":
		return a.requestMCPServer(a.now(), caller.ID, raw)
	case "get_card":
		return a.getCard(caller.ID)
	case "read_shell_output":
		return a.readShellOutput(caller, raw)
	case "get_usage":
		if words, on := a.ownSignInWords(caller); on {
			return words, nil
		}
		return a.getUsage(caller, raw)
	case "get_problems":
		return a.getProblems(caller, raw)
	case "read_language_server_log":
		return a.readLanguageServerLog(caller, raw)
	case "get_cpu_use":
		return a.getCPUUse(caller)
	case "get_sandboxes":
		return a.getSandboxes(caller, raw)
	case "get_daemon":
		return a.getDaemon(), nil
	case "arrange":
		return a.arrange(raw)
	case "sleep_agents":
		return a.sleepAgentsTool(raw)
	}
	sc := a.scopeOf(caller.ID)
	var args struct {
		Space    string `json:"space"`
		Status   string `json:"status"`
		Agent    string `json:"agent"`
		Worktree string `json:"worktree"`
		Number   int    `json:"number"`
		PR       int    `json:"pr"`
		Title    string `json:"title"`
		Message  string `json:"message"`
		State    string `json:"state"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	switch tool {
	case "list_accounts":
		if words, on := a.ownSignInWords(caller); on {
			return words, nil
		}
		return a.listAccounts(sc, args.Agent)
	case "notify":
		return a.notifyTool(a.now(), caller, args.Title, args.Message)
	case "list_worktrees":
		if isTerminalHome(args.Space) || strings.EqualFold(strings.TrimSpace(args.Space), core.TerminalName) {
			if err := a.windowRefused(sc); err != nil {
				return nil, err
			}
			return []worktreeOut{a.terminalWindowOut()}, nil
		}
		var spaces []core.Space
		for _, sp := range a.knownSpaces(sc) {
			if sc.sees(sp.ID) {
				spaces = append(spaces, sp)
			}
		}
		if args.Space != "" {
			sp, err := a.findKnownSpace(sc, args.Space)
			if err != nil {
				return nil, err
			}
			if !sc.sees(sp.ID) {
				return nil, cantSee(sp)
			}
			spaces = []core.Space{sp}
		}
		out := []worktreeOut{}
		home, own, _, _ := a.State.Pane(caller.ID)
		for _, sp := range spaces {
			seen := a.State.SeenWorktrees(sp, a.prNumber)
			for i, wt := range sp.Worktrees {
				w := worktreeOut{ID: wt.ID, Space: sp.Name, Name: wt.DisplayName(), Branch: seen[i].Branch, Path: wt.Path, Main: i == 0, Parent: a.parentOf(wt), Agents: []agentOut{}}
				if w.Access = sc.access(wt.ID == own.ID); w.Access != "" && sp.ID != home.ID {
					w.Access = otherAccess(sc, sp.ID)
				}
				if otherPlace(own, wt) {
					w.Access = "none"
				}
				w.PR = seen[i].PR
				if wt.Gone {
					w.Gone = goneWords
				}
				w.CountFailed = a.countFailedIn(wt.ID)
				w.Place = a.State.PlaceName(wt.RemEnv)
				if a.State.RemEnvGone(wt) {
					w.Place = a.State.RemEnvLeftName(wt)
					w.PlaceGone = core.RemEnvGoneLine(w.Place) + ": nothing can reach it; remove_worktrees with from_bento_only takes it out of the list, its folder left there"
				}
				w.MainDiffers = a.mainDiffersWords(wt)
				if wt.MadeFor != nil {
					w.MadeForMoveOf = wt.MadeFor.Pane
					if ag, ok := a.State.AgentForPane(wt.MadeFor.Pane); ok {
						w.MadeForMoveOf = ag.ID
					}
				}
				for _, ag := range a.State.Agents {
					if ag.WorktreeID == wt.ID {
						w.Agents = append(w.Agents, a.agentOutFor(sc, ag))
					}
				}
				for _, tab := range wt.Tabs {
					for _, p := range tab.Panes {
						if p.Kind == core.PaneShell {
							w.Shells = append(w.Shells, shellOut{Shell: p.ID, Title: tab.Title, Rolling: a.paneRollingWords(p.ID)})
						}
					}
				}
				out = append(out, w)
			}
		}
		out = append(out, a.removedWorktreesOut(sc, spaces, args.Space == "")...)
		if args.Space == "" && a.windowRefused(sc) == nil {
			out = append(out, a.terminalWindowOut())
		}
		return out, nil
	case "list_agents":
		var spaceID core.ID
		if args.Space != "" {
			sp, err := a.findKnownSpace(sc, args.Space)
			if err != nil {
				return nil, err
			}
			if !sc.sees(sp.ID) {
				return nil, cantSee(sp)
			}
			spaceID = sp.ID
		}
		out := []agentOut{}
		for _, ag := range a.seenAgents(sc) {
			if spaceID != "" && ag.SpaceID != spaceID {
				continue
			}
			o := a.agentOutFor(sc, ag)
			if args.Status != "" && o.Status != args.Status {
				continue
			}
			out = append(out, o)
		}
		return out, nil
	case "get_agent":
		ag, err := a.findSeenAgent(sc, args.Agent)
		if err != nil {
			return nil, err
		}
		if !sc.allows(ag.SpaceID) {
			return a.agentOutFor(sc, ag), nil
		}
		var waiting []string
		for _, item := range ag.Outbox {
			waiting = append(waiting, string(item.ID)+": "+firstLine(a.State.RenderOutboxItem(item))+a.State.OutboxToldWords(&ag, item))
		}
		return struct {
			agentOut
			Model       string         `json:"model,omitempty"`
			Effort      string         `json:"effort,omitempty"`
			ContextUsed int            `json:"context_used_percent,omitempty"`
			Edited      []string       `json:"edited_files,omitempty"`
			Outbox      []string       `json:"messages_waiting,omitempty"`
			RemEnvLoad  *remEnvLoadOut `json:"remote_environment_load,omitempty"`
		}{a.agentOut(ag), ag.Model, ag.Effort, ag.ContextUsed, ag.Edited, waiting, a.agentRemEnvLoad(ag)}, nil
	case "list_pull_requests":
		sp, err := a.seenSpace(sc, args.Space)
		if err != nil {
			return nil, err
		}
		if len(sp.Worktrees) == 0 {
			return nil, errors.New("the space has no worktree")
		}
		if off, out := a.spaceSignedOut(sp.ID, "the "+a.spaceWords(sp.ID).PRs); out {
			return off, nil
		}
		switch args.State {
		case "", "open":
		case "merged":
			prs, errText, loaded := a.MergedPRs(sp.Worktrees[0].ID)
			switch {
			case !loaded:
				return "Still loading the merged " + a.spaceWords(sp.ID).PRs + "; call list_pull_requests again in a few seconds.", nil
			case errText != "" && len(prs) == 0:
				return nil, errors.New(errText)
			}
			out := []prOut{}
			for _, pr := range prs {
				out = append(out, prOutOf(pr))
			}
			return out, nil
		default:
			return nil, fmt.Errorf("state is %q: open or merged", args.State)
		}
		list, loaded := a.PullRequests(sp.Worktrees[0].ID)
		if !loaded {
			return "Still loading the " + a.spaceWords(sp.ID).PRs + "; call list_pull_requests again in a few seconds.", nil
		}
		if list.Err != "" {
			return nil, errors.New(list.Err)
		}
		out := []prOut{}
		for _, pr := range list.PRs {
			out = append(out, prOutOf(pr))
		}
		return out, nil
	case "get_pull_request":
		sp, err := a.seenSpace(sc, args.Space)
		if err != nil {
			return nil, err
		}
		if len(sp.Worktrees) == 0 {
			return nil, errors.New("the space has no worktree")
		}
		if off, out := a.spaceSignedOut(sp.ID, "the "+a.spaceWords(sp.ID).PR); out {
			return off, nil
		}
		d, loaded := a.PRDetail(sp.Worktrees[0].ID, args.Number)
		if !loaded {
			if e := a.PRDetailError(sp.Worktrees[0].ID, args.Number); e != "" {
				return nil, errors.New(e)
			}
			return "Still loading the " + a.spaceWords(sp.ID).PR + "; call get_pull_request again in a few seconds.", nil
		}
		list, _ := a.PullRequests(sp.Worktrees[0].ID)
		lines, why := a.prChangedLines(sp.Worktrees[0].ID, args.Number, d)
		return prDetailOf(d, list.Info.ViewerPermission, lines, why), nil
	case "get_space_file":
		sp, other, err := a.settingsSpace(sc, args.Space)
		if err != nil {
			return nil, err
		}
		out := spaceFileOut(a.Files, sp)
		if f := a.repoFileOut(sp); f != nil {
			out["space_yml"] = f
		}
		if other != "" {
			out["note"] = other
		}
		return out, nil
	case "get_space_config":
		sp, err := a.seenSpace(sc, args.Space)
		if err != nil {
			return nil, err
		}
		return a.spaceReviewOut(sp), nil
	case "focus":
		return a.focus(sc, args.Space, args.Worktree, args.Agent, args.PR)
	}
	return nil, fmt.Errorf("unknown tool %s", tool)
}

type prOut struct {
	Number          int    `json:"number"`
	Title           string `json:"title"`
	State           string `json:"state"`
	Draft           bool   `json:"draft,omitempty"`
	Branch          string `json:"branch"`
	Base            string `json:"base"`
	Author          string `json:"author"`
	Checks          string `json:"checks,omitempty"`
	FailingChecks   int    `json:"failing_checks,omitempty"`
	BlockedByChecks bool   `json:"blocked_by_checks,omitempty"`
	Review          string `json:"review_decision,omitempty"`
	Mergeable       string `json:"merge_state,omitempty"`
	Unresolved      int    `json:"threads"`
	Comments        int    `json:"comments"`
	URL             string `json:"url"`
	Updated         string `json:"updated"`
	MergedAt        string `json:"merged_at,omitempty"`
	MergedBy        string `json:"merged_by,omitempty"`
}

func prOutOf(pr forge.PR) prOut {
	out := prOut{Number: pr.Number, Title: pr.Title, State: pr.State, Draft: pr.Draft, Branch: pr.HeadRef, Base: pr.BaseRef, Author: pr.Author,
		Checks: pr.Checks, FailingChecks: pr.ChecksSummary.Failed(), BlockedByChecks: pr.ChecksSummary.Blocking(),
		Review: pr.ReviewDecision, Mergeable: pr.MergeState, Unresolved: pr.Threads, Comments: pr.Comments, URL: pr.URL,
		Updated: pr.Updated.Format(time.RFC3339), MergedBy: pr.MergedBy}
	if !pr.MergedAt.IsZero() {
		out.MergedAt = pr.MergedAt.Format(time.RFC3339)
	}
	return out
}

type changedLinesOut struct {
	Code              int              `json:"code"`
	Tests             int              `json:"tests"`
	Generated         int              `json:"generated"`
	Files             int              `json:"files"`
	FilesWithoutLines int              `json:"files_without_lines,omitempty"`
	Start             string           `json:"start,omitempty"`
	Directories       []changedDirOut  `json:"directories"`
	Rest              *changedRestOut  `json:"rest,omitempty"`
	Languages         []changedLangOut `json:"languages"`
}

type changedDirOut struct {
	Path      string `json:"path"`
	OwnFiles  bool   `json:"own_files,omitempty"`
	Files     int    `json:"files"`
	Added     int    `json:"added"`
	Deleted   int    `json:"deleted"`
	Generated int    `json:"generated"`
}

type changedRestOut struct {
	Directories int `json:"directories"`
	Files       int `json:"files"`
	Added       int `json:"added"`
	Deleted     int `json:"deleted"`
	Generated   int `json:"generated"`
}

type changedLangOut struct {
	Name      string `json:"name"`
	Written   int    `json:"written"`
	Generated int    `json:"generated"`
}

func changedLinesOf(s review.Summary) *changedLinesOut {
	out := &changedLinesOut{Code: s.Code, Tests: s.Tests, Generated: s.Generated, Files: s.Files, FilesWithoutLines: s.NoLines, Start: s.Start,
		Directories: []changedDirOut{}, Languages: []changedLangOut{}}
	for _, r := range s.Rows {
		out.Directories = append(out.Directories, changedDirOut{Path: r.Name(s.Start), OwnFiles: r.Own, Files: r.Files, Added: r.Added, Deleted: r.Deleted, Generated: r.Generated})
	}
	if len(s.Rest) > 0 {
		r := s.RestRow()
		out.Rest = &changedRestOut{Directories: len(s.Rest), Files: r.Files, Added: r.Added, Deleted: r.Deleted, Generated: r.Generated}
	}
	for _, l := range s.Languages {
		out.Languages = append(out.Languages, changedLangOut{Name: l.Name, Written: l.Written, Generated: l.Generated})
	}
	if s.Other.Written > 0 || s.Other.Generated > 0 {
		out.Languages = append(out.Languages, changedLangOut{Name: "Other", Written: s.Other.Written, Generated: s.Other.Generated})
	}
	return out
}

func (a *App) prChangedLines(wt core.ID, number int, d forge.Detail) (lines *changedLinesOut, why string) {
	ch, read := a.PRChanges(wt, number)
	ins, ranked := a.PRInsights(wt, number)
	if !read {
		if why = a.PRChangesError(wt, number); why != "" {
			a.readPRChanges(wt, number, d.PR.BaseRef, d.PR.HeadOID)
		}
		return nil, why
	}
	if !ranked {
		return nil, ""
	}
	if a.prLines == nil {
		a.prLines = map[prLinesKey]prLinesKept{}
	}
	return prLinesCounted(a.prLines, prLinesKey{wt: wt, number: number}, ch.Files, ins.Scores), ""
}

func prLinesCounted(kept map[prLinesKey]prLinesKept, k prLinesKey, files []gitdiff.File, scores map[string]review.Score) *changedLinesOut {
	from := prLinesFrom{files: unsafe.SliceData(files), n: len(files), scores: reflect.ValueOf(scores).UnsafePointer(), ranks: len(scores)}
	if was, ok := kept[k]; ok && was.from == from {
		return was.out
	}
	out := changedLinesOf(review.Summarize(files, scores, lang.CountedAs, nil))
	kept[k] = prLinesKept{from: from, out: out}
	return out
}

type prLinesKey struct {
	wt     core.ID
	number int
}

type prLinesFrom struct {
	files  *gitdiff.File
	n      int
	scores unsafe.Pointer
	ranks  int
}

type prLinesKept struct {
	from prLinesFrom
	out  *changedLinesOut
}

func prDetailOf(d forge.Detail, basePermission string, lines *changedLinesOut, linesErr string) any {
	type commentOut struct {
		Author string `json:"author"`
		Body   string `json:"body"`
		At     string `json:"at"`
	}
	type threadOut struct {
		ID       string       `json:"id"`
		Path     string       `json:"path"`
		Line     int          `json:"line"`
		Resolved bool         `json:"resolved"`
		Outdated bool         `json:"outdated,omitempty"`
		Comments []commentOut `json:"comments"`
	}
	type checkOut struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion,omitempty"`
		Required   bool   `json:"required,omitempty"`
		URL        string `json:"url,omitempty"`
		Why        string `json:"why,omitempty"`
		App        string `json:"app,omitempty"`
		RunID      int64  `json:"run_id,omitempty"`
		JobID      int64  `json:"job_id,omitempty"`
	}
	type reviewOut struct {
		Author string `json:"author"`
		State  string `json:"state"`
		Body   string `json:"body,omitempty"`
	}
	headPush, _ := github.Permission(d.HeadPermission)
	basePush, _ := github.Permission(basePermission)
	out := struct {
		prOut
		Body                string            `json:"body"`
		Threads             []threadOut       `json:"threads"`
		Checks              []checkOut        `json:"checks"`
		Reviews             []reviewOut       `json:"reviews"`
		Reviewers           []string          `json:"requested_reviewers,omitempty"`
		Conversation        []conversationOut `json:"conversation"`
		HeadRepo            string            `json:"head_repo,omitempty"`
		MaintainerCanModify bool              `json:"maintainer_can_modify"`
		YouCanPush          bool              `json:"you_can_push"`
		YourFork            bool              `json:"your_fork"`
		ChangedLines        *changedLinesOut  `json:"changed_lines,omitempty"`
		ChangedLinesError   string            `json:"changed_lines_error,omitempty"`
	}{prOut: prOutOf(d.PR), ChangedLines: lines, ChangedLinesError: linesErr, Body: d.Body, Threads: []threadOut{}, Checks: []checkOut{}, Reviews: []reviewOut{}, Reviewers: d.Reviewers,
		HeadRepo: d.HeadRepo, MaintainerCanModify: d.MaintainerCanModify,
		YouCanPush: headPush || d.CrossRepo && d.MaintainerCanModify && basePush,
		YourFork:   d.CrossRepo && d.HeadOwner != "" && d.HeadOwner == d.Viewer}
	for _, t := range d.Threads {
		th := threadOut{ID: t.ID, Path: t.Path, Line: t.Line, Resolved: t.Resolved, Outdated: t.Outdated}
		for _, c := range t.Comments {
			th.Comments = append(th.Comments, commentOut{Author: c.Author, Body: c.Body, At: c.Created.Format(time.RFC3339)})
		}
		out.Threads = append(out.Threads, th)
	}
	for _, c := range d.Checks {
		out.Checks = append(out.Checks, checkOut{Name: c.Name, Status: c.Status, Conclusion: c.Conclusion, Required: c.Required,
			URL: c.URL, Why: c.Why, App: c.App, RunID: c.RunID, JobID: c.JobID})
	}
	for _, r := range d.Reviews {
		out.Reviews = append(out.Reviews, reviewOut{Author: r.Author, State: r.State, Body: r.Body})
	}
	out.Conversation = []conversationOut{}
	for _, e := range d.Events {
		if e.Kind == "IssueComment" && e.ID != "" {
			out.Conversation = append(out.Conversation, conversationOut{ID: e.ID, Author: e.Actor, Body: e.Body})
		}
	}
	return out
}

func (a *App) focus(sc toolScope, space, worktree, agentRef string, pr int) (any, error) {
	now := a.now()
	switch {
	case agentRef != "":
		ag, err := a.findAgent(sc, agentRef)
		if err != nil {
			return nil, err
		}
		a.apply(now, core.FocusAgent{ID: ag.ID})
		return "Showing " + a.tabTitle(ag.TabID) + ".", nil
	case worktree != "" || (pr > 0 && space != ""):
		var sp core.Space
		var wt core.Worktree
		var err error
		if worktree != "" {
			sp, wt, err = a.findWorktree(sc, worktree)
		} else {
			sp, err = a.findSpace(sc, space)
			if err == nil && len(sp.Worktrees) > 0 {
				wt = sp.Worktrees[0]
			}
		}
		if err != nil {
			return nil, err
		}
		a.apply(now, core.OpenWorktree{ID: wt.ID})
		if pr > 0 {
			a.apply(now, core.OpenPR{WorktreeID: wt.ID, Number: pr})
			w := a.spaceWords(sp.ID)
			return "Showing " + w.PR + " " + w.Ref(pr) + ".", nil
		}
		return "Showing " + sp.Name + "/" + wt.Branch + ".", nil
	case space != "":
		sp, err := a.findSpace(sc, space)
		if err != nil {
			return nil, err
		}
		a.apply(now, core.SelectSpace{ID: sp.ID})
		return "Showing " + sp.Name + ".", nil
	}
	return nil, errors.New("pass space, worktree, agent or pr")
}

type writeArgs struct {
	Items  []map[string]any `json:"items"`
	Space  string           `json:"space"`
	Number int              `json:"number"`
	Body   string           `json:"body"`
}

func arg(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case nil:
		return ""
	}
	b, _ := json.Marshal(m[key])
	return string(b)
}

func (a *App) writeTool(now time.Time, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	return a.writeToolWith(now, caller, t, raw, nil)
}

func writeItems(raw json.RawMessage) ([]map[string]any, error) {
	var args writeArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	items := args.Items
	if len(items) == 0 {
		var top map[string]any
		_ = json.Unmarshal(raw, &top)
		if _, hasItems := top["items"]; hasItems || top == nil {
			return nil, badArguments(errors.New("items must not be empty"))
		}
		items = []map[string]any{top}
	}
	return items, nil
}

func (a *App) writeToolWith(now time.Time, caller concierge.Caller, t concierge.Tool, raw json.RawMessage, read []func(*core.ApprovalItem)) (any, error) {
	items, err := writeItems(raw)
	if err != nil {
		return nil, err
	}
	sc := a.scopeOf(caller.ID)
	if t.Kind == core.KindMoveAgent {
		if items, err = a.moveAgentItems(sc, items); err != nil {
			return nil, err
		}
	}
	var rows []core.ApprovalItem
	for i, m := range items {
		ref := arg(m, "ref")
		delete(m, "ref")
		var after []string
		if list, ok := m["after"].([]any); ok {
			for _, x := range list {
				if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
					after = append(after, strings.TrimSpace(s))
				}
			}
		}
		delete(m, "after")
		if t.Name == sendPRTool {
			m[core.ParamPRSendNumber] = cmp.Or(arg(m, "number"), "0")
		}
		row, err := a.stageRow(sc, t.Kind, m)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		row.Kind, row.Replaces, row.After = t.Kind, ref, after
		if i < len(read) && read[i] != nil {
			read[i](&row)
		}
		rows = append(rows, row)
	}
	for _, row := range rows {
		if w := a.rowWaits(row); w != nil && !a.allowStaged(caller.ID, rows, w.SpaceID) {
			return nil, toolWaits{w}
		}
	}
	out, err := a.stageBuilt(now, caller, t, rows)
	if words, ok := out.(string); ok && err == nil && t.Name == sendPRTool && len(rows) == 1 {
		out = words + prSendWords(rows[0])
	}
	if words, ok := out.(string); ok && err == nil && t.Kind == core.KindSpaceFile {
		out = words + unknownKeysWords(items)
	}
	return out, err
}

func unknownKeysWords(items []map[string]any) string {
	var out []string
	for _, m := range items {
		layer, err := spaceFileLayer(arg(m, "file"))
		if err != nil {
			continue
		}
		c, err := spacefile.Parse(layer.Rel(), []byte(arg(m, "content")))
		if err != nil {
			continue
		}
		for _, u := range c.Unknown {
			out = append(out, fmt.Sprintf("%s (line %d) of %s", u.Key, u.Line, layer.Rel()))
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "\nKept as they are, doing nothing: " + strings.Join(out, ", ") + ", keys bento doesn't know. A setting misspelled there doesn't change: stage the file again with the key bento knows (get_space_file shows the file)."
}

func (a *App) pinOutside(sc toolScope, rows []core.ApprovalItem) bool {
	any := false
	for i := range rows {
		p := rows[i].Params
		if p == nil {
			continue
		}
		if p[core.ParamReach] == "" {
			if slices.ContainsFunc(a.rowSpaces(rows[i]), func(sp core.ID) bool { return a.outsideItsSpace(sc, sp) }) {
				p[core.ParamReach] = core.ReachOutside
			}
		}
		any = any || p[core.ParamReach] == core.ReachOutside
	}
	return any
}

func (a *App) outsideRanks(sc toolScope, rows []core.ApprovalItem) error {
	for i, it := range rows {
		if it.Param(core.ParamReach) != core.ReachOutside {
			continue
		}
		for _, ag := range a.rowAgents(it) {
			if ag.PaneID == sc.pane {
				continue
			}
			if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
				return fmt.Errorf("item %d: %w", i+1, err)
			}
		}
		if err := a.outsideNewAgent(sc, it); err != nil {
			return fmt.Errorf("item %d: %w", i+1, err)
		}
		if it.Kind == core.KindRemoveWorktree {
			if _, wt, ok := a.worktreeOf(core.ID(it.Param(core.GitParamWorktree))); ok {
				if err := a.canWrite(sc, wt); err != nil {
					return fmt.Errorf("item %d: %w", i+1, err)
				}
			}
		}
	}
	return nil
}

func (a *App) outsideNewAgent(sc toolScope, it core.ApprovalItem) error {
	if it.Kind != core.KindOpenTab || it.Param(core.TabParamWhat) != core.TabAgent {
		return nil
	}
	sp, _, ok := a.worktreeOf(core.ID(it.Param(core.TabParamWorktree)))
	if !ok || !a.outsideItsSpace(sc, sp.ID) {
		return nil
	}
	return a.noWriteUp(sc, a.spaceRank(sp), sp.Name+"'s agents")
}

func (a *App) ownWorkOnly(caller concierge.Caller, t concierge.Tool, rows []core.ApprovalItem) error {
	if !caller.Agent() || caller.Access != core.AgentsRead || !t.Hands {
		return nil
	}
	ownSp, own, _, ok := a.State.Pane(caller.ID)
	if !ok {
		return errNotAnAgent
	}
	mine := map[core.ID]bool{own.ID: true}
	prs := map[string]bool{}
	for i := range ownSp.Worktrees {
		if wt := &ownSp.Worktrees[i]; wt.ID == own.ID || wt.Parent == own.ID {
			mine[wt.ID] = true
			if n := a.prNumber(wt.ID); n > 0 {
				prs[strconv.Itoa(n)] = true
			}
		}
	}
	notYours := func(i int, what string) error {
		return fmt.Errorf("item %d: %s isn't your own work: at Read you propose your worktree's (%s), and those made from it, and their pull requests. Ask the user, or to choose Read and ask in %s", i+1, what, own.DisplayName(), core.AgentTabsCanPlace)
	}
	for i, it := range rows {
		for _, sp := range a.rowSpaces(it) {
			if sp == ownSp.ID {
				continue
			}
			name := string(sp)
			if s, ok := a.State.Space(sp); ok {
				name = s.Name
			}
			return notYours(i, "a change in "+name)
		}
		if it.Param("space") == "" && it.Param(core.ParamRepo) != "" {
			return notYours(i, it.Param(core.ParamRepo))
		}
		if w := it.Param(core.GitParamWorktree); w != "" && !mine[core.ID(w)] {
			name := w
			if _, wt, ok := a.worktreeOf(core.ID(w)); ok {
				name = wt.DisplayName()
			}
			return notYours(i, name)
		}
		if n := it.Param("number"); n != "" && n != "0" && !prs[n] {
			return notYours(i, "#"+n)
		}
	}
	return nil
}

func (a *App) rowSpaces(it core.ApprovalItem) []core.ID {
	var out []core.ID
	add := func(id core.ID) {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	space := func(ref string) {
		if sp, ok := a.State.Space(core.ID(ref)); ok {
			add(sp.ID)
		}
	}
	agent := func(ref string) {
		if ag, ok := a.State.Agent(core.ID(ref)); ok {
			add(ag.SpaceID)
		}
	}
	worktree := func(ref string) {
		if sp, _, ok := a.worktreeOf(core.ID(ref)); ok {
			add(sp.ID)
		}
	}
	space(it.Param("space"))
	agent(it.Param("agent"))
	agent(it.Param(core.TabParamFork))
	worktree(it.Param(core.GitParamWorktree))
	if tab := core.ID(it.Param("tab")); tab != "" {
		if sp, _, _, ok := a.tabWhere(allSpaces, tab); ok {
			add(sp.ID)
		}
	}
	switch core.BudgetOwnerKind(it.Param(core.BudgetParamOwnerKind)) {
	case core.BudgetOfAgent:
		agent(it.Param(core.BudgetParamOwnerID))
	case core.BudgetOfWorktree:
		worktree(it.Param(core.BudgetParamOwnerID))
	case core.BudgetOfSpace:
		space(it.Param(core.BudgetParamOwnerID))
	}
	if it.Kind == core.KindMark {
		for _, id := range core.MarkAgents(it) {
			agent(string(id))
		}
		for _, id := range core.MarkWorktrees(it) {
			worktree(string(id))
		}
		for _, m := range core.MarkPRs(it) {
			add(m.PR.SpaceID)
		}
	}
	return out
}

func (a *App) rowAgents(it core.ApprovalItem) []core.Agent {
	var out []core.Agent
	for _, ref := range []string{it.Param("agent"), it.Param(core.TabParamFork)} {
		if ag, ok := a.State.Agent(core.ID(ref)); ok {
			out = append(out, ag)
		}
	}
	if core.BudgetOwnerKind(it.Param(core.BudgetParamOwnerKind)) == core.BudgetOfAgent {
		if ag, ok := a.State.Agent(core.ID(it.Param(core.BudgetParamOwnerID))); ok {
			out = append(out, ag)
		}
	}
	tab := core.ID(it.Param("tab"))
	for _, ag := range a.State.Agents {
		switch {
		case tab != "" && ag.TabID == tab,
			it.Kind == core.KindRemoveWorktree && string(ag.WorktreeID) == it.Param(core.GitParamWorktree),
			it.Kind == core.KindCloseSpace && string(ag.SpaceID) == it.Param(core.CloseSpaceParam):
			out = append(out, ag)
		}
	}
	return out
}

func (a *App) stageBuilt(now time.Time, caller concierge.Caller, t concierge.Tool, rows []core.ApprovalItem) (any, error) {
	sc := a.scopeOf(caller.ID)
	if t.Kind == core.KindCreateWorktree {
		held := a.heldWorktreeRows(caller.ID, rows)
		seen := map[string]bool{}
		for _, it := range held {
			seen[it.Param("space")+"\x00"+it.Param("branch")] = true
		}
		for i, row := range rows {
			key := row.Param("space") + "\x00" + row.Param("branch")
			if seen[key] {
				return nil, fmt.Errorf("item %d: branch %s is staged twice", i+1, row.Param("branch"))
			}
			seen[key] = true
		}
		if err := continueClash(held, rows); err != nil {
			return nil, err
		}
	}
	outside := a.pinOutside(sc, rows)
	if err := a.outsideRanks(sc, rows); err != nil {
		return nil, err
	}
	if err := a.ownWorkOnly(caller, t, rows); err != nil {
		return nil, err
	}
	heard := ""
	if caller.Agent() && !outside && len(rows) > 0 && !slices.ContainsFunc(rows, func(it core.ApprovalItem) bool { return !core.ShowsInBackground(it) }) {
		var ran bool
		var out string
		if out, heard, ran = a.showWithGrant(sc, now, caller.ID, rows); ran {
			return out, nil
		}
	}
	if caller.Agent() {
		switch ans := a.stepAnswerOf(caller.ID, t.Kind, rows, ""); {
		case ans.Verdict == core.StepRefused:
			return nil, refusedErr(ans)
		case ans.RunsAtOnce() && !outside && !a.pendingOnCard(caller.ID, rows):
			return a.runAgentAtOnce(sc, now, caller, rows, ans), nil
		}
	}
	needs := slices.ContainsFunc(rows, func(it core.ApprovalItem) bool { return len(it.Needs) > 0 })
	never := slices.ContainsFunc(rows, func(it core.ApprovalItem) bool {
		return concierge.NeverAllowedCall(t.Name, it.Param("action"), outside)
	})
	if !caller.Agent() && a.State.ChangeAnswer(caller.ID, core.StepFacts{Kind: t.Kind}).RunsAtOnce() && !needs && !never {
		var lines []string
		for _, row := range rows {
			var result error
			ran := false
			by := a.cardBy(sc, row)
			if by.by == core.SetByConcierge {
				by.by = core.SetByConciergeAtOnce
			}
			restore := a.actAs(by)
			a.execute(sc, now, row, nil, func(r rowResult) { result, ran = r.Err, true })
			restore()
			switch {
			case !ran:
				lines = append(lines, row.Title+": started")
			case result != nil:
				lines = append(lines, row.Title+": failed: "+result.Error())
			default:
				lines = append(lines, row.Title+": done")
			}
		}
		return "Allowed without approval; ran:\n" + strings.Join(lines, "\n"), nil
	}
	before, had := a.State.ProposalOf(caller.ID)
	notes := ""
	if had && before.State == core.CardRevising && !before.Delivered {
		notes = a.reviseWords(before)
	}
	var wt core.ID
	if _, w, _, ok := a.State.Pane(caller.ID); ok {
		wt = w.ID
	}
	if err := a.Dispatch(now, core.StageApproval{Caller: caller.ID, CallerName: a.callerName(caller.ID), WorktreeID: wt, Items: rows, At: now}); err != nil {
		return nil, err
	}
	card, _ := a.State.ProposalOf(caller.ID)
	words := stagedWords(before, had, card, len(rows))
	if heard != "" {
		words = heard + " " + words
	}
	if had && before.ID == card.ID {
		if before.TakenBack {
			a.apply(now, core.CallerTold{CardID: card.ID, TakenBack: true})
			words = takenBackWords + " " + words
		}
		if notes != "" {
			a.apply(now, core.CardDelivered{CardID: card.ID})
			words += "\n" + notes
		}
	}
	return words, nil
}

func (a *App) heldWorktreeRows(caller core.ID, rows []core.ApprovalItem) []core.ApprovalItem {
	card, ok := a.State.ProposalOf(caller)
	if !ok || !card.Open() {
		return nil
	}
	var held []core.ApprovalItem
	switch {
	case card.Revising():
		held = card.Next
	case !card.Waiting:
		held = card.Items
	}
	var out []core.ApprovalItem
	for _, it := range held {
		replaced := slices.ContainsFunc(rows, func(r core.ApprovalItem) bool { return r.Replaces == it.CallerRef() })
		if it.Kind == core.KindCreateWorktree && !it.Off && !replaced {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) reviseWords(card core.ApprovalCard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The user had sent proposal %d back", max(card.Proposal, 1))
	if card.Note != "" {
		b.WriteString(", with the note: " + card.Note)
	}
	b.WriteString(".")
	for _, it := range card.Items {
		if it.Suggestion != "" {
			fmt.Fprintf(&b, "\nOn %s %s: %s", it.CallerRef(), it.Title, it.Suggestion)
		}
	}
	if c := a.cardComments(card); c != "" {
		b.WriteString("\nTheir comments:\n" + c)
	}
	return b.String()
}

func (a *App) stageRow(sc toolScope, kind core.ApprovalKind, m map[string]any) (core.ApprovalItem, error) {
	p := map[string]string{}
	for k := range m {
		p[k] = arg(m, k)
	}
	row := core.ApprovalItem{Params: p}
	if core.HandToolKind(kind) {
		return a.handRow(sc, kind, row, p)
	}
	switch kind {
	case core.KindCreateWorktree:
		continues := p[core.ParamConversation] != ""
		start, err := worktreeStart(p, continues)
		if err != nil {
			return row, err
		}
		if continues {
			if err := picksWithConversation(p); err != nil {
				return row, err
			}
		}
		if err := budgetParam(p); err != nil {
			return row, err
		}
		if use, ok := a.stagedUse(sc, cmp.Or(p[core.ParamSpaceRepo], p["space"])); ok {
			if continues {
				return row, errContinueWorkIn
			}
			if start != "" {
				return row, fmt.Errorf("start %s works in a space of the user's: this card's Work in row makes its space at Approve; leave start out", start)
			}
			return a.stagedWorktreeRow(row, p, use)
		}
		sp, err := a.startSpace(sc, p["space"])
		if err != nil {
			return row, err
		}
		if err := a.noWriteUp(sc, a.spaceRank(sp), sp.Name+"'s agents"); err != nil {
			return row, err
		}
		if start != "" && (!sc.sees(sp.ID) || p[core.ParamAskedFor] != "") {
			return row, fmt.Errorf("start %s works in a space whose worktrees you see: for work in %s, leave start out and its agent does it", start, sp.Name)
		}
		if p["branch"] == "" && p["prompt"] != "" && start != core.StartNone {
			p["branch"] = branchFromPrompt(sp, p["prompt"])
		}
		if p["branch"] == "" || start != core.StartNone && p["prompt"] == "" && p[core.ParamLink] == "" {
			return row, errors.New("branch and prompt are required")
		}
		if continues {
			if err := a.continueRow(sc, sp, p); err != nil {
				return row, err
			}
		}
		if sc.sees(sp.ID) && p[core.ParamAskedFor] == "" {
			if err := a.worktreeTaken(sp, p, start); err != nil {
				return row, err
			}
		}
		delete(p, core.ParamBeside)
		if start == core.StartBeside {
			p[core.ParamBeside] = a.agentNamesIn(sp, p["branch"])
		}
		if p["mode"] != "" && p["mode"] != "default" && p["mode"] != "plan" {
			return row, fmt.Errorf("unknown mode %q", p["mode"])
		}
		if err := core.CheckEffort(p["effort"]); err != nil {
			return row, err
		}
		if err := a.defaultPlaceRow(sp, row, continues); err != nil {
			return row, err
		}
		if err := a.startPicks(sp, p); err != nil {
			return row, err
		}
		if err := a.startBudget(sp, p); err != nil {
			return row, err
		}
		if err := a.startSandbox(sp, p); err != nil {
			return row, err
		}
		if err := a.startAccount(sp, p); err != nil {
			return row, err
		}
		images, err := a.rowImages(sc, p[core.ParamImages])
		if err != nil {
			return row, err
		}
		p[core.ParamImages] = images
		p["space"] = string(sp.ID)
		if err := pullParams(p); err != nil {
			return row, err
		}
		a.subWorktreeParams(sc, sp, p)
		if p["pull_request"] == "" && p["base"] == "" && len(sp.Worktrees) > 0 {
			p["base"] = sp.Worktrees[0].Branch
		}
		row.Title = sp.Name + " / " + p["branch"]
		row.Detail = firstLine(p["prompt"])
		row.Editable = worktreeEditable(p)
		if continues {
			row.Editable = continueEditable(row.Editable)
		}
		if start == core.StartNone {
			row.Title += " · no agent"
			row.Editable = slices.DeleteFunc(row.Editable, func(k string) bool { return k == "prompt" || k == "mode" || k == core.ParamRead || agentPickKey(k) })
		}
		inWorktree(&row)
	case core.KindSendPrompt:
		if p[core.ParamPRSendNumber] != "" {
			return a.prSendRow(sc, row, p)
		}
		ag, err := a.promptTarget(sc, p["agent"])
		if err != nil {
			return row, err
		}
		if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
			return row, err
		}
		if err := a.notAtPassword(ag.PaneID); err != nil && p[core.PromptParamCancel] == "" {
			return row, err
		}
		if p[core.PromptParamCancel] != "" {
			return a.cancelPromptRow(row, ag, p)
		}
		if err := a.promptReaches(ag.ID); err != nil {
			return row, err
		}
		if err := a.promptNotes(ag, p); err != nil {
			return row, err
		}
		if p["text"] == "" && p[core.PromptParamNotes] == "" {
			return row, errors.New("text is required")
		}
		switch p["when"] {
		case "", "turn_end", "now":
		default:
			return row, fmt.Errorf(`when is "turn_end" or "now", not %q`, p["when"])
		}
		p["agent"] = string(ag.ID)
		sp, wt := a.whereIs(ag)
		delete(p, core.ParamAskedBy)
		row.Title = "Prompt to " + a.tabTitle(ag.TabID)
		if sc.space != "" && ag.SpaceID != sc.space {
			p[core.ParamAskedBy] = string(sc.pane)
			row.Title += " in " + sp.Name
		}
		row.Detail = sp.Name + " / " + wt.DisplayName() + " · agent is " + ag.Status.String()
		if p["when"] == "now" {
			row.Detail += " · typed now, during its turn, as Send Now"
		}
		if n := len(core.PromptNotes(row)); n > 0 {
			row.Title = plural(n, "note", "notes") + " on lines to " + strings.TrimPrefix(row.Title, "Prompt to ")
		}
		row.Editable = []string{"text"}
	case core.KindChangeSetting:
		if p[changeParamTeamAllow] == "true" {
			sp, ok := a.State.Space(core.ID(p[core.ChangeParamSpace]))
			if !ok {
				return row, errors.New("the space is gone")
			}
			return a.teamAllowRow(sp, p[core.ChangeParamKey], p[core.ChangeParamWhy])
		}
		ch, err := a.judgeSetting(sc, settingItem{Key: p[core.ChangeParamKey], Value: p[core.ChangeParamValue], Space: p[core.ChangeParamSpace],
			Side: p[core.ChangeParamSide], Why: p[core.ChangeParamWhy]}, true)
		if err != nil {
			return row, err
		}
		ch, _ = a.judgeCommand(cmp.Or(sc.pane, core.CallerConcierge), ch, nil)
		if ch, err = a.judgeEdits(cmp.Or(sc.pane, core.CallerConcierge), ch, nil); err != nil {
			return row, err
		}
		ch.Own = p[core.ChangeParamOwn]
		row = settingRow(ch)
		a.ownRepoFacts(&row, ch)
		a.waitForEditsTick(cmp.Or(sc.pane, core.CallerConcierge), &row, ch, nil)
	case core.KindReviewRule:
		title, err := a.reviewRow(sc, p)
		if err != nil {
			return row, err
		}
		row.Title = title
		delete(p, core.ParamReach)
		switch {
		case !agentCaller(sc):
		case p["space"] == "" && p["pattern"] == "":
			p[core.ParamReach] = core.ReachEvery
		default:
			if sp, err := a.findSpace(sc, p["space"]); err == nil && a.outsideItsSpace(sc, sp.ID) {
				p[core.ParamReach] = core.ReachOutside
			}
		}
	case core.KindSpaceFile:
		sp, err := a.findSpace(sc, p["space"])
		if err != nil {
			return row, err
		}
		layer, err := spaceFileLayer(p["file"])
		if err != nil {
			return row, err
		}
		c, err := spacefile.Parse(layer.Rel(), []byte(p["content"]))
		if err != nil {
			return row, err
		}
		if err := toolsCantStart(sp, c.Sandbox.Toolchains, c.Sandbox.Frozen); err != nil {
			return row, err
		}
		if layer == spacefile.Mine {
			if err := editsByFile(sp.Sandbox.Edits, c); err != nil {
				return row, err
			}
		}
		p["space"] = string(sp.ID)
		delete(p, core.ParamReach)
		if a.outsideItsSpace(sc, sp.ID) {
			p[core.ParamReach] = core.ReachOutside
		}
		old, _ := spacefile.ReadLayer(a.Files, expandPath(a.Files, sp.Path), layer)
		p[core.SpaceFileParamOld] = string(old)
		added, removed := lineChanges(string(old), p["content"])
		row.Title = "Rewrite " + layer.Rel() + " of " + sp.Name
		row.Detail = "+" + core.Thousands(added) + " −" + core.Thousands(removed) + " lines"
		if reach := fileReaches(sp, a.newWorktreesOn(sp), old, []byte(p["content"]), layer == spacefile.Mine); reach != "" {
			row.Detail += " · Approve allows, as written, for every agent of " + sp.Name + ": " + reach
		} else {
			row.Detail += " · nothing of it would ask for an Allow"
		}
		if n := len(c.Unknown); n > 0 {
			var keys []string
			for _, u := range c.Unknown {
				keys = append(keys, u.Key)
			}
			row.Detail += fmt.Sprintf(" · keeps %s bento doesn't know: %s", plural(n, "key", "keys"), strings.Join(keys, ", "))
		}
	case core.KindFormatFile:
		return a.formatFileRow(sc, row, p)
	case core.KindRename:
		if p["name"] == "" {
			return row, errors.New("name is required")
		}
		switch {
		case p["agent"] != "" || p["tab"] != "":
			tabID, old, err := a.tabRef(sc, p["agent"], p["tab"])
			if err != nil {
				return row, err
			}
			p["tab"] = string(tabID)
			row.Title = fmt.Sprintf("Rename tab “%s” → “%s”", old, p["name"])
			if _, ok := a.windowTab(tabID); ok {
				row.Detail = terminalWindowWords
				if agentCaller(sc) {
					p[core.ParamReach] = core.ReachOutside
				}
			}
		case p["worktree"] != "":
			sp, wt, err := a.findWorktree(sc, p["worktree"])
			if err != nil {
				return row, err
			}
			if why := core.RenameWorktreeOff(sp, wt); why != "" {
				return row, errors.New(why)
			}
			if why := core.WorktreeNameTaken(sp, wt.ID, p["name"]); why != "" {
				return row, errors.New(why)
			}
			p["worktree"] = string(wt.ID)
			row.Title = core.RenameWorktreeTitle(wt.DisplayName(), p["name"])
		case p["space"] != "":
			sp, err := a.findSpace(sc, p["space"])
			if err != nil {
				return row, err
			}
			p["space"] = string(sp.ID)
			row.Title = fmt.Sprintf("Rename space “%s” → “%s”", sp.Name, p["name"])
		default:
			return row, errors.New("pass agent, tab, worktree or space")
		}
		row.Editable = []string{"name"}
	case core.KindCloseTab:
		tabID, title, err := a.tabRef(sc, p["agent"], p["tab"])
		if err != nil {
			return row, err
		}
		if err := a.closableByTool(tabID); err != nil {
			return row, err
		}
		p["tab"] = string(tabID)
		row.Title = "Close tab “" + title + "”"
		if sp, wt, _, ok := a.tabWhere(sc, tabID); ok {
			row.Detail = sp.Name + " / " + wt.DisplayName()
		} else if _, ok := a.windowTab(tabID); ok {
			row.Detail = terminalWindowWords
			if agentCaller(sc) {
				p[core.ParamReach] = core.ReachOutside
			}
		}
	case core.KindMoveChanges:
		sp, wt, err := a.findWorktree(sc, p["worktree"])
		if err != nil {
			return row, err
		}
		if err := a.canWrite(sc, wt); err != nil {
			return row, err
		}
		var into core.Worktree
		switch {
		case p["into"] != "" && p["branch"] != "":
			return row, errors.New("pass branch for a new worktree or into for one that exists, not both")
		case p["into"] != "":
			isp, target, err := a.findWorktree(sc, p["into"])
			if err != nil {
				return row, err
			}
			if isp.ID != sp.ID || target.ID == wt.ID {
				return row, fmt.Errorf("the changes move into another worktree of %s, not %s", sp.Name, target.DisplayName())
			}
			if target.Removing {
				return row, busyNow(fmt.Errorf("%s is being removed: nothing can move into it", target.DisplayName()))
			}
			if target.Gone {
				return row, fmt.Errorf("%s was removed outside bento: nothing can move into it", target.DisplayName())
			}
			into = target
		case p["branch"] == "":
			return row, errors.New("branch (a new worktree) or into (one that exists) is required")
		}
		for _, w := range sp.Worktrees {
			if into.ID == "" && w.Branch == p["branch"] {
				return row, fmt.Errorf("%s already has a worktree for %s: move into it with into", sp.Name, p["branch"])
			}
		}
		if wt.Removing {
			return row, busyNow(fmt.Errorf("%s is being removed: nothing can move out of it", wt.DisplayName()))
		}
		if wt.Gone {
			return row, fmt.Errorf("%s was removed outside bento: nothing can move out of it", wt.DisplayName())
		}
		if _, moving := a.State.RunningMove(wt.ID); moving {
			return row, fmt.Errorf("changes are being moved out of %s already: wait for that move to end", wt.DisplayName())
		}
		if _, creating := a.State.RunningCreate(sp.ID, p["branch"]); into.ID == "" && creating {
			return row, fmt.Errorf("a worktree for %s is being created in %s now: pick another branch", p["branch"], sp.Name)
		}
		ch, loaded := a.Changes(wt.ID)
		if !loaded {
			return row, errors.New("still reading the worktree's status; call move_changes again in a moment")
		}
		paths, err := movePaths(ch, m["paths"])
		if err != nil {
			return row, err
		}
		list, _ := json.Marshal(paths)
		p["worktree"], p["paths"] = string(wt.ID), string(list)
		if into.ID != "" {
			dirty, read := intoDirty(p)
			if !read {
				ch, loaded := a.Changes(into.ID)
				if !loaded {
					return row, errors.New("still reading " + into.DisplayName() + "'s status; call move_changes again in a moment")
				}
				for _, f := range ch.Files {
					dirty = append(dirty, f.Path)
				}
			}
			if p["start_from"] == "true" {
				own, read := ownWorkOfRow(p)
				if !read {
					return row, errors.New("start_from: bento couldn't read " + into.DisplayName() + "'s own work; call move_changes again")
				}
				if err := moveClash(into.DisplayName(), paths, own.Untracked); err != nil {
					return row, err
				}
				p["into"], p["base"] = string(into.ID), ""
				delete(p, core.MoveParamAgent)
				row.Title = fmt.Sprintf("Start %s from %s and move %s into it", into.DisplayName(), wt.DisplayName(), plural(len(paths), "file", "files"))
				row.Detail = strings.Join(append([]string{sp.Name + " / " + wt.DisplayName() + " → " + into.DisplayName() + " · " + strings.Join(paths, ", ")}, startFromLines(own, into.DisplayName(), wt.DisplayName())...), "\n")
				break
			}
			delete(p, "start_from")
			delete(p, paramOwnWork)
			if err := moveClash(into.DisplayName(), paths, dirty); err != nil {
				return row, err
			}
			p["into"], p["base"] = string(into.ID), ""
			delete(p, core.MoveParamAgent)
			row.Title = fmt.Sprintf("Move %s into worktree %s", plural(len(paths), "file", "files"), into.DisplayName())
			row.Detail = sp.Name + " / " + wt.DisplayName() + " → " + into.DisplayName() + " · " + strings.Join(paths, ", ")
			break
		}
		delete(p, "start_from")
		delete(p, paramOwnWork)
		row.Title = fmt.Sprintf("Move %s to new worktree %s", plural(len(paths), "file", "files"), p["branch"])
		row.Detail = sp.Name + " / " + wt.DisplayName() + " · " + strings.Join(paths, ", ")
		if p[core.MoveParamAgent] != "false" {
			p[core.MoveParamAgent] = "true"
		}
		row.Editable = []string{"branch", core.MoveParamAgent}
	case core.KindRemoveWorktree:
		sp, wt, err := a.findWorktree(sc, p["worktree"])
		if err != nil {
			return row, err
		}
		if len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == wt.ID {
			return row, errors.New("the main worktree cannot be removed")
		}
		p["worktree"] = string(wt.ID)
		if p["keep"] == "true" {
			return a.keepWorktreeRow(row, sp, wt, p)
		}
		return a.removeRow(sc, row, sp, wt, p)
	case core.KindKillAgent:
		ag, err := a.findAgent(sc, p["agent"])
		if err != nil {
			return row, err
		}
		p["agent"] = string(ag.ID)
		sp, wt := a.whereIs(ag)
		row.Title = "Kill agent " + a.tabTitle(ag.TabID)
		row.Detail = sp.Name + " / " + wt.DisplayName() + " · " + ag.Status.String()
	case core.KindRestartAgent:
		return a.restartRow(sc, row, p)
	case core.KindPermission:
		return a.permissionRow(sc, row, p)
	case core.KindTool:
		return a.toolRowAgain(sc, row, p)
	case core.KindMoveAccount:
		return a.moveRow(sc, row, p)
	case core.KindMoveAgent:
		return a.moveAgentRow(sc, row, p)
	case core.KindSetBudget:
		return a.budgetRowAgain(row, p)
	case core.KindUseSpace:
		again, err := a.useRow(p)
		if err != nil {
			return row, err
		}
		return again, nil
	case core.KindAddRemote:
		return a.addRemoteRow(sc, p)
	case core.KindMergePR:
		if p["space"] == "" && p[core.ParamRepo] != "" {
			return a.outsideMergeRow(sc, row, p)
		}
		sp, err := a.findSpace(sc, p["space"])
		if err != nil {
			return row, err
		}
		n, _ := strconv.Atoi(p["number"])
		if n <= 0 {
			return row, errors.New("number is required")
		}
		p["space"] = string(sp.ID)
		w := a.spaceWords(sp.ID)
		putWords(p, w)
		row.Title = "Merge " + w.Ref(n)
		row.Detail = sp.Name + " · squash"
		switch p["auto_merge"] {
		case "":
		case "off":
			row.Title, row.Verb, row.Detail = "Disable Auto-Merge on "+w.Ref(n), "Disable Auto-Merge", sp.Name+" · it stays open"
			return row, nil
		default:
			return row, errors.New(`auto_merge is "off", or left out to merge`)
		}
		switch p["method"] = strings.ToUpper(strings.TrimSpace(p["method"])); p["method"] {
		case "", "SQUASH", "MERGE", "REBASE":
		default:
			return row, fmt.Errorf("method is SQUASH, MERGE or REBASE, not %q", p["method"])
		}
		row.Editable = []string{"method", "title", "body"}
		if len(sp.Worktrees) > 0 {
			if list, ok := a.PullRequests(sp.Worktrees[0].ID); ok {
				if p["method"] == "" {
					p["method"] = mergeMethodOf(list.Info)
				}
				for _, pr := range list.PRs {
					if pr.Number == n {
						row.Title += " " + pr.Title
						row.Detail = fmt.Sprintf("%s · %s · checks %s", sp.Name, strings.ToLower(methodWords(p["method"])), strings.ToLower(orDefault(pr.Checks)))
						p["head"] = cmp.Or(p["head"], pr.HeadOID)
					}
				}
			}
		}
		p["method"] = cmp.Or(p["method"], "SQUASH")
		place, err := a.prPlace(sc, sp, n)
		if err != nil {
			return row, err
		}
		rows := []core.ApprovalItem{row}
		place.pin(rows, "this merge")
		row = rows[0]
	case core.KindRequestReview:
		return a.requestReviewRow(sc, row, p)
	default:
		return row, fmt.Errorf("cannot stage %s", kind)
	}
	return row, nil
}

func (a *App) requestReviewRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if p["space"] == "" && p[core.ParamRepo] != "" {
		return a.outsideReviewRow(sc, row, p)
	}
	sp, err := a.findSpace(sc, p["space"])
	if err != nil {
		return row, err
	}
	n, _ := strconv.Atoi(p["number"])
	w := a.spaceWords(sp.ID)
	if n <= 0 {
		return row, errors.New("number is required: the " + w.PR + " to ask about")
	}
	if len(sp.Worktrees) == 0 {
		return row, errors.New("the space has no worktree")
	}
	p["space"] = string(sp.ID)
	putWords(p, w)
	var logins []string
	if raw := p[core.ParamReviewers]; strings.HasPrefix(raw, "[") {
		var list []string
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			return row, errors.New("reviewers is a list of " + w.Site + " logins")
		}
		logins = core.SplitLogins(strings.Join(list, ","))
	} else {
		logins = core.SplitLogins(raw)
	}
	d, loaded := a.PRDetail(sp.Worktrees[0].ID, n)
	if len(logins) == 0 {
		if !loaded {
			return row, fmt.Errorf("reviewers is required: bento hasn't read %s yet; get_pull_request lists who reviewed it", w.Ref(n))
		}
		logins = forge.ThreadAuthors(d, a.answeredThreads(sc, sp.ID, n))
		if len(logins) == 0 {
			logins = forge.PastReviewers(d)
		}
		if len(logins) == 0 {
			return row, fmt.Errorf("nobody reviewed %s yet: name the reviewers to ask", w.Ref(n))
		}
	}
	p[core.ParamReviewers] = strings.Join(logins, ", ")
	if repo, ok := a.repoParam(p); ok {
		p[core.CommentParamRepo] = repoRef(repo)
	}
	row.Title = core.RequestReviewTitle(logins)
	row.Detail = w.Ref(n) + " · " + sp.Name
	if loaded {
		p["title"] = d.PR.Title
		row.Detail = w.Ref(n) + " " + d.PR.Title + " · " + sp.Name
	}
	row.Editable = []string{core.ParamReviewers}
	place, err := a.prPlace(sc, sp, n)
	if err != nil {
		return row, err
	}
	rows := []core.ApprovalItem{row}
	place.pin(rows, "this review request")
	return rows[0], nil
}

func (a *App) answeredThreads(sc toolScope, space core.ID, n int) []string {
	caller := cmp.Or(sc.pane, core.CallerConcierge)
	card, ok := a.State.ProposalOf(caller)
	if !ok {
		return nil
	}
	var out []string
	for _, it := range append(slices.Clone(card.Items), card.Next...) {
		switch {
		case it.Kind == core.KindReply && it.Param("number") == strconv.Itoa(n) && it.Param("space") == string(space):
			out = append(out, it.Param("thread"))
		case it.Kind == core.KindShipReply && it.ShipReplyNumber() == n:
			for _, r := range it.ShipReplies() {
				if r.Thread != "" {
					out = append(out, r.Thread)
				}
			}
		}
	}
	return out
}

func mergeMethodOf(info forge.RepoInfo) string {
	allowed := map[string]bool{"MERGE": info.MergeAllowed, "SQUASH": info.SquashAllowed, "REBASE": info.RebaseAllowed}
	switch {
	case allowed[info.DefaultMergeMethod]:
		return info.DefaultMergeMethod
	case allowed["SQUASH"] || !info.MergeAllowed && !info.RebaseAllowed:
		return "SQUASH"
	case allowed["MERGE"]:
		return "MERGE"
	}
	return "REBASE"
}

func methodWords(m string) string {
	switch m {
	case "MERGE":
		return "Create a merge commit"
	case "REBASE":
		return "Rebase and merge"
	}
	return "Squash and merge"
}

func pullParams(p map[string]string) error {
	raw := p["pull_request"]
	if raw == "" {
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fmt.Errorf("pull_request is a number, not %q", raw)
	}
	p["pull_request"], p["base"] = strconv.Itoa(n), ""
	p["remote"] = cmp.Or(p["remote"], "origin")
	return nil
}

func worktreeEditable(p map[string]string) []string {
	if p["pull_request"] != "" {
		return append([]string{"branch", "prompt", "mode", core.ParamRead}, startPickKeys...)
	}
	return append([]string{"branch", "base", "prompt", "mode", core.ParamRead}, startPickKeys...)
}

var startPickKeys = []string{"model", "effort", "agent", "account", "budget", "place", "sandbox"}

func agentPickKey(k string) bool {
	return k == "model" || k == "effort" || k == "agent" || k == "account" || k == "budget"
}

func (a *App) stagedWorktreeRow(row core.ApprovalItem, p map[string]string, use core.ApprovalItem) (core.ApprovalItem, error) {
	if p["branch"] == "" && p["prompt"] != "" {
		p["branch"] = branchFromPrompt(core.Space{}, p["prompt"])
	}
	if p["branch"] == "" {
		return row, errors.New("branch is required")
	}
	if p["prompt"] == "" && p[core.ParamLink] == "" {
		return row, errors.New("prompt is required")
	}
	if p["mode"] != "" && p["mode"] != "default" && p["mode"] != "plan" {
		return row, fmt.Errorf("unknown mode %q", p["mode"])
	}
	if err := pullParams(p); err != nil {
		return row, err
	}
	if pick, _ := core.ParseUsePick(use.Param(core.UseParamPick)); pick.Space != "" && p[core.ParamAskedFor] == "" {
		if sp, ok := a.State.Space(pick.Space); ok {
			if err := a.worktreeTaken(sp, p, ""); err != nil {
				return row, err
			}
		}
	}
	repo := use.Param(core.UseParamRepo)
	p["space"], p[core.ParamSpaceRepo] = "", repo
	_, name, _ := strings.Cut(repo, "/")
	row.Needs = []core.RowNeed{{Ref: use.Ref}}
	row.Title = name + " / " + p["branch"]
	row.Detail = firstLine(p["prompt"])
	if row.Detail == "" {
		row.Detail = "From " + cmp.Or(p["issue"], repo+"#"+p["pull_request"])
	}
	row.Editable = worktreeEditable(p)
	inWorktree(&row)
	return row, nil
}

func (a *App) worktreeTaken(sp core.Space, p map[string]string, start string) error {
	branch := strings.TrimSpace(p["branch"])
	_, creating := a.State.RunningCreate(sp.ID, branch)
	if _, pending := a.conc.worktrees[string(sp.ID)+"\x00"+branch]; creating || pending {
		return fmt.Errorf("a worktree for %s is being created in %s now: wait for it, then send its agent a prompt with send_prompts", branch, sp.Name)
	}
	found := false
	for _, wt := range sp.Worktrees {
		if wt.Branch != p["branch"] {
			continue
		}
		found = true
		if start == core.StartNone {
			return fmt.Errorf("%s is a worktree of %s already, at %s: nothing to make. open_tabs opens a tab in it", branch, sp.Name, wt.Path)
		}
		for _, ag := range a.State.Agents {
			if ag.WorktreeID == wt.ID && start != core.StartBeside {
				return errors.New(core.AgentWorksIn(wt.Branch, ag) + ", or stage this row with start beside for a second agent there")
			}
		}
		if p[core.ParamInWorktree] == "" {
			return fmt.Errorf("%s already has a worktree for %s", sp.Name, p["branch"])
		}
	}
	if start == core.StartBeside && (!found || p[core.ParamInWorktree] == "") {
		return fmt.Errorf("no worktree of %s in %s for an agent to start beside another: leave start out, and the row creates it with its agent", branch, sp.Name)
	}
	return nil
}

func worktreeStart(p map[string]string, continues bool) (string, error) {
	start := strings.TrimSpace(p[core.ParamStart])
	switch start {
	case "", core.StartAgent:
		delete(p, core.ParamStart)
		return "", nil
	case core.StartNone, core.StartBeside:
	default:
		return "", fmt.Errorf("start is one of %s, not %q", strings.Join(core.StartWords, ", "), start)
	}
	p[core.ParamStart] = start
	if continues {
		return "", fmt.Errorf("start %s goes with a new agent, not with conversation \"this\": your conversation goes on there; leave start out", start)
	}
	if start == core.StartNone {
		var given []string
		for _, k := range []string{"prompt", core.ParamImages, "mode", "effort", "agent", "model", "budget", "sandbox", "title"} {
			if strings.TrimSpace(p[k]) != "" {
				given = append(given, k)
			}
		}
		if len(given) > 0 {
			return "", fmt.Errorf("start none opens no agent: leave out %s (a shell tab opens in the worktree; open_tabs starts an agent there later, send_prompts gives it a prompt)", strings.Join(given, ", "))
		}
	}
	return start, nil
}

func (a *App) agentNamesIn(sp core.Space, branch string) string {
	var names []string
	for _, wt := range sp.Worktrees {
		if wt.Branch != branch {
			continue
		}
		for _, ag := range a.State.Agents {
			if ag.WorktreeID == wt.ID {
				names = append(names, cmp.Or(ag.Name, string(core.AgentClaude)))
			}
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func inWorktree(row *core.ApprovalItem) {
	if !core.InWorktree(*row) {
		return
	}
	row.Title = core.InWorktreeTitle(row.Param(core.ParamAgentName), row.Param("branch"), len(core.KeptFiles(*row)))
	if others := row.Param(core.ParamBeside); others != "" {
		row.Title = core.BesideHead(row.Param(core.ParamAgentName), row.Param("branch"), others)
	}
	row.Verb = "Start " + cmp.Or(row.Param(core.ParamAgentName), string(core.AgentClaude))
	row.Editable = slices.DeleteFunc(row.Editable, func(k string) bool { return k == "branch" || k == "base" })
}

func movePaths(ch gitdiff.Changes, raw any) ([]string, error) {
	list, _ := raw.([]any)
	want := map[string]bool{}
	for _, v := range list {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			want[strings.TrimPrefix(strings.TrimSpace(s), "./")] = false
		}
	}
	if len(want) == 0 {
		return nil, errors.New("paths must list at least one changed file")
	}
	var out []string
	for _, f := range ch.Files {
		hit := false
		for p := range want {
			if f.Path == p || strings.HasSuffix(p, "/") && strings.HasPrefix(f.Path, p) {
				want[p], hit = true, true
			}
		}
		if hit {
			out = append(out, f.Path)
		}
	}
	var missing []string
	for p, found := range want {
		if !found {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("no uncommitted change in %s; get_changes lists the changed files", strings.Join(missing, ", "))
	}
	return out, nil
}

func orDefault(s string) string {
	if s == "" {
		return "default"
	}
	return s
}

func (a *App) tabWhere(sc toolScope, tabID core.ID) (core.Space, core.Worktree, core.Tab, bool) {
	for _, sp := range a.seenSpaces(sc) {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == tabID {
					return sp, wt, t, true
				}
			}
		}
	}
	return core.Space{}, core.Worktree{}, core.Tab{}, false
}

func (a *App) closableByTool(tabID core.ID) error {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID != tabID {
					continue
				}
				switch t.Kind() {
				case core.PaneEditor:
					return fmt.Errorf("cannot close “%s”: an editor tab may hold unsaved text, which only the window can save. Ask the user to close it", t.Title)
				case core.PaneDiff:
					return fmt.Errorf("cannot close “%s”: the diff may hold unsaved text, which only the window can save. Ask the user to close it", t.Title)
				}
				return nil
			}
		}
	}
	return nil
}

func (a *App) tabRef(sc toolScope, agentRef, tabRef string) (core.ID, string, error) {
	if agentRef != "" {
		ag, err := a.findAgent(sc, agentRef)
		if err != nil {
			return "", "", err
		}
		return ag.TabID, a.tabTitle(ag.TabID), nil
	}
	if _, _, t, ok := a.tabWhere(sc, core.ID(tabRef)); ok {
		return t.ID, t.Title, nil
	}
	if t, ok := a.windowTab(core.ID(tabRef)); ok {
		if err := a.windowRefused(sc); err != nil {
			return "", "", err
		}
		return t.ID, t.Title, nil
	}
	return "", "", fmt.Errorf("no tab %q", tabRef)
}

func (a *App) execute(sc toolScope, now time.Time, it core.ApprovalItem, in map[string]string, done rowDone) {
	defer a.actAs(a.cardBy(sc, it))()
	actor := callerActor(sc.pane)
	defer a.acting(actor)()
	done = a.countingRowFailure(actor, done)
	done = a.markingOpener(sc, it, done)
	p := it.Params
	if it.Kind == core.KindCreateWorktree && p["space"] == "" && in["space"] != "" {
		it.Params = maps.Clone(p)
		it.Params["space"] = in["space"]
		p = it.Params
	}
	if err := a.stillInScope(sc, it); err != nil {
		done.onErr(err)
		return
	}
	run := func(cmds ...core.Command) {
		for _, c := range cmds {
			if err := a.Dispatch(now, c); err != nil {
				done.onErr(err)
				return
			}
		}
		done(rowResult{})
	}
	if it.Kind.Ships() {
		a.executeShip(now, it, in, done)
		return
	}
	if core.GitToolKind(it.Kind) {
		a.executeGitTool(now, it, sc.pane, done)
		return
	}
	if core.HandToolKind(it.Kind) {
		a.executeHand(sc, now, it, done)
		return
	}
	switch it.Kind {
	case core.KindPermission:
		a.executePermission(sc, now, it, done)
	case core.KindTool:
		a.executeTool(now, it, done)
	case core.KindUseSpace:
		if core.ProposesSpace(it) {
			a.executeProposedSpace(now, it, done)
			return
		}
		a.executeUse(now, it, done)
	case core.KindAddRemote:
		a.executeAddRemote(now, it, in, done)
	case core.KindCreateWorktree:
		sp, ok := a.State.Space(core.ID(p["space"]))
		if !ok {
			done.onErr(errors.New("the space is gone"))
			return
		}
		if core.Continues(it) {
			a.executeContinue(sc, now, sp, it, done)
			return
		}
		if p[core.ParamLink] != "" || p[core.ParamFacts] != "" || len(it.Facts) > 0 {
			id, by, actor := sp.ID, a.changeByNow(), a.actor
			a.freshFacts(sp, p, func(fresh map[string]string) {
				sp, ok := a.State.Space(id)
				if !ok {
					done.onErr(errors.New("the space is gone"))
					return
				}
				defer a.actAs(by)()
				defer a.acting(actor)()
				a.createRowWorktree(a.now(), sp, fresh, done)
			})
			return
		}
		a.createRowWorktree(now, sp, p, done)
	case core.KindSendPrompt:
		if core.IsPRSend(it) {
			run(a.prSendCommands(it, now)...)
			return
		}
		if p[core.PromptParamCancel] != "" {
			run(core.RemoveOutboxItem{AgentID: core.ID(p["agent"]), ItemID: core.ID(p[core.PromptParamCancel])})
			return
		}
		if len(core.PromptNotes(it)) > 0 {
			a.sendNotes(now, it, done)
			return
		}
		run(core.QueuePrompt{AgentID: core.ID(p["agent"]), Text: a.withSender(sc.pane, core.ID(p["agent"]), p["text"]), At: now, Now: p["when"] == "now", ByOthers: true})
	case core.KindChangeSetting:
		if p[changeParamTeamAllow] == "true" {
			a.executeTeamAllow(it, done, run)
			return
		}
		a.executeChangeSetting(now, it, done)
	case core.KindFolderRead:
		a.executeFolderRead(now, it, done)
	case core.KindTakeBack:
		cmd, err := core.TakeBackCommand(it, now)
		if err != nil {
			done.onErr(err)
			return
		}
		run(cmd)
	case core.KindSetSetting:
		r, ok := appsettings.Find(p["key"])
		if !ok {
			done(rowResult{Err: fmt.Errorf("bento has no setting %q any more", p["key"]), NoRetry: true, RetryWhy: "the setting is gone", StageAgain: "it with propose_settings, by the key get_settings gives"})
			return
		}
		cmd, err := r.Set(a.State, p["key"], p["value"])
		if err != nil {
			done.onErr(err)
			return
		}
		run(cmd)
	case core.KindReviewRule:
		cmd, err := a.reviewCommand(sc, p)
		if err != nil {
			done.onErr(err)
			return
		}
		run(cmd)
	case core.KindSpaceFile:
		sp, ok := a.State.Space(core.ID(p["space"]))
		if !ok {
			done.onErr(errors.New("the space is gone"))
			return
		}
		layer, err := spaceFileLayer(p["file"])
		if err == nil {
			_, err = spacefile.Parse(layer.Rel(), []byte(p["content"]))
		}
		root := expandPath(a.Files, sp.Path)
		defer a.recordAround(now, sp)()
		if err == nil {
			err = spacefile.EnsureGitignore(a.Files, root)
		}
		var path string
		if err == nil {
			path, err = spacefile.LayerFile(root, layer)
		}
		if err == nil {
			err = spacefile.WriteIn(a.Files, root, path, []byte(strings.TrimRight(p["content"], "\n")+"\n"))
		}
		if err == nil {
			delete(a.spaceFiles, sp.ID)
			err = a.loadSpaceFile(now, sp.ID)
		}
		done.onErr(err)
	case core.KindFormatFile:
		a.executeFormatFile(p, done)
	case core.KindRename:
		if p["tab"] != "" {
			run(core.RenameTab{ID: core.ID(p["tab"]), Title: p["name"]})
			return
		}
		if p["worktree"] != "" {
			run(core.RenameWorktree{ID: core.ID(p["worktree"]), Name: p["name"]})
			return
		}
		run(core.RenameSpace{ID: core.ID(p["space"]), Name: p["name"]})
	case core.KindCloseTab:
		if err := a.closableByTool(core.ID(p["tab"])); err != nil {
			done.onErr(err)
			return
		}
		run(core.CloseTab{ID: core.ID(p["tab"])})
	case core.KindRemoveWorktree:
		if p["keep"] == "true" {
			run(core.KeepWorktree{ID: core.ID(p["worktree"]), User: true})
			return
		}
		a.executeRemove(now, it, in, done)
	case core.KindMoveChanges:
		var paths []string
		if err := json.Unmarshal([]byte(p["paths"]), &paths); err != nil {
			done.onErr(fmt.Errorf("paths: %w", err))
			return
		}
		id, into := core.ID(p["worktree"]), core.ID(p["into"])
		if into != "" {
			if _, _, ok := a.worktreeOf(into); !ok {
				done.onErr(errors.New("the worktree the files go into is gone: nothing was moved"))
				return
			}
		}
		agentTab := into == "" && p[core.MoveParamAgent] == "true"
		start := into != "" && p["start_from"] == "true"
		if err := a.Dispatch(now, core.MoveChanges{WorktreeID: id, Paths: paths, Branch: p["branch"], Base: p["base"], Into: into, Stay: true, OpenAgent: agentTab, FromSource: start, KeepOwn: start}); err != nil {
			done.onErr(err)
			return
		}
		if !a.whenMoved(id, func(err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			out := map[string]string{"branch": p["branch"]}
			if agentTab {
				out["agent"] = "a new agent's tab is open in the new worktree, at its prompt, nothing typed"
			}
			if _, target, ok := a.worktreeOf(into); ok {
				out["branch"], out["into"] = target.Branch, string(target.ID)
			}
			if ref := a.moves.keptOf[id]; ref != "" {
				out["kept"] = ref
				delete(a.moves.keptOf, id)
			}
			done(rowResult{Out: out})
		}) {
			done.onErr(errors.New("the move did not start; its balloon says why"))
		}
	case core.KindKillAgent:
		if ag, ok := a.State.Agent(core.ID(p["agent"])); ok && a.startOut(ag.PaneID) {
			done(a.killStart(now, ag))
			return
		}
		run(core.KillAgent{ID: core.ID(p["agent"])})
	case core.KindRestartAgent:
		ag, _ := a.State.Agent(core.ID(p["agent"]))
		cmd := restartActionCommand(ag, p)
		if err := a.Dispatch(now, cmd); err != nil {
			done.onErr(err)
			return
		}
		r := rowResult{}
		if _, restarts := cmd.(core.RestartAgents); restarts {
			r.Note = a.startSignedOut(ag.PaneID)
		}
		done(r)
	case core.KindMoveAccount:
		ag, _ := a.State.Agent(core.ID(p["agent"]))
		if p["cancel"] == "true" {
			run(core.CancelAccountRestart{PaneID: ag.PaneID})
			return
		}
		if a.State.OpencodePane(ag.PaneID) {
			run(core.SetPaneAccount{PaneID: ag.PaneID, ID: core.ID(p["account"]), Provider: core.Provider(p["provider"])})
			return
		}
		cmd := core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: core.ID(p["account"]), From: core.ChoiceFromTool}
		if p["when"] == "now" {
			cmd.Now = cmd.PaneIDs
		}
		run(cmd)
	case core.KindMoveAgent:
		a.executeMoveAgent(it, done)
	case core.KindSetBudget:
		cmds, err := budgetRowCommands(it)
		if err != nil {
			done.onErr(err)
			return
		}
		run(cmds...)
	case core.KindComment:
		a.executeComment(it, in["pushed"], postDone(it, done))
	case core.KindRequestReview:
		a.executeRequestReview(it, done)
	case core.KindUpdateIssue:
		a.executeUpdateIssue(it, done)
	case core.KindOpenIssue:
		a.executeOpenIssue(it, done)
	case core.KindShareFeedback:
		a.executeShareFeedback(it, done)
	case core.KindStarBento:
		a.executeStar(it, done)
	case core.KindReview:
		a.executeReview(it, done)
	case core.KindReply:
		a.executeReply(it, in["pushed"], postDone(it, done))
	case core.KindMergePR:
		if p["space"] == "" && p[core.ParamRepo] != "" {
			a.executeOutsideMerge(it, done)
			return
		}
		sp, ok := a.State.Space(core.ID(p["space"]))
		if !ok || len(sp.Worktrees) == 0 {
			done.onErr(errors.New("the space is gone"))
			return
		}
		n, _ := strconv.Atoi(p["number"])
		wt := sp.Worktrees[0].ID
		posted := func(err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			r := rowResult{}
			if d, ok := a.PRDetail(wt, n); ok && d.PR.URL != "" {
				r.Out = map[string]string{"url": d.PR.URL}
			}
			done(r)
		}
		a.whenPRLoaded(sp, n, func(err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			now := a.now()
			switch it.Kind {
			case core.KindMergePR:
				act := core.PRAction{WorktreeID: wt, Number: n, Kind: core.PRMerge, Method: cmp.Or(p["method"], "SQUASH"), Head: p["head"]}
				if it.MergeTextEdited() {
					act.Title, act.Body = p["title"], p["body"]
				}
				if p["auto_merge"] == "off" {
					act = core.PRAction{WorktreeID: wt, Number: n, Kind: core.PRAutoMergeOff}
				}
				a.prActionThen(now, act, posted)
			}
		})
	default:
		done.onErr(fmt.Errorf("cannot run %s", it.Kind))
	}
}

func (a *App) createRowWorktree(now time.Time, sp core.Space, p map[string]string, done rowDone) {
	key := string(sp.ID) + "\x00" + strings.TrimSpace(p["branch"])
	if _, busy := a.conc.worktrees[key]; busy {
		done.onErr(fmt.Errorf("another change creates %s already", p["branch"]))
		return
	}
	if core.InWorktree(core.ApprovalItem{Params: p}) {
		a.startInWorktree(now, sp, p, done, true)
		return
	}
	pr, _ := strconv.Atoi(p["pull_request"])
	issue := ""
	if l, err := a.parseLink(p["issue"]); err == nil && l.Number > 0 {
		issue = l.String()
	}
	a.pendWorktree(now, sp, p, done)
	tab := core.PaneKind("")
	if p[core.ParamStart] == core.StartNone {
		tab = core.PaneShell
	}
	budget, unlimited := core.StartBudgetOf(p["budget"])
	remEnv, err := a.placeOf(p["place"])
	if err != nil {
		delete(a.conc.worktrees, key)
		done.onErr(err)
		return
	}
	if err := a.startBudget(sp, p); err != nil {
		delete(a.conc.worktrees, key)
		done.onErr(err)
		return
	}
	parent := a.liveParent(sp, p)
	if err := a.Dispatch(now, core.NewWorktree{SpaceID: sp.ID, Branch: p["branch"], Base: p["base"], PullRequest: pr, Remote: p["remote"], Repo: p["repo"],
		Head: p[core.ParamPRHead], HeadRepo: p[core.ParamPRHeadRepo], Issue: issue, Existing: p[core.ParamExisting] != "",
		Parent: parent, Effort: p["effort"], Agent: p["agent"], Model: p["model"], Budget: budget, Unlimited: unlimited, Tab: tab, RemEnv: remEnv, Sandbox: rowSandbox(p), Account: a.rowAccountID(sp, p)}); err != nil {
		delete(a.conc.worktrees, key)
		a.worktreeFailFacts(sp, strings.TrimSpace(p["branch"]), err, done)
	}
}

func (a *App) worktreeFailFacts(sp core.Space, branch string, err error, done rowDone) {
	i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool { return w.Branch == branch })
	if i < 0 {
		done.onErr(err)
		return
	}
	wt := sp.Worktrees[i]
	agent := ""
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt.ID {
			agent = cmp.Or(ag.Name, string(core.AgentClaude)) + " (" + ag.Status.String() + ")"
			break
		}
	}
	path := expandPath(a.Files, wt.Path)
	a.background(func() {
		dirty, derr := worktree.Dirty(a.gitAt(path))
		a.post(func() {
			facts := branch + " is a worktree already, at " + wt.Path
			files := ""
			switch kept := statusPaths(dirty); {
			case derr != nil:
				files = "git could not read what is uncommitted in it"
			case len(kept) == 0:
				files = "nothing uncommitted"
			case len(kept) == 1:
				files = "1 uncommitted file (" + kept[0] + ")"
			default:
				files = fmt.Sprintf("%d uncommitted files (%s)", len(kept), strings.Join(kept, ", "))
			}
			if agent != "" {
				facts += ", with " + agent + " in it, " + files + ": send that agent a prompt with send_prompts"
			} else {
				facts += ": no agent, " + files + ". create_worktrees for " + branch + " now starts the agent in it, keeping them"
			}
			done(rowResult{Err: err, Facts: facts})
		})
	})
}

func (a *App) pendWorktree(now time.Time, sp core.Space, p map[string]string, done rowDone) {
	key := string(sp.ID) + "\x00" + strings.TrimSpace(p["branch"])
	mode := p["mode"]
	if mode == "default" {
		mode = ""
	}
	branch := strings.TrimSpace(p["branch"])
	prompt, images := rowPromptImages(core.FirstMessageText(p), p[core.ParamImages])
	finish := func(note string, waitsIn core.ID, err error) {
		var cancelled creationCancelled
		if errors.As(err, &cancelled) {
			done(rowResult{Err: err, Cancelled: true})
			return
		}
		if err != nil {
			done.onErr(err)
			return
		}
		r := rowResult{Out: map[string]string{"branch": branch}, Note: note}
		if waitsIn != "" {
			r.Out[core.RowOutWaitsIn] = string(waitsIn)
		}
		if sp, ok := a.State.Space(sp.ID); ok {
			for _, wt := range sp.Worktrees {
				if wt.Branch == branch {
					r.Out["worktree"] = string(wt.ID)
				}
			}
		}
		if by := core.ID(p[core.ParamAskedBy]); by != "" && r.Out["worktree"] != "" {
			a.apply(a.now(), core.SetAskedBy{WorktreeID: core.ID(r.Out["worktree"]), Pane: by})
		}
		done(r)
	}
	pw := pendingWorktree{prompt: prompt, images: images, mode: mode, title: p["title"], grants: readGrants(p[core.ParamRead], now), by: a.changeByNow(),
		done: func(err error) { finish("", "", err) },
		held: func(pane core.ID, waits string) {
			finish(cmp.Or(p[core.ParamAgentName], string(core.AgentClaude))+" waits in its tab for you to "+waits, pane, nil)
		}}
	if p[core.ParamStart] == core.StartNone {
		pw.made = func(core.ID, bool) { finish(core.NoAgentNote(branch), "", nil) }
	}
	a.pendTask(key, pw)
}

func (a *App) startInWorktree(now time.Time, sp core.Space, p map[string]string, done rowDone, relist bool) {
	branch := strings.TrimSpace(p["branch"])
	i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool { return w.Branch == branch })
	if i < 0 && relist {
		id, dir, tool := sp.ID, expandHome(a.Files, sp.Path), a.Worktrees
		a.background(func() {
			list, err := tool.List(dir)
			a.post(func() {
				sp, ok := a.State.Space(id)
				if !ok {
					done.onErr(errors.New("the space is gone"))
					return
				}
				if err == nil {
					a.reconcileWorktrees(a.now(), id, list, "")
					sp, _ = a.State.Space(id)
				}
				a.startInWorktree(a.now(), sp, p, done, false)
			})
		})
		return
	}
	if i < 0 {
		done.onErr(fmt.Errorf("the worktree of %s is gone since the card was made: nothing was started", branch))
		return
	}
	wt := sp.Worktrees[i]
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt.ID && p[core.ParamStart] != core.StartBeside {
			done.onErr(errors.New(core.AgentWorksIn(branch, ag)))
			return
		}
	}
	a.pendWorktree(now, sp, p, done)
	budget, unlimited := core.StartBudgetOf(p["budget"])
	if err := a.Dispatch(now, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Background: true, Effort: p["effort"], Agent: p["agent"], Model: p["model"], Budget: budget, Unlimited: unlimited, Sandbox: rowSandbox(p)}); err != nil {
		a.createFailedFor(sp.ID, branch, err)
	}
}

func (a *App) pendingWorktreeFor(sp core.Space, wt core.Worktree, paneID core.ID) (pendingWorktree, bool) {
	if a.trying(paneID) {
		return pendingWorktree{}, false
	}
	key := string(sp.ID) + "\x00" + wt.Branch
	pw, ok := a.conc.worktrees[key]
	if ok && pw.pane != "" && pw.pane != paneID {
		return pendingWorktree{}, false
	}
	if ok {
		delete(a.conc.worktrees, key)
		if len(pw.grants) > 0 {
			restore := a.actAs(pw.by)
			a.apply(a.now(), core.GrantGitHubToTask{WorktreeID: wt.ID, Grants: pw.grants})
			restore()
		}
		if pw.prompt != "" {
			a.apply(a.now(), core.KeepFirstPrompt{PaneID: paneID, Prompt: core.FirstPrompt{Text: pw.prompt, Images: pw.images}})
		}
		return pw, ok
	}
	if _, _, p, found := a.State.Pane(paneID); found && p.FirstPrompt != nil {
		return pendingWorktree{prompt: p.FirstPrompt.Text, images: p.FirstPrompt.Images, done: func(error) {}}, true
	}
	return pw, ok
}

func (a *App) holdTask(s *sandboxStart) {
	if !s.concierge {
		return
	}
	if a.sbx.tasks == nil {
		a.sbx.tasks = map[core.ID]*sandboxStart{}
	}
	a.sbx.tasks[s.paneID] = s
}

func (a *App) taskRan(s *sandboxStart) {
	if a.sbx.tasks[s.paneID] == s {
		delete(a.sbx.tasks, s.paneID)
	}
}

func (a *App) giveBackTask(pane core.ID, waits string) {
	s, ok := a.sbx.tasks[pane]
	if !ok {
		return
	}
	delete(a.sbx.tasks, pane)
	a.keepTask(s, waits)
}

func (a *App) keepTask(s *sandboxStart, waits string) {
	if !s.concierge {
		return
	}
	a.keepTaskFor(s.paneID, s.sp.ID, s.wt.Branch, s.pending, waits)
}

func (a *App) keepTaskFor(pane, space core.ID, branch string, pw pendingWorktree, waits string) {
	if _, _, _, alive := a.State.Pane(pane); !alive {
		pw.done(errors.New("the agent's tab closed before it started"))
		return
	}
	key := string(space) + "\x00" + branch
	if _, taken := a.conc.worktrees[key]; taken {
		pw.done(fmt.Errorf("another change creates %s already", branch))
		return
	}
	pw.grants, pw.pane = nil, pane
	if pw.held != nil {
		held := pw.held
		pw.held, pw.done = nil, func(error) {}
		defer held(pane, waits)
	}
	a.pendTask(key, pw)
}

func (a *App) pendTask(key string, pw pendingWorktree) {
	if a.conc.worktrees == nil {
		a.conc.worktrees = map[string]pendingWorktree{}
	}
	a.conc.worktrees[key] = pw
}

func (a *App) keptFor(sp core.Space, wt core.Worktree, paneID core.ID) bool {
	pw, ok := a.conc.worktrees[string(sp.ID)+"\x00"+wt.Branch]
	if ok && pw.pane == paneID {
		return true
	}
	_, _, p, found := a.State.Pane(paneID)
	return !ok && found && p.FirstPrompt != nil
}

func readGrants(read string, at time.Time) []core.GitHubGrant {
	var out []core.GitHubGrant
	for _, r := range strings.Split(read, ",") {
		r = strings.TrimSpace(r)
		if !strings.Contains(r, "/") {
			continue
		}
		for _, area := range []core.GitHubArea{core.AreaCode, core.AreaIssues, core.AreaPullRequests} {
			out = append(out, core.GitHubGrant{Repo: r, Area: area, At: at})
		}
	}
	return out
}

func (a *App) reviewRow(sc toolScope, p map[string]string) (string, error) {
	cmd, err := a.reviewCommand(sc, p)
	if err != nil {
		return "", err
	}
	switch c := cmd.(type) {
	case core.SetReviewRule:
		old := "default"
		if r, ok := a.State.Settings.Review.Rules[c.Rule]; ok {
			old = r.Effect
		}
		return fmt.Sprintf("Review rule “%s”: %s → %s (every space)", c.Rule, old, orDefault(c.Effect)), nil
	case core.EditSpaceReview:
		sp, _ := a.State.Space(c.SpaceID)
		switch c.Op {
		case core.ReviewSetRule:
			return fmt.Sprintf("Review rule “%s” in %s → %s (only me)", c.Rule, sp.Name, orDefault(c.Effect)), nil
		case core.ReviewRemovePattern:
			return fmt.Sprintf("Remove review pattern %s in %s (only me)", c.Glob, sp.Name), nil
		}
		return fmt.Sprintf("Review pattern %s is %s in %s (only me)", c.Glob, c.Is, sp.Name), nil
	}
	return "", errors.New("unknown review change")
}

func (a *App) reviewCommand(sc toolScope, p map[string]string) (core.Command, error) {
	points, _ := strconv.Atoi(p["points"])
	if p["pattern"] != "" {
		sp, err := a.findSpace(sc, p["space"])
		if err != nil {
			return nil, err
		}
		if p["remove"] == "true" {
			return core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewRemovePattern, Glob: p["pattern"]}, nil
		}
		if !slices.Contains(core.ReviewKinds, p["is"]) {
			return nil, fmt.Errorf("is must be one of %s", strings.Join(core.ReviewKinds, ", "))
		}
		if strings.TrimSpace(p["command"]) != "" && p["is"] != "generated" {
			return nil, errors.New("command goes with is: generated only: it is the command that made the files")
		}
		return core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewAddPattern, Glob: p["pattern"], Is: p["is"], Command: strings.TrimSpace(p["command"])}, nil
	}
	if !slices.Contains(core.ReviewRuleNames, p["rule"]) {
		return nil, fmt.Errorf("rule must be one of %s", strings.Join(core.ReviewRuleNames, ", "))
	}
	if p["effect"] != "" && !slices.Contains(core.ReviewEffects, p["effect"]) {
		return nil, fmt.Errorf("effect must be one of %s", strings.Join(core.ReviewEffects, ", "))
	}
	if p["space"] != "" {
		sp, err := a.findSpace(sc, p["space"])
		if err != nil {
			return nil, err
		}
		return core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewSetRule, Rule: p["rule"], Effect: p["effect"], Points: points}, nil
	}
	return core.SetReviewRule{Rule: p["rule"], Effect: p["effect"], Points: points}, nil
}

func spaceFileLayer(word string) (spacefile.Layer, error) {
	switch word {
	case "project":
		return spacefile.Project, nil
	case "mine":
		return spacefile.Mine, nil
	}
	return spacefile.Project, fmt.Errorf("file is project or mine, not %q", word)
}

func lineChanges(old, next string) (added, removed int) {
	count := func(text string) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
			m[l]++
		}
		return m
	}
	a, b := count(old), count(next)
	for l, n := range b {
		if d := n - a[l]; d > 0 {
			added += d
		}
	}
	for l, n := range a {
		if d := n - b[l]; d > 0 {
			removed += d
		}
	}
	if strings.TrimSpace(old) == "" {
		removed = 0
	}
	return added, removed
}

func spaceFileOut(fsys files.FS, sp core.Space) map[string]any {
	root := expandPath(fsys, sp.Path)
	read := func(l spacefile.Layer) string {
		b, _ := spacefile.ReadLayer(fsys, root, l)
		return string(b)
	}
	out := map[string]any{
		"space": sp.Name, "project_file": spacefile.Project.Rel(), "project": read(spacefile.Project),
		"mine_file": spacefile.Mine.Rel(), "mine": read(spacefile.Mine), "keys": spacefile.Keys,
	}
	if _, err := spacefile.Read(fsys, root); err != nil {
		out["problem"] = err.Error()
	}
	return out
}

func (a *App) spaceReviewOut(sp core.Space) any {
	cfg, err := a.SpaceConfig(sp.Path)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	out := map[string]any{"space": sp.Name, "review": cfg.Review, "rules": a.State.Settings.Review}
	if f := a.repoFileOut(sp); f != nil {
		out["space_yml"] = f
	}
	return out
}
