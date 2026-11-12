package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type imageRuns struct {
	builds map[string]sandbox.ImageRun
	good   map[core.ID]string
	doing  map[core.ID]string
	loaded bool
}

const buildLogKept = 64 << 10

func (a *App) loadBuilds() {
	r := &a.sbx.images
	if r.loaded {
		return
	}
	r.loaded = true
	if r.builds == nil {
		r.builds = map[string]sandbox.ImageRun{}
	}
	if a.BuildsFile == "" {
		return
	}
	b, err := a.Files.ReadFile(a.BuildsFile)
	if err != nil {
		return
	}
	var kept map[string]sandbox.ImageRun
	if json.Unmarshal(b, &kept) != nil {
		return
	}
	for tag, run := range kept {
		if _, ok := r.builds[tag]; !ok {
			r.builds[tag] = run
		}
	}
}

func (a *App) noteBuild(tag string, began time.Time, log string, err error) {
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	r := &a.sbx.images
	a.loadBuilds()
	if len(log) > buildLogKept {
		log = log[len(log)-buildLogKept:]
	}
	run := sandbox.ImageRun{Tag: tag, At: began, Took: time.Since(began), Log: log}
	if err != nil {
		run.Err = err.Error()
	}
	r.builds[tag] = run
	if a.BuildsFile != "" {
		if b, err := json.Marshal(r.builds); err == nil {
			_ = spacefile.WriteAtomic(a.Files, a.BuildsFile, b)
		}
	}
}

func (a *App) noteGood(spaceID core.ID, tag string) {
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	r := &a.sbx.images
	if r.good == nil {
		r.good = map[core.ID]string{}
	}
	r.good[spaceID] = tag
}

func packagesLayer(sb core.Sandbox, base string) (string, *sandbox.BuildRequest) {
	if sb.Image.Dockerfile != "" {
		return "", nil
	}
	var df string
	switch fp := frozenFor(sb); {
	case len(sb.Packages) == 0:
	case fp != nil:
		df = image.FrozenPackagesDockerfile(base, *fp)
	default:
		df = image.PackagesDockerfile(base, sb.Packages)
	}
	df = image.WithLinks(df, base, alsoAtLinks(sb))
	if df == "" {
		return "", nil
	}
	tag := image.LayerTag(df)
	if len(sb.Packages) > 0 && frozenFor(sb) == nil && len(alsoAtLinks(sb)) == 0 {
		tag = image.PackagesTag(base, sb.Packages)
	}
	return tag, &sandbox.BuildRequest{Tag: tag, Context: image.ContextOf([]byte(df)), Dockerfile: "Dockerfile",
		Labels: map[string]string{sandbox.LabelManaged: "true"}}
}

func alsoAtLinks(sb core.Sandbox) []image.Link {
	lock := tools.Lock{}
	for name, ft := range sb.Frozen {
		if spec, ok := sb.Toolchains[name]; ok && ft.For == spec && ft.Own != nil {
			lock[name] = tools.FromFrozen(ft)
		}
	}
	var out []image.Link
	for _, l := range tools.Links(tools.StoreDir, lock) {
		out = append(out, image.Link{Path: l.Path, Target: l.Target})
	}
	return out
}

func frozenFor(sb core.Sandbox) *core.FrozenPackages {
	fp := sb.FrozenPackages
	if fp == nil || len(fp.Packages) != len(sb.Packages) {
		return nil
	}
	for _, p := range sb.Packages {
		if _, ok := fp.Packages[p]; !ok {
			return nil
		}
	}
	return fp
}

func (a *App) keptImage(spaceID core.ID) string {
	a.sbx.mu.Lock()
	good := a.sbx.images.good[spaceID]
	a.sbx.mu.Unlock()
	if good == "" {
		return ""
	}
	return "\nRunning agents keep " + good + ", the image that built last."
}

func (a *App) SpaceImage(spaceID core.ID) sandbox.SpaceImage {
	sp, _ := a.State.Space(spaceID)
	out := sandbox.SpaceImage{Base: image.Tag(), Tag: image.Tag()}
	switch {
	case sp.Sandbox.Image.Dockerfile != "":
		out.Tag = sp.Sandbox.Image.Tag
		if out.Tag == "" {
			out.Tag = "bento/space-" + strings.ToLower(string(sp.ID)) + ":latest"
		}
	default:
		if tag, _ := packagesLayer(sp.Sandbox, image.Tag()); tag != "" {
			out.Tag = tag
		}
	}
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	r := &a.sbx.images
	a.loadBuilds()
	out.Good, out.Doing = r.good[spaceID], r.doing[spaceID]
	for _, tag := range []string{out.Tag, out.Base} {
		if run, ok := r.builds[tag]; ok && (out.Last.At.IsZero() || run.At.After(out.Last.At)) {
			out.Last = run
		}
	}
	return out
}

func (a *App) RebuildSpaceImage(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Sandbox.Type != core.SandboxDocker || sp.Sandbox.Image.Dockerfile != "" {
		return
	}
	a.sbx.mu.Lock()
	if a.sbx.images.doing == nil {
		a.sbx.images.doing = map[core.ID]string{}
	}
	if a.sbx.images.doing[spaceID] != "" {
		a.sbx.mu.Unlock()
		return
	}
	a.sbx.images.doing[spaceID] = "Building bento's image"
	a.sbx.mu.Unlock()
	s := &sandboxStart{sp: sp, sb: sp.Sandbox, settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected}
	a.background(func() {
		ctx := context.Background()
		doing := func(what string) {
			a.sbx.mu.Lock()
			a.sbx.images.doing[spaceID] = what
			a.sbx.mu.Unlock()
			a.post(func() {})
		}
		defer doing("")
		eng, _, err := a.sandboxEngine(ctx, s)
		if err != nil {
			a.noteBuild(image.Tag(), a.now(), "", err)
			return
		}
		base := sandbox.BuildRequest{Tag: image.Tag(), Context: image.Context(), Dockerfile: "Dockerfile", NoCache: true, Labels: map[string]string{sandbox.LabelManaged: "true"}}
		if err := a.buildImage(ctx, eng, base.Tag, base, func(func(*core.PaneSandbox)) {}); err != nil {
			return
		}
		tag, layer := packagesLayer(sp.Sandbox, image.Tag())
		if layer == nil {
			a.noteGood(spaceID, image.Tag())
			return
		}
		doing("Building the packages' layer")
		layer.NoCache = true
		if err := a.buildImage(ctx, eng, tag, *layer, func(func(*core.PaneSandbox)) {}); err == nil {
			a.noteGood(spaceID, tag)
		}
	})
}
