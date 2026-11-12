package ui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var perfRanges = []struct {
	name string
	d    time.Duration
}{
	{"1 min", time.Minute},
	{"5 min", 5 * time.Minute},
	{"15 min", 15 * time.Minute},
	{"1 h", time.Hour},
}

const (
	perfChartHeight     unit.Dp = 92
	perfSmallChart      unit.Dp = 62
	perfAxisWidth       unit.Dp = 56
	perfAxisHeight      unit.Dp = 14
	perfLegendHeight    unit.Dp = 16
	perfTargetFrameTime         = 16667 * time.Microsecond
)

type perfView struct {
	rangeBtns []widget.Clickable
	rangeIdx  int
	pause     widget.Clickable
	paused    bool
	frozenAt  time.Time

	copyText     widget.Clickable
	profile      widget.Clickable
	openTab      widget.Clickable
	gear         widget.Clickable
	gearOpen     bool
	meter        widget.Bool
	scrollAtOnce widget.Bool
	meterItem    map[string]*widget.Bool
	keepBtns     []widget.Clickable
	heat         widget.Bool
	heatBtns     []widget.Clickable
	busy         widget.Bool
	reveal       string
	terminalsY   int
	inTab        bool
	sandboxes    widget.Clickable

	list     widget.List
	hover    time.Time
	hovering bool
	hoverPos f32.Point
	hoverIn  int
	tags     []*int
	plots    []*chartPlot

	rows             map[string]*widget.Clickable
	expanded         map[string]bool
	hidden           map[string]bool
	startCharts      map[string]*flameChart
	zoomFrom, zoomTo time.Time
	dragFrom, dragTo time.Time
	dragging         bool
	resetZoom        widget.Clickable
}

func (v *perfView) init() {
	if v.rows == nil {
		v.rows = map[string]*widget.Clickable{}
		v.expanded = map[string]bool{}
		v.hidden = map[string]bool{}
		v.meterItem = map[string]*widget.Bool{}
		v.list.Axis = layout.Vertical
		v.rangeBtns = make([]widget.Clickable, len(perfRanges))
		v.keepBtns = make([]widget.Clickable, len(perfKeeps))
		v.heatBtns = make([]widget.Clickable, len(core.HeatChoices))
		v.rangeIdx = 1
	}
}

var perfKeeps = []struct {
	name string
	mins int
}{
	{"15 min", 15},
	{"1 h", 60},
	{"4 h", 240},
}

func (v *perfView) meterBool(item string, on bool) *widget.Bool {
	b, ok := v.meterItem[item]
	if !ok {
		b = &widget.Bool{Value: on}
		v.meterItem[item] = b
	}
	return b
}

func (v *perfView) row(id string) *widget.Clickable {
	if c, ok := v.rows[id]; ok {
		return c
	}
	c := &widget.Clickable{}
	v.rows[id] = c
	return c
}

func (v *perfView) tag(n int) *int {
	for len(v.tags) <= n {
		v.tags = append(v.tags, new(int))
	}
	return v.tags[n]
}

func (v *perfView) chart(n int) *chartPlot {
	for len(v.plots) <= n {
		v.plots = append(v.plots, &chartPlot{})
	}
	return v.plots[n]
}

func (v *perfView) window(now time.Time) (time.Duration, time.Time) {
	if v.zoomed() {
		return v.zoomTo.Sub(v.zoomFrom), v.zoomTo
	}
	d := perfRanges[v.rangeIdx].d
	if v.paused && !v.frozenAt.IsZero() {
		return d, v.frozenAt
	}
	return d, now.Truncate(time.Second)
}

func (v *perfView) zoomed() bool {
	return !v.zoomFrom.IsZero() && v.zoomTo.After(v.zoomFrom)
}

