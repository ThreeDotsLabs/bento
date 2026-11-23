package app

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const (
	mergeAgentFetch = "fetch"
	mergeAgentOpen  = "open"
)

func mergeAgentTabTitle(ref string) string { return "Merge " + ref }

func mergeAgentStepName(kind, ref, agent string) string {
	if kind == mergeAgentFetch {
		return "Fetch " + ref
	}
	return "Open a " + agent + " tab to merge"
}

func (a *App) mergeWithAgent(now time.Time, wtID core.ID) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		return
	}
	a.fresh.mu.Lock()
	fr := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	if fr.Base != "" {
		a.mergeWithAgentOn(now, wtID, fr)
		return
	}
	a.withDefaultBranch(sp.ID, expandHome(a.Files, wt.Path), func(base string) {
		fr.Base = base
		a.mergeWithAgentOn(a.now(), wtID, fr)
	})
}

func (a *App) mergeWithAgentOn(now time.Time, wtID core.ID, fr core.Freshness) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	if _, running := a.State.RunningUpdate(wtID); running {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	base := fr.Base
	ref := fr.Ref
	if ref == "" {
		ref = "origin/" + base
	}
	branch := wt.Branch
	cfg, _ := a.agentConfig(sp)
	agent := a.State.AgentTypeOf(cfg.Command).Name()
	steps := []core.ProgressStep{
		{Kind: mergeAgentFetch, State: core.StepNow, Start: now, Name: mergeAgentStepName(mergeAgentFetch, ref, agent)},
		{Kind: mergeAgentOpen, Name: mergeAgentStepName(mergeAgentOpen, ref, agent)},
	}
	a.dismissUpdateNotice(now, wtID)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: "Merging " + ref + " into " + branch, Info: true, Kind: core.UpdateKind, WorktreeID: wtID,
		Progress: &core.NoticeProgress{Running: true, Steps: append([]core.ProgressStep(nil), steps...), Started: now},
	}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		err := gitdiff.FetchBranch(ctx, r, gitdiff.BaseTarget(ctx, r, base))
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
				done.Title, done.Body, done.Retry = "Could not fetch "+ref, lastGitLine(err.Error()), core.MergeWithAgent{WorktreeID: wtID}
				done.Progress.Output = err.Error()
			case incoming == 0:
				steps[0].State, steps[0].Sub = core.StepDone, "nothing new"
				steps = steps[:1]
				done.Progress.Steps = steps
				done.Title, done.Info, done.Until = branch+" is up to date with "+ref, true, ended.Add(DoneNoticeFor)
			default:
				steps[0].State, steps[0].Sub = core.StepDone, plural(incoming, "new commit", "new commits")
				steps[1].State, steps[1].Start, steps[1].End = core.StepDone, ended, ended
				done.Title, done.Info, done.Until = agent+" is merging "+ref+" into "+branch, true, ended.Add(DoneNoticeFor)
				if ag, ok := a.openMergeAgent(ended, wtID, ref, branch); ok {
					done.Actions = []core.NoticeAction{{Label: "Show Tab", Cmd: core.FocusAgent{ID: ag.ID}}}
				}
			}
			a.apply(ended, core.UpdateNotice{Notice: done})
			a.readFreshness(wtID)
		})
	})
}

func (a *App) openMergeAgent(now time.Time, wtID core.ID, ref, branch string) (core.Agent, bool) {
	before := len(a.State.Agents)
	a.apply(now, core.NewTab{
		WorktreeID: wtID, Kind: core.PaneAgent, Title: mergeAgentTabTitle(ref),
		Prompt:     a.State.Settings.Freshness.MergeAgentPromptFor(ref, branch),
		Background: a.State.ActiveWorktreeID != wtID,
	})
	if len(a.State.Agents) <= before {
		return core.Agent{}, false
	}
	return a.State.Agents[len(a.State.Agents)-1], true
}
