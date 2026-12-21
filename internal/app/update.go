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
	auto        bool
	quiet       bool
	from        core.ID
	onTop       string
	retry       core.Command
	place       string
	pin         string
	held        *quitHeld
}

func (f updateFacts) retryOf(wtID core.ID) core.Command {
	if f.retry != nil {
		return f.retry
	}
	r := core.UpdateFromMain{WorktreeID: wtID, How: f.how}
	if f.auto {
		r.How = core.UpdateAuto
	}
	if f.from != "" {
		r.WorktreeID = f.from
	}
	return r
}

func (f updateFacts) again() string {
	if f.retry != nil {
		return "push again"
	}
	return "update again"
}

func (f updateFacts) verb() string {
	if f.how == core.UpdateRebase {
		return "rebase"
	}
	return "merge"
}

func (f updateFacts) running() string {
	if f.auto {
		return "Updating " + f.branch + " from " + f.ref
	}
	if f.how == core.UpdateMergeIntoBase {
		return "Merging " + f.ref + " into " + f.branch
	}
	return "Pulling " + f.ref
}

func (f updateFacts) done(incoming int) string {
	switch {
	case f.auto && incoming == 0:
		return f.branch + " has every commit of " + f.ref
	case f.auto:
		return fmt.Sprintf("Updated %s from %s: %s", f.branch, f.ref, plural(incoming, "new commit", "new commits"))
	case incoming == 0 && f.how == core.UpdateMergeIntoBase:
		return f.branch + " has every commit of " + f.ref + " already"
	case incoming == 0:
		return f.branch + " is up to date with " + f.ref
	case f.how == core.UpdateMergeIntoBase:
		return fmt.Sprintf("Merged %s into %s: %s", f.ref, f.branch, plural(incoming, "commit", "commits"))
	}
	return fmt.Sprintf("Pulled %s from %s", plural(incoming, "commit", "commits"), f.ref)
}

func (f updateFacts) failed() string {
	if f.auto {
		return "Could not update " + f.branch + " from " + f.ref
	}
	if f.how == core.UpdateMergeIntoBase {
		return "Could not merge " + f.ref + " into " + f.branch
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
	case core.UpdatePull, core.UpdateFastForward, core.UpdateMergeIntoBase:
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
	case core.UpdateMergeIntoBase, core.UpdateFastForward:
		u.How = git.MergeFastForward
	}
	return u
}

func (a *App) runUpdate(now time.Time, wtID core.ID, how core.UpdateHow) {
	a.runUpdateThen(now, wtID, how, "", nil)
}

type updateEnd struct {
	facts     updateFacts
	res       gitdiff.UpdateResult
	err       error
	note      string
	conflicts []string
}

func (a *App) runUpdateThen(now time.Time, wtID core.ID, how core.UpdateHow, by core.ID, then func(updateEnd)) {
	row, actor := then != nil, cmp.Or(a.actor, analytics.Bento)
	if then == nil {
		then = func(updateEnd) {}
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(updateEnd{err: errors.New("the worktree is gone")})
		return
	}
	if how == core.UpdateMergeIntoBase {
		a.mergeIntoBase(now, wtID, row, false, by, actor, then)
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		then(updateEnd{err: errors.New("an update of " + wt.DisplayName() + " runs already: wait for its balloon to end")})
		return
	}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		then(updateEnd{err: errors.New(wt.DisplayName() + " has no branch checked out to pull")})
		return
	}
	facts := updateFacts{how: how, branch: wt.Branch, fetch: pushTarget(wt, wt.Branch), place: a.State.MachineName(wt.RemEnv)}
	facts.ref = facts.fetch.String()
	a.runPlan(now, wtID, facts, updatePlan(facts), "", nil, row, actor, then)
}

func (a *App) ownOpenUpdate(wtID core.ID) bool {
	return slices.ContainsFunc(a.State.Notices, func(n core.Notice) bool {
		return n.Kind == core.UpdateKind && n.WorktreeID == wtID && slices.ContainsFunc(n.Actions, func(act core.NoticeAction) bool {
			_, abort := act.Cmd.(core.AbortUpdate)
			return abort
		})
	})
}

