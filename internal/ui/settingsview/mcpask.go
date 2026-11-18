package settingsview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) McpAskAnsweredOf(pane core.ID) (core.MCPAsk, bool) {
	x, ok := u.State().MCPAskAnsweredOf(pane, u.Now())
	if ok {
		u.WakeAt(x.Until)
	}
	return x, ok
}

func (u *SettingsView) McpAskBar(pane core.Pane) uiview.SlotView {
	id := "mcp-ask-bar:" + string(pane.ID)
	v := uiview.SlotView{Strip: id, Accent: theme.BorderLight, Icon: u.Icons().Info, IconInk: theme.TextDim, TextID: id, Ink: theme.Text}
	if x, ok := u.McpAskAnsweredOf(pane.ID); ok {
		v.Text, v.Note = x.Answered, core.MCPServerWords(x.Server)+" · "+x.Tool
	}
	return v
}
