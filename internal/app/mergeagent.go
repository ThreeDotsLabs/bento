package app

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const (
	mergeAgentFetch = "fetch"
	mergeAgentOpen  = "open"
)

func mergeAgentTabTitle(rebase bool, ref string) string {
	if rebase {
		return "Rebase onto " + ref
	}
	return "Merge " + ref
}

func mergeAgentStepName(kind, ref, agent string, rebase, sent bool) string {
	switch {
	case kind == mergeAgentFetch:
		return "Fetch " + ref
	case sent && rebase:
		return "Tell " + agent + " to rebase"
	case sent:
		return "Tell " + agent + " to merge"
	case rebase:
		return "Open a " + agent + " tab to rebase"
	}
	return "Open a " + agent + " tab to merge"
}

func mergeAgentWords(rebase bool, ref, branch, agent string) (running, done string) {
	if rebase {
		return "Putting " + branch + " on top of " + ref, agent + " is putting " + branch + " on top of " + ref
	}
	return "Merging " + ref + " into " + branch, agent + " is merging " + ref + " into " + branch
}

func (a *App) mergeWithAgent(now time.Time, wtID core.ID, rebase bool, ref string, to core.ID) {
	a.mergeWithAgentThen(now, wtID, rebase, ref, to, nil)
}

func (a *App) mergeWithAgentThen(now time.Time, wtID core.ID, rebase bool, ref string, to core.ID, then func(rowResult)) {
	row := then != nil
	if then == nil {
		then = func(rowResult) {}
	}
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(rowResult{Err: errors.New("the worktree is gone")})
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		then(rowResult{Err: errors.New("an update of " + wt.DisplayName() + " runs already: wait for its balloon to end")})
		return
	}
	a.fresh.mu.Lock()
	fr := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	actor := cmp.Or(a.actor, analytics.Bento)
	if fr.Base != "" {
		a.mergeWithAgentOn(now, wtID, fr, rebase, ref, to, actor, row, then)
		return
	}
	a.withDefaultBranch(sp.ID, expandHome(a.Files, wt.Path), func(base string) {
		fr.Base = base
		a.mergeWithAgentOn(a.now(), wtID, fr, rebase, ref, to, actor, row, then)
	})
}

