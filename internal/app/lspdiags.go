package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

const diagsMost = 1000

type fileDiags struct {
	wt     core.ID
	path   string
	list   []lang.Diagnostic
	lines  []string
	shown  []lang.Diagnostic
	textOf int
	count  lang.DiagnosticCount
}

func (a *App) langDiagnosed(s *langSession, run int, uri string, diags []lsp.Diagnostic) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if s.run != run {
		return
	}
	uri = lsp.URI(lsp.Path(uri))
	if len(diags) == 0 {
		if _, had := s.diags[uri]; !had {
			return
		}
		delete(s.diags, uri)
	} else {
		f := s.newDiagsLocked(uri, diags)
		if f == nil {
			return
		}
		if s.diags == nil {
			s.diags = map[string]*fileDiags{}
		}
		s.diags[uri] = f
	}
	s.diagCounts = nil
	if !s.diagsTold {
		s.diagsTold = true
		a.post(func() {
			a.lang.mu.Lock()
			s.diagsTold = false
			a.lang.mu.Unlock()
		})
	}
}

func (s *langSession) newDiagsLocked(uri string, diags []lsp.Diagnostic) *fileDiags {
	f := &fileDiags{}
	if d := s.docs[uri]; d != nil {
		f.wt, f.path, f.lines, f.textOf = d.wt, d.path, d.lines, d.version
	} else if f.wt, f.path = s.worktreeFile(lsp.Path(uri)); f.wt == "" {
		return nil
	}
	col := func(p lsp.Position) int {
		if p.Line < len(f.lines) {
			return lsp.FromUTF16(f.lines[p.Line], p.Character)
		}
		return p.Character
	}
	severity := func(d lsp.Diagnostic) lang.Severity { return lang.Severity(cmp.Or(d.Severity, int(lang.Error))) }
	for _, d := range diags {
		f.count.Add(severity(d))
	}
	if len(diags) > diagsMost {
		diags = slices.Clone(diags)
		slices.SortStableFunc(diags, func(x, y lsp.Diagnostic) int { return cmp.Compare(severity(x), severity(y)) })
		diags = diags[:diagsMost]
	}
	for _, d := range diags {
		f.list = append(f.list, lang.Diagnostic{
			WorktreeID: string(f.wt), Path: f.path,
			Line: d.Range.Start.Line, Col: col(d.Range.Start), EndLine: d.Range.End.Line, EndCol: col(d.Range.End),
			Severity: severity(d), Source: cmp.Or(d.Source, s.adapter.Name()), Message: strings.TrimSpace(d.Message),
		})
	}
	slices.SortStableFunc(f.list, func(x, y lang.Diagnostic) int {
		return cmp.Or(cmp.Compare(x.Line, y.Line), cmp.Compare(x.Severity, y.Severity), cmp.Compare(x.Col, y.Col))
	})
	f.shown = f.list
	return f
}

func (s *langSession) worktreeFile(file string) (core.ID, string) {
	var in core.ID
	best, rel := "", ""
	for id, dir := range s.folders {
		r, err := filepath.Rel(dir, file)
		if file == "" || err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || len(dir) <= len(best) {
			continue
		}
		in, best, rel = id, dir, filepath.ToSlash(r)
	}
	return in, rel
}

func (a *App) Diagnostics(wt core.ID, path string) []lang.Diagnostic {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s := a.langSessionOfLocked(wt, path)
	if s == nil || len(s.diags) == 0 {
		return nil
	}
	_, w, _ := a.worktreeOf(wt)
	full, _ := a.filePath(wt, path)
	uri := lsp.URI(serverPath(w, full))
	f := s.diags[uri]
	if f == nil {
		return nil
	}
	if d := s.docs[uri]; d != nil && f.lines != nil && d.version != f.textOf {
		f.shown, f.textOf = moveDiags(f.list, f.lines, d.lines), d.version
	}
	return f.shown
}

