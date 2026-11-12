package ui

import (
	"fmt"
	"strings"
)

var dialogNames = map[dialogKind]string{
	dialogNewSpace:      "New Space",
	dialogSpaceSettings: "Space Settings",
	dialogConfirm:       "Confirm",
	dialogSettings:      "Settings",
	dialogCreatePR:      "Create Pull Request",
	dialogGitHubLogin:   "GitHub Sign-In",
	dialogMark:          "Mark Files",
	dialogSandboxPlan:   "Sandbox Commands",
	dialogMCPCalls:      "MCP Calls",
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
	for id := twSpaces; id < twCount; id++ {
		if u.docks.shown(id) {
			parts = append(parts, toolWindows[id].title)
		}
	}
	if u.dialog != nil && u.dialog.kind != dialogNone {
		name := dialogNames[u.dialog.kind]
		if u.dialog.kind == dialogSettings {
			name += " › " + settingsPageName(u.settings.page)
		}
		parts = append(parts, name)
	}
	for _, m := range u.menus {
		if m.area.Active() {
			parts = append(parts, "menu open")
			break
		}
	}
	parts = append(parts, fmt.Sprintf("window %d×%d", u.winSize.X, u.winSize.Y))
	return strings.Join(parts, " · ")
}

func settingsPageName(p settingsPage) string {
	for _, sp := range settingsPages {
		if sp.page == p {
			return sp.name
		}
	}
	return "?"
}
