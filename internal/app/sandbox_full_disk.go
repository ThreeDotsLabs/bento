package app

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

type fullDisk struct {
	gen    int
	disk   sandbox.FullDisk
	before int64
}

func (a *App) FullDisk(paneID core.ID) (sandbox.FullDisk, bool) {
	f, ok := a.sbx.full[paneID]
	return f.disk, ok
}

func (a *App) setFullDisk(paneID core.ID, gen int, change func(*sandbox.FullDisk)) {
	a.post(func() {
		f, ok := a.sbx.full[paneID]
		if !ok || f.gen != gen {
			return
		}
		change(&f.disk)
		a.sbx.full[paneID] = f
	})
}

func (a *App) engineDiskFailure(s *sandboxStart, text string, update func(func(*core.PaneSandbox))) {
	if s.sb.Type != core.SandboxDocker || !noSpace(text) {
		return
	}
	update(func(p *core.PaneSandbox) { p.DiskFull, p.Stop = true, nil })
	a.post(func() {
		if a.sbx.gen[s.paneID] != s.gen {
			return
		}
		info := a.Sandbox.EngineInfo
		if a.Sandbox.Engine == nil {
			info, _ = a.sbx.detection.Engine(a.State.Sandboxing.Engine)
		}
		f := sandbox.FullDisk{Engine: info.Name, Linux: a.State.LocalOS == "linux", Reading: true}
		if f.Engine == "OrbStack" {
			f.Place = sandbox.FullMac
		}
		if a.sbx.full == nil {
			a.sbx.full = map[core.ID]fullDisk{}
		}
		a.sbx.full[s.paneID] = fullDisk{gen: s.gen, disk: f}
		in := a.fullDiskInputs()
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), diskReadTimeout)
			defer cancel()
			eng, info, err := a.sandboxEngine(ctx, s)
			if err != nil {
				a.setFullDisk(s.paneID, s.gen, func(f *sandbox.FullDisk) { f.Reading = false })
				return
			}
			d := a.measureFullDisk(ctx, eng, info, in)
			a.setFullDisk(s.paneID, s.gen, func(f *sandbox.FullDisk) { *f = d })
		})
	})
}

type fullDiskInputs struct {
	install string
	spaces  map[core.ID]bool
	layers  map[string]bool
	linux   bool
	home    string
}

func (a *App) fullDiskInputs() fullDiskInputs {
	in := fullDiskInputs{install: a.State.Sandboxing.InstallID, spaces: map[core.ID]bool{}, layers: map[string]bool{}, linux: a.State.LocalOS == "linux"}
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		in.spaces[sp.ID] = true
		if tag, _ := packagesLayer(sp.Sandbox, image.Tag()); tag != "" {
			in.layers[tag] = true
		}
	}
	in.home, _ = a.Files.UserHomeDir()
	return in
}

func (a *App) measureFullDisk(ctx context.Context, eng sandbox.Engine, info detect.Engine, in fullDiskInputs) sandbox.FullDisk {
	f := sandbox.FullDisk{Engine: info.Name, Linux: in.linux}
	switch info.Name {
	case "Lima":
		f.Instance = detect.LimaInstance(info.Endpoint)
	case "Colima":
		f.Instance = detect.ColimaProfile(info.Endpoint)
	}
	if s, err := eng.DiskSummary(ctx); err == nil {
		f.Summary, f.HasSummary = s, true
	}
	if d, err := eng.DiskUsage(ctx); err == nil {
		f.Plan, f.Planned = sandbox.PlanClean(d, in.install, image.Tag(), in.spaces, in.layers), true
	}
	a.sizeFullDisk(ctx, eng, info, in, &f)
	return f
}

