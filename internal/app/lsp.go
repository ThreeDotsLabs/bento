package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const LSPIdle = 10 * time.Minute

type langBinary struct {
	bin          server.Binary
	found        bool
	err          string
	locating     bool
	again        bool
	needs        *server.Needs
	note         string
	pinned       string
	failed       string
	accepted     bool
	installing   bool
	progress     string
	installSince time.Time
}

type langDoc struct {
	holders      int
	version      int
	text         string
	lines        []string
	wt           core.ID
	path         string
	sent         chan struct{}
	setup        *server.Setup
	setupAt      time.Time
	setupReading bool
}

type langSession struct {
	run           int
	diags         map[string]*fileDiags
	diagCounts    map[core.ID]lang.DiagnosticCount
	diagsTold     bool
	root          string
	space         core.ID
	remEnv        core.ID
	noProgram     bool
	oldServer     bool
	again         time.Time
	group         string
	adapter       server.Adapter
	client        *lsp.Client
	cancel        context.CancelFunc
	caps          lsp.ServerCapabilities
	state         string
	detail        string
	output, older string
	since         time.Time
	folders       map[core.ID]string
	docs          map[string]*langDoc
	lastUse       time.Time
	pending       []func()
	ready         bool
	watch         []string
	sent          chan struct{}
	log           *langLog
	problems      []langProblem
	dismissed     map[string]string
	cause         string
	ballooned     string
	importFailed  bool
	imported      bool
	need          *server.Runtime
	release       *server.Release
	fitted        map[server.Runtime]bool
}

type navResult struct {
	locs    []lang.Location
	done    bool
	err     string
	loading []string
}

type semEntry struct {
	version  uint64
	spans    [][]highlight.Span
	inflight bool
	ok       bool
	failed   time.Time
}

const semAgain = 2 * time.Second

type arrowEntry struct {
	version  uint64
	arrows   map[int]lang.Arrow
	inflight bool
	ok       bool
}

type ladderEntry struct {
	version  uint64
	line     int
	col      int
	ladder   lang.Ladder
	inflight bool
	ok       bool
}

type langServers struct {
	mu          sync.Mutex
	binaries    map[string]*langBinary
	remKept     map[string]bool
	sessions    map[string]*langSession
	setups      map[projectKey]*projectRun
	results     map[int]*navResult
	last        int
	sem         map[string]*semEntry
	arrows      map[string]*arrowEntry
	ladders     map[string]*ladderEntry
	symbols     map[int]*navResult
	hovers      map[int]*hoverResult
	formats     map[int]*formatResult
	classes     map[string]*classFile
	classesReal struct {
		mu      sync.Mutex
		of, dir string
	}
	cancels      map[int]context.CancelCauseFunc
	took         map[string][]time.Duration
	logsAt       time.Time
	gets         map[server.Runtime]*langGet
	runtimes     []lang.Download
	runtimesAt   time.Time
	runtimesRead bool
}

func (a *App) langEnv() server.Env {
	home, _ := a.Files.UserHomeDir()
	return server.Env{Files: a.Files, PATH: a.Files.Getenv("PATH"), DataDir: a.LSPDir, Home: home}
}

func sessionKey(space core.ID, group string) string { return string(space) + "\x00" + group }

func (a *App) LangStatus(wt core.ID, path string) lang.Status {
	l := lang.ForPath(path)
	st := lang.Status{Language: l.Name, State: "none"}
	if l.Server == nil {
		return st
	}
	if cs, ok := a.classLangStatus(st, path); ok {
		return cs
	}
	head := lang.Head(l)
	st.Server, st.Title, st.Group = l.Server.Name(), lang.TitleOf(l.Server), lang.GroupName(l)
	if _, w, ok := a.worktreeOf(wt); ok && w.RemEnv != "" {
		return a.remEnvLangStatus(st, w, path, l)
	}
	st.Pinned = lang.PinnedOf(l.Server)
	st.Install = lang.InstallNoteOf(l.Server)
	if a.langOff(l) {
		st.State = "off"
		return st
	}
	st.Declined = slices.Contains(a.State.ServersDeclined, head.ID)
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	b := a.langBinaryLocked(head)
	st.Pinned = cmp.Or(b.pinned, st.Pinned)
	sp, w, ok := a.worktreeOf(wt)
	if b.found {
		st.Newer, st.Failed = b.bin.Newer, b.failed
	}
	switch {
	case b.installing:
		st.State, st.Detail = "installing", b.progress
		st.Since, st.Typical = b.installSince, a.usual().Typical(perf.ThisMac, langUsualInstall(head.ID))
		st.Forecast = a.usual().Forecast(perf.ThisMac, langUsualInstall(head.ID), a.now())
		return st
	case b.locating:
		st.State, st.Again = "locating", b.again
		return st
	case b.needs != nil:
		st.State, st.Needs = "needs", b.needs
		return st
	case !b.found:
		st.State, st.Detail, st.Failed = "missing", b.err, b.failed
		if b.note != "" {
			st.Install = b.note
		}
		return st
	case b.bin.Outdated && !b.accepted:
		st.State, st.Detail, st.Version = "outdated", b.bin.Reason, b.bin.Version
		return st
	}
	st.Version, st.Where, st.Managed = b.bin.Version, a.binaryWhere(b.bin), b.bin.Managed
	if !ok {
		st.State = "stopped"
		return st
	}
	s, have := a.lang.sessions[sessionKey(sp.ID, head.ID)]
	if !have {
		st.State = "stopped"
		return st
	}
	st.State, st.Detail, st.Folders = s.state, s.detail, len(s.folders)
	st.Output = s.output
	st.Can = canOf(s)
	a.langStatusProblemLocked(&st, s)
	if st.Problem != "" || st.State == "failed" {
		st.Fix = a.langFixLocked(s)
	}
	a.langSetupLocked(&st, s, w, path)
	st.Code = s.diagCountLocked(wt)
	st.Since, st.Typical, st.Forecast = a.langWaitLocked(s)
	return st
}

func langUsualInstall(group string) string { return "lsp/install/" + group }
func langUsualStart(group string) string   { return "lsp/start/" + group }
func langUsualLoad(group string) string    { return "lsp/load/" + group }

func langPlace(s *langSession) string {
	if s.remEnv != "" {
		return string(s.remEnv)
	}
	return perf.ThisMac
}

func (a *App) langWaitLocked(s *langSession) (since time.Time, typical, forecast time.Duration) {
	op := ""
	switch s.state {
	case "starting":
		op = langUsualStart(s.group)
	case "loading":
		op = langUsualLoad(s.group)
	default:
		return time.Time{}, 0, 0
	}
	return s.since, a.usual().Typical(langPlace(s), op), a.usual().Forecast(langPlace(s), op, a.now())
}

