package app

import (
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

const runStopGrace = 5 * time.Second

func (a *App) startRun(now time.Time, paneID core.ID) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneRun {
		return
	}
	if w := a.fileWaits(sp.ID); w != nil {
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: "Not run: " + w.Error() + ".", Waits: true, At: now})
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptRun)
	if strings.TrimSpace(sc.Text) != strings.TrimSpace(p.Command) {
		cmd := strings.TrimSpace(p.Command)
		sc = core.Script{Kind: core.ScriptRun, Key: "run", Text: p.Command, Mine: sp.RunMine && sp.Run == cmd}
	}
	a.withScript(now, sp, sc, "Run in "+wt.DisplayName(), wt.ID, func(now time.Time, run bool) {
		if !run {
			a.apply(now, core.SetPaneStart{PaneID: paneID, Error: "Not run: you answered Don't Allow for " + sp.Name + "'s Run command.", At: now})
			return
		}
		a.runNow(now, paneID)
	})
}

func (a *App) runNow(now time.Time, paneID core.ID) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneRun {
		return
	}
	if p.RunStopping {
		return
	}
	if _, ok := a.sessions.lookup(paneID); ok {
		_, gone := a.closeSession(paneID)
		a.apply(now, core.RunStopping{PaneID: paneID, On: true})
		a.background(func() {
			gone()
			a.post(func() {
				a.apply(a.now(), core.RunStopping{PaneID: paneID})
				a.runNow(a.now(), paneID)
			})
		})
		return
	}
	a.startCommand(now, paneID)
	if s, ok := a.sessions.lookup(paneID); ok {
		s.cmdAt, s.outAt = now, now
		a.apply(now, core.ShellCommandStarted{PaneID: paneID, Line: p.Command})
	}
}

func (a *App) stopRun(paneID core.ID) {
	s, ok := a.sessions.lookup(paneID)
	if !ok {
		return
	}
	if _, exited := s.term.ExitCode(); exited {
		return
	}
	s.stopping = true
	t := s.term
	crash.Go("run stop", func() {
		pid := t.StartedPid()
		if pid <= 0 {
			return
		}
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		deadline := a.now().Add(runStopGrace)
		for a.now().Before(deadline) {
			if _, exited := t.ExitCode(); exited {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	})
}

func (a *App) saveSpaceRun(now time.Time, ev core.SpaceRunChanged) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok || sp.Path == "" {
		return
	}
	root := expandPath(a.Files, sp.Path)
	layer := spacefile.Mine
	if ev.Project {
		layer = spacefile.Project
	}
	if err := spacefile.SetRun(a.Files, root, layer, ev.Command); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".\nThe space keeps the change until bento quits.", SpacePath: sp.Path}})
		return
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[sp.ID] = f.Hash
		a.apply(now, core.SetSpaceRun{SpaceID: sp.ID, Command: f.Run, Mine: f.RunMine(), FromFile: true})
	}
}