func (a *App) runPlan(now time.Time, wtID core.ID, facts updateFacts, plan gitdiff.Update, notice core.ID, done []core.ProgressStep, row bool, actor analytics.Actor, then func(updateEnd)) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		if facts.held != nil {
			facts.held.leaveNow("the worktree is gone")
		}
		then(updateEnd{err: errors.New("the worktree is gone")})
		return
	}
	held, hold := a.updateHeld(wtID, wt, facts)
	dir := expandHome(a.Files, wt.Path)
	if notice == "" {
		plan.Own = a.ownOpenUpdate(wtID)
	}
	kinds := []gitdiff.UpdateStep{gitdiff.UpdateApply}
	if plan.Fetch.Branch != "" {
		kinds = []gitdiff.UpdateStep{gitdiff.UpdateFetch, gitdiff.UpdateApply}
	}
	steps := slices.Clone(done)
	for _, k := range kinds {
		steps = append(steps, core.ProgressStep{Kind: string(k), Name: updateStepName(k, core.StepTodo, facts)})
	}
	noticeID := notice
	started := now
	for _, n := range a.State.Notices {
		if n.ID == notice && n.Progress != nil && !n.Progress.Started.IsZero() {
			started = n.Progress.Started
		}
	}
	if noticeID == "" {
		a.dismissUpdateNotice(now, wtID)
		a.apply(now, core.AddNotice{Notice: core.Notice{
			Title: facts.running(), Info: true, Kind: core.UpdateKind, WorktreeID: wtID,
			Progress: &core.NoticeProgress{Running: true, Steps: steps, Started: started},
		}})
		noticeID = a.State.Notices[len(a.State.Notices)-1].ID
	} else {
		a.updateNotice(noticeID, func(n *core.Notice) {
			n.Title = facts.running()
			n.Progress = &core.NoticeProgress{Running: true, Steps: slices.Clone(steps), Started: started}
		})
	}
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
			n.Progress = &core.NoticeProgress{Running: true, Steps: append([]core.ProgressStep(nil), steps...), Started: started}
		})
	}
	a.background(func() {
		defer held.panics()
		held.join(hold)
		r := a.realAt(dir)
		res := gitdiff.RunUpdate(a.Files, context.Background(), r, plan, gitHooks(context.Background(), sp, r, dir), func(kind gitdiff.UpdateStep, at time.Time) {
			a.post(func() { begin(kind, at) })
		})
		held.leave(holdFailedWords(res.Err))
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
				Output: res.Output, Steps: steps, Started: started, Ended: ended,
			}}
			a.updateEnded(ended, &done, facts, res)
			done.Hidden = facts.quiet && res.Err == nil
			a.apply(ended, core.UpdateNotice{Notice: done})
			switch count, known := updates[facts.how]; {
			case !known:
				a.Analytics.Bug()
			case res.Err == nil:
				a.Analytics.CountBy(actor, count)
			case !row:
				a.endedFor(actor, analytics.WrapFailure(res.Err, worktreeUpdateFailed(facts, res)))
			}
			if facts.how == core.UpdateMergeIntoBase {
				if res.Err == nil {
					a.workLanded(ended)
				} else {
					a.apply(ended, core.StarTrouble{})
				}
			}
			a.readFreshness(wtID)
			a.refreshChanges(wtID)
			then(updateEnd{facts: facts, res: res})
			a.landNext()
		})
	})
}