func (a *App) sizeFullDisk(ctx context.Context, eng sandbox.Engine, info detect.Engine, in fullDiskInputs, f *sandbox.FullDisk) {
	ctx, cancel := context.WithTimeout(ctx, diskCheckTimeout)
	defer cancel()
	statfs := a.Sandbox.DiskOf
	if statfs == nil {
		statfs = diskOf
	}
	if info.NativeLinux && info.Name != "Docker Desktop" && strings.HasPrefix(info.Endpoint, "unix://") {
		f.Place = sandbox.FullMachine
		root, err := detect.RootDir(ctx, info.Endpoint, diskCheckTimeout)
		if err != nil || root == "" {
			return
		}
		f.Root = root
		if free, total, ok := statfs(root); ok && total > 0 {
			f.Used, f.Size = total-free, total
		}
		return
	}
	var mac sandbox.FullDisk
	if in.home != "" {
		if free, total, ok := statfs(in.home); ok && total > 0 {
			mac = sandbox.FullDisk{Used: total - free, Size: total}
		}
	}
	if info.Name == "OrbStack" {
		f.Place, f.Used, f.Size = sandbox.FullMac, mac.Used, mac.Size
		return
	}
	used, size, err := engineDF(ctx, eng, f.Plan, in.install)
	switch {
	case err == nil && (sandbox.FullDisk{Used: used, Size: size}).TooFull():
		f.Used, f.Size = used, size
	case mac.TooFull():
		f.Place, f.Used, f.Size = sandbox.FullMac, mac.Used, mac.Size
	case err == nil:
		f.Used, f.Size = used, size
	}
}

func engineDF(ctx context.Context, eng sandbox.Engine, plan sandbox.CleanPlan, install string) (used, size int64, err error) {
	ref := ""
	if plan.Report.Built {
		ref = image.Tag()
	} else {
		for _, im := range plan.Report.Images {
			if len(im.Tags) > 0 {
				ref = im.Tags[0]
				break
			}
		}
	}
	if ref == "" {
		return 0, 0, errors.New("no image of bento's to measure the disk with")
	}
	code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: ref, User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{"df -Pk /"},
		Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: install}, Network: "none",
	})
	if err != nil {
		return 0, 0, err
	}
	if code != 0 {
		return 0, 0, errors.New("df exited with " + strconv.Itoa(code))
	}
	return parseDF(out)
}

func parseDF(out string) (used, size int64, err error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 4 {
		return 0, 0, errors.New("reading df: " + strings.TrimSpace(out))
	}
	blocks, err1 := strconv.ParseInt(f[1], 10, 64)
	avail, err2 := strconv.ParseInt(f[3], 10, 64)
	if err1 != nil || err2 != nil || blocks <= 0 {
		return 0, 0, errors.New("reading df: " + strings.TrimSpace(out))
	}
	size = blocks * 1024
	return size - avail*1024, size, nil
}

func (a *App) CleanFullDisk(paneID core.ID) {
	f, ok := a.sbx.full[paneID]
	if !ok || f.disk.Cleaning || f.disk.Reading {
		return
	}
	f.disk.Cleaning, f.disk.Problem = true, ""
	a.sbx.full[paneID] = f
	if f.disk.Place == sandbox.FullRemote {
		a.cleanRemoteFullDisk(paneID, f)
		return
	}
	before := f.disk
	s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	in := a.fullDiskInputs()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), diskReadTimeout)
		defer cancel()
		eng, info, err := a.sandboxEngine(ctx, s)
		var failed []cleanFail
		var after sandbox.FullDisk
		if err != nil {
			failed = append(failed, cleanFail{"engine", err})
		} else if d, err := eng.DiskUsage(ctx); err != nil {
			failed = append(failed, cleanFail{"engine", err})
		} else {
			plan := sandbox.PlanClean(d, in.install, image.Tag(), in.spaces, in.layers)
			failed = removeUnused(ctx, eng, plan.Report)
			after = a.measureFullDisk(ctx, eng, info, in)
			after.Freed = plan.Size()
			if before.Read() && after.Read() && before.Place == after.Place && before.Used > after.Used {
				after.Freed = before.Used - after.Used
			}
		}
		a.post(func() {
			cur, ok := a.sbx.full[paneID]
			if !ok || cur.gen != f.gen {
				return
			}
			if len(failed) > 0 {
				cur.disk.Cleaning, cur.disk.Problem = false, cleanUpProblem(failed)
				a.sbx.full[paneID] = cur
				return
			}
			after.Cleaned = after.TooFull()
			cur.disk = after
			a.sbx.full[paneID] = cur
			if !after.Cleaned {
				a.restartSandboxPane(paneID)
			}
		})
	})
}

