package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

type continueAsk struct {
	caller       core.ID
	branch, base string
	parent       core.ID
	existing     bool
	title        string
	pc           core.PendingContinue
	facts        string
}

type continueRun struct {
	caller        core.ID
	done          rowDone
	cardID, rowID core.ID
	ask           continueAsk
	title, name   string
	target        core.ID
	existing      bool
	known         bool
	head          string
	dirty         []string
	starting      bool
	pc            core.PendingContinue
	move          gitdiff.Move
	copied        bool
	pane          core.ID
	taking, ended bool
	opened        bool
	agent         string
}

func paneInFront(s *core.State, pane core.ID) bool {
	if s.Overview.Open {
		return false
	}
	tab, ok := s.ActiveTab()
	if !ok {
		return false
	}
	_, here := tab.Pane(pane)
	return here
}

func (a *App) continueDone(run *continueRun) rowDone {
	return func(r rowResult) {
		delete(a.rowStops, run.rowID)
		if run.done != nil {
			run.done(r)
		}
	}
}

func (a *App) executeContinue(sc toolScope, now time.Time, sp core.Space, it core.ApprovalItem, done rowDone) {
	card, ok := a.cardOfItem(it.ID)
	if !ok {
		done.onErr(errors.New("the card is gone"))
		return
	}
	ask := continueAsk{caller: sc.pane, branch: strings.TrimSpace(it.Param("branch")), base: it.Param("base"),
		parent: a.liveParent(sp, it.Params), existing: core.InWorktree(it), title: it.Param("title"),
		pc: core.PendingContinue{Goes: core.ContinueGoes(it), Files: core.ContinueFiles(it), Open: it.Param(core.ParamOpen) == "true",
			Part: it.Param("prompt"), Effort: it.Param("effort"), CardID: card.ID, RowID: it.ID}}
	if it.Param(core.ParamFacts) == "" && len(it.Facts) == 0 {
		a.beginContinue(now, sp, ask, done)
		return
	}
	id := sp.ID
	a.freshFacts(sp, it.Params, func(fresh map[string]string) {
		sp, ok := a.State.Space(id)
		if !ok {
			done.onErr(errors.New("the space is gone"))
			return
		}
		ask.facts = fresh[core.ParamFacts]
		a.beginContinue(a.now(), sp, ask, done)
	})
}

func (a *App) continueByHand(now time.Time, ev core.ContinueByHandRequested) {
	sp, own, _, ok := a.State.Pane(ev.PaneID)
	if !ok {
		return
	}
	parent := own.ID
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == own.ID {
		parent = ""
	}
	a.beginContinue(now, sp, continueAsk{caller: ev.PaneID, branch: ev.Branch, base: own.Branch, parent: parent,
		pc: core.PendingContinue{Files: slices.Clone(ev.Files), Open: ev.Open, Part: ev.Part, Images: ev.Images, Effort: ev.Effort}}, nil)
}

func (a *App) beginContinue(now time.Time, sp core.Space, ask continueAsk, done rowDone) {
	run := &continueRun{caller: ask.caller, done: done, cardID: ask.pc.CardID, rowID: ask.pc.RowID, ask: ask, title: ask.title, name: ask.branch,
		agent: a.callerAgentName(ask.caller)}
	if _, known := a.callerForks(ask.caller, func() {
		if sp, ok := a.State.Space(sp.ID); ok {
			a.beginContinue(a.now(), sp, ask, done)
		} else if done != nil {
			done.onErr(errors.New("the space is gone"))
		}
	}); !known {
		return
	}
	why := a.State.ContinueRefusedFor(ask.caller, ask.pc.CardID, ask.pc.RowID)
	if _, waits := a.continues[ask.caller]; why == "" && waits {
		why = "one already waits for this turn"
	}
	if why != "" {
		a.continueStopped(run, fmt.Errorf("%s: nothing was created and nothing moved", why))
		return
	}
	if a.continues == nil {
		a.continues = map[core.ID]*continueRun{}
	}
	a.continues[ask.caller] = run
	if ask.existing {
		a.continueInWorktree(now, run, sp, ask.branch, true)
		return
	}
	key := createKey(sp.ID, ask.branch)
	if a.conc.worktrees == nil {
		a.conc.worktrees = map[string]pendingWorktree{}
	}
	if _, busy := a.conc.worktrees[key]; busy {
		a.continueOver(run)
		a.continueStopped(run, fmt.Errorf("another change creates %s already", ask.branch))
		return
	}
	a.conc.worktrees[key] = pendingWorktree{
		done: func(err error) {
			if run.ended {
				return
			}
			a.continueOver(run)
			if run.done == nil {
				return
			}
			var cancelled creationCancelled
			if errors.As(err, &cancelled) {
				a.continueDone(run)(rowResult{Err: err, Cancelled: true})
				return
			}
			var se stepError
			if !errors.As(err, &se) {
				se = stepError{err: err}
			}
			se.output = cmp.Or(se.output, a.creationOutput(sp.ID, ask.branch))
			a.continueDone(run).onErr(se)
		},
		made: func(wt core.ID) {
			run.target = wt
			a.continueReadTarget(run)
		},
	}
	if err := a.Dispatch(now, core.NewWorktree{SpaceID: sp.ID, Branch: ask.branch, Base: ask.base, Parent: ask.parent, NoTab: true, Background: true, For: ask.caller}); err != nil {
		delete(a.conc.worktrees, key)
		a.continueOver(run)
		if done == nil {
			a.continueStopped(run, err)
			return
		}
		a.worktreeFailFacts(sp, ask.branch, err, done)
	}
}

