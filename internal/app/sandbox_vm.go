package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/vm"
)

const VMCheckEvery = time.Minute

type vmRuntime struct {
	used            map[core.ID]time.Time
	seeded          bool
	nextCheck       time.Time
	list            []sandbox.VMInfo
	listed, listing bool
	again           bool
	busy, problem   map[core.ID]string
	disk            map[core.ID]sandbox.VMDisk
}

func (a *App) vmAction(spaceID core.ID, doing string, f func(ctx context.Context) error, then func()) {
	r := &a.sbx.vm
	if r.busy == nil {
		r.busy, r.problem = map[core.ID]string{}, map[core.ID]string{}
	}
	r.busy[spaceID] = doing
	delete(r.problem, spaceID)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		err := f(ctx)
		a.post(func() {
			delete(r.busy, spaceID)
			if err != nil {
				r.problem[spaceID] = err.Error()
			}
			a.RefreshVMs()
			if err == nil && then != nil {
				then()
			}
		})
	})
}

var errNoLima = analytics.NewFailure("the Private VM needs Lima, which isn't installed: brew install lima", func(u *reportpb.Usage) { u.Sandboxes.StartFailed.LimaNotInstalled++ })

func (a *App) lima(det detect.Detection) vm.Lima {
	run := a.Sandbox.VM
	if run == nil {
		run = vm.Limactl{Path: det.Lima.Path}
	}
	return vm.Lima{Run: run, Home: a.limaHome(), WorkDir: filepath.Join(a.sandboxCache(), "vm"), Files: a.Files}
}

func (a *App) limaHome() string {
	home := a.Sandbox.VMHome
	if home == "" {
		home = a.Files.Getenv("LIMA_HOME")
	}
	if home == "" {
		if h, err := a.Files.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".lima")
		}
	}
	return home
}

func (a *App) limaThere(det detect.Detection) bool { return a.Sandbox.VM != nil || det.Lima.Installed }

func (a *App) vmName(spaceID core.ID) string {
	return vm.Name(a.State.Sandboxing.InstallID, string(spaceID))
}

func (a *App) vmSpec(sp core.Space, mounts []vm.Mount) vm.Spec {
	v := sp.Sandbox.VM.WithDefaults()
	return vm.Spec{Name: a.vmName(sp.ID), CPUs: sp.Sandbox.VM.CPUsOn(a.macCPUs()), MemoryGiB: v.MemoryGB, DiskGiB: v.DiskGB, Mounts: mounts}
}

func (a *App) ensureVM(ctx context.Context, l vm.Lima, s vm.Spec, say func(string)) (string, error) {
	if l.Run == nil {
		return "", errNoLima
	}
	return l.Ensure(ctx, s, say)
}

func vmBusy(sp core.Space) bool {
	return anyPane(sp, func(p core.Pane) bool {
		if p.Sandbox.Unsandboxed || p.Sandbox.Type != core.SandboxVM {
			return false
		}
		switch p.Sandbox.Phase {
		case core.PhaseNone, core.PhaseBlocked:
			return false
		}
		return true
	})
}

func vmWanted(sp core.Space) bool {
	if sp.Sandbox.Type == core.SandboxVM {
		return true
	}
	return anyPane(sp, func(p core.Pane) bool {
		return p.SandboxPick != nil && *p.SandboxPick == core.SandboxVM
	})
}

func anyPane(sp core.Space, is func(core.Pane) bool) bool {
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if is(p) {
					return true
				}
			}
		}
	}
	return false
}

func (a *App) tickVMs(now time.Time) {
	r := &a.sbx.vm
	if now.Before(r.nextCheck) {
		return
	}
	r.nextCheck = now.Add(VMCheckEvery)
	if r.used == nil {
		r.used = map[core.ID]time.Time{}
	}
	for _, sp := range a.State.Spaces {
		if !vmWanted(sp) {
			continue
		}
		_, known := r.used[sp.ID]
		if vmBusy(sp) || (!r.seeded && !known) {
			r.used[sp.ID] = now
		}
	}
	r.seeded = true
	for id, at := range r.used {
		if slices.ContainsFunc(a.State.ClosedSpaces, func(c core.ClosedSpace) bool { return c.Space.ID == id && !c.Final }) {
			r.used[id] = now
			continue
		}
		sp, ok := a.State.Space(id)
		if ok && vmBusy(sp) {
			r.used[id] = now
			continue
		}
		after := time.Duration(sp.Sandbox.VM.WithDefaults().StopAfterMin) * time.Minute
		if ok && vmWanted(sp) && now.Sub(at) < after {
			continue
		}
		delete(r.used, id)
		a.stopVM(id)
	}
}

