package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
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
	mac       macReading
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
		worktree: dir, startDir: dir, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected,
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
		if errors.As(err, new(saidErr)) {
			return m, err
		}
		return m, failedThen("bento couldn't get the workload (watermill "+measure.WatermillTag+").", err)
	}
	scratch := filepath.Join(filepath.Dir(expandPath(a.Files, s.sp.Path)), ".bento-measure-"+newProbeToken()+".noindex")
	defer a.Files.RemoveAll(scratch)
	if err := copyTreeTo(a.Files, work, filepath.Join(scratch, "work")); err != nil {
		return m, fileFailed(measureNotCopied, err)
	}
	for _, t := range types {
		if err := a.Files.MkdirAll(filepath.Join(scratch, t.Key()), 0o755); err != nil {
			return m, fileFailed(measureNotCopied, err)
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
		if s.noSocket != "" {
			m.Notes = append(m.Notes, s.noSocket)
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
	var vmShare files.Root
	var vmRel string
	if slices.Contains(types, core.SandboxVM) {
		stage("Starting the space's VM and a container in it")
		vs := *s
		vs.sp = measureVMSpace(s.sp)
		vs.sb = vs.sp.Sandbox
		vs.vmBusy = s.sp.Sandbox.Type == core.SandboxVM && a.vmRunsOthers(s.sp, s.paneID)
		vs.say = stage
		share := a.vmShare(s.sp.ID)
		vmRel = "measure-" + newProbeToken()
		vmScratch = filepath.Join(share, vmRel)
		defer a.Files.RemoveAll(vmScratch)
		if err := a.Files.MkdirAll(share, 0o755); err != nil {
			return m, fileFailed(measureNotCopiedVM, err)
		}
		if vmShare, err = files.OpenFenced(a.Files, share); err != nil {
			return m, fileFailed(measureNotCopiedVM, err)
		}
		defer vmShare.Close()
		if err := vmShare.MkdirAll(filepath.Join(vmRel, "vm"), 0o755); err != nil {
			return m, fileFailed(measureNotCopiedVM, err)
		}
		stage("Copying the workload and its modules where the VM sees them")
		if err := copyTree(a.Files, work, vmShare, filepath.Join(vmRel, "work")); err != nil {
			return m, fileFailed(measureNotCopiedVM, err)
		}
		if err := copyTree(a.Files, gomod, vmShare, filepath.Join(vmRel, "gomod")); err != nil {
			return m, fileFailed(measureNotCopiedVM, err)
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
			return m, failedThen("The Private VM wasn't ready to measure.", err)
		}
		if vs.noSocket != "" {
			m.Notes = append(m.Notes, vs.noSocket)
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
			return m, failedThen(measureNoMac, err)
		}
		mb.writes = append(mb.writes, scratch)
		mb.reads = append(mb.reads, gomod)
		if real, err := a.Files.EvalSymlinks(self); err == nil {
			mb.reads = append(mb.reads, filepath.Dir(real))
		}
		if macProfile, err = a.macProfile(ctx, ms, mb, 0, "measure"); err != nil {
			return m, failedThen(measureNoMac, err)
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
				return m, failedThen("bento's image wasn't ready for build and tests.", err)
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
				return m, failedThen("Go's image for Docker-in-Docker didn't download into the VM.", sandboxSaidErr("docker", err))
			}
			if err := vmEng.Tag(ctx, measure.GoImage, p.name); err != nil {
				return m, failedThen(noMeasureImage, sandboxSaidErr("docker", err))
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
				return m, failedThen("Go's image for Docker-in-Docker didn't download.", sandboxSaidErr("docker", err))
			}
			if err := eng.Tag(ctx, measure.GoImage, p.name); err != nil {
				return m, failedThen(noMeasureImage, sandboxSaidErr("docker", err))
			}
		}
		stage("Vendoring watermill's modules for Docker-in-Docker")
		vendored := work
		if a.Sandbox.MeasurePrepare == nil {
			if vendored, err = prepareVendored(a.Files, ctx, a.programs(), cache, work, gomod); err != nil {
				return m, err
			}
		}
		if err := copyTreeTo(a.Files, vendored, dindDir); err != nil {
			return m, fileFailed(measureNotCopiedDinD, err)
		}
		if vmScratch != "" {
			if err := copyTree(a.Files, vendored, vmShare, filepath.Join(vmRel, "dind")); err != nil {
				return m, fileFailed(measureNotCopiedDinD+" where the VM sees them", err)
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
			return m, errMeasureStopped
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
			out, runErr := step.CombinedOutput()
			if res, err = measure.ReadResult(string(out)); err != nil {
				res = measure.StepFailed(string(out), runErr)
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
			code, out, err := eng.Exec(ctx, in, "", []string{sandbox.Helper, "measure", args.Encode()})
			switch {
			case err != nil:
				res = measureEngineFailed("bento couldn't run the step in its container.", err)
			default:
				if res, err = measure.ReadResult(out); err != nil {
					res = measure.StepFailed(out, exitStatus(code))
				}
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
		return measure.StepFailed(string(out), err)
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
		return measureEngineFailed("The engine didn't say what the container uses.", err)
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
		if out, err := a.programs().Command(ctx, argv[0], argv[1:]...).CombinedOutput(); err != nil {
			return measure.ProgramFailed(filepath.Base(argv[0]), string(out), err)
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
		return measureEngineFailed("The container wasn't created.", err)
	}
	defer func() { _ = eng.Remove(context.WithoutCancel(ctx), id) }()
	if err := eng.Start(ctx, id); err != nil {
		return measureEngineFailed("The container didn't start.", err)
	}
	if _, err := eng.Wait(ctx, id); err != nil {
		return measureEngineFailed("bento lost the container while it ran.", err)
	}
	return measure.Result{Value: a.now().Sub(start).Seconds()}
}

const (
	measureNotCopied     = "The files to measure with weren't copied"
	measureNotCopiedVM   = measureNotCopied + " where the VM sees them"
	measureNotCopiedDinD = "The files for Docker-in-Docker weren't copied"
	measureNoMac         = "The Mac sandbox wasn't ready to measure."
)

var errMeasureStopped = errors.New("Measure was stopped.")

const noMeasureImage = "The image to measure with wasn't made."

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
	if pending := sandbox.Ungranted(s.sb, s.sp, fingerprint, s.settings, sandboxAllowed(s.sp, s.settings)); len(pending) > 0 {
		return nil, plan, "", "", nil, notApproved(pending[0])
	}
	if err := a.ensureImage(ctx, eng, imgRef, build, fingerprint, func(func(*core.PaneSandbox)) {}); err != nil {
		return nil, plan, "", "", nil, err
	}
	imgRef, toolsVolume, toolsPaths, toolsEnv, err := a.spaceExtras(ctx, s, eng, imgRef, info.Arch)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	helper, err := a.ensureHelper(ctx, eng, info.Arch, imgRef, s.settings.InstallID)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	who, err := a.imageUser(ctx, eng, imgRef, s.sb.Image.User, helper, s.settings.InstallID)
	if err != nil {
		return nil, plan, "", "", nil, err
	}
	facts, err := a.sandboxFacts(s, g, main, who, helper, "", info)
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
	var binds bindCheck
	plan.Mounts, binds, _ = heldBinds(a.Files, plan.Mounts)
	if s.sb.Type == core.SandboxVM {
		if plan, err = a.vmCover(ctx, s, plan); err != nil {
			return nil, plan, "", "", nil, err
		}
	}
	if sb.Docker == core.DockerSocket {
		gid, err := a.socketGID(ctx, eng, imgRef, helper.volume, s.settings.InstallID)
		if gid != "" {
			plan.GroupAdd = []string{gid}
		}
		s.noSocket = errorText(err)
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
	if err := a.prepareVolumes(ctx, eng, s, plan, who, helper.volume, func(func(*core.PaneSandbox)) {}); err != nil {
		return nil, plan, "", volume, cleanup, err
	}
	if err := binds.again(a.Files, plan.Mounts); err != nil {
		return nil, plan, "", volume, cleanup, err
	}
	id, err = eng.Create(ctx, "bento-"+name+"-"+newProbeToken(), binds.forEngine(plan, s.sb.Type == core.SandboxVM), sandbox.TermSize{Cols: 80, Rows: 24})
	if err != nil {
		return nil, plan, "", volume, cleanup, failedThen("The container wasn't created."+docker.Hint(err), sandboxSaidErr("docker", err))
	}
	if err := eng.Start(ctx, id); err != nil {
		return nil, plan, id, volume, cleanup, failedThen("The container didn't start."+docker.Hint(err), sandboxSaidErr("docker", err))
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
		return "", "", saidErr{fileFailed(workloadNotKept, err)}
	}
	_ = fsys.RemoveAll(work)
	if _, err := gitcmd.Run(fsys, dir, "clone", "--quiet", "--depth", "1", "--branch", measure.WatermillTag, measure.WatermillURL, work); err != nil {
		var ge *gitcmd.Error
		out, how := "", err
		if errors.As(err, &ge) {
			out, how = ge.Stderr, ge.Err
		}
		return "", "", saidErr{errors.New(sandboxSaid("bento couldn't download watermill.", "git", out, how))}
	}
	cmd := progs.Command(ctx, "go", "mod", "download")
	cmd.Dir = work
	cmd.Env = append(fsys.Environ(), "GOMODCACHE="+gomod, "GOFLAGS=-mod=mod -modcacherw", "GOTOOLCHAIN=local", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", saidErr{errors.New(sandboxSaid("bento couldn't download the workload's modules.", "go", string(out), err))}
	}
	if err := fsys.WriteFile(ready, nil, 0o644); err != nil {
		return "", "", saidErr{fileFailed(workloadNotKept, err)}
	}
	return work, gomod, nil
}

const workloadNotKept = "bento couldn't keep the workload to measure with in its cache"

func prepareVendored(fsys files.FS, ctx context.Context, progs Programs, dir, work, gomod string) (string, error) {
	vendored := filepath.Join(dir, "watermill-vendored-"+measure.WatermillTag)
	ready := filepath.Join(dir, "ready-vendored-"+measure.WatermillTag)
	if _, err := fsys.Stat(ready); err == nil {
		return vendored, nil
	}
	_ = fsys.RemoveAll(vendored)
	if err := copyTreeTo(fsys, work, vendored); err != nil {
		return "", fileFailed(workloadNotKept, err)
	}
	cmd := progs.Command(ctx, "go", "mod", "vendor")
	cmd.Dir = vendored
	cmd.Env = append(fsys.Environ(), "GOMODCACHE="+gomod, "GOFLAGS=-mod=mod", "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.New(sandboxSaid("bento couldn't vendor the workload's modules.", "go", string(out), err))
	}
	if err := fsys.WriteFile(ready, nil, 0o644); err != nil {
		return "", fileFailed(workloadNotKept, err)
	}
	return vendored, nil
}

func copyTree(fsys files.FS, from string, dst files.Root, to string) error {
	src, err := files.OpenFenced(fsys, from)
	if err != nil {
		return err
	}
	defer src.Close()
	return copyTreeIn(src, ".", dst, to)
}

func copyTreeIn(src files.Root, from string, dst files.Root, to string) error {
	if err := dst.MkdirAll(to, 0o755); err != nil {
		return err
	}
	entries, err := files.ReadDirIn(src, from)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if files.IsGitName(e.Name()) {
			continue
		}
		s, d := filepath.Join(from, e.Name()), filepath.Join(to, e.Name())
		switch {
		case e.IsDir():
			if err := copyTreeIn(src, s, dst, d); err != nil {
				return err
			}
		case e.Type().IsRegular():
			f, err := src.Open(s)
			if err != nil {
				return err
			}
			info, err := f.Stat()
			var b []byte
			if err == nil {
				b, err = files.ReadAllMax(f, s, maxRegenerateFile)
			}
			f.Close()
			if err != nil {
				return err
			}
			if err := files.Replace(dst, d, b, info.Mode().Perm()); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyTreeTo(fsys files.FS, from, to string) error {
	if err := fsys.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	dst, err := files.OpenFenced(fsys, filepath.Dir(to))
	if err != nil {
		return err
	}
	defer dst.Close()
	return copyTree(fsys, from, dst, filepath.Base(to))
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

func measureVMSpace(sp core.Space) core.Space {
	vs := sp
	vs.Sandbox = measureVMSandbox(sp)
	vs.Own = maps.Clone(sp.Own)
	if vs.Own == nil {
		vs.Own = map[string]string{}
	}
	has := spacesettings.SandboxValues(sp.Sandbox)
	for k, v := range spacesettings.SandboxValues(vs.Sandbox) {
		if was, ok := has[k]; !ok || was != v {
			vs.Own[k] = v
		}
	}
	return vs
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
	code, out, err := v.eng.Exec(ctx, v.id, "", []string{sandbox.Helper, "measure", args.Encode()})
	if err != nil {
		return measureEngineFailed("bento couldn't run the step in the VM's container.", err)
	}
	res, err := measure.ReadResult(out)
	if err != nil {
		return measure.StepFailed(out, exitStatus(code))
	}
	return res
}

func measureEngineFailed(sentence string, err error) measure.Result {
	said := sandboxSaidErr("docker", err)
	var answer programSaid
	if errors.As(said, &answer) {
		if first, _, more := strings.Cut(answer.text, "\n"); more {
			return measure.Result{
				Failed: sentenceThen(sentence, programSaid{text: first, err: err}),
				Output: strings.TrimPrefix(answer.text, "docker said: "),
			}
		}
	}
	return measure.Result{Failed: sentenceThen(sentence, said)}
}

func exitStatus(code int) error {
	if code == 0 {
		return nil
	}
	return fmt.Errorf("exit status %d", code)
}