func (a *App) callerForks(caller core.ID, then func()) (ok, known bool) {
	sp, _, p, found := a.State.Pane(caller)
	ag, isAgent := a.State.AgentForPane(caller)
	if !found || !isAgent || cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name)) != core.AgentClaude {
		return true, true
	}
	if a.effort.known {
		return !a.effort.noFork, true
	}
	a.background(func() {
		cfg, err := a.agentConfig(sp)
		a.post(func() {
			command := ""
			if _, _, p, ok := a.State.Pane(caller); ok {
				if cfg, err := a.paneConfigOf(cfg, err, p, true); err == nil {
					command = cmp.Or(p.AgentPick, cfg.Command)
				}
			}
			_, to, _, _ := a.State.ContinueEdge(caller)
			if _, known := a.claudeHelp(forkCheckCommand(command, to.On()), then); known {
				then()
			}
		})
	})
	return false, false
}

func forkLaunchWhy(space string, kind core.AgentKind, command string, to core.Sandbox) string {
	switch {
	case !agent.Forks(kind):
		return core.NoForkerWhy(kind)
	case agent.CanFork(kind, command, to.On() && to.Type != core.SandboxMac):
		return ""
	}
	return core.LaunchCantForkWhy(kind, space, command)
}

func forkCommand(cfg spaceconfig.Agent, p core.Pane, kind core.AgentKind, typeOf func(string) core.AgentKind) string {
	switch {
	case p.AgentPick != "":
		return p.AgentPick
	case typeOf(cfg.Command) != kind:
		return kind.Name()
	}
	return cfg.Command
}

func forkCheckCommand(command string, sandboxed bool) string {
	if sandboxed || !agent.IsBareClaude(command) {
		return "claude"
	}
	return command
}

func (a *App) continueStopped(run *continueRun, err error) {
	if run.done != nil {
		a.continueDone(run).onErr(err)
		return
	}
	body := sentenceCase(err.Error())
	if a.State.ContinueWordsBack(run.caller) != "" {
		body += " Your words are back in Continue in a New Worktree."
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Continue in " + run.name + " stopped", Body: body}})
}

func (a *App) creationOutput(space core.ID, branch string) string {
	for _, n := range a.State.Notices {
		if n.Kind == core.CreateKind && n.SpaceID == space && n.Branch == branch && n.Progress != nil {
			return strings.TrimSpace(n.Progress.Output)
		}
	}
	return ""
}

func (a *App) continueOver(run *continueRun) {
	run.ended = true
	if a.continues[run.caller] == run {
		delete(a.continues, run.caller)
	}
}

func (a *App) continueInWorktree(now time.Time, run *continueRun, sp core.Space, branch string, relist bool) {
	i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool { return w.Branch == branch })
	if i < 0 && relist {
		id, dir, tool := sp.ID, expandHome(a.Files, sp.Path), a.Worktrees
		a.background(func() {
			list, err := tool.List(dir)
			a.post(func() {
				sp, ok := a.State.Space(id)
				if !ok {
					a.continueOver(run)
					a.continueDone(run).onErr(errors.New("the space is gone"))
					return
				}
				if err == nil {
					a.reconcileWorktrees(a.now(), id, list, "")
					sp, _ = a.State.Space(id)
				}
				a.continueInWorktree(a.now(), run, sp, branch, false)
			})
		})
		return
	}
	if i < 0 {
		a.continueOver(run)
		a.continueDone(run).onErr(fmt.Errorf("the worktree of %s is gone since the card was staged: nothing started and nothing moved", branch))
		return
	}
	wt := sp.Worktrees[i]
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt.ID {
			a.continueOver(run)
			a.continueDone(run).onErr(fmt.Errorf("%s: nothing started and nothing moved", core.AgentWorksIn(branch, ag)))
			return
		}
	}
	run.target, run.existing = wt.ID, true
	a.continueReadTarget(run)
}

func (a *App) continueReadTarget(run *continueRun) {
	_, wt, ok := a.worktreeOf(run.target)
	if !ok {
		a.continueOver(run)
		a.continueStopped(run, errors.New("the worktree is gone: nothing started and nothing moved"))
		return
	}
	run.name = wt.DisplayName()
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx := context.Background()
		head, herr := gitdiff.Head(ctx, a.gitAt(dir))
		dirty, derr := a.dirtyPaths(ctx, dir)
		a.post(func() {
			if herr == nil && derr == nil {
				run.head, run.dirty, run.known = head, dirty, true
			}
			a.continueWait(a.now(), run)
		})
	})
}

