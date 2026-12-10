package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) setMovePhase(run *continueRun, phase core.MovePhase) error {
	if !run.pc.Moves {
		return nil
	}
	run.pc.Phase = phase
	cmd := core.SetMovePhase{PaneID: run.caller, Move: run.pc.ID, Phase: phase}
	if phase == core.MoveStarted {
		cmd.Copied, cmd.Differ = []string{}, slices.Clone(run.differ)
		if run.copied {
			cmd.Copied = slices.Clone(run.move.Paths)
		}
		if cmd.Differ == nil {
			cmd.Differ = []string{}
		}
		run.pc.Copied, run.pc.Differ = cmd.Copied, cmd.Differ
		cmd.Keys, run.pc.Keys = slices.Clone(run.keys), slices.Clone(run.keys)
		cmd.Head, run.pc.Head = run.srcHead, run.srcHead
	}
	err := a.Dispatch(a.now(), cmd)
	if err != nil {
		err = fmt.Errorf("the move's %s couldn't be saved: %w", phase, err)
	}
	a.logMove(run, string(phase), err)
	return err
}

func (a *App) moveRecordSaid(run *continueRun, what string, err error) {
	if err == nil {
		return
	}
	a.logMove(run, what, err)
}

func (a *App) flushSynced() func() error {
	if s, ok := a.store.(interface {
		SaveSynced(*core.State) func() error
	}); ok {
		wait := s.SaveSynced(a.State)
		a.dirty, a.dirtyStatus = false, false
		return wait
	}
	err := a.store.Save(a.State)
	if err == nil {
		a.dirty, a.dirtyStatus = false, false
	}
	return func() error { return err }
}

func (a *App) flushSyncedPaced() func() error {
	next := a.savedAt.Add(min(SaveShare*a.saveCost, SaveMaxWait))
	now := a.now()
	if a.savedAt.IsZero() || !now.Before(next) {
		return a.flushSyncedNow()
	}
	ch := make(chan func() error, 1)
	a.pacedWaits = append(a.pacedWaits, ch)
	closing := a.closing
	if !a.pacedDue {
		a.pacedDue = true
		time.AfterFunc(next.Sub(now), func() {
			select {
			case a.changes.results <- a.flushPaced:
				if a.OnOutput != nil {
					a.OnOutput()
				}
			case <-closing.Done():
			}
		})
	}
	return func() error {
		select {
		case wait := <-ch:
			return wait()
		case <-closing.Done():
			return errors.New("bento closed before the state was saved")
		}
	}
}

func (a *App) flushPaced() {
	a.pacedDue = false
	if len(a.pacedWaits) == 0 {
		return
	}
	wait := sync.OnceValue(a.flushSyncedNow())
	for _, ch := range a.pacedWaits {
		ch <- wait
	}
	a.pacedWaits = nil
}

func (a *App) flushSyncedNow() func() error {
	start := time.Now()
	wait := a.flushSynced()
	a.saveCost = time.Since(start)
	a.savedAt = a.now()
	return wait
}

func (a *App) saveMoveWrote(ctx context.Context, wt, move core.ID, wrote []gitdiff.Wrote) error {
	rec := make([]core.MoveWrote, 0, len(wrote))
	for _, w := range wrote {
		rec = append(rec, core.MoveWrote{Path: w.Path, Sum: w.Sum, Tracked: w.Tracked, Written: w.Written, Found: w.Found})
	}
	waits := make(chan func() error, 1)
	a.post(func() {
		if err := a.Dispatch(a.now(), core.SetMoveWrote{WorktreeID: wt, Wrote: rec, Move: move}); err != nil {
			waits <- func() error { return err }
			return
		}
		waits <- a.flushSynced()
	})
	select {
	case wait := <-waits:
		if err := wait(); err != nil {
			return savedStateErr{err}
		}
		return nil
	case <-ctx.Done():
		return errStartCancelled
	}
}

func wroteOf(wt core.Worktree) []gitdiff.Wrote {
	out := make([]gitdiff.Wrote, 0, len(wt.MoveWrote))
	for _, w := range wt.MoveWrote {
		out = append(out, gitdiff.Wrote{Path: w.Path, Sum: w.Sum, Tracked: w.Tracked, Written: w.Written, Found: w.Found})
	}
	return out
}

func (a *App) forgetMoveWrote(ids ...core.ID) {
	for _, id := range ids {
		if _, wt, ok := a.worktreeOf(id); ok && wt.MoveWrote != nil {
			a.moveRecordSaid(&continueRun{pc: core.PendingContinue{WorktreeID: id, Moves: true}}, "forget what it wrote", a.Dispatch(a.now(), core.SetMoveWrote{WorktreeID: id}))
		}
	}
}

func (a *App) leavingUnsaved(err error, back, forward func(), undo func(error), stuck func(error)) {
	back()
	var ns interface{ WrittenNotSynced() bool }
	if !errors.As(err, &ns) || !ns.WrittenNotSynced() {
		undo(savedStateErr{err})
		return
	}
	wait := a.flushSynced()
	a.background(func() {
		again := wait()
		a.post(func() {
			if again != nil {
				forward()
				stuck(again)
				return
			}
			undo(savedStateErr{err})
		})
	})
}

