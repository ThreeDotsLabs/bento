package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

const landPut gitdiff.UpdateStep = "put"

const landWaitStep = "wait"

type landRead struct {
	main, branch           string
	head, mainAt           string
	arrive, lacks          int
	merges                 bool
	check                  *core.PullCheck
	openBase, openBranch   string
	openWhat               string
	clash, stay, dirty     []string
	ignored                []string
	ignoredIn, ignoredFrom string
	ignoredPlace           string
	ignoredOwn             map[string]string
	ignoredBranch          string
	touched                int
	brought                string
	err                    error
}

func landsFromRemEnv(wt, base core.Worktree) bool {
	return wt.RemEnv != "" && base.RemEnv == ""
}

func (a *App) landSyncOf(wt, base core.Worktree) remEnvMainSync {
	sync, _ := a.remEnvMainSyncOf(expandHome(a.Files, base.Path), wt)
	return sync
}

func landRef(wt core.Worktree) string {
	return fromRemEnvRefs + "land-" + string(wt.ID)
}

func (a *App) mainOnRemEnv(ctx context.Context, sync remEnvMainSync, main, at string) error {
	remEnv := a.gitAt(sync.worktree)
	if refAt(ctx, remEnv, at) != "" {
		return nil
	}
	if err := a.syncRemEnvMain(ctx, sync); err != nil {
		return err
	}
	if refAt(ctx, remEnv, at) == "" {
		_ = gitdiff.FetchBranch(ctx, remEnv, gitdiff.Origin(main))
	}
	if refAt(ctx, remEnv, at) == "" {
		return errors.New("the remote environment's clone doesn't have " + main + oswords.Say(" as this Mac has it, and neither this Mac nor origin could give it"))
	}
	return nil
}

func (a *App) readLand(ctx context.Context, wt, base core.Worktree, staged []string, sync remEnvMainSync) landRead {
	l := landRead{main: base.Branch, branch: wt.Branch}
	r, rb := a.gitAt(expandHome(a.Files, wt.Path)), a.gitAt(expandHome(a.Files, base.Path))
	h, err := r.Head(ctx)
	if err != nil {
		l.err = fmt.Errorf("%s couldn't be read: %w", wt.DisplayName(), err)
		return l
	}
	if h.Branch != "" {
		l.branch = h.Branch
	}
	bh, err := rb.Head(ctx)
	if err != nil {
		l.err = fmt.Errorf("%s's checkout couldn't be read: %w", l.main, err)
		return l
	}
	if s := gitdiff.StoppedOf(bh); s.Stops() {
		l.openBase, l.openWhat = s.Refusal(l.main), s.What
		return l
	}
	if s := gitdiff.StoppedOf(h); s.Stops() {
		l.openBranch, l.openWhat = s.Refusal(l.branch), s.What
		return l
	}
	both := r
	l.head = string(h.Oid)
	if landsFromRemEnv(wt, base) {
		oid, err := a.bringToMacRef(ctx, expandHome(a.Files, wt.Path), expandHome(a.Files, base.Path), "HEAD", landRef(wt), nil)
		if err != nil {
			l.err, _ = notBrought(l.branch, err)
			return l
		}
		l.head, l.brought, both = oid, landRef(wt), rb
	}
	l.mainAt = gitdiff.RefHead(ctx, both, "refs/heads/"+l.main)
	if l.mainAt == "" {
		l.err = fmt.Errorf("there is no branch %s to merge %s into", l.main, l.branch)
		return l
	}
	if l.arrive, err = gitdiff.CommitsAhead(ctx, both, l.mainAt, l.head); err == nil {
		l.lacks, err = gitdiff.CommitsAhead(ctx, both, l.head, l.mainAt)
	}
	if err != nil {
		l.err = fmt.Errorf("%s couldn't be compared with %s: %w", l.branch, l.main, err)
		return l
	}
	if l.lacks > 0 && l.brought != "" {
		if err := a.mainOnRemEnv(ctx, sync, l.main, l.mainAt); err != nil {
			l.err = err
			return l
		}
	}
	if l.lacks > 0 {
		if pushed := pushTarget(wt, l.branch).Head(ctx, r); pushed != "" {
			n, err := gitdiff.CommitsAhead(ctx, r, l.mainAt, pushed)
			l.merges = err == nil && n > 0
		}
		if !l.merges {
			l.dirty = trackedChanges(ctx, r, staged)
		}
		if l.arrive > 0 && len(l.dirty) == 0 {
			l.check = a.checkLand(ctx, expandHome(a.Files, wt.Path), l)
		}
	}
	if l.arrive > 0 {
		if l.ignored, l.ignoredOwn, err = gitdiff.IgnoredInTheWayBy(ctx, rb, git.Oid(l.mainAt), git.Oid(l.head), git.MergeCommit); err != nil {
			l.err = fmt.Errorf("%s's checkout couldn't be read: %w", l.main, err)
			return l
		}
		l.ignoredIn, l.ignoredFrom, l.ignoredPlace = base.DisplayName(), l.branch, a.State.MachineName(base.RemEnv)
		if len(l.ignored) == 0 && l.lacks > 0 {
			if l.ignored, l.ignoredOwn, err = gitdiff.IgnoredInTheWayBy(ctx, r, h.Oid, git.Oid(l.mainAt), landHow(l.merges)); err != nil {
				l.err = fmt.Errorf("%s couldn't be read: %w", wt.DisplayName(), err)
				return l
			}
			l.ignoredIn, l.ignoredFrom, l.ignoredBranch, l.ignoredPlace = wt.DisplayName(), l.main, l.branch, a.State.MachineName(wt.RemEnv)
		}
	}
	touched := slices.Clone(staged)
	if l.arrive > 0 {
		ch, err := gitdiff.RangeChanges(ctx, both, l.mainAt, l.head)
		if err != nil {
			l.err = fmt.Errorf("what %s changes couldn't be read: %w", l.branch, err)
			return l
		}
		for _, f := range ch.Files {
			touched = append(touched, f.Path)
			if f.OldPath != "" {
				touched = append(touched, f.OldPath)
			}
		}
	}
	slices.Sort(touched)
	touched = slices.Compact(touched)
	l.touched = len(touched)
	st, err := gitdiff.Status(ctx, rb)
	if err != nil {
		l.err = fmt.Errorf("%s's checkout couldn't be read: %w", l.main, err)
		return l
	}
	for _, f := range st.Files {
		if slices.Contains(touched, f.Path) {
			l.clash = append(l.clash, f.Path)
		} else {
			l.stay = append(l.stay, f.Path)
		}
	}
	return l
}

