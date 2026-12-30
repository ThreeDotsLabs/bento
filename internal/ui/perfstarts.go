package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) perfSandboxSpeed(gtx layout.Context, v *settingsview.PerfView) layout.Dimensions {
	if !u.AnySandbox() {
		return layout.Dimensions{}
	}
	if v.Sandboxes.Clicked(gtx) {
		if !v.InTab {
			u.CloseDialog()
		}
		u.OpenSandboxes(u.SandboxesSpaceFor(u.state.ActiveSpaceID))
	}
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Speed on this Mac").Layout),
			kit.Hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.SpeedSummary())
				l.MaxLines = 0
				return u.Area("perf-sandbox-speed", l.Layout)(gtx)
			}),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, &v.Sandboxes, "btn:perf-sandboxes", "Measure on the Sandboxes page ›")
			}),
		)
	})
}

func (u *UI) perfStarts(gtx layout.Context, v *settingsview.PerfView, store *perf.Store) layout.Dimensions {
	starts := store.Starts()
	if len(starts) == 0 {
		return layout.Dimensions{}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.perfSection(gtx, "Sandbox starts", "every step from the click to an agent that can work; open a row for its steps")
		}),
		kit.Vspace(6),
	}
	for i, st := range starts {
		if i >= 12 {
			break
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.perfStartRow(gtx, v, st)
		}))
	}
	children = append(children, kit.Vspace(14))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) perfStartRow(gtx layout.Context, v *settingsview.PerfView, st perf.StartTrace) layout.Dimensions {
	id := "start:" + st.Pane + ":" + st.Start.Format(time.RFC3339Nano)
	click := v.Row(id)
	if click.Clicked(gtx) {
		v.Expanded[id] = !v.Expanded[id]
	}
	total := st.Duration(gtx.Now)
	totalColour := theme.Text
	state := ""
	switch {
	case st.End.IsZero():
		state, totalColour = "starting…", theme.Accent
	case st.Err != "":
		state, totalColour = st.Err, theme.Danger
	}
	slowest := ""
	if s, ok := st.Slowest(); ok {
		slowest = fmt.Sprintf("slowest: %s %s", s.Name, perfSeconds(s.End.Sub(s.Start)))
	}
	where := st.Worktree
	if where == "" {
		where = st.Space
	}
	head := u.ClickRow(gtx, click, "perf:"+id, v.Expanded[id], theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, st.Start.Format("15:04:05")).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.Digits(theme.FontUIBold), theme.TextSizeSmall, totalColour, perfSeconds(total)).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, where+" · "+st.Kind).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, slowest).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, perfStartContext(st)).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, totalColour, state).Layout),
		)
	})
	if !v.Expanded[id] {
		return head
	}
	chart := v.StartChart(id, st, gtx.Now)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return head }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Top: 6, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return chart.Layout(&u.SettingsView, gtx)
			})
		}),
	)
}

func perfStartContext(st perf.StartTrace) string {
	out := st.Engine
	if st.MacCPU > 0 {
		out += fmt.Sprintf(" · Mac %s", perfPercent(st.MacCPU))
	}
	if st.VMCPU > 0 {
		out += fmt.Sprintf(" · VM %s", perfPercent(st.VMCPU))
	}
	if st.Alongside > 0 {
		out += " · " + kit.Plural(st.Alongside, "other start under way", "other starts under way")
	}
	if st.Pressure == "warn" || st.Pressure == "critical" {
		out += " · memory short"
	}
	return out
}