type savedStateErr struct{ err error }

func (e savedStateErr) Error() string {
	return "bento couldn't save its state on this Mac (" + e.err.Error() + ")"
}

func (a *App) markMadeFor(run *continueRun, wt core.ID, head string) {
	if !run.ask.pc.Moves || run.existing || wt == "" {
		return
	}
	var from core.ID
	if _, src, ok := a.worktreeOf(run.ask.pc.From); ok {
		from = src.RemEnv
	}
	madeBranch := run.ask.madeBranch
	if _, w, ok := a.worktreeOf(wt); ok && w.MadeFor != nil && w.MadeFor.Move == run.ask.pc.ID {
		madeBranch = madeBranch || w.MadeFor.MadeBranch
	}
	a.moveRecordSaid(run, "mark the folder made", a.Dispatch(a.now(), core.MarkMadeFor{WorktreeID: wt, Mark: &core.MadeForMove{Pane: run.caller, From: from, Source: run.ask.pc.From, Head: head, Move: run.ask.pc.ID, MadeBranch: madeBranch}}))
}

func (a *App) remEnvOfWorktree(id core.ID) core.ID {
	if _, wt, ok := a.worktreeOf(id); ok {
		return wt.RemEnv
	}
	return ""
}

func (a *App) unmark(wt core.ID) {
	if _, w, ok := a.worktreeOf(wt); ok && w.MadeFor != nil {
		a.moveRecordSaid(&continueRun{pc: core.PendingContinue{WorktreeID: wt, Moves: true}}, "unmark the folder made", a.Dispatch(a.now(), core.MarkMadeFor{WorktreeID: wt}))
	}
}

type cleaned struct {
	removed bool
	stays   string
	path    string
	place   string
	made    bool
	why     string
	back    gitdiff.TakenBack
	from    string
}

func (c cleaned) holds() (string, bool) {
	if c.stays != "holds changes" || !c.made || c.ownStays() {
		return "", false
	}
	what, ok := strings.CutSuffix(strings.TrimSuffix(c.why, "."), " in it")
	return what, ok && what != ""
}

func (c cleaned) ownStays() bool { return c.back.Stays() }

func (c cleaned) changedWords() string {
	var parts []string
	if n := c.back.Changed; len(n) == 1 {
		parts = append(parts, "1 file changed there since the move copied it: "+n[0])
	} else if len(n) > 1 {
		parts = append(parts, plural(len(n), "file", "files")+" changed there since the move copied them: "+joinFew(n))
	}
	from := cmp.Or(c.from, "where it came from")
	if n := c.back.NotAtSource; len(n) == 1 {
		parts = append(parts, "1 file it copied is no longer on "+from+": "+n[0])
	} else if len(n) > 1 {
		parts = append(parts, plural(len(n), "file", "files")+" it copied are no longer on "+from+": "+joinFew(n))
	}
	if n := c.back.SourceChanged; len(n) == 1 {
		parts = append(parts, "1 file it copied changed on "+from+" since: "+n[0])
	} else if len(n) > 1 {
		parts = append(parts, plural(len(n), "file", "files")+" it copied changed on "+from+" since: "+joinFew(n))
	}
	for _, p := range c.back.BehindLink {
		parts = append(parts, p+" is behind a link now")
	}
	return strings.Join(parts, "; ")
}

func (c cleaned) said(body string) string {
	if c.ownStays() {
		body = strings.Replace(body, "Nothing moved: ", "", 1)
	}
	return body + c.words()
}

func (c cleaned) unreadWords() string {
	did := "made"
	if !c.made {
		did = "used"
	}
	return "bento " + did + " " + c.path + " on " + c.place + " for the move and couldn't read it to remove it (" + strings.TrimSuffix(c.why, ".") +
		"). Remove Worktree, in its row's menu, removes it."
}

func (c cleaned) words() string {
	folder := "The folder made for it on " + c.place + " (" + c.path + ")"
	if !c.made {
		folder = "The folder it used on " + c.place + " (" + c.path + ")"
	}
	switch {
	case c.stays == "unread":
		return " " + c.unreadWords()
	case c.ownStays():
		return " " + folder + " stays: " + c.changedWords() + "."
	}
	switch c.stays {
	case "ahead":
		return " " + folder + " stays while bento's preparation on " + c.place + " stops: bento removes it then, if nothing in it changed."
	case "unread":
		return " " + c.unreadWords()
	case "holds changes":
		if !c.made {
			return " " + folder + " stays as it is."
		}
		if what, ok := c.holds(); ok {
			return " The folder made for it on " + c.place + ", " + c.path + ", holds " + what + " and stays."
		}
		return " " + folder + " holds changes and stays: " + strings.TrimSuffix(c.why, ".") + "."
	}
	return ""
}

func (c cleaned) shows(n core.Notice, id core.ID) core.Notice {
	if c.stays != "" && !c.removed {
		n.Open, n.OpenLabel = core.OpenWorktree{ID: id}, "Show Worktree"
	}
	return n
}

