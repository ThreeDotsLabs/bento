package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	entries := make([]uiview.SwitcherEntry, 0, len(scratchKinds))
	selected := 0
	for i, k := range scratchKinds {
		e := uiview.SwitcherEntry{Id: "scratch:" + k.ext, Label: k.name, Detail: k.ext, File: "scratch" + k.ext}
		if k.ext == u.lastScratchExt {
			e.End = "last used"
			selected = i
		}
		entries = append(entries, e)
	}
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupScratch, Entries: entries, Selected: selected}}
}

func (u *UI) layoutScratchPicker(gtx layout.Context) {
	p := &u.popup
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	n := len(p.Entries)
	pick := func() {
		if p.Selected < 0 || p.Selected >= n {
			return
		}
		ext := scratchKinds[p.Selected].ext
		u.lastScratchExt = ext
		u.popup = popupState{}
		u.sink.Push(core.NewScratch{Ext: ext})
		u.focusArea = uiview.AreaPane
		u.askRefocus()
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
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
			u.Escape()
			return
		case key.NameDownArrow:
			p.Selected = (p.Selected + 1) % n
		case key.NameUpArrow:
			p.Selected = (p.Selected - 1 + n) % n
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range p.Entries {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			pick()
			return
		}
	}
	u.ListPopup(gtx, kit.ListPopup{
		ID:  "popup:scratch",
		Tag: &p.Tag,
		Head: func(gtx layout.Context) layout.Dimensions {
			return u.ListTitle(gtx, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "New scratch file").Layout)
		},
		Rows: func(gtx layout.Context) layout.Dimensions { return u.entryRows(gtx, "scratch:") },
		Foot: func(gtx layout.Context) layout.Dimensions {
			return u.ListFoot(gtx, "scratch", []kit.FootKey{kit.FootSays("bento keeps scratch files for every space, outside your repositories.")})
		},
	})
}

func (u *UI) scratches() []string {
	s, ok := u.editorSrc.(interface{ Scratches() []string })
	if !ok {
		return nil
	}
	return s.Scratches()
}

func (u *UI) ScratchRows(rows []uiview.TreeRow) []uiview.TreeRow {
	if u.editorSrc == nil {
		return rows
	}
	files := u.scratches()
	if len(files) == 0 {
		return rows
	}
	rows = append(rows, uiview.TreeRow{ScratchHead: true})
	if !u.scratchesOpen {
		return rows
	}
	for _, p := range files {
		rows = append(rows, uiview.TreeRow{Scratch: p})
	}
	return rows
}
