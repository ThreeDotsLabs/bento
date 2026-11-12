package ui

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
		u.setFilesOpen(wt, true)
	}
	for wt, dirs := range t.Open {
		for _, d := range dirs {
			u.dirOpen.set(dirKey(wt, d), true)
		}
	}
	u.spacesSelFile = selKey(t.SpacesSel)
	u.filesSelFile = selKey(t.WindowSel)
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
		SpacesSel: treeSel(u.spacesSelFile),
		WindowSel: treeSel(u.filesSelFile),
		SpacesTop: look.spacesTop,
		WindowTop: look.windowTop,
	}
	for _, wt := range slices.Sorted(maps.Keys(u.filesOpen)) {
		if u.filesOpen[wt] {
			t.Shown = append(t.Shown, wt)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(u.dirOpen.open)) {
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
		dirs:      u.dirOpen.gen,
		files:     u.keep.filesGen,
		spacesSel: u.spacesSelFile,
		windowSel: u.filesSelFile,
		spacesTop: treeTop(u.keep.spacesTop, u.spaces.list.Position),
		windowTop: treeTop(u.keep.windowTop, u.files.list.Position),
	}
}

func (u *UI) setFilesOpen(wt core.ID, open bool) {
	if u.filesOpen[wt] == open {
		return
	}
	if u.filesOpen == nil {
		u.filesOpen = map[core.ID]bool{}
	}
	u.filesOpen[wt] = open
	u.keep.filesGen++
}

func (u *UI) holdTop(gtx layout.Context, l *layout.List, top **layout.Position, rows []treeRow) {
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

func filesListing(rows []treeRow) bool {
	return slices.ContainsFunc(rows, func(r treeRow) bool { return r.file != nil && r.file.loading })
}

func selKey(s core.TreeSel) string {
	if s.Worktree == "" {
		return ""
	}
	return dirKey(s.Worktree, s.Path)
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