func (a *App) cleanMoveTarget(wtID, srcID core.ID, made bool, head, by string, then func(cleaned)) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(cleaned{removed: true, made: made})
		return
	}
	if srcID == "" && wt.MadeFor != nil {
		srcID = wt.MadeFor.Source
	}
	src, from := "", ""
	if _, sw, ok := a.worktreeOf(srcID); ok && sw.ID != wtID {
		src, from = expandHome(a.Files, sw.Path), a.State.PlaceName(sw.RemEnv)
	}
	if wt.MadeFor != nil && wt.MadeFor.Head != "" {
		head = wt.MadeFor.Head
	}
	out := cleaned{path: core.PlacePath(wt.Path), place: a.State.PlaceName(wt.RemEnv), made: made, from: from}
	dst := expandHome(a.Files, wt.Path)
	wrote := wroteOf(wt)
	halvesOf := wt.MoveWroteBy
	takes := len(wt.Tabs) == 0 && !a.agentIn(wtID) && !a.State.MoveLeftAt(wtID)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		halves := make([]string, 0, len(wrote))
		for _, w := range wrote {
			halves = append(halves, w.Path)
		}
		if gone := gitdiff.RemoveHalves(a.Files, dst, string(halvesOf), halves); len(gone) > 0 {
			log.Printf("move: removed the halves its cut copy left in %s: %s", dst, strings.Join(gone, ", "))
		}
		var err error
		switch {
		case len(wrote) == 0:
		case !takes:
		case src == "":
			err = errors.New("the folder the move came from isn't known any more")
		default:
			out.back, err = gitdiff.TakeBack(ctx, a.Files, a.realAt(dst), dst, src, wrote)
		}
		if a.cutOffLoop(func() bool { return a.moveEmptyCut("clean", false) }) {
			return
		}
		var at, look string
		if err == nil {
			at, err = gitdiff.Head(ctx, a.gitAt(dst))
		}
		if err == nil && made {
			look = a.asMadeAt(ctx, dst, false, git.Oid(head))
		}
		a.post(func() {
			_, wt, ok := a.worktreeOf(wtID)
			if !ok {
				out.removed = true
				then(out)
				return
			}
			mark := wt.MadeFor
			a.unmark(wtID)
			if err == nil && takes {
				a.forgetMoveWrote(wtID)
			}
			unread := ""
			switch {
			case err != nil:
				unread = gitSaid("", err)
			case strings.HasPrefix(look, "bento couldn't read"):
				unread = strings.TrimPrefix(strings.TrimPrefix(look, "bento couldn't read it: "), "bento couldn't read its commits: ")
			}
			switch {
			case unread != "":
				out.stays, out.why = "unread", unread
				then(out)
				return
			case out.ownStays():
				out.stays = "holds changes"
				then(out)
				return
			case !made:
				out.stays = "holds changes"
				then(out)
				return
			case look != "":
				out.stays, out.why = "holds changes", look
				then(out)
				return
			case len(wt.Tabs) > 0:
				out.stays, out.why = "holds changes", plural(len(wt.Tabs), "tab is", "tabs are")+" open in it"
				then(out)
				return
			case a.agentIn(wtID):
				out.stays, out.why = "holds changes", "an agent works in it"
				then(out)
				return
			case head != "" && at != head:
				out.stays, out.why = "holds changes", "it is at another commit than the move left it at"
				then(out)
				return
			}
			if mark != nil && core.LeftByStoppedMove(by) {
				a.apply(a.now(), core.KeepLeftByMove{WorktreeID: wtID, Of: *mark})
			}
			sp, _ := a.State.SpaceOfWorktree(wtID)
			place, branch := wt.RemEnv, wt.Branch
			if err := a.RemoveAfterMove(a.now(), wtID, by, true, ""); err != nil {
				out.stays, out.why = "holds changes", err.Error()
				then(out)
				return
			}
			a.whenRemoved(wtID, func(err error) {
				if err != nil {
					out.stays, out.why = "holds changes", err.Error()
					then(out)
					return
				}
				out.removed = true
				if mark == nil || !mark.MadeBranch {
					then(out)
					return
				}
				a.dropMadeBranch(sp, place, branch, wtID, *mark, func() { then(out) })
			})
		})
	})
}

func (a *App) dropMadeBranch(sp core.Space, place core.ID, branch string, wtID core.ID, mark core.MadeForMove, then func()) {
	run := &continueRun{caller: mark.Pane, pc: core.PendingContinue{ID: mark.Move, From: mark.Source, WorktreeID: wtID, Moves: true}}
	repo, _ := a.moveRepoAt(sp, place, branch)
	if repo == "" || branch == "" || branch == "HEAD" || mark.Head == "" {
		a.logMove(run, "the branch the try made stays: "+cmp.Or(branch, "no branch")+" (its commit or repository isn't known)", nil)
		then()
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		r := a.gitAt(repo)
		ref := git.Ref("refs/heads/" + branch)
		why := ""
		list, err := r.List(ctx)
		var got map[git.Ref]git.Oid
		if err == nil {
			got, err = r.Resolve(ctx, ref)
		}
		switch {
		case err != nil:
			why = "git couldn't read it: " + gitSaid("", err)
		case got[ref] == "":
			why = "it is gone already"
		case slices.ContainsFunc(list, func(w git.WorktreeInfo) bool { return w.Branch == branch }):
			why = "a folder holds it"
		case got[ref] != git.Oid(mark.Head):
			why = "it is at " + shortOid(string(got[ref])) + " now, not where the try left it (" + shortOid(mark.Head) + ")"
		default:
			if err := r.UpdateRef(ctx, ref, "", git.Oid(mark.Head), "bento: the stopped move that made it"); err != nil {
				why = "git didn't delete it: " + gitSaid("", err)
			}
		}
		a.post(func() {
			if why == "" {
				a.logMove(run, "removed the branch the try made: "+branch+" at "+shortOid(mark.Head), nil)
			} else {
				a.logMove(run, "the branch the try made stays: "+branch+": "+why, nil)
			}
			then()
		})
	})
}

