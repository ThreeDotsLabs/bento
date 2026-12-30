package core

import (
	"fmt"
	"path"
	"strings"
)

type EditorViewState struct {
	Line         int           `json:"line,omitempty"`
	Col          int           `json:"col,omitempty"`
	Past         *PastRev      `json:"past,omitempty"`
	EditorLayout *EditorLayout `json:"editorLayout,omitempty"`
}

type EditorLayout struct {
	MDView string `json:"mdView,omitempty"`
	Wrap   string `json:"wrap,omitempty"`
}

type editorDestination struct {
	path string
	EditorViewState
}

func editorDestinationOf(p *Pane) editorDestination {
	return editorDestination{path: p.Path, EditorViewState: EditorViewState{
		Line: p.Line, Col: p.Col, Past: p.Past,
		EditorLayout: &EditorLayout{MDView: p.MDView, Wrap: p.Wrap},
	}}
}

func (d editorDestination) scratch() bool { return path.IsAbs(d.path) }

func (d editorDestination) validate() error {
	if d.path == "" || strings.HasPrefix(d.path, "../") || d.path == ".." {
		return ValidationError{fmt.Sprintf("open file: path %q must be inside the worktree", d.path)}
	}
	return nil
}

func requestedEditorDestination(c OpenFile) (editorDestination, error) {
	d := editorDestination{path: strings.TrimSpace(c.Path), EditorViewState: EditorViewState{Line: c.Line, Col: c.Col}}
	if c.Scratch && !d.scratch() {
		return editorDestination{}, ValidationError{fmt.Sprintf("open scratch: path %q must be absolute", c.Path)}
	}
	if !c.Scratch && d.scratch() {
		return editorDestination{}, ValidationError{fmt.Sprintf("open file: path %q must be inside the worktree", c.Path)}
	}
	return d, d.validate()
}

type editorOpen struct {
	pin, source     bool
	preview, browse bool
	end             int
	restore         bool
	title           string
	readOnly        bool
}

func (a *applier) openFile(c OpenFile) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	d, err := requestedEditorDestination(c)
	if err != nil {
		return err
	}
	how := editorOpen{pin: c.Pin, source: c.Source, preview: c.Preview, browse: c.Browse && !c.Step, end: c.End, title: c.Title, readOnly: c.ReadOnly}
	if !c.Step {
		return a.openEditor(sp, wt, d, how)
	}
	moving := a.navMoving
	a.navMoving = true
	err = a.openEditor(sp, wt, d, how)
	a.navMoving = moving
	if err != nil {
		return err
	}
	if t := editorTabOf(wt, d.path); t != nil {
		if place, ok := a.navPlace(t.ID); ok {
			a.recordNav(place, navJumped)
		}
	}
	return nil
}

func (a *applier) openEditor(sp *Space, wt *Worktree, d editorDestination, how editorOpen) error {
	if err := d.validate(); err != nil {
		return err
	}
	how.pin = how.pin || d.scratch()
	if t := editorTabOf(wt, d.path); t != nil {
		how.name(t)
		d.apply(a, t.only(), how)
		a.selectPlace(sp.ID, wt.ID, t.ID, how.browse)
		return nil
	}
	newTab := a.s.Settings.Editor.OpenInNewTab && !how.preview
	if t := previewTabOf(wt); t != nil && !how.pin && !newTab {
		pane := t.only()
		pane.Path, pane.Scratch = d.path, d.scratch()
		pane.Line, pane.Col = 0, 0
		pane.Wrap, pane.MDView, pane.Past, pane.ReadOnly = "", "", nil, false
		t.Title, t.Renamed = EditorTabTitle(d.path), false
		how.name(t)
		d.apply(a, pane, how)
		a.emit(FileOpened{WorktreeID: wt.ID, PaneID: pane.ID, Path: d.path})
		a.selectPlace(sp.ID, wt.ID, t.ID, how.browse)
		return nil
	}
	tab := Tab{ID: a.s.newID("tab"), Title: EditorTabTitle(d.path)}
	if how.browse {
		moving := a.navMoving
		a.navMoving = true
		a.addTab(a.s.homeOf(wt), tab, PaneEditor, "", "")
		a.navMoving = moving
	} else {
		a.addTab(a.s.homeOf(wt), tab, PaneEditor, "", "")
	}
	t := &wt.Tabs[len(wt.Tabs)-1]
	pane := t.only()
	pane.Path, pane.Scratch = d.path, d.scratch()
	pane.Pinned = newTab
	how.name(t)
	d.apply(a, pane, how)
	a.emit(FileOpened{WorktreeID: wt.ID, PaneID: pane.ID, Path: d.path})
	a.visitRecent(t.ID)
	a.noteNav(t.ID, how.browse)
	return nil
}

func (how editorOpen) name(t *Tab) {
	if how.title != "" {
		t.Title, t.Renamed = how.title, true
	}
	if how.readOnly {
		t.only().ReadOnly = true
	}
}

func (d editorDestination) apply(a *applier, pane *Pane, how editorOpen) {
	if how.pin {
		pane.Pinned = true
	}
	if how.restore {
		pane.Past = d.Past
		if layout := d.EditorLayout; layout != nil {
			pane.MDView, pane.Wrap = layout.MDView, layout.Wrap
		}
	}
	a.showSource(pane, OpenFile{Source: how.source})
	a.gotoPos(pane, d.Line, d.Col)
	if d.Line > 0 {
		pane.Returned = how.restore
	}
	if d.Line > 0 && how.end > d.Col {
		pane.GotoEnd = how.end
	}
}

func (a *applier) showPast(c ShowPast) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	d, err := requestedEditorDestination(OpenFile{Path: c.Path})
	if err != nil {
		return err
	}
	if t := editorTabOf(wt, d.path); t != nil {
		d = editorDestinationOf(t.only())
	}
	d.Past = c.Past
	d.Line, d.Col = 0, 0
	moving := a.navMoving
	a.navMoving = true
	err = a.openEditor(sp, wt, d, editorOpen{pin: c.Pin, restore: true})
	a.navMoving = moving
	if err != nil {
		return err
	}
	a.noteNav(editorTabOf(wt, d.path).ID, false)
	return nil
}

func (a *applier) noteEditorView(paneID ID) {
	_, _, tab := a.s.tabOfPane(paneID)
	if tab == nil || !a.atPlaceOf(tab.ID) {
		return
	}
	pane := a.s.pane(paneID)
	p := &a.s.Nav.Places[a.s.Nav.Cursor]
	p.EditorLayout = &EditorLayout{MDView: pane.MDView, Wrap: pane.Wrap}
}
