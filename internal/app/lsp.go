package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const LSPIdle = 10 * time.Minute

type langBinary struct {
	bin        server.Binary
	found      bool
	err        string
	locating   bool
	accepted   bool
	installing bool
	progress   string
	declined   bool
}

type langDoc struct {
	holders int
	version int
	text    string
	lines   []string
	wt      core.ID
	path    string
}

type langSession struct {
	space   core.ID
	langID  string
	adapter server.Adapter
	client  *lsp.Client
	cancel  context.CancelFunc
	caps    lsp.ServerCapabilities
	state   string
	detail  string
	folders map[core.ID]string
	docs    map[string]*langDoc
	lastUse time.Time
	pending []func()
	ready   bool
	watch   []string
}

type navResult struct {
	locs []lang.Location
	done bool
	err  string
}

type semEntry struct {
	version  uint64
	spans    [][]highlight.Span
	inflight bool
	ok       bool
}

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
	mu       sync.Mutex
	binaries map[string]*langBinary
	sessions map[string]*langSession
	results  map[int]*navResult
	last     int
	sem      map[string]*semEntry
	arrows   map[string]*arrowEntry
	ladders  map[string]*ladderEntry
	symbols  map[int]*navResult
}

func (a *App) langEnv() server.Env {
	home, _ := a.Files.UserHomeDir()
	return server.Env{Files: a.Files, PATH: a.Files.Getenv("PATH"), DataDir: a.LSPDir, Home: home}
}

func sessionKey(space core.ID, langID string) string { return string(space) + "\x00" + langID }

func (a *App) LangStatus(wt core.ID, path string) lang.Status {
	l := lang.ForPath(path)
	st := lang.Status{Language: l.Name, State: "none"}
	if l.Server == nil {
		return st
	}
	st.Server = l.Server.Name()
	st.Pinned = pinnedVersion(l)
	st.Install = installNote(l)
	if a.langOff(l) {
		st.State = "off"
		return st
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	b := a.langBinaryLocked(l)
	sp, _, ok := a.worktreeOf(wt)
	switch {
	case b.installing:
		st.State, st.Detail = "installing", b.progress
		return st
	case b.locating:
		st.State = "locating"
		return st
	case !b.found:
		st.State, st.Detail = "missing", b.err
		if b.declined {
			st.Detail = "declined"
		}
		return st
	case b.bin.Outdated && !b.accepted:
		st.State, st.Detail, st.Version = "outdated", b.bin.Reason, b.bin.Version
		return st
	}
	st.Version = b.bin.Version
	if !ok {
		st.State = "stopped"
		return st
	}
	s, have := a.lang.sessions[sessionKey(sp.ID, l.ID)]
	if !have {
		st.State = "stopped"
		return st
	}
	st.State, st.Detail, st.Folders = s.state, s.detail, len(s.folders)
	return st
}

func (a *App) langOff(l lang.Language) bool {
	if l.Server == nil {
		return true
	}
	return a.State.Settings.Editor.Servers[lang.ServerGroup(l)] == "off"
}

func installNote(l lang.Language) string {
	if p, ok := l.Server.(interface{ InstallNote() string }); ok {
		return p.InstallNote()
	}
	return ""
}

func pinnedVersion(l lang.Language) string {
	if p, ok := l.Server.(interface{ Pinned() string }); ok {
		return p.Pinned()
	}
	return ""
}

func (a *App) langBinaryLocked(l lang.Language) *langBinary {
	if a.lang.binaries == nil {
		a.lang.binaries = map[string]*langBinary{}
	}
	b, ok := a.lang.binaries[l.ID]
	if ok {
		return b
	}
	b = &langBinary{locating: true}
	a.lang.binaries[l.ID] = b
	adapter := l.Server
	env := a.langEnv()
	a.background(func() {
		bin, err := adapter.Locate(context.Background(), env)
		a.post(func() {
			a.lang.mu.Lock()
			b.locating = false
			if err != nil {
				b.found = false
				if !errors.Is(err, server.ErrNotFound) {
					b.err = err.Error()
				}
			} else {
				b.bin, b.found = bin, true
			}
			a.lang.mu.Unlock()
		})
	})
	return b
}

func (a *App) InstallServer(langID string) {
	l, ok := lang.ByID(langID)
	if !ok || a.langOff(l) {
		return
	}
	a.lang.mu.Lock()
	b := a.langBinaryLocked(l)
	if b.installing {
		a.lang.mu.Unlock()
		return
	}
	b.installing, b.progress, b.declined = true, "Installing…", false
	a.lang.mu.Unlock()
	title := "Installing " + l.Server.Name() + " " + pinnedVersion(l)
	now := a.now()
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Info: true, Kind: "lsp-install", Progress: &core.NoticeProgress{Line: "go install", Running: true}}})
	noticeID := a.State.Notices[len(a.State.Notices)-1].ID
	env := a.langEnv()
	adapter := l.Server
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
					n.Progress = &core.NoticeProgress{Line: line, Output: out.String(), Running: true}
				})
			})
		})
		a.post(func() {
			a.lang.mu.Lock()
			b.installing = false
			if err != nil {
				b.err = err.Error()
			} else {
				b.bin, b.found, b.err = bin, true, ""
			}
			a.lang.mu.Unlock()
			a.updateNotice(noticeID, func(n *core.Notice) {
				if err != nil {
					n.Title = "Could not install " + adapter.Name()
					n.Body = err.Error()
					n.Info = false
					n.Progress = &core.NoticeProgress{Output: out.String(), Opened: true}
					return
				}
				n.Title = adapter.Name() + " " + bin.Version + " installed"
				n.Body = "Navigation is on for " + l.Name + " files."
				n.Progress = nil
				n.Until = a.now().Add(6 * time.Second)
			})
			a.startWaitingSessions(l.ID)
		})
	})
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
	a.lang.mu.Lock()
	if b, ok := a.lang.binaries[langID]; ok {
		b.declined = true
	}
	a.lang.mu.Unlock()
}

