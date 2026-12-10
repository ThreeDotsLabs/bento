package ui

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type renameState struct {
	kind      uiview.RenameKind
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
	u.askRefocus()
}

func (u *UI) StartRename(kind uiview.RenameKind, id core.ID, current string) {
	u.rename = renameState{kind: kind, id: id, selectAll: true, initial: current}
	u.rename.ed.SingleLine, u.rename.ed.Submit = true, true
	u.rename.ed.SetText(current)
}

func (r *renameState) active(kind uiview.RenameKind, id core.ID) bool {
	return r.kind == kind && r.id == id
}

func (r *renameState) update(u *UI, gtx layout.Context) {
	if r.kind == uiview.RenameNone {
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
	case uiview.RenameSpace:
		u.sink.Push(core.RenameSpace{ID: r.id, Name: text})
	case uiview.RenameTab:
		u.sink.Push(core.RenameTab{ID: r.id, Title: text})
	case uiview.RenamePane:
		u.sink.Push(core.RenamePane{ID: r.id, Name: text})
	case uiview.RenameFile:
		if u.fileRenameError(r.id, text) != "" {
			return false
		}
		u.commitFileRename(r.id, text)
	case uiview.RenameWorktree:
		if u.worktreeRenameError(r.id, text) != "" {
			return false
		}
		u.sink.Push(core.RenameWorktree{ID: r.id, Name: text})
	case uiview.RenameProfile:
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
	h, lead := gtx.Dp(theme.ControlBarH), gtx.Dp(fieldLead)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-lead, 0)
	gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, gtx.Dp(180))
	border, wrong := theme.Accent, ""
	switch r.kind {
	case uiview.RenameFile:
		wrong = u.fileRenameError(r.id, strings.TrimSpace(r.ed.Text()))
	case uiview.RenameWorktree:
		wrong = u.worktreeRenameError(r.id, strings.TrimSpace(r.ed.Text()))
	}
	if wrong != "" {
		border = theme.Danger
	}
	m := op.Record(gtx.Ops)
	words := layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		es := u.Editor(&r.ed, "")
		es.Font = theme.FontUI
		es.TextSize = theme.TextSize
		es.Color = theme.Text
		es.SelectionColor = theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
	text := m.Stop()
	dims := layout.Dimensions{Size: image.Pt(words.Size.X+lead, h), Baseline: words.Baseline}
	face := image.Rect(-lead, 0, words.Size.X+lead, h)
	{
		t := op.Offset(face.Min).Push(gtx.Ops)
		u.FieldFace(gtx, face.Size(), border)
		t.Pop()
	}
	if wrong != "" {
		u.TooltipBox(gtx, "rename:error", dims.Size, kit.TipBelow, 320, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, wrong).Layout)
	}
	defer clip.Rect(face).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &r.inside)
	text.Add(gtx.Ops)
	return dims
}

const fieldLead unit.Dp = 6

func (u *UI) StartWorktreeRename(sp core.Space, wt core.Worktree) {
	if wt.Removing || wt.Gone || core.RenameWorktreeOff(sp, wt) != "" {
		return
	}
	u.StartRename(uiview.RenameWorktree, wt.ID, wt.DisplayName())
}

func (u *UI) worktreeRenameError(id core.ID, name string) string {
	sp, ok := u.state.SpaceOfWorktree(id)
	if !ok {
		return ""
	}
	return core.WorktreeNameTaken(sp, id, name)
}
