package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/git"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

type continueAsk struct {
	caller       core.ID
	branch, base string
	parent       core.ID
	existing     bool
	listed       bool
	remEnv       core.ID
	after        func(error)
	title        string
	pc           core.PendingContinue
	facts        string
	prior        string
	madeBranch   bool
	along        []core.ID
	alongAfter   func(error)
}

type continueRun struct {
	caller              core.ID
	route               *remEnvRoute
	began               time.Time
	actor               analytics.Actor
	after               func(error)
	done                rowDone
	cardID, rowID       core.ID
	ask                 continueAsk
	title, name         string
	stopActions         []core.NoticeAction
	target              core.ID
	existing            bool
	ctx                 context.Context
	stop                context.CancelFunc
	cancelled           bool
	adopted             bool
	unrecorded          bool
	known               bool
	head                string
	dirty               []string
	starting            bool
	pc                  core.PendingContinue
	move                gitdiff.Move
	copied              bool
	cut                 bool
	rolled              bool
	pane                core.ID
	taking, ended       bool
	opened              bool
	took                bool
	result              core.MoveResult
	ahead               chan struct{}
	aheadStop           context.CancelFunc
	pass                *aheadPass
	aheadOwn            *aheadOwnRun
	runsSaid            bool
	left                []string
	leftErr             error
	leftSaid            bool
	differ              []string
	keys                []string
	agent               string
	endNotice           core.Notice
	replaced            git.Ref
	keptTip             git.Ref
	srcHead             string
	waitsAlong          *core.ContinueRequested
	alongGo             bool
	joinTook            joinTook
	stoppedAt           time.Time
	stopTimed           bool
	startStep           string
	startWait, startWho string
	grantSaid           bool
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
	remEnv, err := a.placeOf(it.Param("place"))
	if err != nil {
		done.onErr(err)
		return
	}
	if _, own, _, ok := a.State.Pane(sc.pane); ok && (remEnv != "" || own.RemEnv != "") {
		if ask.existing {
			done.onErr(errors.New("in a remote environment your conversation goes on in a new worktree only, not one there already"))
			return
		}
		ask.remEnv, ask.parent = remEnv, ""
	}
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
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == own.ID || ev.RemEnv != "" || own.RemEnv != "" {
		parent = ""
	}
	a.beginContinue(now, sp, continueAsk{caller: ev.PaneID, branch: ev.Branch, base: own.Branch, parent: parent, remEnv: ev.RemEnv,
		pc: core.PendingContinue{Goes: ev.Move, Files: slices.Clone(ev.Files), Open: ev.Open, Part: ev.Part, Images: ev.Images, Effort: ev.Effort}}, nil)
}

func (a *App) beginContinue(now time.Time, sp core.Space, ask continueAsk, done rowDone) {
	if ask.pc.Moves && ask.pc.ID == "" {
		ask.pc.ID = core.ID("mv-" + randomRunID())
	}
	run := &continueRun{caller: ask.caller, done: done, cardID: ask.pc.CardID, rowID: ask.pc.RowID, ask: ask, title: ask.title, name: ask.branch, after: ask.after,
		agent: a.callerAgentName(ask.caller)}
	run.route, run.began, run.actor = a.routeOf(ask.caller, ask.remEnv), now, cmp.Or(a.actor, analytics.Bento)
	if _, known := a.callerForks(ask.caller, func() {
		if sp, ok := a.State.Space(sp.ID); ok {
			a.beginContinue(a.now(), sp, ask, done)
		} else if done != nil {
			done.onErr(errors.New("the space is gone"))
		}
	}); !known {
		return
	}
	if ask.pc.Moves && !ask.existing && !ask.listed {
		ask.listed = true
		if repo, form := a.moveRepoAt(sp, ask.remEnv, ask.branch); repo != "" {
			space := sp.ID
			a.background(func() {
				at := a.branchFolderAt(repo, ask.branch, form)
				a.post(func() {
					sp, ok := a.State.Space(space)
					if !ok {
						if done != nil {
							done.onErr(errors.New("the space is gone"))
						}
						return
					}
					a.takeInBranchFolder(space, ask.branch, at)
					a.beginContinue(a.now(), sp, ask, done)
				})
			})
			return
		}
	}
	why := a.State.ContinueRefusedFor(ask.caller, ask.pc.CardID, ask.pc.RowID, now)
	if ask.pc.Moves {
		why = a.State.MoveWaitRefused(ask.caller, ask.pc.CardID, ask.pc.RowID, now)
		if m, closed := a.State.AgentMoveOf(ask.caller); closed && m.ID == ask.pc.ID {
			why = ""
		}
	}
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
	if ask.pc.Moves {
		if wt, open, busy, holds := a.State.MoveThere(sp.ID, ask.remEnv, ask.branch); open {
			if busy != "" || holds != "" {
				a.continueOver(run)
				a.continueStopped(run, errors.New(a.State.MoveThereRefused(sp.ID, ask.remEnv, ask.branch)+": nothing moved"))
				return
			}
			run.target, run.existing, run.adopted, run.unrecorded = wt.ID, wt.MadeFor == nil || wt.MadeFor.Move != ask.pc.ID, true, wt.MadeFor == nil
			a.markMadeFor(run, wt.ID, "")
			a.continueReadTarget(run)
			return
		}
	}
	key := createKey(sp.ID, ask.branch)
	if _, busy := a.conc.worktrees[key]; busy {
		a.continueOver(run)
		a.continueStopped(run, fmt.Errorf("another change creates %s already", ask.branch))
		return
	}
	a.pendTask(key, pendingWorktree{
		done: func(err error) {
			if run.ended {
				return
			}
			if run.done == nil && a.moveBegunBy(run) {
				a.continueOver(run)
				if errors.As(err, new(creationCancelled)) || err == nil {
					a.moveNowOver(a.now(), append([]core.ID{run.caller}, run.ask.along...), run.ask.remEnv, nil, "")
					_ = a.Dispatch(a.now(), core.EndMoveBegun{PaneID: run.caller})
					return
				}
				sentence, line, _ := failedWords(err)
				a.apply(a.now(), core.ContinueStopped{PaneID: run.caller, Why: sentenceCase(strings.TrimSuffix(saidAfter(errors.New(sentence), line).Error(), "."))})
				run.stopActions = a.leftByCreation(run, err)
				a.continueStopped(run, err)
				return
			}
			a.continueOver(run)
			if run.ask.pc.Moves && err != nil {
				why := fmt.Errorf("the worktree there couldn't be made: %w", err)
				if errors.As(err, new(creationCancelled)) {
					why = nil
				}
				a.moveNowOver(a.now(), append([]core.ID{run.caller}, run.ask.along...), run.ask.remEnv, why, "")
			}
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
		made: func(wt core.ID, madeBranch bool) {
			run.target, run.ask.madeBranch = wt, madeBranch
			a.markMadeFor(run, wt, "")
			a.continueReadTarget(run)
		},
	})
	nw := core.NewWorktree{SpaceID: sp.ID, Branch: ask.branch, Base: ask.base, Parent: ask.parent, NoTab: true, Background: true, For: ask.caller, Moves: ask.pc.Moves}
	if _, own, _, ok := a.State.MovePane(ask.caller); ask.remEnv != "" || ok && own.RemEnv != "" {
		nw.RemEnv, nw.Base, nw.Parent = ask.remEnv, "", ""
		nw.StartFrom, nw.FromDefault = startFromIn(a.State, own.ID, ask.remEnv)
	}
	if err := a.Dispatch(now, nw); err != nil {
		delete(a.conc.worktrees, key)
		a.continueOver(run)
		if done == nil {
			a.continueStopped(run, err)
			return
		}
		a.worktreeFailFacts(sp, ask.branch, err, done)
	}
}

func startFromIn(st *core.State, from core.ID, to core.ID) (core.ID, bool) {
	if from == "" {
		return "", true
	}
	if to != "" {
		if h, ok := st.RemEnv(to); !ok || h.StartWhy("another worktree") != "" {
			return "", true
		}
	}
	return from, false
}

func (a *App) callerForks(caller core.ID, then func()) (ok, known bool) {
	sp, _, p, found := a.State.Pane(caller)
	ag, isAgent := a.State.AgentForPane(caller)
	if !found || !isAgent || cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name)) != core.AgentClaude || !p.Saved {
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
	a.countMoved(run, err)
	run.ended1(err)
	if run.done != nil {
		a.continueDone(run).onErr(err)
		return
	}
	if a.moveBegunBy(run) {
		_ = a.Dispatch(a.now(), core.EndMoveBegun{PaneID: run.caller})
	}
	if run.ask.pc.Moves {
		n := core.Notice{Title: core.MoveFailedTitle(cmp.Or(run.agent, string(core.AgentClaude)), a.State.PlaceName(run.ask.remEnv), true), Body: sentenceCase(said.Of(err)), Actions: run.stopActions}
		if len(n.Actions) == 0 {
			n.Actions = []core.NoticeAction{{Label: "Try Again", Cmd: moveAgainOf(run.caller, run.ask.remEnv, run.ask.branch, run.ask.pc)}}
		}
		if se := (stepError{}); errors.As(err, &se) {
			if sp, _, _, ok := a.State.Pane(run.caller); ok {
				said := se.output + "\n" + err.Error()
				a.setAsideHolds(&n, sp.ID, run.ask.remEnv, run.name, said)
				a.heldOutside(&n, run, said)
				refusedWhole(&n, se.output)
			}
		}
		if a.State.MoveTurnCut(run.caller) {
			from := core.ThisMac
			if _, own, _, ok := a.State.Pane(run.caller); ok {
				from = a.State.PlaceName(own.RemEnv)
			}
			n = a.moveCutNotice(n, run.caller, a.State.PlaceName(run.ask.remEnv), from)
		}
		if other := a.continues[run.caller]; other == nil || other == run || !other.ask.pc.Now {
			a.moveNowOver(a.now(), append([]core.ID{run.caller}, run.ask.along...), run.ask.remEnv, err, run.caller)
		}
		a.apply(a.now(), core.AddNotice{Notice: n})
		return
	}
	body := sentenceCase(said.Of(err))
	if a.State.ContinueWordsBack(run.caller) != "" {
		body += " Your words are back in Continue in a New Worktree."
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: core.MoveFailedTitle(cmp.Or(run.agent, string(core.AgentClaude)), a.continueTo(run), run.ask.pc.Goes), Body: body, Actions: run.stopActions}})
}

