package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/helperbin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
)

type measureRuntime struct {
	state     measure.State
	cancel    context.CancelFunc
	auto      bool
	stopped   string
	wanted    core.ID
	idleSince time.Time
	nextCheck time.Time
	retryAt   time.Time
}

const (
	measureGoMod   = "/opt/bento/measure/gomod"
	measureGoCache = "/opt/bento/measure/gocache"
)

func (a *App) SandboxMeasure() measure.State {
	st := a.sbx.measure.state
	st.Waiting = a.sbx.measure.wanted != "" && !st.Running
	st.Auto = a.sbx.measure.auto && st.Running
	if !st.Running && a.sbx.measure.stopped != "" {
		st.Stopped = a.sbx.measure.stopped
	}
	return st
}

func (a *App) CancelMeasure() {
	a.sbx.measure.wanted = ""
	if a.sbx.measure.cancel != nil {
		a.sbx.measure.cancel()
	}
}

func (a *App) StartMeasure(spaceID core.ID, types []core.SandboxType) {
	a.sbx.measure.wanted = ""
	a.startMeasure(spaceID, types, false)
}

func (a *App) startMeasure(spaceID core.ID, types []core.SandboxType, auto bool) {
	sp, ok := a.State.Space(spaceID)
	if !ok || a.sbx.measure.state.Running || len(sp.Worktrees) == 0 {
		return
	}
	all := []core.SandboxType{core.SandboxNone}
	for _, t := range types {
		if t != core.SandboxNone && sandbox.Implemented(t) {
			all = append(all, t)
		}
	}
	if len(all) < 2 {
		a.sbx.measure.state = measure.State{Problem: "Measure compares at least two kinds: pick one besides No sandbox."}
		return
	}
	wt := sp.Worktrees[0]
	for _, w := range sp.Worktrees {
		if w.ID == a.State.ActiveWorktreeID {
			wt = w
		}
	}
	sb := sp.Sandbox
	if sb.Type != core.SandboxDocker {
		sb = sandbox.Balanced(core.SandboxDocker)
		sb.Network = core.NetOpen
	}
	sb.Image.OwnClaude, sb.Secrets, sb.Services, sb.Setup = true, nil, nil, nil
	dir := expandHome(a.Files, wt.Path)
	s := &sandboxStart{
		kind: sandbox.KindMeasure, paneID: core.ID("measure-" + string(spaceID)), sp: startSpace(sp), wt: wt, sb: sb,
		worktree: dir, startDir: dir, settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected,
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.sbx.measure.cancel, a.sbx.measure.auto, a.sbx.measure.stopped = cancel, auto, ""
	a.sbx.measure.state = measure.State{Running: true, Types: all, Started: a.now(), Preparing: "Preparing"}
	key := sandbox.Key(sp.Sandbox)
	update := func(f func(*measure.State)) {
		a.post(func() { f(&a.sbx.measure.state) })
	}
	self := a.SelfBinary
	a.background(func() {
		var m core.SandboxMeasurement
		var err error
		if !crash.Guard("measuring the sandboxes", func() { m, err = a.runMeasure(ctx, s, all, self, update) }) {
			err = errors.New("Measure stopped on a bug in bento: it is in bento's crash log")
		}
		cancelled := ctx.Err() != nil
		cancel()
		a.post(func() {
			st := &a.sbx.measure.state
			st.Running, st.Current, st.Preparing, st.Cancelled = false, "", "", cancelled
			a.sbx.measure.cancel = nil
			if err != nil && !cancelled {
				st.Problem = err.Error()
				if auto {
					a.sbx.measure.retryAt = a.now().Add(MeasureRetryAfter)
				}
				return
			}
			if !cancelled {
				m.SpaceID, m.Key, m.Auto = sp.ID, key, auto
				a.apply(a.now(), core.SaveSandboxMeasurement{Measurement: m})
			}
		})
	})
}

func (a *App) runMeasure(ctx context.Context, s *sandboxStart, types []core.SandboxType, self string, update func(func(*measure.State))) (core.SandboxMeasurement, error) {
	var m core.SandboxMeasurement
	stage := func(text string) { update(func(st *measure.State) { st.Preparing = text }) }

	stage("Getting watermill " + measure.WatermillTag + " and its modules")
	prepare := a.Sandbox.MeasurePrepare
	if prepare == nil {
		prepare = func(ctx context.Context, dir string) (string, string, error) {
			return prepareWatermill(a.Files, ctx, a.programs(), dir)
		}
	}
	cache := filepath.Join(a.sandboxCache(), "measure")
	work, gomod, err := prepare(ctx, cache)
	if err != nil {
		return m, fmt.Errorf("preparing the workload: %w", err)
	}
	scratch := filepath.Join(filepath.Dir(expandPath(a.Files, s.sp.Path)), ".bento-measure-"+newProbeToken()+".noindex")
	defer a.Files.RemoveAll(scratch)
	if err := copyTree(a.Files, work, filepath.Join(scratch, "work")); err != nil {
		return m, err
	}
	for _, t := range types {
		if err := a.Files.MkdirAll(filepath.Join(scratch, t.Key()), 0o755); err != nil {
			return m, err
		}
	}

	var eng sandbox.Engine
	var id string
	var plan sandbox.Plan
	docker := false
	for _, t := range types {
		docker = docker || t == core.SandboxDocker
	}
	if docker {
		stage("Starting a container of this space's sandbox")
		var cleanup func()
		eng, plan, id, _, cleanup, err = a.measureContainer(ctx, s, scratch, gomod)
		if cleanup != nil {
			defer cleanup()
		}
		if err != nil {
			return m, err
		}
		m.Image = plan.Image
		for _, e := range s.det.Engines {
			if e.Running {
				m.Engine = strings.TrimSpace(e.Name + " " + e.Version)
				break
			}
		}
	}
	var vmEng sandbox.Engine
	var vmPlan sandbox.Plan
	var vmID, vmScratch string
	if slices.Contains(types, core.SandboxVM) {
		stage("Starting the space's VM and a container in it")
		vs := *s
		vs.sb = measureVMSandbox(s.sp)
		vs.sp.Sandbox = vs.sb
		vs.vmBusy = s.sp.Sandbox.Type == core.SandboxVM && a.vmRunsOthers(s.sp, s.paneID)
		vs.say = stage
		vmScratch = filepath.Join(a.vmShare(s.sp.ID), "measure-"+newProbeToken())
		defer a.Files.RemoveAll(vmScratch)
		if err := a.Files.MkdirAll(filepath.Join(vmScratch, "vm"), 0o755); err != nil {
			return m, err
		}
		stage("Copying the workload and its modules where the VM sees them")
		if err := copyTree(a.Files, work, filepath.Join(vmScratch, "work")); err != nil {
			return m, err
		}
		if err := copyTree(a.Files, gomod, filepath.Join(vmScratch, "gomod")); err != nil {
			return m, err
		}
		var cleanupVM func()
		vmEng, vmPlan, vmID, _, cleanupVM, err = a.measureContainer(ctx, &vs, vmScratch, filepath.Join(vmScratch, "gomod"))
		if cleanupVM != nil {
			defer cleanupVM()
		}
		if s.sp.Sandbox.Type != core.SandboxVM {
			spaceID := s.sp.ID
			defer a.post(func() { a.stopVM(spaceID) })
		}
		if err != nil {
			return m, fmt.Errorf("the Private VM: %w", err)
		}
	}
	macProfile := ""
	var macEnv []string
	for _, t := range types {
		if t != core.SandboxMac || a.Sandbox.MeasureStep != nil {
			continue
		}
		stage("Writing the Mac sandbox's profile")
		ms := a.macStart(s.sp, sandbox.KindMeasure)
		mb, err := a.macBase(ctx, ms, false)
		if err != nil {
			return m, err
		}
		mb.writes = append(mb.writes, scratch)
		mb.reads = append(mb.reads, gomod)
		if real, err := a.Files.EvalSymlinks(self); err == nil {
			mb.reads = append(mb.reads, filepath.Dir(real))
		}
		if macProfile, err = a.macProfile(ctx, ms, mb, 0, "measure"); err != nil {
			return m, err
		}
		macEnv = mb.env
	}
	m.Versions = map[core.SandboxType]string{core.SandboxNone: measure.Versions(ctx)}
	goID := id
	if vmEng != nil {
		if _, out, err := vmEng.Exec(ctx, vmID, "", []string{sandbox.Helper, "measure-versions"}); err == nil {
			m.Versions[core.SandboxVM] = strings.TrimSpace(out)
		}
	}
	if docker {
		if _, out, err := eng.Exec(ctx, id, "", []string{sandbox.Helper, "measure-versions"}); err == nil {
			m.Versions[core.SandboxDocker] = strings.TrimSpace(out)
		}
		if s.sb.Image.Dockerfile != "" && !measure.HasGo(m.Versions[core.SandboxDocker]) {
			stage("This space's image has no Go: starting bento's image for build and tests")
			own := *s
			own.sb.Image = core.SandboxImage{OwnClaude: true}
			_, _, gid, _, cleanup, err := a.measureContainer(ctx, &own, scratch, gomod)
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				return m, err
			}
			goID = gid
			m.Notes = append(m.Notes, "Build and tests ran in bento's image: this space's has no Go.")
		}
	}

	dind, dindWhy := dindHosts(s.sb, types, eng)
	dindDir := filepath.Join(scratch, "dind")
	if dind[core.SandboxVM] != "" && vmEng != nil {
		stage("Getting Go's image for Docker-in-Docker into the VM")
		for _, p := range []struct{ platform, name string }{{measure.IntelPlatform, measure.IntelImage}, {"", measure.NativeImage}} {
			if err := vmEng.Pull(ctx, measure.GoImage, p.platform, nil); err != nil {
				return m, fmt.Errorf("pulling %s into the VM: %w", measure.GoImage, err)
			}
			if err := vmEng.Tag(ctx, measure.GoImage, p.name); err != nil {
				return m, err
			}
		}
	}
	if len(dind) > 0 {
		stage("Getting Go's image for Docker-in-Docker, for Intel and for this Mac's CPU")
		for _, p := range []struct{ platform, name string }{{measure.IntelPlatform, measure.IntelImage}, {"", measure.NativeImage}} {
			if eng == nil {
				break
			}
			if err := eng.Pull(ctx, measure.GoImage, p.platform, nil); err != nil {
				return m, fmt.Errorf("pulling %s for Docker-in-Docker: %w", measure.GoImage, err)
			}
			if err := eng.Tag(ctx, measure.GoImage, p.name); err != nil {
				return m, err
			}
		}
		stage("Vendoring watermill's modules for Docker-in-Docker")
		vendored := work
		if a.Sandbox.MeasurePrepare == nil {
			if vendored, err = prepareVendored(a.Files, ctx, a.programs(), cache, work, gomod); err != nil {
				return m, err
			}
		}
		if err := copyTree(a.Files, vendored, dindDir); err != nil {
			return m, err
		}
		if vmScratch != "" {
			if err := copyTree(a.Files, vendored, filepath.Join(vmScratch, "dind")); err != nil {
				return m, err
			}
		}
	}

	m.LoadBefore, m.CPUs = a.macLoad(), a.macCPUs()
	runs := measure.Order(types, measure.Steps)
	update(func(st *measure.State) {
		st.Preparing, st.Total, st.Load, st.CPUs = "", len(runs), m.LoadBefore, m.CPUs
	})
	var samples []measure.Sample
	for i, r := range runs {
		if ctx.Err() != nil {
			return m, ctx.Err()
		}
		update(func(st *measure.State) {
			st.Current = fmt.Sprintf("%s · %s · round %d of %d", measure.Labels[r.Step], r.Type.Name(), r.Round+1, measure.Rounds)
		})
		dindStep := r.Step == measure.DinDRun || r.Step == measure.DinDBuild
		args := measure.Args{Step: r.Step, Round: r.Round, Work: filepath.Join(scratch, "work"), Repo: s.worktree}
		if dindStep {
			args.DockerHost, args.DinD, args.Labels = dind[r.Type], dindDir, plan.Labels
		}
		var res measure.Result
		switch {
		case r.Type == core.SandboxVM:
			vr := vmRun{eng: vmEng, plan: vmPlan, id: vmID, scratch: vmScratch, repo: s.worktree, dockerHost: dind[core.SandboxVM], why: dindWhy[core.SandboxVM], hasGo: measure.HasGo(m.Versions[core.SandboxVM])}
			res = a.measureVMStep(ctx, r, vr)
		case r.Step == measure.Start:
			res = a.measureStart(ctx, r.Type, eng, plan, macProfile)
		case r.Step == measure.Memory:
			res = measureMemory(ctx, r.Type, eng, id)
		case dindStep && dind[r.Type] == "":
			res = measure.Result{Skipped: dindWhy[r.Type]}
		case r.Type == core.SandboxMac && macProfile != "":
			args.Scratch, args.GoCache, args.GoMod = filepath.Join(scratch, "mac"), filepath.Join(scratch, "mac-gocache"), gomod
			if r.Step == measure.SmallFilesCache {
				args.Scratch = filepath.Join(scratch, "mac-cache")
			}
			step := a.programs().Command(ctx, SandboxExec, "-f", macProfile, self, "measure-step", args.Encode())
			step.Env = macEnv
			out, err := step.CombinedOutput()
			res, err = measure.ReadResult(string(out))
			if err != nil {
				res = measure.Result{Skipped: "failed: " + err.Error()}
			}
		case r.Type == core.SandboxDocker:
			args.Scratch, args.GoCache, args.GoMod = filepath.Join(scratch, "docker"), measureGoCache, measureGoMod
			if r.Step == measure.SmallFilesCache {
				args.Scratch = measureGoCache + "/small-files"
			}
			in := id
			if r.Step == measure.Build || r.Step == measure.Tests {
				in = goID
			}
			_, out, err := eng.Exec(ctx, in, "", []string{sandbox.Helper, "measure", args.Encode()})
			if err == nil {
				res, err = measure.ReadResult(out)
			}
			if err != nil {
				res = measure.Result{Skipped: "failed: " + err.Error()}
			}
		default:
			args.Scratch, args.GoCache, args.GoMod = filepath.Join(scratch, r.Type.Key()), filepath.Join(scratch, r.Type.Key()+"-gocache"), gomod
			if r.Step == measure.SmallFilesCache {
				args.Scratch = filepath.Join(scratch, r.Type.Key()+"-cache")
			}
			if a.Sandbox.MeasureStep != nil {
				res = a.Sandbox.MeasureStep(ctx, args)
			} else {
				res = measureOnMac(ctx, a.programs(), self, args)
			}
		}
		sample := measure.Sample{Run: r, Result: res}
		samples = append(samples, sample)
		update(func(st *measure.State) { st.Samples, st.Done = append(st.Samples, sample), i+1 })
	}
	m.LoadAfter = a.macLoad()
	m.At, m.SpaceName, m.Types, m.Summaries = a.now(), s.sp.Name, types, measure.Summarize(samples)
	return m, nil
}