func trackedChanges(ctx context.Context, r git.Repo, staged []string) []string {
	ch, err := gitdiff.Status(ctx, r)
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range ch.Files {
		if f.Kind != gitdiff.Untracked && !slices.Contains(staged, f.Path) {
			out = append(out, f.Path)
		}
	}
	slices.Sort(out)
	return out
}

func (a *App) checkLand(ctx context.Context, dir string, l landRead) *core.PullCheck {
	c := a.checkerAt(dir)
	if l.merges {
		_, conflicts, err := c.MergeTree(ctx, git.Oid(l.head), git.Oid(l.mainAt))
		return checkVerdict(l.mainAt, conflicts, err)
	}
	v, err := c.RebaseCheck(ctx, git.RebaseCheck{Onto: git.Oid(l.mainAt), Upstream: git.Oid(l.mainAt), Tip: git.Oid(l.head)})
	return checkVerdict(l.mainAt, v.Conflicts, err)
}

func (l landRead) conflictsWords(files []string) string {
	them := "them"
	if l.lacks == 1 {
		them = "it"
	}
	how := "putting " + l.branch + " on top of " + them
	if l.merges {
		how = "merging " + them + " into " + l.branch
	}
	return fmt.Sprintf("%s has %s not in %s, and %s stops on conflicts in %s.", l.main, plural(l.lacks, "commit", "commits"), l.branch, how, conflictNames(files))
}

