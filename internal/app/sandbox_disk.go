package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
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
	cmd := engineAppCommand(a.State.LocalOS, detect.App(name), true)
	if cmd == nil {
		return
	}
	a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.Sandboxes.ContainerEngineAppOpened++ })
	a.background(func() {
		_ = a.programs().Command(context.Background(), cmd[0], cmd[1:]...).Run()
		a.post(a.RefreshSandboxDetection)
	})
}

func (a *App) SandboxDisk() sandbox.DiskState { return a.sbx.disk.state }

func (a *App) RefreshSandboxDisk() {
	if a.sbx.disk.reading {
		return
	}
	a.sbx.disk.reading = true
	s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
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
	a.sbx.disk.state.Doing, a.sbx.disk.state.Problem, a.sbx.disk.state.Log, a.sbx.disk.state.BuildFailed = "Building bento's image", "", "", false
	a.beginDiskWait("Docker is building bento's image", usualImageBuild)
	s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	a.background(func() {
		ctx := context.Background()
		eng, _, err := a.sandboxEngine(ctx, s)
		engineErr := err != nil
		var log []string
		if err == nil {
			req := sandbox.BuildRequest{Tag: image.Tag(), Context: image.Context(), Dockerfile: "Dockerfile", Labels: map[string]string{sandbox.LabelManaged: "true"}}
			err = eng.Build(ctx, req, func(line string) {
				log = append(log, line)
				if len(log) > 400 {
					log = log[len(log)-400:]
				}
				doing := "Building bento's image"
				step, steps, isStep := diskBuildStep(line)
				if strings.HasPrefix(line, "Step ") {
					doing += " · " + strings.ToLower(strings.SplitN(line, " : ", 2)[0])
				}
				text := strings.Join(log, "\n")
				a.post(func() {
					st := &a.sbx.disk.state
					st.Doing, st.Log = doing, text
					if isStep {
						st.Step, st.Steps = step, steps
					}
				})
			})
		}
		end := a.now()
		problem := ""
		switch {
		case err != nil && engineErr:
			problem = sentenceThen("bento's image didn't build.", err)
		case err != nil:
			log = append(log, image.Tag()+": "+err.Error())
			problem = imageFailed{what: "bento's image", verb: "build", log: strings.Join(log, "\n"), err: err}.Error()
		}
		text := strings.Join(log, "\n")
		a.post(func() {
			a.endDiskWait(usualImageBuild, err == nil, end)
			st := &a.sbx.disk.state
			st.Doing, st.BuildFailed = "", err != nil
			if err != nil {
				st.Problem, st.Log = problem, text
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
		err = programSaid{text: programWords("sh", out, exitStatus(code)), err: exitStatus(code)}
	}
	if err != nil {
		return err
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
	a.beginDiskWait("Docker is removing what bento no longer uses", usualDiskClean)
	s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var failed []cleanFail
		eng, _, err := a.sandboxEngine(ctx, s)
		if err == nil {
			failed = removeUnused(ctx, eng, r)
			if err := a.cleanEngineTools(ctx, eng, install, r.OldEngineTools); err != nil {
				failed = append(failed, cleanFail{"tools", err})
			}
		} else {
			failed = append(failed, cleanFail{"engine", err})
		}
		if err := tools.RemoveInstalls(a.Files, a.macToolsStore(), stillUnused(r.OldTools, a.toolsKept())); err != nil {
			failed = append(failed, cleanFail{"mac tools", err})
		}
		end := a.now()
		a.post(func() {
			a.endDiskWait(usualDiskClean, len(failed) == 0, end)
			a.sbx.disk.state.Doing = ""
			if len(failed) > 0 {
				a.sbx.disk.state.Problem = cleanUpProblem(failed)
			}
			a.RefreshSandboxDisk()
		})
	})
}

const (
	usualImageBuild = "sandbox/image-build"
	usualDiskClean  = "sandbox/clean-up"
)

func (a *App) beginDiskWait(who, op string) {
	st := &a.sbx.disk.state
	st.Who, st.Since, st.Typical, st.Step, st.Steps = who, a.now(), a.usual().Typical(perf.ThisMac, op), 0, 0
	st.Forecast = a.usual().Forecast(perf.ThisMac, op, st.Since)
}

func (a *App) endDiskWait(op string, ok bool, end time.Time) {
	st := &a.sbx.disk.state
	if ok && !st.Since.IsZero() {
		a.usual().Add(perf.ThisMac, op, end.Sub(st.Since), end)
	}
	st.Who, st.Since, st.Typical, st.Step, st.Steps = "", time.Time{}, 0, 0, 0
}

func diskBuildStep(line string) (step, steps int, ok bool) {
	m := buildStep.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return 0, 0, false
	}
	done, total := m[1], m[2]
	if done == "" {
		done, total = m[3], m[4]
	}
	step, _ = strconv.Atoi(done)
	steps, _ = strconv.Atoi(total)
	return step, steps, true
}

type cleanFail struct {
	kind string
	err  error
}

func cleanUpProblem(failed []cleanFail) string {
	count := map[string]int{}
	var order []string
	var engine, mac, first error
	inUse := true
	for _, f := range failed {
		switch f.kind {
		case "engine":
			engine = f.err
			continue
		case "mac tools":
			mac = f.err
			continue
		}
		if count[f.kind] == 0 {
			order = append(order, f.kind)
		}
		count[f.kind]++
		inUse = inUse && stillUsed(f.err)
		if first == nil {
			first = f.err
		}
	}
	var says []string
	switch {
	case engine != nil && mac == nil:
		says = append(says, sentenceThen("Clean Up didn't run.", engine))
	case engine != nil:
		says = append(says, sentenceThen("Clean Up didn't reach Docker.", engine))
	}
	if len(order) > 0 {
		var parts []string
		n := 0
		for _, k := range order {
			parts = append(parts, cleanWords(k, count[k]))
			n += count[k]
		}
		text := "Clean Up didn't remove " + cleanJoin(parts) + "."
		if inUse {
			them := "them"
			if n == 1 {
				them = "it"
			}
			text += " A container still uses " + them + ": stop the agents that run there, then Clean Up again."
		}
		var own saysItself
		if errors.As(first, &own) {
			text += " " + own.Said()
		} else {
			text += " " + sandboxSaidErr("docker", first).Error()
		}
		says = append(says, text)
	}
	if mac != nil {
		says = append(says, fileFailed("Clean Up didn't remove the Mac sandbox's old tool versions", mac).Error())
	}
	return strings.Join(says, " ")
}

func stillUsed(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "is using its referenced image") || strings.Contains(msg, "volume is in use") || strings.Contains(msg, "container is running")
}

func cleanWords(kind string, n int) string {
	switch kind {
	case "container":
		if n == 1 {
			return "a stopped container"
		}
		return fmt.Sprintf("%d stopped containers", n)
	case "image":
		if n == 1 {
			return "an image bento no longer uses"
		}
		return fmt.Sprintf("%d images bento no longer uses", n)
	case "volume":
		if n == 1 {
			return "a volume"
		}
		return fmt.Sprintf("%d volumes", n)
	}
	return "the old tool versions in Docker"
}

func cleanJoin(parts []string) string {
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}