const aheadStopWait = 20 * time.Second

func (a *App) cleanAfterAhead(run *continueRun, wtID, srcID core.ID, made bool, head, by string, then func(cleaned)) {
	var ahead chan struct{}
	if run != nil {
		ahead = run.ahead
	}
	if ahead == nil {
		a.cleanMoveTarget(wtID, srcID, made, head, by, then)
		return
	}
	select {
	case <-ahead:
		a.cleanMoveTarget(wtID, srcID, made, head, by, then)
		return
	default:
	}
	late := func() {
		a.cleanMoveTarget(wtID, srcID, made, head, by, func(c cleaned) {
			if c.stays == "" {
				return
			}
			a.apply(a.now(), core.AddNotice{Notice: c.shows(core.Notice{Title: "A folder of " + cmp.Or(run.agent, string(core.AgentClaude)) + "'s stopped move stays on " + c.place,
				Body: strings.TrimPrefix(c.words(), " ")}, wtID)})
		})
	}
	a.background(func() {
		timer := time.NewTimer(aheadStopWait)
		defer timer.Stop()
		select {
		case <-ahead:
			a.post(func() { a.cleanMoveTarget(wtID, srcID, made, head, by, then) })
			return
		case <-timer.C:
		}
		a.post(func() {
			out := cleaned{stays: "ahead", made: made}
			if _, wt, ok := a.worktreeOf(wtID); ok {
				out.path, out.place = core.PlacePath(wt.Path), a.State.PlaceName(wt.RemEnv)
			}
			then(out)
		})
		<-ahead
		a.post(late)
	})
}

func (a *App) agentIn(wt core.ID) bool {
	return slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.WorktreeID == wt })
}

func (a *App) moveDidntRun(wtID, srcID core.ID, made bool, head, why, agent, from, to string, again core.Command, row core.ID, done bool) {
	a.moveDidntRunAfter(nil, wtID, srcID, made, head, why, agent, from, to, again, row, done)
}

func (a *App) moveDidntRunAfter(run *continueRun, wtID, srcID core.ID, made bool, head, why, agent, from, to string, again core.Command, row core.ID, done bool) {
	a.cleanAfterAhead(run, wtID, srcID, made, head, core.DidntRunMove, func(c cleaned) {
		n := core.Notice{Title: core.MoveFailedTitle(agent, to, true), Row: row,
			Body: why + " Nothing moved: " + agent + " and its files are on " + from + " as they were."}
		if done {
			n.Title, n.Info, n.Until = core.MoveCancelledTitle(agent, to), true, time.Now().Add(DoneNoticeFor)
		}
		n.Body = c.said(n.Body)
		if done && run != nil && run.pass != nil {
			if left := core.AheadLeftWords(to, agent, run.pass.did().left); left != "" {
				n.Body += " " + left
			}
		}
		n = c.shows(n, wtID)
		if again != nil {
			n.Actions = []core.NoticeAction{{Label: "Move Again", Cmd: again}}
		}
		a.apply(a.now(), core.AddNotice{Notice: n})
	})
}

func moveAgainOf(pane core.ID, remEnv core.ID, branch string, c core.PendingContinue) core.MoveAgent {
	return core.MoveAgent{PaneID: pane, RemEnv: remEnv, AskedBy: core.AskedByBalloon, Branch: branch, RemoveThere: c.RemoveThere, Ignored: c.Ignored, WithShells: c.Shells, Replace: c.Replace, Restart: c.Restart}
}

func (a *App) moveSourceOf(pane core.ID, c core.PendingContinue) (core.Worktree, bool) {
	if _, own, _, ok := a.State.Pane(pane); ok {
		return own, true
	}
	if _, own, ok := a.worktreeOf(c.From); ok {
		return own, true
	}
	return core.Worktree{}, false
}

func (a *App) endAgentMove(pane core.ID) {
	if _, ok := a.State.AgentMoveOf(pane); ok {
		_ = a.Dispatch(a.now(), core.AgentMoveEnded{PaneID: pane})
	}
}

