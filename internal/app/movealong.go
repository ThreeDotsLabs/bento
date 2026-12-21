package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type alongEnd struct {
	agent         string
	removeThere   bool
	keepIfIgnored bool
	ignored       []string
	own           bool
	to            core.ID
	result        core.MoveResult
	move          core.ID
	after         func(error)
	left          int
	holds         bool
	stay          core.StayedStay
}

func (a *App) putAlong(now time.Time, run *continueRun) error {
	lead := run.caller
	var put []core.ID
	for _, pane := range run.ask.along {
		_, own, _, ok := a.State.Pane(pane)
		if !ok {
			continue
		}
		pc := core.PendingContinue{WorktreeID: run.target, Goes: true, Moves: true, From: own.ID, Along: lead, Part: run.ask.pc.Part,
			RemoveThere: run.ask.pc.RemoveThere, Shells: run.ask.pc.Shells, Now: run.ask.pc.Now}
		if err := a.Dispatch(now, core.WaitToContinue{PaneID: pane, Continue: pc}); err != nil {
			for _, p := range put {
				_ = a.Dispatch(now, core.CancelContinue{PaneID: p})
			}
			return fmt.Errorf("%s can't go along: %w", a.callerAgentName(pane), err)
		}
		put = append(put, pane)
	}
	return nil
}

func (a *App) alongOf(lead core.ID) []core.ID {
	if lead == "" {
		return nil
	}
	var out []core.ID
	for _, ag := range a.State.Agents {
		if _, _, p, ok := a.State.Pane(ag.PaneID); ok && p.ContinueNext != nil && p.ContinueNext.Along == lead {
			out = append(out, ag.PaneID)
		}
	}
	return out
}

func (a *App) holdAlong(run *continueRun, ev core.ContinueRequested) bool {
	if lead := ev.Continue.Along; lead != "" {
		if run.alongGo {
			return false
		}
		if a.continues[lead] == nil && a.leadThere(ev.Continue) || a.stayedJoins(ev.PaneID, ev.Continue) {
			run.target, run.existing, run.alongGo = ev.Continue.WorktreeID, true, true
			return false
		}
		run.agent = cmp.Or(run.agent, a.callerAgentName(run.caller))
		if leadRun := a.continues[lead]; leadRun != nil && leadRun.waitsAlong != nil {
			a.alongReady(leadRun)
		}
		return true
	}
	if len(run.ask.along) == 0 || a.allAlongHeld(run.caller) {
		return false
	}
	held := ev
	run.waitsAlong = &held
	return true
}

func (a *App) allAlongHeld(lead core.ID) bool {
	for _, pane := range a.alongOf(lead) {
		if _, _, p, _ := a.State.Pane(pane); !p.ContinueNext.Starting {
			return false
		}
	}
	return true
}

func (a *App) alongReady(lead *continueRun) {
	if lead.waitsAlong == nil || !a.allAlongHeld(lead.caller) {
		return
	}
	ev := *lead.waitsAlong
	lead.waitsAlong = nil
	a.runContinue(a.now(), ev)
}

func (a *App) startAlong(now time.Time, lead *continueRun, from core.ID, own bool) bool {
	panes := a.alongOf(lead.caller)
	if len(panes) == 0 {
		return false
	}
	_, target, _ := a.worktreeOf(lead.pc.WorktreeID)
	if a.alongEnds == nil {
		a.alongEnds = map[core.ID]alongEnd{}
	}
	a.alongEnds[from] = alongEnd{agent: cmp.Or(lead.agent, string(core.AgentClaude)), removeThere: lead.pc.RemoveThere, ignored: slices.Clone(lead.pc.Ignored), own: own, to: target.ID,
		after: lead.ask.alongAfter, left: len(panes), result: lead.result, move: lead.pc.ID}
	for _, pane := range panes {
		_, _, p, ok := a.State.Pane(pane)
		if !ok || p.ContinueNext == nil {
			continue
		}
		pc := *p.ContinueNext
		run := a.continues[pane]
		if run == nil {
			run = &continueRun{caller: pane, agent: a.callerAgentName(pane)}
			if a.continues == nil {
				a.continues = map[core.ID]*continueRun{}
			}
			a.continues[pane] = run
		}
		run.target, run.existing, run.alongGo, run.name = pc.WorktreeID, true, true, target.DisplayName()
		run.route, run.began, run.actor = a.routeOf(pane, target.RemEnv), now, cmp.Or(a.actor, analytics.Bento)
		a.runContinue(now, core.ContinueRequested{PaneID: pane, Continue: pc})
	}
	return true
}