func (a *App) heldOutside(n *core.Notice, run *continueRun, said string) {
	if usedAt(said) == "" || n.Open != nil || slices.ContainsFunc(n.Actions, func(x core.NoticeAction) bool { return x.Label == "Restore" }) {
		return
	}
	made := slices.ContainsFunc(n.Actions, func(x core.NoticeAction) bool { return x.Label == "Remove the Worktree" })
	if !made && !strings.Contains(n.Body, "nothing was moved") {
		n.Body = strings.TrimSuffix(n.Body, ".") + ": nothing was moved."
	}
	beside := moveAgainOf(run.caller, run.ask.remEnv, run.name+"-2", run.ask.pc)
	n.Actions = append([]core.NoticeAction{{Label: "Move on " + beside.Branch, Cmd: beside, Plain: true}}, n.Actions...)
	for i := range n.Actions[1:] {
		n.Actions[i+1].Plain, n.Actions[i+1].Quiet = false, true
	}
}

func (a *App) leftByCreation(run *continueRun, err error) []core.NoticeAction {
	sp, _, _, ok := a.State.Pane(run.caller)
	if !ok || len(sp.Worktrees) == 0 {
		return nil
	}
	var out []core.NoticeAction
	for i, wt := range sp.Worktrees {
		if i > 0 && wt.Branch == run.name && wt.RemEnv == run.ask.remEnv && wt.ID != run.ask.pc.From {
			out = append(out, core.NoticeAction{Label: "Remove the Worktree", Cmd: a.State.AskRemove(wt), Plain: true})
		}
	}
	var se stepError
	if errors.As(err, &se) && strings.TrimSpace(se.output) != "" {
		out = append(out, core.NoticeAction{Label: "Open Output in a Tab", Cmd: core.OpenOutputTab{WorktreeID: sp.Worktrees[0].ID, Name: "Create " + run.name, Text: se.output}, Plain: len(out) == 0, Quiet: len(out) > 0})
	}
	return out
}