func removeUnused(ctx context.Context, eng sandbox.Engine, r sandbox.DiskReport) []cleanFail {
	var failed []cleanFail
	for _, c := range r.OldContainers {
		if err := eng.Remove(ctx, c.ID); err != nil {
			failed = append(failed, cleanFail{"container", err})
		}
	}
	for _, im := range r.OldImages {
		refs := im.Tags
		if len(refs) == 0 {
			refs = []string{im.ID}
		}
		for _, ref := range refs {
			if err := eng.RemoveImage(ctx, ref); err != nil {
				failed = append(failed, cleanFail{"image", err})
			}
		}
	}
	for _, v := range r.OldVolumes {
		if err := eng.RemoveVolume(ctx, v.Name); err != nil {
			failed = append(failed, cleanFail{"volume", err})
		}
	}
	return failed
}

func (a *App) remoteDiskFailure(paneID, envID core.ID) {
	h, ok := a.State.RemEnv(envID)
	if !ok {
		return
	}
	f := sandbox.FullDisk{Engine: "Docker", Place: sandbox.FullRemote, Host: h.Name, Reading: true}
	if live := a.remEnvsState().live[h.ID]; live != nil && live.Stats.DiskTotal > 0 {
		f.Used, f.Size = live.Stats.DiskTotal-live.Stats.DiskFree, live.Stats.DiskTotal
	}
	if a.sbx.full == nil {
		a.sbx.full = map[core.ID]fullDisk{}
	}
	gen := a.sbx.full[paneID].gen + 1
	a.sbx.full[paneID] = fullDisk{gen: gen, disk: f}
	which := remEnvDocker(h)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), diskCheckTimeout)
		defer cancel()
		api, done, err := a.remEnvAPI(h)
		if err != nil {
			a.setFullDisk(paneID, gen, func(f *sandbox.FullDisk) { f.Reading = false })
			return
		}
		defer done()
		d, err := api.DiskUse(ctx, which)
		a.post(func() {
			cur, ok := a.sbx.full[paneID]
			if !ok || cur.gen != gen {
				return
			}
			cur.disk.Reading = false
			if err == nil {
				cur.disk.Summary = sandbox.DiskSummary{Images: sandbox.DiskPart{Size: d.Images}, BuildCache: sandbox.DiskPart{Size: d.BuildCache}}
				cur.disk.HasSummary, cur.disk.ImagesOnly, cur.disk.Planned = true, true, true
				cur.before = d.Free
			}
			a.sbx.full[paneID] = cur
		})
	})
}

func remEnvDocker(h core.RemEnv) remenv.DockerAnswer {
	if h.Docker == "" {
		return remenv.AnswerAccount
	}
	return h.Docker
}

func (a *App) cleanRemoteFullDisk(paneID core.ID, f fullDisk) {
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	h, ok := a.State.RemEnv(wt.RemEnv)
	if !ok {
		return
	}
	which := remEnvDocker(h)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), diskReadTimeout)
		defer cancel()
		var d remenv.DiskUse
		api, done, err := a.remEnvAPIAsked(h)
		if err == nil {
			d, err = api.FreeUpSpace(ctx, which)
			done()
		}
		a.post(func() {
			cur, ok := a.sbx.full[paneID]
			if !ok || cur.gen != f.gen {
				return
			}
			cur.disk.Cleaning = false
			if err != nil {
				cur.disk.Problem = err.Error()
				a.sbx.full[paneID] = cur
				return
			}
			if cur.before > 0 && d.Free > cur.before {
				cur.disk.Freed = d.Free - cur.before
			}
			if cur.disk.Read() {
				cur.disk.Used = max(cur.disk.Size-d.Free, 0)
			}
			cur.disk.Summary = sandbox.DiskSummary{Images: sandbox.DiskPart{Size: d.Images}, BuildCache: sandbox.DiskPart{Size: d.BuildCache}}
			cur.before = d.Free
			cur.disk.Cleaned = cur.disk.TooFull()
			a.sbx.full[paneID] = cur
			if !cur.disk.Cleaned {
				a.restartSandboxPane(paneID)
			}
		})
	})
}
