package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

func (a *App) sayDaemon(rel helper.Relay) {
	d := &core.Daemon{PID: rel.PID, Build: rel.Build, Own: a.HelperBuild, Since: rel.Since, NoTray: rel.NoTray}
	said := rel.FirstQuitSaid
	a.post(func() {
		now := a.now()
		d.Attached = now
		a.apply(now, core.SetDaemon{Daemon: d})
		if said {
			a.apply(now, core.FirstQuitSaid{})
		}
	})
}

func (a *App) tellQuitting(restart bool) {
	if restart {
		return
	}
	h := &a.helperRun
	h.relayMu.Lock()
	quitting := h.quitting
	h.relayMu.Unlock()
	if quitting == nil {
		return
	}
	_ = quitting(a.State.AsksFirstQuit(a.now()))
}

func (a *App) forgetEndedDaemon() {
	if a.State.Daemon == nil {
		return
	}
	h := &a.helperRun
	h.mu.Lock()
	ended := h.api == nil || h.api.Ended()
	h.mu.Unlock()
	if ended {
		a.apply(a.now(), core.SetDaemon{})
	}
}

func (a *App) getDaemon() map[string]any {
	now := a.now()
	r := a.State.DaemonRow(now)
	agents, shells := a.State.HelperKeeps()
	out := map[string]any{"runs": r.Runs, "says": r.Value, "kept_agents": agents, "kept_shell_tabs": shells}
	if r.Detail != "" {
		out["means"] = r.Detail
	}
	if d := a.State.Daemon; d != nil {
		if d.PID > 0 {
			out["process"] = d.PID
		}
		if d.Build != "" {
			out["build"] = core.BuildWords(d.Build)
		}
		if !d.Since.IsZero() {
			out["since"] = d.Since.Format(time.RFC3339)
		}
		if d.NoTray {
			out["tray"] = "this desktop shows no tray marks: Settings › Agents is where it shows"
		}
	}
	if r.Amber {
		out["doesnt_answer"] = true
		out["ways_on"] = "restart_agents with try_helper (asks it again) or end_helper (ends it and what it keeps)"
	}
	if a.helperUpdateDue() {
		out["update_waits"] = "this Bento can't take over from it: restart_agents with update_helper replaces it now, its agents resumed after"
	}
	return out
}
