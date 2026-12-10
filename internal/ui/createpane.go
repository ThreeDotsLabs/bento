package ui

import (
	"image"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type createPane struct {
	tag   int
	shown core.ID
	typed map[string]string
}

func createTypedKey(space core.ID, branch string) string { return string(space) + "\x00" + branch }

func (u *UI) layoutCreateList(gtx layout.Context) (layout.Dimensions, bool) {
	f, n, ok := u.state.CreationInFront()
	if !ok {
		return layout.Dimensions{}, false
	}
	cp := &u.createPane
	if cp.typed == nil {
		cp.typed = map[string]string{}
	}
	k := createTypedKey(f.SpaceID, f.Branch)
	if cp.shown != n.ID && u.Modal() == "" {
		cp.shown = n.ID
		u.focusArea = uiview.AreaPane
		gtx.Execute(key.FocusCmd{Tag: &cp.tag})
	}
	running := n.Progress != nil && n.Progress.Running
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &cp.tag},
			key.Filter{Focus: &cp.tag, Name: key.NameReturn},
			key.Filter{Focus: &cp.tag, Name: key.NameEnter},
			key.Filter{Focus: &cp.tag, Name: key.NameDeleteBackward},
			pointer.Filter{Target: &cp.tag, Kinds: pointer.Press},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case pointer.Event:
			gtx.Execute(key.FocusCmd{Tag: &cp.tag})
		case key.EditEvent:
			if running {
				cp.typed[k] += e.Text
			}
		case key.Event:
			if e.State != key.Press || !running {
				continue
			}
			switch e.Name {
			case key.NameReturn, key.NameEnter:
				cp.typed[k] += "\r"
			case key.NameDeleteBackward:
				if s := cp.typed[k]; s != "" {
					_, size := utf8.DecodeLastRuneInString(s)
					cp.typed[k] = s[:len(s)-size]
				}
			}
		}
	}
	size := gtx.Constraints.Max
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &cp.tag)
	kit.SemanticArea(gtx, "create-pane:"+string(n.ID))
	area.Pop()
	top := gtx.Dp(windowview.SlotHeight) + 1
	off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-top, 0)))
	u.SettingsView.CreateList(lgtx, f, n, cp.typed[k])
	off.Pop()
	return layout.Dimensions{Size: size}, true
}

func (u *UI) TakeCreateTyped(pane core.ID) string {
	sp, wt, p, ok := u.state.Pane(pane)
	if !ok || p.Creation == nil || u.createPane.typed == nil {
		return ""
	}
	k := createTypedKey(sp.ID, wt.Branch)
	typed := u.createPane.typed[k]
	delete(u.createPane.typed, k)
	return typed
}
