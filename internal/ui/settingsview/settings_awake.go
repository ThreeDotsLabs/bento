package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type awakeSwitches struct{ on, battery, lid, waiting, display widget.Bool }

func (s *awakeSwitches) load(c core.ComputerAwakeSettings) {
	s.on.Value, s.battery.Value, s.lid.Value, s.waiting.Value, s.display.Value = c.On, c.Battery, !c.LidOff, c.Waiting, c.Display
}

func (s *awakeSwitches) command(c core.ComputerAwakeSettings) (out core.SetComputerAwake, changed bool) {
	for _, f := range []struct {
		now, was bool
		to       **bool
	}{
		{s.on.Value, c.On, &out.On}, {s.battery.Value, c.Battery, &out.Battery}, {s.lid.Value, !c.LidOff, &out.Lid},
		{s.waiting.Value, c.Waiting, &out.Waiting}, {s.display.Value, c.Display, &out.Display},
	} {
		if f.now != f.was {
			*f.to, changed = &f.now, true
		}
	}
	return out, changed
}

func (u *SettingsView) awakeRows(b *PageRows) {
	state, s := u.State(), &u.Settings.awake
	st := state.ComputerAwake
	b.Group("computer-awake", "This Mac", nil)
	main := LookRow{ID: "settings:keep-awake", Label: core.ComputerAwakeLabel, Control: u.boolSwitch("settings:keep-awake", &s.on),
		Line: "The display can still turn off and lock. Quitting Bento ends it."}
	if cant := state.ComputerAwakeCant(); cant != "" {
		main.LineW = u.awakeLine(main.ID, cant, true)
	}
	b.Row(u.macRow("computer.keep_awake", main), main.Line)
	under := func(key, id, label string, v *widget.Bool, line string, amber, off bool) {
		r := LookRow{ID: id, Label: label, Indent: true, Control: u.boolSwitch(id, v)}
		if off || !s.on.Value {
			r.Grey = "Only while " + core.ComputerAwakeLabel + " is on."
			r.Tip = r.Grey
			if off {
				r.Tip = ""
			}
			on := r.Control
			r.Control = func(gtx layout.Context) layout.Dimensions { return on(gtx.Disabled()) }
		}
		r.LineW = u.awakeLine(id, line, amber)
		b.Row(u.macRow(key, r), line)
	}
	if st.Power.Battery || !st.Known {
		under("computer.awake_on_battery", "settings:awake-battery", "On battery too", &s.battery, "Until the battery is down to 20%.", false, false)
	}
	if st.Power.Lid || !st.Known {
		line, amber, off := state.ComputerAwakeLidLine()
		under("computer.awake_lid_closed", "settings:awake-lid", "Also with the lid closed", &s.lid, line, amber, off)
	}
	under("computer.awake_while_waiting", "settings:awake-waiting", "Also while an agent waits for you", &s.waiting, "", false, false)
	under("computer.keep_display_on", "settings:awake-display", "Keep the display on too", &s.display,
		"For when a locked screen stops an agent, like a password manager that locks its SSH agent. The screen won't lock by itself then.", false, false)
	words, amber := state.ComputerAwakeNowWords(u.Now())
	now := LookRow{ID: "settings:awake-now", Label: "Now", Says: words}
	if amber {
		ink := theme.Caution
		now.SaysInk = &ink
	}
	b.Row(now, "")
}

func (u *SettingsView) awakeLine(id, words string, amber bool) layout.Widget {
	if words == "" {
		return func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
	}
	ink := theme.TextDim
	if amber {
		ink = theme.Caution
	}
	return u.Area("setting-line:"+id, u.NoteColour(words, ink))
}
