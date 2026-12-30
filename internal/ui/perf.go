package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	perfChartHeight     unit.Dp = 92
	perfSmallChart      unit.Dp = 62
	perfAxisWidth       unit.Dp = 56
	perfAxisHeight      unit.Dp = 14
	perfLegendHeight    unit.Dp = 16
	perfTargetFrameTime         = 16667 * time.Microsecond
)

func (u *UI) LayoutPerf(gtx layout.Context, v *settingsview.PerfView) layout.Dimensions {
	v.Init()
	if u.perf == nil {
		return u.perfUnavailable(gtx)
	}
	store := u.perf.Store()
	for i := range v.RangeBtns {
		if v.RangeBtns[i].Clicked(gtx) {
			v.RangeIdx = i
			v.ZoomFrom, v.ZoomTo = time.Time{}, time.Time{}
		}
	}
	if v.ResetZoom.Clicked(gtx) {
		v.ZoomFrom, v.ZoomTo = time.Time{}, time.Time{}
	}
	if v.Pause.Clicked(gtx) {
		v.Paused = !v.Paused
		if last, ok := store.Last(); ok {
			v.FrozenAt = last.At
		}
	}
	span, end := v.Window(gtx.Now)
	samples := store.Samples(perf.DefaultKeep)
	samples = perfWindow(samples, span, end)
	if v.CopyText.Clicked(gtx) {
		sm, _ := v.HoverSample(samples)
		uiview.CopyText(gtx, perfAsText(samples, sm))
	}
	if v.Profile.Clicked(gtx) {
		u.startCPUProfile()
	}
	if v.OpenTab.Clicked(gtx) {
		u.sink.Push(core.OpenPerformance{})
		u.CloseDialog()
	}
	if v.Gear.Clicked(gtx) {
		v.GearOpen = !v.GearOpen
		v.SeedSettings(u.state.Settings.Perf)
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
	if v == &u.perfTab {
		u.perfRead.Laid(gtx, 1)
	}
	dims := u.MaterialList(gtx, &v.List, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		y = 0
		page := layout.Inset{}
		if v.InTab {
			page = layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: kit.TabTop, Bottom: kit.TabFoot}
			y = gtx.Dp(kit.TabTop)
		}
		return page.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				measured(func(gtx layout.Context) layout.Dimensions { return u.perfHead(gtx, v, store) }),
				measured(func(gtx layout.Context) layout.Dimensions { return u.perfToolbar(gtx, v) }),
				measured(func(gtx layout.Context) layout.Dimensions { return u.perfGearPanel(gtx, v) }),
				gap(12),
				measured(func(gtx layout.Context) layout.Dimensions { return u.perfTiles(gtx, v, samples, store) }),
				gap(14),
				measured(func(gtx layout.Context) layout.Dimensions {
					return u.perfSection(gtx, "bento", "the app itself, including the terminal emulator")
				}),
				gap(8),
				measured(func(gtx layout.Context) layout.Dimensions { return u.perfBentoCharts(gtx, v, samples, store) }),
				gap(16),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					v.TerminalsY = y
					return u.perfSection(gtx, "Terminals", "the programs running in them: shells, agents, and everything they start")
				}),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfTerminals(gtx, v, samples) }),
				kit.Vspace(16),
				layout.Rigid(u.perfRemEnvs),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfSandboxSpeed(gtx, v) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfStarts(gtx, v, store) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfRecords(gtx, v, store) }),
			)
		})
	})
	if v.Reveal != "" && v.TerminalsY > 0 {
		v.List.Position.First, v.List.Position.Offset = 0, v.TerminalsY
		v.List.Position.BeforeEnd = true
		v.Reveal = ""
		u.WakeAt(gtx.Now)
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
	if u.dialog.kind == uiview.DialogSettings && u.Settings.Page == uiview.PageDebug && u.Settings.DebugTab == 1 {
		return true
	}
	tab, ok := u.state.ActiveTab()
	return ok && tab.Kind() == core.PanePerf
}