func (a *App) updateEnded(now time.Time, done *core.Notice, f updateFacts, res gitdiff.UpdateResult) {
	wtID := done.WorktreeID
	retry := f.retryOf(wtID)
	switch {
	case res.Err == nil:
		done.Title, done.Info, done.Until = f.done(res.Incoming), true, now.Add(DoneNoticeFor)
		done.Body = f.onTop
		if res.Before != "" && res.After != "" && res.Before != res.After {
			undo := core.UndoUpdate{WorktreeID: wtID, Before: res.Before, After: res.After}
			done.Actions = []core.NoticeAction{{Label: "Undo", Cmd: undo}}
			a.keepUpdate(now, done.Title, undo)
		}
	case len(res.InTheWay) > 0:
		done.Title = f.failed()
		again := f.again()
		if f.how == core.UpdateMergeIntoBase {
			again = "merge again"
		}
		done.Body = ignoredInTheWayWords(res.InTheWay, res.InTheWayOwn, a.worktreeName(wtID), f.place, f.ref, res.Branch, again)
	case res.Open != "":
		done.Title = fmt.Sprintf("A %s is open in %s", res.Open, f.branch)
		done.Body = "It was not started by this update, so nothing was run. Finish or abort it first (git " + res.Open + " --continue or --abort), then " + f.again() + "."
		done.Retry = retry
	case res.NoBranch:
		done.Title = f.fetch.Remote + " has no branch " + f.fetch.Branch
		done.Body = "It was never pushed, or it was deleted there."
	case res.Stopped == gitdiff.UpdateFetch:
		gitFailed(done, "Could not fetch "+f.ref, res.Output, res.Err)
		done.Retry = retry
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
		if w := mergedByIDWords(f, res.Onto); w != "" {
			done.Body += "\n" + w
		}
		task := conflictPrompt(f, res.Conflicts, res.Onto)
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Fix Conflicts with " + a.agentWord(wtID) + "…", Cmd: core.AskFixConflicts{WorktreeID: wtID, Task: task}})
		if a.worktreeHasAgent(wtID) {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Send to " + a.worktreeAgentName(wtID), Cmd: core.SendToAgent{WorktreeID: wtID, Text: task}, Plain: true})
		}
		done.Actions = append(done.Actions, core.NoticeAction{
			Label: "Abort " + strings.ToUpper(verb[:1]) + verb[1:], Cmd: core.AbortUpdate{WorktreeID: wtID, Op: verb, From: res.Before, Onto: res.Onto}, Plain: len(done.Actions) > 0,
		})
	case f.how == core.UpdateMergeIntoBase && res.Own > 0:
		done.Title = f.failed()
		done.Body = f.branch + " got " + plural(res.Own, "commit", "commits") + " that " + f.ref + " lacks while this ran, and " + f.branch + " stayed where it was. Merge again: bento puts " + f.ref + " on top of " + map[bool]string{true: "it", false: "them"}[res.Own == 1] + " first."
		done.Retry = retry
	case f.how == core.UpdateMergeIntoBase && len(overwrittenFiles(res.Output)) > 0:
		done.Title = f.failed()
		done.Body = landClashWords(f.branch, f.ref, overwrittenFiles(res.Output))
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: wtID}})
	case len(overwrittenFiles(res.Output)) > 0:
		gitFailed(done, f.failed(), res.Output, res.Err)
		done.Body = "Commit them or put them aside, then " + f.again() + "."
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: wtID}})
	default:
		gitFailed(done, f.failed(), res.Output, res.Err)
		done.Retry = retry
	}
}

func ignoredInTheWayWords(paths []string, own map[string]string, where, place, ref, branch, again string) string {
	sure := gitdiff.InTheWayWords(paths, own, " in "+where, ref, branch)
	unsure := gitdiff.InTheWayUnsureWords(paths, own, place)
	if sure == "" {
		return unsure
	}
	it := "it"
	if gitdiff.SureInTheWay(paths, own) > 1 {
		it = "them"
	}
	return strings.TrimSuffix(sure+": move "+it+" away, then "+again+". "+unsure, " ")
}

func sameFilesWhy(n int) string {
	if n == 1 {
		return "the same file would stop it again: move it away first"
	}
	return "the same files would stop it again: move them away first"
}

func ignoredInTheWayFact(paths []string, own map[string]string, where, place, ref, branch string) string {
	sure := gitdiff.InTheWayWords(paths, own, " in "+where, ref, branch)
	unsure := strings.TrimSuffix(gitdiff.InTheWayUnsureWords(paths, own, place), ".")
	if sure == "" || unsure == "" {
		return sure + unsure
	}
	return sure + "; " + unsure
}

func (a *App) placeNameOf(wtID core.ID) string {
	if _, wt, ok := a.worktreeOf(wtID); ok {
		return a.State.MachineName(wt.RemEnv)
	}
	return ""
}

func (a *App) worktreeName(wtID core.ID) string {
	if _, wt, ok := a.worktreeOf(wtID); ok {
		return wt.DisplayName()
	}
	return string(wtID)
}

func (a *App) baseCheckoutOf(sp core.Space, wt core.Worktree) (core.Worktree, error) {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return core.Worktree{}, errors.New(wt.DisplayName() + " has no branch checked out, so there is none to merge into its base")
	}
	a.fresh.mu.Lock()
	fr := a.fresh.wt(wt.ID).f
	a.fresh.mu.Unlock()
	base := fr.Base
	if !fr.Known || base == "" {
		return core.Worktree{}, fmt.Errorf("bento is still reading how %s stands against its base. Try again in a moment", wt.DisplayName())
	}
	if fr.IsBase || wt.Branch == base {
		return core.Worktree{}, fmt.Errorf("%s is the base's own checkout (%s), so there is no other branch to merge into it", wt.DisplayName(), wt.Branch)
	}
	w, why, found := a.State.BaseCheckoutFor(sp, wt, base)
	switch {
	case found:
		return w, nil
	case why != "":
		return core.Worktree{}, errors.New(why)
	}
	return core.Worktree{}, fmt.Errorf("No checkout of %s has %s checked out, so there is nothing to merge into", sp.Name, base)
}

