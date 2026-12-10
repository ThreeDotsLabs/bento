package codeview

import (
	"path"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type arrival struct {
	on    bool
	fresh bool
}

func (v *DiffPane) Arrive() {
	v.ed().arrive = arrival{on: true, fresh: true}
}

func (v *DiffPane) arriveCaret(u *CodeView, gtx layout.Context) {
	e := v.ed()
	if !e.arrive.on {
		return
	}
	fresh := e.arrive.fresh
	e.arrive.fresh = false
	switch {
	case !v.editable(u) || u.FocusArea() != uiview.AreaPane:
		e.arrive = arrival{}
	case !gtx.Source.Focused(u.RootFocusTag()):
		if !fresh {
			e.arrive = arrival{}
		}
	case !e.ready():
	default:
		e.arrive = arrival{}
		st := e.St
		if !e.placed {
			line, ok := v.firstChangedLine()
			if !ok {
				return
			}
			st.setSelections([]buffer.Selection{buffer.Caret(buffer.Pos{Line: line})})
			e.placed = true
		}
		st.lastInput = gtx.Now
		e.reveal = true
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	}
}

func (v *DiffPane) firstChangedLine() (int, bool) {
	e := v.ed()
	first, removed := -1, false
	for _, r := range v.Rows {
		if l, _ := r.LineOn(core.SideOld, v.Unified); l != nil && l.Kind == gitdiff.Removed {
			removed = true
		}
		l, _ := r.LineOn(core.SideNew, v.Unified)
		if !e.takes(core.SideNew, l) {
			continue
		}
		if l.Kind == gitdiff.AddedLine || removed {
			return l.NewNo - 1, true
		}
		if first < 0 {
			first = l.NewNo - 1
		}
	}
	return first, first >= 0
}

func (v *DiffPane) TakesTyping(u *CodeView) (file string, ok bool) {
	st := v.ed().St
	if st == nil || !st.Focused || !v.editable(u) || u.FocusArea() != uiview.AreaPane {
		return "", false
	}
	return path.Base(st.Path), true
}
