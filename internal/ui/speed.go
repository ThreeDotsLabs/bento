package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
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

func (u *UI) SpeedSection(gtx layout.Context, v *settingsview.SandboxesView, sp core.Space) (head layout.Widget, rows []layout.Widget) {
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
	if v.Details.Clicked(gtx) {
		v.ShowDetails = !v.ShowDetails
	}
	m := u.state.Sandboxing.Measured
	head = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if m == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 10}.Layout(gtx, u.Area("measure-who", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.measuredBy(*m)).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case st.Running || st.Waiting:
					return u.SmallButton(gtx, &v.Cancel, "btn:measure-cancel", "Cancel", false)
				case v.Busy != "", len(chosen) == 0:
					return layout.Dimensions{}
				}
				label := "Measure"
				if m != nil {
					label = "Measure Again"
				}
				return u.SmallButton(gtx, &v.Measure, "btn:measure", label, false)
			}),
		)
	}
	para := func(id string, ink color.NRGBA, text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
			l.MaxLines = 0
			if id == "" {
				return l.Layout(gtx)
			}
			return u.Area(id, l.Layout)(gtx)
		}
	}
	switch {
	case st.Running:
		now := st.Current
		if st.Preparing != "" {
			now = st.Preparing + " (not timed)"
		}
		lines := []layout.FlexChild{layout.Rigid(u.Area("measure-now", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, now).Layout))}
		if st.Auto {
			lines = append(lines, layout.Rigid(para("measure-auto", theme.TextDim, "bento measures while the Mac is idle: it stops as soon as you start working.")))
		}
		lines = append(lines, layout.Rigid(para("measure-progress", theme.TextDim, settingsview.MeasureProgress(st))), kit.Vspace(8))
		lines = append(lines, u.MeasureSoFar(st)...)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
		})
	case v.Busy != "":
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(para("measure-busy", uiview.SbAmber(), "Your Mac is busy: "+v.Busy+". Numbers taken now can be far off.")),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &v.Wait, "btn:measure-wait", "Wait Until It's Quiet", false)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &v.Anyway, "btn:measure-anyway", "Measure Anyway", false)
						}),
					)
				}))
		})
	case st.Waiting:
		rows = append(rows, para("measure-waiting", theme.TextDim, "Waiting for a quiet Mac: bento measures once it has been idle for 5 minutes (no agent working, load low, on power)."))
	}
	switch {
	case st.Running || st.Waiting || v.Busy != "":
	case st.Problem != "":
		rows = append(rows, para("measure-problem", settingsview.SbRed(), st.Problem))
	case st.Stopped != "":
		rows = append(rows, para("measure-stopped", theme.TextDim, st.Stopped))
	case st.Cancelled:
		rows = append(rows, para("measure-cancelled", theme.TextDim, "Cancelled: everything the run made is removed."))
	}
	if m == nil {
		if !st.Running && v.Busy == "" {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				lines := []layout.FlexChild{layout.Rigid(para("measure-how", theme.TextDim, measureHow(sp, chosen)))}
				if note := u.measureVMNote(sp, chosen); note != "" {
					lines = append(lines, kit.Vspace(4), layout.Rigid(para("measure-vm-note", theme.TextDim, note)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			})
		}
		return head, rows
	}
	if why := u.speedStale(*m); why != "" && !st.Running {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return u.speedStaleLine(gtx, v, why) })
	}
	rows = append(rows, u.speedFigures(*m))
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return u.Area("measure-results", func(gtx layout.Context) layout.Dimensions { return u.speedGrid(gtx, v, *m, v.ShowDetails) })(gtx)
	})
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		var notes []layout.FlexChild
		note := func(id, text string) {
			notes = append(notes, layout.Rigid(para(id, theme.TextDim, text)), kit.Vspace(4))
		}
		for i, s := range measure.Meaning(*m) {
			if s.Why != "" {
				note(fmt.Sprintf("speed-meaning:%d", i), s.Why)
			}
		}
		for _, line := range speedFootnotes(*m) {
			note("measure-footnote", line)
		}
		for _, n := range m.Notes {
			note("measure-note", n)
		}
		note("measure-when", measuredWith(*m))
		if v.ShowDetails {
			for _, t := range m.Types {
				if ver := m.Versions[t]; ver != "" {
					note("measure-versions:"+t.Key(), t.Name()+": "+ver)
				}
			}
		}
		label := "Show Details"
		if v.ShowDetails {
			label = "Hide Details"
		}
		notes = append(notes, kit.Vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &v.Details, "btn:measure-details", label, false)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, notes...)
	})
	return head, rows
}

