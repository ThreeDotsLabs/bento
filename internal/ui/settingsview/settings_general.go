package settingsview

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) generalPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageGeneral)
	u.generalRows(b)
	return u.LayoutRows(gtx, b)
}

var zoomSteps = func() []int {
	var out []int
	for z := core.MinInterfaceZoom; z <= core.MaxInterfaceZoom; z += core.InterfaceZoomStep {
		out = append(out, z)
	}
	return out
}()

func (u *SettingsView) generalRows(b *PageRows) {
	s := &u.Settings
	b.Group("look", "Look", nil)
	b.Row(u.macRow("appearance", LookRow{ID: "settings:appearance", Label: "Appearance", Control: u.AppearanceTiles}),
		"Auto follows macOS appearance.")
	var faces, ids []string
	for _, tf := range theme.UIFamilies {
		faces = append(faces, string(tf))
		ids = append(ids, strings.ToLower(strings.ReplaceAll(string(tf), " ", "-")))
	}
	font := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, f := range faces {
			if s.UiFont.Value == f {
				on = i
			}
		}
		return u.LookTrack(gtx, "settings:ui-font", ids, faces, on, kit.ArrowChooses, func(i int) { s.UiFont.Value = faces[i] })
	}
	b.Row(u.macRow("interface.font", LookRow{ID: "settings:ui-font", Label: "Interface font", Control: font}),
		"Typeface for menus, tabs, and dialogs. Terminals and editors use Settings › Terminal.")
	b.Row(u.macRow("interface.zoom", LookRow{ID: "settings:zoom", Label: "Interface zoom", Control: u.zoomPopUp, Line: zoomLine(u.Hint(keymap.ZoomInterfaceIn), u.Hint(keymap.ZoomInterfaceOut), u.Hint(keymap.ZoomInterfaceReset))}),
		"Scales the entire interface.")
	b.Row(u.macRow("interface.share_feedback", LookRow{ID: "settings:share-feedback-icon", Label: "Share Feedback in the title bar", Control: u.boolSwitch("settings:share-feedback-icon", &s.feedbackIcon),
		Line: u.State().FeedbackIconLine()}),
		"Share Feedback creates a GitHub issue for bento's maintainers; also available from Help and Search.")
	b.Row(LookRow{ID: "settings:sidebar", Label: "In the sidebars", Control: u.sidebarTicks}, sidebarHelp)
	for _, w := range core.SidebarOrder() {
		b.Found("settings:sidebar:"+w.Key, w.Title+" in the sidebar", sidebarHelp)
	}

	b.Group("tabs", "Tabs", nil)
	b.Row(u.macRow("tabs.close_grace", LookRow{ID: "settings:close-grace", Label: "Keep a closed tab's process",
		Control: u.enumTrack("settings:close-grace", &s.closeGrace, []string{"off", "10", "60", "300"}, []string{"Off", "10 s", "1 min", "5 min"}),
		Line:    "Undo brings a closed tab back while its process is kept."}),
		"When off, closing a tab stops its process immediately; "+u.Hint(keymap.RecentTabs)+" can still resume agent sessions.")
	b.Row(u.macRow("tabs.close_on_clean_exit", LookRow{ID: "settings:clean-exit-close", Label: "Close a tab when its program exits cleanly", Control: u.boolSwitch("settings:clean-exit-close", &s.cleanExitClose)}),
		"/exit, Ctrl-D, exit.")
	b.Row(u.macRow("tabs.shell_titles", LookRow{ID: "settings:fixed-shell-titles", Label: "Name shell tabs after the shell", Control: u.boolSwitch("settings:fixed-shell-titles", &s.fixedShell)}),
		"Shows the shell name (e.g., zsh) instead of the running command.")
}

func (u *SettingsView) zoomPopUp(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	items := make([]popItem, len(zoomSteps))
	on := -1
	for i, z := range zoomSteps {
		items[i] = popItem{id: strconv.Itoa(z), words: strconv.Itoa(z) + "%"}
		if z == s.zoom {
			on = i
		}
	}
	return u.choicePopUp("settings:zoom", items, on, func(i int) { s.zoom = zoomSteps[i] })(gtx)
}

func zoomLine(in, out, reset string) string {
	if in == "" || out == "" {
		return ""
	}
	s := in + " and " + out + " step it from anywhere"
	if reset != "" {
		s += "; " + reset + " goes back to 100%"
	}
	return s + "."
}
