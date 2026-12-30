package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) restartShell(ev core.ShellRestartRequested) {
	id := ev.PaneID
	if ev.HelperTerm != "" {
		a.helperRun.keep(id, ev.HelperTerm)
	}
	if _, ok := a.remEnvsState().paneTerms[id]; !ok && ev.RemEnvTerm != "" && a.State.PlaceIn(ev.RemEnv).ReachedThroughItsServer() {
		a.remEnvsState().paneTerms[id] = remEnvPaneTerm{remEnv: ev.RemEnv, term: ev.RemEnvTerm}
	}
	s, had := a.sessions.lookup(id)
	if had {
		a.saveHistory(id, s)
	}
	a.closeRemEnvPaneTerm(id)
	helperEnded := a.closeHelperPaneTerm(id)
	gone := func() {}
	if had {
		_, gone = a.closeSession(id)
	}
	_, _, p, ok := a.State.Pane(id)
	if _, have := a.sbx.containers[id]; have {
		a.closeSandboxedAfter(id, func() { gone(); helperEnded() })
	} else if ok && p.InSandbox && ev.HelperTerm != "" {
		a.dropKeptContainer(id)
	}
	delete(a.sbx.starting, id)
	delete(a.remEnvsState().shellStopped, id)
	a.looksAgain(id)
}

func (a *App) tellShellFront(now time.Time, id core.ID, s *session, argv []string) {
	unknown := false
	switch {
	case a.shellInContainer(id):
		argv, unknown = nil, s.term == nil || !s.term.PromptEmpty()
	case !a.frontSaid(id, s):
		return
	}
	line := strings.Join(argv, "\x00")
	if unknown {
		line = "\x00unknown"
	}
	if s.frontTold && s.toldFront == line {
		return
	}
	s.toldFront, s.frontTold = line, true
	a.apply(now, core.SetShellFront{PaneID: id, Argv: argv, Unknown: unknown})
}

func (a *App) shellInContainer(id core.ID) bool {
	sp, wt, p, ok := a.State.Pane(id)
	if !ok || p.Kind != core.PaneShell || !p.InSandbox {
		return false
	}
	if a.State.WorktreePlace(wt).SandboxIsAContainer() {
		return true
	}
	t := a.paneSandbox(sp, p).Type
	return t == core.SandboxDocker || t == core.SandboxVM
}

func (a *App) tickRollingShells() {
	var open []core.ID
	for _, r := range a.State.Rolling {
		for _, id := range r.Waiting {
			if _, drawn := a.sessions.lookup(id); drawn {
				continue
			}
			rp, _, ok := a.State.PaneRolling(id)
			if !ok || rp.Waits == core.RollWaitsReach {
				continue
			}
			if _, _, p, ok := a.State.Pane(id); ok && p.Kind == core.PaneShell {
				open = append(open, id)
			}
		}
	}
	for _, id := range open {
		a.Terminal(id)
	}
}

func (a *App) frontSaid(id core.ID, s *session) bool {
	switch {
	case a.foreground != nil:
		return true
	case s.front != nil:
		return a.remEnvsState().frontSaid(id)
	}
	return a.helperRun.frontSaid(id)
}

func (h *remEnvsRun) frontSaid(pane core.ID) bool {
	pt, ok := h.paneTerms[pane]
	if !ok {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, said := h.fronts[pt.term]
	return said
}

func (h *helperRun) frontSaid(pane core.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, kept := h.terms[pane]; !kept {
		return true
	}
	_, said := h.fg[pane]
	return said
}