func (a *App) moveBegunBy(run *continueRun) bool {
	_, _, p, ok := a.State.Pane(run.caller)
	return ok && p.MoveBegun != nil && p.MoveBegun.Name == run.name && run.cardID == ""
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
	a.endAgentMove(run.caller)
	if run.aheadStop != nil {
		run.aheadStop()
	}
	if run.pass != nil && run.pass.ref != "" {
		pass, ahead := run.pass, run.ahead
		a.background(func() {
			if ahead != nil {
				<-ahead
			}
			a.dropAheadRef(pass)
		})
	}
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
		a.continueDone(run).onErr(fmt.Errorf("the worktree of %s is gone since the card was made: nothing started and nothing moved", branch))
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
				a.markMadeFor(run, run.target, head)
			}
			if !run.existing && !run.ended {
				if step := a.sendAhead(run, wt); step != "" {
					run.ask.pc.Readying = true
					a.whenAheadEnds(run, step)
				}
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
	if a.moveCut(run, "waiting", false) {
		return
	}
	err := a.putAlong(now, run)
	if err == nil {
		err = a.Dispatch(now, core.WaitToContinue{PaneID: run.caller, Continue: pc})
		if err != nil {
			a.releaseAlong(now, run.caller, err)
		}
	}
	if err == nil && a.moveCut(run, "waiting", true) {
		return
	}
	if err != nil {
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
	if ev.Continue.Along != "" {
		a.alongCancelled(ev)
		return
	}
	a.releaseAlong(a.now(), ev.PaneID, nil)
	run, ok := a.continues[ev.PaneID]
	if !ok || run.starting {
		return
	}
	a.continueOver(run)
	if ev.Continue.Fork {
		a.continueDone(run)(rowResult{Err: fmt.Errorf("cancelled by you while %s's turn went on: no fork started", run.agent), Cancelled: true})
		return
	}
	if ev.Continue.Moves {
		a.continueDone(run)(rowResult{Err: fmt.Errorf("%s: you cancelled it while %s's turn went on; nothing moved and nothing started; %s stays as it is",
			core.MoveCancelledTitle(cmp.Or(run.agent, string(core.AgentClaude)), a.State.PlaceName(run.ask.remEnv)), run.agent, ev.Continue.Name), Cancelled: true})
	} else {
		a.continueDone(run)(rowResult{Err: fmt.Errorf("cancelled by you while %s's turn went on: nothing moved and nothing started; %s stays as it is", run.agent, ev.Continue.Name), Cancelled: true})
	}
	if ev.Continue.Moves {
		why := "You cancelled it while " + run.agent + "'s turn went on."
		if ev.Begun {
			why = "You cancelled it while its worktree there was being read."
			a.moveNowOver(a.now(), append([]core.ID{run.caller}, run.ask.along...), run.ask.remEnv, nil, "")
		}
		a.moveRunDidntRun(run, why, true)
		return
	}
	a.continueDidntRun(run.target, ev.Continue.Name, !run.existing, run.head, didntRun{why: "You cancelled it while " + run.agent + "'s turn went on.", done: true, row: run.rowID})
}

func (a *App) continuesLeft() {
	for pane, run := range a.continues {
		if _, _, _, ok := a.State.Pane(pane); ok || run.starting {
			continue
		}
		if _, kept := a.State.AgentMoveOf(pane); kept {
			continue
		}
		a.continueOver(run)
		if run.ask.pc.Fork {
			a.continueDone(run).onErr(errors.New("its tab was closed while it waited: no fork started"))
			continue
		}
		if run.ask.pc.Moves {
			why := errors.New(run.agent + "'s tab was closed while the move waited: nothing moved")
			a.releaseAlong(a.now(), pane, why)
			a.moveNowOver(a.now(), run.ask.along, run.ask.remEnv, why, "")
		}
		name := "the new worktree"
		if _, wt, ok := a.worktreeOf(run.target); ok {
			name = wt.DisplayName()
		}
		a.continueDone(run).onErr(fmt.Errorf("its tab was closed while it waited: nothing moved and nothing started; %s stays as it is", name))
		if run.ask.pc.Moves {
			a.moveRunDidntRun(run, run.agent+"'s tab was closed while it waited.", false)
			continue
		}
		a.continueDidntRun(run.target, run.name, !run.existing, run.head, didntRun{why: run.agent + "'s tab was closed while it waited."})
	}
}

func (a *App) continueCutOff(ev core.ContinueDidntRun) {
	c := ev.Continue
	if c.Fork {
		a.forkCutOff(ev)
		return
	}
	if c.Along != "" {
		a.alongCutOff(ev)
		return
	}
	if c.Moves && !c.Starting && !c.Phase.Left() {
		a.moveWaitCutOff(ev)
		return
	}
	if c.Moves && c.Phase.Left() {
		a.moveCutOff(ev)
		return
	}
	if !c.Starting {
		a.continueDidntRun(c.WorktreeID, c.Name, true, "", didntRun{why: "bento quit while it waited for " + ev.Agent + "'s turn to end."})
		return
	}
	if c.Moves {
		a.moveCutOff(ev)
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
			a.apply(now, core.TellAgent{AgentID: ag.ID, At: now, Text: title + ". " + body})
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
		a.apply(now, core.TellAgent{AgentID: ag.ID, At: now,
			Text: "bento quit while this conversation went on in " + wt + ", and its start was cut off. " + yours + " " + files + " " + untouched + " Look at " + wt + " and at those files before you go on."})
	}
	if forkBack {
		a.apply(now, core.TellAgent{AgentID: fork.ID, At: now,
			Text: "bento quit while this start ran: " + agent + " in " + from + " is back too, with this conversation up to the fork. " + files + " " + untouched})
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
		n.Actions = []core.NoticeAction{{Label: "Remove " + name, Cmd: core.AskRemoveWorktree{WorktreeID: wt.ID, Called: name}, Plain: true}}
	}
	return n
}

type continueSide struct {
	movedUp                    func(head string)
	record                     func(ctx context.Context, wrote []gitdiff.Wrote) error
	moveID                     string
	cut                        func(step string) bool
	keys                       core.Place
	skipKeys                   func(rel string) bool
	src, dst, from, to, branch string
	pane                       core.Pane
	cfg                        spaceconfig.Agent
	files                      []string
	existing, known            bool
	adopted, unrecorded        bool
	head                       string
	dirty                      []string
	carry                      *carryPlan
	export                     *conversationExport
	join                       *joinTake
	dstSpace                   core.Space
	onRemEnv                   bool
	toRemEnv                   string
	fromRemEnv                 *remEnvFrom
	kind                       core.AgentKind
	toSandbox                  core.Sandbox
	asked                      string
	steps                      moveSteps
	startStep                  string
	ctx                        context.Context
	ahead                      chan struct{}
	pass                       *aheadPass
	checked                    func(step, outcome string)
	fork                       bool
	moves                      bool
	along                      bool
	prior                      string
	ignored                    []string
	left                       []git.Oid
	mac                        string
	tries                      []core.StoppedTry
	replace                    bool
	caller                     core.ID
	toEnv                      core.RemEnv
	fresh                      bool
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
	if a.moveCut(run, "preparing", false) {
		return
	}
	run.starting, run.pc = true, ev.Continue
	if run.stoppedAt.IsZero() {
		run.stoppedAt = now
	}
	if run.pc.Moves {
		a.logMove(run, "stopped: its turn ended", nil)
	}
	run.ctx, run.stop = moveContext()
	delete(a.rowStops, run.rowID)
	if err := a.setMovePhase(run, core.MovePreparing); err != nil {
		a.continueFailed(run, savedStateErr{err})
		return
	}
	if a.moveCut(run, "preparing", true) {
		return
	}
	if a.holdAlong(run, ev) {
		return
	}
	sp, own, _, ok := a.State.MovePane(run.caller)
	if !ok {
		a.continueFailed(run, errors.New("its tab is gone"))
		return
	}
	src := expandHome(a.Files, own.Path)
	from := a.State.PlaceName(own.RemEnv)
	a.background(func() {
		cfg, err := a.agentConfig(sp)
		var open error
		if ev.Continue.Moves && ev.Continue.Along == "" {
			open = a.moveGitRecheck(src, own.DisplayName(), from)
		}
		a.post(func() {
			if run.ended {
				return
			}
			if open != nil {
				a.continueFailed(run, open)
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
	if side.fresh {
		a.continueGoOn(run, side)
		return
	}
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
	if run.cancelled {
		a.continueFailed(run, errStartCancelled)
		return
	}
	side.ctx = run.ctx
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
	caller := run.caller
	side.ahead, side.pass = run.ahead, run.pass
	if side.fromRemEnv != nil && run.pass != nil && run.pass.ref != "" {
		side.fromRemEnv.ref = run.pass.ref
	}
	side.checked = func(step, outcome string) {
		a.post(func() { a.logMove(run, "checked again: "+step+": "+outcome, nil) })
	}
	side.startStep = "Start " + a.callerAgentName(run.caller) + " in " + side.to
	agent, waitOf := a.callerAgentName(run.caller), side
	side.steps = moveSteps{send: func(g core.ContinueGoing) {
		g.PaneID = caller
		a.post(func() { _ = a.Dispatch(a.now(), g) })
	}, wait: func(name string) (string, string) { return moveStepWait(waitOf, agent, name) }}
	run.startStep = side.startStep
	side.movedUp = func(head string) {
		a.post(func() {
			run.head = head
			a.markMadeFor(run, run.target, head)
		})
	}
	if side.moves && run.pc.Moves {
		target, id := run.pc.WorktreeID, run.pc.ID
		side.moveID = string(id)
		side.record = func(ctx context.Context, wrote []gitdiff.Wrote) error { return a.saveMoveWrote(ctx, target, id, wrote) }
	}
	run.startWait, run.startWho = moveStepWait(side, agent, side.startStep)
	if side.moves {
		side.cut = func(step string) bool { return a.cutOffLoop(func() bool { return a.moveCut(run, step, false) }) }
	}
	if side.join != nil {
		j := *side.join
		j.log = func(step string, err error) {
			a.post(func() { a.logMove(run, "the old folder's commits: "+step, err) })
		}
		j.cut = func(step string) bool { return a.cutOffLoop(func() bool { return a.moveCut(run, step, false) }) }
		side.join = &j
	}
	a.background(func() {
		prep, err := a.prepareContinue(side)
		a.post(func() { a.continuePrepared(run, side, prep, err) })
	})
}

func (a *App) continueSideOf(run *continueRun, spaceCfg spaceconfig.Agent, cfgErr error) (continueSide, error) {
	side, err := a.continueSideBase(run, spaceCfg, cfgErr)
	side.caller, side.fresh = run.caller, run.pc.Fresh()
	if _, target, ok := a.worktreeOf(run.pc.WorktreeID); ok {
		side.toEnv, _ = a.State.RemEnv(target.RemEnv)
	}
	if err == nil && run.pc.Moves && run.pc.Along == "" {
		side.moves, side.prior, side.ignored, side.replace = true, run.ask.prior, slices.Clone(run.pc.Ignored), run.pc.Replace
		if sp, ok := a.State.SpaceOfWorktree(run.pc.From); ok {
			side.mac = expandHome(a.Files, sp.Path)
			if _, target, ok := a.worktreeOf(run.pc.WorktreeID); ok {
				side.tries = a.State.StoppedTries(sp.ID, target.RemEnv, run.caller, run.pc.From)
				if _, own, ok := a.worktreeOf(run.pc.From); ok {
					side.left = ownTips(own, target.RemEnv, target.Branch, a.State.StoppedTriesHeld(sp.ID, target.RemEnv, run.caller, run.pc.From))
				}
			}
		}
	}
	if err == nil && run.pc.Moves && run.pc.Along != "" {
		side.along = true
		if a.stayedJoins(run.caller, run.pc) {
			_, own, _, _ := a.State.MovePane(run.caller)
			side.join = &joinTake{branch: own.Branch}
		}
	}
	return side, err
}

func (a *App) continueSideBase(run *continueRun, spaceCfg spaceconfig.Agent, cfgErr error) (continueSide, error) {
	sp, own, p, ok := a.State.MovePane(run.caller)
	_, found := a.State.AgentForPane(run.caller)
	if _, closed := a.State.AgentMoveOf(run.caller); closed && run.pc.Moves {
		found = true
	}
	if !ok || !found {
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
		if o.WorktreeID == target.ID && !run.pc.Fork && run.pc.Along == "" {
			return continueSide{}, fmt.Errorf("someone started an agent in %s meanwhile (%s)", target.DisplayName(), cmp.Or(o.Name, string(core.AgentClaude)))
		}
	}
	fresh := run.pc.Fresh()
	if !core.PlainSessionID(run.pc.Session) && !fresh {
		return continueSide{}, errors.New("its session id isn't a plain id, so bento makes no file name or argument of it")
	}
	apart := a.State.ContinueApart(run.caller)
	switch {
	case run.pc.Fork:
		apart = a.State.ForkApart(run.caller)
	case run.pc.Moves:
		apart = a.State.MoveConversationRefused(run.caller, target.RemEnv)
	}
	if apart != "" {
		return continueSide{}, errors.New(apart)
	}
	from, to, kind, crosses := a.State.ContinueEdge(run.caller)
	cfg, err := a.paneConfigOf(spaceCfg, cfgErr, p, true)
	if err != nil {
		return continueSide{}, err
	}
	asked := map[bool]string{true: "when you started it", false: "when you approved"}[run.pc.ByHand()]
	fromPlace, toPlace := a.State.WorktreePlace(own), a.State.WorktreePlace(target)
	if run.pc.Fork && fromPlace.ReachedThroughItsServer() && target.ID == own.ID {
		return continueSide{src: own.Path, dst: own.Path, from: own.DisplayName(), to: own.DisplayName(), branch: own.Branch,
			pane: p, cfg: cfg, kind: kind, onRemEnv: true, toRemEnv: hostName(a.State, own.RemEnv), fork: true, asked: asked, dstSpace: tsp}, nil
	}
	if fromPlace.ReachedThroughItsServer() || toPlace.ReachedThroughItsServer() {
		side := continueSide{from: own.DisplayName(), to: target.DisplayName(), branch: own.Branch,
			pane: p, cfg: cfg, files: slices.Clone(run.pc.Files), existing: run.existing, adopted: run.adopted, unrecorded: run.unrecorded, known: run.known, head: run.head, dirty: slices.Clone(run.dirty),
			kind: kind, toSandbox: to, asked: asked, dstSpace: tsp}
		var h core.RemEnv
		var c remEnvCopy
		if fromPlace.ReachedThroughItsServer() {
			var ok bool
			if h, c, ok = a.remEnvCopyOfMove(run.caller, fresh); !ok {
				return continueSide{}, errors.New("its conversation's copy on this Mac can't be read")
			}
		}
		a.placeLegs(&side, own, target, h, c)
		if !fresh {
			side.export = a.conversationExportFor(run.caller, run.pc.Session, own, target, tsp)
		}
		return side, nil
	}
	command := cfg.Command
	if p.AgentPick != "" {
		command = p.AgentPick
	}
	if why := forkLaunchWhy(sp.Name, kind, command, to); why != "" && !fresh {
		return continueSide{}, errors.New(why)
	}
	side := continueSide{src: expandHome(a.Files, own.Path), dst: expandHome(a.Files, target.Path), from: own.DisplayName(), to: target.DisplayName(), branch: own.Branch,
		pane: p, cfg: cfg, files: slices.Clone(run.pc.Files), existing: run.existing, adopted: run.adopted, unrecorded: run.unrecorded, known: run.known, head: run.head, dirty: slices.Clone(run.dirty),
		kind: kind, toSandbox: to, asked: "when you approved", fork: run.pc.Fork, dstSpace: tsp}
	if run.pc.ByHand() {
		side.asked = "when you started it"
	}
	if crosses && !fresh {
		plan, carried, err := a.forkCarry(sp, run.pc.Session, kind, from, to)
		if err != nil {
			return continueSide{}, err
		}
		if carried {
			plan.pane, plan.worktree, plan.cfg = p, own.Path, cfg
			side.carry = &plan
		}
	}
	if !fresh {
		side.export = a.conversationExportFor(run.caller, run.pc.Session, own, target, tsp)
	}
	return side, nil
}

func (a *App) placeLegs(side *continueSide, own, target core.Worktree, h core.RemEnv, c remEnvCopy) {
	side.src, side.dst = expandHome(a.Files, own.Path), expandHome(a.Files, target.Path)
	from, to := a.State.WorktreePlace(own), a.State.WorktreePlace(target)
	if from.ReachedThroughItsServer() {
		side.src = own.Path
		side.fromRemEnv = &remEnvFrom{remEnv: h, copy: c, macDir: expandHome(a.Files, macDirOf(a.State, own.ID)), ref: fromRemEnvRefs + randomRunID()}
	}
	if to.ReachedThroughItsServer() {
		side.dst, side.onRemEnv, side.toRemEnv, side.toSandbox = target.Path, true, hostName(a.State, target.RemEnv), core.Sandbox{}
	}
	side.keys = a.keysOff(own, target)
}

type continuePrep struct {
	at, head        string
	moved           bool
	thereHead       string
	move            gitdiff.Move
	copied          bool
	brought, stayed []string
	forkDir         string
	replaced        git.Ref
	keptTip         git.Ref
	differ          []string
	keys            []string
	conversation    int64
	exported        json.RawMessage
	join            joinTook
}

func (a *App) prepareContinue(s continueSide) (continuePrep, error) {
	if s.fork {
		return a.prepareFork(s)
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	var out continuePrep
	srcRepo, dstRepo := a.freshAt(s.src), a.freshAt(s.dst)
	head, err := gitdiff.Head(ctx, srcRepo)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's last commit: %w", s.from, err)
	}
	out.at, out.head = shortOid(head), head
	there, err := gitdiff.Head(ctx, dstRepo)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's last commit: %w", s.to, err)
	}
	dirty, err := a.dirtyPaths(ctx, s.dst)
	if err != nil {
		return out, fmt.Errorf("git couldn't read %s's uncommitted files: %w", s.to, err)
	}
	own := dirty
	if s.moves && len(dirty) > 0 {
		same, err := gitdiff.Identical(a.Files, s.src, s.dst, dirty)
		if err != nil {
			return out, fmt.Errorf("bento couldn't compare %s's uncommitted files with %s's: %w", s.to, s.from, err)
		}
		own = slices.DeleteFunc(slices.Clone(dirty), func(p string) bool { return slices.Contains(same, p) })
	}
	switch {
	case s.known && there != s.head:
		return out, fmt.Errorf("someone changed %s before the start: its branch has a commit it didn't have %s", s.to, s.asked)
	case s.existing && s.known && !slices.Equal(dirty, s.dirty):
		return out, fmt.Errorf("someone changed %s before the start: its uncommitted files changed since %s", s.to, strings.TrimPrefix(s.asked, "when "))
	case s.adopted && len(own) > 0:
		return out, thereChangedError{folder: core.PlacePath(s.dst), place: cmp.Or(s.toRemEnv, core.ThisMac), what: plural(len(own), "uncommitted file", "uncommitted files"), branch: s.branch}
	case !s.existing && len(own) > 0:
		return out, fmt.Errorf("someone changed %s before the start: it has uncommitted files of its own (%s)", s.to, strings.Join(own, ", "))
	}
	steps := s.steps
	steps.plan(continuePlan(s, there != head)...)
	if s.ahead != nil {
		select {
		case <-s.ahead:
		case <-ctx.Done():
			return out, errStartCancelled
		}
	}
	var ahead aheadDid
	if s.pass != nil {
		ahead = s.pass.did()
	}
	if s.export != nil && !s.fresh {
		if s.fromRemEnv != nil {
			steps.step(stepConversationFrom(s), "")
		}
		data, err := s.export.run(ctx)
		if err != nil {
			return out, moveStepFailed("bento couldn't bring the conversation to "+s.to, err)
		}
		out.exported = data
		if s.fromRemEnv != nil {
			s.check(stepConversationFrom(s), "exported")
		}
	}
	if s.fromRemEnv != nil && !s.fresh && s.export == nil {
		steps.step(stepConversationFrom(s), "")
		took, err := a.conversationFromAgain(ctx, s.fromRemEnv.remEnv, s.fromRemEnv.copy, ahead)
		if err != nil {
			return out, moveStepFailed("bento couldn't bring the conversation from "+s.fromRemEnv.remEnv.Name+" to This Mac", err)
		}
		s.check(stepConversationFrom(s), took)
		if !s.onRemEnv {
			took, err := a.memoryFromAgain(ctx, s.fromRemEnv.remEnv, s.fromRemEnv.copy, s.dst, ahead.memory)
			if err != nil {
				log.Printf("move: the memory of %s on %s wasn't brought: %v", s.to, s.fromRemEnv.remEnv.Name, err)
			} else {
				s.check("its memory from "+s.fromRemEnv.remEnv.Name, took)
			}
		}
		if s.fromRemEnv.copy.codex && !s.onRemEnv {
			if _, err := bringCodexRollout(a.Files, filepath.Dir(s.fromRemEnv.copy.mac), a.terminalCodexHome(), s.pane.SessionID, a.now()); err != nil {
				return out, moveStepFailed("bento couldn't bring the conversation from "+s.fromRemEnv.remEnv.Name+" to This Mac", err)
			}
		}
	}
	if s.fromRemEnv != nil && there == head && ahead.head != "" {
		s.check(stepCommitsFrom(s), "same: "+s.to+" holds "+shortOid(head))
	}
	if s.fromRemEnv != nil {
		if there != head {
			steps.step(stepCommitsFrom(s), "")
			mac := a.realAt(s.fromRemEnv.macDir)
			defer func() {
				if refs, err := mac.Resolve(context.Background(), git.Ref(s.fromRemEnv.ref)); err == nil {
					if old := refs[git.Ref(s.fromRemEnv.ref)]; old != "" {
						_ = mac.UpdateRef(context.Background(), git.Ref(s.fromRemEnv.ref), "", old, "bento: the move ended")
					}
				}
			}()
			since := ""
			if ahead.head != "" && ahead.ref == s.fromRemEnv.ref {
				if refs, err := mac.Resolve(ctx, git.Ref(s.fromRemEnv.ref)); err == nil {
					since = string(refs[git.Ref(s.fromRemEnv.ref)])
				}
			}
			var went int64
			if since != "" && since == head {
				s.check(stepCommitsFrom(s), "same: this Mac holds "+shortOid(head))
			} else if err := a.resumingCopy(ctx, s, func(ctx context.Context) error {
				_, err := a.bringToMacRefSince(ctx, s.src, s.fromRemEnv.macDir, "HEAD", s.fromRemEnv.ref, since, func(b bringSeen) {
					went = b.done
					if b.packing {
						steps.step(stepCommitsFrom(s), s.fromRemEnv.remEnv.Name+" is packing them")
						return
					}
					steps.stepSent(stepCommitsFrom(s), b.count(a.now(), s.fromRemEnv.remEnv.Name), b.done, b.size)
				})
				return err
			}); err != nil {
				if errors.Is(err, errStartCancelled) {
					return out, err
				}
				return out, moveStepFailed("git couldn't bring "+s.from+"'s commits from "+s.fromRemEnv.remEnv.Name+" to This Mac", err)
			} else if since != "" {
				s.check(stepCommitsFrom(s), "brought again: the commits after "+shortOid(since)+" · "+remenv.MB(went))
			}
		}
	}
	if s.onRemEnv && there != head {
		steps.step(stepCommitsTo(s), "")
		via, ref := s.src, "HEAD"
		if s.fromRemEnv != nil {
			via, ref = s.fromRemEnv.macDir, s.fromRemEnv.ref
		}
		var sentN int64
		if err := a.resumingCopy(ctx, s, func(ctx context.Context) error {
			_, err := a.bringRefToRemEnv(ctx, via, s.dst, ref, func(n int64) {
				sentN = n
				steps.step(stepCommitsTo(s), remenv.MB(n)+" so far")
			})
			return err
		}); err != nil {
			if errors.Is(err, errStartCancelled) {
				return out, err
			}
			return out, moveStepFailed("git couldn't send "+s.from+"'s commits to "+s.to+" on "+s.thereName(), err)
		}
		if sentN > 0 && !s.fresh {
			a.addForkCode(s.pane.SessionID, s.toRemEnv, remenv.MB(sentN)+" at the start")
		}
		if s.pass != nil {
			if sentN > 0 {
				s.check(stepCommitsTo(s), "sent again: "+remenv.MB(sentN))
			} else {
				s.check(stepCommitsTo(s), "same: "+s.toRemEnv+" holds "+shortOid(head))
			}
		}
	}
	if s.join != nil && there != head {
		took, err := a.joinTakeCommits(ctx, s, srcRepo, dstRepo, there, head)
		out.join = took
		if err != nil {
			return out, err
		}
	}
	if s.onRemEnv && !s.fresh {
		out.conversation = a.conversationSize(s.pane)
	}
	if s.moves && there != head && (s.prior != "" || s.onRemEnv) {
		own, err := hasOwnCommits(ctx, dstRepo, git.Oid(there), s.left, dstRepo, git.Oid(head), a.macRepoAt(s.mac))
		if err != nil || own {
			held := ""
			if s.unrecorded {
				held = core.PlacePath(s.dst)
			}
			if err != nil || !s.replace || held != "" {
				return out, branchOwnError{branch: s.to, place: cmp.Or(s.toRemEnv, core.ThisMac), held: held, beside: besideIn(ctx, dstRepo, besideBase(s.to, s.branch), s.tries, func(oid string) bool {
					in, err := dstRepo.IsAncestor(ctx, git.Oid(oid), git.Oid(head))
					return err == nil && in
				}).branch}
			}
			if out.replaced, err = keepReplaced(ctx, dstRepo, s.to, there, a.now()); err != nil {
				return out, moveStepFailed("git couldn't keep the commits of "+s.to+" on "+s.thereName()+" as a ref before replacing them: nothing was replaced", err)
			}
		}
	}
	if (!s.existing || s.adopted) && there != head {
		if s.cut != nil && s.cut("move-up") {
			return out, errMoveCut
		}
		if out.replaced == "" {
			if out.keptTip, err = keepLeftTip(ctx, dstRepo, a.macRepoAt(s.mac), s.to, there, head, a.now()); err != nil {
				return out, moveStepFailed("git couldn't keep the commits of "+s.to+" on "+s.thereName()+" as a ref before moving it: nothing was moved", err)
			}
		}
		if err := gitdiff.StartFromTip(ctx, a.Files, s.dst, dstRepo, srcRepo, there); err != nil {
			var moved gitdiff.TipMovedError
			if errors.As(err, &moved) {
				return out, thereChangedError{folder: core.PlacePath(s.dst), place: cmp.Or(s.toRemEnv, core.ThisMac), what: "a commit made while the move ran (" + shortOid(moved.Now) + ")", branch: s.branch}
			}
			var own gitdiff.OwnFilesError
			if s.adopted && errors.As(err, &own) {
				return out, thereChangedError{folder: core.PlacePath(s.dst), place: cmp.Or(s.toRemEnv, core.ThisMac), what: ownFilesWords(own.Paths), branch: s.branch}
			}
			return out, moveStepFailed("git couldn't move "+s.to+" on "+s.thereName()+" up to "+s.from+"'s last commit", err)
		}
		if s.movedUp != nil {
			s.movedUp(head)
		}
		out.moved, out.thereHead = true, head
	}
	switch {
	case s.onRemEnv || s.caller == "":
	case s.fromRemEnv != nil && s.fromRemEnv.copy.codex:
	case s.fromRemEnv != nil:
		out.forkDir = s.src
	default:
		_, forkDir, err := startDir(a.Files, s.src, s.pane, s.cfg, true)
		if err != nil {
			return out, err
		}
		out.forkDir = forkDir
	}
	if s.carry != nil {
		pl := *s.carry
		if err := pl.run(a.Files); err != nil {
			return out, moveStepFailed("bento couldn't copy the conversation to where the agent reads it in "+s.to+" on "+s.thereName(), err)
		}
	}
	var wrote []gitdiff.Wrote
	if len(s.ignored) > 0 && s.keys.TakesNoKeys() {
		keys, err := keysUnder(ctx, a.Files, s.src, s.ignored)
		if err != nil {
			return out, moveStepFailed("bento couldn't read the files git ignores in "+s.from+" on "+s.hereName()+" to copy them to "+s.to, err)
		}
		out.keys, s.skipKeys = keys, skipOf(keys)
	}
	if len(s.ignored) > 0 {
		steps.step(stepIgnored(s), plural(len(s.ignored), "file", "files"))
		total := a.ignoredSize(s, out.keys)
		if s.record != nil {
			plan, differ, err := gitdiff.PlanIgnoredBut(ctx, a.Files, s.src, s.dst, s.ignored, s.skipKeys, a.ignoredRead(s, total))
			if err != nil {
				return out, moveStepFailed("bento couldn't read the files git ignores in "+s.from+" on "+s.hereName()+" to copy them to "+s.to, err)
			}
			out.differ = differ
			if len(plan) > 0 {
				wrote = plan
				if err := s.record(ctx, wrote); err != nil {
					return out, err
				}
			}
		}
		if err := a.copyIgnored(s, wrote, total); err != nil {
			return out, err
		}
		if s.record != nil {
			if wrote, err = a.saveWritten(ctx, s, wrote); err != nil {
				return out, err
			}
		}
	}
	if s.cut != nil && s.cut("copy") {
		return out, errMoveCut
	}
	changed, err := a.dirtyPaths(ctx, s.src)
	if err != nil {
		return out, moveStepFailed("git couldn't read the uncommitted files of "+s.from+" on "+s.hereName(), err)
	}
	files := slices.DeleteFunc(slices.Clone(s.files), func(f string) bool { return !slices.Contains(changed, f) })
	if s.moves {
		files = slices.Clone(changed)
	}
	if s.along {
		var differ []string
		files, differ, err = a.alongTakes(changed, dirty, s.src, s.dst)
		if err != nil {
			return out, moveStepFailed("bento couldn't compare the files of "+s.from+" with those of "+s.to+" on "+s.thereName(), err)
		}
		out.differ = append(out.differ, differ...)
	}
	if len(files) > 0 && s.keys.TakesNoKeys() {
		keys, err := a.untrackedKeys(ctx, s.src, files)
		if err != nil {
			return out, moveStepFailed("git couldn't read the uncommitted files of "+s.from+" on "+s.hereName(), err)
		}
		files = slices.DeleteFunc(files, func(f string) bool { return slices.Contains(keys, f) })
		out.keys = append(out.keys, keys...)
	}
	out.stayed = slices.DeleteFunc(changed, func(f string) bool { return slices.Contains(files, f) })
	if len(files) == 0 {
		return out, nil
	}
	if s.existing {
		if err := moveClash(s.to, files, own); err != nil {
			return out, err
		}
	}
	steps.step(stepFiles, plural(len(files), "file", "files"))
	if s.record != nil {
		plan, err := gitdiff.PlanChanges(ctx, a.Files, a.gitAt(s.src), s.src, s.dst, files)
		if err != nil {
			return out, moveStepFailed("git couldn't read the uncommitted files of "+s.from+" on "+s.hereName(), err)
		}
		wrote = append(wrote, plan...)
		if err := s.record(ctx, wrote); err != nil {
			return out, err
		}
	}
	m, err := copyChanges(ctx, a, s, files, &wrote, steps)
	if err != nil {
		var own gitdiff.OwnChangesError
		if errors.As(err, &own) {
			return out, thereChangedError{folder: core.PlacePath(s.dst), place: cmp.Or(s.toRemEnv, core.ThisMac), what: plural(len(own.Paths), "uncommitted file", "uncommitted files") + " of its own (" + joinFew(own.Paths) + ")", branch: s.branch}
		}
		return out, moveStepFailed(s.copyFailedWords("the uncommitted files", err), err)
	}
	out.move, out.copied, out.brought = m, true, files
	if s.record != nil {
		if err := s.record(ctx, wrote); err != nil {
			return out, err
		}
	}
	return out, nil
}

const markedEvery = time.Second

const filesSaidEvery = 200 * time.Millisecond

func filesThere(there, n int) string {
	return strconv.Itoa(there) + " of " + plural(n, "file", "files")
}

func copyChanges(ctx context.Context, a *App, s continueSide, files []string, wrote *[]gitdiff.Wrote, steps moveSteps) (gitdiff.Move, error) {
	if s.moveID == "" {
		m, err := gitdiff.CopyChanges(a.Files, ctx, a.realAt(s.src), a.realAt(s.dst), s.src, s.dst, files, false)
		if err == nil && s.record != nil {
			*wrote, err = a.saveWritten(ctx, s, *wrote)
		}
		return m, err
	}
	var saved, said time.Time
	there := 0
	placed := func(w gitdiff.Wrote) error {
		there = min(there+1, len(files))
		if time.Since(said) >= filesSaidEvery {
			said = time.Now()
			steps.stepSent(stepFiles, filesThere(there, len(files)), int64(there), int64(len(files)))
		}
		if s.record != nil {
			*wrote = gitdiff.Placed(*wrote, w)
			if time.Since(saved) < markedEvery {
				return nil
			}
			saved = time.Now()
			return s.record(ctx, *wrote)
		}
		return nil
	}
	return gitdiff.CopyChangesMarked(a.Files, ctx, a.realAt(s.src), a.realAt(s.dst), s.src, s.dst, files, false, s.moveID, placed)
}

func (a *App) saveWritten(ctx context.Context, s continueSide, plan []gitdiff.Wrote) ([]gitdiff.Wrote, error) {
	if len(plan) == 0 {
		return plan, nil
	}
	written, err := gitdiff.Written(a.Files, s.dst, plan)
	if err != nil {
		return plan, moveStepFailed("bento couldn't read what it copied to "+s.to+" on "+s.thereName(), err)
	}
	return written, s.record(ctx, written)
}

func (a *App) prepareFork(s continueSide) (continuePrep, error) {
	var out continuePrep
	if s.export != nil {
		ctx := s.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		data, err := s.export.run(ctx)
		if err != nil {
			return out, fmt.Errorf("its conversation couldn't be brought to where the fork reads it: %w", err)
		}
		out.exported = data
	}
	if s.onRemEnv && s.fork {
		out.forkDir = s.dst
		return out, nil
	}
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
	if run.cut {
		return
	}
	run.move, run.copied, run.replaced, run.differ, run.keptTip = prep.move, prep.copied, prep.replaced, prep.differ, prep.keptTip
	run.srcHead = prep.head
	run.keys, run.joinTook = prep.keys, prep.join
	a.refreshChanges(run.pc.WorktreeID)
	if run.cancelled && !run.ended {
		err = errStartCancelled
	}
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
		a.stageCarried(run.pc.Session, prep.exported)
		a.openFork(now, run, prep.forkDir)
		a.unstageCarried(run.pc.Session, run.pane)
		if side.carry != nil {
			a.forkTook(now, run)
		}
		return
	}
	words := core.ContinueWords{Agent: a.callerAgentName(run.caller), Goes: run.pc.Goes, Part: run.pc.Part,
		Worktree: target.DisplayName(), Folder: target.Path, Branch: target.Branch, Existing: side.existing,
		From: side.from, FromFolder: side.src, FromBranch: side.branch, At: prep.at, Brought: prep.brought, Stayed: prep.stayed, Facts: run.ask.facts}
	if card, ok := a.State.Card(run.cardID); ok && !run.pc.Goes {
		words.GoesTo = core.ContinueGoesTo(card, run.rowID)
	}
	part, note := continueSays(run.pc, words)
	if len(prep.keys) > 0 {
		from := a.State.PlaceName(a.placeOfPane(run.caller))
		note = joinNonEmpty("\n\n", note, core.KeysStayedWords(prep.keys, from, side.keys.Name)+".")
		if !run.pc.Moves {
			if _, own, ok := a.worktreeOf(run.pc.From); ok {
				a.sayKeysStayed(now, "Started "+a.callerAgentName(run.caller)+" in "+target.DisplayName()+" on "+side.keys.Name, prep.keys, side.keys, own)
			}
		}
	}
	wake := core.MoveWakeOf(run.pc)
	if side.startStep != "" {
		detail := ""
		if prep.conversation > 0 {
			detail = "with its conversation · " + remenv.MB(prep.conversation)
		}
		_ = a.Dispatch(now, core.ContinueGoing{PaneID: run.caller, Words: side.startStep, Step: side.startStep, Detail: detail, Wait: run.startWait, Who: run.startWho})
	}
	front := paneInFront(a.State, run.caller)
	if a.moveCut(run, "started", false) {
		return
	}
	a.stageCarried(run.pc.Session, prep.exported)
	err = a.Dispatch(now, core.OpenContinue{PaneID: run.caller, Dir: prep.forkDir, Message: part, Note: note, Wake: wake, Images: run.pc.Images, Title: run.title})
	a.unstageCarried(run.pc.Session, a.continuePaneOf(run.caller))
	if err != nil {
		a.continueFailed(run, err)
		return
	}
	if err := a.setMovePhase(run, core.MoveStarted); err != nil {
		a.continueFailed(run, savedStateErr{err})
		return
	}
	if prep.thereHead != "" {
		a.markMadeFor(run, run.pc.WorktreeID, prep.thereHead)
	}
	if a.moveCut(run, "started", true) {
		return
	}
	_, _, p, _ := a.State.MovePane(run.caller)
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

func (a *App) forkTook(now time.Time, run *continueRun) {
	if run.took {
		return
	}
	run.took = true
	_ = a.Dispatch(now, core.ForkTook{PaneID: run.caller})
}

func (a *App) tickContinues(now time.Time) {
	for _, run := range a.continues {
		if run.pane == "" || run.taking || run.ended || run.cut {
			continue
		}
		name := a.callerAgentName(run.caller)
		if cs := a.remEnvsState().cancelled[run.pane]; cs != nil {
			delete(a.remEnvsState().cancelled, run.pane)
			a.continueFailed(run, cs)
			continue
		}
		_, _, p, ok := a.State.Pane(run.pane)
		switch {
		case !ok:
			a.continueFailed(run, fmt.Errorf("its tab in %s closed before it ran", run.pc.Name))
			continue
		case p.StartError != "":
			a.continueFailed(run, &endedAtOnce{sentence: p.StartError, output: p.StartErrorOutput})
			continue
		case p.Sandbox.Phase == core.PhaseBlocked:
			a.continueFailed(run, sandboxDidntStart(p.Sandbox))
			continue
		case p.Sandbox.Phase == core.PhaseNeedsGrant && run.pc.Moves && !run.grantSaid && run.startStep != "":
			run.grantSaid = true
			_ = a.Dispatch(now, core.ContinueGoing{PaneID: run.caller, Words: run.startStep, Step: run.startStep, Detail: MoveGrantWords(a.State.PlaceName(a.placeOfPane(run.pane))), Wait: run.startWait, Who: run.startWho})
			continue
		case run.grantSaid && p.Sandbox.Phase != core.PhaseNeedsGrant:
			run.grantSaid = false
			_ = a.Dispatch(now, core.ContinueGoing{PaneID: run.caller, Words: run.startStep, Step: run.startStep, Wait: run.startWait, Who: run.startWho})
		}
		if p.Starting.WaitsForSignIn() {
			a.continueRuns(run)
			continue
		}
		s, ok := a.sessions.lookup(run.pane)
		if !ok || !s.live() {
			continue
		}
		if _, wt, _, _ := a.State.Pane(run.pane); wt.RemEnv != "" && p.Starting.Active() {
			continue
		}
		if !run.runsSaid && run.pc.Moves {
			run.runsSaid = true
			a.logMove(run, "runs there: it takes typing", nil)
		}
		if code, exited := s.exitCode(); exited {
			screen := s.screen()
			why := fmt.Sprintf("%s ended at once with exit code %d", name, code)
			ended := &endedAtOnce{sentence: why, output: screen}
			if line := said.Why(screen); line != "" {
				ended.said = name + " said: " + line
			}
			a.continueFailed(run, ended)
			continue
		}
		if run.pc.Fork && s.shown() {
			a.forkTook(now, run)
		}
		a.stoppedFor(now, run)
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
		if s, found := a.sessions.lookup(run.pane); found {
			if w := s.started.Add(a.continueGrace()); !ok || w.Before(t) {
				t, ok = w, true
			}
		}
	}
	return t, ok
}

func (a *App) continueRuns(run *continueRun) {
	if run.cancelled {
		a.continueFailed(run, errStartCancelled)
		return
	}
	if a.moveCut(run, "leaving", false) {
		return
	}
	var saved func() error
	if run.pc.Moves {
		if err := a.setMovePhase(run, core.MoveLeaving); err != nil {
			run.pc.Phase = core.MoveStarted
			a.continueFailed(run, savedStateErr{err})
			return
		}
		saved = a.flushSynced()
	}
	run.taking = true
	if a.moveCut(run, "leaving", true) {
		return
	}
	m, copied := run.move, run.copied
	a.background(func() {
		if saved != nil {
			if err := saved(); err != nil {
				a.post(func() {
					a.leavingUnsaved(err,
						func() { a.moveRecordSaid(run, "back to started", a.setMovePhase(run, core.MoveStarted)) },
						func() { a.moveRecordSaid(run, "forward to leaving", a.setMovePhase(run, core.MoveLeaving)) },
						func(err error) {
							run.taking = false
							a.continueFailed(run, err)
						},
						func(why error) {
							a.logMove(run, "unsaved, left to the next start", why)
							name := cmp.Or(run.agent, a.callerAgentName(run.caller))
							from := core.ThisMac
							if _, src, ok := a.worktreeOf(run.pc.From); ok {
								from = a.State.PlaceName(src.RemEnv)
							}
							to := a.State.PlaceName(run.ask.remEnv)
							a.apply(a.now(), core.AddNotice{Notice: core.Notice{
								Title: core.MoveFailedTitle(name, to, true),
								Body:  core.MoveUnsavedStuckWords(said.Of(why), name, from, to)}})
						})
				})
				return
			}
		}
		var kept []string
		var err error
		if copied {
			kept, err = m.TakeOut(context.Background())
		}
		a.post(func() {
			if a.moveCut(run, "taken", false) {
				return
			}
			a.continueWent(run, kept, err)
		})
	})
}

func (a *App) continueWent(run *continueRun, kept []string, err error) {
	if run.pc.Fork {
		a.forkWent(run)
		return
	}
	now := a.now()
	files := 0
	if run.copied {
		files = len(run.move.Paths)
	}
	run.result = a.moveResult(run, files, now)
	_, tabClosed := a.State.AgentMoveOf(run.caller)
	tabClosed = tabClosed && run.pc.Moves && run.pc.Goes
	if tabClosed {
		a.movedClosedTab(now, run.caller)
	}
	a.continueOver(run)
	a.countMoved(run, nil)
	run.left, run.leftErr = kept, err
	run.ended1(nil)
	a.refreshChanges(run.pc.WorktreeID)
	var moved []string
	if run.copied {
		moved = slices.DeleteFunc(slices.Clone(run.move.Paths), func(p string) bool { return slices.Contains(kept, p) })
	}
	if _, own, _, ok := a.State.Pane(run.caller); ok {
		a.refreshChanges(own.ID)
		if run.copied && !a.takesItsPlace(run) {
			a.apply(now, core.FinishMove{From: own.ID, To: run.pc.WorktreeID, Paths: moved})
		}
	}
	went := core.ContinueWentWords(a.callerAgentName(run.caller), run.pc.Name, run.pc.Goes)
	if run.pc.Moves {
		went = "Moved " + cmp.Or(run.agent, a.callerAgentName(run.caller)) + " to " + a.movedTo(run)
	}
	tail := leftTail(kept, err)
	if wt, ok := a.State.Worktree(run.pc.WorktreeID); ok {
		key := filepath.Clean(core.PlacePath(wt.Path))
		if why := a.madeBeside[key]; why != "" {
			if run.pc.Moves && run.result.Opening != "" {
				run.result.Opening += ". " + strings.TrimSuffix(why, ".")
			} else {
				tail = " " + why + tail
			}
			delete(a.madeBeside, key)
		}
	}
	out := map[string]string{"worktree": string(run.pc.WorktreeID), "branch": run.pc.Name}
	var open core.Command
	if ag, ok := a.State.AgentForPane(run.pane); ok {
		out["agent"] = string(ag.ID)
		open = core.FocusAgent{ID: ag.ID}
	}
	front := paneInFront(a.State, run.caller)
	var closedEnd core.Notice
	closedTab := false
	if run.pc.Goes {
		if tabClosed {
			closedEnd, closedTab = a.closedMoveEnd(now, run.pane, cmp.Or(run.agent, a.callerAgentName(run.caller)), a.movedTo(run), tail)
		} else {
			a.callerWentOn(now, run)
		}
	} else {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if closedTab {
		run.endNotice = closedEnd
		a.apply(now, core.AddNotice{Notice: closedEnd})
	} else if (!run.opened || front) && !a.takesItsPlace(run) {
		n := core.Notice{Title: went, Body: core.ContinueWithWords(files, run.pc.Goes) + tail, Info: true, Until: now.Add(DoneNoticeFor), Row: run.rowID}
		if open != nil {
			n.Open, n.OpenLabel = open, "Show Tab"
		}
		if run.pc.Moves {
			n.Body = core.MoveAskedLead(run.pc.Since, now) + run.result.Opening + tail
			n.Progress, n.Open, n.OpenLabel = run.result.Took, nil, ""
			if run.result.Open != nil {
				n.Open, n.OpenLabel = run.result.Open, "Show Tab"
			}
		}
		a.apply(now, core.AddNotice{Notice: n})
	}
	if run.done != nil {
		a.continueDone(run)(rowResult{Note: went + core.ContinueBroughtWords(moved) + tail, Out: out})
	}
	if run.pc.Moves {
		a.moveWent(now, run)
		a.moveCut(run, "placed", true)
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
			n.Open, n.OpenLabel = open, "Show Tab"
		}
		a.apply(now, core.AddNotice{Notice: n})
	}
	if run.done != nil {
		a.continueDone(run)(rowResult{Note: went + " in " + run.pc.Name, Out: out})
	}
}

type endedAtOnce struct {
	sentence, said, output string
}

func (e *endedAtOnce) Error() string {
	if e.said == "" {
		return e.sentence
	}
	return e.sentence + ". " + e.said
}

func sandboxDidntStart(sb core.PaneSandbox) error {
	if sb.Problem == "" {
		return errors.New("its sandbox didn't start")
	}
	f := remenv.FailedOfWords(sb.Problem)
	f.Output = sb.Log
	return f
}

func failedWords(err error) (sentence, line, output string) {
	var e *endedAtOnce
	if errors.As(err, &e) {
		return e.sentence, e.said, e.output
	}
	var f *remenv.Failed
	if errors.As(err, &f) && f.Sentence != "" && f.Said() != "" && f.Error() == err.Error() {
		return f.Sentence, f.Said(), f.Output
	}
	return shortWords(err), "", ""
}

func thenWhy(who, why string) string {
	why = strings.TrimSuffix(why, ".")
	if bentosSentence(why) {
		return who + ". " + why
	}
	return who + ": " + why
}

func withSaid(n core.Notice, line, output string) core.Notice {
	if line != "" {
		n.Body += " " + strings.TrimSuffix(line, ".") + "."
	}
	if output != "" {
		n.Progress = &core.NoticeProgress{Output: output}
	}
	return n
}

func saidAfter(why error, line string) error {
	if line == "" {
		return why
	}
	return fmt.Errorf("%w %s", why, strings.TrimSuffix(line, "."))
}

func (a *App) continueFailed(run *continueRun, err error) {
	now := a.now()
	if run.ended {
		return
	}
	if run.pc.Moves && (run.taking || run.pc.Phase.Left()) {
		a.logMove(run, "failed after leaving", err)
		return
	}
	a.countMoved(run, err)
	var stopped *cancelledStart
	if run.starting && !errors.As(err, &stopped) {
		a.apply(now, core.ContinueStopped{PaneID: run.caller, Why: stepWhy(err), Cancelled: errors.Is(err, errStartCancelled)})
	}
	run.ended1(err)
	a.continueOver(run)
	alongWhy := err
	if errors.Is(err, errStartCancelled) || errors.As(err, new(*cancelledStart)) {
		alongWhy = nil
	}
	a.releaseAlong(now, run.caller, alongWhy)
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
	if !run.pc.Moves {
		a.takeCopyBack(run)
	}
	name := cmp.Or(run.agent, a.callerAgentName(run.caller))
	var cs *cancelledStart
	if errors.As(err, &cs) {
		a.startCancelledWords(run, name, cs)
		return
	}
	if run.pc.Fork {
		a.forkFailed(run, name, err)
		return
	}
	if run.pc.Moves {
		a.moveFailed(now, run, name, err)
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
	sentence, line, output := failedWords(err)
	words := fmt.Sprintf("%s. Nothing moved: the uncommitted files are where they were, %s stays as it is, and %s.", thenWhy(who, sentence), run.pc.Name, stays)
	why := errors.New(words)
	if run.starting {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if run.done != nil {
		a.continueDone(run).onErr(saidAfter(why, line))
		return
	}
	a.apply(now, core.AddNotice{Notice: withSaid(core.Notice{Title: core.MoveFailedTitle(name, a.continueTo(run), run.pc.Goes), Body: sentenceCase(words)}, line, output)})
}

func (a *App) startCancelledWords(run *continueRun, name string, cs *cancelledStart) {
	now := a.now()
	if run.starting {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if run.done != nil {
		a.continueDone(run).onErr(fmt.Errorf("%s. %s here is as it was.", remenv.Capital(strings.TrimSuffix(cs.Error(), ".")), name))
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Cancelled: nothing runs on " + cs.remEnv, Body: strings.TrimPrefix(cs.Sentence(), "Cancelled. ") + " " + name + " here is as it was.", Info: true}})
}

func (a *App) forkFailed(run *continueRun, name string, err error) {
	now := a.now()
	sentence, line, output := failedWords(err)
	words := fmt.Sprintf("%s. %s stays as it is.", thenWhy("the fork of "+name+" didn't start", sentence), name)
	why := errors.New(words)
	if run.starting {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if run.done != nil {
		a.continueDone(run).onErr(saidAfter(why, line))
		return
	}
	a.apply(now, core.AddNotice{Notice: withSaid(core.Notice{Title: "Fork Conversation stopped", Body: sentenceCase(words)}, line, output)})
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
					Body: "Taking the copy back out of " + run.pc.Name + " failed. " + gitSaid("", err) + " Nothing is lost: " + strings.Join(m.Paths, ", ") + " are in both."}})
			case len(kept) > 0:
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Some files are in both worktrees",
					Body: strings.Join(kept, ", ") + " changed in " + run.pc.Name + " before its start stopped, so taking the copy back would lose that version. Nothing is lost: they are in both."}})
			}
		})
	})
}