func (a *App) UseOutdated(langID string) {
	a.lang.mu.Lock()
	if b, ok := a.lang.binaries[langID]; ok {
		b.accepted = true
	}
	a.lang.mu.Unlock()
	a.startWaitingSessions(langID)
}

func (a *App) startWaitingSessions(langID string) {
	a.lang.mu.Lock()
	var todo []*langSession
	for _, s := range a.lang.sessions {
		if s.langID == langID && s.client == nil && s.state != "failed" {
			todo = append(todo, s)
		}
	}
	a.lang.mu.Unlock()
	for _, s := range todo {
		a.startSession(s)
	}
}

func (a *App) usableBinaryLocked(l lang.Language) (server.Binary, bool) {
	b := a.langBinaryLocked(l)
	if !b.found || b.installing || (b.bin.Outdated && !b.accepted) {
		return server.Binary{}, false
	}
	return b.bin, true
}

func (a *App) sessionLocked(sp core.Space, l lang.Language) *langSession {
	if a.lang.sessions == nil {
		a.lang.sessions = map[string]*langSession{}
	}
	key := sessionKey(sp.ID, l.ID)
	s, ok := a.lang.sessions[key]
	if !ok {
		s = &langSession{space: sp.ID, langID: l.ID, adapter: l.Server, state: "stopped", folders: map[core.ID]string{}, docs: map[string]*langDoc{}, lastUse: a.now()}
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
	l, _ := lang.ByID(s.langID)
	bin, ok := a.usableBinaryLocked(l)
	if !ok {
		a.lang.mu.Unlock()
		return
	}
	sp, found := a.State.Space(s.space)
	if !found {
		a.lang.mu.Unlock()
		return
	}
	root := expandHome(a.Files, sp.Path)
	var folders []lsp.WorkspaceFolder
	for id, dir := range s.folders {
		name := string(id)
		if _, wt, ok := a.worktreeOf(id); ok {
			name = wt.DisplayName()
		}
		folders = append(folders, lsp.WorkspaceFolder{URI: lsp.URI(dir), Name: name})
	}
	sort.Slice(folders, func(i, j int) bool { return folders[i].URI < folders[j].URI })
	s.state, s.detail, s.ready = "starting", "", false
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	adapter := s.adapter
	a.lang.mu.Unlock()
	handlers := lsp.Handlers{
		Progress: func(token, kind, title, message string, percentage *int) {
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
						s.state = "loading"
					}
					s.detail = text
				case "end":
					s.detail = ""
					if s.ready {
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
		cmd := adapter.Command(bin, root)
		client, err := lsp.Start(ctx, cmd, handlers)
		if err == nil {
			var caps lsp.ServerCapabilities
			caps, err = client.Initialize(ctx, lsp.InitParams{RootURI: lsp.URI(root), Folders: folders, InitializationOptions: adapter.InitializationOptions(), Settings: adapter.Settings()})
			if err == nil {
				a.post(func() {
					a.lang.mu.Lock()
					s.client, s.caps, s.ready = client, caps, true
					if s.detail == "" {
						s.state = "ready"
					} else {
						s.state = "loading"
					}
					pending := s.pending
					s.pending = nil
					a.lang.mu.Unlock()
					for _, f := range pending {
						f()
					}
				})
				crash.Go("waiting for "+adapter.Name(), func() {
					<-client.Done()
					a.post(func() {
						a.lang.mu.Lock()
						if s.client == client {
							s.client, s.ready = nil, false
							if s.state != "stopped" {
								s.state = "failed"
								if e := client.Err(); e != nil {
									s.detail = e.Error()
								}
							}
						}
						a.lang.mu.Unlock()
					})
				})
				return
			}
			_ = client.Shutdown(context.Background())
		}
		a.post(func() {
			a.lang.mu.Lock()
			s.state, s.detail, s.client = "failed", err.Error(), nil
			a.lang.mu.Unlock()
		})
	})
}

func (a *App) OpenDocument(wt core.ID, path, text string) {
	l := lang.ForPath(path)
	if a.langOff(l) {
		return
	}
	sp, w, ok := a.worktreeOf(wt)
	if !ok {
		return
	}
	full, _ := a.filePath(wt, path)
	a.lang.mu.Lock()
	s := a.sessionLocked(sp, l)
	s.lastUse = a.now()
	if _, has := s.folders[wt]; !has && w.Path != "" {
		s.folders[wt] = expandHome(a.Files, w.Path)
		if s.client != nil {
			c := s.client
			dir := expandHome(a.Files, w.Path)
			name := w.DisplayName()
			a.background(func() {
				_ = c.DidChangeWorkspaceFolders([]lsp.WorkspaceFolder{{URI: lsp.URI(dir), Name: name}}, nil)
			})
		}
	}
	uri := lsp.URI(full)
	d, had := s.docs[uri]
	if !had {
		d = &langDoc{wt: wt, path: path}
		s.docs[uri] = d
	}
	d.holders++
	if had && s.client != nil {
		a.lang.mu.Unlock()
		return
	}
	d.version++
	d.text, d.lines = text, strings.Split(text, "\n")
	version := d.version
	send := func() {
		a.lang.mu.Lock()
		c := s.client
		a.lang.mu.Unlock()
		if c != nil {
			_ = c.DidOpen(uri, l.ID, version, text)
		}
	}
	if s.client == nil || !s.ready {
		s.pending = append(s.pending, send)
		start := s.client == nil && s.state != "starting"
		a.lang.mu.Unlock()
		if start {
			a.startSession(s)
		}
		return
	}
	a.lang.mu.Unlock()
	a.background(send)
}

func (a *App) ChangeDocument(wt core.ID, path, text string) {
	s, d, c, uri := a.docOf(wt, path)
	if s == nil || d == nil {
		return
	}
	a.lang.mu.Lock()
	d.version++
	d.text, d.lines = text, strings.Split(text, "\n")
	version := d.version
	s.lastUse = a.now()
	a.lang.mu.Unlock()
	if c != nil {
		a.background(func() { _ = c.DidChange(uri, version, []lsp.ContentChange{{Text: text}}) })
	}
}

func (a *App) SavedDocument(wt core.ID, path string) {
	_, d, c, uri := a.docOf(wt, path)
	if d == nil || c == nil {
		return
	}
	a.background(func() { _ = c.DidSave(uri, nil) })
}

func (a *App) CloseDocument(wt core.ID, path string) {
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
	a.lang.mu.Unlock()
	if c != nil {
		a.background(func() { _ = c.DidClose(uri) })
	}
}

func (a *App) docOf(wt core.ID, path string) (*langSession, *langDoc, *lsp.Client, string) {
	l := lang.ForPath(path)
	if l.Server == nil {
		return nil, nil, nil, ""
	}
	sp, _, ok := a.worktreeOf(wt)
	if !ok {
		return nil, nil, nil, ""
	}
	full, _ := a.filePath(wt, path)
	uri := lsp.URI(full)
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s, ok := a.lang.sessions[sessionKey(sp.ID, l.ID)]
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
	c, d, uri, ok := a.clientFor(wt, path)
	if !ok {
		a.lang.mu.Lock()
		r.done, r.err = true, "the language server is not running"
		a.lang.mu.Unlock()
		return id
	}
	pos := d.position(line, col)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var locs []lsp.Location
		var err error
		switch kind {
		case lang.Definition:
			locs, err = c.Definition(ctx, uri, pos)
		case lang.TypeDefinition:
			locs, err = c.TypeDefinition(ctx, uri, pos)
		case lang.Implementation:
			locs, err = c.Implementation(ctx, uri, pos)
		case lang.References:
			locs, err = c.References(ctx, uri, pos, true)
		}
		out := a.locations(locs)
		a.post(func() {
			a.lang.mu.Lock()
			r.locs, r.done = out, true
			if err != nil {
				r.err = err.Error()
			}
			a.lang.mu.Unlock()
		})
	})
	return id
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
	var out []lang.Location
	for _, l := range locs {
		full := lsp.Path(l.URI)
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
	}
	return out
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
	for _, s := range a.lang.sessions {
		if s.space == a.State.ActiveSpaceID && s.client != nil && s.ready {
			clients = append(clients, s.client)
		}
	}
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
		for _, c := range clients {
			syms, err := c.WorkspaceSymbol(ctx, query)
			if err != nil {
				continue
			}
			var locs []lsp.Location
			for _, s := range syms {
				locs = append(locs, s.Location)
			}
			out := a.locations(locs)
			for i, s := range syms {
				if i < len(out) {
					out[i].Name, out[i].Detail = s.Name, symbolKind(s.Kind)
					if s.ContainerName != "" {
						out[i].Detail += " · " + s.ContainerName
					}
				}
			}
			all = append(all, out...)
		}
		a.post(func() {
			a.lang.mu.Lock()
			r.locs, r.done = all, true
			a.lang.mu.Unlock()
		})
	})
	return id
}

