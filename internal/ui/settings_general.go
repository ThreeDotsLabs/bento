package ui

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) generalPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	for i, z := range zoomSteps {
		if s.zoomBtns[i].Clicked(gtx) {
			s.zoom = z
		}
	}
	for i, p := range pauseSteps {
		if s.sendPauseBtns[i].Clicked(gtx) {
			s.sendPause = p
		}
		if s.workingPauseBtns[i].Clicked(gtx) {
			s.workingPause = p
		}
	}
	b := u.newRows(pageGeneral)
	u.generalRows(b)
	return u.layoutRows(gtx, b)
}

var zoomSteps = func() []int {
	var out []int
	for z := core.MinInterfaceZoom; z <= core.MaxInterfaceZoom; z += core.InterfaceZoomStep {
		out = append(out, z)
	}
	return out
}()

func (u *UI) zoomRow(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	btns := make([]*widget.Clickable, len(zoomSteps))
	labels, ids := make([]string, len(zoomSteps)), make([]string, len(zoomSteps))
	on := -1
	for i, z := range zoomSteps {
		btns[i], ids[i] = &s.zoomBtns[i], strconv.Itoa(z)
		labels[i] = ids[i] + "%"
		if z == s.zoom {
			on = i
		}
	}
	return u.segmented(gtx, "settings:zoom", btns, labels, ids, on)
}

var pauseSteps = func() []time.Duration {
	var out []time.Duration
	for p := time.Duration(0); p <= core.MaxSendPause; p += core.SendPauseStep {
		out = append(out, p)
	}
	return out
}()

func (u *UI) pauseRow(id string, btns []widget.Clickable, staged time.Duration) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ptrs := make([]*widget.Clickable, len(pauseSteps))
		labels, ids := make([]string, len(pauseSteps)), make([]string, len(pauseSteps))
		on := -1
		for i, p := range pauseSteps {
			ptrs[i], ids[i] = &btns[i], strconv.Itoa(int(p/time.Millisecond))
			labels[i] = strconv.FormatFloat(p.Seconds(), 'f', -1, 64) + " s"
			if p == staged {
				on = i
			}
		}
		return u.segmented(gtx, id, ptrs, labels, ids, on)
	}
}

func zoomNote(in, out, reset string) string {
	s := "Every text, row and icon of the window at once. The window takes the size as you pick it."
	if in != "" && out != "" {
		s += " " + in + " and " + out + " step it without opening Settings"
		if reset != "" {
			s += ", " + reset + " goes back to 100%"
		}
		s += "."
	}
	return s
}

func (u *UI) generalRows(b *pageRows) {
	s := &u.settings
	b.section("appearance", "Appearance")
	b.note("Auto follows macOS (System Settings › Appearance) and switches while bento runs.")
	b.widget(12, u.appearanceTiles)
	b.entry("settings:appearance:"+core.AppearanceAuto, "Auto, Light or Dark")

	b.section("font", "Interface font")
	b.note("The typeface of menus, tabs and dialogs. Both are bundled, nothing needs installing; terminals and code keep theirs (Settings › Terminal).")
	b.widget(12, u.uiFontRadios)
	var faces []string
	for _, tf := range theme.UIFamilies {
		faces = append(faces, string(tf))
	}
	b.entry("", strings.Join(faces, " or "))

	b.section("zoom", "Interface zoom")
	b.note(zoomNote(u.hint(keymap.ZoomInterfaceIn), u.hint(keymap.ZoomInterfaceOut), u.hint(keymap.ZoomInterfaceReset)))
	b.widget(12, u.zoomRow)
	b.entry("settings:zoom:100", "Size of the whole window, in percent")

	b.section("tabs", "Tabs")
	b.note("Closing a tab keeps its process for a while: Undo brings the tab back as it was. Off kills it at once; ⌘E can still resume an agent's session.")
	b.lead("Keep a closed tab's process for")
	b.widget(2, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.radio("settings:close-grace:off", &s.closeGrace, "off", "Off")),
			hspace(12),
			layout.Rigid(u.radio("settings:close-grace:10", &s.closeGrace, "10", "10 seconds")),
			hspace(12),
			layout.Rigid(u.radio("settings:close-grace:60", &s.closeGrace, "60", "1 minute")),
			hspace(12),
			layout.Rigid(u.radio("settings:close-grace:300", &s.closeGrace, "300", "5 minutes")),
		)
	})
	b.check("settings:clean-exit-close", &s.cleanExitClose, "Close the tab when its program exits cleanly (/exit, Ctrl-D, exit)")
	b.check("settings:close-interrupt", &s.closeInterrupt, "Stop a working agent when its tab closes (Esc); off, it works on until the grace ends")
	b.check("settings:fixed-shell-titles", &s.fixedShell, "Name shell tabs after the shell (zsh), not the running command")
	b.check("settings:fixed-agent-titles", &s.fixedAgent, "Name agent tabs after the agent (claude, codex), not the session")

	b.section("restart", "Agents after a restart")
	b.note("Quitting bento ends every agent's process. Each session is resumed at the next start and waits at its prompt, but a turn that was running is gone.")
	b.lead("An agent that was working when bento quit")
	b.radio("settings:after-restart:mark", &s.afterRestart, "mark", "Is marked Interrupted and waits for Resume")
	b.radio("settings:after-restart:resume", &s.afterRestart, "resume", "Is resumed at once (types the prompt below without asking)")
	b.radio("settings:after-restart:idle", &s.afterRestart, "idle", "Comes back idle, with no mark")
	b.field("settings:resume-prompt", "Resume prompt, typed into the session as you would type it", &s.resumePrompt, core.DefaultResumePrompt)

	b.section("overview", "Overview")
	b.note("After a send in the Overview the card stays a moment, fading, so you can type more: a key or a click in it keeps it. 0 s: it leaves at once.")
	b.lead("Card stays after a send")
	b.widget(2, u.pauseRow("settings:send-pause", s.sendPauseBtns, s.sendPause))
	b.lead("…when the agent is working (Claude queues it)")
	b.widget(2, u.pauseRow("settings:working-pause", s.workingPauseBtns, s.workingPause))
	b.entry("settings:send-pause:1000", "How long the Overview's card stays after a send")
	b.widget(12, layout.Spacer{}.Layout)
}
