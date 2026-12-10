package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (v *TermPane) takesWholeTerminal(u *WindowView, st *TermTag) bool {
	if !st.altScreen {
		return false
	}
	id := v.paneOf(st)
	if id == core.CallerConcierge {
		return false
	}
	_, _, pane, ok := u.State().Pane(id)
	return !ok || pane.Kind != core.PaneAgent && pane.AgentID == ""
}

func (v *TermPane) FullScreenHasKeys(u *WindowView, gtx layout.Context) bool {
	for _, st := range v.Tags {
		if st.altScreen && gtx.Source.Focused(&st.Tag) {
			return v.takesWholeTerminal(u, st)
		}
	}
	return false
}
