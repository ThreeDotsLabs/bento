package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) mcpAskAnsweredOf(pane core.ID) (core.MCPAsk, bool) {
	x, ok := u.state.MCPAskAnsweredOf(pane, u.now)
	if ok {
		u.wakeAt(x.Until)
	}
	return x, ok
}

func (u *UI) mcpAskBar(pane core.Pane) slotView {
	id := "mcp-ask-bar:" + string(pane.ID)
	v := slotView{strip: id, accent: theme.BorderLight, icon: u.icons.info, iconInk: theme.TextDim, textID: id, ink: theme.Text}
	if x, ok := u.mcpAskAnsweredOf(pane.ID); ok {
		v.text, v.note = x.Answered, core.MCPServerWords(x.Server)+" · "+x.Tool
	}
	return v
}