func (a *App) alongWent(now time.Time, run *continueRun) {
	_, from, ok := a.worktreeOf(run.pc.From)
	if !ok {
		return
	}
	end, found := a.alongEnds[from.ID]
	if !found {
		_, target, ok := a.worktreeOf(run.pc.WorktreeID)
		if !ok {
			return
		}
		end = alongEnd{agent: cmp.Or(run.agent, string(core.AgentClaude)), removeThere: run.pc.RemoveThere, keepIfIgnored: run.pc.KeepIfIgnored, ignored: slices.Clone(run.pc.Ignored), to: target.ID, left: 1, move: run.pc.ID,
			own: target.Branch == from.Branch && target.RemEnv != from.RemEnv}
		if a.alongEnds == nil {
			a.alongEnds = map[core.ID]alongEnd{}
		}
	}
	if end.left--; end.left <= 0 && end.after != nil {
		end.after(nil)
		end.after = nil
	}
	_, target, _ := a.worktreeOf(end.to)
	to := a.State.PlaceName(target.RemEnv)
	took := ""
	if run.joinTook.took {
		took = core.StayedTookWords(run.joinTook.n, a.State.PlaceName(from.RemEnv), target.DisplayName(), to)
	}
	if run.joinTook.stay.Kind != "" {
		end.stay = run.joinTook.stay
	}
	sayTook := func() {
		if took != "" {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Moved " + cmp.Or(run.agent, end.agent) + " to " + to, Info: true, Until: now.Add(DoneNoticeFor),
				Body: took + "."}})
			took = ""
		}
	}
	if len(run.differ) > 0 {
		a.sayDiffer(now, "Moved "+cmp.Or(run.agent, end.agent)+" to "+to, run.differ, to, from)
		end.holds = true
	}
	if len(run.keys) > 0 {
		a.sayKeysStayed(now, "Moved "+cmp.Or(run.agent, end.agent)+" to "+to, run.keys, a.State.WorktreePlace(target), from)
		end.holds = true
	}
	if len(run.left) > 0 || run.leftErr != nil {
		end.holds = true
	}
	a.alongEnds[from.ID] = end
	if slices.ContainsFunc(from.Tabs, func(t core.Tab) bool { return t.Kind() == core.PaneAgent }) {
		sayTook()
		return
	}
	delete(a.alongEnds, from.ID)
	if end.holds {
		sayTook()
		return
	}
	if took != "" {
		end.result.Opening = joinNonEmpty("; ", end.result.Opening, took)
	}
	agent, id, dir := cmp.Or(run.agent, end.agent), from.ID, expandHome(a.Files, from.Path)
	tdir := ""
	if target.ID != "" {
		tdir = expandHome(a.Files, target.Path)
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		dirty, err := a.dirtyPaths(ctx, dir)
		commits := 0
		if err == nil && tdir != "" {
			n, cerr := a.commitsNotThere(ctx, a.gitAt(dir), a.gitAt(tdir))
			switch {
			case len(dirty) == 0:
				commits, err = n, cerr
			case cerr == nil:
				commits = n
			}
		}
		var stays []string
		if err == nil && commits > 0 {
			stays, _ = a.ignoredStayed(ctx, dir, end.ignored)
		}
		a.post(func() { a.alongFolderEnds(id, end, agent, to, dirty, commits, stays, err) })
	})
}

func (a *App) alongTakes(changed, dirty []string, src, dst string) (take, differ []string, err error) {
	for _, p := range changed {
		if !slices.Contains(dirty, p) {
			take = append(take, p)
			continue
		}
		same, err := a.sameFileAt(src, dst, p)
		if err != nil {
			return nil, nil, err
		}
		if !same {
			differ = append(differ, p)
		}
	}
	return take, differ, nil
}

func (a *App) sameFileAt(src, dst, rel string) (bool, error) {
	bx, errX := files.ReadUnder(a.Files, src, rel, gitdiff.MaxShownFile)
	by, errY := files.ReadUnder(a.Files, dst, rel, gitdiff.MaxShownFile)
	switch {
	case errors.Is(errX, fs.ErrNotExist) && errors.Is(errY, fs.ErrNotExist):
		return true, nil
	case errors.Is(errX, fs.ErrNotExist) || errors.Is(errY, fs.ErrNotExist):
		return false, nil
	case errX != nil:
		return false, errX
	case errY != nil:
		return false, errY
	}
	return bytes.Equal(bx, by), nil
}

