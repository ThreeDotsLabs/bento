package app

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

var classURIs sync.Map

type classFile struct {
	s   *langSession
	uri string
	doc *langDoc
}

func (a *App) noteClassFiles(s *langSession, locs []lsp.Location) {
	if s == nil {
		return
	}
	type seen struct{ path, uri string }
	var found []seen
	for _, l := range locs {
		p := lsp.Path(l.URI)
		if p == "" || !a.inClassFiles(p) {
			continue
		}
		p = filepath.Clean(p)
		uri, ok := classURIs.Load(p)
		if !ok {
			continue
		}
		found = append(found, seen{p, uri.(string)})
		if real, err := a.Files.EvalSymlinks(p); err == nil && real != p {
			found = append(found, seen{real, uri.(string)})
		}
	}
	if len(found) == 0 {
		return
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if a.lang.classes == nil {
		a.lang.classes = map[string]*classFile{}
	}
	for _, f := range found {
		c := a.lang.classes[f.path]
		if c == nil {
			c = &classFile{}
			a.lang.classes[f.path] = c
		}
		c.s, c.uri = s, f.uri
	}
}

func (a *App) classLangStatus(st lang.Status, path string) (lang.Status, bool) {
	if !a.inClassFiles(path) {
		return st, false
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	c := a.lang.classes[filepath.Clean(path)]
	if c == nil || c.s == nil {
		return st, false
	}
	s := c.s
	st.Server, st.Title = s.adapter.Name(), lang.TitleOf(s.adapter)
	if b := a.lang.binaries[s.group]; b != nil && b.found {
		st.Version, st.Where, st.Managed = b.bin.Version, a.binaryWhere(b.bin), b.bin.Managed
	}
	st.State, st.Detail, st.Folders = s.state, s.detail, len(s.folders)
	st.Can = canOf(s)
	st.Since, st.Typical, st.Forecast = a.langWaitLocked(s)
	return st, true
}

func (a *App) openClassFile(path, text string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if a.lang.classes == nil {
		a.lang.classes = map[string]*classFile{}
	}
	path = filepath.Clean(path)
	c := a.lang.classes[path]
	if c == nil {
		c = &classFile{}
		a.lang.classes[path] = c
	}
	if c.doc == nil {
		c.doc = &langDoc{path: path}
	}
	c.doc.holders++
	c.doc.text, c.doc.lines = text, strings.Split(text, "\n")
}

func (a *App) closeClassFile(path string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	c := a.lang.classes[filepath.Clean(path)]
	if c == nil || c.doc == nil {
		return
	}
	if c.doc.holders--; c.doc.holders <= 0 {
		c.doc = nil
	}
}

func (a *App) classDocOf(path string) (*langSession, *langDoc, *lsp.Client, string) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	c := a.lang.classes[filepath.Clean(path)]
	if c == nil || c.s == nil || c.doc == nil {
		return nil, nil, nil, ""
	}
	if !c.s.ready {
		return c.s, c.doc, nil, c.uri
	}
	return c.s, c.doc, c.s.client, c.uri
}