func measureOnMac(ctx context.Context, progs Programs, self string, a measure.Args) measure.Result {
	if self == "" {
		return measure.RunStep(ctx, a)
	}
	out, err := progs.Command(ctx, self, "measure-step", a.Encode()).CombinedOutput()
	r, rerr := measure.ReadResult(string(out))
	if rerr != nil {
		if err == nil {
			err = rerr
		}
		return measure.Result{Skipped: "failed: " + err.Error()}
	}
	return r
}

func dindHosts(sb core.Sandbox, types []core.SandboxType, eng sandbox.Engine) (host, why map[core.SandboxType]string) {
	host, why = map[core.SandboxType]string{}, map[core.SandboxType]string{}
	for _, t := range types {
		switch t {
		case core.SandboxMac:
			why[t] = "no Docker inside the Mac sandbox"
		case core.SandboxVM:
			host[t] = "unix://" + sandbox.SocketPath
		case core.SandboxDocker:
			if sb.Docker == core.DockerSocket && eng != nil {
				host[t] = "unix://" + sandbox.SocketPath
			} else {
				why[t] = "no Docker inside: this sandbox doesn't have your Docker"
			}
		}
	}
	for _, t := range types {
		if t != core.SandboxNone {
			continue
		}
		if len(host) == 0 || eng == nil {
			why[t] = "nothing else here has Docker to compare with"
		} else {
			host[t] = eng.Endpoint()
		}
	}
	return host, why
}