func (l landRead) conflictsForAgent(files []string, word string) string {
	typed := "git rebase " + l.main
	how := "puts " + l.branch + " on top of " + l.main
	if l.merges {
		typed = "git merge " + l.main
		how = "merges " + l.main + " into " + l.branch
	}
	return fmt.Sprintf("%s has %s not in %s, and bringing them together stops on conflicts in %s. Nothing was changed. "+
		"update_worktree with action update doesn't resolve them: it stages %q, a new %s tab that %s and resolves them once the user approves. "+
		"To resolve them yourself, %s in your worktree (it doesn't stop before a file git ignores would be written over: read git status --ignored first), then stage merge_into_base again",
		l.main, plural(l.lacks, "commit", "commits"), l.branch, strings.Join(files, ", "),
		"Fix conflicts in "+l.branch+" with "+word, word, how, typed)
}

func (l landRead) onTopWords() string {
	them := "them"
	if l.lacks == 1 {
		them = "it"
	}
	if l.merges {
		return fmt.Sprintf("%s had %s not in %s: bento merged %s into %s first. No conflicts; not re-tested.", l.main, plural(l.lacks, "commit", "commits"), l.branch, them, l.branch)
	}
	return fmt.Sprintf("%s had %s not on this branch: bento put it on top of %s first. No conflicts; not re-tested.", l.main, plural(l.lacks, "commit", "commits"), them)
}

func (l landRead) dirtyWords() string {
	return l.branch + " has uncommitted changes in " + strings.Join(l.dirty, ", ") + ": git won't put it on top of " + l.main + "'s new commits over them"
}

func landClashWords(main, branch string, files []string) string {
	return main + "'s checkout has uncommitted changes to " + strings.Join(files, ", ") + ", which " + branch + "'s commits change too. Nothing was changed: commit them there or put them aside, then merge again."
}

type landWait struct {
	base, branch core.ID
	notice       core.ID
	run          func(now time.Time)
}

func (a *App) landRunning(base, branch core.ID) (string, bool) {
	waiting := map[core.ID]bool{}
	for _, w := range a.landWaits {
		waiting[w.notice] = true
	}
	for _, n := range a.State.Notices {
		if n.Kind == core.UpdateKind && n.Progress != nil && n.Progress.Running && !waiting[n.ID] && (n.WorktreeID == base || n.WorktreeID == branch) {
			return n.Title, true
		}
	}
	return "", false
}

func (a *App) landNext() {
	for i := 0; i < len(a.landWaits); i++ {
		w := a.landWaits[i]
		if slices.ContainsFunc(a.landWaits[:i], func(o landWait) bool { return o.base == w.base }) {
			continue
		}
		if _, busy := a.landRunning(w.base, w.branch); busy {
			continue
		}
		a.landWaits = slices.Delete(a.landWaits, i, i+1)
		w.run(a.now())
		i = -1
	}
}

func (a *App) mergeIntoBase(now time.Time, wtID core.ID, row, quiet bool, by core.ID, actor analytics.Actor, then func(updateEnd)) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(updateEnd{err: errors.New("the worktree is gone")})
		return
	}
	base, err := a.baseCheckoutOf(sp, wt)
	if err != nil {
		if !row {
			a.fresh.mu.Lock()
			name := a.fresh.wt(wt.ID).f.Base
			a.fresh.mu.Unlock()
			if name == "" {
				name = "main"
			}
			a.apply(now, core.AddNotice{Notice: mergeFailedNotice("Could not merge "+wt.Branch+" into "+name, wt.ID, err)})
		}
		then(updateEnd{err: err})
		return
	}
	facts := landFacts(base, wt, quiet)
	title, busy := a.landRunning(base.ID, wt.ID)
	queued := slices.ContainsFunc(a.landWaits, func(w landWait) bool { return w.base == base.ID })
	if busy || queued {
		what := "the update of " + base.Branch + " asked before it"
		if busy {
			what = title
		}
		a.apply(now, core.AddNotice{Notice: core.Notice{
			Title: facts.running(), Info: true, Kind: core.UpdateKind, WorktreeID: base.ID, Hidden: quiet,
			Body: "It waits for " + what + " to end, then runs against " + base.Branch + " as it is then.",
			Progress: &core.NoticeProgress{Running: true, Started: now, Steps: []core.ProgressStep{
				{Kind: landWaitStep, Name: "Wait for the update before it", State: core.StepNow, Start: now},
			}},
		}})
		id := a.State.Notices[len(a.State.Notices)-1].ID
		a.landWaits = append(a.landWaits, landWait{base: base.ID, branch: wt.ID, notice: id, run: func(at time.Time) {
			a.landNow(at, wtID, id, row, quiet, by, actor, then)
		}})
		return
	}
	a.dismissUpdateNotice(now, base.ID)
	a.landNow(now, wtID, "", row, quiet, by, actor, then)
}

