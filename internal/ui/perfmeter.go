package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const perfMeterAlarm = perfProfileSeconds * 2

func (u *UI) perfMeter(gtx layout.Context, click *widget.Clickable) layout.Dimensions {
	if u.perf == nil || !u.state.Settings.Perf.Meter {
		return layout.Dimensions{}
	}
	last, ok := u.perf.Store().Last()
	if !ok {
		return layout.Dimensions{}
	}
	if click.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageDebug)
		u.Settings.DebugTab = 1
	}
	prefs := u.state.Settings.Perf
	parts := make([]string, 0, 4)
	if prefs.Shows(core.MeterCPU) {
		parts = append(parts, "bento "+perfPercent(last.CPU.Total))
	}
	if prefs.Shows(core.MeterMemory) {
		parts = append(parts, perfBytes(last.Mem.Footprint))
	}
	if prefs.Shows(core.MeterGPU) && last.GPUKnown {
		parts = append(parts, "GPU "+perfPercent(last.GPU))
	}
	if prefs.Shows(core.MeterTerminals) {
		total := 0.0
		for _, t := range last.Terminals {
			total += t.CPU
		}
		parts = append(parts, "terminals "+perfPercent(total))
	}
	if prefs.Shows(core.MeterThread) {
		parts = append(parts, "thread "+perfPercent(last.Busiest.CPU))
	}
	colour := theme.TextDim
	if pegged, ok := u.perf.Store().LastPegged(); ok && !pegged.End.Before(last.At.Add(-perfMeterAlarm)) {
		colour = theme.Batch
		parts = append(parts, "1 core "+perfPercent(pegged.Peak))
	}
	if f, ok := u.perf.Store().LastFreeze(); ok && !f.Start.Add(f.Length).Before(last.At.Add(-perfMeterAlarm)) {
		colour = theme.Danger
		parts = []string{"froze " + perfSeconds(f.Length)}
	}
	text := strings.Join(parts, " · ")
	if text == "" {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, click, "status:perf-meter", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Perf(), theme.IconInline, colour)
					}),
					kit.Hspace(5),
					layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, colour, text).Layout),
				)
			})
		}),
		kit.Hspace(14),
	)
}

func perfMeterSummary(p core.PerfSettings) string {
	names := map[string]string{
		core.MeterCPU: "bento 9%", core.MeterMemory: "486 MB", core.MeterGPU: "GPU 3%",
		core.MeterTerminals: "terminals 31%", core.MeterThread: "thread 93%",
	}
	parts := make([]string, 0, 3)
	for _, item := range p.MeterShown() {
		parts = append(parts, names[item])
	}
	return fmt.Sprintf("“%s”", strings.Join(parts, " · "))
}