func (a *App) SymbolResult(id int) ([]lang.Location, bool) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	r, ok := a.lang.symbols[id]
	if !ok {
		return nil, true
	}
	if r.done {
		delete(a.lang.symbols, id)
	}
	return r.locs, r.done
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
	lines := d.lines
	a.background(func() {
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
	if ok && e.version == version {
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
		e.inflight = false
		a.lang.mu.Unlock()
		return nil, false
	}
	lines := d.lines
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		toks, err := c.SemanticTokensFull(ctx, uri)
		var spans [][]highlight.Span
		if err == nil {
			spans = semanticSpans(lsp.DecodeTokens(toks.Data, c.Legend()), lines)
		}
		a.post(func() {
			a.lang.mu.Lock()
			e.inflight, e.spans, e.ok = false, spans, err == nil
			a.lang.mu.Unlock()
		})
	})
	return nil, false
}

func (a *App) serverHasSemantic(wt core.ID, path string) bool {
	l := lang.ForPath(path)
	return l.Server != nil && l.Server.Capabilities().SemanticTokens
}

func semanticSpans(tokens []lsp.Token, lines []string) [][]highlight.Span {
	spans := make([][]highlight.Span, len(lines))
	for _, t := range tokens {
		if t.Line >= len(lines) {
			continue
		}
		text := lines[t.Line]
		start := lsp.FromUTF16(text, t.StartChar)
		end := lsp.FromUTF16(text, t.StartChar+t.Length)
		kind, ok := semanticKind(t)
		if !ok || end <= start {
			continue
		}
		spans[t.Line] = append(spans[t.Line], highlight.Span{Start: start, End: end, Kind: kind})
	}
	return spans
}