func (u *UI) perfUnavailable(gtx layout.Context) layout.Dimensions {
	return u.Area("perf:unavailable", u.Label(theme.FontUI, theme.TextSize, theme.TextDim,
		"Performance is measured on macOS only; this build cannot read its own CPU and memory.").Layout)(gtx)
}

func (u *UI) perfHead(gtx layout.Context, v *settingsview.PerfView, store *perf.Store) layout.Dimensions {
	if !v.InTab {
		return layout.Dimensions{}
	}
	last, _ := store.Last()
	words, ink := perfVerdict(gtx.Now, store.Freezes(), store.Pegged(), last)
	return layout.Inset{Bottom: kit.TabHeadGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TabHeadView(gtx, kit.TabHead{ID: "perf", Title: "Performance", Lead: words, LeadInk: ink, Actions: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.CopyText, "btn:perf-copy", "Copy as Text", false)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.Profile, "btn:perf-profile", "Record CPU Profile…", false)
				}),
			)
		}})
	})
}

func perfVerdict(now time.Time, freezes []perf.Freeze, pegged []perf.Pegged, last perf.Sample) (string, color.NRGBA) {
	today := func(t time.Time) bool {
		y, m, d := t.In(now.Location()).Date()
		ny, nm, nd := now.Date()
		return y == ny && m == nm && d == nd
	}
	n, longest := 0, time.Duration(0)
	for _, f := range freezes {
		if today(f.Start) {
			n, longest = n+1, max(longest, f.Length)
		}
	}
	var busy time.Duration
	for _, p := range pegged {
		if today(p.End) {
			busy = max(busy, p.Duration())
		}
	}
	core := ""
	if busy > 0 {
		core = " One core was pegged for " + perfSeconds(busy) + "."
	}
	switch {
	case n == 1:
		return "1 freeze today, " + perfSeconds(longest) + "." + core, theme.Danger
	case n > 1:
		return fmt.Sprintf("%d freezes today, the longest %s.", n, perfSeconds(longest)) + core, theme.Danger
	case busy > 0:
		return "Nothing froze today." + core, theme.Batch
	case last.At.IsZero():
		return "Nothing froze today.", theme.TextDim
	}
	return "Nothing froze today. bento takes " + perfPercent(last.CPU.Total) + " of a core and " + perfBytes(last.Mem.Footprint) + " of memory.", theme.TextDim
}

func (u *UI) perfToolbar(gtx layout.Context, v *settingsview.PerfView) layout.Dimensions {
	names := make([]string, len(settingsview.PerfRanges))
	ids := make([]string, len(settingsview.PerfRanges))
	btns := make([]*widget.Clickable, len(settingsview.PerfRanges))
	for i, r := range settingsview.PerfRanges {
		names[i], ids[i], btns[i] = r.Name, r.Name, &v.RangeBtns[i]
	}
	live := "Live, every second"
	if v.Paused {
		live = "Paused. Recording carries on."
	}
	pause := "Pause"
	if v.Paused {
		pause = "Resume"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Segmented(gtx, "perf:range", btns, names, ids, v.RangeIdx)
		}),
		kit.Hspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					status := core.Idle
					if v.Paused {
						status = core.Done
					}
					return u.DotSized(gtx, status, v.Paused, theme.DotSmall)
				}),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, live).Layout),
			)
		}),
		kit.Hspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &v.Pause, "btn:perf-pause", pause, false)
		}),
		kit.Hspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !v.Zoomed() {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.ResetZoom, "btn:perf-reset-zoom", "Reset Zoom", false)
				}),
				kit.Hspace(6),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.Gear, "btn:perf-gear", u.icons.Settings, v.GearOpen, 26)
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.InTab {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.OpenTab, "btn:perf-open-tab", "Open as Tab", false)
				}),
				kit.Hspace(8),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.InTab {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.CopyText, "btn:perf-copy", "Copy as Text", false)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.Profile, "btn:perf-profile", "Record CPU Profile…", false)
				}),
			)
		}),
	)
}

func (u *UI) perfSection(gtx layout.Context, name, sub string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, name).Layout),
		kit.Hspace(10),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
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

