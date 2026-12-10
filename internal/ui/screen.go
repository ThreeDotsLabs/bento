package ui

import (
	"fmt"
	"image"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var dialogNames = map[uiview.DialogKind]string{
	uiview.DialogNewSpace:       "New Space",
	uiview.DialogSpaceSettings:  "Space Settings",
	uiview.DialogConfirm:        "Confirm",
	uiview.DialogSettings:       "Settings",
	uiview.DialogCreatePR:       "Create Pull Request",
	uiview.DialogGitHubLogin:    "GitHub Sign-In",
	uiview.DialogMark:           "Mark Files",
	uiview.DialogSandboxPlan:    "Sandbox Commands",
	uiview.DialogMCPCalls:       "MCP Calls",
	uiview.DialogSandboxCompare: "Compare Sandbox Types",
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

func (u *UI) PointerPlace() string {
	if u.dialog != nil && u.dialog.kind != uiview.DialogNone {
		if name, ok := dialogNames[u.dialog.kind]; ok {
			return name
		}
		return "dialog"
	}
	p := u.PointerAt.Round()
	for i := range u.sides {
		s := &u.sides[i]
		if !p.In(s.colAt) {
			continue
		}
		id := s.topWin
		if s.botWin != uiview.TwNone && (id == uiview.TwNone || p.Y >= s.splitY) {
			id = s.botWin
		}
		if id == uiview.TwNone {
			return "column"
		}
		return toolWindows[id].title
	}
	for _, k := range [2]dock{dockBottomLeft, dockBottomRight} {
		if id := u.inDock(k); id != uiview.TwNone && p.In(u.plan.dock[k].Add(image.Pt(0, u.bodyTop))) {
			return toolWindows[id].title
		}
	}
	if u.OverviewOpen() {
		return "Overview"
	}
	return "tab"
}
