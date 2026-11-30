package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const updateConflictFiles = 3

type updateFacts struct {
	how         core.UpdateHow
	branch, ref string
	fetch       gitdiff.Target
}

func (f updateFacts) verb() string {
	if f.how == core.UpdateRebase {
		return "rebase"
	}
	return "merge"
}

func (f updateFacts) running() string {
	switch f.how {
	case core.UpdateRebase:
		return "Rebasing " + f.branch + " onto " + f.ref
	case core.UpdateMerge:
		return "Merging " + f.ref + " into " + f.branch
	}
	return "Pulling " + f.ref
}

func (f updateFacts) done(incoming int) string {
	switch {
	case incoming == 0:
		return f.branch + " is up to date with " + f.ref
	case f.how == core.UpdateRebase:
		return "Rebased " + f.branch + " onto " + f.ref
	case f.how == core.UpdateMerge:
		return "Merged " + f.ref + " into " + f.branch
	}
	return fmt.Sprintf("Pulled %s from %s", plural(incoming, "commit", "commits"), f.ref)
}

func (f updateFacts) failed() string {
	switch f.how {
	case core.UpdateRebase:
		return "Could not rebase onto " + f.ref
	case core.UpdateMerge:
		return "Could not merge " + f.ref
	}
	return "Could not pull " + f.ref
}

func updateStepName(kind gitdiff.UpdateStep, _ core.StepState, f updateFacts) string {
	if kind == gitdiff.UpdateFetch {
		return "Fetch " + f.ref
	}
	switch f.how {
	case core.UpdateRebase:
		return "Rebase " + f.branch
	case core.UpdatePull:
		return "Fast-forward " + f.branch
	}
	return "Merge into " + f.branch
}

func updatePlan(f updateFacts) gitdiff.Update {
	u := gitdiff.Update{Ref: f.ref}
	switch f.how {
	case core.UpdateRebase:
		u.How = git.Rebase
	case core.UpdateMerge:
		u.How = git.MergeCommit
	case core.UpdatePull:
		u.Fetch, u.How = f.fetch, git.MergeFastForward
	case core.UpdatePullBranch:
		u.Fetch, u.How = f.fetch, git.MergeCommit
	}
	return u
}

func (a *App) runUpdate(now time.Time, wtID core.ID, how core.UpdateHow) {
	a.runUpdateThen(now, wtID, how, nil)
}

type updateEnd struct {
	facts updateFacts
	res   gitdiff.UpdateResult
	err   error
}