func (a *App) alongFolderEnds(id core.ID, end alongEnd, agent, to string, dirty []string, commits int, stays []string, err error) {
	now := a.now()
	_, from, ok := a.worktreeOf(id)
	if !ok {
		return
	}
	place := a.State.PlaceName(from.RemEnv)
	switch {
	case err != nil:
		a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: "Moved " + agent + " to " + to, WorktreeID: from.ID,
			Body: "bento couldn't read the old folder on " + place + " (" + gitSaid("", err) + "): it stays as it is.",
			Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Files"}, end.result)})
		return
	case len(dirty) > 0 && commits > 0:
		_, target, _ := a.worktreeOf(end.to)
		a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: "Moved " + agent + " to " + to, WorktreeID: from.ID,
			Body: end.keptWords(place, len(dirty), commits, stays, target.DisplayName(), to, from.Branch,
				core.StayedFilesAndCommitsWords(place, len(dirty), from.Branch, commits, target.DisplayName(), to)+core.AndIgnoredIn(stays)+"."),
			Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Files"}, end.result)})
		return
	case len(dirty) > 0:
		a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: "Moved " + agent + " to " + to, WorktreeID: from.ID,
			Body: "The old folder on " + place + " wasn't moved to bento's trash: " + plural(len(dirty), "uncommitted file is", "uncommitted files are") + " in it that the move didn't take. Show Files lists them.",
			Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Files"}, end.result)})
		return
	case commits > 0:
		_, target, _ := a.worktreeOf(end.to)
		a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: "Moved " + agent + " to " + to, WorktreeID: from.ID,
			Body: end.keptWords(place, 0, commits, stays, target.DisplayName(), to, from.Branch,
				core.StayedCommitsWords(from.Branch, place, commits, target.DisplayName(), to)+core.AndIgnoredIn(stays)+"."),
			Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Worktree"}, end.result)})
		return
	}
	for _, tab := range from.Tabs {
		for _, p := range tab.Panes {
			a.moveEndsJoined(p.ID)
		}
		_ = a.Dispatch(now, core.CloseTab{ID: tab.ID, Now: true, KeepWorktree: true})
	}
	_, from, _ = a.worktreeOf(from.ID)
	_, target, _ := a.worktreeOf(end.to)
	switch {
	case end.own && end.removeThere:
		a.askFolderAside(now, core.SetFolderAside{WorktreeID: from.ID, Agent: end.agent, To: target.RemEnv, Result: end.result, Ignored: end.ignored, Move: end.move, KeepIfIgnored: end.keepIfIgnored}, from)
	case end.removeThere:
		_ = a.RemoveAfterMove(now, from.ID, "by the move to "+to, false, end.to)
		a.sayOpening(now, agent, to, end.result)
	case end.own:
		a.leaveFolder(from, end.agent, to, end.result, core.Notice{}, nil)
	default:
		a.sayOpening(now, agent, to, end.result)
	}
}

func (a *App) sayOpening(now time.Time, agent, to string, r core.MoveResult) {
	if r.Opening == "" {
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Moved " + agent + " to " + to, Info: true, Until: now.Add(DoneNoticeFor), Body: r.Opening + "."}})
}

func (e alongEnd) keptWords(place string, files, commits int, stays []string, worktree, to, branch, before string) string {
	if e.stay.Kind == "" {
		return before
	}
	return core.StayedKeptWords(place, files, commits, stays, e.stay.Words(worktree, to, branch))
}

func (a *App) releaseAlong(now time.Time, lead core.ID, why error) {
	for _, pane := range a.alongOf(lead) {
		_, _, p, _ := a.State.Pane(pane)
		cut, to := p.ContinueNext.Cut, core.ID("")
		if _, target, ok := a.worktreeOf(p.ContinueNext.WorktreeID); ok {
			to = target.RemEnv
		}
		if p.ContinueNext.Starting {
			_ = a.Dispatch(now, core.ContinueEnded{PaneID: pane})
		} else {
			_ = a.Dispatch(now, core.CancelContinue{PaneID: pane})
		}
		if run := a.continues[pane]; run != nil {
			a.continueOver(run)
		}
		if cut && why != nil {
			a.moveCutAlone(now, pane, to, why)
		}
	}
}

func (a *App) leadThere(pc core.PendingContinue) bool {
	return slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.WorktreeID == pc.WorktreeID })
}