func measureMemory(ctx context.Context, t core.SandboxType, eng sandbox.Engine, id string) measure.Result {
	if !t.Containers() {
		return measure.Result{}
	}
	b, err := eng.Memory(ctx, id)
	if err != nil {
		return measure.Result{Skipped: "failed: " + err.Error()}
	}
	return measure.Result{Value: float64(b) / 1e6}
}

func (a *App) measureStart(ctx context.Context, t core.SandboxType, eng sandbox.Engine, plan sandbox.Plan, macProfile string) measure.Result {
	if !t.Containers() {
		argv := []string{"/usr/bin/true"}
		if t == core.SandboxMac && macProfile != "" {
			argv = []string{SandboxExec, "-f", macProfile, "/usr/bin/true"}
		}
		start := a.now()
		if err := a.programs().Command(ctx, argv[0], argv[1:]...).Run(); err != nil {
			return measure.Result{Skipped: "failed: " + err.Error()}
		}
		return measure.Result{Value: a.now().Sub(start).Seconds()}
	}
	p := plan
	p.Cmd = []string{"version"}
	p.Labels = map[string]string{}
	for k, v := range plan.Labels {
		p.Labels[k] = v
	}
	p.Labels[sandbox.LabelKind] = sandbox.KindMeasure
	start := a.now()
	id, err := eng.Create(ctx, fmt.Sprintf("bento-measure-start-%d", a.now().UnixNano()%1000000), p, sandbox.TermSize{Cols: 80, Rows: 24})
	if err != nil {
		return measure.Result{Skipped: "failed: " + err.Error()}
	}
	defer func() { _ = eng.Remove(context.WithoutCancel(ctx), id) }()
	if err := eng.Start(ctx, id); err != nil {
		return measure.Result{Skipped: "failed: " + err.Error()}
	}
	if _, err := eng.Wait(ctx, id); err != nil {
		return measure.Result{Skipped: "failed: " + err.Error()}
	}
	return measure.Result{Value: a.now().Sub(start).Seconds()}
}

