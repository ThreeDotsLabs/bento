package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
)

const (
	cpuRows     = 8
	cpuListFrom = 0.1
)

type cpuTerminalOut struct {
	Terminal  string `json:"terminal"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	Agent     string `json:"agent,omitempty"`
	Space     string `json:"space,omitempty"`
	Worktree  string `json:"worktree,omitempty"`
	Busiest   string `json:"busiest,omitempty"`
	OfMac     string `json:"of_mac"`
	Sandboxed bool   `json:"in_the_engines_vm,omitempty"`
}

func percent(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1f%%", v)
	}
	return fmt.Sprintf("%.0f%%", v)
}

var cpuMeasured = perf.Supported

var errCPUNotMeasured = errors.New("CPU use is measured on macOS only: bento can't read its own CPU or its agents' on Linux")

func (a *App) getCPUUse(caller concierge.Caller) (any, error) {
	if !cpuMeasured {
		return nil, errCPUNotMeasured
	}
	if a.Perf == nil {
		return nil, fmt.Errorf("bento reads no CPU use in this run")
	}
	load, warm := a.Perf.Store().MacLoad()
	if !warm {
		return map[string]any{"mac": "still reading: bento needs a few seconds of samples; call again in a moment"}, nil
	}
	sc := a.scopeOf(caller.ID)
	now := a.clock()
	mac := map[string]any{"used": percent(load.OfMacNow()) + " of the Mac", "cores": fmt.Sprintf("%.1f of %d cores", load.CPU/100, load.Cores), "busy": load.Busy}
	if load.Busy {
		mac["busy_for"] = core.FormatDuration(now.Sub(load.Since))
		mac["busy_means"] = "the Mac is short of cores: the window may answer late while it lasts"
	}
	hides := a.terminalHides(a.scopeOf(caller.ID))
	home, _ := a.Files.UserHomeDir()
	var rows []cpuTerminalOut
	var hidden []string
	var moreN int
	var moreCPU float64
	for _, r := range a.Perf.Store().HeatRanked(nil) {
		if load.Share(r.CPU) < cpuListFrom {
			break
		}
		if r.SpaceID != "" && !sc.sees(core.ID(r.SpaceID)) {
			continue
		}
		if len(rows) == cpuRows {
			moreN++
			moreCPU += r.CPU
			continue
		}
		row := a.cpuTerminal(r, load)
		root := ""
		if _, wt, _, ok := a.State.Pane(core.ID(r.ID)); ok {
			root = wt.Path
		}
		if ps := perf.FoldPrograms(a.Perf.Tree(r.ID), a.Perf.Command, root, home, 1); len(ps) > 0 {
			text := ps[0].Text
			if ps[0].N > 1 {
				text += fmt.Sprintf(" ×%d processes", ps[0].N)
			}
			row.Busiest, hidden = hideTerminal(text, hides, hidden)
		}
		rows = append(rows, row)
	}
	out := map[string]any{
		"mac":          mac,
		"in_bento":     rows,
		"bento_itself": percent(load.Share(load.Bento)) + " of the Mac: drawing, terminals, git",
	}
	if len(rows) == 0 {
		out["in_bento"] = "no terminal you may see uses 0.1% of the Mac or more"
	}
	switch {
	case moreN == 1:
		out["more"] = "1 more agent or tab uses " + percent(load.Share(moreCPU)) + " of the Mac"
	case moreN > 1:
		out["more"] = fmt.Sprintf("%d more agents and tabs use %s of the Mac", moreN, percent(load.Share(moreCPU)))
	}
	if load.EngineName != "" {
		out["engine"] = map[string]string{"name": load.EngineName + " (the sandboxes' VM)", "of_mac": percent(load.Share(load.Engine)),
			"bentos_containers": percent(load.Share(load.EngineBento)) + " of the Mac"}
	}
	rest := max(load.CPU-load.Terminals-load.Engine-load.Bento, 0)
	out["everything_else"] = percent(load.Share(rest)) + " of the Mac: not bento's (Activity Monitor names it)"
	if len(hidden) > 0 {
		out["hidden"] = hiddenWords(hidden)
	}
	if hs := a.remEnvsCPUOut(); len(hs) > 0 {
		out["remote_environments"] = hs
	}
	return out, nil
}

func (a *App) cpuTerminal(r perf.HeatRank, load perf.MacLoad) cpuTerminalOut {
	out := cpuTerminalOut{Terminal: r.ID, Title: "a terminal", OfMac: percent(load.Share(r.CPU)), Sandboxed: r.Sandboxed}
	switch {
	case r.ID == string(core.CallerConcierge):
		out.Title, out.Kind = "Concierge", "the Concierge"
		return out
	case strings.HasPrefix(r.ID, "service:"):
		_, name, _ := strings.Cut(strings.TrimPrefix(r.ID, "service:"), "\x00")
		out.Title, out.Kind = name, "sandbox service"
		return out
	}
	if ag, ok := a.State.AgentForPane(core.ID(r.ID)); ok {
		out.Title, out.Kind, out.Agent = a.State.AgentTitle(ag.ID), "agent", string(ag.ID)
		if sp, wt, _, ok := a.State.Pane(core.ID(r.ID)); ok {
			out.Space, out.Worktree = sp.Name, wt.DisplayName()
		}
		return out
	}
	if sp, wt, _, ok := a.State.Pane(core.ID(r.ID)); ok {
		out.Title, out.Kind, out.Space, out.Worktree = wt.DisplayName(), "shell tab", sp.Name, wt.DisplayName()
		if tab, ok := a.State.TabOfPane(core.ID(r.ID)); ok && tab.Title != "" {
			out.Title = wt.DisplayName() + " · " + tab.Title
		}
	}
	return out
}

type engineOut struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Endpoint string `json:"endpoint"`
	UsedBy   bool   `json:"used_by_bento,omitempty"`
}

type sandboxedOut struct {
	Space    string   `json:"space"`
	Worktree string   `json:"worktree"`
	Tab      string   `json:"tab"`
	Agent    string   `json:"agent,omitempty"`
	Runs     string   `json:"runs_in"`
	Since    string   `json:"since,omitempty"`
	Facts    []string `json:"facts,omitempty"`
	Wider    []string `json:"wider_than_balanced,omitempty"`
}

func (a *App) getSandboxes(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		CheckNetwork bool `json:"check_network"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
	}
	if args.CheckNetwork {
		a.CheckNetFilter(true)
	}
	sc := a.scopeOf(caller.ID)
	now := a.clock()
	out := map[string]any{"this_mac": a.thisMacOut(), "docker_network_limits": a.netFilterOut(now)}

	disk := a.SandboxDisk()
	img := map[string]any{"from": oswords.Say("bento's own Dockerfile, built on this Mac")}
	switch r := disk.Report; {
	case strings.HasPrefix(disk.Doing, "Building"):
		img["doing"] = disk.Doing
		if line := core.WaitSaid(disk.Wait(), now); line != "" {
			img["now"] = line
		}
	case disk.At.IsZero():
		img["state"] = "still reading the engine"
	case r.Built:
		img["tag"] = firstOf(r.Image.Tags)
		img["built"] = core.FormatDuration(now.Sub(r.Image.Created)) + " ago"
		img["size"] = byteWords(sizeOf(r.Image.Size))
	default:
		img["state"] = "not built yet: the first sandboxed start builds it"
	}
	if disk.Problem != "" {
		img["problem"] = disk.Problem
	}
	out["bento_image"] = img
	if !disk.At.IsZero() {
		r := disk.Report
		out["disk"] = map[string]any{
			"holds":       fmt.Sprintf("%d images, %d volumes, %d containers: %s", len(r.Images), len(r.Volumes), len(r.Containers), byteWords(sizeOf(r.Size(r.Images, r.Volumes)))),
			"clean_up":    fmt.Sprintf("would remove %d things nothing uses (%s)", r.Unused(), byteWords(sizeOf(r.Size(r.OldImages, r.OldVolumes)))),
			"read":        core.FormatDuration(now.Sub(disk.At)) + " ago",
			"clean_up_is": "Clean Up on the Sandboxes page, by hand",
		}
		if disk.Doing == "Cleaning up" {
			out["disk"].(map[string]any)["cleaning_up"] = cmp.Or(core.WaitSaid(disk.Wait(), now), "now")
		}
	}

	out["speed"] = a.speedOut(sc, now)

	var verified []map[string]any
	for _, sp := range a.State.Spaces {
		if !sp.Sandbox.On() || !sc.sees(sp.ID) {
			continue
		}
		st := a.SandboxVerify(sp.ID)
		v := map[string]any{"space": sp.Name}
		switch {
		case st.Running:
			v["state"] = "Verify runs now"
			if r := a.SandboxVerifyRun(sp.ID); r.State == isolation.Running {
				v["now"] = r.ViewAt(now).Line(now)
			}
		case st.At.IsZero():
			v["state"] = "not verified yet: Verify on the Sandboxes page tries to get out"
		default:
			v["verified"] = core.FormatDuration(now.Sub(st.At)) + " ago"
			v["result"] = st.Result.Sentence
			var through, allowed, cant []string
			for _, at := range st.Result.Attempts {
				switch {
				case at.Skipped != "" || at.Blocked:
				case at.Chosen:
					allowed = append(allowed, at.Name+": "+cmp.Or(at.Because, "this space's settings"))
				case at.Limit:
					cant = append(cant, at.Name+": "+at.Why)
				default:
					through = append(through, at.Name+": "+at.Why)
				}
			}
			v["got_through"] = through
			if len(allowed) > 0 {
				v["allowed_by_this_spaces_settings"] = allowed
			}
			if len(cant) > 0 {
				v["the_mac_sandbox_cant_stop"] = cant
			}
		}
		if st.Problem != "" {
			v["problem"] = st.Problem
		}
		verified = append(verified, v)
	}
	out["isolation"] = verified

	if vms, listed := a.SandboxVMs(); listed {
		var rows []map[string]any
		for _, vm := range vms {
			if vm.SpaceID != "" && !sc.sees(vm.SpaceID) {
				continue
			}
			row := map[string]any{"space": vm.Name, "status": vm.Status, "disk": byteWords(sizeOf(vm.DiskBytes))}
			if vm.Used > 0 && vm.DiskSize > 0 {
				row["disk_used"] = byteWords(sizeOf(vm.Used)) + " of " + byteWords(sizeOf(vm.DiskSize))
			}
			if vm.Busy != "" {
				row["doing"] = vm.Busy
			}
			if vm.Problem != "" {
				row["problem"] = vm.Problem
			}
			rows = append(rows, row)
		}
		out["private_vms"] = rows
	}

	sandboxed := []sandboxedOut{}
	stopped := []map[string]string{}
	for _, sp := range a.State.Spaces {
		if !sc.sees(sp.ID) {
			continue
		}
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					ps := p.Sandbox
					if why := a.stoppedWords(p.ID); why != "" {
						stopped = append(stopped, map[string]string{"space": sp.Name, "worktree": wt.DisplayName(), "tab": tab.Title, "why": why})
					}
					if ps.Phase != core.PhaseRunning || ps.Unsandboxed || ps.Type == core.SandboxNone || ps.Type == "" {
						continue
					}
					row := sandboxedOut{Space: sp.Name, Worktree: wt.DisplayName(), Tab: tab.Title, Runs: string(ps.Type), Facts: ps.Facts, Wider: ps.Amber}
					if ag, ok := a.State.AgentForPane(p.ID); ok {
						row.Agent = string(ag.ID)
					}
					if !ps.Started.IsZero() {
						row.Since = core.FormatDuration(now.Sub(ps.Started))
					}
					sandboxed = append(sandboxed, row)
				}
			}
		}
	}
	out["in_sandboxes_now"] = sandboxed
	if hs := a.remEnvsSandboxesOut(); len(hs) > 0 {
		out["remote_environments"] = hs
	}
	if len(stopped) > 0 {
		out["starts_that_stopped"] = stopped
	}
	return out, nil
}