func (a *App) alongFailed(now time.Time, run *continueRun, name string, err error) {
	where := core.ThisMac
	if _, own, _, ok := a.State.Pane(run.caller); ok {
		where = a.State.PlaceName(own.RemEnv)
	}
	why := strings.TrimSuffix(said.Of(err), ".")
	if errors.Is(err, errStartCancelled) {
		why = "cancelled"
	}
	if _, from, ok := a.worktreeOf(run.pc.From); ok {
		if end, found := a.alongEnds[from.ID]; found && end.after != nil {
			end.after(fmt.Errorf("%s: %w", name, err))
			end.after = nil
			a.alongEnds[from.ID] = end
		}
	}
	to := a.State.PlaceName(run.ask.remEnv)
	if _, target, ok := a.worktreeOf(run.pc.WorktreeID); ok {
		to = a.State.PlaceName(target.RemEnv)
	}
	n := core.Notice{Title: core.MoveFailedTitle(name, to, true) + " along with its worktree",
		Body: sentenceCase(why) + ". " + name + " goes on on " + where + " in the old folder, which stays there until it goes too."}
	if errors.Is(err, errStartCancelled) {
		n.Title, n.Info = "Cancelled the move of "+name+" along with its worktree", true
		n.Body = name + " goes on on " + where + " in the old folder, which stays there until it goes too."
	}
	if run.joinTook.took {
		_, target, _ := a.worktreeOf(run.pc.WorktreeID)
		n.Body += " " + core.StayedTookWords(run.joinTook.n, where, target.DisplayName(), to) + " already."
	}
	if run.pc.WorktreeID != "" && (a.leadThere(run.pc) || a.stayedJoins(run.caller, run.pc)) {
		again := run.pc
		again.Steps = nil
		n.Actions = []core.NoticeAction{{Label: "Retry", Cmd: core.WaitToContinue{PaneID: run.caller, Continue: again}}}
		a.markStayed(now, run.caller, again)
	}
	if run.pc.Cut && !errors.Is(err, errStartCancelled) {
		n = a.moveCutNotice(n, run.caller, to, where)
	}
	a.apply(now, core.AddNotice{Notice: n})
}

func (a *App) stayedJoins(pane core.ID, pc core.PendingContinue) bool {
	st, ok := a.State.Stayed(pane)
	return ok && pc.Along != "" && st.Worktree == pc.WorktreeID
}

func (a *App) markStayed(now time.Time, pane core.ID, pc core.PendingContinue) {
	m := core.Stayed{WorktreeID: pc.WorktreeID, Lead: pc.Along, RemoveThere: pc.RemoveThere, Shells: pc.Shells, Ignored: slices.Clone(pc.Ignored)}
	if m.Lead == pane {
		m.Lead = ""
	}
	if err := a.Dispatch(now, core.MarkStayed{PaneID: pane, Stayed: m}); err != nil {
		a.logMove(&continueRun{caller: pane, pc: pc}, "stayed: not marked", err)
	}
}

func (a *App) takeAlongNew(now time.Time) {
	for lead, run := range a.continues {
		if run.ended || run.pane != "" || !run.ask.pc.Moves || run.ask.pc.Along != "" || run.target == "" {
			continue
		}
		_, _, lp, ok := a.State.Pane(lead)
		if !ok || lp.ContinueNext == nil || lp.ContinueNext.Along != "" || lp.ContinueNext.Starting && run.waitsAlong == nil {
			continue
		}
		from := lp.ContinueNext.From
		for _, ag := range a.State.Agents {
			if ag.WorktreeID != from || ag.PaneID == lead {
				continue
			}
			if _, _, p, ok := a.State.Pane(ag.PaneID); !ok || p.ContinueNext != nil || a.launchReading[ag.PaneID] {
				continue
			}
			pc := core.PendingContinue{WorktreeID: run.target, Goes: true, Moves: true, From: from, Along: lead, Part: run.ask.pc.Part,
				RemoveThere: run.ask.pc.RemoveThere, Shells: run.ask.pc.Shells}
			if a.Dispatch(now, core.WaitToContinue{PaneID: ag.PaneID, Continue: pc}) == nil {
				run.ask.along = append(run.ask.along, ag.PaneID)
			}
		}
	}
}

func (a *App) alongCancelled(ev core.ContinueCancelled) {
	lead := ev.Continue.Along
	if run := a.continues[ev.PaneID]; run != nil {
		a.continueOver(run)
	}
	if leadRun := a.continues[lead]; leadRun != nil {
		a.continueFailed(leadRun, fmt.Errorf("%s stayed: a worktree moves with every agent in it", a.callerAgentName(ev.PaneID)))
		return
	}
	_ = a.Dispatch(a.now(), core.CancelContinue{PaneID: lead})
}
