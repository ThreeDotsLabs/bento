package app

import (
	"cmp"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) giveBackStart(now time.Time, req core.NewWorktree, failed *core.StartFailure) string {
	line := a.backLine(req)
	a.apply(now, core.GiveBackStart{Start: req, Failed: failed})
	return line
}

func (a *App) backLine(req core.NewWorktree) string {
	words := strings.TrimSpace(req.Prompt) != "" && req.Tab != core.PaneShell
	if !req.Sheet {
		if !words {
			return ""
		}
		return a.wordsBackLine(req.SpaceID)
	}
	what := "Your picks are"
	if words {
		what = "Your words and picks are"
	}
	if req.InFolder {
		return " " + what + " kept: " + core.EditAndRetryLabel + " brings them back."
	}
	line := " " + what + " back in " + a.State.KeyOf(core.KeyNewWorktree)
	if sp, ok := a.State.Space(req.SpaceID); ok && sp.Name != "" {
		line += " in " + sp.Name
	}
	return line + "."
}

func (a *App) startOfRun(run *createRun) core.NewWorktree {
	if req, ok := a.State.FirstTab(run.space, run.branch); ok {
		return req
	}
	return run.again()
}

func (a *App) runFailure(now time.Time, run *createRun, res worktree.CreateResult) *core.StartFailure {
	f := &core.StartFailure{At: now, Notice: run.notice}
	run.mu.Lock()
	for _, s := range run.steps {
		if s.State == core.StepFailed {
			f.Why = lowerFirst(s.Name)
		}
	}
	output, why := run.output.String(), run.failedWhy
	run.mu.Unlock()
	if f.Why == "" {
		f.Why = "could not create the worktree " + run.branch
	}
	if run.remEnv == "" {
		f.Said = said.GitSaid(res.Output, res.Err)
	} else {
		f.Said = cmp.Or(why, said.Why(output), said.Of(res.Err))
	}
	return f
}

func (a *App) startNotMade(now time.Time, req core.NewWorktree, sentence string, f core.StartFailure, retry bool) {
	sp, _ := a.State.Space(req.SpaceID)
	branch := strings.TrimSpace(req.Branch)
	title := "Could not create " + cmp.Or(branch, "the worktree")
	if req.InFolder {
		title = "Could not start the task in " + sp.Name
	}
	n := core.Notice{Kind: core.CreateKind, SpaceID: req.SpaceID, Branch: branch, Title: title,
		Body: sentence + " Nothing was created." + a.backLine(req), SpacePath: sp.Path,
		Actions: []core.NoticeAction{{Label: core.EditAndRetryLabel, Cmd: core.EditNewWorktree{SpaceID: req.SpaceID, Branch: branch}}}}
	if retry {
		n.Retry, n.RetryBeside = req, true
	}
	a.apply(now, core.AddNotice{Notice: n})
	f.At = now
	if len(a.State.Notices) > 0 {
		f.Notice = a.State.Notices[len(a.State.Notices)-1].ID
	}
	a.apply(now, core.GiveBackStart{Start: req, Failed: &f})
}

func (a *App) sheetRefused(now time.Time, cmd core.Command, err error) bool {
	req, ok := cmd.(core.NewWorktree)
	var refused core.ValidationError
	if !ok || !req.Sheet || !errors.As(err, &refused) || refused.Msg == "" {
		return false
	}
	if _, ok := a.State.Space(req.SpaceID); !ok {
		return false
	}
	a.startNotMade(now, req, sentenceCase(refused.Msg), core.StartFailure{Why: refused.Msg}, false)
	return true
}