func (a *App) langReadyLocked(s *langSession, was string) {
	if !s.since.IsZero() {
		op := langUsualStart(s.group)
		if was == "loading" {
			op = langUsualLoad(s.group)
		}
		a.usual().Add(langPlace(s), op, a.now().Sub(s.since), a.now())
	}
	s.state, s.since = "ready", time.Time{}
}

func (a *App) NavHint(wt core.ID, path string) string {
	l := lang.ForPath(path)
	h, ok := l.Server.(server.Hinter)
	if !ok {
		return ""
	}
	sp, w, ok := a.worktreeOf(wt)
	if !ok || w.Path == "" {
		return ""
	}
	return h.NothingFoundHint(a.Files, expandHome(a.Files, w.Path), sp.Name+"/"+w.DisplayName())
}

func (a *App) serverState(l lang.Language) lang.Status {
	st := lang.Status{Install: lang.InstallNoteOf(l.Server)}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	b := a.langBinaryLocked(lang.Head(l))
	st.Needs = b.needs
	if b.note != "" {
		st.Install = b.note
	}
	return st
}

func (a *App) binaryWhere(bin server.Binary) string {
	path := bin.Path
	switch {
	case bin.Where != "":
		return bin.Where
	case bin.Managed:
		path = a.managedFolder(bin.Path)
		if path == "" {
			return "in bento's data folder"
		}
	}
	if home, err := a.Files.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			return "~/" + rest
		}
	}
	return path
}

func (a *App) managedFolder(path string) string {
	root := filepath.Join(a.LSPDir, "lsp")
	rel, err := filepath.Rel(root, path)
	if a.LSPDir == "" || err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	return filepath.Join(root, first)
}

func (a *App) langOff(l lang.Language) bool {
	if l.Server == nil {
		return true
	}
	return !lang.ServerOn(a.State.Settings.Editor.Servers, l)
}

func groupOf(langID string) (lang.Language, bool) {
	l, ok := lang.ByID(langID)
	if !ok || l.Server == nil {
		return lang.Language{}, false
	}
	return lang.Head(l), true
}

func (a *App) langBinaryLocked(head lang.Language) *langBinary {
	if a.lang.binaries == nil {
		a.lang.binaries = map[string]*langBinary{}
	}
	b, ok := a.lang.binaries[head.ID]
	if ok {
		return b
	}
	b = &langBinary{}
	a.lang.binaries[head.ID] = b
	a.locateLocked(head, b)
	return b
}

func (a *App) locateLocked(head lang.Language, b *langBinary) {
	b.locating = true
	adapter := head.Server
	env := a.langEnv()
	a.background(func() {
		bin, err := adapter.Locate(context.Background(), env)
		a.post(func() {
			a.lang.mu.Lock()
			b.locating, b.again = false, false
			b.found, b.needs, b.note, b.pinned, b.err = false, nil, "", "", ""
			var needs *server.Needs
			var missing *server.Missing
			switch {
			case err == nil:
				b.bin, b.found = bin, true
			case errors.As(err, &needs):
				b.needs = needs
			case errors.As(err, &missing):
				b.note, b.pinned = missing.Note, missing.Version
			case !errors.Is(err, server.ErrNotFound):
				b.err = err.Error()
			}
			a.lang.mu.Unlock()
			if err == nil {
				a.startWaitingSessions(head.ID)
			}
		})
	})
}

func (a *App) CheckServer(langID string) {
	head, ok := groupOf(langID)
	if !ok || a.langOff(head) {
		return
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	b := a.langBinaryLocked(head)
	if b.locating || b.installing {
		b.again = b.again || b.locating
		return
	}
	b.again, b.failed = true, ""
	a.locateLocked(head, b)
}

func (a *App) InstallServer(langID string) {
	defer a.acting(analytics.You)()
	a.installServer(langID)
}

func (a *App) installServer(langID string) {
	head, ok := groupOf(langID)
	if !ok || a.langOff(head) {
		return
	}
	a.lang.mu.Lock()
	b := a.langBinaryLocked(head)
	if n := b.needs; n != nil {
		a.lang.mu.Unlock()
		if n.Button != "" {
			a.installNeeds(n)
		}
		return
	}
	if b.installing {
		a.lang.mu.Unlock()
		return
	}
	b.installing, b.progress, b.failed, b.installSince = true, "starting…", "", a.now()
	update := b.found && b.bin.Managed
	pinned := cmp.Or(b.pinned, lang.PinnedOf(head.Server))
	var running []*langSession
	for _, s := range a.lang.sessions {
		if s.group == head.ID && (s.client != nil || s.state == "starting" || s.state == "failed") {
			running = append(running, s)
		}
	}
	a.lang.mu.Unlock()
	for _, s := range running {
		a.stopLangSession(s, "stopped")
	}
	if slices.Contains(a.State.ServersDeclined, head.ID) {
		a.apply(a.now(), core.SetServerDeclined{Group: head.ID})
	}
	adapter := head.Server
	name := strings.TrimSpace(lang.TitleOf(adapter) + " " + pinned)
	now := a.now()
	actor := a.actorCtx()
	progress := func(line, output string) *core.NoticeProgress {
		return &core.NoticeProgress{Line: line, Output: output, Running: true, Started: now}
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Installing " + name, Info: true, Kind: "lsp-install", Progress: progress("starting…", "")}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	env := a.langEnv()
	var out strings.Builder
	a.background(func() {
		bin, err := adapter.Install(context.Background(), env, func(line string) {
			a.post(func() {
				out.WriteString(line)
				out.WriteString("\n")
				a.lang.mu.Lock()
				b.progress = line
				a.lang.mu.Unlock()
				a.updateNotice(noticeID, func(n *core.Notice) {
					n.Progress = progress(line, out.String())
				})
			})
		})
		a.post(func() {
			a.lang.mu.Lock()
			b.installing = false
			var needs *server.Needs
			switch {
			case errors.As(err, &needs):
				b.needs = needs
			case err != nil:
				b.failed = installFailure(name, err)
			default:
				b.bin, b.found, b.err, b.needs = bin, true, "", nil
			}
			a.lang.mu.Unlock()
			if err == nil {
				a.usual().Add(perf.ThisMac, langUsualInstall(head.ID), a.now().Sub(now), a.now())
			}
			a.countInstall(actor, now, update, err)
			a.updateNotice(noticeID, func(n *core.Notice) {
				if err != nil {
					n.Title = "Could not install " + adapter.Name()
					n.Body = errSentence(err)
					n.Info = false
					n.Progress = &core.NoticeProgress{Output: out.String(), Opened: true}
					return
				}
				n.Title = adapter.Name() + " " + bin.Version + " installed"
				n.Body = "Navigation is on for " + lang.GroupName(head) + " files."
				n.Progress = nil
				n.Until = a.now().Add(6 * time.Second)
			})
			for _, s := range running {
				a.reopen(s)
			}
			a.startWaitingSessions(head.ID)
		})
	})
}

func (a *App) countInstall(ctx context.Context, began time.Time, update bool, err error) {
	var needs *server.Needs
	var de *server.DownloadError
	switch {
	case errors.As(err, &needs):
	case errors.Is(err, server.ErrHashMismatch):
		a.Analytics.Error(ctx, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Editor.LanguageServers.InstallFailed.NotTheFilePinned++ }))
	case errors.As(err, &de):
		a.Analytics.Error(ctx, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Editor.LanguageServers.InstallFailed.DownloadFailed++ }))
	case err != nil:
		a.Analytics.Error(ctx, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Editor.LanguageServers.InstallFailed.Other++ }))
	case update:
		a.Analytics.Count(ctx, func(u *reportpb.Usage) { u.Editor.LanguageServers.Updated++ })
		a.Analytics.Took(a.now().Sub(began), func(t *reportpb.Timings) *reportpb.Spread { return t.LanguageServerInstall })
	default:
		a.Analytics.Count(ctx, func(u *reportpb.Usage) { u.Editor.LanguageServers.Installed++ })
		a.Analytics.Took(a.now().Sub(began), func(t *reportpb.Timings) *reportpb.Spread { return t.LanguageServerInstall })
	}
}

