package app

import (
	"context"
	"errors"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (a *App) keptRuns(ctx context.Context, api remenv.API, h core.RemEnv, pane core.ID, id string, cols, rows int) (bool, error) {
	return keptRunsWaiting(ctx, api, id, cols, rows, func(ctx context.Context, err error) (remenv.API, func(), error) {
		for {
			front, werr := a.reachWait(ctx, h, pane, err)
			if werr != nil {
				return nil, nil, werr
			}
			front()
			api, _, release, ferr := a.remEnvAPIFresh(ctx, h)
			if ferr == nil {
				return api, release, nil
			}
			err = ferr
		}
	})
}

func keptRunsWaiting(ctx context.Context, api remenv.API, id string, cols, rows int, wait func(ctx context.Context, err error) (remenv.API, func(), error)) (bool, error) {
	waited := reachWaited(ctx)
	for {
		exited, err := api.ResizeTerminal(ctx, id, cols, rows)
		switch {
		case err == nil && !exited:
			return true, nil
		case err == nil || errors.Is(err, remenv.ErrNoTerminal):
			if waited {
				return false, errGoneThere
			}
			return false, nil
		case errors.Is(err, remenv.ErrOtherWire), ctx.Err() != nil:
			return false, err
		}
		next, release, werr := wait(ctx, err)
		if werr != nil {
			return false, werr
		}
		defer release()
		api, waited = next, true
	}
}