func (u *UI) layoutPerf(gtx layout.Context, v *perfView) layout.Dimensions {
	v.init()
	if u.perf == nil {
		return u.perfUnavailable(gtx)
	}
	store := u.perf.Store()
	for i := range v.rangeBtns {
		if v.rangeBtns[i].Clicked(gtx) {
			v.rangeIdx = i
			v.zoomFrom, v.zoomTo = time.Time{}, time.Time{}
		}
	}
	if v.resetZoom.Clicked(gtx) {
		v.zoomFrom, v.zoomTo = time.Time{}, time.Time{}
	}
	if v.pause.Clicked(gtx) {
		v.paused = !v.paused
		if last, ok := store.Last(); ok {
			v.frozenAt = last.At
		}
	}
	span, end := v.window(gtx.Now)
	samples := store.Samples(perf.DefaultKeep)
	samples = perfWindow(samples, span, end)
	if v.copyText.Clicked(gtx) {
		sm, _ := v.hoverSample(samples)
		copyText(gtx, perfAsText(samples, sm))
	}
	if v.profile.Clicked(gtx) {
		u.startCPUProfile()
	}
	if v.openTab.Clicked(gtx) {
		u.sink.Push(core.OpenPerformance{})
		u.closeDialog()
	}
	if v.gear.Clicked(gtx) {
		v.gearOpen = !v.gearOpen
		v.seedSettings(u.state.Settings.Perf)
	}
	u.perfSettingsChanges(gtx, v)
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})

	y := 0
	measured := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := w(gtx)
			y += d.Size.Y
			return d
		})
	}
	gap := func(dp unit.Dp) layout.FlexChild { return measured(layout.Spacer{Height: dp}.Layout) }
	dims := u.materialList(gtx, &v.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		y = 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			measured(func(gtx layout.Context) layout.Dimensions { return u.perfToolbar(gtx, v) }),
			measured(func(gtx layout.Context) layout.Dimensions { return u.perfGearPanel(gtx, v) }),
			gap(12),
			measured(func(gtx layout.Context) layout.Dimensions { return u.perfTiles(gtx, v, samples, store) }),
			gap(14),
			measured(func(gtx layout.Context) layout.Dimensions {
				return u.perfSection(gtx, "bento", "the app itself, including the terminal emulator")
			}),
			measured(func(gtx layout.Context) layout.Dimensions { return u.perfBentoCharts(gtx, v, samples, store) }),
			gap(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v.terminalsY = y
				return u.perfSection(gtx, "Terminals", "the programs running in them: shells, agents, and everything they start")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfTerminals(gtx, v, samples) }),
			vspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfSandboxSpeed(gtx, v) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfStarts(gtx, v, store) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfRecords(gtx, v, store) }),
		)
	})
	if v.reveal != "" && v.terminalsY > 0 {
		v.list.Position.First, v.list.Position.Offset = 0, v.terminalsY
		v.list.Position.BeforeEnd = true
		v.reveal = ""
		u.wakeAt(gtx.Now)
	}
	return dims
}

func (u *UI) PerfShown() bool {
	if u.perf == nil {
		return false
	}
	if u.state.Settings.Perf.Meter {
		return true
	}
	if u.dialog.kind == dialogSettings && u.settings.page == pageDebug && u.settings.debugTab == 1 {
		return true
	}
	tab, ok := u.state.ActiveTab()
	return ok && tab.Kind() == core.PanePerf
}

func (u *UI) perfUnavailable(gtx layout.Context) layout.Dimensions {
	return u.area("perf:unavailable", u.label(theme.FontUI, theme.TextSize, theme.TextDim,
		"Performance is measured on macOS only; this build cannot read its own CPU and memory.").Layout)(gtx)
}