func overwrittenFiles(out string) []string {
	var files []string
	in := false
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(l, "would be overwritten by merge"):
			in = true
		case in && strings.HasPrefix(l, "\t"):
			files = append(files, strings.TrimSpace(l))
		default:
			in = false
		}
	}
	return files
}

func (a *App) agentWord(wtID core.ID) string {
	sp, _, ok := a.worktreeOf(wtID)
	if !ok {
		return "claude"
	}
	cfg, _ := a.agentConfig(sp)
	return a.State.AgentTypeOf(cfg.Command).Name()
}

func conflictPrompt(f updateFacts, files []string, onto string) string {
	id := ""
	if w := mergedByIDWords(f, onto); w != "" {
		id = w + "\n\n"
	}
	return fmt.Sprintf("A %s of %s into %s stopped on conflicts in:\n\n%s\n\n%sResolve them, finish the %s, run the tests, and tell me what you chose.",
		f.verb(), f.ref, f.branch, strings.Join(files, "\n"), id, f.verb())
}

func mergedByIDWords(f updateFacts, onto string) string {
	if f.how == core.UpdateRebase || onto == "" || f.ref == onto {
		return ""
	}
	return short(onto) + " is " + f.ref + " as bento read it."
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
		r := a.gitAt(dir)
		err := gitdiff.UndoUpdate(a.Files, context.Background(), r, dir, ev.Before, ev.After)
		var head string
		var headErr error
		if err == nil {
			head, headErr = gitdiff.Head(context.Background(), r)
		}
		a.post(func() {
			now := a.now()
			n := core.Notice{Title: "Undone: " + wt.Branch + " is where it was before the update", Info: true, Kind: core.UpdateKind, WorktreeID: wtID, Until: now.Add(DoneNoticeFor)}
			var way *gitdiff.InTheWayError
			switch {
			case err == nil && headErr != nil:
				n = core.Notice{Kind: core.UpdateKind, WorktreeID: wtID}
				gitFailed(&n, "Could not read where "+wt.Branch+" is after the undo", "", headErr)
			case err == nil && head != ev.Before:
				n = core.Notice{Title: "Could not undo the update", Body: wt.Branch + " is on " + short(head) + " now, not on " + short(ev.Before) + " where it was before the update.", Kind: core.UpdateKind, WorktreeID: wtID}
			case errors.As(err, &way):
				n = core.Notice{Title: "Could not undo the update", Body: way.Path + " was written since and is not committed: going back would put the old file over it. Move it away or commit it, then reset by hand.", Kind: core.UpdateKind, WorktreeID: wtID}
			case errors.Is(err, gitdiff.ErrMovedOn):
				n = core.Notice{Title: "Could not undo the update", Body: wt.Branch + " has moved on since: it has commits or uncommitted changes that going back would throw away.", Kind: core.UpdateKind, WorktreeID: wtID}
			case err != nil:
				n = core.Notice{Kind: core.UpdateKind, WorktreeID: wtID}
				gitFailed(&n, "Could not undo the update", "", err)
			}
			a.apply(now, core.AddNotice{Notice: n})
			a.readFreshness(wtID)
			a.refreshChanges(wtID)
		})
	})
}

func (a *App) abortUpdate(now time.Time, ev core.UpdateAbortRequested) {
	wtID := ev.WorktreeID
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.dismissUpdateNotice(now, wtID)
	a.background(func() {
		err := gitdiff.AbortOwnUpdate(a.Files, context.Background(), a.realAt(dir), ev.Op, ev.From, ev.Onto)
		a.post(func() {
			now := a.now()
			n := core.Notice{Title: "Aborted: " + wt.Branch + " is as it was", Info: true, Kind: core.UpdateKind, WorktreeID: wtID, Until: now.Add(DoneNoticeFor)}
			var other *gitdiff.OtherOpenError
			switch {
			case errors.As(err, &other):
				n = core.Notice{Title: "Nothing was aborted", Body: "Another " + other.Open + " is open in " + wt.DisplayName() + " now, not this update's: it is left as it is.", Kind: core.UpdateKind, WorktreeID: wtID}
			case errors.Is(err, gitdiff.ErrNothingOpen):
				n = core.Notice{Title: "Nothing was aborted", Body: "No merge or rebase is open in " + wt.DisplayName() + ".", Kind: core.UpdateKind, WorktreeID: wtID, Until: now.Add(DoneNoticeFor)}
			case err != nil:
				n = core.Notice{Kind: core.UpdateKind, WorktreeID: wtID}
				gitFailed(&n, "Could not abort", "", err)
			}
			a.apply(now, core.AddNotice{Notice: n})
			a.readFreshness(wtID)
			a.refreshChanges(wtID)
		})
	})
}
