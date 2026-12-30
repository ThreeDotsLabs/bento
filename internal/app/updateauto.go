package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) autoUpdate(now time.Time, wtID core.ID) {
	a.autoUpdateThen(now, wtID, nil)
}

func (a *App) autoUpdateThen(now time.Time, wtID core.ID, then func(updateEnd)) {
	a.autoUpdateOn(now, wtID, updateOnto{}, then != nil, then)
}

type updateOnto struct {
	target gitdiff.Target
	retry  core.Command
}

func (a *App) autoUpdateOn(now time.Time, wtID core.ID, onto updateOnto, row bool, then func(updateEnd)) {
	actor := cmp.Or(a.actor, analytics.Bento)
	if then == nil {
		then = func(updateEnd) {}
	}
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(updateEnd{err: errors.New("the worktree is gone")})
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		then(updateEnd{err: errors.New("an update of " + wt.DisplayName() + " runs already: wait for its balloon to end")})
		return
	}
	a.fresh.mu.Lock()
	kept := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	facts := updateFacts{how: core.UpdateAuto, auto: true, branch: wt.Branch, ref: core.UpdateRef(kept), retry: onto.retry, place: a.State.MachineName(wt.RemEnv)}
	pin := ""
	if onto.target.Branch != "" {
		facts.ref, pin = onto.target.String(), core.PushPin(kept, onto.target.String())
	}
	own := a.ownOpenUpdate(wtID)
	a.dismissUpdateNotice(now, wtID)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: facts.running(), Info: true, Kind: core.UpdateKind, WorktreeID: wtID,
		Progress: &core.NoticeProgress{Running: true, Started: now},
	}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	var steps []core.ProgressStep
	at := a.State.WorktreePlace(wt)
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		base := wt.PR.Branch.BaseBranch()
		if base == "" {
			base = worktree.DefaultBranch(r)
		}
		branch := wt.Branch
		if h, err := r.Head(ctx); err == nil && h.Branch != "" {
			branch = h.Branch
		}
		var fetchErr error
		var fetched gitdiff.Target
		upstream := onto.target.Branch != "" && (branch != base || gitdiff.BaseTarget(ctx, r, base) != onto.target)
		switch {
		case upstream:
			fetched = onto.target
		case branch == base:
			fetched = gitdiff.BaseTarget(ctx, r, base)
		}
		if fetched.Branch != "" {
			began := a.now()
			a.post(func() {
				steps = []core.ProgressStep{{Kind: string(gitdiff.UpdateFetch), Name: "Fetch " + fetched.String(), State: core.StepNow, Start: began}}
				a.updateNotice(noticeID, func(n *core.Notice) {
					n.Progress = &core.NoticeProgress{Running: true, Steps: append([]core.ProgressStep(nil), steps...), Started: now}
				})
			})
			fetchErr = gitdiff.FetchBranch(ctx, r, fetched)
		}
		var st standing
		switch {
		case fetchErr != nil:
		case upstream:
			st = a.upstreamStanding(ctx, wt, dir, onto.target)
		default:
			st = a.freshStanding(ctx, sp.ID, wt, at, dir)
		}
		a.post(func() {
			if upstream {
				facts.pin = pin
			}
			ended := a.now()
			if len(steps) > 0 {
				steps[0].State, steps[0].End = core.StepDone, ended
			}
			if fetchErr != nil {
				steps[0].State = core.StepFailed
				facts.ref = fetched.String()
				res := gitdiff.UpdateResult{Err: fetchErr, Output: keptOutput(fetchErr), Stopped: gitdiff.UpdateFetch}
				a.autoEnded(ended, wtID, noticeID, facts, steps, now, res, row, actor, then)
				return
			}
			if st.err != nil {
				res := gitdiff.UpdateResult{Err: st.err, Output: keptOutput(st.err), Stopped: gitdiff.UpdateApply}
				a.autoEnded(ended, wtID, noticeID, facts, steps, now, res, row, actor, then)
				return
			}
			f := st.f
			facts.branch, facts.ref = st.branch, core.UpdateRef(f)
			if len(steps) > 0 {
				steps[0].Sub = "nothing new"
				if f.Behind > 0 {
					steps[0].Sub = plural(f.Behind, "new commit", "new commits")
				}
			}
			r := core.UpdateRowOf(core.UpdateRowIn{Fresh: f, Branch: st.branch, Agent: a.agentWord(wtID), Now: ended})
			switch {
			case f.Open != "" && own && (f.Open == "rebase" || f.Open == "merge"):
				facts.how = core.UpdateMerge
				if f.Open == "rebase" {
					facts.how = core.UpdateRebase
				}
				plan := updatePlan(facts)
				plan.Fetch, plan.Own = gitdiff.Target{}, true
				a.runPlan(ended, wtID, facts, plan, noticeID, steps, row, actor, then)
			case f.Open != "":
				res := gitdiff.UpdateResult{Open: f.Open, Err: errors.New(f.OpenWhy), Output: f.OpenWhy, Stopped: gitdiff.UpdateApply}
				a.autoEnded(ended, wtID, noticeID, facts, steps, now, res, row, actor, then)
			case f.UpdateDue() == "":
				a.autoStopped(ended, wtID, noticeID, steps, now, core.Notice{Title: facts.done(0), Info: true, Until: ended.Add(DoneNoticeFor)})
				then(updateEnd{facts: facts, note: facts.done(0)})
			case r.Act == core.UpdateActAgent:
				title := fmt.Sprintf("%s and %s conflict in %s", st.branch, facts.ref, plural(len(r.Files), "file", "files"))
				a.autoStopped(ended, wtID, noticeID, steps, now, core.Notice{
					Title: title, Body: conflictNames(r.Files) + ".\nNothing was changed.", NoNotNow: true,
					Actions: []core.NoticeAction{{Label: "Fix Conflicts with " + a.agentWord(wtID) + "…", Cmd: core.AskMergeWithAgent{WorktreeID: wtID, Rebase: r.Rebase, Ref: facts.pin}}},
				})
				then(updateEnd{facts: facts, conflicts: r.Files, err: fmt.Errorf("%s: %s; nothing was changed", strings.ToLower(title[:1])+title[1:], strings.Join(r.Files, ", "))})
			case r.Greyed:
				line := r.Line
				a.autoStopped(ended, wtID, noticeID, steps, now, core.Notice{
					Title: facts.failed(), Body: strings.ToUpper(line[:1]) + line[1:] + ". Nothing was changed: commit them or put them aside, then " + facts.again() + ".",
					Retry: facts.retryOf(wtID),
				})
				then(updateEnd{facts: facts, err: fmt.Errorf("%s has %s; nothing was changed", st.branch, line)})
			default:
				facts.how = f.UpdateDue()
				plan := updatePlan(facts)
				plan.Fetch, plan.Own = gitdiff.Target{}, own
				a.runPlan(ended, wtID, facts, plan, noticeID, steps, row, actor, then)
			}
		})
	})
}

