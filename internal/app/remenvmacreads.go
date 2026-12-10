package app

import (
	"fmt"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (a *App) shownRemEnvs() []core.RemEnv {
	var out []core.RemEnv
	for _, h := range a.State.Settings.RemEnvs {
		if h.Setup.State == core.SetupDone {
			out = append(out, h)
		}
	}
	return out
}

func (a *App) remEnvsCPUOut() []map[string]any {
	var out []map[string]any
	for _, h := range a.shownRemEnvs() {
		row := map[string]any{"remote_environment": h.Name, "as": "as " + h.Name + "'s server last reported it"}
		l, ok := a.RemEnvLive(h.ID)
		if !ok || l.At.IsZero() {
			row["state"] = "not read yet"
			out = append(out, row)
			continue
		}
		s := l.Stats
		busy := strconv.FormatFloat(s.Load, 'f', 1, 64)
		if s.Cores > 0 {
			busy += " of " + strconv.Itoa(s.Cores) + " cores"
		}
		row["busy"] = busy
		if s.MemoryTotal > 0 {
			row["memory"] = remenv.GB(s.MemoryTotal-s.MemoryAvailable) + " of " + remenv.GB(s.MemoryTotal)
		}
		row["bento_server_memory"] = remenv.MB(s.ServerMemory)
		row["agents_running_there"] = s.Agents
		row["read"] = core.FormatDuration(a.clock().Sub(l.At)) + " ago"
		if l.Problem != "" {
			row["problem"] = l.Problem
		}
		out = append(out, row)
	}
	return out
}

func (a *App) remEnvsSandboxesOut() []map[string]any {
	var out []map[string]any
	for _, h := range a.shownRemEnvs() {
		row := map[string]any{"remote_environment": h.Name, "docker": remEnvDockerOut(h)}
		if !h.Looked.IsZero() {
			row["checked"] = core.FormatDuration(a.clock().Sub(h.Looked)) + " ago"
		}
		v, ok := a.RemEnvIsolationOf(h.ID)
		switch {
		case !ok && h.Unverified != nil:
			row["isolation"] = a.State.RemEnvUnverifiedWords(h) + " Verify on the Sandboxes page runs the checks again."
		case !ok:
			row["isolation"] = "not verified yet: Verify on the Sandboxes page runs the checks from a sandbox made as an agent's there"
		case v.Running:
			row["isolation"] = "Verify runs now"
		case v.Err != "":
			row["isolation"] = "Verify couldn't run: " + v.Err
			if r, ok := a.RemEnvIsolationRun(h.ID); ok && r.Output != "" {
				row["output_tail"] = failedOutputTold(r.Output)
			}
		default:
			held, through := 0, []string{}
			for _, c := range v.Checks {
				if c.Held {
					held++
				} else {
					through = append(through, c.Name+": "+c.Detail)
				}
			}
			row["isolation"] = fmt.Sprintf("verified %s ago: %d of %d checks held, as %s reported them", core.FormatDuration(a.clock().Sub(v.At)), held, len(v.Checks), h.Name)
			if len(through) > 0 {
				row["got_through"] = through
			}
		}
		out = append(out, row)
	}
	return out
}

func remEnvDockerOut(h core.RemEnv) string {
	d := h.Facts.Docker
	state := func(running bool) string {
		if running {
			return "running"
		}
		return "not running"
	}
	switch {
	case h.Docker == remenv.AnswerMachine && d.Machine.Path != "":
		return "the machine's Docker " + d.Machine.Version + " · " + state(d.Machine.Running)
	case d.Account.Installed:
		return "Docker " + d.Account.Version + " · " + state(d.Account.Running) + " · in the account " + h.Account()
	}
	return "no Docker there as bento last looked"
}