func (u *UI) measuredBy(m core.SandboxMeasurement) string {
	space := m.SpaceName
	if sp, ok := u.measuredSpace(m); ok {
		space = sp.Name
	}
	ago := uiview.Ago(time.Now(), m.At)
	if m.Auto {
		return "bento measured " + ago + " in " + space + ", while the Mac was idle"
	}
	return "Measured " + ago + " in " + space
}

func measureHow(sp core.Space, chosen []core.SandboxType) string {
	if len(chosen) == 0 {
		return "Not measured yet. Measure needs a sandbox this Mac runs: none is found yet."
	}
	var in []string
	for _, t := range chosen {
		switch t {
		case core.SandboxMac:
			in = append(in, "in the Mac sandbox")
		case core.SandboxDocker:
			in = append(in, "in Docker")
		case core.SandboxVM:
			in = append(in, "in a Private VM")
		}
	}
	kinds := "with no sandbox"
	if len(in) == 1 {
		kinds += " and " + in[0]
	} else {
		kinds += ", " + strings.Join(in[:len(in)-1], ", ") + " and " + in[len(in)-1]
	}
	return fmt.Sprintf("Not measured yet. Measure runs the same %s steps %s, with %s's sandbox settings. About 3 minutes.", numberWord(measuredSteps()), kinds, sp.Name)
}

func measuredSteps() int {
	n := 0
	for _, s := range measure.Steps {
		if s != measure.DinDRun && s != measure.DinDBuild {
			n++
		}
	}
	return n
}

func numberWord(n int) string {
	words := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func (u *UI) measureVMNote(sp core.Space, chosen []core.SandboxType) string {
	if !slices.Contains(chosen, core.SandboxVM) || u.sandbox == nil {
		return ""
	}
	vms, _ := u.sandbox.SandboxVMs()
	for _, vm := range vms {
		if vm.SpaceID == sp.ID {
			return ""
		}
	}
	return sp.Name + " has no Private VM yet: Measure makes one (about a minute, 3 to 4 GB) and stops it after. Delete… under Disk removes it."
}

type speedFigure struct{ label, value, rest string }

func (u *UI) speedFigures(m core.SandboxMeasurement) layout.Widget {
	var figs []speedFigure
	for _, f := range []struct {
		label string
		steps []measure.Step
	}{
		{"Tests after an edit", []measure.Step{measure.Tests}},
		{"Building", []measure.Step{measure.Build}},
		{"git status, search, small files", []measure.Step{measure.Git, measure.Search, measure.SmallFiles}},
	} {
		if fig, ok := figureOf(m, f.label, f.steps); ok {
			figs = append(figs, fig)
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		if len(figs) == 0 {
			var leads []layout.FlexChild
			for i, s := range measure.Meaning(m) {
				leads = append(leads, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, s.Lead)
					l.MaxLines = 0
					return u.Area(fmt.Sprintf("speed-lead:%d", i), l.Layout)(gtx)
				}), kit.Vspace(4))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, leads...)
		}
		var cells []layout.FlexChild
		for i, f := range figs {
			if i > 0 {
				cells = append(cells, kit.Hspace(36))
			}
			cells = append(cells, layout.Rigid(u.Area(fmt.Sprintf("speed-figure:%d", i), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, f.label).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, f.value).Layout),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " "+f.rest).Layout),
						)
					}),
				)
			})))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
	}
}

func figureOf(m core.SandboxMeasurement, label string, steps []measure.Step) (speedFigure, bool) {
	worst, best := 0.0, math.Inf(1)
	var worstT, bestT core.SandboxType
	var worstStep, bestStep measure.Step
	var worstBase, bestBase, worstV, bestV float64
	any := false
	for _, step := range steps {
		base, ok := m.Of(string(step), core.SandboxNone)
		if !ok || !base.Ran() || base.Median <= 0 {
			continue
		}
		for _, t := range m.Types {
			s, ok := m.Of(string(step), t)
			if t == core.SandboxNone || !ok || !s.Ran() || s.Median <= 0 {
				continue
			}
			any = true
			r := s.Median / base.Median
			if r > worst {
				worst, worstT, worstStep, worstBase, worstV = r, t, step, base.Median, s.Median
			}
			if r < best {
				best, bestT, bestStep, bestBase, bestV = r, t, step, base.Median, s.Median
			}
		}
	}
	if !any {
		return speedFigure{}, false
	}
	in := func(t core.SandboxType) string {
		if t == core.SandboxMac {
			return "in the Mac sandbox"
		}
		return "in " + t.Name()
	}
	split := func(tag string) (string, string) {
		n, word, _ := strings.Cut(tag, " ")
		return n, word
	}
	if tag := measure.Tag(worstStep, worstBase, worstV); strings.HasSuffix(tag, "slower") {
		n, word := split(tag)
		return speedFigure{label, n, word + " " + in(worstT)}, true
	}
	if tag := measure.Tag(bestStep, bestBase, bestV); strings.HasSuffix(tag, "faster") {
		n, word := split(tag)
		return speedFigure{label, n, word + " " + in(bestT)}, true
	}
	return speedFigure{label, "same", "everywhere"}, true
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

func (u *UI) speedStaleLine(gtx layout.Context, v *settingsview.SandboxesView, why string) layout.Dimensions {
	return kit.LabelledBox("speed-stale", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, why+" bento measures again by itself the next time your Mac is idle (no agent working, load low, on power).")
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.MeasureState().Running {
					return layout.Dimensions{}
				}
				return u.SmallButton(gtx, &v.Again2, "btn:measure-now", "Measure Now", false)
			}),
		)
	})(gtx)
}

