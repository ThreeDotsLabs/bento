package app

import (
	"cmp"
	"context"
	"errors"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) updateBeforeRemoval(ctx context.Context, h core.RemEnv) (core.RemEnv, error) {
	var read struct {
		h   core.RemEnv
		due bool
	}
	read.h = h
	if err := a.onLoop(ctx, func() {
		cur, ok := a.State.RemEnv(h.ID)
		if !ok || a.RemEnvs.Carried == nil {
			return
		}
		read.h = cur
		c := a.RemEnvCarried(cur.Facts.Arch)
		read.due = remenvapi.UpdatedBeforeRemoval(cur.Revision, c.Revision)
	}); err != nil {
		return h, err
	}
	h, due := read.h, read.due
	if !due {
		return h, nil
	}
	older := h.Revision
	a.choreFirst(h.ID, "Updating bento's server on "+h.Name+" first…", core.RemEnvChoreStep{Kind: "server-first",
		Doing: "Updating bento's server on " + h.Name + " first",
		Done:  "Updated bento's server on " + h.Name + " first",
		Who:   "This Mac is updating bento's server on " + h.Name + " first, so that every conversation there can be copied"})
	uerr := a.updateThere(ctx, h)
	if ctx.Err() != nil {
		return h, ctx.Err()
	}
	if uerr != nil {
		why, held := said.Of(uerr), ""
		if a.onLoop(ctx, func() { held = a.remEnvLive(h.ID).UpdateNot }) == nil {
			why = cmp.Or(held, why)
		}
		a.choreAnyway(h.ID, older, why)
		return h, errors.New("bento couldn't update its server there first (" + why + "), so nothing was removed")
	}
	var now core.RemEnv
	id := h.ID
	if err := a.onLoop(ctx, func() { now, _ = a.State.RemEnv(id) }); err != nil {
		return h, err
	}
	h = now
	a.choreStep(h.ID, "uninstall")
	return h, nil
}

func (a *App) updateThere(ctx context.Context, h core.RemEnv) error {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return err
	}
	hello, err := api.Hello(ctx)
	var stats remenv.Stats
	if err == nil {
		stats, err = api.Stats(ctx, h.Docker)
	}
	release()
	if err != nil {
		return err
	}
	return a.sharedServerUpdate(ctx, h.ID, hello, stats, "before Remove Server", true)
}
