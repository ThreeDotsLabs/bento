package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) perfBentoCharts(gtx layout.Context, v *settingsview.PerfView, samples []perf.Sample, store *perf.Store) layout.Dimensions {
	span, end := v.Window(gtx.Now)
	marks := perfMarks{
		events:  inWindow(store.Events(perf.DefaultKeep), span, end, func(e perf.Event) time.Time { return e.At }),
		freezes: inWindow(store.Freezes(), span, end, func(f perf.Freeze) time.Time { return f.Start }),
		pegged:  inWindow(store.Pegged(), span, end, func(p perf.Pegged) time.Time { return p.Start }),
	}
	cpu := perfChart{
		id: "cpu", title: "CPU", value: "% of one core, like Activity Monitor",
		stacked: true, format: perfPercent, minTop: 20, ref: 100, refLabel: "one core", legend: true,
		series: []perfSeries{
			{name: "Drawing the window", colour: theme.PerfSeries[0], at: func(s perf.Sample) float64 { return s.CPU.Draw }},
			{name: "Terminal emulation", colour: theme.PerfSeries[1], at: func(s perf.Sample) float64 { return s.CPU.Emulation }},
			{name: "Git, GitHub, the rest", colour: theme.PerfSeries[2], at: func(s perf.Sample) float64 { return s.CPU.Other }},
			{name: "Garbage collection", colour: theme.PerfSeries[3], at: func(s perf.Sample) float64 { return s.CPU.GC }},
			{name: "Busiest thread", colour: theme.Text, dashed: true, at: func(s perf.Sample) float64 { return s.Busiest.CPU }},
		},
	}
	mem := perfChart{
		id: "mem", title: "Memory", value: "the footprint Activity Monitor shows",
		stacked: true, format: func(v float64) string { return perfBytes(uint64(v)) }, minTop: 128 << 20, legend: true,
		height: 78,
		series: []perfSeries{
			{name: "Go heap", colour: theme.PerfSeries[0], at: func(s perf.Sample) float64 { return float64(s.Mem.GoHeap) }},
			{name: "Go runtime (stacks, GC)", colour: theme.PerfSeries[2], at: func(s perf.Sample) float64 { return float64(s.Mem.GoRuntime) }},
			{name: "Outside Go: buffers, fonts, GPU", colour: theme.PerfSeries[4], at: func(s perf.Sample) float64 { return float64(s.Mem.Outside) }},
		},
	}
	goroutines := perfChart{
		id: "goroutines", title: "Goroutines", height: perfSmallChart, minTop: 50,
		format: func(v float64) string { return fmt.Sprintf("%.0f", v) },
		series: []perfSeries{{name: "Goroutines", colour: theme.PerfSeries[0], at: func(s perf.Sample) float64 { return float64(s.Goroutines) }}},
	}
	frames := perfChart{
		id: "frames", title: "Frame time", value: "p95 / s", height: perfSmallChart,
		format:   func(v float64) string { return fmt.Sprintf("%.0f ms", v) },
		minTop:   20,
		ref:      float64(perfTargetFrameTime) / float64(time.Millisecond),
		refLabel: "60 fps",
		series: []perfSeries{{name: "p95", colour: theme.PerfSeries[0], at: func(s perf.Sample) float64 {
			return float64(s.FrameP95) / float64(time.Millisecond)
		}}},
	}
	gpu := perfChart{
		id: "gpu", title: "GPU", value: "bento vs whole Mac", height: perfSmallChart,
		format: perfPercent, minTop: 20,
		series: []perfSeries{
			{name: "bento", colour: theme.PerfSeries[0], at: func(s perf.Sample) float64 { return s.GPU }},
			{name: "whole Mac", colour: theme.PerfOther, at: func(s perf.Sample) float64 { return s.GPUMachine }},
		},
	}
	small := []perfChart{goroutines, frames, gpu}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutChart(gtx, v, 0, cpu, samples, marks, span, end)
		}),
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutChart(gtx, v, 1, mem, samples, marks, span, end)
		}),
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(small)*2)
			for i, c := range small {
				if i > 0 {
					children = append(children, kit.Hspace(16))
				}
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.layoutChart(gtx, v, 2+i, c, samples, marks, span, end)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		}),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfAxis(gtx, span) }),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfHoverCard(gtx, v, samples) }),
	)
}

