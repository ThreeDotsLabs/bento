package ui

import (
	"path"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var scratchKinds = []struct{ name, ext string }{
	{"Go", ".go"},
	{"Markdown", ".md"},
	{"Plain text", ".txt"},
	{"TypeScript", ".ts"},
	{"JavaScript", ".js"},
	{"Rust", ".rs"},
	{"Python", ".py"},
	{"Shell", ".sh"},
	{"JSON", ".json"},
	{"YAML", ".yaml"},
	{"SQL", ".sql"},
}

func (u *UI) newScratchFile() {
	if _, ok := u.state.ActiveWorktree(); !ok {
		return
	}
	entries := make([]switcherEntry, 0, len(scratchKinds))
	selected := 0
	for i, k := range scratchKinds {
		e := switcherEntry{id: "scratch:" + k.ext, label: k.name, detail: "scratch_N" + k.ext}
		if k.ext == u.lastScratchExt {
			e.detail = "last used"
			selected = i
		}
		entries = append(entries, e)
	}
	u.popup = popupState{kind: popupScratch, entries: entries, selected: selected}
}

func (u *UI) layoutScratchPicker(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	n := len(p.entries)
	pick := func() {
		if p.selected < 0 || p.selected >= n {
			return
		}
		ext := scratchKinds[p.selected].ext
		u.lastScratchExt = ext
		u.popup = popupState{}
		u.sink.Push(core.NewScratch{Ext: ext})
		u.focusArea = areaPane
		u.refocus = true
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameReturn},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.escape()
			return
		case key.NameDownArrow:
			p.selected = (p.selected + 1) % n
		case key.NameUpArrow:
			p.selected = (p.selected - 1 + n) % n
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.clicks) < n {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range p.entries {
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			pick()
			return
		}
	}
	u.overlay(gtx, layout.N, 120, 320, "popup:scratch", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.popupColumn(gtx, "scratch:", "New scratch file · language", idx)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "saved in bento's scratches folder, shared by every space · ↩ creates · Esc closes").Layout)
			}),
		)
	})
}

func (u *UI) scratches() []string {
	s, ok := u.editorSrc.(interface{ Scratches() []string })
	if !ok {
		return nil
	}
	return s.Scratches()
}

func (u *UI) scratchRows(rows []treeRow) []treeRow {
	if u.editorSrc == nil {
		return rows
	}
	files := u.scratches()
	if len(files) == 0 {
		return rows
	}
	rows = append(rows, treeRow{scratchHead: true})
	if !u.scratchesOpen {
		return rows
	}
	for _, p := range files {
		rows = append(rows, treeRow{scratch: p})
	}
	return rows
}

func (v *spacesView) layoutScratchRow(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	if r.scratchHead {
		st := u.row("scratches")
		if st.click.Clicked(gtx) {
			u.scratchesOpen = !u.scratchesOpen
		}
		return u.clickRowIn(gtx, &st.click, "scratches", false, areaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ic := u.icons.collapsed
				if u.scratchesOpen {
					ic = u.icons.expanded
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.edit, theme.IconInline, theme.TextDim)
					}),
					hspace(theme.PadSmall+2),
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.TextDim, "Scratches").Layout),
				)
			})
		})
	}
	p := r.scratch
	st := u.row(core.ID("scratch:" + p))
	wt, hasWT := u.state.ActiveWorktree()
	for {
		_, ok := st.click.Update(gtx)
		if !ok {
			break
		}
		if !hasWT {
			continue
		}
		u.spacesSelFile = "scratch:" + p
		u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: p, Scratch: true, Pin: true})
		if u.clickCount(gtx, "scratch:"+p) >= 2 {
			u.focusArea = areaPane
			u.refocus = true
		} else {
			u.focusToolWindow(gtx, twSpaces)
		}
	}
	selected := u.spacesSelFile == "scratch:"+p
	open := false
	if hasWT {
		for _, t := range u.state.EditorTabs(wt.ID) {
			if t.Active().Path == p {
				open = true
			}
		}
	}
	return u.clickRowIn(gtx, &st.click, "scratch:"+path.Base(p), selected, areaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.Indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.fileIcon("scratch:"+path.Base(p), p, theme.IconInline)),
				hspace(theme.PadSmall+2),
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, path.Base(p)).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !open {
						return layout.Dimensions{}
					}
					return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "open").Layout(gtx)
				}),
			)
		})
	})
}
