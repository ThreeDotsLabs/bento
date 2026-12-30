package app

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) remEnvLinkLost(ctx context.Context, h core.RemEnv) bool {
	if a.remEnvFiles.clients.ended(h.ID) {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, _, release, err := a.remEnvAPIFresh(ctx, h)
	if err != nil {
		return true
	}
	release()
	return false
}

func (a *App) resumeOnDrop(ctx context.Context, caller core.ID, envs []core.RemEnv, step func(ctx context.Context) error) error {
	var sw *remEnvWait
	waits := &a.remEnvsState().waits
	defer func() {
		if sw != nil {
			waits.close(caller, sw)
		}
	}()
	for {
		err := step(ctx)
		if err == nil || errors.Is(err, errStartCancelled) {
			return err
		}
		lost := slices.IndexFunc(envs, func(h core.RemEnv) bool { return a.remEnvLinkLost(ctx, h) })
		if lost < 0 {
			return err
		}
		if sw == nil {
			sw = waits.open(caller)
		}
		h := envs[lost]
		a.post(func() { _ = a.Dispatch(a.now(), core.ContinueWaits{PaneID: caller, RemEnv: h.Name}) })
		wait := startWaitFirst
		for back := false; !back; {
			select {
			case <-sw.cancel:
				a.post(func() { _ = a.Dispatch(a.now(), core.ContinueWaits{PaneID: caller}) })
				return errStartCancelled
			case <-ctx.Done():
				return ctx.Err()
			case <-sw.now:
			case <-time.After(wait):
				wait = min(wait*2, startWaitMost)
			}
			back = !slices.ContainsFunc(envs, func(h core.RemEnv) bool { return a.remEnvLinkLost(ctx, h) })
		}
		a.post(func() { _ = a.Dispatch(a.now(), core.ContinueWaits{PaneID: caller}) })
	}
}

type ignoredCopy struct {
	made     []string
	wrote    []gitdiff.Wrote
	copied   int64
	cut      string
	on       func(copied int64)
	wroteNow func(wrote []gitdiff.Wrote)
}

func (c *ignoredCopy) once(ctx context.Context, a *App, s continueSide) error {
	if c.cut != "" {
		if err := gitdiff.RemoveInside(a.Files, s.dst, c.cut); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		c.made = slices.DeleteFunc(c.made, func(rel string) bool { return rel == c.cut })
		c.wrote = slices.DeleteFunc(c.wrote, func(w gitdiff.Wrote) bool { return w.Path == c.cut })
		c.cut = ""
	}
	there, err := gitdiff.Hold(a.Files, s.dst)
	if err != nil {
		return err
	}
	defer there.Close()
	made := func(rel string, n int64) {
		c.made = append(c.made, rel)
		if w, err := there.WrittenAs(rel); err == nil {
			c.wrote = append(c.wrote, w)
		}
		c.copied += n
		if c.on != nil {
			c.on(c.copied)
		}
		if c.wroteNow != nil {
			c.wroteNow(c.wrote)
		}
	}
	switch {
	case s.skipKeys != nil:
		err = gitdiff.CopyIgnoredBut(ctx, a.Files, s.src, s.dst, s.ignored, cmp.Or(s.moveID, "keys-"+randomRunID()), s.skipKeys, made)
	case s.moveID == "":
		err = gitdiff.CopyIgnored(ctx, a.Files, s.src, s.dst, s.ignored, made)
	default:
		err = gitdiff.CopyIgnoredAs(ctx, a.Files, s.src, s.dst, s.ignored, s.moveID, made)
	}
	var cut gitdiff.CopyCut
	if errors.As(err, &cut) {
		c.cut = cut.Rel
	}
	return err
}

func (s continueSide) linksOf() []core.RemEnv {
	var out []core.RemEnv
	if s.toEnv.ID != "" {
		out = append(out, s.toEnv)
	}
	if s.fromRemEnv != nil && s.fromRemEnv.remEnv.ID != s.toEnv.ID {
		out = append(out, s.fromRemEnv.remEnv)
	}
	return out
}

func (a *App) resumingCopy(ctx context.Context, s continueSide, step func(ctx context.Context) error) error {
	links := s.linksOf()
	if !s.moves || s.caller == "" || len(links) == 0 {
		return step(ctx)
	}
	return a.resumeOnDrop(ctx, s.caller, links, step)
}