func installFailure(name string, err error) string {
	var de *server.DownloadError
	if errors.As(err, &de) {
		return "Couldn't download " + name + ": " + errLine(de.Err)
	}
	var failed *langkit.InstallFailed
	if errors.As(err, &failed) {
		return "Couldn't install " + name + ". " + failed.Error()
	}
	return "Couldn't install " + name + ": " + errLine(err)
}

func (a *App) updateNotice(id core.ID, f func(*core.Notice)) {
	for _, n := range a.State.Notices {
		if n.ID == id {
			f(&n)
			a.apply(a.now(), core.UpdateNotice{Notice: n})
			return
		}
	}
}

func (a *App) DeclineServer(langID string) {
	defer a.acting(analytics.You)()
	head, ok := groupOf(langID)
	if !ok {
		return
	}
	a.apply(a.now(), core.SetServerDeclined{Group: head.ID, Declined: true})
	a.count(func(u *reportpb.Usage) { u.Editor.LanguageServers.NotNow++ })
}

func (a *App) UseOutdated(langID string) {
	defer a.acting(analytics.You)()
	head, ok := groupOf(langID)
	if !ok {
		return
	}
	a.lang.mu.Lock()
	if b, ok := a.lang.binaries[head.ID]; ok {
		b.accepted = true
	}
	if a.lang.remKept == nil {
		a.lang.remKept = map[string]bool{}
	}
	a.lang.remKept[head.ID] = true
	a.lang.mu.Unlock()
	a.count(func(u *reportpb.Usage) { u.Editor.LanguageServers.KeptOlder++ })
	a.startWaitingSessions(head.ID)
}

func (a *App) startWaitingSessions(group string) {
	a.lang.mu.Lock()
	var todo []*langSession
	for _, s := range a.lang.sessions {
		if s.group == group && s.client == nil && s.state != "failed" && s.state != "starting" && len(s.docs) > 0 {
			todo = append(todo, s)
		}
	}
	a.lang.mu.Unlock()
	for _, s := range todo {
		a.startSession(s)
	}
}

func (a *App) usableBinaryLocked(head lang.Language) (server.Binary, bool) {
	b := a.langBinaryLocked(head)
	if !b.found || b.installing || (b.bin.Outdated && !b.accepted) {
		return server.Binary{}, false
	}
	return b.bin, true
}

func (a *App) sessionLocked(sp core.Space, l lang.Language, remEnv core.ID) *langSession {
	if a.lang.sessions == nil {
		a.lang.sessions = map[string]*langSession{}
	}
	head := lang.Head(l)
	key := langKey(sp.ID, head.ID, remEnv)
	s, ok := a.lang.sessions[key]
	if !ok {
		s = &langSession{space: sp.ID, remEnv: remEnv, group: head.ID, adapter: head.Server, state: "stopped", folders: map[core.ID]string{}, docs: map[string]*langDoc{}, lastUse: a.now()}
		a.lang.sessions[key] = s
	}
	return s
}