func (u *UI) perfToolbar(gtx layout.Context, v *perfView) layout.Dimensions {
	names := make([]string, len(perfRanges))
	ids := make([]string, len(perfRanges))
	btns := make([]*widget.Clickable, len(perfRanges))
	for i, r := range perfRanges {
		names[i], ids[i], btns[i] = r.name, r.name, &v.rangeBtns[i]
	}
	live := "Live · every 1 s"
	if v.paused {
		live = "Paused · recording carries on"
	}
	pause := "Pause"
	if v.paused {
		pause = "Resume"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.segmented(gtx, "perf:range", btns, names, ids, v.rangeIdx)
		}),
		hspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					status := core.Idle
					if v.paused {
						status = core.Done
					}
					return u.dotSized(gtx, status, v.paused, theme.DotSmall)
				}),
				hspace(6),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, live).Layout),
			)
		}),
		hspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &v.pause, "btn:perf-pause", pause, false)
		}),
		hspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !v.zoomed() {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &v.resetZoom, "btn:perf-reset-zoom", "Reset zoom", false)
				}),
				hspace(6),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &v.gear, "btn:perf-gear", u.icons.settings, v.gearOpen, 26)
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.inTab {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &v.openTab, "btn:perf-open-tab", "Open as Tab", false)
				}),
				hspace(8),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &v.copyText, "btn:perf-copy", "Copy as Text", false)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &v.profile, "btn:perf-profile", "Record CPU Profile…", false)
		}),
	)
}

func (u *UI) perfSection(gtx layout.Context, name, sub string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, name).Layout),
		hspace(10),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
	)
}

func perfWindow(samples []perf.Sample, span time.Duration, end time.Time) []perf.Sample {
	cut := end.Add(-span)
	out := samples[:0:0]
	for _, s := range samples {
		if !s.At.Before(cut) && !s.At.After(end) {
			out = append(out, s)
		}
	}
	return out
}

func (v *perfView) hoverSample(samples []perf.Sample) (perf.Sample, bool) {
	if len(samples) == 0 {
		return perf.Sample{}, false
	}
	if !v.hovering {
		return samples[len(samples)-1], true
	}
	best, bestGap := samples[0], time.Duration(math.MaxInt64)
	for _, s := range samples {
		if gap := abs(s.At.Sub(v.hover)); gap < bestGap {
			best, bestGap = s, gap
		}
	}
	return best, true
}

func abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func (u *UI) perfTiles(gtx layout.Context, v *perfView, samples []perf.Sample, store *perf.Store) layout.Dimensions {
	last, ok := v.hoverSample(samples)
	if !ok {
		return u.area("perf:empty", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
			"Recording since launch; the first samples arrive a second apart.").Layout)(gtx)
	}
	var avg, peak float64
	for _, s := range samples {
		avg += s.CPU.Total
		peak = max(peak, s.CPU.Total)
	}
	if len(samples) > 0 {
		avg /= float64(len(samples))
	}
	var termCPU float64
	var termMem uint64
	var procs int
	for _, t := range last.Terminals {
		termCPU += t.CPU
		termMem += t.Mem
		procs += t.Procs
	}
	freezes := 0
	var longest time.Duration
	span, end := v.window(gtx.Now)
	for _, f := range store.Freezes() {
		if f.Start.After(end.Add(-span)) {
			freezes++
			longest = max(longest, f.Length)
		}
	}
	frame := perfMillis(last.FrameP95)
	frameSub := "60 fps"
	alarm := false
	if freezes > 0 {
		frameSub = fmt.Sprintf("%s · longest %s", plural(freezes, "freeze", "freezes"), perfSeconds(longest))
		alarm = true
	}
	cpuSub := fmt.Sprintf("avg %s · peak %s", perfPercent(avg), perfPercent(peak))
	cpuAlarm := false
	for _, p := range store.Pegged() {
		if p.End.After(end.Add(-span)) {
			cpuSub = "one core pegged " + perfSeconds(p.Duration())
			cpuAlarm = true
			break
		}
	}
	tiles := []struct {
		name, value, sub string
		alarm            color.NRGBA
	}{
		{"bento CPU", perfPercent(last.CPU.Total), cpuSub, alarmColour(cpuAlarm, theme.Batch)},
		{"bento memory", perfBytes(last.Mem.Footprint), fmt.Sprintf("Go %s · outside %s", perfBytesShort(last.Mem.GoHeap+last.Mem.GoRuntime), perfBytesShort(last.Mem.Outside)), theme.TextDim},
		{"Goroutines", fmt.Sprintf("%d", last.Goroutines), fmt.Sprintf("busiest thread %s", perfPercent(last.Busiest.CPU)), theme.TextDim},
		{"Frame time p95", frame, frameSub, alarmColour(alarm, theme.Danger)},
		{"Terminals", fmt.Sprintf("%s · %s", perfPercent(termCPU), perfBytesShort(termMem)), fmt.Sprintf("%s · %d procs", plural(len(last.Terminals), "terminal", "terminals"), procs), theme.TextDim},
	}
	children := make([]layout.FlexChild, 0, len(tiles)*2)
	for i, t := range tiles {
		if i > 0 {
			children = append(children, hspace(8))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.perfTile(gtx, t.name, t.value, t.sub, t.alarm)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}

func alarmColour(on bool, colour color.NRGBA) color.NRGBA {
	if on {
		return colour
	}
	return theme.TextDim
}

func (u *UI) perfTile(gtx layout.Context, name, value, sub string, subColour color.NRGBA) layout.Dimensions {
	return u.box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 10, Right: 10, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout),
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, value).Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, subColour, sub).Layout),
			)
		})
	})
}

