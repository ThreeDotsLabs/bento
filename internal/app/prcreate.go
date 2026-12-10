package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	CreateStepPush   = "push"
	CreateStepUpload = "upload"
	CreateStepCreate = "create"
)

type prCreateRun struct {
	steps     []core.ProgressStep
	cancel    context.CancelFunc
	cancelled bool
	site      string
}

func (a *App) CreatePRSteps(wt core.ID) []core.ProgressStep {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	if r := a.pulls.creating[wt]; r != nil {
		return slices.Clone(r.steps)
	}
	return nil
}

func (a *App) createBegin(now time.Time, wt core.Worktree, req core.CreatePR) {
	var steps []core.ProgressStep
	if req.Push {
		steps = append(steps, core.ProgressStep{Kind: CreateStepPush, Name: "Push"})
	}
	if n := len(req.Attachments); n > 0 {
		steps = append(steps, core.ProgressStep{Kind: CreateStepUpload, Name: "Upload " + plural(n, "file", "files")})
	}
	site := a.Host(wt.ID).Words.Site
	steps = append(steps, core.ProgressStep{Kind: CreateStepCreate, Name: "Create on " + site})
	a.pulls.mu.Lock()
	if a.pulls.creating == nil {
		a.pulls.creating = map[core.ID]*prCreateRun{}
	}
	a.pulls.creating[wt.ID] = &prCreateRun{steps: steps, site: site}
	a.pulls.mu.Unlock()
	first, name := CreateStepCreate, "Creating on "+site
	switch steps[0].Kind {
	case CreateStepPush:
		first, name = CreateStepPush, "Pushing "+wt.Branch
	case CreateStepUpload:
		first, name = CreateStepUpload, steps[0].Name
	}
	a.createStep(now, wt.ID, first, core.StepNow, name)
}

func (a *App) createStep(now time.Time, wt core.ID, kind string, state core.StepState, name string) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	r := a.pulls.creating[wt]
	if r == nil {
		return
	}
	for i := range r.steps {
		s := &r.steps[i]
		if s.Kind != kind {
			continue
		}
		s.State, s.Name = state, name
		switch state {
		case core.StepNow:
			if s.Start.IsZero() {
				s.Start = now
			}
		case core.StepDone, core.StepFailed:
			if s.Start.IsZero() {
				s.Start = now
			}
			s.End = now
		}
	}
}

func (a *App) createEnd(wt core.ID) {
	a.pulls.mu.Lock()
	delete(a.pulls.creating, wt)
	a.pulls.mu.Unlock()
}

func (a *App) createCancelled(wt core.ID) bool {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	r := a.pulls.creating[wt]
	return r != nil && r.cancelled
}

func (a *App) createStoppable(wt core.ID, cancel context.CancelFunc) bool {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	r := a.pulls.creating[wt]
	if r == nil || r.cancelled {
		return false
	}
	r.cancel = cancel
	return true
}

func (a *App) createSending(now time.Time, wt core.ID) bool {
	a.pulls.mu.Lock()
	r := a.pulls.creating[wt]
	stopped := r == nil || r.cancelled
	site := ""
	if !stopped {
		r.cancel, site = nil, r.site
	}
	a.pulls.mu.Unlock()
	if stopped {
		return false
	}
	a.createStep(now, wt, CreateStepCreate, core.StepNow, "Creating on "+site)
	return true
}

func (a *App) CreatePRStoppable(wt core.ID) bool {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	r := a.pulls.creating[wt]
	if r == nil || r.cancelled {
		return false
	}
	for _, s := range r.steps {
		if s.Kind == CreateStepCreate {
			return s.State == core.StepTodo
		}
	}
	return false
}

func (a *App) cancelCreatePR(wt core.ID) {
	a.pulls.mu.Lock()
	r := a.pulls.creating[wt]
	if r == nil {
		a.pulls.mu.Unlock()
		return
	}
	sent := false
	for _, s := range r.steps {
		if s.Kind == CreateStepCreate && s.State != core.StepTodo {
			sent = true
		}
	}
	if sent {
		a.pulls.mu.Unlock()
		return
	}
	r.cancelled = true
	cancel := r.cancel
	a.pulls.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.cancelPush(wt)
}

func (a *App) redraw() {
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func uploadingName(name, site string, i, n int) string {
	to := ""
	if site != "" {
		to = " to " + site
	}
	if n == 1 {
		return "Uploading " + name + to
	}
	return fmt.Sprintf("Uploading %s%s, %d of %d", name, to, i, n)
}