func landFacts(base, wt core.Worktree, quiet bool) updateFacts {
	return updateFacts{how: core.UpdateMergeIntoBase, branch: base.Branch, ref: wt.Branch, from: wt.ID, quiet: quiet}
}

func (a *App) landNow(now time.Time, wtID, notice core.ID, row, quiet bool, by core.ID, actor analytics.Actor, then func(updateEnd)) {
	sp, wt, ok := a.worktreeOf(wtID)
	var base core.Worktree
	err := errors.New("the worktree is gone")
	if ok {
		base, err = a.baseCheckoutOf(sp, wt)
	}
	if err != nil {
		if notice != "" {
			a.apply(now, core.DismissNotice{ID: notice})
		}
		if ok && !row {
			a.apply(now, core.AddNotice{Notice: mergeFailedNotice("Could not merge "+wt.Branch, wt.ID, err)})
		}
		then(updateEnd{err: err})
		a.landNext()
		return
	}
	facts := landFacts(base, wt, quiet)
	progress := &core.NoticeProgress{Running: true, Started: now}
	if !slices.ContainsFunc(a.State.Notices, func(n core.Notice) bool { return n.ID == notice }) {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: facts.running(), Info: true, Kind: core.UpdateKind, WorktreeID: base.ID, Progress: progress, Hidden: quiet}})
		notice = a.State.Notices[len(a.State.Notices)-1].ID
	} else {
		a.updateNotice(notice, func(n *core.Notice) { n.Title, n.Body, n.Progress = facts.running(), "", progress })
	}
	then = a.landThen(wt.ID, then)
	sync := a.landSyncOf(wt, base)
	a.background(func() {
		l := a.readLand(context.Background(), wt, base, nil, sync)
		a.post(func() { a.landDecide(a.now(), wt, base, notice, now, facts, l, row, by, actor, then) })
	})
}

func (a *App) landThen(wtID core.ID, then func(updateEnd)) func(updateEnd) {
	return func(end updateEnd) {
		a.readFreshness(wtID)
		a.refreshChanges(wtID)
		then(end)
	}
}

func (a *App) landDecide(ended time.Time, wt, base core.Worktree, notice core.ID, started time.Time, facts updateFacts, l landRead, row bool, by core.ID, actor analytics.Actor, then func(updateEnd)) {
	facts.ref = l.branch
	retry := core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMergeIntoBase}
	stop := func(n core.Notice, err error) {
		a.autoStopped(ended, base.ID, notice, nil, started, n)
		then(updateEnd{facts: facts, err: err})
	}
	inTheWay := func(body string, in core.ID) {
		stop(core.Notice{Title: facts.failed(), Body: body, Lands: wt.ID,
			Actions: []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: in}}}},
			stepError{err: errors.New(facts.failed() + ": " + body), noRetry: true, retryWhy: "the uncommitted changes are still in the way"})
	}
	switch {
	case l.err != nil:
		n := core.Notice{Retry: retry, Lands: wt.ID}
		gitFailed(&n, facts.failed(), "", l.err)
		stop(n, errors.New(gitSentence(facts.failed(), "", l.err)))
	case l.openBase != "" || l.openBranch != "":
		where, why := l.main, l.openBase
		if why == "" {
			where, why = l.branch, l.openBranch
		}
		stop(core.Notice{
			Title: fmt.Sprintf("A %s is open in %s", l.openWhat, where),
			Body:  "It was not started by this merge, so nothing was run. Finish or abort it first (git " + l.openWhat + " --continue or --abort), then merge again.",
			Retry: retry,
		}, errors.New(why))
	case l.arrive == 0:
		a.autoStopped(ended, base.ID, notice, nil, started, core.Notice{Title: facts.done(0), Info: true, Until: ended.Add(DoneNoticeFor), Hidden: facts.quiet})
		then(updateEnd{facts: facts, note: facts.done(0)})
	case len(l.ignored) > 0:
		body := ignoredInTheWayWords(l.ignored, l.ignoredOwn, l.ignoredIn, l.ignoredPlace, l.ignoredFrom, l.ignoredBranch, "merge again")
		stop(core.Notice{Title: facts.failed(), Body: body, Lands: wt.ID},
			stepError{err: errors.New(facts.failed() + ": " + body), noRetry: true, retryWhy: map[bool]string{true: "the ignored file is still in the way", false: "the ignored files are still in the way"}[len(l.ignored) == 1]})
	case len(l.clash) > 0:
		inTheWay(landClashWords(l.main, l.branch, l.clash), base.ID)
	case len(l.dirty) > 0:
		inTheWay("Uncommitted changes in "+strings.Join(l.dirty, ", ")+" in "+l.branch+": git won't put "+l.branch+" on top of "+l.main+"'s new commits over them. Nothing was changed: commit them or put them aside, then merge again.", wt.ID)
	case l.check != nil && l.check.Verdict == core.PullConflicts:
		a.landConflicts(ended, wt, base, notice, started, nil, "", facts, l, l.check.Files, by, then)
	default:
		a.landRun(wt, base, notice, started, facts, l, row, by, actor, then)
	}
}