func (a *App) measureContainer(ctx context.Context, s *sandboxStart, scratch, gomod string) (eng sandbox.Engine, plan sandbox.Plan, id, volume string, cleanup func(), err error) {
	return a.scratchContainer(ctx, s, scratch, gomod, "measure", false)
}

func (a *App) scratchContainer(ctx context.Context, s *sandboxStart, scratch, gomod, name string, keepFirewall bool) (eng sandbox.Engine, plan sandbox.Plan, id, volume string, cleanup func(), err error) {
	eng, info, err := a.sandboxEngine(ctx, s)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	g, err := a.gitFactsOf(s.sp, s.worktree)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	main := expandPath(a.Files, s.sp.Path)
	imgRef, build, fingerprint, err := a.sandboxImage(s, main)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	if pending := sandbox.Ungranted(s.sb, s.sp, fingerprint, s.settings); len(pending) > 0 {
		return nil, plan, "", "", nil, fmt.Errorf("approve this sandbox first (%s): start an agent in the space", pending[0].Line)
	}
	if err := a.ensureImage(ctx, eng, imgRef, build, fingerprint, func(func(*core.PaneSandbox)) {}); err != nil {
		return nil, plan, "", "", nil, err
	}
	imgRef, toolsVolume, toolsPaths, toolsEnv, err := a.spaceExtras(ctx, s, eng, imgRef, info.Arch)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	helperDir := a.Sandbox.HelperDir
	if helperDir == "" {
		if helperDir, err = helperbin.Install(a.Files, filepath.Join(a.sandboxCache(), "helper"), info.Arch); err != nil {
			return nil, plan, "", "", nil, err
		}
	}
	who, err := a.imageUser(ctx, eng, imgRef, s.sb.Image.User, helperDir, s.settings.InstallID)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	facts, err := a.sandboxFacts(s, g, main, who, helperDir, "", info)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	facts.ToolsVolume, facts.ToolsPaths, facts.ToolsEnv, facts.ToolsAt = toolsVolume, toolsPaths, toolsEnv, s.toolsAt
	sb := s.sb
	sb.Mounts = append(append([]core.SandboxMount(nil), s.sb.Mounts...), core.SandboxMount{Source: scratch, Target: scratch})
	if gomod != "" {
		sb.Mounts = append(sb.Mounts, core.SandboxMount{Source: gomod, Target: measureGoMod, ReadOnly: true})
	}
	plan, err = sandbox.Build(sb, facts)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	if s.sb.Type == core.SandboxVM {
		if plan, err = a.vmCover(ctx, s, plan); err != nil {
			return nil, plan, "", "", nil, err
		}
	}
	if sb.Docker == core.DockerSocket {
		if gid, err := a.socketGID(ctx, eng, imgRef, helperDir, s.settings.InstallID); err == nil && gid != "" {
			plan.GroupAdd = []string{gid}
		}
	}
	if !keepFirewall {
		plan.Firewall = nil
	}
	volume = sandbox.VolumeName(s.settings.InstallID, s.sp.ID, name, newProbeToken())
	plan.Volumes = append(plan.Volumes, sandbox.VolumeSpec{Name: volume, Owned: true})
	plan.Mounts = append(plan.Mounts, sandbox.Mount{Kind: sandbox.Volume, Source: volume, Target: measureGoCache})
	plan.Cmd = []string{"measure-idle"}
	plan.Labels[sandbox.LabelKind] = sandbox.KindMeasure
	made := eng
	cleanup = func() {
		rm, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if id != "" {
			_ = made.Remove(rm, id)
		}
		_ = made.RemoveVolume(rm, volume)
	}
	if err := a.prepareVolumes(ctx, eng, s, plan, who, helperDir, func(func(*core.PaneSandbox)) {}); err != nil {
		return nil, plan, "", volume, cleanup, err
	}
	id, err = eng.Create(ctx, "bento-"+name+"-"+newProbeToken(), plan, sandbox.TermSize{Cols: 80, Rows: 24})
	if err != nil {
		return nil, plan, "", volume, cleanup, err
	}
	if err := eng.Start(ctx, id); err != nil {
		return nil, plan, id, volume, cleanup, err
	}
	return eng, plan, id, volume, cleanup, nil
}