func (a *App) continueWait(now time.Time, run *continueRun) {
	if run.ended {
		return
	}
	if run.done != nil {
		card, ok := a.State.Card(run.cardID)
		it, found := card.Item(run.rowID)
		if !ok || !found || it.Result != core.ResultRunning {
			a.continueOver(run)
			return
		}
	}
	_, wt, _ := a.worktreeOf(run.target)
	pc := run.ask.pc
	pc.WorktreeID, pc.Files = run.target, slices.Clone(pc.Files)
	if err := a.Dispatch(now, core.WaitToContinue{PaneID: run.caller, Continue: pc}); err != nil {
		a.continueOver(run)
		if pc.Fork {
			a.continueStopped(run, fmt.Errorf("%w: no fork started", err))
			return
		}
		a.continueStopped(run, fmt.Errorf("%w: nothing started and nothing moved; %s stays as it is", err, wt.DisplayName()))
		return
	}
	if !run.starting && run.done != nil {
		if a.rowStops == nil {
			a.rowStops = map[core.ID]context.CancelFunc{}
		}
		a.rowStops[run.rowID] = func() { _ = a.Dispatch(a.now(), core.CancelContinue{PaneID: run.caller}) }
		a.apply(now, core.SetRowProgress{CardID: run.cardID, ItemID: run.rowID, Progress: core.RowProgress{
			Doing: "Waits for " + a.callerAgentName(run.caller) + "'s turn to end", Started: now, Cancel: core.CancelRow{CardID: run.cardID, ItemID: run.rowID}}})
		a.wake(run.cardID)
	}
}

func (a *App) callerAgentName(pane core.ID) string {
	ag, _ := a.State.AgentForPane(pane)
	return cmp.Or(ag.Name, string(core.AgentClaude))
}

func (a *App) continueCancelled(ev core.ContinueCancelled) {
	run, ok := a.continues[ev.PaneID]
	if !ok || run.starting {
		return
	}
	a.continueOver(run)
	if ev.Continue.Fork {
		a.continueDone(run)(rowResult{Err: fmt.Errorf("cancelled by you while %s's turn went on: no fork started", run.agent), Cancelled: true})
		return
	}
	a.continueDone(run)(rowResult{Err: fmt.Errorf("cancelled by you while %s's turn went on: nothing moved and nothing started; %s stays as it is", run.agent, ev.Continue.Name), Cancelled: true})
	a.continueDidntRun(run.target, ev.Continue.Name, !run.existing, run.head, didntRun{why: "You cancelled it while " + run.agent + "'s turn went on.", done: true, row: run.rowID})
}

func (a *App) continuesLeft() {
	for pane, run := range a.continues {
		if _, _, _, ok := a.State.Pane(pane); ok || run.starting {
			continue
		}
		a.continueOver(run)
		if run.ask.pc.Fork {
			a.continueDone(run).onErr(errors.New("its tab was closed while it waited: no fork started"))
			continue
		}
		name := "the new worktree"
		if _, wt, ok := a.worktreeOf(run.target); ok {
			name = wt.DisplayName()
		}
		a.continueDone(run).onErr(fmt.Errorf("its tab was closed while it waited: nothing moved and nothing started; %s stays as it is", name))
		a.continueDidntRun(run.target, run.name, !run.existing, run.head, didntRun{why: run.agent + "'s tab was closed while it waited."})
	}
}

func (a *App) continueCutOff(ev core.ContinueDidntRun) {
	c := ev.Continue
	if c.Fork {
		a.forkCutOff(ev)
		return
	}
	if !c.Starting {
		a.continueDidntRun(c.WorktreeID, c.Name, true, "", didntRun{why: "bento quit while it waited for " + ev.Agent + "'s turn to end."})
		return
	}
	a.continueCutWhileStarting(ev)
}

func (a *App) forkCutOff(ev core.ContinueDidntRun) {
	c, name := ev.Continue, ev.Agent
	title := "The fork of " + name + " didn't run"
	body := "bento quit while it waited for " + name + "'s turn to end. Nothing started: fork it again from " + name + "'s menu."
	if c.Starting {
		body = "bento quit while it started, before its tab opened. Nothing started: fork it again from " + name + "'s menu."
		if tab, ok := a.State.TabOfPane(c.Pane); ok {
			title = "The fork of " + name + " was cut off by a quit"
			body = "“" + tab.Title + "” is back beside " + name + ", with the conversation up to the fork."
		}
	}
	now := a.now()
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: body}})
	if c.ByHand() {
		return
	}
	if card, ok := a.State.Card(c.CardID); ok {
		if ag, ok := a.State.AgentForPane(card.Caller); ok {
			a.apply(now, core.QueuePrompt{AgentID: ag.ID, At: now, Text: "bento: " + title + ". " + body})
		}
	}
}

func (a *App) continueCutWhileStarting(ev core.ContinueDidntRun) {
	c := ev.Continue
	from, src, dst := "its worktree", "", ""
	if _, own, _, ok := a.State.Pane(ev.PaneID); ok {
		from, src = own.DisplayName(), expandHome(a.Files, own.Path)
	}
	if _, wt, ok := a.worktreeOf(c.WorktreeID); ok {
		dst = expandHome(a.Files, wt.Path)
	}
	files := slices.Clone(c.Files)
	a.background(func() {
		ctx := context.Background()
		var both []string
		if src != "" && dst != "" && len(files) > 0 {
			here, herr := a.dirtyPaths(ctx, src)
			there, terr := a.dirtyPaths(ctx, dst)
			if herr == nil && terr == nil {
				for _, f := range files {
					if slices.Contains(here, f) && slices.Contains(there, f) {
						both = append(both, f)
					}
				}
			}
		}
		a.post(func() { a.sayCutWhileStarting(ev, from, both) })
	})
}