func (a *App) forkCarry(sp core.Space, id string, kind core.AgentKind, from, to core.Sandbox) (carryPlan, bool, error) {
	if facts, _ := core.FactsOf(kind); facts.CarriedByExport {
		return carryPlan{}, false, nil
	}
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

type remEnvFrom struct {
	remEnv core.RemEnv
	copy   remEnvCopy
	macDir string
	ref    string
}

func (r *continueRun) ended1(err error) {
	if f := r.after; f != nil {
		r.after = nil
		f(err)
	}
}

func (a *App) ConversationSize(pane core.ID) int64 {
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return 0
	}
	return a.conversationSize(p)
}

func (a *App) conversationSize(p core.Pane) int64 {
	f := a.macTranscript(p.SessionID)
	if f == "" {
		return 0
	}
	info, err := a.Files.Stat(f)
	if err != nil {
		return 0
	}
	return info.Size()
}

func randomRunID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func continueSays(pc core.PendingContinue, words core.ContinueWords) (part, note string) {
	part, note = strings.TrimSpace(pc.Part), core.ContinueNote(words)
	if pc.Moves {
		return "", joinNonEmpty("\n\n", part, note)
	}
	return part, note
}

func (a *App) continueTo(run *continueRun) string {
	if _, own, _, ok := a.State.Pane(run.caller); ok && own.RemEnv != run.ask.remEnv {
		return a.State.PlaceName(run.ask.remEnv)
	}
	return cmp.Or(run.name, run.pc.Name)
}