func prepareWatermill(fsys files.FS, ctx context.Context, progs Programs, dir string) (work, gomod string, err error) {
	work = filepath.Join(dir, "watermill-"+measure.WatermillTag)
	gomod = filepath.Join(dir, "gomod")
	ready := filepath.Join(dir, "ready-"+measure.WatermillTag)
	if _, err := fsys.Stat(ready); err == nil {
		return work, gomod, nil
	}
	if err := fsys.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	_ = fsys.RemoveAll(work)
	if _, err := gitcmd.Run(fsys, dir, "clone", "--quiet", "--depth", "1", "--branch", measure.WatermillTag, measure.WatermillURL, work); err != nil {
		return "", "", err
	}
	cmd := progs.Command(ctx, "go", "mod", "download")
	cmd.Dir = work
	cmd.Env = append(fsys.Environ(), "GOMODCACHE="+gomod, "GOFLAGS=-mod=mod -modcacherw", "GOTOOLCHAIN=local", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("go mod download: %v: %s", err, lastLine(string(out)))
	}
	return work, gomod, fsys.WriteFile(ready, nil, 0o644)
}

func prepareVendored(fsys files.FS, ctx context.Context, progs Programs, dir, work, gomod string) (string, error) {
	vendored := filepath.Join(dir, "watermill-vendored-"+measure.WatermillTag)
	ready := filepath.Join(dir, "ready-vendored-"+measure.WatermillTag)
	if _, err := fsys.Stat(ready); err == nil {
		return vendored, nil
	}
	_ = fsys.RemoveAll(vendored)
	if err := copyTree(fsys, work, vendored); err != nil {
		return "", err
	}
	cmd := progs.Command(ctx, "go", "mod", "vendor")
	cmd.Dir = vendored
	cmd.Env = append(fsys.Environ(), "GOMODCACHE="+gomod, "GOFLAGS=-mod=mod", "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go mod vendor: %v: %s", err, lastLine(string(out)))
	}
	return vendored, fsys.WriteFile(ready, nil, 0o644)
}

