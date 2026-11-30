package ui

import (
	"fmt"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type LinkSource interface {
	LinkTargets(pane core.ID, text string) core.LinkTargets
	FileTargets(wt core.ID, text string) core.LinkTargets
}

func (u *UI) SetLinkSource(s LinkSource) { u.links = s }

func (u *UI) SetOpensWith(f func(target string) string) { u.opensWith = f }

func (u *UI) OpensWith(target string) string {
	if u.opensWith == nil {
		return ""
	}
	return u.opensWith(target)
}

const linkPickRows = 10

type linkPick struct {
	pane   core.ID
	link   term.Link
	found  core.LinkTargets
	system bool
	shown  []int
	fresh  bool
	drawn  time.Time
	more   widget.Clickable
}

func (u *UI) PathTargets(pane core.ID, text string) (core.LinkTargets, bool) {
	if u.links == nil {
		return core.LinkTargets{Text: text}, false
	}
	return u.LinkTargets(pane, text), true
}

func (u *UI) LinkTargets(pane core.ID, text string) core.LinkTargets {
	found := u.links.LinkTargets(pane, text)
	if found.Pending {
		u.linksPending = true
	}
	return found
}

func (u *UI) OpenLinkTarget(pane core.ID, found core.LinkTargets, t core.LinkTarget, system bool) {
	if system {
		u.sink.Push(core.OpenLink{PaneID: pane, Target: t.Full, Kind: core.LinkPath, System: true})
		return
	}
	if _, ok := u.WorktreeByID(t.WorktreeID); ok && t.Dir {
		if t.WorktreeID != u.state.ActiveWorktreeID {
			u.sink.Push(core.OpenWorktree{ID: t.WorktreeID})
		}
		u.showDirInFiles(t.WorktreeID, t.Path)
		return
	}
	target := t.Full
	if !t.Dir && found.Line > 0 {
		target += ":" + strconv.Itoa(found.Line)
		if found.Col > 0 {
			target += ":" + strconv.Itoa(found.Col+1)
		}
	}
	u.sink.Push(core.OpenLink{PaneID: pane, Target: target, Kind: core.LinkPath})
}

func (u *UI) showDirInFiles(wt core.ID, dir string) {
	if !u.docks.shown(uiview.TwFiles) {
		u.ShowToolWindow(uiview.TwFiles)
	}
	if f := u.projectFilter("files", wt); f.Open {
		f.Close()
	}
	if dir == "" || dir == "." {
		return
	}
	for d := dir; d != "." && d != "" && d != "/"; d = path.Dir(d) {
		u.DirOpen.Set(uiview.DirKey(wt, d), true)
	}
	u.FilesSelFile = uiview.DirKey(wt, dir)
	u.files.scrollTo = true
}

func linkTargetName(t core.LinkTarget) (name, in string) {
	p := t.Path
	if t.WorktreeID == "" {
		p = filepath.ToSlash(t.Full)
	}
	name, in = path.Base(p), path.Dir(p)
	if in == "." {
		in = ""
	}
	if t.Dir {
		name += "/"
	}
	return name, in
}

func (u *UI) LinkPreview(found core.LinkTargets) string {
	switch n := len(found.Targets); {
	case n == 0:
		return found.Text
	case n > 1:
		what := "files"
		if found.Targets[0].Dir {
			what = "folders"
		}
		return fmt.Sprintf("%s · %d %s, click to pick", found.Text, n, what)
	}
	t := found.Targets[0]
	p := t.Path
	if t.WorktreeID == "" || p == "" {
		p = t.Full
	}
	wt, known := u.WorktreeByID(t.WorktreeID)
	switch {
	case t.Dir && known && wt.ID == u.state.ActiveWorktreeID:
		return strings.TrimSuffix(p, "/") + "/ · folder, shown in Files"
	case t.Dir && known && t.Path == "":
		return wt.DisplayName() + " · worktree, click to go to it"
	case t.Dir && known:
		return strings.TrimSuffix(p, "/") + "/ · folder of " + wt.DisplayName() + ", shown in Files"
	case t.Dir:
		return strings.TrimSuffix(p, "/") + "/ · folder, opens in Finder"
	case found.Line > 0:
		return p + ":" + strconv.Itoa(found.Line)
	}
	return p
}

func (c *linkPick) filter(q string) {
	q = strings.ToLower(strings.TrimSpace(q))
	c.shown = c.shown[:0]
	for i, t := range c.found.Targets {
		p := t.Path
		if p == "" {
			p = t.Full
		}
		if q == "" || strings.Contains(strings.ToLower(p), q) {
			c.shown = append(c.shown, i)
		}
	}
}

func (u *UI) goToFileFor(text string) {
	name := path.Base(strings.TrimSuffix(filepath.ToSlash(text), "/"))
	if i := strings.Index(name, ":"); i > 0 {
		name = name[:i]
	}
	u.openGotoFile()
	p := &u.popup
	if p.Kind != uiview.PopupGotoFile {
		return
	}
	p.Query.SetText(name)
	p.Query.SetCaret(len(name), len(name))
	if wt, ok := u.state.ActiveWorktree(); ok {
		p.gotoEntries = u.gotoFileEntries(wt, name)
	}
}

func (u *UI) docPathTargets(text string) core.LinkTargets {
	if u.links == nil || u.state.ActiveWorktreeID == "" {
		return core.LinkTargets{Text: text}
	}
	return u.links.FileTargets(u.state.ActiveWorktreeID, text)
}

func (u *UI) DocPathFound(text string) bool {
	return len(u.docPathTargets(text).Targets) > 0
}

func (u *UI) OpenDocPath(text string) {
	found := u.docPathTargets(text)
	switch len(found.Targets) {
	case 0:
	case 1:
		t := found.Targets[0]
		if t.Dir {
			u.showDirInFiles(t.WorktreeID, t.Path)
			return
		}
		u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.Link++ })
		u.sink.Push(core.OpenFile{WorktreeID: t.WorktreeID, Path: t.Path, Line: found.Line, Col: found.Col})
	default:
		u.goToFileFor(found.Text)
	}
}

func (u *UI) DocPathPreview(text string) string {
	return u.LinkPreview(u.docPathTargets(text))
}