func (a *App) startSession(s *langSession) {
	a.lang.mu.Lock()
	if s.client != nil {
		a.lang.mu.Unlock()
		return
	}
	sp, found := a.State.Space(s.space)
	if !found {
		a.lang.mu.Unlock()
		return
	}
	var root string
	adapter := s.adapter
	var open func(ctx context.Context, h lsp.Handlers) (*lsp.Client, error)
	if s.remEnv != "" {
		var ok bool
		if root, open, ok = a.remEnvLangOpen(s, sp); !ok {
			a.lang.mu.Unlock()
			return
		}
	} else {
		l, _ := lang.ByID(s.group)
		bin, ok := a.usableBinaryLocked(l)
		if !ok {
			a.lang.mu.Unlock()
			return
		}
		root = expandHome(a.Files, sp.Path)
		open = func(ctx context.Context, h lsp.Handlers) (*lsp.Client, error) {
			adapter = a.fitLang(ctx, s, adapter, root)
			return lsp.Start(ctx, adapter.Command(bin, root), h)
		}
	}
	var folders []lsp.WorkspaceFolder
	for id, dir := range s.folders {
		name := string(id)
		if _, wt, ok := a.worktreeOf(id); ok {
			name = wt.DisplayName()
		}
		folders = append(folders, lsp.WorkspaceFolder{URI: lsp.URI(dir), Name: name})
	}
	sort.Slice(folders, func(i, j int) bool { return folders[i].URI < folders[j].URI })
	s.state, s.detail, s.ready, s.noProgram, s.oldServer, s.since = "starting", "", false, false, false, a.now()
	s.output, s.older = "", ""
	s.run++
	s.root = root
	s.diags, s.diagCounts = nil, nil
	s.problems, s.dismissed, s.cause, s.ballooned, s.importFailed, s.imported = nil, nil, "", "", false, false
	s.need, s.release, s.fitted = nil, nil, nil
	if s.log == nil {
		remEnvName := ""
		if s.remEnv != "" {
			if h, ok := a.State.RemEnv(s.remEnv); ok {
				remEnvName = h.Name
			}
		}
		s.log = newLangLog(a.Files, langLogPath(a.LSPLogDir, sp.Name, s.adapter.Name(), remEnvName))
	}
	log := s.log
	log.add(langEntry{At: a.now(), Kind: "start", Text: "bento starts " + s.adapter.Name() + " for " + root})
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	a.lang.mu.Unlock()
	handlers := a.langSaidHandlers(s, log)
	handlers = lsp.Handlers{
		ShowMessage: handlers.ShowMessage, LogMessage: handlers.LogMessage, Notify: handlers.Notify,
		Ask: handlers.Ask, Stderr: handlers.Stderr, Diagnostics: handlers.Diagnostics,
		Progress: func(token, kind, title, message string, percentage *int) {
			if kind != "report" {
				log.add(langEntry{At: a.now(), Kind: "progress", Text: strings.TrimSpace(kind + " " + title + " " + message)})
			}
			a.post(func() {
				a.lang.mu.Lock()
				defer a.lang.mu.Unlock()
				switch kind {
				case "begin", "report":
					text := title
					if message != "" {
						text = title + " · " + message
					}
					if percentage != nil {
						text = fmt.Sprintf("%s · %d%%", text, *percentage)
					}
					if s.ready {
						if s.state != "loading" {
							s.since = a.now()
						}
						s.state = "loading"
					}
					s.detail = a.serverWordsLocked(s, text)
				case "end":
					s.detail = ""
					if s.ready && s.state == "loading" {
						a.langReadyLocked(s, "loading")
					} else if s.ready {
						s.state = "ready"
					}
				}
			})
		},
		RegisterWatchers: func(globs []string) {
			a.post(func() {
				a.lang.mu.Lock()
				s.watch = globs
				a.lang.mu.Unlock()
			})
		},
	}
	a.background(func() {
		client, err := open(ctx, handlers)
		if err == nil {
			var caps lsp.ServerCapabilities
			caps, err = client.Initialize(ctx, lsp.InitParams{RootURI: lsp.URI(root), Folders: folders, InitializationOptions: adapter.InitializationOptions(), Settings: adapter.Settings()})
			if err == nil {
				a.post(func() {
					a.lang.mu.Lock()
					s.client, s.caps, s.ready = client, caps, true
					if s.detail == "" {
						a.langReadyLocked(s, "starting")
					} else {
						a.langReadyLocked(s, "starting")
						s.state, s.since = "loading", a.now()
					}
					pending := s.pending
					s.pending = nil
					a.lang.mu.Unlock()
					for _, f := range pending {
						f()
					}
				})
				crash.Go("waiting for "+s.adapter.Name(), func() {
					<-client.Done()
					a.post(func() {
						a.lang.mu.Lock()
						again := false
						if s.client == client {
							s.client, s.ready = nil, false
							if s.state != "stopped" {
								s.state = "failed"
								if e := client.Err(); e != nil {
									s.detail = remEnvLangWord(s.remEnv, langEnd(e).Error())
								}
								if s.cause != "" {
									s.detail = s.cause
								}
								s.log.add(langEntry{At: a.now(), Kind: "stop", Level: "error", Text: cmp.Or(s.detail, s.adapter.Name()+" stopped")})
								a.langBalloonLocked(s, s.adapter.Name()+" stopped in "+a.spaceNameLocked(s), fullStop(upperFirst(cmp.Or(s.detail, "It stopped without saying why."))))
								again = a.remEnvLangAgainLocked(s)
							}
						}
						a.lang.mu.Unlock()
						if again {
							a.reopen(s)
						}
					})
				})
				return
			}
			_ = client.Shutdown(context.Background())
			var stopped *lsp.Stopped
			if e := client.Err(); e != nil && (errors.Is(e, remenv.ErrNoProgram) || errors.As(e, &stopped)) {
				err = langEnd(e)
			}
		}
		a.post(func() {
			a.lang.mu.Lock()
			s.state, s.detail, s.client = "failed", remEnvLangFailed(s.remEnv, err), nil
			s.output = langOutput(err)
			if _, rule, need := langCauseOf(s.output); rule.need != nil {
				a.langNeedLocked(s, need)
			}
			if c := cmp.Or(langCause(s.output), s.cause); c != "" {
				s.detail = c
			}
			if s.remEnv != "" {
				s.older = a.serverOlder(s.remEnv)
			}
			if errors.Is(err, errRemEnvLangOld) {
				s.state, s.detail, s.oldServer = "stopped", "", true
			}
			if errors.Is(err, remenv.ErrNoProgram) {
				s.state, s.detail, s.noProgram = "stopped", "", true
			}
			if s.output != "" && s.remEnv != "" {
				s.log.add(langEntry{At: a.now(), Kind: "stderr", Text: s.output})
			}
			s.log.add(langEntry{At: a.now(), Kind: "stop", Level: "error", Text: cmp.Or(s.detail, err.Error())})
			if s.state == "failed" {
				a.langBalloonLocked(s, s.adapter.Name()+" couldn't start in "+a.spaceNameLocked(s), fullStop(upperFirst(s.detail)))
			}
			a.lang.mu.Unlock()
		})
	})
}

func langOutput(err error) string {
	var failed *remenv.Failed
	if errors.As(err, &failed) {
		return failed.Output
	}
	var stopped *lsp.Stopped
	if errors.As(err, &stopped) {
		return stopped.Output
	}
	return ""
}

func (a *App) OpenDocument(wt core.ID, path, text string) {
	l := lang.ForPath(path)
	if a.langOff(l) {
		return
	}
	if a.inClassFiles(path) {
		a.openClassFile(path, text)
		return
	}
	sp, w, ok := a.worktreeOf(wt)
	if !ok {
		return
	}
	if w.RemEnv != "" && !a.remEnvRunsLang(w, l) {
		return
	}
	full, _ := a.filePath(wt, path)
	a.lang.mu.Lock()
	s := a.sessionLocked(sp, l, w.RemEnv)
	s.lastUse = a.now()
	if _, has := s.folders[wt]; !has && w.Path != "" {
		dir := serverPath(w, expandHome(a.Files, w.Path))
		s.folders[wt] = dir
		if s.client != nil {
			c := s.client
			name := w.DisplayName()
			a.sendLocked(s, nil, func() {
				_ = c.DidChangeWorkspaceFolders([]lsp.WorkspaceFolder{{URI: lsp.URI(dir), Name: name}}, nil)
			})
		}
	}
	uri := lsp.URI(serverPath(w, full))
	d, had := s.docs[uri]
	if !had {
		d = &langDoc{wt: wt, path: path}
		s.docs[uri] = d
		a.readSetupLocked(s, uri, d)
	}
	d.holders++
	if had && s.client != nil {
		if text != d.text {
			d.version++
			d.text, d.lines = text, strings.Split(text, "\n")
			a.changeLocked(s, d, uri)
		}
		a.lang.mu.Unlock()
		return
	}
	d.version++
	d.text, d.lines = text, strings.Split(text, "\n")
	langID := l.ID
	if s.client == nil || !s.ready {
		s.pending = append(s.pending, func() {
			a.lang.mu.Lock()
			defer a.lang.mu.Unlock()
			a.openLocked(s, d, uri, langID)
		})
		start := s.client == nil && s.state != "starting"
		a.lang.mu.Unlock()
		if start {
			a.startSession(s)
		}
		return
	}
	a.openLocked(s, d, uri, langID)
	a.lang.mu.Unlock()
}