func loadAverage(progs Programs) float64 {
	out, err := progs.Command(context.Background(), "sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return 0
	}
	f := strings.Fields(strings.Trim(strings.TrimSpace(string(out)), "{}"))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return v
}

func copyTree(fsys files.FS, from, to string) error {
	return fsys.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if info.IsDir() && info.Name() == ".git" {
			return filepath.SkipDir
		}
		dst := filepath.Join(to, rel)
		if info.IsDir() {
			return fsys.MkdirAll(dst, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		b, err := fsys.ReadFile(p)
		if err != nil {
			return err
		}
		return fsys.WriteFile(dst, b, info.Mode().Perm())
	})
}

func measureVMSandbox(sp core.Space) core.Sandbox {
	sb := sp.Sandbox
	if sb.Type != core.SandboxVM {
		sb = sandbox.Balanced(core.SandboxVM)
		sb.Network = core.NetOpen
	}
	sb.Docker = core.DockerSocket
	sb.Image.OwnClaude, sb.Secrets, sb.Services, sb.Setup = true, nil, nil, nil
	return sb
}

type vmRun struct {
	eng             sandbox.Engine
	plan            sandbox.Plan
	id              string
	scratch, repo   string
	dockerHost, why string
	hasGo           bool
}

func (a *App) measureVMStep(ctx context.Context, r measure.Run, v vmRun) measure.Result {
	args := measure.Args{Step: r.Step, Round: r.Round, Work: filepath.Join(v.scratch, "work"), Repo: v.repo,
		Scratch: filepath.Join(v.scratch, "vm"), GoCache: measureGoCache, GoMod: measureGoMod}
	switch r.Step {
	case measure.Start:
		return a.measureStart(ctx, r.Type, v.eng, v.plan, "")
	case measure.Memory:
		return measureMemory(ctx, r.Type, v.eng, v.id)
	case measure.DinDRun, measure.DinDBuild:
		if v.dockerHost == "" {
			return measure.Result{Skipped: v.why}
		}
		args.DockerHost, args.DinD, args.Labels = v.dockerHost, filepath.Join(v.scratch, "dind"), v.plan.Labels
	case measure.Build, measure.Tests:
		if !v.hasGo {
			return measure.Result{Skipped: "no Go in this space's image"}
		}
	case measure.SmallFilesCache:
		args.Scratch = measureGoCache + "/small-files"
	}
	_, out, err := v.eng.Exec(ctx, v.id, "", []string{sandbox.Helper, "measure", args.Encode()})
	res, rerr := measure.ReadResult(out)
	if err == nil {
		err = rerr
	}
	if err != nil {
		return measure.Result{Skipped: "failed: " + err.Error()}
	}
	return res
}
