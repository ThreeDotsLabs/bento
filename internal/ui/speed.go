package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SpeedCard(gtx layout.Context, v *settingsview.SandboxesView, sp core.Space) layout.Dimensions {
	st := u.MeasureState()
	chosen := u.Measurable(sp)
	if (v.Measure.Clicked(gtx) || v.Again2.Clicked(gtx)) && u.sandbox != nil && len(chosen) > 0 && !st.Running {
		if why := u.sandbox.MeasureBusy(); why != "" {
			v.Busy = why
		} else {
			u.sandbox.StartMeasure(sp.ID, chosen)
		}
	}
	if v.Anyway.Clicked(gtx) && u.sandbox != nil {
		v.Busy = ""
		u.sandbox.StartMeasure(sp.ID, chosen)
	}
	if v.Wait.Clicked(gtx) && u.sandbox != nil {
		v.Busy = ""
		u.sandbox.MeasureWhenIdle(sp.ID)
	}
	if v.Cancel.Clicked(gtx) && u.sandbox != nil {
		v.Busy = ""
		u.sandbox.CancelMeasure()
	}
	action := func(gtx layout.Context) layout.Dimensions {
		switch {
		case st.Running || st.Waiting:
			return u.Button(gtx, &v.Cancel, "btn:measure-cancel", "Cancel", false)
		case v.Busy != "":
			return layout.Dimensions{}
		}
		label := "Measure"
		if u.state.Sandboxing.Measured != nil {
			label = "Measure again"
		}
		return u.Button(gtx, &v.Measure, "btn:measure", label, false)
	}
	var children []layout.FlexChild
	switch {
	case st.Running:
		now := st.Current
		if st.Preparing != "" {
			now = st.Preparing + " (not timed)"
		}
		children = append(children, layout.Rigid(u.Area("measure-now", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, now).Layout)), kit.Vspace(4))
		if st.Auto {
			children = append(children, u.Para("measure-auto", theme.TextDim, "Measuring by itself while the Mac is idle: it stops as soon as you start working."), kit.Vspace(4))
		}
		children = append(children, u.Para("measure-progress", theme.TextDim, settingsview.MeasureProgress(st)), kit.Vspace(8))
		children = append(children, u.MeasureSoFar(st)...)
	case v.Busy != "":
		children = append(children,
			u.Para("measure-busy", uiview.SbAmber(), "Your Mac is busy: "+v.Busy+". Numbers taken now can be far off."),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.Wait, "btn:measure-wait", "Wait until it's quiet", true)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.Anyway, "btn:measure-anyway", "Measure anyway", false)
					}),
				)
			}))
	case st.Waiting:
		children = append(children, u.Para("measure-waiting", theme.TextDim, "Waiting for a quiet Mac: bento measures once it has been idle for 5 minutes (no agent working, load low, on power)."))
	default:
		children = append(children, u.Para("speed-summary", theme.TextDim, u.SpeedSummary()))
		switch {
		case st.Problem != "":
			children = append(children, kit.Vspace(6), u.Para("measure-problem", settingsview.SbRed(), st.Problem))
		case st.Stopped != "":
			children = append(children, kit.Vspace(6), u.Para("measure-stopped", theme.TextDim, st.Stopped))
		case st.Cancelled:
			children = append(children, kit.Vspace(6), u.Para("", theme.TextDim, "Cancelled: everything the run made is removed."))
		}
		children = append(children, kit.Vspace(6), u.Para("", theme.TextDim, "No sandbox against "+settingsview.MeasuredTypes(chosen)+", in "+sp.Name+"'s sandbox, step by step and in turns. About three minutes; bento also measures by itself when the Mac is idle."))
		if slices.Contains(chosen, core.SandboxVM) && sp.Sandbox.Type != core.SandboxVM {
			children = append(children, kit.Vspace(4), u.Para("measure-vm-note", theme.TextDim, "The Private VM: Measure makes "+sp.Name+"'s VM if it has none (about a minute, 3 to 4 GB of disk) and stops it afterwards; Delete… on Private VMs frees it. bento's own runs while the Mac is idle leave it out."))
		}
	}
	return u.SbCard(gtx, "sandboxes-card:speed", "Speed on this Mac", action, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) SpeedSummary() string {
	m := u.state.Sandboxing.Measured
	if m == nil {
		return "Not measured on this Mac yet: Measure compares No sandbox with the sandboxes this Mac runs."
	}
	when := "Measured on this Mac " + uiview.Ago(time.Now(), m.At)
	if m.Auto {
		when = "Measured by itself " + uiview.Ago(time.Now(), m.At)
	}
	var leads []string
	for _, s := range measure.Meaning(*m) {
		leads = append(leads, s.Lead)
	}
	if len(leads) == 0 {
		return when + "."
	}
	return when + ". " + strings.Join(leads, " ")
}