func (a *App) moveCutOff(ev core.ContinueDidntRun) {
	c := ev.Continue
	if c.Phase.Left() {
		a.moveRollForward(ev)
		return
	}
	a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Undone++ })
	now := a.now()
	agent := cmp.Or(ev.Agent, string(core.AgentClaude))
	from := core.ThisMac
	if own, ok := a.moveSourceOf(ev.PaneID, c); ok {
		from = a.State.PlaceName(own.RemEnv)
	}
	to, branch, remEnv, made, head := core.ThisMac, c.Name, core.ID(""), false, ""
	if _, wt, ok := a.worktreeOf(c.WorktreeID); ok && wt.ID != c.From {
		to, branch, remEnv = a.State.PlaceName(wt.RemEnv), wt.Branch, wt.RemEnv
		made = wt.MadeFor != nil
		if made {
			head = wt.MadeFor.Head
		}
		if c.Pane != "" {
			if t, ok := a.State.TabOfPane(c.Pane); ok {
				_ = a.Dispatch(now, core.CloseTab{ID: t.ID, Now: true, KeepWorktree: true})
			}
			_ = a.Dispatch(now, core.ForgetFork{PaneID: c.Pane})
		}
	}
	var again core.Command
	var closedTab core.RecentTab
	gone := false
	if _, _, _, ok := a.State.Pane(ev.PaneID); ok {
		again = moveAgainOf(ev.PaneID, remEnv, branch, c)
	} else if i := slices.IndexFunc(a.State.Recent, func(r core.RecentTab) bool { return r.Closed && r.PaneID == ev.PaneID }); i >= 0 {
		closedTab = a.State.Recent[i]
		again = moveAgainOf(ev.PaneID, remEnv, branch, c)
	} else {
		gone = true
		again = moveAgainOf(ev.PaneID, remEnv, branch, c)
	}
	a.logMove(&continueRun{caller: ev.PaneID, pc: c}, "cut", nil)
	a.cleanMoveTarget(c.WorktreeID, c.From, made, head, core.CutByQuit, func(cl cleaned) {
		a.endAgentMove(ev.PaneID)
		n := core.Notice{Title: "bento quit while " + agent + " moved to " + to,
			Body: "Nothing left " + from + ": " + agent + " and its files are there as they were."}
		if closedTab.TabID != "" || gone {
			where := from
			if _, src, ok := a.worktreeOf(c.From); ok {
				where = src.DisplayName()
			}
			n.Body = "Nothing left " + from + ": its files are there as they were, and " + agent + "'s tab, closed since, is in Recent Tabs of " + where + "."
			if gone {
				n.Body = "Nothing left " + from + ": its files are there as they were; " + agent + "'s tab, closed since, is no longer in Recent Tabs."
			}
		}
		n.Body = cl.said(n.Body)
		n = cl.shows(n, c.WorktreeID)
		if again == nil {
			a.apply(a.now(), core.AddNotice{Notice: n})
			return
		}
		if _, ok := cl.holds(); ok {
			n.Body = strings.TrimSuffix(n.Body, ".") + "; the same move can't use it."
			beside := again.(core.MoveAgent)
			beside.Branch = cmpOr(beside.Branch, branch) + "-2"
			var cmd core.Command = beside
			if closedTab.TabID != "" || gone {
				cmd = core.ReopenToMove{TabID: closedTab.TabID, Move: beside, From: c.From, Agent: agent}
			}
			n.Actions = []core.NoticeAction{{Label: "Move on " + beside.Branch, Cmd: cmd}}
			a.apply(a.now(), core.AddNotice{Notice: n})
			return
		}
		a.againOrBeside(n, again.(core.MoveAgent), c.From, closedTab.TabID != "" || gone, closedTab.TabID, agent)
	})
}

func (a *App) againOrBeside(n core.Notice, again core.MoveAgent, from core.ID, closed bool, closedTab core.ID, agent string) {
	cmd := func(m core.MoveAgent) core.Command {
		if closed {
			return core.ReopenToMove{TabID: closedTab, Move: m, From: from, Agent: agent}
		}
		return m
	}
	add := func(why string) {
		if why == "" {
			n.Actions = []core.NoticeAction{{Label: "Move Again", Cmd: cmd(again)}}
		} else {
			beside := again
			beside.Branch = again.Branch + "-2"
			n.Body += " The same move wouldn't go: " + why + "."
			n.Actions = []core.NoticeAction{{Label: "Move on " + beside.Branch, Cmd: cmd(beside)}}
		}
		a.apply(a.now(), core.AddNotice{Notice: n})
	}
	sp, src, ok := a.worktreeOf(from)
	if !ok || again.Branch == "" {
		add("")
		return
	}
	tw, open, busy, holds := a.State.MoveThere(sp.ID, again.RemEnv, again.Branch)
	at := "a folder of " + again.Branch + " is on " + a.State.PlaceName(again.RemEnv) + " (" + core.PlacePath(tw.Path) + "): "
	switch {
	case !open:
		add("")
		return
	case busy != "" || holds != "":
		add(at + cmpOr(busy, holds))
		return
	}
	dir, srcDir, shown := expandHome(a.Files, tw.Path), expandHome(a.Files, src.Path), "it"
	a.background(func() {
		words, unread := a.readThereFolder(dir, srcDir, shown)
		a.post(func() {
			if words == "" || unread != "" {
				add("")
				return
			}
			add(at + words)
		})
	})
}

func (a *App) alongCutOff(ev core.ContinueDidntRun) {
	c := ev.Continue
	if c.Moves && c.Phase.Left() {
		a.moveRollForward(ev)
		return
	}
	if _, _, lead, ok := a.State.Pane(c.Along); ok && lead.ContinueNext != nil && lead.ContinueNext.Moves && lead.ContinueNext.Phase.Left() {
		if a.alongBehind == nil {
			a.alongBehind = map[core.ID][]core.ContinueDidntRun{}
		}
		a.alongBehind[c.Along] = append(a.alongBehind[c.Along], ev)
		return
	}
	a.sayAlongBehind(ev)
}