func (a *App) moveResult(run *continueRun, files int, now time.Time) core.MoveResult {
	if !run.pc.Moves || run.pc.Along != "" {
		return core.MoveResult{}
	}
	from := core.ThisMac
	if _, own, ok := a.worktreeOf(run.pc.From); ok {
		from = a.State.PlaceName(own.RemEnv)
	}
	pc := run.pc
	if _, _, p, ok := a.State.Pane(run.caller); ok && p.ContinueNext != nil {
		pc = *p.ContinueNext
	}
	res := core.MoveResult{Opening: core.MoveResultOpening(from, files, pc.Fresh() || run.pc.Fresh(), pc.Cut || run.pc.Cut),
		Took: core.MoveResultProgress(pc.Steps, pc.ClockSince(), now)}
	if res.Took != nil {
		res.Took.Waited = core.MoveTurnWait(pc.Steps, pc.ClockSince(), now)
		if w := core.MoveWaitedWords(res.Took.Waited, res.Took.Total(now)); w != "" {
			res.Opening += " · " + w
		}
	}
	if ag, ok := a.State.AgentForPane(run.pane); ok && !paneInFront(a.State, run.pane) {
		res.Open = core.FocusAgent{ID: ag.ID}
	}
	return res
}

func withMoveResult(n core.Notice, r core.MoveResult) core.Notice {
	if r.Opening != "" {
		n.Body = r.Opening + ". " + n.Body
	}
	if r.Took != nil {
		took := *r.Took
		took.Steps = slices.Clone(r.Took.Steps)
		n.Progress = &took
	}
	if r.Open != nil {
		n.Open, n.OpenLabel = r.Open, "Show Tab"
	}
	return n
}

