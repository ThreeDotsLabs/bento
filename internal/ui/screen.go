package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var dialogNames = map[uiview.DialogKind]string{
	uiview.DialogNewSpace:      "New Space",
	uiview.DialogSpaceSettings: "Space Settings",
	uiview.DialogConfirm:       "Confirm",
	uiview.DialogSettings:      "Settings",
	uiview.DialogCreatePR:      "Create Pull Request",
	uiview.DialogGitHubLogin:   "GitHub Sign-In",
	uiview.DialogMark:          "Mark Files",
	uiview.DialogSandboxPlan:   "Sandbox Commands",
	uiview.DialogMCPCalls:      "MCP Calls",
}

func (u *UI) Screen() string {
	var parts []string
	if tab, ok := u.state.ActiveTab(); ok {
		kinds := make([]string, 0, len(tab.Panes))
		for _, p := range tab.Panes {
			kinds = append(kinds, string(p.Kind))
		}
		parts = append(parts, "tab "+strings.Join(kinds, "+"))
	}
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if u.docks.shown(id) {
			parts = append(parts, toolWindows[id].title)
		}
	}
	if u.dialog != nil && u.dialog.kind != uiview.DialogNone {
		name := dialogNames[u.dialog.kind]
		if u.dialog.kind == uiview.DialogSettings {
			name += " › " + settingsPageName(u.Settings.Page)
		}
		parts = append(parts, name)
	}
	for _, m := range u.openMenus {
		if m.Area.Active() {
			parts = append(parts, "menu open")
			break
		}
	}
	parts = append(parts, fmt.Sprintf("window %d×%d", u.WinSize.X, u.WinSize.Y))
	return strings.Join(parts, " · ")
}

func settingsPageName(p uiview.SettingsPage) string {
	for _, sp := range uiview.SettingsPages {
		if sp.Page == p {
			return sp.Name
		}
	}
	return "?"
}