func (a *App) sayCutWhileStarting(ev core.ContinueDidntRun, from string, both []string) {
	now := a.now()
	c, agent, wt := ev.Continue, ev.Agent, ev.Continue.Name
	fork, forkBack := a.State.AgentForPane(c.Pane)
	tabs := agent + " is back in " + from + "; no tab had opened in " + wt + "."
	yours := "You are back in " + from + "; no tab had opened in " + wt + "."
	switch {
	case forkBack && c.Goes:
		tabs = agent + " is back in " + from + ", and so is the tab in " + wt + " that goes on with its conversation: two of them on one conversation now."
		yours = "You are back in " + from + ", and so is the tab in " + wt + " that goes on with this conversation: two of you on it now."
	case forkBack:
		tabs = agent + " in " + from + " and its copy in " + wt + " are both back."
		yours = "You are back in " + from + ", and so is your copy in " + wt + "."
	}
	files := "No file is in both worktrees."
	switch len(both) {
	case 0:
	case 1:
		files = both[0] + " is in both worktrees."
	default:
		files = strings.Join(both, ", ") + " are in both worktrees."
	}
	const untouched = "Nothing was closed or taken back."
	n := core.Notice{Title: "The start in " + wt + " was cut off by a quit", Body: tabs + " " + files + " " + untouched}
	if _, target, ok := a.worktreeOf(c.WorktreeID); ok {
		n.Open, n.OpenLabel = core.OpenWorktree{ID: target.ID}, "Show Worktree"
	}
	a.apply(now, core.AddNotice{Notice: n})
	if ag, ok := a.State.AgentForPane(ev.PaneID); ok && !c.ByHand() {
		a.apply(now, core.QueuePrompt{AgentID: ag.ID, At: now,
			Text: "bento: bento quit while this conversation went on in " + wt + ", and its start was cut off. " + yours + " " + files + " " + untouched + " Look at " + wt + " and at those files before you go on."})
	}
	if forkBack {
		a.apply(now, core.QueuePrompt{AgentID: fork.ID, At: now,
			Text: "bento: bento quit while this start ran: " + agent + " in " + from + " is back too, with this conversation up to the fork. " + files + " " + untouched})
	}
}

type didntRun struct {
	why  string
	done bool
	row  core.ID
}

func (a *App) continueDidntRun(wtID core.ID, name string, made bool, head string, w didntRun) {
	title, _ := core.DidntRunWords(name, w.why, false)
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		a.apply(a.now(), core.AddNotice{Notice: w.notice(title, w.why+" Nothing moved.")})
		return
	}
	if !made {
		a.apply(a.now(), core.AddNotice{Notice: w.shown(sp, wt, false)})
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx := context.Background()
		at, herr := gitdiff.Head(ctx, a.gitAt(dir))
		dirty, derr := a.dirtyPaths(ctx, dir)
		empty := herr == nil && derr == nil && len(dirty) == 0 && (head == "" || at == head)
		a.post(func() {
			sp, wt, ok := a.worktreeOf(wtID)
			if !ok {
				a.apply(a.now(), core.AddNotice{Notice: w.notice(title, w.why+" Nothing moved.")})
				return
			}
			a.apply(a.now(), core.AddNotice{Notice: w.shown(sp, wt, empty)})
		})
	})
}

func (w didntRun) notice(title, body string) core.Notice {
	n := core.Notice{Title: title, Body: body, Row: w.row}
	if w.done {
		n.Info, n.Until = true, time.Now().Add(DoneNoticeFor)
	}
	return n
}

func (w didntRun) shown(sp core.Space, wt core.Worktree, empty bool) core.Notice {
	name := wt.DisplayName()
	n := w.notice(core.DidntRunWords(name, w.why, empty))
	n.Open, n.OpenLabel = core.OpenWorktree{ID: wt.ID}, "Show Worktree"
	if empty {
		n.Actions = []core.NoticeAction{{Label: "Remove " + name, Cmd: core.AskRemoveWorktree{SpaceID: sp.ID, Branch: wt.Branch}, Plain: true}}
	}
	return n
}

type continueSide struct {
	src, dst, from, to, branch string
	pane                       core.Pane
	cfg                        spaceconfig.Agent
	files                      []string
	existing, known            bool
	head                       string
	dirty                      []string
	carry                      *carryPlan
	kind                       core.AgentKind
	toSandbox                  core.Sandbox
	asked                      string
	fork                       bool
}

func (a *App) runContinue(now time.Time, ev core.ContinueRequested) {
	run, ok := a.continues[ev.PaneID]
	if !ok {
		run = &continueRun{caller: ev.PaneID, target: ev.Continue.WorktreeID, agent: a.callerAgentName(ev.PaneID)}
		if a.continues == nil {
			a.continues = map[core.ID]*continueRun{}
		}
		a.continues[ev.PaneID] = run
	}
	run.starting, run.pc = true, ev.Continue
	delete(a.rowStops, run.rowID)
	sp, _, _, ok := a.State.Pane(run.caller)
	if !ok {
		a.continueFailed(run, errors.New("its tab is gone"))
		return
	}
	a.background(func() {
		cfg, err := a.agentConfig(sp)
		a.post(func() {
			if run.ended {
				return
			}
			side, err := a.continueSideOf(run, cfg, err)
			if err != nil {
				a.continueFailed(run, err)
				return
			}
			a.continueIfForks(run, side)
		})
	})
}

func (a *App) continueIfForks(run *continueRun, side continueSide) {
	ok, known := a.claudeForks(side, func() { a.continueIfForks(run, side) })
	switch {
	case !known:
		return
	case !ok:
		a.continueFailed(run, fmt.Errorf("%s; update Claude Code", core.NoForkWhy(a.effort.version)))
		return
	}
	a.continueGoOn(run, side)
}