func (v *perfView) seedSettings(p core.PerfSettings) {
	v.meter.Value = p.Meter
	v.scrollAtOnce.Value = !p.ScrollOnTick
	v.heat.Value = p.HeatShare != core.HeatOff
	v.busy.Value = !p.BusyOff
	for _, item := range perfMeterItems {
		v.meterBool(item.id, p.Shows(item.id)).Value = p.Shows(item.id)
	}
}

var perfMeterItems = []struct{ id, name string }{
	{core.MeterCPU, "CPU"},
	{core.MeterMemory, "Memory"},
	{core.MeterGPU, "GPU"},
	{core.MeterTerminals, "Terminals"},
	{core.MeterThread, "Busiest thread"},
}

func (u *UI) perfSettingsChanges(gtx layout.Context, v *perfView) {
	if !v.gearOpen {
		return
	}
	cur := u.state.Settings.Perf
	want := cur
	changed := false
	if v.meter.Update(gtx) {
		want.Meter = v.meter.Value
		changed = true
	}
	for _, item := range perfMeterItems {
		if v.meterBool(item.id, cur.Shows(item.id)).Update(gtx) {
			want.MeterItems = v.chosenItems(cur)
			if len(want.MeterItems) == 0 {
				want.Meter = false
				v.meter.Value = false
			}
			changed = true
		}
	}
	if v.scrollAtOnce.Update(gtx) {
		want.ScrollOnTick = !v.scrollAtOnce.Value
		changed = true
	}
	if v.heat.Update(gtx) {
		want.HeatShare = core.HeatOff
		if v.heat.Value {
			want.HeatShare = 0
		}
		changed = true
	}
	for i := range v.heatBtns {
		if v.heatBtns[i].Clicked(gtx) {
			want.HeatShare = core.HeatChoices[i]
			if want.HeatShare == core.HeatDefault {
				want.HeatShare = 0
			}
			v.heat.Value = true
			changed = true
		}
	}
	if v.busy.Update(gtx) {
		want.BusyOff = !v.busy.Value
		changed = true
	}
	for i := range v.keepBtns {
		if v.keepBtns[i].Clicked(gtx) {
			want.Keep = perfKeeps[i].mins
			changed = true
			if u.perf != nil {
				u.perf.Store().SetKeep(time.Duration(perfKeeps[i].mins) * time.Minute)
			}
		}
	}
	if changed {
		u.sink.Push(core.SetPerfSettings{Settings: want})
	}
}

