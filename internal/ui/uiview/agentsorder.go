package uiview

import (
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func AgentBranch(wt core.Worktree) string { return core.AgentBranch(wt) }

type HoverState struct {
	tag     int
	Inside  bool
	movedAt time.Time
}

func (h *HoverState) Layout(gtx layout.Context, w layout.Widget) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &h.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			h.Inside = e.Kind == pointer.Enter || e.Kind == pointer.Move
			if h.Inside {
				h.movedAt = gtx.Now
			}
		}
	}
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &h.tag)
	call.Add(gtx.Ops)
	return dims
}
