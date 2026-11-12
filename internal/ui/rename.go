package ui

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type renameKind int

const (
	renameNone renameKind = iota
	renameSpace
	renameTab
	renamePane
	renameFile
	renameProfile
)

type renameState struct {
	kind      renameKind
	id        core.ID
	ed        widget.Editor
	focused   bool
	selectAll bool
	selectTo  int
	host      string
	initial   string
	inside    int
	drawn     bool
	age       int
	hadFocus  bool
}

func (u *UI) endRename() {
	u.rename = renameState{}
	u.refocus = true
}

func (u *UI) startRename(kind renameKind, id core.ID, current string) {
	u.rename = renameState{kind: kind, id: id, selectAll: true, initial: current}
	u.rename.ed.SingleLine, u.rename.ed.Submit = true, true
	u.rename.ed.SetText(current)
}

func (r *renameState) active(kind renameKind, id core.ID) bool {
	return r.kind == kind && r.id == id
}

func (r *renameState) update(u *UI, gtx layout.Context) {
	if r.kind == renameNone {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &r.ed, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.endRename()
			return
		}
	}
	for {
		ev, ok := r.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if !r.commit(u, false) {
				continue
			}
			u.endRename()
			return
		}
	}
	if r.left(u, gtx) {
		r.commit(u, true)
		u.endRename()
	}
}

func (r *renameState) left(u *UI, gtx layout.Context) bool {
	inside := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &r.inside, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			inside = true
		}
	}
	r.age++
	focused := gtx.Focused(&r.ed)
	switch {
	case u.pressAt.Equal(gtx.Now) && !inside:
		return true
	case r.hadFocus && !focused:
		return true
	case r.age > 1 && !r.drawn:
		return true
	}
	r.hadFocus = r.hadFocus || focused
	r.drawn = false
	return false
}

func (r *renameState) commit(u *UI, changed bool) bool {
	text := strings.TrimSpace(r.ed.Text())
	if text == "" || changed && text == strings.TrimSpace(r.initial) {
		return true
	}
	switch r.kind {
	case renameSpace:
		u.sink.Push(core.RenameSpace{ID: r.id, Name: text})
	case renameTab:
		u.sink.Push(core.RenameTab{ID: r.id, Title: text})
	case renamePane:
		u.sink.Push(core.RenamePane{ID: r.id, Name: text})
	case renameFile:
		if u.fileRenameError(r.id, text) != "" {
			return false
		}
		u.commitFileRename(r.id, text)
	case renameProfile:
		u.commitComposeProfile(r.id, text)
	}
	return true
}

func (r *renameState) editor(u *UI, gtx layout.Context, id string) layout.Dimensions {
	switch {
	case !r.focused:
		r.focused = true
		gtx.Execute(key.FocusCmd{Tag: &r.ed})
	case r.selectAll:
		r.selectAll = false
		end := r.ed.Len()
		if r.selectTo > 0 {
			end = r.selectTo
		}
		r.ed.SetCaret(end, 0)
	}
	r.drawn = true
	h := gtx.Dp(22)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, gtx.Dp(180))
	border, wrong := theme.Accent, ""
	if r.kind == renameFile {
		if wrong = u.fileRenameError(r.id, strings.TrimSpace(r.ed.Text())); wrong != "" {
			border = theme.Danger
		}
	}
	m := op.Record(gtx.Ops)
	dims := u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		es := u.editor(&r.ed, "")
		es.Font = theme.FontUI
		es.TextSize = theme.TextSize
		es.Color = theme.Text
		es.SelectionColor = theme.TextSelection
		return u.area(id, es.Layout)(gtx)
	})
	box := m.Stop()
	if wrong != "" {
		u.tooltipBox(gtx, "rename:error", dims.Size, tipBelow, 320, u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, wrong).Layout)
	}
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &r.inside)
	box.Add(gtx.Ops)
	return dims
}
