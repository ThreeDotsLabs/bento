package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const remEnvStopWait = 15 * time.Second

type remEnvStop struct {
	env   core.RemEnv
	panes []core.Pane
}

func (a *App) remEnvStopWork() []remEnvStop {
	var out []remEnvStop
	at := map[core.ID]int{}
	for _, ag := range a.State.RemEnvAgents() {
		_, wt, p, ok := a.State.Pane(ag.PaneID)
		if !ok {
			continue
		}
		i, seen := at[wt.RemEnv]
		if !seen {
			h, ok := a.State.RemEnv(wt.RemEnv)
			if !ok {
				continue
			}
			i = len(out)
			at[wt.RemEnv] = i
			out = append(out, remEnvStop{env: h})
		}
		out[i].panes = append(out[i].panes, p)
	}
	return out
}

func (a *App) stopRemEnvAgents(work []remEnvStop, stopped func(onLoop func())) (left int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), remEnvStopWait)
	defer cancel()
	for _, w := range work {
		n, herr := a.stopAgentsOn(ctx, w, stopped)
		if herr != nil {
			left += n
			err = herr
		}
	}
	return left, err
}

func (a *App) stopAgentsOn(ctx context.Context, w remEnvStop, stopped func(onLoop func())) (int, error) {
	api, release, err := a.remEnvAPIAsked(w.env)
	if err != nil {
		return len(w.panes), fmt.Errorf("bento couldn't reach %s: %w", w.env.Name, err)
	}
	defer release()
	left := 0
	var failed error
	for _, p := range w.panes {
		if cerr := api.CloseTerminal(ctx, p.RemEnvTerm); cerr != nil && !errors.Is(cerr, remenv.ErrNoTerminal) {
			left++
			failed = fmt.Errorf("%s: %w", w.env.Name, cerr)
			continue
		}
		stopped(func() {
			delete(a.remEnvsState().paneTerms, p.ID)
			a.apply(a.now(), core.SetPaneRemEnvTerm{PaneID: p.ID})
		})
	}
	return left, failed
}