func (a *App) openLocked(s *langSession, d *langDoc, uri, langID string) {
	c := s.client
	if c == nil || s.docs[uri] != d {
		return
	}
	version, text := d.version, d.text
	a.sendLocked(s, d, func() { _ = c.DidOpen(uri, langID, version, text) })
}

func (a *App) changeLocked(s *langSession, d *langDoc, uri string) {
	c := s.client
	if c == nil || !s.ready {
		return
	}
	version, text := d.version, d.text
	a.sendLocked(s, d, func() { _ = c.DidChange(uri, version, []lsp.ContentChange{{Text: text}}) })
}

func (a *App) sendLocked(s *langSession, d *langDoc, send func()) {
	prev, done := s.sent, make(chan struct{})
	s.sent = done
	if d != nil {
		d.sent = done
	}
	a.background(func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		send()
	})
}

func waitSent(sent <-chan struct{}) {
	if sent != nil {
		<-sent
	}
}

func (a *App) ChangeDocument(wt core.ID, path, text string) {
	if a.inClassFiles(path) {
		return
	}
	s, d, _, uri := a.docOf(wt, path)
	if s == nil || d == nil {
		return
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	d.version++
	d.text, d.lines = text, strings.Split(text, "\n")
	s.lastUse = a.now()
	a.changeLocked(s, d, uri)
}

func (a *App) SavedDocument(wt core.ID, path string) {
	if a.inClassFiles(path) {
		return
	}
	s, d, c, uri := a.docOf(wt, path)
	if d == nil || c == nil {
		return
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	a.sendLocked(s, nil, func() { _ = c.DidSave(uri, nil) })
}

func (a *App) CloseDocument(wt core.ID, path string) {
	if a.inClassFiles(path) {
		a.closeClassFile(path)
		return
	}
	s, d, c, uri := a.docOf(wt, path)
	if s == nil || d == nil {
		return
	}
	a.lang.mu.Lock()
	d.holders--
	s.lastUse = a.now()
	if d.holders > 0 {
		a.lang.mu.Unlock()
		return
	}
	delete(s.docs, uri)
	if c != nil {
		a.sendLocked(s, nil, func() { _ = c.DidClose(uri) })
	}
	a.lang.mu.Unlock()
}

func (a *App) docOf(wt core.ID, path string) (*langSession, *langDoc, *lsp.Client, string) {
	l := lang.ForPath(path)
	if l.Server == nil {
		return nil, nil, nil, ""
	}
	if a.inClassFiles(path) {
		return a.classDocOf(path)
	}
	sp, w, ok := a.worktreeOf(wt)
	if !ok {
		return nil, nil, nil, ""
	}
	full, _ := a.filePath(wt, path)
	uri := lsp.URI(serverPath(w, full))
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s, ok := a.lang.sessions[langKey(sp.ID, lang.ServerGroup(l), w.RemEnv)]
	if !ok {
		return nil, nil, nil, uri
	}
	return s, s.docs[uri], s.client, uri
}

func (a *App) clientFor(wt core.ID, path string) (*lsp.Client, *langDoc, string, bool) {
	s, d, c, uri := a.docOf(wt, path)
	if s == nil || d == nil || c == nil {
		return nil, nil, "", false
	}
	return c, d, uri, true
}

func (d *langDoc) position(line, col int) lsp.Position {
	text := ""
	if line < len(d.lines) {
		text = d.lines[line]
	}
	return lsp.Position{Line: line, Character: lsp.ToUTF16(text, col)}
}

func (a *App) Navigate(kind lang.Kind, wt core.ID, path string, line, col int) int {
	a.lang.mu.Lock()
	a.lang.last++
	id := a.lang.last
	if a.lang.results == nil {
		a.lang.results = map[int]*navResult{}
	}
	r := &navResult{}
	a.lang.results[id] = r
	a.lang.mu.Unlock()
	s, d, c, uri := a.docOf(wt, path)
	if s == nil || d == nil || c == nil {
		a.lang.mu.Lock()
		r.done, r.err = true, "the language server is not running"
		a.lang.mu.Unlock()
		return id
	}
	pos, sent := d.position(line, col), d.sent
	member := ""
	if kind != lang.References {
		member = d.wordAt(line, col)
	}
	asked := time.Now()
	ctx, done := a.askContext(id, s, navWithin)
	a.background(func() {
		defer done()
		waitSent(sent)
		var locs []lsp.Location
		var err error
		switch kind {
		case lang.Definition:
			locs, err = c.Definition(ctx, uri, pos)
		case lang.TypeDefinition:
			locs, err = c.TypeDefinition(ctx, uri, pos)
		case lang.Implementation:
			locs, err = c.Implementation(ctx, uri, pos)
			if err == nil && len(locs) > 0 {
				if defs, derr := c.Definition(ctx, uri, pos); derr == nil {
					locs = withoutPlaces(locs, defs)
				}
			}
		case lang.References:
			locs, err = c.References(ctx, uri, pos, true)
		}
		if err == nil && s.remEnv == "" {
			var cerr error
			locs, cerr = classFilesOf(ctx, a.Files, a.classFilesDir(), c, locs, member)
			if cerr != nil && len(locs) == 0 {
				err = cerr
			}
		}
		out := outsideOnRemEnv(s, kind, locs, a.locationsOf(s, locs))
		if err == nil {
			a.noteTook(s, kind.String(), time.Since(asked))
		}
		a.post(func() {
			a.lang.mu.Lock()
			r.locs, r.done = out, true
			if err != nil {
				r.err = askFailed(ctx, err, lang.TitleOf(s.adapter), navWithin)
			}
			a.lang.mu.Unlock()
		})
	})
	return id
}

const navWithin = 20 * time.Second

func navFailed(err error, server string) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("%s didn't answer within %d s", server, int(navWithin/time.Second))
	}
	return err.Error()
}

func (a *App) NavResult(id int) (locs []lang.Location, done bool, errMsg string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	r, ok := a.lang.results[id]
	if !ok {
		return nil, true, "no such request"
	}
	if r.done {
		delete(a.lang.results, id)
	}
	return r.locs, r.done, r.err
}

func (a *App) locations(locs []lsp.Location) []lang.Location {
	out, _ := a.locationsFrom(locs)
	return out
}