func (a *App) sayAlongBehind(ev core.ContinueDidntRun) {
	c := ev.Continue
	_, own, _, ok := a.State.Pane(ev.PaneID)
	if !ok {
		return
	}
	var target core.Worktree
	for _, id := range []core.ID{c.WorktreeID, c.From} {
		if _, w, ok := a.worktreeOf(id); ok && w.ID != own.ID && w.RemEnv != own.RemEnv && a.agentIn(w.ID) {
			target = w
		}
	}
	if target.ID == "" {
		return
	}
	agent := cmp.Or(ev.Agent, string(core.AgentClaude))
	from, to := a.State.PlaceName(own.RemEnv), a.State.PlaceName(target.RemEnv)
	again := core.PendingContinue{WorktreeID: target.ID, From: own.ID, Goes: true, Moves: true, Along: cmp.Or(c.Along, ev.PaneID),
		RemoveThere: c.RemoveThere, Shells: c.Shells, Ignored: slices.Clone(c.Ignored)}
	a.logMove(&continueRun{caller: ev.PaneID, pc: c}, "stayed: the lead was cut", nil)
	a.markStayed(a.now(), ev.PaneID, again)
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: agent + " stayed on " + from + ": bento quit before it moved",
		Body: "Its worktree is on " + to + " now; " + agent + " goes on in the old folder until it moves too.",
		Actions: []core.NoticeAction{{Label: "Move It Too", Cmd: core.WaitToContinue{PaneID: ev.PaneID, Continue: again},
			Off: a.State.MoveWaitRefused(ev.PaneID, "", "", a.now())}}}})
}

func (a *App) moveRollForward(ev core.ContinueDidntRun) { a.rollForward(ev, "") }