func (a *App) landConflicts(ended time.Time, wt, base core.Worktree, notice core.ID, started time.Time, steps []core.ProgressStep, output string, facts updateFacts, l landRead, files []string, by core.ID, then func(updateEnd)) {
	n := core.Notice{
		Title: facts.failed(), Body: l.conflictsWords(files), NoNotNow: true, Lands: wt.ID,
		Actions: []core.NoticeAction{{
			Label: "Fix Conflicts with " + a.agentWord(wt.ID) + "…",
			Cmd:   core.AskMergeWithAgent{WorktreeID: wt.ID, Rebase: !l.merges, Ref: l.main},
		}},
	}
	if ag, ok := a.State.AgentForPane(by); ok && by != "" {
		n.Told = ag.ID
		n.Actions = append(n.Actions, core.NoticeAction{Label: "Show Tab", Cmd: core.FocusAgent{ID: ag.ID}, Plain: true})
	}
	a.autoStopped(ended, base.ID, notice, steps, started, n)
	if output != "" {
		a.updateNotice(notice, func(n *core.Notice) { n.Progress.Output = output })
	}
	then(updateEnd{facts: facts, err: stepError{err: errors.New(l.conflictsForAgent(files, a.agentWord(wt.ID))), noRetry: true, retryWhy: "the conflicts stay until they are resolved in " + l.branch, output: output}})
}