func (v *perfView) chosenItems(cur core.PerfSettings) []string {
	out := make([]string, 0, len(perfMeterItems))
	for _, item := range perfMeterItems {
		if v.meterBool(item.id, cur.Shows(item.id)).Value {
			out = append(out, item.id)
		}
	}
	return out
}

func (u *UI) perfGearPanel(gtx layout.Context, v *perfView) layout.Dimensions {
	if !v.gearOpen {
		return layout.Dimensions{}
	}
	cur := u.state.Settings.Perf
	keepIdx := 1
	for i, k := range perfKeeps {
		if cur.Keep == k.mins {
			keepIdx = i
		}
	}
	btns := make([]*widget.Clickable, len(perfKeeps))
	names := make([]string, len(perfKeeps))
	ids := make([]string, len(perfKeeps))
	for i := range perfKeeps {
		btns[i], names[i], ids[i] = &v.keepBtns[i], perfKeeps[i].name, perfKeeps[i].name
	}
	return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
						"Recording runs from launch, so the charts already have the last hour when you open them.").Layout),
					vspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Keep").Layout),
							hspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.segmented(gtx, "perf:keep", btns, names, ids, keepIdx)
							}),
							hspace(10),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
								"in memory only, gone when bento quits").Layout),
						)
					}),
					vspace(8),
					layout.Rigid(u.checkbox("perf:meter", &v.meter, "Show a meter in the status bar, left of Claude usage")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.meter.Value {
							return layout.Dimensions{}
						}
						children := make([]layout.FlexChild, 0, len(perfMeterItems)*2)
						for _, item := range perfMeterItems {
							children = append(children,
								layout.Rigid(u.checkbox("perf:meter-item:"+item.id, v.meterBool(item.id, cur.Shows(item.id)), item.name)),
								hspace(12))
						}
						return layout.Inset{Left: 24, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.meter.Value {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 24, Top: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
							perfMeterSummary(cur)+" · amber while a core is pegged, red for a minute after a freeze").Layout)
					}),
					vspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfHeatControls(gtx, v, cur) }),
					vspace(8),
					layout.Rigid(u.checkbox("perf:scroll-at-once", &v.scrollAtOnce, "Draw a scroll the moment it arrives")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 24, Top: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
							"off: on the display's next tick, as before · every scroll is a line in ~/Library/Logs/bento/scroll.jsonl").Layout)
					}),
				)
			})
		})
	})
}

func (u *UI) perfHeatControls(gtx layout.Context, v *perfView, cur core.PerfSettings) layout.Dimensions {
	names := make([]string, len(core.HeatChoices))
	ids := make([]string, len(core.HeatChoices))
	btns := make([]*widget.Clickable, len(core.HeatChoices))
	at := 0
	for i, n := range core.HeatChoices {
		names[i] = fmt.Sprintf("%d%%", n)
		ids[i] = strconv.Itoa(n)
		btns[i] = &v.heatBtns[i]
		if cur.HeatThreshold() == float64(n) {
			at = i
		}
	}
	note := func(text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Top: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.checkbox("perf:heat", &v.heat, "Mark agents and worktrees that use more than")),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !v.heat.Value {
						return layout.Dimensions{}
					}
					return u.segmented(gtx, "perf:heat-share", btns, names, ids, at)
				}),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !v.heat.Value {
						return layout.Dimensions{}
					}
					return u.label(theme.FontUI, theme.TextSize, theme.Text, "of the Mac").Layout(gtx)
				}),
			)
		}),
		note("An orange chip and the row's share of the whole Mac, where 100% is every core, while its programs use that much and for 20 seconds after. A click opens it here."),
		vspace(8),
		layout.Rigid(u.checkbox("perf:busy", &v.busy, "Say in the status bar when the Mac is busy")),
		note("Above 85% of its cores. Click it, or Find Action › Show CPU Use, to see who uses them."),
	)
}
