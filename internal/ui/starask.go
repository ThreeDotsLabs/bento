package ui

import (
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const starAskStill = 3 * time.Second

func (u *UI) bringStarAsk(gtx layout.Context) {
	if u.state.StarOffer == nil || u.state.DemoPlaying {
		return
	}
	if still := u.HandsAt().Add(starAskStill); gtx.Now.Before(still) {
		u.WakeAt(still)
		return
	}
	if u.Buttons() != 0 || u.AnyMenuOpen() || u.Modal() != "" || len(u.state.Notices) > 0 {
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
	u.sink.Push(core.ShowStarAsk{})
}

func (u *UI) StarBento() { u.sink.Push(core.AskForStar{}) }