func (a *App) callerWent(now time.Time, pane core.ID, moves bool) {
	if moves {
		a.moveEndsJoined(pane)
	}
	_ = a.Dispatch(now, core.AgentWentOn{PaneID: pane})
}

func (a *App) movedClosedTab(now time.Time, pane core.ID) {
	a.moveEndsJoined(pane)
	_ = a.Dispatch(now, core.AgentMoveEnded{PaneID: pane, Settled: true})
}

func (a *App) moveEndsJoined(pane core.ID) {
	if pt, ok := a.remEnvsState().paneTerms[pane]; ok && pt.joined {
		pt.joined = false
		a.remEnvsState().paneTerms[pane] = pt
	}
}

func (a *App) moveRepoAt(sp core.Space, remEnv core.ID, branch string) (string, placeForm) {
	h, remote := a.State.RemEnv(remEnv)
	if !remote {
		if sp.Path == "" {
			return "", nil
		}
		return expandHome(a.Files, sp.Path), asListed
	}
	if len(sp.Worktrees) == 0 {
		return "", nil
	}
	repo, _, err := remEnvWorktreeDirs(h, sp.Worktrees[0].Path, branch)
	if err != nil {
		return "", nil
	}
	return remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), remEnvForm(h.ID)
}

func besideBase(to, own string) string {
	if n, ok := strings.CutPrefix(to, own+"-"); ok && own != "" {
		if _, err := strconv.Atoi(n); err == nil {
			return own
		}
	}
	return to
}

func refusedWhole(n *core.Notice, output string) {
	if slices.ContainsFunc(n.Actions, func(x core.NoticeAction) bool { return x.Label == "Remove the Worktree" }) {
		return
	}
	at := strings.Index(n.Body, "git said: ")
	if at < 0 {
		return
	}
	var lines []string
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		if len(lines) == 0 && !strings.HasPrefix(l, "fatal: ") && !strings.HasPrefix(l, "error: ") {
			continue
		}
		if l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > 1 {
		said := strings.Join(lines, " ")
		rest := n.Body[at+len("git said: "):]
		first := strings.TrimSuffix(strings.TrimSuffix(lines[0], "."), ";")
		if strings.HasPrefix(rest, first) {
			after := strings.TrimLeft(rest[len(first):], ";.")
			n.Body = n.Body[:at] + "git said: " + strings.TrimSuffix(said, ".") + "." + after
		}
	}
	if !strings.Contains(n.Body, "nothing was moved") {
		n.Body = strings.TrimSuffix(strings.TrimSpace(n.Body), ".") + ": nothing was moved."
	}
}