func (u *UI) perfAxis(gtx layout.Context, span time.Duration) layout.Dimensions {
	labels := []string{"−" + perfSpanName(span), "", "", "", "", "now"}
	children := make([]layout.FlexChild, 0, len(labels))
	for i, l := range labels {
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if l == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			align := layout.W
			if i == len(labels)-1 {
				align = layout.E
			}
			return align.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, l).Layout)
		}))
	}
	return layout.Inset{Left: perfAxisWidth}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	})
}

func perfSpanName(d time.Duration) string {
	for _, r := range settingsview.PerfRanges {
		if r.D == d {
			return r.Name
		}
	}
	return d.String()
}

func (u *UI) perfHoverCard(gtx layout.Context, v *settingsview.PerfView, samples []perf.Sample) layout.Dimensions {
	s, ok := v.HoverSample(samples)
	if !ok {
		return layout.Dimensions{}
	}
	if v.Hovering {
		return layout.Dimensions{}
	}
	line := fmt.Sprintf("Now: drawing %s, emulation %s, other %s, GC %s.",
		perfPercent(s.CPU.Draw), perfPercent(s.CPU.Emulation), perfPercent(s.CPU.Other), perfPercent(s.CPU.GC))
	return u.Area("perf:hover", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line).Layout)(gtx)
}

func inWindow[T any](in []T, span time.Duration, end time.Time, at func(T) time.Time) []T {
	cut := end.Add(-span)
	out := make([]T, 0, len(in))
	for _, v := range in {
		if t := at(v); !t.Before(cut) && !t.After(end) {
			out = append(out, v)
		}
	}
	return out
}

func (u *UI) perfTerminals(gtx layout.Context, v *settingsview.PerfView, samples []perf.Sample) layout.Dimensions {
	last, ok := v.HoverSample(samples)
	if !ok || len(last.Terminals) == 0 {
		return u.Area("perf:no-terminals", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
			"No terminals are running.").Layout)(gtx)
	}
	order := perfTerminalOrder(samples)
	span, end := v.Window(gtx.Now)
	cpu := perfChart{
		id: "term-cpu", title: "CPU", value: "% of one core: 100% is one core busy",
		stacked: true, format: perfPercent, minTop: 50, height: 78,
		series: perfTerminalSeries(order, func(t perf.TerminalSample) float64 { return t.CPU }),
	}
	mem := perfChart{
		id: "term-mem", title: "Memory", value: "footprint of every process in the terminal",
		stacked: true, format: func(v float64) string { return perfBytes(uint64(v)) }, minTop: 256 << 20, height: 70,
		series: perfTerminalSeries(order, func(t perf.TerminalSample) float64 { return float64(t.Mem) }),
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfEngineRow(gtx, last.Engine) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutChart(gtx, v, 5, cpu, samples, perfMarks{}, span, end)
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutChart(gtx, v, 6, mem, samples, perfMarks{}, span, end)
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.perfTerminalTable(gtx, v, last, order)
		}),
	)
}

func (u *UI) perfEngineRow(gtx layout.Context, e perf.EngineSample) layout.Dimensions {
	if !e.Known {
		return layout.Dimensions{}
	}
	words := core.Possessive(e.Name) + " VM on the Mac: its process wasn't found on this Mac."
	if e.Mem > 0 {
		words = fmt.Sprintf("%s VM on the Mac takes %s CPU and %s: bento's containers %s, everything else %s.",
			core.Possessive(e.Name), perfPercent(e.CPU), perfBytes(e.Mem), perfPercent(e.Bento), perfPercent(max(e.CPU-e.Bento, 0)))
	}
	colour := theme.TextDim
	switch {
	case e.Silent > 0:
		words += " It " + PerfSilentWords(e.Silent) + "."
		colour = theme.Batch
	case e.Latency > 0:
		words += " It answers in " + perfMillis(e.Latency) + "."
		if e.Latency > 100*time.Millisecond {
			colour = theme.Batch
		}
	}
	return layout.Inset{Bottom: 10}.Layout(gtx, u.Area("perf:engine",
		u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, colour, words).Layout))
}

