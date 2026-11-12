package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) perfSandboxSpeed(gtx layout.Context, v *perfView) layout.Dimensions {
	if !u.anySandbox() {
		return layout.Dimensions{}
	}
	if v.sandboxes.Clicked(gtx) {
		if !v.inTab {
			u.closeDialog()
		}
		u.openSandboxes(u.sandboxesSpaceFor(u.state.ActiveSpaceID))
	}
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Speed on this Mac").Layout),
			hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.speedSummary())
				l.MaxLines = 0
				return u.area("perf-sandbox-speed", l.Layout)(gtx)
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &v.sandboxes, "btn:perf-sandboxes", "Measure on the Sandboxes page…")
			}),
		)
	})
}

func (u *UI) perfStarts(gtx layout.Context, v *perfView, store *perf.Store) layout.Dimensions {
	starts := store.Starts()
	if len(starts) == 0 {
		return layout.Dimensions{}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.perfSection(gtx, "Sandbox starts", "every step from the click to an agent that can work; open a row for its steps")
		}),
		vspace(6),
	}
	for i, st := range starts {
		if i >= 12 {
			break
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.perfStartRow(gtx, v, st)
		}))
	}
	children = append(children, vspace(14))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) perfStartRow(gtx layout.Context, v *perfView, st perf.StartTrace) layout.Dimensions {
	id := "start:" + st.Pane + ":" + st.Start.Format(time.RFC3339Nano)
	click := v.row(id)
	if click.Clicked(gtx) {
		v.expanded[id] = !v.expanded[id]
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
	head := u.clickRow(gtx, click, "perf:"+id, v.expanded[id], theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, st.Start.Format("15:04:05")).Layout),
			hspace(10),
			layout.Rigid(u.label(theme.FontMonoBold, theme.TextSizeSmall, totalColour, perfSeconds(total)).Layout),
			hspace(10),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, where+" · "+st.Kind).Layout),
			hspace(10),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, slowest).Layout),
			hspace(10),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, perfStartContext(st)).Layout),
			hspace(10),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, totalColour, state).Layout),
		)
	})
	if !v.expanded[id] {
		return head
	}
	chart := v.startChart(id, st, gtx.Now)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return head }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Top: 6, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return chart.layout(u, gtx)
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
	return out
}

func (v *perfView) startChart(id string, st perf.StartTrace, now time.Time) *flameChart {
	if v.startCharts == nil {
		v.startCharts = map[string]*flameChart{}
	}
	if c, ok := v.startCharts[id]; ok && !st.End.IsZero() {
		return c
	}
	c := newFlameChart(startTimeline(st, now))
	v.startCharts[id] = c
	return c
}

func startTimeline(st perf.StartTrace, now time.Time) telemetry.Timeline {
	end := st.End
	if end.IsZero() {
		end = now
	}
	tl := telemetry.Timeline{Origin: st.Start, Now: end.Sub(st.Start)}
	root := telemetry.Span{Name: "Sandbox start", Detail: st.Worktree + " · " + st.Kind, End: end.Sub(st.Start),
		Live: st.End.IsZero(), Err: st.Err, Parent: -1}
	tl.Spans = append(tl.Spans, root)
	depth := make([]int, len(st.Steps))
	for i, s := range st.Steps {
		parent := 0
		depth[i] = 1
		if s.Parent >= 0 {
			parent = s.Parent + 1
			depth[i] = depth[s.Parent] + 1
		}
		stepEnd := s.End
		live := false
		if stepEnd.IsZero() {
			stepEnd, live = end, true
		}
		tl.Spans = append(tl.Spans, telemetry.Span{
			Name: s.Name, Detail: s.Detail, Start: s.Start.Sub(st.Start), End: stepEnd.Sub(st.Start),
			Live: live, Err: s.Err, Depth: depth[i], Parent: parent,
		})
	}
	return tl
}