func (a *App) locationsFrom(locs []lsp.Location) ([]lang.Location, []int) {
	type root struct {
		id   core.ID
		path string
	}
	var roots []root
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			p := filepath.Clean(expandHome(a.Files, wt.Path))
			if real, err := a.Files.EvalSymlinks(p); err == nil {
				p = real
			}
			roots = append(roots, root{wt.ID, p})
		}
	}
	sort.Slice(roots, func(i, j int) bool { return len(roots[i].path) > len(roots[j].path) })
	files := map[string][]string{}
	lineOf := func(full string, line int) string {
		lines, ok := files[full]
		if !ok {
			a.lang.mu.Lock()
			for _, s := range a.lang.sessions {
				if d, ok := s.docs[lsp.URI(full)]; ok {
					lines = d.lines
				}
			}
			a.lang.mu.Unlock()
			if lines == nil {
				if b, err := a.Files.ReadFile(full); err == nil {
					lines = strings.Split(string(b), "\n")
				}
			}
			files[full] = lines
		}
		if line >= 0 && line < len(lines) {
			return lines[line]
		}
		return ""
	}
	dirs := map[string]bool{}
	isDir := func(full string) bool {
		if _, _, onRemEnv, _ := remenv.RemEnvPathOf(full); onRemEnv {
			return false
		}
		dir, ok := dirs[full]
		if !ok {
			info, err := a.Files.Stat(full)
			dir = err == nil && info.IsDir()
			dirs[full] = dir
		}
		return dir
	}
	var out []lang.Location
	var from []int
	for i, l := range locs {
		full := lsp.Path(l.URI)
		if full == "" || isDir(full) {
			continue
		}
		if real, err := a.Files.EvalSymlinks(full); err == nil {
			full = real
		}
		loc := lang.Location{Path: full, Line: l.Range.Start.Line + 1, EndLine: l.Range.End.Line + 1}
		for _, r := range roots {
			if strings.HasPrefix(full, r.path+string(filepath.Separator)) {
				loc.WorktreeID, loc.Path = string(r.id), filepath.ToSlash(strings.TrimPrefix(full, r.path+string(filepath.Separator)))
				break
			}
		}
		text := lineOf(full, l.Range.Start.Line)
		loc.Col = lsp.FromUTF16(text, l.Range.Start.Character)
		loc.EndCol = lsp.FromUTF16(lineOf(full, l.Range.End.Line), l.Range.End.Character)
		loc.Text = text
		out = append(out, loc)
		from = append(from, i)
	}
	return out, from
}

func (a *App) Symbols(query string) int {
	a.lang.mu.Lock()
	a.lang.last++
	id := a.lang.last
	if a.lang.symbols == nil {
		a.lang.symbols = map[int]*navResult{}
	}
	r := &navResult{}
	a.lang.symbols[id] = r
	var clients []*lsp.Client
	var of []*langSession
	for _, s := range a.lang.sessions {
		if s.space != a.State.ActiveSpaceID {
			continue
		}
		if s.client != nil && s.ready {
			clients = append(clients, s.client)
			of = append(of, s)
		}
		if symbolsLoading(s) {
			r.loading = append(r.loading, a.langWhoLocked(s))
		}
	}
	slices.Sort(r.loading)
	a.lang.mu.Unlock()
	if len(clients) == 0 || strings.TrimSpace(query) == "" {
		a.lang.mu.Lock()
		r.done = true
		a.lang.mu.Unlock()
		return id
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var all []lang.Location
		failed := ""
		for ci, c := range clients {
			syms, err := c.WorkspaceSymbol(ctx, query)
			if err != nil {
				failed = of[ci].adapter.Name() + " couldn't search its symbols: " + said.Of(err)
				continue
			}
			sess := of[ci]
			locs := make([]lsp.Location, len(syms))
			archived := 0
			for i, s := range syms {
				locs[i] = s.Location
				if sess.remEnv != "" || !strings.HasPrefix(s.Location.URI, "jdt:") && !strings.HasPrefix(s.Location.URI, "jar:") {
					continue
				}
				if archived++; archived > maxArchivedSymbols {
					locs[i].URI = ""
					continue
				}
				if got, err := classFiles(ctx, a.Files, a.classFilesDir(), c, locs[i:i+1]); err == nil && len(got) == 1 {
					locs[i] = got[0]
				} else {
					locs[i].URI = ""
				}
			}
			out, from := a.locationsOfFrom(sess, locs)
			for i, k := range from {
				s := syms[k]
				out[i].Name, out[i].Detail = remEnvLangWord(sess.remEnv, s.Name), symbolKind(s.Kind)
				if s.ContainerName != "" {
					out[i].Detail += " · " + remEnvLangWord(sess.remEnv, s.ContainerName)
				}
			}
			all = append(all, out...)
		}
		a.post(func() {
			a.lang.mu.Lock()
			r.locs, r.done, r.err = all, true, failed
			a.lang.mu.Unlock()
		})
	})
	return id
}

const maxArchivedSymbols = 30

func (a *App) SymbolResult(id int) ([]lang.Location, bool, string, []string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	r, ok := a.lang.symbols[id]
	if !ok {
		return nil, true, "", nil
	}
	if r.done {
		delete(a.lang.symbols, id)
	}
	return r.locs, r.done, r.err, r.loading
}

func symbolKind(k int) string {
	names := map[int]string{1: "file", 2: "module", 3: "namespace", 4: "package", 5: "class", 6: "method", 7: "property", 8: "field", 9: "constructor", 10: "enum", 11: "interface", 12: "function", 13: "variable", 14: "constant", 15: "string", 16: "number", 17: "boolean", 18: "array", 19: "object", 20: "key", 21: "null", 22: "enum member", 23: "struct", 24: "event", 25: "operator", 26: "type parameter"}
	if n, ok := names[k]; ok {
		return n
	}
	return "symbol"
}

func (a *App) SelectionLadder(wt core.ID, path string, version uint64, line, col int) (lang.Ladder, bool) {
	key := fileKey(wt, path)
	a.lang.mu.Lock()
	if a.lang.ladders == nil {
		a.lang.ladders = map[string]*ladderEntry{}
	}
	e, ok := a.lang.ladders[key]
	if ok && e.version == version && e.line == line && e.col == col {
		l, done := e.ladder, e.ok
		a.lang.mu.Unlock()
		return l, done
	}
	if ok && e.inflight {
		a.lang.mu.Unlock()
		return nil, false
	}
	e = &ladderEntry{version: version, line: line, col: col, inflight: true}
	a.lang.ladders[key] = e
	a.lang.mu.Unlock()
	c, d, uri, ready := a.clientFor(wt, path)
	if !ready {
		a.lang.mu.Lock()
		e.inflight = false
		a.lang.mu.Unlock()
		return nil, false
	}
	pos := d.position(line, col)
	lines, sent := d.lines, d.sent
	a.background(func() {
		waitSent(sent)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ranges, err := c.SelectionRange(ctx, uri, []lsp.Position{pos})
		var ladder lang.Ladder
		if err == nil && len(ranges) > 0 {
			for r := &ranges[0]; r != nil; r = r.Parent {
				sl, el := r.Range.Start.Line, r.Range.End.Line
				st, et := "", ""
				if sl < len(lines) {
					st = lines[sl]
				}
				if el < len(lines) {
					et = lines[el]
				}
				ladder = append(ladder, [4]int{sl, lsp.FromUTF16(st, r.Range.Start.Character), el, lsp.FromUTF16(et, r.Range.End.Character)})
			}
		}
		a.post(func() {
			a.lang.mu.Lock()
			e.inflight, e.ladder, e.ok = false, ladder, err == nil
			a.lang.mu.Unlock()
		})
	})
	return nil, false
}

