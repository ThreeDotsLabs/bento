package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/runtimes"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type langGet struct {
	offer    *runtimes.Offer
	looked   bool
	none     string
	project  string
	cancel   context.CancelFunc
	progress string
	failed   string
}

func (a *App) langNeedLocked(s *langSession, need *server.Runtime) {
	s.need = need
	if need == nil || s.remEnv != "" {
		return
	}
	g := a.langGetLocked(*need)
	if g.looked {
		return
	}
	g.looked = true
	a.lookForRuntime(*need)
}

func (a *App) langGetLocked(r server.Runtime) *langGet {
	if a.lang.gets == nil {
		a.lang.gets = map[server.Runtime]*langGet{}
	}
	g, ok := a.lang.gets[r]
	if !ok {
		g = &langGet{}
		a.lang.gets[r] = g
	}
	return g
}

func (a *App) lookForRuntime(r server.Runtime) {
	src, env := a.runtimeSource(), a.langEnv()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, g := range runtimes.Installed(env.Files, env.DataDir) {
			if g.Runtime == r {
				a.post(func() { a.startWaiting(r) })
				return
			}
		}
		offer, err := src.Find(ctx, r)
		a.post(func() {
			a.lang.mu.Lock()
			defer a.lang.mu.Unlock()
			g := a.langGetLocked(r)
			var none *runtimes.NoBuild
			switch {
			case errors.As(err, &none):
				g.none = err.Error()
			case err == nil:
				g.offer = &offer
			}
		})
	})
}

func (a *App) startWaiting(r server.Runtime) {
	a.lang.mu.Lock()
	delete(a.lang.gets, r)
	a.lang.runtimesAt = time.Time{}
	var waiting []*langSession
	for _, s := range a.lang.sessions {
		if s.need != nil && *s.need == r && s.remEnv == "" && !s.fitted[r] {
			waiting = append(waiting, s)
		}
	}
	a.lang.mu.Unlock()
	for _, s := range waiting {
		a.startAgain(s)
	}
}

func (a *App) runtimeSource() runtimes.Source {
	if a.Runtimes != nil {
		return *a.Runtimes
	}
	return runtimes.Source{
		Free: func(dir string) (int64, bool) {
			free, _, ok := diskOf(dir)
			return free, ok
		},
		Size: func(ctx context.Context, url string) int64 {
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
			if err != nil {
				return 0
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return 0
			}
			_ = resp.Body.Close()
			return max(0, resp.ContentLength)
		},
	}
}

func (a *App) langFixLocked(s *langSession) *lang.Fix {
	if r := s.release; r != nil && s.remEnv == "" {
		f := &lang.Fix{Title: s.adapter.Name() + " " + r.Version, Label: "Install the Release for " + r.For, Note: r.Note}
		if b, ok := a.lang.binaries[s.group]; ok {
			f.Failed = b.failed
		}
		return f
	}
	if s.need == nil || s.remEnv != "" || s.fitted[*s.need] {
		return nil
	}
	g := a.langGetLocked(*s.need)
	title := s.need.Title()
	f := &lang.Fix{Title: title, Label: "Get " + title}
	switch {
	case g.cancel != nil:
		f.Busy = "Getting " + title + " for " + g.project
		if g.progress != "" {
			f.Busy += ": " + g.progress
		}
	case g.failed != "":
		f.Failed = g.failed
	case g.none != "":
		f.None = g.none
	case g.offer != nil:
		f.Note = g.offer.Note()
	default:
		f.Note = "downloads it into bento's data folder"
	}
	return f
}

func (a *App) GetRuntime(wt core.ID, path string) {
	if f := a.LangStatus(wt, path).Fix; f != nil && f.Command != "" {
		a.post(func() {
			if err := a.RunSetup(a.now(), wt, path, false); err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Could not run " + f.Title, Body: fullStop(upperFirst(said.Of(err))), Line: core.NoticeLineFailed}})
			}
		})
		return
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s := a.langSessionOfLocked(wt, path)
	if s != nil && s.release != nil && s.remEnv == "" {
		group := s.group
		a.lang.mu.Unlock()
		a.installServer(group)
		a.lang.mu.Lock()
		return
	}
	if s == nil || s.need == nil || s.remEnv != "" {
		return
	}
	r := *s.need
	g := a.langGetLocked(r)
	if g.cancel != nil || g.none != "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.cancel, g.progress, g.failed, g.project = cancel, "", "", a.spaceNameLocked(s)
	src, env, offer, project := a.runtimeSource(), a.langEnv(), g.offer, g.project
	log := s.log
	log.add(langEntry{At: a.now(), Kind: "start", Text: "bento gets " + r.Title() + " for " + project})
	a.background(func() {
		defer cancel()
		err := func() error {
			if offer == nil {
				o, err := src.Find(ctx, r)
				if err != nil {
					return err
				}
				offer = &o
			}
			return src.Install(ctx, env.Files, env.DataDir, *offer, project, func(line string) {
				a.post(func() {
					a.lang.mu.Lock()
					g.progress = line
					a.lang.mu.Unlock()
				})
			})
		}()
		canceled := ctx.Err() != nil
		a.post(func() { a.runtimeGot(r, g, log, err, canceled) })
	})
}

func (a *App) runtimeGot(r server.Runtime, g *langGet, log *langLog, err error, canceled bool) {
	a.lang.mu.Lock()
	g.cancel, g.progress = nil, ""
	switch {
	case err != nil && canceled:
		log.add(langEntry{At: a.now(), Kind: "stop", Text: "getting " + r.Title() + " was canceled"})
	case err != nil:
		g.failed = runtimeFailed(r, err)
		log.add(langEntry{At: a.now(), Kind: "stop", Level: "error", Text: g.failed})
	default:
		log.add(langEntry{At: a.now(), Kind: "stop", Text: "bento has " + r.Title()})
	}
	a.lang.mu.Unlock()
	if err == nil {
		a.startWaiting(r)
	}
}