func (a *App) continueGoOn(run *continueRun, side continueSide) {
	if run.ended {
		return
	}
	doing := "Starting " + a.callerAgentName(run.caller) + " in " + side.to + "…"
	switch n := len(side.files); {
	case side.fork:
		doing = "Starting a fork of " + a.callerAgentName(run.caller) + "…"
	case n > 0:
		doing = "Moving " + plural(n, "file", "files") + ", starting " + a.callerAgentName(run.caller) + " in " + side.to + "…"
	}
	if run.done != nil {
		a.apply(a.now(), core.SetRowProgress{CardID: run.cardID, ItemID: run.rowID, Progress: core.RowProgress{Doing: doing, Started: a.now()}})
	}
	a.background(func() {
		prep, err := a.prepareContinue(side)
		a.post(func() { a.continuePrepared(run, side, prep, err) })
	})
}

func (a *App) continueSideOf(run *continueRun, spaceCfg spaceconfig.Agent, cfgErr error) (continueSide, error) {
	sp, own, p, ok := a.State.Pane(run.caller)
	if _, found := a.State.AgentForPane(run.caller); !ok || !found {
		return continueSide{}, errors.New("its tab is gone")
	}
	tsp, target, ok := a.worktreeOf(run.pc.WorktreeID)
	switch {
	case !ok:
		return continueSide{}, fmt.Errorf("%s is gone", run.pc.Name)
	case tsp.ID != sp.ID:
		return continueSide{}, fmt.Errorf("%s is in another space now", target.DisplayName())
	case target.Removing:
		return continueSide{}, fmt.Errorf("%s is being removed", target.DisplayName())
	case run.pc.Fork && target.ID != own.ID:
		return continueSide{}, fmt.Errorf("a fork stays in %s, the agent's worktree", own.DisplayName())
	}
	for _, o := range a.State.Agents {
		if o.WorktreeID == target.ID && !run.pc.Fork {
			return continueSide{}, fmt.Errorf("someone started an agent in %s meanwhile (%s)", target.DisplayName(), cmp.Or(o.Name, string(core.AgentClaude)))
		}
	}
	if !core.PlainSessionID(run.pc.Session) {
		return continueSide{}, errors.New("its session id isn't a plain id, so bento makes no file name or argument of it")
	}
	apart := a.State.ContinueApart(run.caller)
	if run.pc.Fork {
		apart = a.State.ForkApart(run.caller)
	}
	if apart != "" {
		return continueSide{}, errors.New(apart)
	}
	from, to, kind, crosses := a.State.ContinueEdge(run.caller)
	cfg, err := a.paneConfigOf(spaceCfg, cfgErr, p, true)
	if err != nil {
		return continueSide{}, err
	}
	command := cfg.Command
	if p.AgentPick != "" {
		command = p.AgentPick
	}
	if why := forkLaunchWhy(sp.Name, kind, command, to); why != "" {
		return continueSide{}, errors.New(why)
	}
	side := continueSide{src: expandHome(a.Files, own.Path), dst: expandHome(a.Files, target.Path), from: own.DisplayName(), to: target.DisplayName(), branch: own.Branch,
		pane: p, cfg: cfg, files: slices.Clone(run.pc.Files), existing: run.existing, known: run.known, head: run.head, dirty: slices.Clone(run.dirty),
		kind: kind, toSandbox: to, asked: "when you approved", fork: run.pc.Fork}
	if run.pc.ByHand() {
		side.asked = "when you started it"
	}
	if crosses {
		plan, carried, err := a.forkCarry(sp, run.pc.Session, kind, from, to)
		if err != nil {
			return continueSide{}, err
		}
		if carried {
			plan.pane, plan.worktree, plan.cfg = p, own.Path, cfg
			side.carry = &plan
		}
	}
	return side, nil
}

type continuePrep struct {
	at              string
	moved           bool
	move            gitdiff.Move
	copied          bool
	brought, stayed []string
	forkDir         string
}

func (a *App) prepareContinue(s continueSide) (continuePrep, error) {
	if s.fork {
		return a.prepareFork(s)
	}
	ctx := context.Background()
	var out continuePrep
	srcRepo, dstRepo := a.gitAt(s.src), a.gitAt(s.dst)
	head, err := gitdiff.Head(ctx, srcRepo)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's last commit: %w", s.from, err)
	}
	out.at = shortOid(head)
	there, err := gitdiff.Head(ctx, dstRepo)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's last commit: %w", s.to, err)
	}
	dirty, err := a.dirtyPaths(ctx, s.dst)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's uncommitted files: %w", s.to, err)
	}
	switch {
	case s.known && there != s.head:
		return out, fmt.Errorf("someone changed %s before the start: its branch has a commit it didn't have %s", s.to, s.asked)
	case s.existing && s.known && !slices.Equal(dirty, s.dirty):
		return out, fmt.Errorf("someone changed %s before the start: its uncommitted files changed since %s", s.to, strings.TrimPrefix(s.asked, "when "))
	case !s.existing && len(dirty) > 0:
		return out, fmt.Errorf("someone changed %s before the start: it has uncommitted files of its own (%s)", s.to, strings.Join(dirty, ", "))
	}
	if !s.existing && there != head {
		if err := gitdiff.StartFrom(ctx, dstRepo, srcRepo); err != nil {
			return out, fmt.Errorf("git couldn't move %s up to %s's last commit: %w", s.to, s.from, err)
		}
		out.moved = true
	}
	_, forkDir, err := startDir(a.Files, s.src, s.pane, s.cfg, true)
	if err != nil {
		return out, err
	}
	out.forkDir = forkDir
	if s.carry != nil {
		pl := *s.carry
		if err := pl.run(a.Files); err != nil {
			return out, fmt.Errorf("its conversation couldn't be copied to where the new agent reads it: %w", err)
		}
	}
	changed, err := a.dirtyPaths(ctx, s.src)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's uncommitted files: %w", s.from, err)
	}
	files := slices.DeleteFunc(slices.Clone(s.files), func(f string) bool { return !slices.Contains(changed, f) })
	out.stayed = slices.DeleteFunc(changed, func(f string) bool { return slices.Contains(files, f) })
	if len(files) == 0 {
		return out, nil
	}
	if s.existing {
		if err := moveClash(s.to, files, dirty); err != nil {
			return out, err
		}
	}
	m, err := gitdiff.CopyChanges(a.Files, ctx, a.realAt(s.src), a.realAt(s.dst), s.src, s.dst, files, false)
	if err != nil {
		return out, fmt.Errorf("its files couldn't be copied to %s: %w", s.to, err)
	}
	out.move, out.copied, out.brought = m, true, files
	return out, nil
}

