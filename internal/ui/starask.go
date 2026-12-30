package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) bringStarAsk(gtx layout.Context) {
	if u.state.StarOffer == nil || !u.suggestionMoment(gtx, core.SuggestStarAsk) {
		return
	}
	if n, _ := u.state.NeedsYouCount(); n > 0 {
		return
	}
	if tab, ok := u.state.ActiveTab(); ok {
		for i := range tab.Panes {
			if ag, ok := u.state.AgentForPane(tab.Panes[i].ID); ok && ag.Status == core.Working {
				return
			}
		}
	}
	u.suggestSent = gtx.Now
	u.sink.Push(core.ShowStarAsk{})
}

func (u *UI) StarBento() { u.sink.Push(core.AskForStar{}) }