func measuredWith(m core.SandboxMeasurement) string {
	out := ""
	if m.Engine != "" {
		out = "With " + m.Engine + "; "
	}
	out += fmt.Sprintf("load %.1f → %.1f on %d CPUs.", m.LoadBefore, m.LoadAfter, m.CPUs)
	return uiview.UpperFirst(out)
}

func speedFootnotes(m core.SandboxMeasurement) []string {
	var out []string
	most := 0.0
	for _, s := range m.Summaries {
		if s.Ran() {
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
		var said []string
		for _, f := range folded {
			said = append(said, measure.Labels[f.step]+" ("+f.why+")")
		}
		out = append(out, "Not measured here: "+strings.Join(said, "; ")+".")
	}
	return out
}

type foldedStep struct {
	step measure.Step
	why  string
}

func foldedSteps(m core.SandboxMeasurement) []foldedStep {
	var out []foldedStep
	for _, step := range measure.Steps {
		f := foldedStep{step: step}
		tried := false
		for _, t := range m.Types {
			if t == core.SandboxNone {
				continue
			}
			s, ok := m.Of(string(step), t)
			switch {
			case !ok:
			case s.Ran(), s.Failed != "":
				tried = true
			default:
				f.why = s.Skipped
			}
		}
		if !tried && f.why != "" {
			out = append(out, f)
		}
	}
	return out
}

func speedOutputName(s core.MeasureSummary) string {
	return measure.Labels[measure.Step(s.Step)] + " · " + s.Type.Name()
}

func (u *UI) speedGrid(gtx layout.Context, v *settingsview.SandboxesView, m core.SandboxMeasurement, details bool) layout.Dimensions {
	head := []layout.FlexChild{layout.Flexed(0.8, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	})}
	for _, t := range m.Types {
		name := t.Name()
		head = append(head, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t != core.SandboxNone {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "the baseline").Layout)
				}),
			)
		}))
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, head...)
		})
	})}
	folded := map[measure.Step]bool{}
	for _, f := range foldedSteps(m) {
		folded[f.step] = true
	}
	for _, step := range measure.Steps {
		base, okBase := m.Of(string(step), core.SandboxNone)
		if !okBase || folded[step] {
			continue
		}
		top := 0.0
		for _, t := range m.Types {
			if s, ok := m.Of(string(step), t); ok && s.Ran() {
				top = max(top, s.Median)
			}
		}
		cells := []layout.FlexChild{layout.Flexed(0.8, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, measure.Labels[step])
			l.MaxLines = 0
			return layout.Inset{Right: 10}.Layout(gtx, l.Layout)
		})}
		for _, t := range m.Types {
			s, ok := m.Of(string(step), t)
			cells = append(cells, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				id := "speed-cell:" + string(step) + ":" + t.Key()
				return layout.Inset{Right: 14}.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
					if ok && s.Failed != "" {
						return u.speedFailedCell(gtx, v, id, s)
					}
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

func (u *UI) speedFailedCell(gtx layout.Context, v *settingsview.SandboxesView, id string, s core.MeasureSummary) layout.Dimensions {
	open := v.SpeedOutput(id)
	if s.Output != "" && open.Clicked(gtx) {
		u.sink.Push(core.OpenOutputTab{Name: speedOutputName(s), Text: s.Output})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Said(theme.TextSizeNote, settingsview.SbRed(), "failed. "+s.Failed, id+":said", 0)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.Output == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, open, id+":open-output", "Open Output in a Tab", theme.TextSizeNote)
			})
		}),
	)
}

func (u *UI) speedCell(gtx layout.Context, step measure.Step, t core.SandboxType, base, s core.MeasureSummary, ok bool, top float64, details bool) layout.Dimensions {
	if !ok {
		return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "—").Layout(gtx)
	}
	if s.Skipped != "" {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "skipped: "+s.Skipped)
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
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, measure.Format(step, s.Median)).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if tag == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, tagColour, tag).Layout)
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
				l := u.Label(theme.FontUI, theme.TextSizeNote, speedSubColour(s), sub)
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