func (u *UI) perfTiles(gtx layout.Context, v *settingsview.PerfView, samples []perf.Sample, store *perf.Store) layout.Dimensions {
	last, ok := v.HoverSample(samples)
	if !ok {
		return u.Area("perf:empty", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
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
	span, end := v.Window(gtx.Now)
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
		frameSub = fmt.Sprintf("%s, longest %s", kit.Plural(freezes, "freeze", "freezes"), perfSeconds(longest))
		alarm = true
	}
	cpuSub := fmt.Sprintf("avg %s, peak %s", perfPercent(avg), perfPercent(peak))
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
		{"bento memory", perfBytes(last.Mem.Footprint), fmt.Sprintf("Go %s, outside %s", perfBytesShort(last.Mem.GoHeap+last.Mem.GoRuntime), perfBytesShort(last.Mem.Outside)), theme.TextDim},
		{"Goroutines", fmt.Sprintf("%d", last.Goroutines), fmt.Sprintf("busiest thread %s", perfPercent(last.Busiest.CPU)), theme.TextDim},
		{"Frame time p95", frame, frameSub, alarmColour(alarm, theme.Danger)},
		{"Terminals", fmt.Sprintf("%s, %s", perfPercent(termCPU), perfBytesShort(termMem)), fmt.Sprintf("%s, %d procs", kit.Plural(len(last.Terminals), "terminal", "terminals"), procs), theme.TextDim},
	}
	children := make([]layout.FlexChild, 0, len(tiles)*2)
	for i, t := range tiles {
		if i > 0 {
			children = append(children, kit.Hspace(12))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.perfTile(gtx, t.name, t.value, t.sub, t.alarm)
		}))
	}
	return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 16, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})
	})
}

func alarmColour(on bool, colour color.NRGBA) color.NRGBA {
	if on {
		return colour
	}
	return theme.TextDim
}

func (u *UI) perfTile(gtx layout.Context, name, value, sub string, subColour color.NRGBA) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout),
		layout.Rigid(u.Label(theme.Digits(theme.FontUIBold), theme.TextSizeDisplay, theme.Text, value).Layout),
		layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, subColour, sub).Layout),
	)
}

func (u *UI) perfSettingsChanges(gtx layout.Context, v *settingsview.PerfView) {
	if !v.GearOpen {
		return
	}
	cur := u.state.Settings.Perf
	want := cur
	changed := false
	if v.Meter.Update(gtx) {
		want.Meter = v.Meter.Value
		changed = true
	}
	for _, item := range settingsview.PerfMeterItems {
		if v.MeterBool(item.ID, cur.Shows(item.ID)).Update(gtx) {
			want.MeterItems = v.ChosenItems(cur)
			if len(want.MeterItems) == 0 {
				want.Meter = false
				v.Meter.Value = false
			}
			changed = true
		}
	}
	if v.ScrollAtOnce.Update(gtx) {
		want.ScrollOnTick = !v.ScrollAtOnce.Value
		changed = true
	}
	if v.Heat.Update(gtx) {
		want.HeatShare = core.HeatOff
		if v.Heat.Value {
			want.HeatShare = 0
		}
		changed = true
	}
	for i := range v.HeatBtns {
		if v.HeatBtns[i].Clicked(gtx) {
			want.HeatShare = core.HeatChoices[i]
			if want.HeatShare == core.HeatDefault {
				want.HeatShare = 0
			}
			v.Heat.Value = true
			changed = true
		}
	}
	if v.Busy.Update(gtx) {
		want.BusyOff = !v.Busy.Value
		changed = true
	}
	for i := range v.KeepBtns {
		if v.KeepBtns[i].Clicked(gtx) {
			want.Keep = settingsview.PerfKeeps[i].Mins
			changed = true
			if u.perf != nil {
				u.perf.Store().SetKeep(time.Duration(settingsview.PerfKeeps[i].Mins) * time.Minute)
			}
		}
	}
	if changed {
		u.sink.Push(core.SetPerfSettings{Settings: want})
	}
}