func PerfSilentWords(d time.Duration) string {
	return "doesn't answer for " + core.WaitClockOf(d)
}

func perfTerminalOrder(samples []perf.Sample) []string {
	peak := map[string]float64{}
	for _, s := range samples {
		for _, t := range s.Terminals {
			peak[t.ID] = max(peak[t.ID], t.CPU)
		}
	}
	ids := make([]string, 0, len(peak))
	for id := range peak {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if peak[ids[i]] != peak[ids[j]] {
			return peak[ids[i]] > peak[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return ids
}

const perfNamed = 3

func perfTerminalSeries(order []string, at func(perf.TerminalSample) float64) []perfSeries {
	out := make([]perfSeries, 0, perfNamed+1)
	for i, id := range order {
		if i >= perfNamed {
			break
		}
		out = append(out, perfSeries{
			name:   id,
			colour: theme.PerfSeries[i],
			at: func(s perf.Sample) float64 {
				for _, t := range s.Terminals {
					if t.ID == id {
						return at(t)
					}
				}
				return 0
			},
		})
	}
	if len(order) > perfNamed {
		rest := order[perfNamed:]
		out = append(out, perfSeries{
			name:   kit.Plural(len(rest), "more process", "more processes"),
			colour: theme.PerfOther,
			at: func(s perf.Sample) float64 {
				total := 0.0
				for _, t := range s.Terminals {
					for _, id := range rest {
						if t.ID == id {
							total += at(t)
						}
					}
				}
				return total
			},
		})
	}
	return out
}

func (u *UI) perfTerminalTable(gtx layout.Context, v *settingsview.PerfView, s perf.Sample, order []string) layout.Dimensions {
	terms := make([]perf.TerminalSample, 0, len(s.Terminals))
	for _, id := range order {
		for _, t := range s.Terminals {
			if t.ID == id {
				terms = append(terms, t)
			}
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfTableHead(gtx) }),
	}
	for i, t := range terms {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.perfTerminalRow(gtx, v, t, i)
		}))
		if v.Expanded["terminal:"+t.ID] {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfProcessTree(gtx, t.ID)
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

var perfColumns = struct{ name, cpu, mem, emu, out, buf unit.Dp }{240, 60, 130, 74, 70, 64}

func (u *UI) perfTableHead(gtx layout.Context) layout.Dimensions {
	cell := func(text string, w unit.Dp, right bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
			align := layout.W
			if right {
				align = layout.E
			}
			return align.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout)
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		cell("Terminal", perfColumns.name, false),
		cell("CPU", perfColumns.cpu, true),
		cell("Memory", perfColumns.mem, true),
		kit.Hspace(10),
		cell("In bento", perfColumns.emu, true),
		cell("Output", perfColumns.out, true),
		cell("Buffer ≈", perfColumns.buf, true),
		kit.Hspace(16),
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Sandbox").Layout),
	)
}

func (u *UI) perfTerminalRow(gtx layout.Context, v *settingsview.PerfView, t perf.TerminalSample, i int) layout.Dimensions {
	colour := theme.PerfOther
	if i < perfNamed {
		colour = theme.PerfSeries[i]
	}
	name := t.Worktree
	if name == "" {
		name = t.Space
	}
	if t.Program != "" {
		name += " · " + t.Program
	}
	cell := func(text string, w unit.Dp, c color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
			return layout.E.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, c, text).Layout)
		})
	}
	bufColour := theme.Text
	if t.Buffer > 64<<20 {
		bufColour = theme.Batch
	}
	memText, memColour := perfBytes(t.Mem), theme.Text
	notes := ""
	if t.Sandboxed {
		if t.MemLimit > 0 {
			memText = perfBytes(t.Mem) + " / " + perfBytes(t.MemLimit)
			if float64(t.Mem) >= 0.8*float64(t.MemLimit) {
				memColour = theme.Batch
			}
		}
		notes = "yes"
		if t.Throttled >= 0.2 {
			notes += fmt.Sprintf(", CPU limit %.0f%%", t.Throttled*100)
		}
		if t.NetIn+t.NetOut >= 1<<10 {
			notes += ", net " + perfRate(t.NetIn+t.NetOut)
		}
	}
	click := v.Row(t.ID)
	if click.Clicked(gtx) {
		v.Expanded["terminal:"+t.ID] = !v.Expanded["terminal:"+t.ID]
	}
	open := v.Expanded["terminal:"+t.ID]
	return u.ClickRow(gtx, click, "perf:terminal:"+t.ID, open, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(perfColumns.name), gtx.Dp(perfColumns.name)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(8)
						kit.FillRoundRect(gtx, image.Pt(sz, sz), colour, gtx.Dp(2))
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					kit.Hspace(6),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout),
				)
			}),
			cell(perfPercent(t.CPU), perfColumns.cpu, theme.Text),
			cell(memText, perfColumns.mem, memColour),
			kit.Hspace(10),
			cell(perfPercent(t.EmuCPU), perfColumns.emu, theme.TextDim),
			cell(perfRate(t.Output), perfColumns.out, theme.TextDim),
			cell(perfBytes(t.Buffer), perfColumns.buf, bufColour),
			kit.Hspace(16),
			layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, notes).Layout),
		)
	})
}

