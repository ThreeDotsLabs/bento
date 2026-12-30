package app

import (
	"context"
	"io"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type termPlace struct {
	remEnv core.ID
}

func termPlaceOf(dir string) termPlace {
	id, _, ok, err := remenv.RemEnvPathOf(dir)
	if !ok || err != nil {
		return termPlace{}
	}
	return termPlace{remEnv: core.ID(id)}
}

func (pl termPlace) own(p string) string {
	if _, remote, ok, err := remenv.RemEnvPathOf(p); ok && err == nil {
		return remote
	}
	return p
}

func (a *App) startCommandIn(paneID core.ID, dir, command string, env []string) *term.Session {
	pl := termPlaceOf(dir)
	if pl.remEnv == "" {
		return a.startCommandOnMac(paneID, dir, command, append(env, a.ExtraEnv...))
	}
	return a.startCommandOnRemEnv(paneID, pl, dir, command, env)
}

func (a *App) startCommandOnMac(paneID core.ID, dir, command string, env []string) *term.Session {
	if a.StartTerminal == nil {
		return nil
	}
	cols, rows := a.startSize(paneID)
	s, err := a.StartTerminal(term.Options{Command: a.loginShell(), Args: []string{"-lc", command}, Dir: dirOrHome(a.Files, dir), Cols: cols, Rows: rows, Env: env, OnOutput: a.OnOutput})
	if err != nil {
		a.lookDidntStart(paneID, err)
		return nil
	}
	a.sessions.put(paneID, &session{term: s, started: a.now()})
	return s
}

func (a *App) startCommandOnRemEnv(paneID core.ID, pl termPlace, dir, command string, env []string) *term.Session {
	h, ok := a.State.RemEnv(pl.remEnv)
	if !ok || a.RemEnvs.Link == nil {
		return nil
	}
	known := a.remEnvsState().caps[h.ID]
	there := pl.own(dir)
	s := a.serverTerminalWith(paneID, h, a.paneGrid(paneID, false), func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		caps, err := remEnvCapsNow(ctx, known, api)
		if err != nil {
			return "", err
		}
		if !slices.Contains(caps, remenvapi.TerminalsCommand) {
			return "", &remenv.Failed{Sentence: h.NeedsNewerServer("Running a command there")}
		}
		return api.CreateTerminal(ctx, remenv.TermSpec{Dir: there, Command: command, Env: env, Cols: cols, Rows: rows})
	}, a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID))
	if s == nil {
		return nil
	}
	a.sessions.put(paneID, &session{term: s, started: a.now()})
	return s
}