func (u *UI) measuredSpace(m core.SandboxMeasurement) (core.Space, bool) {
	if sp, ok := u.state.Space(m.SpaceID); ok {
		return sp, true
	}
	return u.state.SpaceByName(m.SpaceName)
}

func (u *UI) speedStale(m core.SandboxMeasurement) string {
	if m.Key == "" {
		return "Measured before bento timed macOS's check of new programs apart from the work."
	}
	sp, ok := u.measuredSpace(m)
	if !ok || sandbox.Key(sp.Sandbox) == m.Key {
		return ""
	}
	return "Measured for " + sp.Name + " as it was " + uiview.Ago(time.Now(), m.At) + "; its sandbox changed since."
}

func (u *UI) SpeedTableCard(gtx layout.Context, v *settingsview.SandboxesView, sp core.Space) layout.Dimensions {
	m := u.state.Sandboxing.Measured
	if m == nil || u.sandbox == nil {
		return layout.Dimensions{}
	}
	if v.Details.Clicked(gtx) {
		v.ShowDetails = !v.ShowDetails
	}
	action := func(gtx layout.Context) layout.Dimensions {
		text := "Details…"
		if v.ShowDetails {
			text = "Hide details"
		}
		return u.LinkWith(gtx, &v.Details, "btn:measure-details", text, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
	}
	space := m.SpaceName
	if msp, ok := u.measuredSpace(*m); ok {
		space = msp.Name
	}
	var children []layout.FlexChild
	if why := u.speedStale(*m); why != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.speedStaleBanner(gtx, v, why)
		}), kit.Vspace(12))
	}
	children = append(children, u.Para("measure-when", theme.TextDim, measuredWhen(*m)), kit.Vspace(10))
	if sens := measure.Meaning(*m); len(sens) > 0 {
		children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What it means for "+space).Layout), kit.Vspace(6))
		for i, s := range sens {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Area(fmt.Sprintf("speed-meaning:%d", i), func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, s.Lead)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if s.Why == "" {
								return layout.Dimensions{}
							}
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.Why)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
					)
				})(gtx)
			}), kit.Vspace(8))
		}
		children = append(children, kit.Vspace(6))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Area("measure-results", func(gtx layout.Context) layout.Dimensions { return u.speedGrid(gtx, *m, v.ShowDetails) })(gtx)
	}), kit.Vspace(10))
	for _, line := range speedFootnotes(*m) {
		children = append(children, u.Para("measure-footnote", theme.TextDim, line), kit.Vspace(4))
	}
	for _, n := range m.Notes {
		children = append(children, u.Para("measure-note", theme.TextDim, n), kit.Vspace(4))
	}
	if v.ShowDetails {
		for _, t := range m.Types {
			if ver := m.Versions[t]; ver != "" {
				children = append(children, u.Para("measure-versions:"+t.Key(), theme.TextDim, t.Name()+": "+ver), kit.Vspace(2))
			}
		}
	}
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.SbCard(gtx, "sandboxes-card:speed-table", "Speed, step by step", action, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (u *UI) speedStaleBanner(gtx layout.Context, v *settingsview.SandboxesView, why string) layout.Dimensions {
	return kit.LabelledBox("speed-stale", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						u.Para("", theme.Text, why),
						u.Para("", theme.TextDim, "bento measures again by itself the next time your Mac is idle (no agent working, load low, on power)."),
					)
				}),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.MeasureState().Running {
						return layout.Dimensions{}
					}
					return u.SmallButton(gtx, &v.Again2, "btn:measure-now", "Measure Now", false)
				}),
			)
		})
	})(gtx)
}

func measuredWhen(m core.SandboxMeasurement) string {
	out := "Measured on this Mac " + uiview.Ago(time.Now(), m.At)
	if m.Auto {
		out = "Measured by itself " + uiview.Ago(time.Now(), m.At)
	}
	out += ", in " + m.SpaceName
	if m.Engine != "" {
		out += ", with " + m.Engine
	}
	return out + fmt.Sprintf("; load %.1f → %.1f on %d CPUs.", m.LoadBefore, m.LoadAfter, m.CPUs)
}

func speedFootnotes(m core.SandboxMeasurement) []string {
	var out []string
	most := 0.0
	for _, s := range m.Summaries {
		if s.Skipped == "" {
			most = max(most, s.Spread)
		}
	}
	line := fmt.Sprintf("Each number is the middle of the last %d of %d rounds", measure.Rounds-1, measure.Rounds)
	if most > 0 {
		line += fmt.Sprintf("; they moved by up to %.0f%%", most*100)
	}
	line += "."
	if m.Busy() || most > 0.15 {
		line += fmt.Sprintf(" The Mac was busy (load %.0f on %d CPUs): read differences under 1.2× as about the same.", max(m.LoadBefore, m.LoadAfter), m.CPUs)
	}
	out = append(out, line)
	if base, ok := m.Of(string(measure.Tests), core.SandboxNone); ok && base.Check >= 0.3 {
		out = append(out, "macOS's check is on for programs bento starts. Adding bento under System Settings › Privacy & Security › Developer Tools is reported to switch it off (not verified yet).")
	}
	if folded := foldedSteps(m); len(folded) > 0 {
		out = append(out, "Not measured here: "+strings.Join(folded, "; ")+".")
	}
	return out
}

