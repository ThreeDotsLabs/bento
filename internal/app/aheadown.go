package app

import (
	"cmp"
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type aheadOwnCheck struct {
	dst, branch, own, place string
	left                    []git.Oid
	tries                   []core.StoppedTry
	mac                     string
	unrecorded              bool
}

type aheadOwnRun struct {
	running bool
	held    []func()
	reads   string
}

func (a *App) aheadOwnCheckOf(run *continueRun, own, target core.Worktree) *aheadOwnCheck {
	pc := run.ask.pc
	if !pc.Moves || pc.Fork || pc.Along != "" || pc.Replace || run.ask.prior == "" && !a.State.WorktreePlace(target).ReachedThroughItsServer() {
		return nil
	}
	sp, ok := a.State.SpaceOfWorktree(pc.From)
	if !ok {
		return nil
	}
	return &aheadOwnCheck{dst: expandHome(a.Files, target.Path), branch: target.Branch, own: own.Branch, place: a.State.PlaceName(target.RemEnv),
		left:       ownTips(own, target.RemEnv, target.Branch, a.State.StoppedTriesHeld(sp.ID, target.RemEnv, run.caller, pc.From)),
		tries:      a.State.StoppedTries(sp.ID, target.RemEnv, run.caller, pc.From),
		mac:        expandHome(a.Files, sp.Path),
		unrecorded: run.unrecorded}
}

func (a *App) moveWaits(run *continueRun) bool {
	return a.continues[run.caller] == run && !run.starting && !run.ended && !run.cancelled && !run.cut
}

const aheadOwnFor = 30 * time.Second

func (a *App) startAheadOwn(run *continueRun, c *aheadOwnCheck, head string) {
	if !a.moveWaits(run) || head == "" {
		return
	}
	check := &aheadOwnRun{running: true, reads: c.branch + " on " + c.place}
	run.aheadOwn = check
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), aheadOwnFor)
		found, err := a.aheadOwnFound(ctx, c, head)
		cancel()
		if a.cutOffLoop(func() bool { return a.moveCut(run, "ahead-own", false) }) {
			return
		}
		a.post(func() {
			check.running = false
			held := check.held
			check.held = nil
			switch {
			case err != nil:
				a.logMove(run, "the check while it waited couldn't read "+c.branch+" on "+c.place+": the start looks after the stop", err)
			case found == nil:
				a.logMove(run, "the check while it waited: "+c.branch+" on "+c.place+" has no commits of its own", nil)
			case !a.moveWaits(run):
				a.logMove(run, "the check while it waited found commits of "+c.branch+"'s own on "+c.place+" once the move no longer waited: the start looks again", nil)
			default:
				a.aheadOwnEnd(run, *found)
				return
			}
			for _, f := range held {
				f()
			}
		})
	})
}

func (a *App) aheadOwnFound(ctx context.Context, c *aheadOwnCheck, head string) (*branchOwnError, error) {
	dst := a.freshAt(c.dst)
	there, err := gitdiff.Head(ctx, dst)
	if err != nil {
		return nil, err
	}
	if there == "" || there == head {
		return nil, nil
	}
	own, err := hasOwnCommits(ctx, dst, git.Oid(there), c.left, dst, git.Oid(head), a.macRepoAt(c.mac))
	if err != nil || !own {
		return nil, err
	}
	held := ""
	if c.unrecorded {
		held = core.PlacePath(c.dst)
	}
	beside := besideIn(ctx, dst, besideBase(c.branch, c.own), c.tries, func(oid string) bool {
		in, err := dst.IsAncestor(ctx, git.Oid(oid), git.Oid(head))
		return err == nil && in
	}).branch
	return &branchOwnError{branch: c.branch, place: c.place, held: held, beside: beside, waited: true}, nil
}

func (a *App) aheadOwnEnd(run *continueRun, own branchOwnError) {
	now := a.now()
	if _, _, p, ok := a.State.MovePane(run.caller); ok && p.ContinueNext != nil {
		run.pc = *p.ContinueNext
	} else {
		run.pc = run.ask.pc
		run.pc.WorktreeID = run.target
	}
	a.logMove(run, "the check while it waited found commits of "+own.branch+"'s own on "+own.place+": the move ends, "+cmp.Or(run.agent, string(core.AgentClaude))+" never stopped", nil)
	a.apply(now, core.DropMoveStop{PaneID: run.caller})
	a.apply(now, core.ContinueEnded{PaneID: run.caller})
	a.moveNowOver(now, append([]core.ID{run.caller}, run.ask.along...), run.ask.remEnv, nil, "")
	if run.done != nil {
		a.continueDone(run).onErr(own)
	}
	a.continueFailed(run, own)
}

func (a *App) aheadOwnReads(pane core.ID) (string, bool) {
	if run := a.continues[pane]; run != nil && run.aheadOwn != nil && run.aheadOwn.running {
		return run.aheadOwn.reads, true
	}
	return "", false
}

func (a *App) holdForAheadOwn(panes []core.ID, do func()) bool {
	for _, pane := range panes {
		if run := a.continues[pane]; run != nil && run.aheadOwn != nil && run.aheadOwn.running {
			run.aheadOwn.held = append(run.aheadOwn.held, do)
			return true
		}
	}
	return false
}