func (a *App) SemanticSpans(wt core.ID, path string, version uint64) ([][]highlight.Span, bool) {
	key := fileKey(wt, path)
	a.lang.mu.Lock()
	if a.lang.sem == nil {
		a.lang.sem = map[string]*semEntry{}
	}
	e, ok := a.lang.sem[key]
	if ok && e.version == version && (e.ok || e.inflight || a.now().Sub(e.failed) < semAgain) {
		spans, done := e.spans, e.ok
		a.lang.mu.Unlock()
		return spans, done
	}
	if ok && e.inflight {
		a.lang.mu.Unlock()
		return nil, false
	}
	e = &semEntry{version: version, inflight: true}
	a.lang.sem[key] = e
	a.lang.mu.Unlock()
	c, d, uri, ready := a.clientFor(wt, path)
	if !ready || !a.serverHasSemantic(wt, path) {
		a.lang.mu.Lock()
		if a.lang.sem[key] == e {
			delete(a.lang.sem, key)
		}
		a.lang.mu.Unlock()
		return nil, false
	}
	lines, sent := d.lines, d.sent
	a.background(func() {
		waitSent(sent)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		toks, err := c.SemanticTokensFull(ctx, uri)
		var spans [][]highlight.Span
		if err == nil {
			spans = semanticSpans(lsp.DecodeTokens(toks.Data, c.Legend()), lines, variablesAreLocal(path))
		}
		a.post(func() {
			a.lang.mu.Lock()
			e.inflight, e.spans, e.ok = false, spans, err == nil
			if err != nil {
				e.failed = a.now()
			}
			a.lang.mu.Unlock()
		})
	})
	return nil, false
}

func (a *App) serverHasSemantic(wt core.ID, path string) bool {
	l := lang.ForPath(path)
	return l.Server != nil && l.Server.Capabilities().SemanticTokens
}

func semanticSpans(tokens []lsp.Token, lines []string, localVars bool) [][]highlight.Span {
	spans := make([][]highlight.Span, len(lines))
	for _, t := range tokens {
		if t.Line >= len(lines) {
			continue
		}
		text := lines[t.Line]
		start := lsp.FromUTF16(text, t.StartChar)
		end := lsp.FromUTF16(text, t.StartChar+t.Length)
		kind, ok := semanticKind(t, localVars)
		if !ok || end <= start {
			continue
		}
		spans[t.Line] = append(spans[t.Line], highlight.Span{Start: start, End: end, Kind: kind})
	}
	for _, line := range spans {
		slices.SortStableFunc(line, func(a, b highlight.Span) int { return a.Start - b.Start })
	}
	return spans
}

func variablesAreLocal(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".java", ".kt", ".kts":
		return true
	}
	return false
}

func semanticKind(t lsp.Token, localVars bool) (highlight.Kind, bool) {
	if slices.Contains(t.Modifiers, "deduced") {
		return highlight.Plain, false
	}
	switch t.Type {
	case "type", "struct", "interface", "class", "enum", "typeParameter", "record", "concept":
		return highlight.Type, true
	case "function", "method", "annotationMember":
		return highlight.Function, true
	case "keyword", "modifier":
		return highlight.Keyword, true
	case "string", "regexp":
		return highlight.String, true
	case "number":
		return highlight.Number, true
	case "comment":
		return highlight.Comment, true
	case "operator":
		return highlight.Operator, true
	case "macro":
		return highlight.Preproc, true
	case "decorator":
		return highlight.Attribute, true
	case "enumMember", "builtinConstant":
		return highlight.Constant, true
	case "variable":
		readonly := slices.Contains(t.Modifiers, "readonly")
		local := localVars || slices.Contains(t.Modifiers, "local") || slices.Contains(t.Modifiers, "functionScope")
		if readonly && !local {
			return highlight.Constant, true
		}
		return highlight.Name, true
	case "property":
		if slices.Contains(t.Modifiers, "readonly") && slices.Contains(t.Modifiers, "static") {
			return highlight.Constant, true
		}
		return highlight.Name, true
	case "parameter", "selfParameter", "clsParameter", "recordComponent":
		return highlight.Name, true
	case "namespace":
		return highlight.Namespace, true
	}
	return highlight.Plain, false
}

func (a *App) Arrows(wt core.ID, path string, version uint64) (map[int]lang.Arrow, bool) {
	key := fileKey(wt, path)
	a.lang.mu.Lock()
	if a.lang.arrows == nil {
		a.lang.arrows = map[string]*arrowEntry{}
	}
	e, ok := a.lang.arrows[key]
	if ok && e.version == version {
		arrows, done := e.arrows, e.ok
		a.lang.mu.Unlock()
		return arrows, done
	}
	if ok && e.inflight {
		a.lang.mu.Unlock()
		if e.ok {
			return e.arrows, true
		}
		return nil, false
	}
	prev := map[int]lang.Arrow{}
	if ok {
		prev = e.arrows
	}
	e = &arrowEntry{version: version, inflight: true, arrows: prev, ok: ok}
	a.lang.arrows[key] = e
	a.lang.mu.Unlock()
	c, d, uri, ready := a.clientFor(wt, path)
	if !ready || d.version == 0 {
		a.lang.mu.Lock()
		e.inflight = false
		a.lang.mu.Unlock()
		return prev, ok
	}
	var remEnv core.ID
	if _, w, found := a.worktreeOf(wt); found {
		remEnv = w.RemEnv
	}
	l := lang.ForPath(path)
	upwards := l.Server.Capabilities().ImplementationUpwards
	lines, sent := d.lines, d.sent
	a.background(func() {
		waitSent(sent)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		syms, err := c.DocumentSymbol(ctx, uri)
		arrows := map[int]lang.Arrow{}
		if err == nil {
			var walk func(items []lsp.DocumentSymbol)
			walk = func(items []lsp.DocumentSymbol) {
				for _, s := range items {
					line := s.SelectionRange.Start.Line
					text := ""
					if line < len(lines) {
						text = lines[line]
					}
					col := lsp.FromUTF16(text, s.SelectionRange.Start.Character)
					switch s.Kind {
					case 11:
						if locs, err := c.Implementation(ctx, uri, s.SelectionRange.Start); err == nil && len(locs) > 0 {
							arrows[line] = lang.Arrow{Down: true, Col: col, Name: remEnvLangWord(remEnv, s.Name)}
						}
					case 23, 5, 6, 12:
						if upwards {
							if locs, err := c.Implementation(ctx, uri, s.SelectionRange.Start); err == nil && len(locs) > 0 {
								arrows[line] = lang.Arrow{Up: true, Col: col, Name: remEnvLangWord(remEnv, s.Name)}
							}
						}
					}
					walk(s.Children)
				}
			}
			walk(syms)
		}
		a.post(func() {
			a.lang.mu.Lock()
			e.inflight, e.arrows, e.ok = false, arrows, err == nil
			a.lang.mu.Unlock()
		})
	})
	return prev, ok
}