func (a *App) nextVMCheck() (time.Time, bool) {
	if a.sbx.vm.nextCheck.IsZero() {
		return time.Time{}, false
	}
	if len(a.sbx.vm.used) == 0 {
		for _, sp := range a.State.Spaces {
			if vmWanted(sp) {
				return a.sbx.vm.nextCheck, true
			}
		}
		return time.Time{}, false
	}
	return a.sbx.vm.nextCheck, true
}

func (a *App) stopVM(spaceID core.ID) { a.stopVMThen(spaceID, "Stopping…", nil) }

const trimTimeout = 30 * time.Second

func (a *App) stopVMThen(spaceID core.ID, doing string, then func()) {
	if !a.limaThere(a.sbx.detection) {
		return
	}
	l, name := a.lima(a.sbx.detection), a.vmName(spaceID)
	a.vmAction(spaceID, doing, func(ctx context.Context) error {
		all, err := l.List(ctx)
		if err != nil {
			return fmt.Errorf("listing the VMs: %w", err)
		}
		for _, i := range all {
			if i.Name == name && i.Running() {
				tctx, cancel := context.WithTimeout(ctx, trimTimeout)
				_ = l.Trim(tctx, name)
				cancel()
				if err := l.Stop(ctx, name); err != nil {
					return fmt.Errorf("stopping the VM: %w", err)
				}
			}
		}
		return nil
	}, then)
}

func (a *App) paneCache(typ core.SandboxType, spaceID core.ID, kind string) string {
	if typ == core.SandboxVM {
		return filepath.Join(a.vmShare(spaceID), kind)
	}
	return filepath.Join(a.sandboxCache(), kind)
}

func (a *App) vmShare(spaceID core.ID) string {
	return filepath.Join(a.sandboxCache(), "vm", "spaces", string(spaceID))
}

func (a *App) vmRunsOthers(sp core.Space, paneID core.ID) bool {
	return anyPane(sp, func(p core.Pane) bool {
		return p.ID != paneID && p.Sandbox.Type == core.SandboxVM &&
			p.Sandbox.Phase == core.PhaseRunning && !p.Sandbox.Unsandboxed
	})
}

func (a *App) vmBase(s *sandboxStart) []vm.Mount {
	cache := a.sandboxCache()
	helper := a.Sandbox.HelperDir
	if helper == "" {
		helper = filepath.Join(cache, "helper")
	}
	claude := a.Sandbox.Claude.Dir
	if claude == "" {
		claude = filepath.Join(cache, "claude")
	}
	if s.kind == sandbox.KindAgent && s.agentKind() == core.AgentCodex {
		claude = a.Sandbox.Codex.Dir
		if claude == "" {
			claude = filepath.Join(cache, "codex")
		}
	}
	share := a.vmShare(s.sp.ID)
	for _, d := range []string{helper, claude, share, filepath.Join(cache, "empty")} {
		_ = a.Files.MkdirAll(d, 0o755)
	}
	main := expandPath(a.Files, s.sp.Path)
	out := []vm.Mount{{Path: main, Writable: true}}
	add := func(p string, writable bool) {
		if p == "" {
			return
		}
		if _, err := a.Files.Stat(p); err != nil {
			return
		}
		out = vm.Cover(out, []vm.Mount{{Path: filepath.Clean(p), Writable: writable}})
	}
	for _, wt := range s.sp.Worktrees {
		add(expandPath(a.Files, wt.Path), true)
	}
	add(helper, false)
	add(claude, false)
	add(filepath.Join(cache, "empty"), false)
	add(share, true)
	claudeHome := a.Sandbox.ClaudeHome
	if claudeHome == "" {
		if h, err := a.Files.UserHomeDir(); err == nil {
			claudeHome = filepath.Join(h, ".claude")
		}
	}
	if s.kind != sandbox.KindAgent || s.agentKind() != core.AgentCodex {
		add(claudeHome, false)
	}
	if s.kind == sandbox.KindAgent && s.agentKind() == core.AgentCodex {
		state := a.codexState(s)
		_ = a.Files.MkdirAll(state, 0o700)
		add(state, true)
		if s.sb.Home != core.HomeNone {
			for _, name := range []string{"AGENTS.md", "skills", "rules", "prompts", "plugins", "agents"} {
				add(filepath.Join(a.terminalCodexHome(), name), false)
			}
		}
	}
	if s.agentKind() != core.AgentCodex && s.sb.Home == core.HomeShared {
		if dir := a.sharedDir(); dir != "" {
			_ = a.Files.MkdirAll(dir, 0o700)
			add(dir, true)
		}
	}
	if h, err := a.Files.UserHomeDir(); err == nil {
		add(filepath.Join(h, ".agents", "skills"), s.sb.Skills == core.SkillsWrite)
		if s.sb.Skills == core.SkillsWrite {
			for _, f := range skillsFolders(a.Files, s.agentKind(), claudeHome, a.terminalCodexHome(), h) {
				add(f.Source, true)
				for _, l := range f.Links {
					add(l.Source, true)
				}
			}
		}
	}
	for _, m := range s.sb.Mounts {
		add(expandPath(a.Files, m.Source), !m.ReadOnly)
	}
	for _, o := range s.otherFiles {
		for _, p := range o.Paths {
			add(p, false)
		}
	}
	return out
}

