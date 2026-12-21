package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

const (
	problemSetup = "setup:"
	setupAgain   = 2 * time.Second
	setupLater   = 30 * time.Second
)

type projectKey struct {
	wt           core.ID
	dir, command string
}

type projectRun struct {
	name    string
	pane    core.ID
	running bool
	quiet   time.Time
	failed  string
}

func keyOf(wt core.ID, p *server.Setup) projectKey {
	return projectKey{wt: wt, dir: p.Dir, command: p.Command}
}

func (a *App) readSetupLocked(s *langSession, uri string, d *langDoc) {
	prep, ok := s.adapter.(server.Preparer)
	if !ok || d.setupReading || filepath.IsAbs(d.path) {
		return
	}
	root, ok := a.worktreeDir(d.wt)
	if !ok {
		return
	}
	d.setupReading, d.setupAt = true, a.now()
	file := filepath.Join(root, filepath.FromSlash(d.path))
	a.background(func() {
		got := prep.Setup(a.Files, root, file)
		a.post(func() {
			a.lang.mu.Lock()
			had := d.setup
			d.setup, d.setupReading = got, false
			if had != nil && got == nil {
				delete(a.lang.setups, keyOf(d.wt, had))
			}
			came := had != nil && got == nil && s.docs[uri] == d && s.client != nil
			a.lang.mu.Unlock()
			if came {
				a.startAgain(s)
			}
		})
	})
}

func (a *App) startAgain(s *langSession) {
	a.stopLangSession(s, "stopped")
	a.reopen(s)
}

func (a *App) setupShownLocked(s *langSession, d *langDoc) *server.Setup {
	if d == nil || d.setup == nil || s.need != nil || s.release != nil || s.askOf() != nil {
		return nil
	}
	switch s.state {
	case "starting", "loading", "ready":
	default:
		return nil
	}
	if s.dismissed[problemSetup+d.setup.Dir] == d.setup.Missing {
		return nil
	}
	return d.setup
}

func (a *App) langSetupLocked(st *lang.Status, s *langSession, w core.Worktree, path string) {
	full, _ := a.filePath(w.ID, path)
	uri := lsp.URI(serverPath(w, full))
	d := s.docs[uri]
	if d == nil {
		return
	}
	var run *projectRun
	every := setupLater
	if d.setup != nil {
		run, every = a.lang.setups[keyOf(w.ID, d.setup)], setupAgain
	}
	if (run == nil || !run.running) && a.now().Sub(d.setupAt) > every {
		a.readSetupLocked(s, uri, d)
	}
	p := a.setupShownLocked(s, d)
	if p == nil {
		return
	}
	st.Problem, st.ProblemAsk, st.ProblemSource = fullStop(p.Missing), nil, problemSetup+p.Dir
	f := &lang.Fix{Title: p.Name, Label: "Run " + p.Name, Command: p.Command, Note: a.setupNote(w, p)}
	if run != nil {
		if tab, ok := a.State.TabOfPane(run.pane); ok {
			f.Tab = string(tab.ID)
		}
		if run.running {
			f.Busy = p.Name + " runs in its shell tab"
		} else {
			f.Failed = run.failed
		}
	}
	st.Fix = f
}

func (a *App) setupNote(w core.Worktree, p *server.Setup) string {
	note := p.Command + " runs in a new shell tab"
	if dir := a.setupFolder(w, p); dir != "" {
		note += " in " + dir
	}
	if pl := a.State.WorktreePlace(w); pl.LangServersInSandbox() {
		note += ", in its sandbox on " + pl.Name
	}
	return note
}