func (a *App) RestartServer(wt core.ID, path string) {
	a.stopSession(wt, path, "stopped")
	l := lang.ForPath(path)
	sp, w, ok := a.worktreeOf(wt)
	if !ok || l.Server == nil || (w.RemEnv != "" && !a.remEnvRunsLang(w, l)) {
		return
	}
	a.lang.mu.Lock()
	s := a.sessionLocked(sp, l, w.RemEnv)
	a.lang.mu.Unlock()
	a.reopen(s)
}

func (a *App) reopen(s *langSession) {
	a.lang.mu.Lock()
	docs := s.docs
	s.docs, s.pending = map[string]*langDoc{}, nil
	a.lang.mu.Unlock()
	for uri, d := range docs {
		a.OpenDocument(d.wt, d.path, d.text)
		a.lang.mu.Lock()
		if again, ok := s.docs[uri]; ok {
			again.holders = d.holders
		}
		a.lang.mu.Unlock()
	}
}

func (a *App) StopServer(wt core.ID, path string) { a.stopSession(wt, path, "stopped") }

func (a *App) stopSession(wt core.ID, path, state string) {
	l := lang.ForPath(path)
	sp, w, ok := a.worktreeOf(wt)
	if !ok || l.Server == nil {
		return
	}
	a.lang.mu.Lock()
	s, ok := a.lang.sessions[langKey(sp.ID, lang.ServerGroup(l), w.RemEnv)]
	a.lang.mu.Unlock()
	if ok {
		a.stopLangSession(s, state)
	}
}

func (a *App) stopLangSession(s *langSession, state string) {
	a.lang.mu.Lock()
	c := s.client
	s.client, s.ready, s.state, s.detail = nil, false, state, ""
	s.run++
	s.diags, s.diagCounts = nil, nil
	if s.cancel != nil {
		cancel := s.cancel
		s.cancel = nil
		defer cancel()
	}
	a.lang.mu.Unlock()
	if c != nil {
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = c.Shutdown(ctx)
		})
	}
}

func (a *App) tickLang(now time.Time) {
	a.lang.mu.Lock()
	var idle []*langSession
	var grown []string
	logs := now.Sub(a.lang.logsAt) >= time.Second
	if logs {
		a.lang.logsAt = now
	}
	for _, s := range a.lang.sessions {
		if logs && s.log.grew() {
			grown = append(grown, s.log.path)
		}
		if s.client != nil && len(s.docs) == 0 && now.Sub(s.lastUse) > LSPIdle {
			idle = append(idle, s)
		}
	}
	a.lang.mu.Unlock()
	if len(grown) > 0 {
		a.recheckOpen(grown)
	}
	for _, s := range idle {
		a.stopLangSession(s, "stopped")
	}
}

func (a *App) langFilesChanged(space core.ID, changed map[core.ID][]string) {
	a.lang.mu.Lock()
	var sends []func()
	var again []*langSession
	for _, s := range a.lang.sessions {
		if s.space != space {
			continue
		}
		if f := cmp.Or(startFileOf(s, changed), s.mendedBy(changed)); f != "" && (s.client != nil || s.state == "starting" || s.state == "failed") {
			if s.log != nil {
				s.log.add(langEntry{At: a.now(), Kind: "stop", Text: f + " changed: " + s.adapter.Name() + " starts again with it"})
			}
			again = append(again, s)
			continue
		}
		if s.client == nil {
			continue
		}
		c := s.client
		var events []lsp.FileEvent
		for wt, paths := range changed {
			dir, ok := s.folders[wt]
			if !ok {
				continue
			}
			for _, p := range paths {
				if !langWatched(s, p) {
					continue
				}
				events = append(events, lsp.FileEvent{URI: lsp.URI(filepath.Join(dir, filepath.FromSlash(p))), Type: 2})
			}
		}
		if len(events) > 0 {
			sends = append(sends, func() { _ = c.DidChangeWatchedFiles(events) })
		}
	}
	a.lang.mu.Unlock()
	for _, f := range sends {
		a.background(f)
	}
	for _, s := range again {
		a.startAgain(s)
	}
}

func (s *langSession) mendedBy(changed map[core.ID][]string) string {
	if s.need == nil && s.state != "failed" && !slices.ContainsFunc(s.problems, func(p langProblem) bool { return p.source == problemHealth }) {
		return ""
	}
	for wt, paths := range changed {
		if s.folders[wt] == "" {
			continue
		}
		for _, p := range paths {
			if slices.ContainsFunc(langBuildFiles, func(g string) bool { return globMatchesBase(g, filepath.Base(p)) }) {
				return p
			}
		}
	}
	return ""
}

func startFileOf(s *langSession, changed map[core.ID][]string) string {
	st, ok := s.adapter.(server.Starter)
	if !ok {
		return ""
	}
	for wt, paths := range changed {
		if dir := s.folders[wt]; dir == "" || dir != s.root {
			continue
		}
		for _, f := range st.StartFiles() {
			if slices.Contains(paths, f) {
				return f
			}
		}
	}
	return ""
}

func langWatched(s *langSession, p string) bool {
	globs := s.watch
	if len(globs) == 0 {
		globs = s.adapter.WatchGlobs()
	}
	base := filepath.Base(p)
	for _, g := range globs {
		if globMatchesBase(g, base) {
			return true
		}
	}
	return false
}

func globMatchesBase(g, base string) bool {
	if i := strings.LastIndex(g, "/"); i >= 0 {
		g = g[i+1:]
	}
	if strings.Contains(g, "{") {
		open, close := strings.Index(g, "{"), strings.Index(g, "}")
		if open >= 0 && close > open {
			for _, alt := range strings.Split(g[open+1:close], ",") {
				if globMatchesBase(g[:open]+alt+g[close+1:], base) {
					return true
				}
			}
			return false
		}
	}
	ok, _ := filepath.Match(g, base)
	return ok
}

func (a *App) stopLang() {
	a.lang.mu.Lock()
	var clients []*lsp.Client
	for _, s := range a.lang.sessions {
		if s.client != nil {
			clients = append(clients, s.client)
			s.client, s.ready, s.state = nil, false, "stopped"
		}
	}
	a.lang.mu.Unlock()
	for _, c := range clients {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = c.Shutdown(ctx)
		cancel()
	}
}