func (u *UI) perfGearPanel(gtx layout.Context, v *settingsview.PerfView) layout.Dimensions {
	if !v.GearOpen {
		return layout.Dimensions{}
	}
	cur := u.state.Settings.Perf
	keepIdx := 1
	for i, k := range settingsview.PerfKeeps {
		if cur.Keep == k.Mins {
			keepIdx = i
		}
	}
	names := make([]string, len(settingsview.PerfKeeps))
	keepIDs := make([]string, len(settingsview.PerfKeeps))
	for i := range settingsview.PerfKeeps {
		names[i], keepIDs[i] = settingsview.PerfKeeps[i].Name, "perf:keep:"+settingsview.PerfKeeps[i].Name
	}
	heatNames := make([]string, len(core.HeatChoices))
	heatIDs := make([]string, len(core.HeatChoices))
	heatAt := 0
	for i, n := range core.HeatChoices {
		heatNames[i], heatIDs[i] = fmt.Sprintf("%d%%", n), "perf:heat-share:"+strconv.Itoa(n)
		if cur.HeatThreshold() == float64(n) {
			heatAt = i
		}
	}
	rows := []settingsview.LookRow{
		{ID: "perf:keep", Label: "Keep", Line: "Recording runs from launch, so the charts already have the last hour; in memory only, gone when bento quits.",
			Control: func(gtx layout.Context) layout.Dimensions {
				return u.LevelTrack(gtx, v.KeepBtns[:], nil, keepIDs, names, keepIdx, kit.ArrowChooses, "", nil)
			}},
		{ID: "perf:meter-row", Label: "Show a meter in the status bar", Line: "Left of Claude usage.",
			Control: func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, "perf:meter", &v.Meter) }},
	}
	if v.Meter.Value {
		for _, item := range settingsview.PerfMeterItems {
			rows = append(rows, settingsview.LookRow{ID: "perf:meter-item-row:" + item.ID, Label: item.Name, Indent: true,
				Control: func(gtx layout.Context) layout.Dimensions {
					return u.Switch(gtx, "perf:meter-item:"+item.ID, v.MeterBool(item.ID, cur.Shows(item.ID)))
				}})
		}
		rows[len(rows)-1].Line = perfMeterSummary(cur) + " · amber while a core is pegged, red for a minute after a freeze."
	}
	heat := settingsview.LookRow{ID: "perf:heat-row", Label: "Mark agents and worktrees that use more than",
		Line: "An orange chip and the row's share of the whole Mac (100% is every core), while its programs use that much and 20 s after.",
		Control: func(gtx layout.Context) layout.Dimensions {
			sw := func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, "perf:heat", &v.Heat) }
			if !v.Heat.Value {
				return sw(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(sw),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LevelTrack(gtx, v.HeatBtns[:], nil, heatIDs, heatNames, heatAt, kit.ArrowChooses, "", nil)
				}),
				kit.Hspace(8),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "of the Mac").Layout),
			)
		}}
	rows = append(rows, heat,
		settingsview.LookRow{ID: "perf:busy-row", Label: "Say in the status bar when the Mac is busy", Line: "Above 85% of its cores. Click it, or Find Action › Show CPU Use, to see who uses them.",
			Control: func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, "perf:busy", &v.Busy) }},
		settingsview.LookRow{ID: "perf:scroll-row", Label: "Draw a scroll the moment it arrives", Line: "Off: on the display's next tick · every scroll is a line in " + osdirs.LogShown("scroll.jsonl") + ".",
			Control: func(gtx layout.Context) layout.Dimensions {
				return u.Switch(gtx, "perf:scroll-at-once", &v.ScrollAtOnce)
			}},
	)
	return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(rows))
		wells := make([]int, len(rows))
		for i := range wells {
			wells[i] = 1
		}
		for i := range rows {
			children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return settingsview.InWellAt(gtx, wells, i, func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, rows[i]) })
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) readPerf(e key.Event) bool { return u.perfRead.Key(&u.perfTab.List.List, e) }