func (a *App) mergeWithAgentOn(now time.Time, wtID core.ID, fr core.Freshness, rebase bool, pinned string, to core.ID, actor analytics.Actor, row bool, then func(rowResult)) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		then(rowResult{Err: errors.New("the worktree is gone")})
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		then(rowResult{Err: errors.New("an update of " + wt.DisplayName() + " runs already: wait for its balloon to end")})
		return
	}
	dir := expandHome(a.Files, wt.Path)
	base := fr.Base
	ref := cmp.Or(pinned, fr.Ref)
	if ref == "" {
		ref = "origin/" + base
	}
	branch := wt.Branch
	cfg, _ := a.agentConfig(sp)
	agent := a.State.AgentTypeOf(cfg.Command).Name()
	if ag, ok := a.State.Agent(to); ok {
		agent = cmp.Or(ag.Name, agent)
	}
	sent := to != ""
	steps := []core.ProgressStep{
		{Kind: mergeAgentFetch, State: core.StepNow, Start: now, Name: mergeAgentStepName(mergeAgentFetch, ref, agent, rebase, sent)},
		{Kind: mergeAgentOpen, Name: mergeAgentStepName(mergeAgentOpen, ref, agent, rebase, sent)},
	}
	fetch := pinned == ""
	if !fetch {
		steps = []core.ProgressStep{{Kind: mergeAgentOpen, State: core.StepNow, Start: now, Name: mergeAgentStepName(mergeAgentOpen, ref, agent, rebase, sent)}}
	}
	running, doneTitle := mergeAgentWords(rebase, ref, branch, agent)
	a.dismissUpdateNotice(now, wtID)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: running, Info: true, Kind: core.UpdateKind, WorktreeID: wtID,
		Progress: &core.NoticeProgress{Running: true, Steps: append([]core.ProgressStep(nil), steps...), Started: now},
	}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		var err error
		if fetch {
			err = gitdiff.FetchBranch(ctx, r, gitdiff.BaseTarget(ctx, r, base))
		}
		incoming := 0
		if err == nil {
			incoming, _ = gitdiff.CommitsAhead(ctx, r, "HEAD", ref)
		}
		a.post(func() {
			ended := a.now()
			done := core.Notice{ID: noticeID, Kind: core.UpdateKind, WorktreeID: wtID, Progress: &core.NoticeProgress{Steps: steps, Started: now, Ended: ended}}
			steps[0].End = ended
			switch {
			case err != nil:
				steps[0].State = core.StepFailed
				steps[1].Sub = "not started"
				gitFailed(&done, "Could not fetch "+ref, "", err)
				done.Retry = core.MergeWithAgent{WorktreeID: wtID, Rebase: rebase, Ref: pinned, To: to}
				done.Progress.Output = keptOutput(err)
			case incoming == 0 && !fetch:
				steps[0].State, steps[0].Sub = core.StepDone, "nothing to bring in"
				done.Title, done.Info, done.Until = branch+" has every commit of "+ref, true, ended.Add(DoneNoticeFor)
				done.Body = "No agent was started."
			case incoming == 0:
				steps[0].State, steps[0].Sub = core.StepDone, "nothing new"
				steps = steps[:1]
				done.Progress.Steps = steps
				done.Title, done.Info, done.Until = branch+" has every commit of "+ref, true, ended.Add(DoneNoticeFor)
				done.Body = "No agent was started."
			default:
				if fetch {
					steps[0].State, steps[0].Sub = core.StepDone, plural(incoming, "new commit", "new commits")
				}
				last := len(steps) - 1
				steps[last].State, steps[last].Start, steps[last].End = core.StepDone, cmp.Or(steps[last].Start, ended), ended
				done.Title, done.Info, done.Until = doneTitle, true, ended.Add(DoneNoticeFor)
				if ag, ok := a.giveMergeTask(ended, wtID, to, ref, branch, rebase); ok {
					done.Actions = []core.NoticeAction{{Label: "Show Tab", Cmd: core.FocusAgent{ID: ag.ID}}}
				}
			}
			a.apply(ended, core.UpdateNotice{Notice: done})
			a.readFreshness(wtID)
			defer a.landNext()
			switch {
			case err != nil:
				failed := analytics.NewFailure(gitSentence("Could not fetch "+ref, "", err), func(u *reportpb.Usage) { u.Worktrees.UpdateFromMainFailed.Other++ })
				if !row {
					a.endedFor(actor, failed)
				}
				then(rowResult{Err: failed, Output: keptOutput(err)})
			case incoming == 0:
				then(rowResult{Note: done.Title + ": no agent started"})
			default:
				a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Worktrees.UpdatedFromMain.MergeWithAgent++ })
				where := " in a new tab"
				if sent {
					where = ": the task was sent to " + agent
				}
				then(rowResult{Note: done.Title + where})
			}
		})
	})
}

func (a *App) giveMergeTask(now time.Time, wtID, to core.ID, ref, branch string, rebase bool) (core.Agent, bool) {
	if ag, ok := a.State.Agent(to); ok && ag.WorktreeID == wtID {
		task := a.State.Settings.Freshness.AgentTaskFor(rebase, ref, branch, false)
		if err := a.Dispatch(now, core.QueuePrompt{AgentID: ag.ID, Text: task, At: now, Bentos: true}); err == nil {
			return ag, true
		}
	}
	return a.openMergeAgent(now, wtID, ref, branch, rebase)
}

func (a *App) openMergeAgent(now time.Time, wtID core.ID, ref, branch string, rebase bool) (core.Agent, bool) {
	before := len(a.State.Agents)
	a.apply(now, core.NewTab{
		WorktreeID: wtID, Kind: core.PaneAgent, Title: mergeAgentTabTitle(rebase, ref),
		Prompt:     a.State.MergeAgentTask(wtID, "", rebase, ref, branch),
		Background: a.State.ActiveWorktreeID != wtID,
	})
	if len(a.State.Agents) <= before {
		return core.Agent{}, false
	}
	return a.State.Agents[len(a.State.Agents)-1], true
}