func (a *App) prepareFork(s continueSide) (continuePrep, error) {
	var out continuePrep
	_, forkDir, err := startDir(a.Files, s.src, s.pane, s.cfg, true)
	if err != nil {
		return out, err
	}
	out.forkDir = forkDir
	if s.carry != nil {
		pl := *s.carry
		if err := pl.run(a.Files); err != nil {
			return out, fmt.Errorf("its conversation couldn't be copied to where the fork reads it: %w", err)
		}
	}
	return out, nil
}

func shortOid(id string) string {
	if len(id) > 7 {
		return id[:7]
	}
	return id
}

func (a *App) continuePrepared(run *continueRun, side continueSide, prep continuePrep, err error) {
	now := a.now()
	run.move, run.copied = prep.move, prep.copied
	a.refreshChanges(run.pc.WorktreeID)
	if err != nil {
		a.continueFailed(run, err)
		return
	}
	if run.ended {
		a.takeCopyBack(run)
		return
	}
	_, target, ok := a.worktreeOf(run.pc.WorktreeID)
	if !ok {
		a.continueFailed(run, fmt.Errorf("%s is gone", run.pc.Name))
		return
	}
	if run.pc.Fork {
		a.openFork(now, run, prep.forkDir)
		return
	}
	words := core.ContinueWords{Agent: a.callerAgentName(run.caller), Goes: run.pc.Goes, Part: run.pc.Part,
		Worktree: target.DisplayName(), Folder: target.Path, Branch: target.Branch, Existing: side.existing,
		From: side.from, FromFolder: side.src, FromBranch: side.branch, At: prep.at, Brought: prep.brought, Stayed: prep.stayed, Facts: run.ask.facts}
	if card, ok := a.State.Card(run.cardID); ok && !run.pc.Goes {
		words.GoesTo = core.ContinueGoesTo(card, run.rowID)
	}
	msg := core.ContinueMessage(words)
	front := paneInFront(a.State, run.caller)
	if err := a.Dispatch(now, core.OpenContinue{PaneID: run.caller, Dir: prep.forkDir, Message: msg, Images: run.pc.Images, Title: run.title}); err != nil {
		a.continueFailed(run, err)
		return
	}
	_, _, p, _ := a.State.Pane(run.caller)
	if p.ContinueNext != nil {
		run.pane = p.ContinueNext.Pane
	}
	if !run.pc.Open || !front || run.pane == "" {
		return
	}
	if ag, ok := a.State.AgentForPane(run.pane); ok && a.Dispatch(now, core.FocusAgent{ID: ag.ID}) == nil {
		run.opened = true
	}
}

func (a *App) openFork(now time.Time, run *continueRun, dir string) {
	front := paneInFront(a.State, run.caller)
	if err := a.Dispatch(now, core.OpenContinue{PaneID: run.caller, Dir: dir}); err != nil {
		a.continueFailed(run, err)
		return
	}
	if _, _, p, _ := a.State.Pane(run.caller); p.ContinueNext != nil {
		run.pane = p.ContinueNext.Pane
	}
	if !run.pc.Open || !front || run.pane == "" {
		return
	}
	if ag, ok := a.State.AgentForPane(run.pane); ok && a.Dispatch(now, core.FocusAgent{ID: ag.ID}) == nil {
		run.opened = true
	}
}

func (a *App) tickContinues(now time.Time) {
	for _, run := range a.continues {
		if run.pane == "" || run.taking || run.ended {
			continue
		}
		name := a.callerAgentName(run.caller)
		_, _, p, ok := a.State.Pane(run.pane)
		switch {
		case !ok:
			a.continueFailed(run, fmt.Errorf("its tab in %s closed before it ran", run.pc.Name))
			continue
		case p.StartError != "":
			a.continueFailed(run, errors.New(p.StartError))
			continue
		case p.Sandbox.Phase == core.PhaseBlocked:
			a.continueFailed(run, errors.New(cmp.Or(p.Sandbox.Problem, "its sandbox didn't start")))
			continue
		}
		s, ok := a.sessions[run.pane]
		if !ok || !s.live() {
			continue
		}
		if code, exited := s.exitCode(); exited {
			line := s.lastLine()
			why := fmt.Sprintf("%s ended at once (exit %d)", name, code)
			if line != "" {
				why += ": " + line
			}
			a.continueFailed(run, errors.New(why))
			continue
		}
		if now.Sub(s.started) >= a.continueGrace() {
			a.continueRuns(run)
		}
	}
}