func (u *UI) perfProcessTree(gtx layout.Context, id string) layout.Dimensions {
	if u.perf == nil {
		return layout.Dimensions{}
	}
	tree := u.perf.Tree(id)
	if len(tree) == 0 {
		return layout.Inset{Left: 24, Bottom: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
			"No processes: the program ended, or it is not ours to look at.").Layout)
	}
	children := make([]layout.FlexChild, 0, len(tree))
	for _, p := range tree {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			pid := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%s  %d", p.Name, p.Pid))
			name := pid.Layout
			if p.Name == "" {
				name = kit.OneLine(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "(gone)"), pid)
			}
			return layout.Inset{Left: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(perfColumns.name-24), gtx.Dp(perfColumns.name-24)
						return layout.W.Layout(gtx, name)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(perfColumns.cpu), gtx.Dp(perfColumns.cpu)
						cpu := perfPercent(p.CPU)
						if p.CPUTime > 0 || p.CPU == 0 && p.Memory > 0 && sandboxedTree(tree) {
							cpu = perfCPUTime(p.CPUTime)
						}
						return layout.E.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, cpu).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(perfColumns.mem), gtx.Dp(perfColumns.mem)
						return layout.E.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, perfBytes(p.Memory)).Layout)
					}),
				)
			})
		}))
	}
	children = append(children, kit.Vspace(4))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func sandboxedTree(tree []perf.Process) bool {
	for _, p := range tree {
		if p.CPUTime > 0 {
			return true
		}
	}
	return false
}

