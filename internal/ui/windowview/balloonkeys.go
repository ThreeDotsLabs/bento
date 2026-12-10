package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) AskHasKeys(gtx layout.Context, pane core.ID) bool {
	home := uiview.PromptHomeOf(pane)
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || len(w.Items) == 0 || w.Folded {
		return false
	}
	if gtx.Focused(&w.keysTag) || w.tabOn {
		return true
	}
	return w.frontItem().Kind == uiview.SlotPrompt && gtx.Focused(&u.PromptStateOf(pane, home).Tag)
}