func runtimeFailed(r server.Runtime, err error) string {
	var room *runtimes.NoRoom
	if errors.As(err, &room) {
		return fullStop(upperFirst(err.Error()))
	}
	var download *server.DownloadError
	if errors.As(err, &download) {
		return "Couldn't get " + r.Title() + ": the download failed (" + strings.TrimSuffix(said.Of(download.Err), ".") + ")."
	}
	return "Couldn't get " + r.Title() + ": " + fullStop(said.Of(err))
}

func (a *App) CancelRuntime(wt core.ID, path string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s := a.langSessionOfLocked(wt, path)
	if s == nil || s.need == nil {
		return
	}
	if g := a.langGetLocked(*s.need); g.cancel != nil {
		g.cancel()
	}
}

const runtimesEvery = 10 * time.Second

func (a *App) LangRuntimes() []lang.Download {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if now := a.now(); now.Sub(a.lang.runtimesAt) > runtimesEvery {
		a.lang.runtimesAt = now
		env := a.langEnv()
		a.background(func() {
			var list []lang.Download
			for _, g := range runtimes.Installed(env.Files, env.DataDir) {
				list = append(list, lang.Download{Runtime: g.Runtime, Title: g.Title(), Full: g.Full, For: g.For, Size: fmt.Sprintf("%d MB", max(1, g.Size>>20))})
			}
			a.post(func() {
				a.lang.mu.Lock()
				a.lang.runtimes, a.lang.runtimesRead = list, true
				a.lang.mu.Unlock()
			})
		})
	}
	return slices.Clone(a.lang.runtimes)
}

func (a *App) RemoveRuntime(r server.Runtime) {
	env := a.langEnv()
	a.background(func() {
		err := runtimes.Remove(env.Files, env.DataDir, r)
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Couldn't remove " + r.Title(), Body: fullStop(upperFirst(said.Of(err))), Line: core.NoticeLineFailed}})
				return
			}
			a.lang.mu.Lock()
			a.lang.runtimesAt = time.Time{}
			a.lang.runtimes = slices.DeleteFunc(a.lang.runtimes, func(d lang.Download) bool { return d.Runtime == r })
			var using []*langSession
			for _, s := range a.lang.sessions {
				if s.fitted[r] && (s.client != nil || s.state == "starting") {
					using = append(using, s)
				}
			}
			a.lang.mu.Unlock()
			for _, s := range using {
				a.startAgain(s)
			}
		})
	})
}

func (a *App) fitLang(ctx context.Context, s *langSession, adapter server.Adapter, root string) server.Adapter {
	env := a.langEnv()
	got := map[server.Runtime]bool{}
	for _, g := range runtimes.Installed(env.Files, env.DataDir) {
		got[g.Runtime] = true
	}
	fit := server.Fitted{Adapter: adapter}
	if f, ok := adapter.(server.Fitter); ok {
		fit = f.Fit(ctx, env, root)
	}
	a.post(func() {
		a.lang.mu.Lock()
		defer a.lang.mu.Unlock()
		s.fitted = got
		switch {
		case fit.Need != nil:
			s.cause = fit.Why
			a.langNeedLocked(s, fit.Need)
			a.raiseLocked(s, langProblem{source: problemHealth, verb: "import", stops: true})
		case fit.Why != "":
			s.release = fit.Release
			if fit.Release != nil {
				if b, ok := a.lang.binaries[s.group]; ok {
					b.pinned = fit.Release.Version
				}
			}
			s.setProblemLocked(langProblem{source: problemRelease, said: fit.Why})
		}
	})
	return fit.Adapter
}

func (a *App) langRuntimesSoon() (list []lang.Download, known bool) {
	list = a.LangRuntimes()
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	return list, a.lang.runtimesRead
}

func (a *App) removeRuntimeRow(row *core.ApprovalItem, args runArgs) error {
	list, known := a.langRuntimesSoon()
	var have []string
	for _, g := range list {
		if strings.EqualFold(g.Title, strings.TrimSpace(args.Runtime)) {
			row.Params[core.RunParamOp], row.Params[core.RunParamRuntime] = args.Op, g.Title
			row.Params[core.RunParamCommand] = "remove " + g.Title + " (got for " + g.For + "; a project that needs it offers it again)"
			row.Params[core.HandParamWhere] = "bento's data folder, for every project that uses it"
			row.Title, row.Verb = "Remove "+g.Title, "Remove"
			return nil
		}
		have = append(have, g.Title)
	}
	switch {
	case !known:
		return errors.New("bento is still reading what it downloaded; call run_on_mac again in a moment")
	case len(have) == 0:
		return errors.New("bento downloaded no Java or .NET SDK here")
	}
	return fmt.Errorf("runtime is one bento downloaded: %s", strings.Join(have, ", "))
}

func (a *App) removeRuntimeNamed(title string) bool {
	for _, g := range a.LangRuntimes() {
		if g.Title == title {
			a.RemoveRuntime(g.Runtime)
			return true
		}
	}
	return false
}

func (a *App) installNeeds(n *server.Needs) {
	words := strings.Fields(n.Command)
	if len(words) == 0 {
		return
	}
	a.background(func() {
		out, err := a.Programs.Command(context.Background(), words[0], words[1:]...).CombinedOutput()
		if err == nil {
			return
		}
		text := strings.TrimSpace(string(out))
		a.post(func() {
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Could not " + lowerFirst(n.Button), Body: fullStop(cmpOr(text, said.Of(err))), Line: core.NoticeLineFailed}})
		})
	})
}
