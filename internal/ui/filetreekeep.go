package ui

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const treeKeepFor = 10 * time.Second

type treeKeep struct {
	filesGen             uint64
	taken                treeLook
	spacesTop, windowTop *layout.Position
	until                time.Time
	leaveReveal          bool
}

func (k *treeKeep) takeLeaveReveal() bool {
	leave := k.leaveReveal
	k.leaveReveal = false
	return leave
}

type treeLook struct {
	dirs, files          uint64
	spacesSel, windowSel string
	spacesTop, windowTop core.TreeTop
}

func (u *UI) loadFileTrees(t core.FileTrees) {
	for _, wt := range t.Shown {
		u.SetFilesOpen(wt, true)
	}
	for wt, dirs := range t.Open {
		for _, d := range dirs {
			u.DirOpen.Set(uiview.DirKey(wt, d), true)
		}
	}
	u.SpacesSelFile = selKey(t.SpacesSel)
	u.FilesSelFile = selKey(t.WindowSel)
	u.files.kept = t.WindowSel != (core.TreeSel{})
	u.keep.leaveReveal = len(t.Shown) > 0
	u.keep.spacesTop = keptTop(t.SpacesTop)
	u.keep.windowTop = keptTop(t.WindowTop)
	u.keep.taken = u.treeLook()
}

func (u *UI) TakeFileTrees() (core.FileTrees, bool) {
	look := u.treeLook()
	if look == u.keep.taken {
		return core.FileTrees{}, false
	}
	u.keep.taken = look
	t := core.FileTrees{
		SpacesSel: treeSel(u.SpacesSelFile),
		WindowSel: treeSel(u.FilesSelFile),
		SpacesTop: look.spacesTop,
		WindowTop: look.windowTop,
	}
	for _, wt := range slices.Sorted(maps.Keys(u.filesOpen)) {
		if u.filesOpen[wt] {
			t.Shown = append(t.Shown, wt)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(u.DirOpen.Open)) {
		if s := treeSel(k); s.Worktree != "" {
			if t.Open == nil {
				t.Open = map[core.ID][]string{}
			}
			t.Open[s.Worktree] = append(t.Open[s.Worktree], s.Path)
		}
	}
	return t, true
}

func (u *UI) treeLook() treeLook {
	return treeLook{
		dirs:      u.DirOpen.Gen,
		files:     u.keep.filesGen,
		spacesSel: u.SpacesSelFile,
		windowSel: u.FilesSelFile,
		spacesTop: treeTop(u.keep.spacesTop, u.Spaces.List.Position),
		windowTop: treeTop(u.keep.windowTop, u.files.list.Position),
	}
}

func (u *UI) SetFilesOpen(wt core.ID, open bool) {
	if u.filesOpen[wt] == open {
		return
	}
	if u.filesOpen == nil {
		u.filesOpen = map[core.ID]bool{}
	}
	u.filesOpen[wt] = open
	u.keep.filesGen++
}

func (u *UI) holdTop(gtx layout.Context, l *layout.List, top **layout.Position, rows []uiview.TreeRow) {
	p := *top
	if p == nil {
		return
	}
	if u.keep.until.IsZero() {
		u.keep.until = gtx.Now.Add(treeKeepFor)
	}
	l.Position.First, l.Position.Offset = p.First, p.Offset
	if !filesListing(rows) || gtx.Now.After(u.keep.until) {
		*top = nil
	}
}

func filesListing(rows []uiview.TreeRow) bool {
	return slices.ContainsFunc(rows, func(r uiview.TreeRow) bool { return r.File != nil && r.File.Loading })
}

func selKey(s core.TreeSel) string {
	if s.Worktree == "" {
		return ""
	}
	return uiview.DirKey(s.Worktree, s.Path)
}

func treeSel(key string) core.TreeSel {
	wt, p, ok := strings.Cut(key, "\x00")
	if !ok || wt == "" {
		return core.TreeSel{}
	}
	return core.TreeSel{Worktree: core.ID(wt), Path: p}
}

func keptTop(t core.TreeTop) *layout.Position {
	if t == (core.TreeTop{}) {
		return nil
	}
	return &layout.Position{First: t.Row, Offset: t.Offset}
}

func treeTop(kept *layout.Position, now layout.Position) core.TreeTop {
	if kept != nil {
		now = *kept
	}
	return core.TreeTop{Row: now.First, Offset: now.Offset}
}