func (a *App) setupFolder(w core.Worktree, p *server.Setup) string {
	root, _ := a.worktreeDir(w.ID)
	rel, err := filepath.Rel(root, p.Dir)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (a *App) RunSetup(now time.Time, wt core.ID, path string, background bool) error {
	_, w, ok := a.worktreeOf(wt)
	if !ok {
		return errors.New("the worktree is gone")
	}
	a.lang.mu.Lock()
	p := a.setupOfLocked(w, path)
	var run *projectRun
	if p != nil {
		run = a.lang.setups[keyOf(wt, p)]
	}
	a.lang.mu.Unlock()
	switch {
	case p == nil:
		return errors.New("nothing is missing there any more")
	case run != nil && run.running:
		return errors.New(p.Name + " runs in its shell tab already")
	}
	pane := core.ID("")
	if run != nil {
		if s, ok := a.sessions.lookup(run.pane); ok && !s.exited && s.term != nil && s.term.PromptEmpty() && !a.atPassword(run.pane) {
			pane = run.pane
		}
	}
	if pane != "" {
		if tab, ok := a.State.TabOfPane(pane); ok && !background {
			a.apply(now, core.SelectTab{ID: tab.ID})
		}
	} else {
		events, err := core.ApplyAt(a.State, core.NewTab{WorktreeID: wt, Kind: core.PaneShell, Dir: p.Dir, Background: background,
			InSandbox: a.State.WorktreePlace(w).LangServersInSandbox()}, now)
		if err != nil {
			return err
		}
		a.handle(now, events)
		for _, ev := range events {
			if o, ok := ev.(core.TabOpened); ok {
				pane = o.PaneID
			}
		}
	}
	if !a.typeAtPrompt(now, pane, p.Command+"\r") {
		return errors.New("its shell tab didn't open")
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if a.lang.setups == nil {
		a.lang.setups = map[projectKey]*projectRun{}
	}
	a.lang.setups[keyOf(wt, p)] = &projectRun{name: p.Name, pane: pane, running: true}
	return nil
}

func (a *App) setupOfLocked(w core.Worktree, path string) *server.Setup {
	s := a.langSessionOfLocked(w.ID, path)
	if s == nil {
		return nil
	}
	full, _ := a.filePath(w.ID, path)
	return a.setupShownLocked(s, s.docs[lsp.URI(serverPath(w, full))])
}

func (a *App) setupEnded(pane core.ID, e commandEnd) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	for k, run := range a.lang.setups {
		if run.pane != pane || !run.running {
			continue
		}
		run.running = false
		if e.hasCode && e.code != 0 || e.signal != 0 {
			run.failed = run.name + " failed: its shell tab says why."
		} else {
			delete(a.lang.setups, k)
		}
		a.readSetupsLocked(k)
	}
}

func (a *App) readSetupsLocked(k projectKey) {
	for _, s := range a.lang.sessions {
		for uri, d := range s.docs {
			if d.setup != nil && keyOf(d.wt, d.setup) == k {
				a.readSetupLocked(s, uri, d)
			}
		}
	}
}

const setupQuiet = 5 * time.Second

func (a *App) setupsGone(now time.Time) {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	for k, run := range a.lang.setups {
		s, ok := a.sessions.lookup(run.pane)
		_, there := a.anyPane(run.pane)
		switch {
		case there && !ok:
			continue
		case there && !s.exited:
			if !run.running || s.password.typing != "" || s.cmdOpen || s.running {
				run.quiet = time.Time{}
				continue
			}
			if run.quiet.IsZero() {
				run.quiet = now
			}
			if now.Sub(run.quiet) < setupQuiet {
				continue
			}
		}
		delete(a.lang.setups, k)
		a.readSetupsLocked(k)
	}
}

func (a *App) runSetupRow(sc toolScope, row *core.ApprovalItem, args runArgs, l lang.Language) error {
	sp, wt, err := a.runWorktree(sc, row, args.Worktree)
	if err != nil {
		return err
	}
	path := filepath.ToSlash(args.Path)
	if lang.ForPath(path).ID != l.ID {
		return fmt.Errorf("path is a %s file of %s whose project isn't set up", l.Name, wt.DisplayName())
	}
	f := a.LangStatus(wt.ID, path).Fix
	switch {
	case f == nil || f.Command == "":
		return fmt.Errorf("bento sees no set-up command missing for %s in %s (the file has to be open in the editor)", path, wt.DisplayName())
	case f.Busy != "":
		return errors.New(f.Busy + " already")
	}
	row.Params[core.RunParamOp], row.Params[core.RunParamPath], row.Params[core.RunParamCommand] = args.Op, path, f.Command
	where := sp.Name + " / " + wt.DisplayName()
	a.lang.mu.Lock()
	if p := a.setupOfLocked(wt, path); p != nil {
		if dir := a.setupFolder(wt, p); dir != "" {
			where += " / " + dir
		}
	}
	a.lang.mu.Unlock()
	if pl := a.State.WorktreePlace(wt); pl.LangServersInSandbox() {
		where += " · a new shell tab in its sandbox on " + pl.Name
	} else {
		where += oswords.Say(" · a new shell tab on this Mac, outside every sandbox")
	}
	row.Params[core.HandParamWhere] = where
	row.Title, row.Verb = "Run "+f.Title+" in "+wt.DisplayName(), "Run"
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "It runs whatever scripts the project and its packages bring"})
	return nil
}