func (a *App) runUpdateThen(now time.Time, wtID core.ID, how core.UpdateHow, then func(updateEnd)) {
	row, actor := then != nil, cmp.Or(a.actor, analytics.Bento)
	if then == nil {
		then = func(updateEnd) {}
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(updateEnd{err: errors.New("the worktree is gone")})
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		then(updateEnd{err: errors.New("an update of " + wt.DisplayName() + " runs already: wait for its balloon to end")})
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.fresh.mu.Lock()
	fr := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	facts := updateFacts{how: how, branch: wt.Branch, ref: fr.Ref}
	switch {
	case how == core.UpdatePullBranch || how == core.UpdatePull:
		if wt.Branch == "" || wt.Branch == "HEAD" {
			then(updateEnd{err: errors.New(wt.DisplayName() + " has no branch checked out to pull")})
			return
		}
		facts.fetch = pushTarget(wt, wt.Branch)
		facts.ref = facts.fetch.String()
	case facts.ref == "":
		base := fr.Base
		if base == "" {
			base = a.Worktrees.DefaultBranch(dir)
		}
		facts.ref = "origin/" + base
	}
	plan := updatePlan(facts)
	plan.Own = slices.ContainsFunc(a.State.Notices, func(n core.Notice) bool {
		return n.Kind == core.UpdateKind && n.WorktreeID == wtID && slices.ContainsFunc(n.Actions, func(act core.NoticeAction) bool {
			_, abort := act.Cmd.(core.AbortUpdate)
			return abort
		})
	})
	kinds := []gitdiff.UpdateStep{gitdiff.UpdateApply}
	if plan.Fetch.Branch != "" {
		kinds = []gitdiff.UpdateStep{gitdiff.UpdateFetch, gitdiff.UpdateApply}
	}
	steps := make([]core.ProgressStep, len(kinds))
	for i, k := range kinds {
		steps[i] = core.ProgressStep{Kind: string(k), Name: updateStepName(k, core.StepTodo, facts)}
	}
	a.dismissUpdateNotice(now, wtID)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: facts.running(), Info: true, Kind: core.UpdateKind, WorktreeID: wtID,
		Progress: &core.NoticeProgress{Running: true, Steps: steps, Started: now},
	}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	end := func(at time.Time, state core.StepState) {
		for i := range steps {
			if steps[i].State == core.StepNow {
				steps[i].State, steps[i].End = state, at
				steps[i].Name = updateStepName(gitdiff.UpdateStep(steps[i].Kind), state, facts)
			}
		}
	}
	begin := func(kind gitdiff.UpdateStep, at time.Time) {
		end(at, core.StepDone)
		for i := range steps {
			if steps[i].Kind == string(kind) {
				steps[i].State, steps[i].Start = core.StepNow, at
				steps[i].Name = updateStepName(kind, core.StepNow, facts)
			}
		}
		a.updateNotice(noticeID, func(n *core.Notice) {
			n.Progress = &core.NoticeProgress{Running: true, Steps: append([]core.ProgressStep(nil), steps...), Started: now}
		})
	}
	a.background(func() {
		res := gitdiff.RunUpdate(context.Background(), a.realAt(dir), plan, func(kind gitdiff.UpdateStep, at time.Time) {
			a.post(func() { begin(kind, at) })
		})
		a.post(func() {
			ended := a.now()
			state := core.StepDone
			if res.Err != nil {
				state = core.StepFailed
			}
			end(ended, state)
			if res.Err == nil {
				steps[len(steps)-1].Sub = "nothing new"
				if res.Incoming > 0 {
					steps[len(steps)-1].Sub = plural(res.Incoming, "commit", "commits")
				}
			}
			done := core.Notice{ID: noticeID, Kind: core.UpdateKind, WorktreeID: wtID, Progress: &core.NoticeProgress{
				Output: res.Output, Steps: steps, Started: now, Ended: ended,
			}}
			a.updateEnded(ended, &done, facts, res)
			a.apply(ended, core.UpdateNotice{Notice: done})
			switch count, known := updates[facts.how]; {
			case !known:
				a.Analytics.Bug()
			case res.Err == nil:
				a.Analytics.CountBy(actor, count)
			case !row:
				a.endedFor(actor, analytics.WrapFailure(res.Err, worktreeUpdateFailed(facts, res)))
			}
			a.readFreshness(wtID)
			a.refreshChanges(wtID)
			then(updateEnd{facts: facts, res: res})
		})
	})
}

func (a *App) updateEnded(now time.Time, done *core.Notice, f updateFacts, res gitdiff.UpdateResult) {
	wtID := done.WorktreeID
	retry := core.UpdateFromMain{WorktreeID: wtID, How: f.how}
	switch {
	case res.Err == nil:
		done.Title, done.Info, done.Until = f.done(res.Incoming), true, now.Add(DoneNoticeFor)
		if res.Before != "" && res.After != "" && res.Before != res.After {
			undo := core.UndoUpdate{WorktreeID: wtID, Before: res.Before, After: res.After}
			done.Actions = []core.NoticeAction{{Label: "Undo", Cmd: undo}}
			a.keepUpdate(now, done.Title, undo)
		}
	case res.Open != "":
		done.Title = fmt.Sprintf("A %s is open in %s", res.Open, f.branch)
		done.Body = "It was not started by this update, so nothing was run. Finish or abort it first (git " + res.Open + " --continue or --abort), then update again."
		done.Retry = retry
	case res.NoBranch:
		done.Title = f.fetch.Remote + " has no branch " + f.fetch.Branch
		done.Body = "It was never pushed, or it was deleted there."
	case res.Stopped == gitdiff.UpdateFetch:
		done.Title, done.Body, done.Retry = "Could not fetch "+f.ref, lastGitLine(res.Output), retry
	case len(res.Conflicts) > 0:
		verb := f.verb()
		done.Title = fmt.Sprintf("Conflicts in %s", plural(len(res.Conflicts), "file", "files"))
		names := res.Conflicts
		more := ""
		if len(names) > updateConflictFiles {
			more = fmt.Sprintf(" and %d more", len(names)-updateConflictFiles)
			names = names[:updateConflictFiles]
		}
		done.Body = strings.Join(names, ", ") + more + ".\nThe " + verb + " is open in the worktree until they are resolved."
		if a.worktreeHasAgent(wtID) {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Send to " + a.worktreeAgentName(wtID), Cmd: core.SendToAgent{WorktreeID: wtID, Text: conflictPrompt(f, res.Conflicts)}})
		}
		done.Actions = append(done.Actions, core.NoticeAction{
			Label: "Abort " + strings.ToUpper(verb[:1]) + verb[1:], Cmd: core.AbortUpdate{WorktreeID: wtID}, Plain: len(done.Actions) > 0,
		})
	case f.how == core.UpdatePull && res.Own > 0 && res.Incoming > 0:
		done.Title = f.failed()
		done.Body = f.branch + " has " + plural(res.Own, "commit", "commits") + " of its own and " + f.ref + " " + plural(res.Incoming, "new one", "new ones") + ": Pull can't fast-forward."
		word := a.agentWord(wtID)
		done.Actions = []core.NoticeAction{
			{Label: "Rebase with " + word + "…", Cmd: core.AskMergeWithAgent{WorktreeID: wtID, Rebase: true}},
			{Label: "Merge with " + word + "…", Cmd: core.AskMergeWithAgent{WorktreeID: wtID}, Plain: true},
		}
	default:
		done.Title, done.Body, done.Retry = f.failed(), lastGitLine(res.Output), retry
	}
}