func (a *App) vmPorts(s *sandboxStart) []int {
	var out []int
	if a.hooks != nil {
		out = append(out, a.hooks.Port())
	}
	for _, svc := range s.sb.Services {
		u, err := url.Parse(svc.Health)
		if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
			continue
		}
		if p, err := strconv.Atoi(u.Port()); err == nil && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func (a *App) vmEngine(ctx context.Context, s *sandboxStart) (sandbox.Engine, detect.Engine, error) {
	if !s.detected {
		s.det, s.detected = a.sandboxDetect()(ctx), true
	}
	if !a.limaThere(s.det) {
		return nil, detect.Engine{}, errNoLima
	}
	l := a.lima(s.det)
	name := a.vmName(s.sp.ID)
	mounts := vm.Cover(l.Remembered(name), a.vmBase(s))
	sock, err := a.ensureVM(ctx, l, a.vmSpec(s.sp, mounts), s.say)
	if err != nil {
		return nil, detect.Engine{}, fmt.Errorf("starting the space's VM: %w", err)
	}
	if err := l.Forward(ctx, name, a.vmPorts(s)); err != nil {
		return nil, detect.Engine{}, fmt.Errorf("reaching your Mac from the VM: %w", err)
	}
	return a.vmDocker(ctx, sock)
}

func (a *App) vmDocker(ctx context.Context, sock string) (sandbox.Engine, detect.Engine, error) {
	if a.Sandbox.Engine != nil {
		return a.Sandbox.Engine, a.Sandbox.EngineInfo, nil
	}
	endpoint := "unix://" + sock
	info := detect.Probe(ctx, "Private VM", endpoint, 10*time.Second)
	if !info.Running {
		return nil, info, fmt.Errorf("the VM's Docker doesn't answer: %s", info.Err)
	}
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	if a.sbx.clients == nil {
		a.sbx.clients = map[string]sandbox.Engine{}
	}
	if c, ok := a.sbx.clients[endpoint]; ok {
		return c, info, nil
	}
	c, err := docker.Dial(endpoint)
	if err != nil {
		return nil, info, err
	}
	a.sbx.clients[endpoint] = c
	return c, info, nil
}

func (a *App) vmCover(ctx context.Context, s *sandboxStart, plan sandbox.Plan) (sandbox.Plan, error) {
	l := a.lima(s.det)
	name := a.vmName(s.sp.ID)
	have := l.Remembered(name)
	need := vmNeeds(a.Files, plan)
	all := vm.Cover(have, need)
	if len(all) > len(have) && s.vmBusy {
		plan = withoutUnseenSpares(a.Files, plan, have)
		need = vmNeeds(a.Files, plan)
		all = vm.Cover(have, need)
	}
	if len(all) == len(have) {
		return plan, nil
	}
	var missing []string
	for _, m := range all[len(have):] {
		missing = append(missing, m.Path)
	}
	if s.vmBusy {
		return plan, fmt.Errorf("the space's VM doesn't see %s yet, and adding it restarts the VM, which would stop the space's other agents: start this tab again once they have stopped", strings.Join(missing, ", "))
	}
	if s.say != nil {
		s.say("Adding " + strings.Join(missing, ", ") + " to the VM")
	}
	if _, err := a.ensureVM(ctx, l, a.vmSpec(s.sp, all), s.say); err != nil {
		return plan, fmt.Errorf("giving the VM %s: %w", strings.Join(missing, ", "), err)
	}
	return plan, l.Forward(ctx, name, a.vmPorts(s))
}

func vmNeeds(fsys files.FS, plan sandbox.Plan) []vm.Mount {
	var need []vm.Mount
	for _, m := range plan.Mounts {
		if m.Kind != sandbox.Bind || m.Source == sandbox.SocketPath {
			continue
		}
		p := m.Source
		if st, err := fsys.Stat(p); err == nil && !st.IsDir() {
			p = filepath.Dir(p)
		}
		need = append(need, vm.Mount{Path: p, Writable: !m.ReadOnly})
	}
	return need
}

func withoutUnseenSpares(fsys files.FS, plan sandbox.Plan, have []vm.Mount) sandbox.Plan {
	plan.Mounts = slices.DeleteFunc(slices.Clone(plan.Mounts), func(m sandbox.Mount) bool {
		return m.Spare && len(vm.Cover(have, vmNeeds(fsys, sandbox.Plan{Mounts: []sandbox.Mount{m}}))) > len(have)
	})
	return plan
}

func (a *App) SandboxVMs() ([]sandbox.VMInfo, bool) {
	r := &a.sbx.vm
	out := append([]sandbox.VMInfo(nil), r.list...)
	for i := range out {
		out[i].Busy, out[i].Problem = r.busy[out[i].SpaceID], r.problem[out[i].SpaceID]
	}
	return out, r.listed
}

func (a *App) RefreshVMs() {
	if !a.limaThere(a.sbx.detection) {
		return
	}
	if a.sbx.vm.listing {
		a.sbx.vm.again = true
		return
	}
	a.sbx.vm.listing = true
	l := a.lima(a.sbx.detection)
	byName := map[string]core.ID{}
	for _, sp := range a.State.Spaces {
		byName[a.vmName(sp.ID)] = sp.ID
	}
	prefix := vm.Name(a.State.Sandboxing.InstallID, "")
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		all, err := l.List(ctx)
		var out []sandbox.VMInfo
		for _, i := range all {
			if !strings.HasPrefix(i.Name, prefix) {
				continue
			}
			info := sandbox.VMInfo{SpaceID: byName[i.Name], Name: i.Name, Status: i.Status, DiskSize: i.Disk}
			if i.Running() {
				fctx, fcancel := context.WithTimeout(ctx, 10*time.Second)
				if used, size, err := l.Fill(fctx, i.Name); err == nil {
					info.Used, info.FillSize = used, size
				}
				fcancel()
			}
			if st, err := a.Files.Stat(filepath.Join(l.Home, i.Name, "disk")); err == nil {
				if sys, ok := st.Sys().(*syscall.Stat_t); ok {
					info.DiskBytes = sys.Blocks * 512
				}
			}
			out = append(out, info)
		}
		a.post(func() {
			a.sbx.vm.listing = false
			if err == nil {
				a.sbx.vm.list, a.sbx.vm.listed = out, true
			}
			if a.sbx.vm.again {
				a.sbx.vm.again = false
				a.RefreshVMs()
			}
		})
	})
}

func (a *App) StopVM(spaceID core.ID) {
	delete(a.sbx.vm.used, spaceID)
	a.stopVM(spaceID)
}

func (a *App) DeleteVM(spaceID core.ID) {
	if !a.limaThere(a.sbx.detection) {
		return
	}
	l, name := a.lima(a.sbx.detection), a.vmName(spaceID)
	a.vmAction(spaceID, "Deleting…", func(ctx context.Context) error {
		all, err := l.List(ctx)
		if err != nil {
			return fmt.Errorf("listing the VMs: %w", err)
		}
		for _, i := range all {
			if i.Name != name {
				continue
			}
			if i.Running() {
				return errors.New("it runs again: stop it first")
			}
			if err := l.Delete(ctx, name); err != nil {
				return fmt.Errorf("deleting the VM: %w", err)
			}
		}
		return nil
	}, nil)
}
