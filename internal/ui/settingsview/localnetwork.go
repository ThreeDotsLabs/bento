package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) LocalNetwork(id string, t remenv.Target, words string, again *widget.Clickable) layout.Widget {
	says, open := u.LocalNetworkParts(id, t, words)
	if open == nil {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		buttons := []layout.FlexChild{layout.Rigid(open)}
		if again != nil {
			buttons = append(buttons, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, again, "btn:remenv-local-network-again:"+id, "Try Again", false)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("remenv-local-network:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, says)
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				return l.Layout(gtx)
			})),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, buttons...)
			}),
		)
	}
}

func (u *SettingsView) LocalNetworkParts(id string, t remenv.Target, words string) (string, layout.Widget) {
	addr, ok := remenv.LocalNetworkBlocked(u.State().LocalOS, t, words)
	if !ok {
		return "", nil
	}
	if u.localNet == nil {
		u.localNet = map[string]*widget.Clickable{}
	}
	open := u.localNet[id]
	if open == nil {
		open = new(widget.Clickable)
		u.localNet[id] = open
	}
	return remenv.LocalNetworkWords(addr), func(gtx layout.Context) layout.Dimensions {
		if open.Clicked(gtx) {
			u.Sink().Push(core.OpenLocalNetworkSettings{})
		}
		return u.Button(gtx, open, "btn:remenv-local-network:"+id, "Open Local Network Settings", false)
	}
}
