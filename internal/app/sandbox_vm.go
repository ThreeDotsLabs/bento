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
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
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
	busySince       map[core.ID]time.Time
	disk            map[core.ID]sandbox.VMDisk
	starts          vmStarts
	startsSeen      map[core.ID]int
}

func (a *App) vmAction(spaceID core.ID, doing string, f func(ctx context.Context) error, then func()) {
	r := &a.sbx.vm
	if r.busy == nil {
		r.busy, r.problem, r.busySince = map[core.ID]string{}, map[core.ID]string{}, map[core.ID]time.Time{}
	}
	r.busy[spaceID], r.busySince[spaceID] = doing, a.now()
	delete(r.problem, spaceID)
	a.background(func() {
		var err error
		finished := false
		defer func() {
			a.post(func() {
				delete(r.busy, spaceID)
				delete(r.busySince, spaceID)
				if err != nil {
					r.problem[spaceID] = err.Error()
				}
				a.RefreshVMs()
				if finished && err == nil && then != nil {
					then()
				}
			})
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		err = f(ctx)
		finished = true
	})
}

var errNoLima = analytics.NewFailure("The Private VM needs Lima, which isn't installed (brew install lima).", func(u *reportpb.Usage) { u.Sandboxes.StartFailed.LimaNotInstalled++ })

func noLima() error { return saidOnThisOS(errNoLima) }

func (a *App) lima(det detect.Detection) vm.Lima {
	run := a.Sandbox.VM
	if run == nil {
		run = vm.Limactl{Path: det.Lima.Path, Files: a.Files}
	}
	return vm.Lima{Run: run, Home: a.limaHome(), WorkDir: filepath.Join(a.sandboxCache(), "vm"), Files: a.Files, MaxMounts: vm.MaxMountsLima}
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

func vmFlight(name string) string { return "vm:" + name }

type vmStarts struct {
	mu  sync.Mutex
	gen map[string]int
}

func (v *vmStarts) bump(name string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.gen == nil {
		v.gen = map[string]int{}
	}
	v.gen[name]++
}

func (v *vmStarts) at(name string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.gen[name]
}

func (a *App) ensureVM(ctx context.Context, l vm.Lima, s vm.Spec, say func(string)) (string, error) {
	return a.ensureVMHeld(ctx, l, s, say, nil)
}

func (a *App) ensureVMHeld(ctx context.Context, l vm.Lima, s vm.Spec, say func(string), hold func(vm.Change) (bool, error)) (string, error) {
	if l.Run == nil {
		return "", noLima()
	}
	a.sbx.vm.starts.bump(s.Name)
	for {
		var mine atomic.Bool
		sock, err := onceCtx(ctx, &a.sbx.flight, vmFlight(s.Name), func(ctx context.Context) (string, error) {
			mine.Store(true)
			if hold != nil {
				ch, err := l.Pending(ctx, s)
				if err != nil {
					return "", err
				}
				if ch.Any() {
					asIs, err := hold(ch)
					if err != nil {
						return "", err
					}
					if asIs {
						return l.Socket(s.Name), nil
					}
				}
			}
			return l.Ensure(ctx, s, say)
		})
		if ctx.Err() != nil || mine.Load() {
			return sock, err
		}
	}
}

func (a *App) vmBusy(sp core.Space) bool {
	if t, ok := a.State.SandboxTryOf(sp.ID); ok && t.Going() && inVM(*t.Pane()) {
		return true
	}
	return anyPane(sp, inVM)
}

func inVM(p core.Pane) bool {
	if p.Sandbox.Unsandboxed || p.Sandbox.Type != core.SandboxVM {
		return false
	}
	switch p.Sandbox.Phase {
	case core.PhaseNone, core.PhaseBlocked:
		return false
	}
	return true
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
		asked := r.starts.at(a.vmName(sp.ID))
		if a.vmBusy(sp) || (!r.seeded && !known) || asked != r.startsSeen[sp.ID] {
			r.used[sp.ID] = now
		}
		if r.startsSeen == nil {
			r.startsSeen = map[core.ID]int{}
		}
		r.startsSeen[sp.ID] = asked
	}
	r.seeded = true
	for id, at := range r.used {
		if slices.ContainsFunc(a.State.ClosedSpaces, func(c core.ClosedSpace) bool { return c.Space.ID == id && !c.Final }) {
			r.used[id] = now
			continue
		}
		sp, ok := a.State.Space(id)
		if ok && a.vmBusy(sp) {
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
	gen := a.sbx.vm.starts.at(name)
	a.vmAction(spaceID, doing, func(ctx context.Context) error {
		_, err := onceCtx(ctx, &a.sbx.flight, vmFlight(name), func(ctx context.Context) (string, error) {
			if a.sbx.vm.starts.at(name) != gen {
				return "", nil
			}
			all, err := l.List(ctx)
			if err != nil {
				return "", failedThen("bento couldn't list the VMs.", err)
			}
			for _, i := range all {
				if i.Name == name && i.Running() {
					tctx, cancel := context.WithTimeout(ctx, trimTimeout)
					_ = l.Trim(tctx, name)
					cancel()
					if a.sbx.vm.starts.at(name) != gen {
						return "", nil
					}
					if err := l.Stop(ctx, name); err != nil {
						return "", failedThen("The VM didn't stop.", err)
					}
				}
			}
			return "", nil
		})
		return err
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
	return anyPane(sp, func(p core.Pane) bool { return runsInVMBesides(p, paneID) })
}

func runsInVMBesides(p core.Pane, paneID core.ID) bool {
	return p.ID != paneID && p.Sandbox.Type == core.SandboxVM &&
		p.Sandbox.Phase == core.PhaseRunning && !p.Sandbox.Unsandboxed
}

func (a *App) vmBase(s *sandboxStart) (need, spare []vm.Mount) {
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
	add(expandPath(a.Files, s.worktree), true)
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
			folders, _ := a.skillHoldFor(s.sp, s.sb, s.settings).hold(skillsFolders(a.Files, s.agentKind(), claudeHome, a.terminalCodexHome(), h))
			for _, f := range folders {
				add(f.Source, true)
				for _, l := range f.Links {
					add(l.Source, !l.ReadOnly)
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
	return out, a.vmSpareWorktrees(s)
}

func (a *App) vmStillOurs(sp core.Space, had []vm.Mount) []vm.Mount {
	removed := map[string]bool{}
	for _, r := range a.State.Removed {
		if r.SpaceID == sp.ID {
			removed[filepath.Clean(expandPath(a.Files, r.Worktree.Path))] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(had), func(m vm.Mount) bool {
		return remenv.IsHostsPath(m.Path) || removed[m.Path]
	})
}

func (a *App) vmSpareWorktrees(s *sandboxStart) []vm.Mount {
	var open, rest []vm.Mount
	for i := len(s.sp.Worktrees) - 1; i >= 0; i-- {
		wt := s.sp.Worktrees[i]
		p := filepath.Clean(expandPath(a.Files, wt.Path))
		if !a.State.WorktreePlace(wt).FoldersOnThisMac() || p == filepath.Clean(expandPath(a.Files, s.worktree)) {
			continue
		}
		if _, err := a.Files.Stat(p); err != nil {
			continue
		}
		if len(wt.Tabs) > 0 {
			open = append(open, vm.Mount{Path: p, Writable: true})
		} else {
			rest = append(rest, vm.Mount{Path: p, Writable: true})
		}
	}
	return append(open, rest...)
}

func (a *App) vmPorts(s *sandboxStart) []int {
	var out []int
	if a.hooks != nil {
		out = append(out, a.hooks.Port())
	}
	if s.relayPort != 0 && !slices.Contains(out, s.relayPort) {
		out = append(out, s.relayPort)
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
		return nil, detect.Engine{}, noLima()
	}
	l := a.lima(s.det)
	name := a.vmName(s.sp.ID)
	need, spare := a.vmBase(s)
	had := l.Remembered(name)
	if s.vmBusy {
		spare = nil
	} else {
		had = a.vmStillOurs(s.sp, had)
	}
	mounts := vm.Fit(had, need, spare, l.MaxMounts, max(l.MaxMounts-vm.SpareRoom, 0))
	spec := a.vmSpec(s.sp, mounts)
	hold := func(ch vm.Change) (bool, error) {
		switch {
		case s.vmAnswer == vmAsIs:
			s.sb.Mounts = seenMounts(s.sb.Mounts, l.Remembered(name), a.Files)
			return true, nil
		case s.vmBusy:
			return false, vmRestartFor(ch, s.worktree, a.Files)
		}
		return false, nil
	}
	sock, err := a.ensureVMHeld(ctx, l, spec, s.say, hold)
	var restart vmRestartNeeded
	if errors.As(err, &restart) {
		return nil, detect.Engine{}, err
	}
	if err != nil {
		return nil, detect.Engine{}, failedThen("The space's VM didn't start.", err)
	}
	mac, err := l.Forward(ctx, name, a.vmPorts(s))
	if err != nil {
		return nil, detect.Engine{}, failedThen(oswords.Say("The VM couldn't reach this Mac's ports."), err)
	}
	s.vmMac = mac
	return a.vmDocker(ctx, sock)
}

func (a *App) vmDocker(ctx context.Context, sock string) (sandbox.Engine, detect.Engine, error) {
	if a.Sandbox.Engine != nil {
		return a.Sandbox.Engine, a.Sandbox.EngineInfo, nil
	}
	endpoint := "unix://" + sock
	info := detect.Probe(ctx, "Private VM", endpoint, 10*time.Second)
	if !info.Running {
		return nil, info, vmDockerDown(info)
	}
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	if a.sbx.clients == nil {
		a.sbx.clients = map[string]sandbox.Engine{}
	}
	if c, ok := a.sbx.clients[endpoint]; ok {
		return c, info, nil
	}
	c, err := a.dialEngine(endpoint, engineName(info))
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
		kept := withoutUnseenSpares(a.Files, plan, have)
		s.vmWithout = droppedSources(plan, kept, a.Files)
		if len(s.vmWithout) > 0 && s.say != nil {
			s.say("Starting without " + foldersWords(s.vmWithout) + ": the VM doesn't see them yet, and other agents run in it")
		}
		plan = kept
		need = vmNeeds(a.Files, plan)
		all = vm.Cover(have, need)
	}
	if !s.vmBusy && l.MaxMounts > 0 && len(all) > l.MaxMounts {
		kept := withoutUnseenSpares(a.Files, plan, have)
		s.vmWithout = droppedSources(plan, kept, a.Files)
		if len(s.vmWithout) > 0 && s.say != nil {
			s.say(fmt.Sprintf("Starting without %s: lima gives a VM at most %d of this Mac's folders", foldersWords(s.vmWithout), l.MaxMounts))
		}
		plan = kept
		need = vmNeeds(a.Files, plan)
		all = vm.Fit(have, need, nil, l.MaxMounts, l.MaxMounts)
	}
	if slices.Equal(all, have) {
		return plan, nil
	}
	var missing []string
	for _, m := range all {
		if len(vm.Cover(have, []vm.Mount{m})) > len(have) {
			missing = append(missing, m.Path)
		}
	}
	if s.vmBusy {
		return plan, vmWouldRestart(missing)
	}
	if s.say != nil {
		s.say("Adding " + strings.Join(missing, ", ") + " to the VM")
	}
	if _, err := a.ensureVM(ctx, l, a.vmSpec(s.sp, all), s.say); err != nil {
		return plan, vmNotGiven(missing, err)
	}
	mac, err := l.Forward(ctx, name, a.vmPorts(s))
	if err != nil {
		return plan, failedThen(oswords.Say("The VM couldn't reach this Mac's ports."), err)
	}
	if mac != s.vmMac {
		s.vmMac = mac
		if plan.Firewall != nil {
			plan.Firewall.MacAddrs = a.macAddrs(s)
		}
	}
	return plan, nil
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
	for _, v := range plan.Volumes {
		if v.CopyFrom != "" {
			need = append(need, vm.Mount{Path: v.CopyFrom})
		}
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
		out[i].Busy, out[i].Problem, out[i].BusySince = r.busy[out[i].SpaceID], r.problem[out[i].SpaceID], r.busySince[out[i].SpaceID]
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
		var out []sandbox.VMInfo
		err := errors.New("the list didn't end")
		defer a.post(func() {
			a.sbx.vm.listing = false
			if err == nil {
				a.sbx.vm.list, a.sbx.vm.listed = out, true
			}
			if a.sbx.vm.again {
				a.sbx.vm.again = false
				a.RefreshVMs()
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var all []vm.Instance
		all, err = l.List(ctx)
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
			return failedThen("bento couldn't list the VMs.", err)
		}
		for _, i := range all {
			if i.Name != name {
				continue
			}
			if i.Running() {
				return errors.New("it runs again: stop it first")
			}
			if err := l.Delete(ctx, name); err != nil {
				return failedThen("The VM wasn't deleted.", err)
			}
		}
		return nil
	}, nil)
}

func vmDockerDown(info detect.Engine) error {
	const didnt = "The VM's Docker didn't answer."
	switch {
	case info.Err == "doesn't answer":
		return errors.New("The VM's Docker didn't answer in time.")
	case info.Err == "not running", info.Err == "":
		return errors.New("The VM's Docker isn't running.")
	case info.Denied:
		return errors.New(didnt + " " + sentenceCap(fullStop(info.Err)))
	}
	return failedThen(didnt, sandboxSaidErr("docker", errors.New(info.Err)))
}