func perfCPUTime(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func (u *UI) perfRecords(gtx layout.Context, v *settingsview.PerfView, store *perf.Store) layout.Dimensions {
	freezes, pegged, ooms := store.Freezes(), store.Pegged(), store.OOMs()
	if len(freezes) == 0 && len(pegged) == 0 && len(ooms) == 0 {
		return u.Area("perf:no-records", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
			"No freezes, no pegged cores and no sandbox out of memory since launch.").Layout)(gtx)
	}
	children := []layout.FlexChild{}
	if len(ooms) > 0 {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfSection(gtx, "Out of memory", "a sandbox's container killed by the kernel at its memory limit")
			}),
			kit.Vspace(6),
		)
		for i, o := range ooms {
			if i >= 10 {
				break
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				what := o.Worktree
				if o.Program != "" {
					what += " · " + o.Program
				}
				limit := ""
				if o.Limit > 0 {
					limit = "at its " + perfBytes(o.Limit) + " limit"
				}
				return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, o.At.Format("15:04:05")).Layout),
						kit.Hspace(10),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, "killed").Layout),
						kit.Hspace(10),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, what).Layout),
						kit.Hspace(10),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, limit).Layout),
					)
				})
			}))
		}
		children = append(children, kit.Vspace(14))
	}
	if len(freezes) > 0 {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfSection(gtx, "Freezes", "the window stopped drawing for 250 ms or more")
			}),
			kit.Vspace(6),
		)
		for i, f := range freezes {
			if i >= 10 {
				break
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfFreezeRow(gtx, v, f)
			}))
		}
		children = append(children, kit.Vspace(14))
	}
	if len(pegged) > 0 {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfSection(gtx, "One core pegged", "a thread at 85% of a core for five seconds")
			}),
			kit.Vspace(6),
		)
		for i, p := range pegged {
			if i >= 10 {
				break
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfPeggedRow(gtx, p)
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) perfFreezeRow(gtx layout.Context, v *settingsview.PerfView, f perf.Freeze) layout.Dimensions {
	id := "freeze:" + f.Start.Format(time.RFC3339Nano)
	click := v.Row(id)
	if click.Clicked(gtx) {
		v.Expanded[id] = !v.Expanded[id]
	}
	when := f.Start.Format("15:04:05")
	if f.BeforeQuit {
		when += " · before quit"
	}
	head := u.ClickRow(gtx, click, "perf:"+id, v.Expanded[id], theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, when).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.Digits(theme.FontUIBold), theme.TextSizeSmall, theme.Danger, perfSeconds(f.Length)).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, f.Verdict).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, f.Where).Layout),
		)
	})
	if !v.Expanded[id] {
		return head
	}
	detail := []string{}
	if f.Detail != "" {
		detail = append(detail, f.Detail)
	}
	detail = append(detail,
		fmt.Sprintf("bento %s of one core · machine %s", perfPercent(f.BentoCPU), perfPercent(f.MachineCPU)))
	if f.Pressure != "" {
		detail = append(detail, "memory pressure "+f.Pressure)
	}
	if f.WatchdogLate > 0 {
		detail = append(detail, "watchdog late by "+perfSeconds(f.WatchdogLate))
	}
	if f.File != "" {
		detail = append(detail, "saved to "+f.File)
	}
	var context []string
	if f.Screen != "" {
		context = append(context, "on screen: "+f.Screen)
	}
	if len(f.Before) > 0 {
		context = append(context, "before: "+strings.Join(f.Before, " · "))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return head }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Top: 4, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(detail, " · ")).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if len(context) == 0 {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 2}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(context, "\n")).Layout)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, perf.StackHead(f.Stacks))
						l.MaxLines = 8
						return l.Layout(gtx)
					}),
				)
			})
		}),
	)
}

func (u *UI) perfPeggedRow(gtx layout.Context, p perf.Pegged) layout.Dimensions {
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, p.Start.Format("15:04:05")).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.Digits(theme.FontUIBold), theme.TextSizeSmall, theme.Batch, perfSeconds(p.Duration())).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, p.Thread).Layout),
			kit.Hspace(10),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
				fmt.Sprintf("peak %s · busiest band: %s", perfPercent(p.Peak), p.Band)).Layout),
		)
	})
}