func (a *App) rollForward(ev core.ContinueDidntRun, title string) {
	c := ev.Continue
	agent := cmp.Or(ev.Agent, string(core.AgentClaude))
	own, ok := a.moveSourceOf(ev.PaneID, c)
	if !ok {
		return
	}
	from := a.State.PlaceName(own.RemEnv)
	_, target, found := a.worktreeOf(c.WorktreeID)
	if !found || target.Gone {
		toPath, toPlace := c.ToPath, a.State.PlaceName(c.To)
		if found {
			toPath, toPlace = target.Path, a.State.PlaceName(target.RemEnv)
		}
		src, dst := expandHome(a.Files, own.Path), expandHome(a.Files, toPath)
		a.background(func() {
			proof := a.parentAnswers(dst, toPath)
			there, here := a.folderLook(dst, toPath, toPlace), a.folderLook(src, own.Path, from)
			a.post(func() {
				if proof != nil {
					a.logMove(&continueRun{caller: ev.PaneID, pc: c}, "finish after a cut", proof)
					a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
					a.apply(a.now(), core.AddNotice{Notice: unreadEnd(core.PlacePath(toPath), toPlace, agent, proof, core.FinishLeftMove{PaneID: ev.PaneID})})
					return
				}
				_ = a.Dispatch(a.now(), core.ContinueEnded{PaneID: ev.PaneID})
				a.endAgentMove(ev.PaneID)
				a.logMove(&continueRun{caller: ev.PaneID, pc: c}, "finish after a cut", errors.New("its worktree there is gone"))
				a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Finished++ })
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "bento quit while " + agent + " moved to " + toPlace,
					Body: "Its files: " + there + ". What stayed: " + here + ".",
					Open: core.OpenWorktree{ID: own.ID}, OpenLabel: "Show " + own.DisplayName()}})
			})
		})
		return
	}
	src, dst := expandHome(a.Files, own.Path), expandHome(a.Files, target.Path)
	to := a.State.PlaceName(target.RemEnv)
	run := &continueRun{caller: ev.PaneID, agent: agent, pc: c, starting: true, name: c.Name, target: c.WorktreeID, pane: c.Pane, differ: slices.Clone(c.Differ), keys: slices.Clone(c.Keys), srcHead: c.Head, rolled: true}
	a.logMove(run, "finish after a cut", nil)
	a.endMoveLinkWait(ev.PaneID)
	links := a.moveLinks(own.RemEnv, target.RemEnv)
	again := core.FinishLeftMove{PaneID: ev.PaneID}
	where := "Its files are in " + core.PlacePath(target.Path) + " on " + to + " and what stayed in " + core.PlacePath(own.Path) + " on " + from + ": nothing is removed until the move is finished."
	prev := a.forwarding[ev.PaneID]
	done := make(chan struct{})
	if a.forwarding == nil {
		a.forwarding = map[core.ID]chan struct{}{}
	}
	a.forwarding[ev.PaneID] = done
	_ = a.Dispatch(a.now(), core.SetMoveFinishing{PaneID: ev.PaneID, On: true})
	stall := a.stallForward
	a.background(func() {
		if prev != nil {
			<-prev
		}
		ctx, cancel := context.WithTimeout(context.Background(), moveForwardLimit)
		defer cancel()
		var kept []string
		var err, unread error
		unreadDir, unreadPlace := own.Path, from
		crash.Go("finishing a move after a cut", func() {
			defer close(done)
			if stall != nil {
				<-stall
			}
			paths, perr := a.dirtyPaths(ctx, src)
			if perr != nil {
				unread = perr
				return
			}
			paths = copiedOf(paths, c.Copied)
			var pkept []string
			if len(paths) > 0 {
				pkept, perr = gitdiff.TakeOutCopied(a.Files, ctx, a.realAt(src), src, dst, paths)
			}
			var ue gitdiff.UnreadError
			if errors.As(perr, &ue) {
				unread = ue.Err
				if ue.Dir == dst {
					unreadDir, unreadPlace = target.Path, to
				}
				return
			}
			kept, err = pkept, perr
		})
		hung := false
		select {
		case <-done:
			hung = ctx.Err() != nil
		case <-ctx.Done():
			hung = true
		}
		var down core.ID
		var dropped bool
		if hung || unread != nil {
			down, dropped = a.moveLinkDown(links)
		}
		if hung {
			a.post(func() {
				_ = a.Dispatch(a.now(), core.SetMoveFinishing{PaneID: ev.PaneID, On: false})
				a.logMove(run, "finish after a cut", errors.New(to+" hasn't answered for 2 min"))
				a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
				if dropped {
					a.waitMoveLink(ev.PaneID, links, down, agent+"'s move to "+to, where, again)
					return
				}
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{
					Title:   "bento quit while " + agent + " moved to " + to + ": " + to + " hasn't answered for 2 min",
					Body:    where,
					Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}})
			})
			return
		}
		a.post(func() {
			a.forwardEnded(ev.PaneID, "", done)
			now := a.now()
			if unread != nil && dropped {
				a.logMove(run, "finish after a cut", unread)
				a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
				a.waitMoveLink(ev.PaneID, links, down, agent+"'s move to "+to, where, again)
				return
			}
			if unread != nil {
				a.logMove(run, "finish after a cut", unread)
				a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Waits++ })
				a.apply(now, core.AddNotice{Notice: unreadEnd(core.PlacePath(unreadDir), unreadPlace, agent, unread, core.FinishLeftMove{PaneID: ev.PaneID})})
				return
			}
			if err != nil {
				a.logMove(run, "take-out", err)
			}
			tabClosed := false
			if _, _, _, ok := a.State.Pane(ev.PaneID); ok {
				_ = a.Dispatch(now, core.AgentWentOn{PaneID: ev.PaneID})
			} else if _, closed := a.State.AgentMoveOf(ev.PaneID); closed {
				_ = a.Dispatch(now, core.AgentMoveEnded{PaneID: ev.PaneID, Settled: true})
				tabClosed = true
			}
			n := core.Notice{Title: cmp.Or(title, "bento quit while "+agent+" moved to "+to+": the move is finished"), Info: true,
				Body: agent + " is on " + to + " with its files."}
			tail := ""
			if !a.takesItsPlace(run) {
				tail = leftTail(kept, err)
			}
			n.Body += tail
			if tabClosed {
				if closedEnd, ok := a.closedMoveEnd(now, run.pane, agent, to, tail); ok {
					closedEnd.Title, closedEnd.Until = n.Title, n.Until
					n = closedEnd
				}
			}
			a.apply(now, core.AddNotice{Notice: n})
			a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Finished++ })
			run.left, run.leftErr, run.endNotice = kept, err, n
			a.moveWent(now, run)
			a.endAgentMove(ev.PaneID)
			behind := a.alongBehind[ev.PaneID]
			delete(a.alongBehind, ev.PaneID)
			for _, b := range behind {
				a.sayAlongBehind(b)
			}
		})
	})
}

func copiedOf(paths, copied []string) []string {
	if copied == nil {
		return paths
	}
	return slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return !slices.Contains(copied, p) })
}

func leftTail(kept []string, err error) string {
	switch {
	case err != nil:
		return " · its files are in both worktrees: taking them out of yours failed (" + err.Error() + ")"
	case len(kept) > 0:
		return " · " + strings.Join(kept, ", ") + " changed meanwhile and stays in both worktrees"
	}
	return ""
}

func (a *App) parentAnswers(dir, shown string) error {
	if shown == "" {
		return nil
	}
	parent := filepath.Dir(dir)
	switch fi, err := a.Files.Lstat(parent); {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New(core.PlacePath(filepath.Dir(shown)) + " isn't there")
	case err != nil:
		return err
	case !fi.IsDir():
		return errors.New(core.PlacePath(filepath.Dir(shown)) + " isn't a folder")
	}
	return nil
}

func (a *App) folderLook(dir, shown, place string) string {
	if shown == "" {
		return "the folder on " + place + " isn't known: its record is gone"
	}
	at := core.PlacePath(shown) + " on " + place
	switch _, err := a.Files.Stat(dir); {
	case errors.Is(err, fs.ErrNotExist):
		return at + " is gone"
	case err != nil:
		return "bento couldn't read " + at + " (" + err.Error() + ")"
	}
	return "in " + at
}

func (a *App) forwardEnded(pane, wt core.ID, done chan struct{}) {
	if pane != "" && a.forwarding[pane] == done {
		delete(a.forwarding, pane)
	}
	_ = a.Dispatch(a.now(), core.SetMoveFinishing{PaneID: pane, WorktreeID: wt, On: false})
}