func (a *App) continueGrace() time.Duration {
	if a.ContinueGrace > 0 {
		return a.ContinueGrace
	}
	return ResumeGrace
}

func (a *App) continueWake() (time.Time, bool) {
	var t time.Time
	ok := false
	for _, run := range a.continues {
		if run.pane == "" || run.taking || run.ended {
			continue
		}
		if s, found := a.sessions[run.pane]; found {
			if w := s.started.Add(a.continueGrace()); !ok || w.Before(t) {
				t, ok = w, true
			}
		}
	}
	return t, ok
}

func (a *App) continueRuns(run *continueRun) {
	run.taking = true
	m, copied := run.move, run.copied
	a.background(func() {
		var kept []string
		var err error
		if copied {
			kept, err = m.TakeOut(context.Background())
		}
		a.post(func() { a.continueWent(run, kept, err) })
	})
}

func (a *App) continueWent(run *continueRun, kept []string, err error) {
	if run.pc.Fork {
		a.forkWent(run)
		return
	}
	now := a.now()
	a.continueOver(run)
	a.refreshChanges(run.pc.WorktreeID)
	var moved []string
	if run.copied {
		moved = slices.DeleteFunc(slices.Clone(run.move.Paths), func(p string) bool { return slices.Contains(kept, p) })
	}
	if _, own, _, ok := a.State.Pane(run.caller); ok {
		a.refreshChanges(own.ID)
		if run.copied {
			a.apply(now, core.FinishMove{From: own.ID, To: run.pc.WorktreeID, Paths: moved})
		}
	}
	went := core.ContinueWentWords(a.callerAgentName(run.caller), run.pc.Name, run.pc.Goes)
	tail := ""
	switch {
	case err != nil:
		tail = " · its files are in both worktrees: taking them out of yours failed (" + err.Error() + ")"
	case len(kept) > 0:
		tail = " · " + strings.Join(kept, ", ") + " changed meanwhile and stays in both worktrees"
	}
	out := map[string]string{"worktree": string(run.pc.WorktreeID), "branch": run.pc.Name}
	var open core.Command
	if ag, ok := a.State.AgentForPane(run.pane); ok {
		out["agent"] = string(ag.ID)
		open = core.FocusAgent{ID: ag.ID}
	}
	front := paneInFront(a.State, run.caller)
	if run.pc.Goes {
		_ = a.Dispatch(now, core.AgentWentOn{PaneID: run.caller})
	} else {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if !run.opened || front {
		files := 0
		if run.copied {
			files = len(run.move.Paths)
		}
		n := core.Notice{Title: went, Body: core.ContinueWithWords(files, run.pc.Goes) + tail, Info: true, Until: now.Add(DoneNoticeFor), Row: run.rowID}
		if open != nil {
			n.Open, n.OpenLabel = open, "Open Its Tab"
		}
		a.apply(now, core.AddNotice{Notice: n})
	}
	if run.done != nil {
		a.continueDone(run)(rowResult{Note: went + core.ContinueBroughtWords(moved) + tail, Out: out})
	}
}

func (a *App) forkWent(run *continueRun) {
	now := a.now()
	a.continueOver(run)
	a.apply(now, core.ContinueEnded{PaneID: run.caller})
	title := "its fork"
	if tab, ok := a.State.TabOfPane(run.pane); ok {
		title = tab.Title
	}
	went := core.ForkWentWords(run.agent, title)
	out := map[string]string{"worktree": string(run.pc.WorktreeID)}
	var open core.Command
	if ag, ok := a.State.AgentForPane(run.pane); ok {
		out["agent"], out["tab"] = string(ag.ID), string(ag.TabID)
		open = core.FocusAgent{ID: ag.ID}
	}
	if !run.opened {
		n := core.Notice{Title: went, Body: "A copy of " + run.agent + "'s conversation, right after its tab in " + run.pc.Name + ".", Info: true, Until: now.Add(DoneNoticeFor), Row: run.rowID}
		if open != nil {
			n.Open, n.OpenLabel = open, "Open Its Tab"
		}
		a.apply(now, core.AddNotice{Notice: n})
	}
	if run.done != nil {
		a.continueDone(run)(rowResult{Note: went + " in " + run.pc.Name, Out: out})
	}
}

func (a *App) continueFailed(run *continueRun, err error) {
	now := a.now()
	if run.ended {
		return
	}
	a.continueOver(run)
	if run.pane != "" {
		back := run.opened && paneInFront(a.State, run.pane)
		if t, ok := a.State.TabOfPane(run.pane); ok {
			a.apply(now, core.CloseTab{ID: t.ID, Now: true, KeepWorktree: true})
		}
		a.apply(now, core.ForgetFork{PaneID: run.pane})
		if ag, ok := a.State.AgentForPane(run.caller); ok && back {
			_ = a.Dispatch(now, core.FocusAgent{ID: ag.ID})
		}
	}
	a.takeCopyBack(run)
	name := a.callerAgentName(run.caller)
	if run.pc.Fork {
		a.forkFailed(run, name, err)
		return
	}
	who := name + " didn't go on in " + run.pc.Name
	if !run.pc.Goes {
		who = "A copy of " + name + " didn't start in " + run.pc.Name
	}
	stays := "you stay here"
	if run.done == nil {
		stays = name + " stays here"
	}
	why := fmt.Errorf("%s: %s. Nothing moved: the uncommitted files are where they were, %s stays as it is, and %s", who, strings.TrimSuffix(err.Error(), "."), run.pc.Name, stays)
	if run.starting {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if run.done != nil {
		a.continueDone(run).onErr(why)
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Continue in " + run.pc.Name + " stopped", Body: sentenceCase(why.Error()) + "."}})
}

func (a *App) forkFailed(run *continueRun, name string, err error) {
	now := a.now()
	why := fmt.Errorf("the fork of %s didn't start: %s. %s stays as it is", name, strings.TrimSuffix(err.Error(), "."), name)
	if run.starting {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if run.done != nil {
		a.continueDone(run).onErr(why)
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Fork Conversation stopped", Body: sentenceCase(why.Error()) + "."}})
}

func (a *App) takeCopyBack(run *continueRun) {
	if !run.copied {
		return
	}
	run.copied = false
	m, dst := run.move, run.pc.WorktreeID
	a.background(func() {
		kept, err := m.Discard(context.Background())
		a.post(func() {
			a.refreshChanges(dst)
			switch {
			case err != nil:
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Some files are in both worktrees",
					Body: "Taking the copy back out of " + run.pc.Name + " failed: " + lastGitLine(err.Error()) + ". Nothing is lost: " + strings.Join(m.Paths, ", ") + " are in both."}})
			case len(kept) > 0:
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Some files are in both worktrees",
					Body: strings.Join(kept, ", ") + " changed in " + run.pc.Name + " before its start stopped, so taking the copy back would lose that version. Nothing is lost: they are in both."}})
			}
		})
	})
}