func (a *App) landedAway(now time.Time, wtID core.ID) {
	for _, n := range slices.Clone(a.State.Notices) {
		if n.Lands == wtID {
			a.apply(now, core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) landRun(wt, base core.Worktree, notice core.ID, started time.Time, facts updateFacts, l landRead, row bool, by core.ID, actor analytics.Actor, then func(updateEnd)) {
	ff := gitdiff.Update{Ref: cmp.Or(l.brought, l.branch), How: git.MergeFastForward}
	if l.lacks == 0 {
		a.runPlan(a.now(), base.ID, facts, ff, notice, nil, row, actor, then)
		return
	}
	facts.onTop = l.onTopWords()
	name, how := "Rebase "+l.branch, git.Rebase
	if l.merges {
		name, how = "Merge into "+l.branch, git.MergeCommit
	}
	began := a.now()
	steps := []core.ProgressStep{
		{Kind: string(landPut), Name: name, State: core.StepNow, Start: began},
		{Kind: string(gitdiff.UpdateApply), Name: updateStepName(gitdiff.UpdateApply, core.StepTodo, facts)},
	}
	a.updateNotice(notice, func(n *core.Notice) {
		n.Progress = &core.NoticeProgress{Running: true, Steps: slices.Clone(steps), Started: started}
	})
	dir := expandHome(a.Files, wt.Path)
	sp, _, _ := a.worktreeOf(wt.ID)
	facts.held = a.quitHold(core.ID("land:" + string(wt.ID)))
	held := facts.held
	hold := landHold(wt.DisplayName(), facts.branch)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		ctx := context.Background()
		onto := l.main
		if l.brought != "" {
			onto = l.mainAt
		}
		r := a.realAt(dir)
		put := gitdiff.RunUpdate(a.Files, ctx, r, gitdiff.Update{Ref: onto, How: how}, gitHooks(ctx, sp, r, dir), func(gitdiff.UpdateStep, time.Time) {})
		var abortErr error
		if len(put.Conflicts) > 0 {
			abortErr = gitdiff.AbortOwnUpdate(a.Files, ctx, a.realAt(dir), map[git.MergeHow]string{git.Rebase: "rebase", git.MergeCommit: "merge"}[how], put.Before, put.Onto)
			if errors.Is(abortErr, gitdiff.ErrNothingOpen) {
				abortErr = nil
			}
		}
		if put.Err == nil && l.brought != "" {
			if _, err := a.bringToMacRef(ctx, dir, expandHome(a.Files, base.Path), "HEAD", l.brought, nil); err != nil {
				put.Err, put.Output = notBrought(l.branch, err)
			}
		}
		if put.Err != nil {
			held.leave(holdFailedWords(put.Err))
		}
		a.post(func() {
			ended := a.now()
			steps[0].End = ended
			if put.Err == nil {
				steps[0].State, steps[0].Sub = core.StepDone, plural(l.arrive, "commit", "commits")+" on top"
				if l.merges {
					steps[0].Sub = plural(l.lacks, "commit", "commits") + " merged"
				}
				a.runPlan(ended, base.ID, facts, ff, notice, steps[:1], row, actor, then)
				return
			}
			steps[0].State, steps[1].Sub = core.StepFailed, "not started"
			switch {
			case len(put.Conflicts) > 0 && abortErr == nil:
				a.landConflicts(ended, wt, base, notice, started, steps, put.Output, facts, l, put.Conflicts, by, then)
			case len(put.Conflicts) > 0:
				res := put
				res.Err = fmt.Errorf("%w; taking it back failed: %v", put.Err, abortErr)
				f := updateFacts{how: core.UpdateRebase, branch: l.branch, ref: l.main, place: a.State.MachineName(wt.RemEnv)}
				if l.merges {
					f.how = core.UpdateMerge
				}
				done := core.Notice{ID: notice, Kind: core.UpdateKind, WorktreeID: wt.ID, Progress: &core.NoticeProgress{Output: put.Output, Steps: steps, Started: started, Ended: ended}}
				a.updateEnded(ended, &done, f, res)
				a.apply(ended, core.UpdateNotice{Notice: done})
				a.landNext()
				then(updateEnd{facts: f, res: res})
			default:
				n, err := putStopped(wt, l.main, facts, put)
				a.autoStopped(ended, base.ID, notice, steps, started, n)
				a.updateNotice(notice, func(n *core.Notice) { n.Progress.Output = put.Output })
				then(updateEnd{facts: facts, err: err})
			}
		})
	})
}

func notBrought(branch string, err error) (error, string) {
	var c *gitcmd.Error
	var f *git.Failure
	switch {
	case errors.As(err, &f):
		err = f
	case errors.As(err, &c):
		err = c
	}
	return fmt.Errorf("%s's commits %s: %w", branch, oswords.Say("weren't brought to this Mac"), err), gitOutput(err)
}

func landHow(merges bool) git.MergeHow {
	if merges {
		return git.MergeCommit
	}
	return git.Rebase
}

func putStopped(wt core.Worktree, main string, facts updateFacts, put gitdiff.UpdateResult) (core.Notice, error) {
	var way *gitdiff.InTheWayError
	if errors.As(put.Err, &way) {
		words := ignoredInTheWayWords(way.Paths, way.Own, wt.DisplayName(), facts.place, main, way.Branch, "merge again")
		n := core.Notice{Lands: wt.ID, Title: facts.failed(), Body: words}
		return n, stepError{err: errors.New(facts.failed() + ": " + words), noRetry: true,
			retryWhy: sameFilesWhy(len(way.Paths))}
	}
	n := core.Notice{Retry: core.UpdateFromMain{WorktreeID: wt.ID, How: core.UpdateMergeIntoBase}, Lands: wt.ID}
	gitFailed(&n, facts.failed(), put.Output, put.Err)
	return n, stepError{err: errors.New(gitSentence(facts.failed(), put.Output, put.Err)), output: put.Output}
}