func unreadEnd(folder, place, name string, why error, again core.Command) core.Notice {
	return core.Notice{Title: "bento couldn't read " + folder + " on " + place + " (" + strings.TrimSuffix(gitSaid("", why), ".") + "): the move of " + name + " isn't finished",
		Body:    "Nothing is removed or set aside until it is.",
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}
}

func joinFew(paths []string) string {
	if len(paths) > 5 {
		return fmt.Sprintf("%s and %d more", joinComma(paths[:5]), len(paths)-5)
	}
	return joinComma(paths)
}

func joinComma(s []string) string {
	out := ""
	for i, p := range s {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}

const moveForwardLimit = 2 * time.Minute

func (a *App) moveCancelAsked(ev core.MoveCancelAsked) {
	run, ok := a.continues[ev.PaneID]
	if !ok || run.ended || run.cancelled || run.taking {
		return
	}
	run.cancelled = true
	a.logMove(run, "cancel asked", nil)
	if run.stop != nil {
		run.stop()
	}
	if run.waitsAlong != nil {
		run.waitsAlong = nil
		a.continueFailed(run, errStartCancelled)
		return
	}
	a.remEnvsState().waits.cancel(ev.PaneID)
	if run.pane != "" {
		a.continueFailed(run, errStartCancelled)
	}
}

func (a *App) sweepMoveLeftovers() {
	held := map[core.ID][]core.ID{}
	hold := func(wt, move core.ID) { held[wt] = append(held[wt], move) }
	for _, m := range a.State.WorktreeMoves {
		hold(m.Target, m.ID)
		hold(m.WorktreeID, m.ID)
	}
	for _, ag := range a.State.Agents {
		if _, _, p, ok := a.State.Pane(ag.PaneID); ok && p.ContinueNext != nil {
			hold(p.ContinueNext.WorktreeID, p.ContinueNext.ID)
		}
	}
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.MadeFor == nil {
				continue
			}
			moves, ok := held[wt.ID]
			if ok && (wt.MadeFor.Move == "" || slices.Contains(moves, wt.MadeFor.Move)) {
				continue
			}
			a.unmark(wt.ID)
			a.logMove(&continueRun{pc: core.PendingContinue{WorktreeID: wt.ID, Moves: true, ID: wt.MadeFor.Move}}, "a mark with no record: it stays", nil)
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{
				Title: core.PlacePath(wt.Path) + " on " + a.State.PlaceName(wt.RemEnv) + " was made for a move that never finished",
				Body:  "bento left it with its files. It is an ordinary worktree now: use it, or remove it from its row.",
				Open:  core.OpenWorktree{ID: wt.ID}, OpenLabel: "Show Worktree"}})
		}
	}
}

func (a *App) moveRunDidntRun(run *continueRun, why string, done bool) {
	agent := cmp.Or(run.agent, string(core.AgentClaude))
	from := core.ThisMac
	if _, own, ok := a.worktreeOf(run.ask.pc.From); ok {
		from = a.State.PlaceName(own.RemEnv)
	}
	var again core.Command
	if _, _, _, ok := a.State.Pane(run.caller); ok {
		again = moveAgainOf(run.caller, run.ask.remEnv, run.ask.branch, run.ask.pc)
	}
	a.logMove(run, "didn't run", errors.New(why))
	a.moveDidntRunAfter(run, run.target, run.ask.pc.From, !run.existing, run.head, why, agent, from, a.State.PlaceName(run.ask.remEnv), again, run.rowID, done)
}

func (a *App) moveWaitCutOff(ev core.ContinueDidntRun) {
	c := ev.Continue
	a.cutEnded(c, ev.PaneID, func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCut.Undone++ })
	agent := cmp.Or(ev.Agent, string(core.AgentClaude))
	from := core.ThisMac
	if _, own, _, ok := a.State.Pane(ev.PaneID); ok {
		from = a.State.PlaceName(own.RemEnv)
	}
	to, branch, remEnv, made, head := core.ThisMac, c.Name, core.ID(""), false, ""
	if _, wt, ok := a.worktreeOf(c.WorktreeID); ok {
		to, branch, remEnv = a.State.PlaceName(wt.RemEnv), wt.Branch, wt.RemEnv
		if wt.MadeFor != nil {
			made, head = true, wt.MadeFor.Head
		}
	}
	var again core.Command
	if _, _, _, ok := a.State.Pane(ev.PaneID); ok {
		again = moveAgainOf(ev.PaneID, remEnv, branch, c)
	}
	if ev.Stop != nil {
		if a.stopCut == nil {
			a.stopCut = map[core.ID]string{}
		}
		a.stopCut[ev.PaneID] = to
		a.moveStopCutOff(c.WorktreeID, c.From, made, head, *ev.Stop, agent, a.State.MoveStopPlaceOf(ev.PaneID, ev.Stop), to, again)
		return
	}
	a.moveDidntRun(c.WorktreeID, c.From, made, head, core.MoveAskedLead(c.Since, a.now())+"bento quit while it waited for "+agent+"'s turn to end.", agent, from, to, again, "", false)
}