func (a *App) forkCarry(sp core.Space, id string, kind core.AgentKind, from, to core.Sandbox) (carryPlan, bool, error) {
	src, err := a.conversationFolder(sp, from, kind)
	if err != nil {
		return carryPlan{}, false, err
	}
	dst, err := a.conversationFolder(sp, to, kind)
	if err != nil {
		return carryPlan{}, false, err
	}
	if filepath.Clean(src) == filepath.Clean(dst) {
		return carryPlan{}, false, nil
	}
	mac := src
	if kind != core.AgentCodex {
		if mac, err = a.macClaudeHome(); err != nil {
			return carryPlan{}, false, err
		}
	} else {
		mac = a.terminalCodexHome()
	}
	return carryPlan{kind: kind, from: src, to: dst, mac: mac, id: id, saved: true}, true, nil
}

func (a *App) conversationFolder(sp core.Space, sb core.Sandbox, kind core.AgentKind) (string, error) {
	place := sb.Conversations(kind)
	switch {
	case place == core.ConversationsApart:
		return "", fmt.Errorf("%s's sandbox keeps its conversations in a volume bento can't read", sp.Name)
	case kind == core.AgentCodex && !sb.On():
		if h := a.terminalCodexHome(); h != "" {
			return h, nil
		}
		return "", errors.New("there is no Codex home on this Mac")
	case kind == core.AgentCodex:
		return a.codexStateOf(sp.ID, sb.Home), nil
	case place == core.ConversationsShared:
		return a.macClaudeHome()
	}
	_, box, err := a.conversationFolders(sp, core.ConversationCarry{Kind: kind, Sandbox: sb})
	return box, err
}

func (a *App) continueAnswer(card core.ApprovalCard) (string, bool) {
	if !continueWaits(a.State, card) {
		return "", false
	}
	return a.continueWords(card), true
}

func continueWaits(s *core.State, card core.ApprovalCard) bool {
	_, ok := s.ContinueWaitsOn(card)
	return ok
}

func (a *App) continueWords(card core.ApprovalCard) string {
	pc, _ := a.State.ContinueWaitsOn(card)
	a.apply(a.now(), core.CallerAway{CardID: card.ID})
	if pc.Fork {
		return "approved: a fork of you opens in a new tab right after yours once this turn of yours ends. End your turn now, with no other tool call: nothing starts until it ends, and nothing waits on the user. Then a copy of you starts there, a fork of this whole conversation as the turn leaves it, and you stay here with the user. How its start went comes to you as a message."
	}
	with := ""
	if len(pc.Files) > 0 {
		with = ", with " + strings.Join(pc.Files, ", ") + " moved there from your worktree"
	}
	then := "Then you go on there" + with + ", a fork of this whole conversation as the turn leaves it, and this tab closes once the new one runs. If its start fails, this tab stays and why comes to you as a message."
	if !pc.Goes {
		then = "Then a copy of you starts there" + with + ", a fork of this whole conversation as the turn leaves it, and you stay here with the user. How its start went comes to you as a message."
	}
	return "approved: " + pc.Name + " is ready, and your conversation goes on there once this turn of yours ends. End your turn now, with no other tool call: nothing starts until it ends, and nothing waits on the user. " + then
}

func (a *App) claudeForks(side continueSide, then func()) (ok, known bool) {
	if side.kind != core.AgentClaude {
		return true, true
	}
	return a.claudeHelp(forkCheckCommand(cmp.Or(side.pane.AgentPick, side.cfg.Command), side.toSandbox.On()), then)
}