func (a *App) agentWord(wtID core.ID) string {
	sp, _, ok := a.worktreeOf(wtID)
	if !ok {
		return "claude"
	}
	cfg, _ := a.agentConfig(sp)
	return a.State.AgentTypeOf(cfg.Command).Name()
}

func conflictPrompt(f updateFacts, files []string) string {
	return fmt.Sprintf("A %s of %s into %s stopped on conflicts in:\n\n%s\n\nResolve them, finish the %s, run the tests, and tell me what you chose.",
		f.verb(), f.ref, f.branch, strings.Join(files, "\n"), f.verb())
}

func (a *App) dismissUpdateNotice(now time.Time, wtID core.ID) {
	for _, n := range a.State.Notices {
		if n.Kind == core.UpdateKind && n.WorktreeID == wtID {
			a.apply(now, core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) undoUpdate(ev core.UpdateUndoRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	dir, wtID := expandHome(a.Files, wt.Path), ev.WorktreeID
	a.dismissUpdateNotice(a.now(), wtID)
	a.background(func() {
		err := gitdiff.UndoUpdate(a.Files, context.Background(), a.gitAt(dir), dir, ev.Before, ev.After)
		a.post(func() {
			now := a.now()
			n := core.Notice{Title: "Undone: " + wt.Branch + " is where it was before the update", Info: true, Kind: core.UpdateKind, WorktreeID: wtID, Until: now.Add(DoneNoticeFor)}
			var way *gitdiff.InTheWayError
			switch {
			case errors.As(err, &way):
				n = core.Notice{Title: "Could not undo the update", Body: way.Path + " was written since and is not committed: going back would put the old file over it. Move it away or commit it, then reset by hand.", Kind: core.UpdateKind, WorktreeID: wtID}
			case errors.Is(err, gitdiff.ErrMovedOn):
				n = core.Notice{Title: "Could not undo the update", Body: wt.Branch + " has moved on since: it has commits or uncommitted changes that going back would throw away.", Kind: core.UpdateKind, WorktreeID: wtID}
			case err != nil:
				n = core.Notice{Title: "Could not undo the update", Body: lastGitLine(err.Error()), Kind: core.UpdateKind, WorktreeID: wtID}
			}
			a.apply(now, core.AddNotice{Notice: n})
			a.readFreshness(wtID)
			a.refreshChanges(wtID)
		})
	})
}

func (a *App) abortUpdate(now time.Time, wtID core.ID) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.dismissUpdateNotice(now, wtID)
	a.background(func() {
		err := gitdiff.AbortUpdate(context.Background(), a.realAt(dir))
		a.post(func() {
			now := a.now()
			n := core.Notice{Title: "Aborted: " + wt.Branch + " is as it was", Info: true, Kind: core.UpdateKind, WorktreeID: wtID, Until: now.Add(DoneNoticeFor)}
			if err != nil {
				n = core.Notice{Title: "Could not abort", Body: lastGitLine(err.Error()), Kind: core.UpdateKind, WorktreeID: wtID}
			}
			a.apply(now, core.AddNotice{Notice: n})
			a.readFreshness(wtID)
			a.refreshChanges(wtID)
		})
	})
}
