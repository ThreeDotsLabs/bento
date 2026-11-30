package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const diskReadTimeout = 2 * time.Minute

type diskRuntime struct {
	state   sandbox.DiskState
	reading bool
}

func (a *App) OpenEngine(name string) {
	app := detect.App(name)
	if app == "" {
		return
	}
	a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.Sandboxes.ContainerEngineAppOpened++ })
	a.background(func() {
		_ = a.programs().Command(context.Background(), "open", "-g", "-a", app).Run()
		a.post(a.RefreshSandboxDetection)
	})
}

func (a *App) SandboxDisk() sandbox.DiskState { return a.sbx.disk.state }

func (a *App) RefreshSandboxDisk() {
	if a.sbx.disk.reading {
		return
	}
	a.sbx.disk.reading = true
	s := &sandboxStart{settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected}
	install := a.State.Sandboxing.InstallID
	spaces := map[core.ID]bool{}
	layers := map[string]bool{}
	for _, sp := range a.State.Spaces {
		spaces[sp.ID] = true
		if tag, _ := packagesLayer(sp.Sandbox, image.Tag()); tag != "" {
			layers[tag] = true
		}
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), diskReadTimeout)
		defer cancel()
		var r sandbox.DiskReport
		problem := ""
		macTools := tools.Unused(tools.Installed(a.Files, a.macToolsStore()), a.toolsKept())
		eng, _, err := a.sandboxEngine(ctx, s)
		if err == nil {
			var d sandbox.Disk
			if d, err = eng.DiskUsage(ctx); err == nil {
				r = sandbox.Report(d, install, image.Tag(), spaces, layers)
				r.OldEngineTools = a.unusedEngineTools(ctx, eng, install, r)
			}
		}
		if err != nil {
			problem = err.Error()
			if errors.Is(err, context.DeadlineExceeded) || strings.Contains(problem, "deadline exceeded") {
				problem = fmt.Sprintf("Your Docker took over %s to say what it holds (it sizes every volume to answer, slower on a busy Mac): Check again later.", diskReadTimeout)
			}
		}
		a.post(func() {
			a.sbx.disk.reading = false
			st := &a.sbx.disk.state
			st.At = a.now()
			if problem != "" {
				st.Problem = problem
				st.Report.OldTools = macTools
				return
			}
			r.OldTools = macTools
			st.Report = r
		})
	})
}

func (a *App) BuildSandboxImage() {
	if a.sbx.disk.state.Doing != "" {
		return
	}
	a.sbx.disk.state.Doing, a.sbx.disk.state.Problem, a.sbx.disk.state.Log = "Building bento's image", "", ""
	s := &sandboxStart{settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected}
	a.background(func() {
		ctx := context.Background()
		eng, _, err := a.sandboxEngine(ctx, s)
		var log []string
		if err == nil {
			req := sandbox.BuildRequest{Tag: image.Tag(), Context: image.Context(), Dockerfile: "Dockerfile", Labels: map[string]string{sandbox.LabelManaged: "true"}}
			err = eng.Build(ctx, req, func(line string) {
				log = append(log, line)
				if len(log) > 400 {
					log = log[len(log)-400:]
				}
				doing := "Building bento's image"
				if strings.HasPrefix(line, "Step ") {
					doing += " · " + strings.ToLower(strings.SplitN(line, " : ", 2)[0])
				}
				text := strings.Join(log, "\n")
				a.post(func() { a.sbx.disk.state.Doing, a.sbx.disk.state.Log = doing, text })
			})
		}
		a.post(func() {
			a.sbx.disk.state.Doing = ""
			if err != nil {
				a.sbx.disk.state.Problem = "Building bento's image: " + err.Error()
			}
			a.RefreshSandboxDisk()
		})
	})
}

func (a *App) unusedEngineTools(ctx context.Context, eng sandbox.Engine, install string, r sandbox.DiskReport) []string {
	volume := a.toolsVolume(install)
	if !r.Built || !slices.ContainsFunc(r.Volumes, func(v sandbox.DiskVolume) bool { return v.Name == volume }) {
		return nil
	}
	if slices.ContainsFunc(r.Containers, func(c sandbox.Container) bool { return c.Running }) {
		return nil
	}
	code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: image.Tag(), User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{tools.ContainerInstalled},
		Mounts: []sandbox.Mount{{Kind: sandbox.Volume, Source: volume, Target: tools.StoreDir, ReadOnly: true}},
		Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: install}, Network: "none",
	})
	if err != nil || code != 0 {
		return nil
	}
	return tools.Unused(tools.ParseInstalled(out), a.toolsKept())
}

func (a *App) cleanEngineTools(ctx context.Context, eng sandbox.Engine, install string, rels []string) error {
	rels = stillUnused(rels, a.toolsKept())
	if len(rels) == 0 {
		return nil
	}
	script, err := tools.ContainerRemove(rels)
	if err != nil {
		return err
	}
	volume := a.toolsVolume(install)
	code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: image.Tag(), User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{script},
		Mounts: []sandbox.Mount{{Kind: sandbox.Volume, Source: volume, Target: tools.StoreDir}},
		Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: install}, Network: "none",
	})
	if err == nil && code != 0 {
		err = fmt.Errorf("exit %d: %s", code, strings.TrimSpace(out))
	}
	if err != nil {
		return fmt.Errorf("the tools' store: %w", err)
	}
	a.storeForget(eng.Endpoint() + "\x00" + volume)
	return nil
}

func stillUnused(rels []string, keep map[string]bool) []string {
	var out []string
	for _, r := range rels {
		if !keep[r] {
			out = append(out, r)
		}
	}
	return out
}

func (a *App) CleanSandbox() {
	st := &a.sbx.disk.state
	if st.Doing != "" {
		return
	}
	r := st.Report
	install := a.State.Sandboxing.InstallID
	st.Doing, st.Problem = "Cleaning up", ""
	s := &sandboxStart{settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var failed []string
		eng, _, err := a.sandboxEngine(ctx, s)
		if err == nil {
			for _, c := range r.OldContainers {
				if err := eng.Remove(ctx, c.ID); err != nil {
					failed = append(failed, err.Error())
				}
			}
			for _, im := range r.OldImages {
				refs := im.Tags
				if len(refs) == 0 {
					refs = []string{im.ID}
				}
				for _, ref := range refs {
					if err := eng.RemoveImage(ctx, ref); err != nil {
						failed = append(failed, err.Error())
					}
				}
			}
			for _, v := range r.OldVolumes {
				if err := eng.RemoveVolume(ctx, v.Name); err != nil {
					failed = append(failed, err.Error())
				}
			}
			if err := a.cleanEngineTools(ctx, eng, install, r.OldEngineTools); err != nil {
				failed = append(failed, err.Error())
			}
		} else {
			failed = append(failed, err.Error())
		}
		if err := tools.RemoveInstalls(a.Files, a.macToolsStore(), stillUnused(r.OldTools, a.toolsKept())); err != nil {
			failed = append(failed, "the Mac sandbox's tools: "+err.Error())
		}
		a.post(func() {
			a.sbx.disk.state.Doing = ""
			if len(failed) > 0 {
				a.sbx.disk.state.Problem = "Some things weren't removed: " + strings.Join(failed, "; ")
			}
			a.RefreshSandboxDisk()
		})
	})
}