func (a *App) thisMacOut() any {
	det, ok := a.SandboxDetection()
	if !ok {
		return oswords.Say("still looking at what this Mac can run; call again in a moment")
	}
	mac := map[string]any{"available": det.Mac.Available}
	if det.Mac.Detail != "" {
		mac["detail"] = det.Mac.Detail
	}
	if !sandbox.Implemented(core.SandboxMac) {
		mac["detail"] = "not in this version yet"
	}
	chosen, _ := det.Engine(a.State.Sandboxing.Engine)
	engines := []engineOut{}
	for _, e := range det.Engines {
		state := "running · " + e.Version
		switch {
		case e.TooOld:
			state = "too old: its containers could reach the engine without the socket"
		case !e.Running:
			state = e.Err
		}
		engines = append(engines, engineOut{Name: e.Name, State: state, Endpoint: strings.TrimPrefix(e.Endpoint, "unix://"),
			UsedBy: e.Endpoint == chosen.Endpoint && e.Usable()})
	}
	out := map[string]any{"checked": core.FormatDuration(a.clock().Sub(det.At)) + " ago", "mac_sandbox": mac, "docker_engines": engines}
	if len(det.Engines) == 0 {
		out["docker_engines"] = oswords.Say("none found: install OrbStack or Docker Desktop")
	}
	vm := oswords.Say("needs Lima (brew install lima): one VM per space with its own Docker")
	if det.Lima.Installed {
		vm = "ready, through Lima: one VM per space with its own Docker, only the space's folders inside"
	}
	out["private_vm"] = vm
	return out
}

