package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type imageRuns struct {
	builds map[string]sandbox.ImageRun
	good   map[core.ID]string
	doing  map[core.ID]string
	waits  map[core.ID]core.StepWait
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
	return "\nRunning agents keep the image that built last."
}

type imageFailed struct {
	what string
	verb string
	log  string
	err  error
}

func (e imageFailed) Error() string {
	sentence := sentenceCap(e.what) + " didn't " + e.verb + "."
	if said.Typed(e.err) {
		return sentenceThen(sentence, e.err)
	}
	return sandboxSaid(sentence, "docker", e.output(), e.err)
}

func (e imageFailed) output() string {
	out := e.log
	if e.err != nil && !said.Typed(e.err) {
		out += "\n" + e.err.Error()
	}
	return out
}

func (e imageFailed) KeptOutput() string {
	if strings.TrimSpace(e.log) == "" {
		return ""
	}
	return keepTail(strings.TrimLeft(e.output(), "\n"))
}

func (e imageFailed) Unwrap() error { return e.err }

func imageWords(ref string) string {
	switch {
	case ref == image.Tag():
		return "bento's image"
	case strings.HasPrefix(ref, image.PackagesRepository+":"):
		return "the space's packages"
	}
	return "this space's image"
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
	if out.Doing != "" {
		out.Wait = r.waits[spaceID]
	}
	for _, tag := range []string{out.Tag, out.Base} {
		if run, ok := r.builds[tag]; ok && (out.Last.At.IsZero() || run.At.After(out.Last.At)) {
			out.Last = run
		}
	}
	return out
}

const (
	usualSpaceImageBase  = "space-image/base"
	usualSpaceImageLayer = "space-image/packages"
)

func (a *App) RebuildSpaceImage(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || !sp.Sandbox.Type.Containers() || sp.Sandbox.Image.Dockerfile != "" {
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
	usual := a.usual()
	s := &sandboxStart{sp: sp, sb: sp.Sandbox, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	s.vmBusy = sp.Sandbox.Type == core.SandboxVM && a.vmRunsOthers(sp, "")
	a.background(func() {
		ctx := context.Background()
		var op string
		wait := func(w core.StepWait) {
			a.sbx.mu.Lock()
			if a.sbx.images.waits == nil {
				a.sbx.images.waits = map[core.ID]core.StepWait{}
			}
			a.sbx.images.waits[spaceID] = w
			a.sbx.mu.Unlock()
		}
		begin := func(what, next string) {
			a.sbx.mu.Lock()
			was := a.sbx.images.waits[spaceID]
			a.sbx.mu.Unlock()
			now := a.now()
			if op != "" && !was.Since.IsZero() {
				usual.Add(perf.ThisMac, op, now.Sub(was.Since), now)
			}
			op = next
			if what == "" {
				wait(core.StepWait{})
				return
			}
			wait(core.StepWait{What: what, Since: now, Typical: usual.Typical(perf.ThisMac, op), Forecast: usual.Forecast(perf.ThisMac, op, now)})
		}
		stepped := func(f func(*core.PaneSandbox)) {
			p := core.PaneSandbox{Steps: []core.StartStep{{State: core.StepNow}}}
			f(&p)
			if st := p.Steps[0]; st.Total > 0 {
				a.sbx.mu.Lock()
				w := a.sbx.images.waits[spaceID]
				if w.Total == 0 {
					w.What += ", step"
				}
				w.Done, w.Total, w.Unit = int64(st.Done), int64(st.Total), core.WaitItems
				a.sbx.images.waits[spaceID] = w
				a.sbx.mu.Unlock()
			}
		}
		doing := func(what string) {
			a.sbx.mu.Lock()
			a.sbx.images.doing[spaceID] = what
			a.sbx.mu.Unlock()
			a.post(func() {})
		}
		defer doing("")
		failed := true
		defer func() {
			if failed {
				op = ""
			}
			begin("", "")
		}()
		begin("Docker is building bento's image", usualSpaceImageBase)
		eng, _, err := a.sandboxEngine(ctx, s)
		if err != nil {
			a.noteBuild(image.Tag(), a.now(), errOutput(err), errors.New(sentenceThen("bento's image didn't build.", err)))
			return
		}
		base := sandbox.BuildRequest{Tag: image.Tag(), Context: image.Context(), Dockerfile: "Dockerfile", NoCache: true, Labels: map[string]string{sandbox.LabelManaged: "true"}}
		if err := a.buildImage(ctx, eng, base.Tag, base, stepped); err != nil {
			return
		}
		tag, layer := packagesLayer(sp.Sandbox, image.Tag())
		if layer == nil {
			failed = false
			a.noteGood(spaceID, image.Tag())
			return
		}
		doing("Building the space's packages")
		begin("Docker is building the space's packages", usualSpaceImageLayer)
		layer.NoCache = true
		if err := a.buildImage(ctx, eng, tag, *layer, stepped); err == nil {
			failed = false
			a.noteGood(spaceID, tag)
		}
	})
}