func semanticKind(t lsp.Token) (highlight.Kind, bool) {
	switch t.Type {
	case "type", "struct", "interface", "class", "enum", "typeParameter":
		return highlight.Type, true
	case "function", "method":
		return highlight.Function, true
	case "keyword":
		return highlight.Keyword, true
	case "string":
		return highlight.String, true
	case "number":
		return highlight.Number, true
	case "comment":
		return highlight.Comment, true
	case "operator":
		return highlight.Operator, true
	case "macro":
		return highlight.Preproc, true
	case "variable", "parameter", "property", "enumMember":
		for _, m := range t.Modifiers {
			if m == "readonly" || m == "defaultLibrary" {
				return highlight.Constant, true
			}
		}
		return highlight.Name, true
	case "namespace":
		return highlight.Name, true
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
	l := lang.ForPath(path)
	upwards := l.Server.Capabilities().ImplementationUpwards
	lines := d.lines
	a.background(func() {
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
							arrows[line] = lang.Arrow{Down: true, Col: col, Name: s.Name}
						}
					case 23, 5, 6, 12:
						if upwards {
							if locs, err := c.Implementation(ctx, uri, s.SelectionRange.Start); err == nil && len(locs) > 0 {
								arrows[line] = lang.Arrow{Up: true, Col: col, Name: s.Name}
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
	sp, _, ok := a.worktreeOf(wt)
	if !ok || l.Server == nil {
		return
	}
	a.lang.mu.Lock()
	s := a.sessionLocked(sp, l)
	docs := s.docs
	s.docs = map[string]*langDoc{}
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
	sp, _, ok := a.worktreeOf(wt)
	if !ok || l.Server == nil {
		return
	}
	a.lang.mu.Lock()
	s, ok := a.lang.sessions[sessionKey(sp.ID, l.ID)]
	if !ok {
		a.lang.mu.Unlock()
		return
	}
	c := s.client
	s.client, s.ready, s.state, s.detail = nil, false, state, ""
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
	for _, s := range a.lang.sessions {
		if s.client != nil && len(s.docs) == 0 && now.Sub(s.lastUse) > LSPIdle {
			idle = append(idle, s)
		}
	}
	a.lang.mu.Unlock()
	for _, s := range idle {
		for id := range s.folders {
			a.stopSession(id, "x.go", "stopped")
			break
		}
	}
}

func (a *App) langFilesChanged(space core.ID, changed map[core.ID][]string) {
	a.lang.mu.Lock()
	var sends []func()
	for _, s := range a.lang.sessions {
		if s.space != space || s.client == nil {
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