func (a *App) upstreamStanding(ctx context.Context, wt core.Worktree, dir string, target gitdiff.Target) standing {
	r := a.gitAt(dir)
	branch := wt.Branch
	h, err := r.Head(ctx)
	if err == nil && h.Branch != "" {
		branch = h.Branch
	}
	st := standing{f: core.Freshness{Known: true, Base: branch, IsBase: true, Ref: target.String()}, branch: branch}
	if err == nil {
		if s := gitdiff.StoppedOf(h); s.Stops() {
			st.f.Open, st.f.OpenWhy = s.What, s.Refusal(branch)
		}
		st.f.StackNote = gitdiff.StackNoteNow(ctx, a.Files, r, h, stackLockAlive(a.State.WorktreePlace(wt)))
		st.head, st.refAt = string(h.Oid), target.Head(ctx, r)
		if st.refAt == "" {
			err = fmt.Errorf("%s has no branch %s", target.Remote, target.Branch)
		}
	}
	if err == nil {
		st.f.Ahead, err = gitdiff.CommitsAhead(ctx, r, st.refAt, st.head)
	}
	if err == nil {
		st.f.Behind, err = gitdiff.CommitsAhead(ctx, r, st.head, st.refAt)
	}
	if err == nil && st.f.Ahead > 0 && st.f.Behind > 0 {
		st.f.OwnMerges, err = gitdiff.HasMerges(ctx, r, st.refAt, st.head)
	}
	if err != nil {
		st.f.Err, st.err = said.Of(err), err
		if isGits(err) {
			st.f.Err = upperFirst(gitWhy("", err))
		}
		return st
	}
	a.readUncommitted(ctx, dir, &st)
	if checkDue(st.f) {
		st.f.Check = a.checkUpdate(ctx, dir, st)
	}
	return st
}

func (a *App) autoStopped(ended time.Time, wtID, noticeID core.ID, steps []core.ProgressStep, started time.Time, n core.Notice) {
	n.ID, n.Kind, n.WorktreeID = noticeID, core.UpdateKind, wtID
	n.Progress = &core.NoticeProgress{Steps: steps, Started: started, Ended: ended}
	a.apply(ended, core.UpdateNotice{Notice: n})
	a.readFreshness(wtID)
	a.landNext()
}

func (a *App) autoEnded(ended time.Time, wtID, noticeID core.ID, facts updateFacts, steps []core.ProgressStep, started time.Time, res gitdiff.UpdateResult, row bool, actor analytics.Actor, then func(updateEnd)) {
	done := core.Notice{ID: noticeID, Kind: core.UpdateKind, WorktreeID: wtID, Progress: &core.NoticeProgress{Output: res.Output, Steps: steps, Started: started, Ended: ended}}
	a.updateEnded(ended, &done, facts, res)
	a.apply(ended, core.UpdateNotice{Notice: done})
	if !row {
		a.endedFor(actor, analytics.WrapFailure(res.Err, worktreeUpdateFailed(facts, res)))
	}
	a.readFreshness(wtID)
	then(updateEnd{facts: facts, res: res})
	a.landNext()
}

func conflictNames(files []string) string {
	if len(files) <= updateConflictFiles {
		return strings.Join(files, ", ")
	}
	return strings.Join(files[:updateConflictFiles], ", ") + fmt.Sprintf(" and %d more", len(files)-updateConflictFiles)
}

func (a *App) fixConflicts(now time.Time, ev core.FixConflictsRequested) {
	if _, _, ok := a.worktreeOf(ev.WorktreeID); !ok {
		return
	}
	a.apply(now, core.NewTab{
		WorktreeID: ev.WorktreeID, Kind: core.PaneAgent, Title: "Fix conflicts",
		Prompt: ev.Task, Background: a.State.ActiveWorktreeID != ev.WorktreeID,
	})
}