func perfAsText(samples []perf.Sample, at perf.Sample) string {
	var b strings.Builder
	fmt.Fprintf(&b, "bento performance · %s\n", at.At.Format(time.RFC3339))
	fmt.Fprintf(&b, "CPU %s total: drawing %s, terminal emulation %s, git/GitHub/other %s, GC %s\n",
		perfPercent(at.CPU.Total), perfPercent(at.CPU.Draw), perfPercent(at.CPU.Emulation), perfPercent(at.CPU.Other), perfPercent(at.CPU.GC))
	fmt.Fprintf(&b, "Busiest thread %s (%s)\n", perfPercent(at.Busiest.CPU), at.Busiest.Name)
	fmt.Fprintf(&b, "Memory %s: Go heap %s, Go runtime %s, outside Go %s\n",
		perfBytes(at.Mem.Footprint), perfBytes(at.Mem.GoHeap), perfBytes(at.Mem.GoRuntime), perfBytes(at.Mem.Outside))
	fmt.Fprintf(&b, "Goroutines %d · frame p95 %s · GPU %s (Mac %s)\n",
		at.Goroutines, perfMillis(at.FrameP95), perfPercent(at.GPU), perfPercent(at.GPUMachine))
	if len(at.Terminals) > 0 {
		b.WriteString("Terminals:\n")
		for _, t := range at.Terminals {
			fmt.Fprintf(&b, "  %s · %s: programs %s, %s (%d procs); in bento %s, output %s, buffer ≈ %s\n",
				t.Worktree, t.Program, perfPercent(t.CPU), perfBytes(t.Mem), t.Procs,
				perfPercent(t.EmuCPU), perfRate(t.Output), perfBytes(t.Buffer))
		}
	}
	fmt.Fprintf(&b, "Range: %d samples, %s to %s\n", len(samples), rangeStart(samples), rangeEnd(samples))
	return b.String()
}

func rangeStart(samples []perf.Sample) string {
	if len(samples) == 0 {
		return "—"
	}
	return samples[0].At.Format("15:04:05")
}

func rangeEnd(samples []perf.Sample) string {
	if len(samples) == 0 {
		return "—"
	}
	return samples[len(samples)-1].At.Format("15:04:05")
}

const perfProfileSeconds = 30 * time.Second

func (u *UI) startCPUProfile() {
	if u.profiling {
		return
	}
	if u.profileDir != "" {
		u.perfNotice("Profiles are already being recorded",
			"This bento, started with -profile, records a CPU profile every 10 minutes, each followed by a heap snapshot, in\n"+u.profileDir)
		return
	}
	path, f, err := createProfileFile(u.fsys, "bento-cpu")
	if err != nil {
		u.perfNotice("Could not record a profile", err.Error())
		return
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		f.Close()
		u.perfNotice("Could not record a profile", err.Error())
		return
	}
	u.profiling = true
	u.perfNotice("Recording a CPU profile",
		fmt.Sprintf("%s of samples; bento stays usable while it records.", perfSeconds(perfProfileSeconds)))
	crash.Go("waiting for a CPU profile", func() {
		time.Sleep(perfProfileSeconds)
		pprof.StopCPUProfile()
		_ = f.Close()
		body := path + "\nOpen it with: go tool pprof -http=: " + path
		if heap, err := writeHeapProfile(u.fsys); err != nil {
			body += "\nNo heap profile: " + err.Error()
		} else {
			body += "\nHeap: " + heap
		}
		select {
		case u.profileDone <- body:
		default:
		}
	})
}

func writeHeapProfile(fsys files.FS) (string, error) {
	path, f, err := createProfileFile(fsys, "bento-heap")
	if err != nil {
		return "", err
	}
	if err := pprof.Lookup("heap").WriteTo(f, 0); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

func (u *UI) takeProfileResult() {
	select {
	case body := <-u.profileDone:
		u.profiling = false
		u.perfNotice("CPU profile saved", body)
	default:
	}
}

func (u *UI) perfNotice(title, body string) {
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: title, Body: body, Info: true}})
}

func createProfileFile(fsys files.FS, prefix string) (string, files.File, error) {
	if fsys == nil {
		return "", nil, errors.New("this window has no files to write a profile to")
	}
	home, err := fsys.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	dir := filepath.Join(home, "Downloads")
	if _, err := fsys.Stat(dir); err != nil {
		dir = fsys.TempDir()
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.pprof", prefix, time.Now().Format("2006-01-02-1504")))
	f, err := fsys.Create(path)
	return path, f, err
}

func (u *UI) ShowCPUUse(terminal string) {
	v := &u.perfTab
	v.Init()
	v.Expanded["terminal:"+terminal] = true
	v.Reveal = terminal
	u.sink.Push(core.OpenPerformance{})
}