func moveDiags(list []lang.Diagnostic, was, now []string) []lang.Diagnostic {
	head := 0
	for head < min(len(was), len(now)) && was[head] == now[head] {
		head++
	}
	tail := 0
	for tail < min(len(was), len(now))-head && was[len(was)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	by := len(now) - len(was)
	out := make([]lang.Diagnostic, 0, len(list))
	for _, d := range list {
		switch {
		case d.Line < head:
		case d.Line >= len(was)-tail:
			d.Line, d.EndLine = d.Line+by, d.EndLine+by
		case by != 0:
			continue
		}
		out = append(out, d)
	}
	return out
}

func (s *langSession) diagCountLocked(wt core.ID) lang.DiagnosticCount {
	if s.diagCounts == nil {
		s.diagCounts = map[core.ID]lang.DiagnosticCount{}
		for _, f := range s.diags {
			c := s.diagCounts[f.wt]
			c.Errors, c.Warnings = c.Errors+f.count.Errors, c.Warnings+f.count.Warnings
			s.diagCounts[f.wt] = c
		}
	}
	return s.diagCounts[wt]
}

func (a *App) WorktreeDiagnostics(wt core.ID, path string) []lang.Diagnostic {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if s := a.langSessionOfLocked(wt, path); s != nil {
		return s.diagsOfLocked(wt)
	}
	return nil
}

func (s *langSession) diagsOfLocked(wt core.ID) []lang.Diagnostic {
	var files []*fileDiags
	for _, f := range s.diags {
		if f.wt == wt && f.count != (lang.DiagnosticCount{}) {
			files = append(files, f)
		}
	}
	slices.SortFunc(files, func(x, y *fileDiags) int {
		if (x.count.Errors > 0) != (y.count.Errors > 0) {
			if x.count.Errors > 0 {
				return -1
			}
			return 1
		}
		return cmp.Compare(x.path, y.path)
	})
	var out []lang.Diagnostic
	for _, f := range files {
		for _, d := range f.list {
			if d.Severity <= lang.Warning {
				out = append(out, d)
			}
		}
	}
	return out
}

const (
	problemsToolMost  = 1000
	problemsToolFirst = 100
)

type problemOut struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Severity string `json:"severity"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

type problemsServer struct {
	Server   string `json:"server"`
	State    string `json:"state"`
	Problem  string `json:"problem,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

type problemsOut struct {
	Servers  []problemsServer `json:"servers"`
	Problems []problemOut     `json:"problems"`
	More     int              `json:"more_left_out,omitempty"`
	Note     string           `json:"note,omitempty"`
}

func (a *App) getProblems(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Path     string `json:"path"`
		Worktree string `json:"worktree"`
		Limit    int    `json:"limit"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if args.Worktree == "" {
		_, own, _, ok := a.State.Pane(caller.ID)
		if !ok {
			return nil, errors.New("worktree is missing: the worktree's id from list_worktrees")
		}
		args.Worktree = string(own.ID)
	}
	sc := a.scopeOf(caller.ID)
	sp, wt, err := a.findSeenWorktree(sc, args.Worktree)
	if err != nil {
		return nil, err
	}
	if err := a.readsCode(sc, sp); err != nil {
		return nil, err
	}
	path := filepath.ToSlash(args.Path)
	if path != "" && lang.ForPath(path).Server == nil {
		return nil, fmt.Errorf("bento runs no language server for %s", args.Path)
	}
	out := problemsOut{Servers: []problemsServer{}, Problems: []problemOut{}}
	var all []lang.Diagnostic
	a.lang.mu.Lock()
	var only *langSession
	if path != "" {
		only = a.langSessionOfLocked(wt.ID, path)
	}
	for _, s := range a.lang.sessions {
		if s.space != sp.ID || s.remEnv != wt.RemEnv || path != "" && s != only {
			continue
		}
		if _, has := s.folders[wt.ID]; !has {
			continue
		}
		n := s.diagCountLocked(wt.ID)
		_, problem, _ := a.shownProblemLocked(s)
		out.Servers = append(out.Servers, problemsServer{Server: s.adapter.Name(), State: s.state, Problem: problem, Errors: n.Errors, Warnings: n.Warnings})
		for _, d := range s.diagsOfLocked(wt.ID) {
			if path == "" || d.Path == path {
				all = append(all, d)
			}
		}
	}
	a.lang.mu.Unlock()
	slices.SortFunc(out.Servers, func(x, y problemsServer) int { return cmp.Compare(x.Server, y.Server) })
	slices.SortStableFunc(all, func(x, y lang.Diagnostic) int { return cmp.Compare(x.Severity, y.Severity) })
	limit := args.Limit
	if limit <= 0 {
		limit = problemsToolFirst
	}
	limit = min(limit, problemsToolMost, len(all))
	for _, d := range all[:limit] {
		out.Problems = append(out.Problems, problemOut{File: d.Path, Line: d.Line + 1, Col: d.Col + 1, Severity: d.Severity.String(), Source: d.Source, Message: d.Message})
	}
	out.More = len(all) - limit
	if len(out.Servers) == 0 {
		out.Note = "no language server runs for this worktree: one starts when the user opens a file of its language in bento's editor. No problems here doesn't mean the code is right: run the build"
	} else if len(out.Problems) == 0 {
		out.Note = "a server says only what it has checked: some check the files open in the editor alone, and one still loading says nothing yet. Run the build to be sure"
	}
	return out, nil
}