func (a *App) netFilterOut(now time.Time) any {
	r := a.NetFilter()
	if r.Checking {
		return "checking now; call again in a few seconds"
	}
	if r.At.IsZero() {
		return "not known yet: call with check_network true to look (Docker has to run, with bento's image built)"
	}
	out := map[string]any{"work": r.Fault == nil, "checked": core.FormatDuration(now.Sub(r.At)) + " ago"}
	if f := r.Fault; f != nil {
		out["why"] = oswords.Say(f.CantLine())
		out["means"] = oswords.Say("agents in Docker start only where Network is Every port with Your Mac's ports and The local network, or The host's network")
		if fix := f.HowToFix(); fix != "" {
			out["fix"] = oswords.Say(fix)
		} else {
			out["said"] = f.Said
		}
	}
	return out
}

func (a *App) speedOut(sc toolScope, now time.Time) any {
	m := a.State.Sandboxing.Measured
	if m == nil {
		return oswords.Say("not measured on this Mac yet: Measure on the Sandboxes page compares No sandbox with the sandboxes this Mac runs")
	}
	var leads []string
	for _, s := range measure.Meaning(*m) {
		leads = append(leads, s.Lead)
	}
	out := map[string]any{"measured": core.FormatDuration(now.Sub(m.At)) + " ago", "means": leads, "by_itself": m.Auto}
	var failed []map[string]any
	for _, s := range m.Summaries {
		if s.Failed == "" {
			continue
		}
		row := map[string]any{"step": measure.Labels[measure.Step(s.Step)], "in": s.Type.Name(), "said": "failed. " + s.Failed}
		if s.Output != "" {
			row["output_tail"] = failedOutputTold(s.Output)
		}
		failed = append(failed, row)
	}
	if len(failed) > 0 {
		out["failed"] = failed
	}
	if sp, ok := a.State.Space(m.SpaceID); ok && sc.sees(sp.ID) {
		out["in"] = sp.Name
	}
	return out
}

func firstOf(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func sizeOf(n int64) uint64 { return uint64(max(n, 0)) }