func foldedSteps(m core.SandboxMeasurement) []string {
	var out []string
	for _, step := range measure.Steps {
		ran, why := false, ""
		for _, t := range m.Types {
			if t == core.SandboxNone {
				continue
			}
			s, ok := m.Of(string(step), t)
			if ok && s.Skipped == "" {
				ran = true
			}
			if ok && s.Skipped != "" {
				why = s.Skipped
			}
		}
		if !ran && why != "" {
			out = append(out, measure.Labels[step]+" ("+why+")")
		}
	}
	return out
}

func (u *UI) speedGrid(gtx layout.Context, m core.SandboxMeasurement, details bool) layout.Dimensions {
	head := []layout.FlexChild{layout.Flexed(0.8, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	})}
	for _, t := range m.Types {
		name := t.Name()
		head = append(head, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t != core.SandboxNone {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "the baseline").Layout)
				}),
			)
		}))
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, head...)
		})
	})}
	folded := map[string]bool{}
	for _, f := range foldedSteps(m) {
		folded[f] = true
	}
	for _, step := range measure.Steps {
		base, okBase := m.Of(string(step), core.SandboxNone)
		if !okBase {
			continue
		}
		skip := false
		for f := range folded {
			skip = skip || strings.HasPrefix(f, measure.Labels[step]+" (")
		}
		if skip {
			continue
		}
		top := 0.0
		for _, t := range m.Types {
			if s, ok := m.Of(string(step), t); ok && s.Skipped == "" {
				top = max(top, s.Median)
			}
		}
		cells := []layout.FlexChild{layout.Flexed(0.8, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, measure.Labels[step])
			l.MaxLines = 0
			return layout.Inset{Right: 10}.Layout(gtx, l.Layout)
		})}
		for _, t := range m.Types {
			s, ok := m.Of(string(step), t)
			cells = append(cells, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 14}.Layout(gtx, kit.LabelledBox("speed-cell:"+string(step)+":"+t.Key(), func(gtx layout.Context) layout.Dimensions {
					return u.speedCell(gtx, step, t, base, s, ok, top, details)
				}))
			}))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, cells...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) speedCell(gtx layout.Context, step measure.Step, t core.SandboxType, base, s core.MeasureSummary, ok bool, top float64, details bool) layout.Dimensions {
	if !ok {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "—").Layout(gtx)
	}
	if s.Skipped != "" {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "skipped: "+s.Skipped)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
	tag := ""
	if t != core.SandboxNone {
		tag = measure.Tag(step, base.Median, s.Median)
	}
	tagColour := theme.TextDim
	switch {
	case strings.HasSuffix(tag, "slower"):
		tagColour = uiview.SbAmber()
	case strings.HasSuffix(tag, "faster"):
		tagColour = uiview.SbGreen()
	}
	sub := speedSub(step, t, s)
	if details {
		first := "first run " + measure.Format(step, s.First)
		if sub == "" {
			sub = first
		} else {
			sub += " · " + first
		}
	}
	frac := 0.0
	if top > 0 {
		frac = s.Median / top
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, measure.Format(step, s.Median)).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if tag == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, tagColour, tag).Layout)
				}),
			)
		}),
		kit.Vspace(3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return speedBar(gtx, frac) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if sub == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, speedSubColour(s), sub)
				l.MaxLines = 0
				return l.Layout(gtx)
			})
		}),
	)
}

func speedSub(step measure.Step, t core.SandboxType, s core.MeasureSummary) string {
	if step != measure.Tests && step != measure.NewPrograms {
		return ""
	}
	if s.Check >= 0.05 && s.Programs > 0 {
		return fmt.Sprintf("%s the work · %s macOS checking %d new programs", measure.Seconds(max(s.Median-s.Check, 0.001)), measure.Seconds(s.Check), s.Programs)
	}
	if t == core.SandboxDocker {
		return "no check on Linux"
	}
	return ""
}

func speedSubColour(s core.MeasureSummary) color.NRGBA {
	if s.Check >= 0.05 {
		return uiview.SbAmber()
	}
	return theme.TextDim
}

func speedBar(gtx layout.Context, frac float64) layout.Dimensions {
	w := min(gtx.Dp(160), gtx.Constraints.Max.X)
	h := gtx.Dp(3)
	fill := int(float64(w) * min(max(frac, 0), 1))
	paint.FillShape(gtx.Ops, theme.Mix(theme.Surface, theme.Text, 0.12), clip.Rect{Max: image.Pt(w, h)}.Op())
	if fill > 0 {
		paint.FillShape(gtx.Ops, theme.Accent, clip.Rect{Max: image.Pt(max(fill, 1), h)}.Op())
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}
