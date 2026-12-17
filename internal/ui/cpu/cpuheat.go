package cpu

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const cpuTipCommands = 3

const cpuChipPins = 1.3

type CpuMarkState struct {
	Click widget.Clickable
	Tip   kit.Tooltip
}

func (u *CPU) HeatOf(key string) (perf.HeatMark, bool) {
	if u.Perf() == nil {
		return perf.HeatMark{}, false
	}
	return u.Perf().Store().HeatOf(key)
}

func (u *CPU) cpuMark(gtx layout.Context, click *widget.Clickable, tip *kit.Tooltip, id string, m perf.HeatMark, reveal string) layout.Dimensions {
	if click.Clicked(gtx) && reveal != "" {
		u.ShowCPUUse(reveal)
	}
	return u.HoverArea(gtx, tip, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
			return u.cpuMarkFace(gtx, m, click.Hovered() || tip.Pinned)
		}))
	})
}

func (u *CPU) cpuRowTip(gtx layout.Context, ms *CpuMarkState, key, id string, row image.Point, content func(perf.HeatMark) layout.Widget) {
	if !ms.Tip.Showing(gtx.Now) || u.Modal() != "" {
		return
	}
	if m, ok := u.HeatOf(key); ok {
		u.TooltipBox(gtx, "tooltip:"+id, row, kit.TipRight, 440, content(m))
	}
}

func (u *CPU) cpuMarkFace(gtx layout.Context, m perf.HeatMark, over bool) layout.Dimensions {
	heat, words := theme.CPUHeat, theme.TextDim
	if over {
		heat, words = kit.InkOver(heat), kit.InkOver(words)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(kit.BadgeGlyph)
			u.cpuChipIn(gtx, px, heat)
			return layout.Dimensions{Size: image.Pt(px, px)}
		}),
		layout.Rigid(layout.Spacer{Width: 3}.Layout),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, words, macPercent(m.OfMac())).Layout),
	)
}

func macPercent(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1f%%", v)
	}
	return fmt.Sprintf("%.0f%%", v)
}

func coresOf(cpu float64, n int) string {
	return fmt.Sprintf("%.1f of %d cores", cpu/100, n)
}

func (u *CPU) TileCPUMark(gtx layout.Context, terminal string) layout.Dimensions {
	m, ok := u.HeatOf(perf.HeatTerminal(terminal))
	if !ok {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox("cpu:tile:"+terminal, func(gtx layout.Context) layout.Dimensions {
		return u.cpuMarkFace(gtx, m, false)
	}))
}

func (u *CPU) cpuChip(gtx layout.Context, px int) { u.cpuChipIn(gtx, px, theme.CPUHeat) }

func (u *CPU) cpuChipIn(gtx layout.Context, px int, ink color.NRGBA) {
	w := kit.BadgeStrokeWidth(px)
	u.Strokes.Glyph(gtx, kit.StrokeChip, px, w, ink)
	u.Strokes.Glyph(gtx, kit.StrokeChipPins, px, float32(px)*cpuChipPins/12, ink)
	u.Strokes.Glyph(gtx, kit.FillChipDie, px, w, ink)
}

func (u *CPU) terminalCPUTip(terminal string, m perf.HeatMark, click bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var rows []cpuTipRow
		for _, p := range u.cpuPrograms(terminal, cpuTipCommands) {
			kind := ""
			if p.N > 1 {
				kind = fmt.Sprintf("×%d", p.N)
			}
			rows = append(rows, cpuTipRow{name: p.Text, kind: kind, cpu: p.Cpu, mono: true})
		}
		head := fmt.Sprintf("%s of the Mac · %s · for %s", macPercent(m.OfMac()), coresOf(m.CPU, m.Cores), sinceText(m.Since, gtx.Now))
		return u.cpuTip(gtx, head, rows, m.Cores, click)
	}
}

func (u *CPU) groupCPUTip(name string, m perf.HeatMark, click bool, in func(perf.HeatRank) bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var rows []cpuTipRow
		for _, r := range u.heatRanked() {
			if !in(r) {
				continue
			}
			title, kind := u.terminalTitle(r.ID)
			rows = append(rows, cpuTipRow{name: title, kind: kind, cpu: r.CPU})
		}
		head := fmt.Sprintf("%s: %s of the Mac · %s", name, macPercent(m.OfMac()), coresOf(m.CPU, m.Cores))
		return u.cpuTip(gtx, head, rows, m.Cores, click)
	}
}

type cpuTipRow struct {
	name, kind string
	cpu        float64
	mono       bool
}

const cpuTipLetters = 52

func (u *CPU) cpuTip(gtx layout.Context, head string, rows []cpuTipRow, cores int, click bool) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, head).Layout)}
	for _, r := range rows {
		children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			face, name := theme.FontUI, r.name
			if r.mono {
				face, name = theme.FontMono, CutMiddle(r.name, cpuTipLetters)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(face, theme.TextSizeSmall, theme.TextDim, name)
					l.MaxLines = 1
					if r.kind == "" {
						return l.Layout(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, l.Layout),
						kit.Hspace(6),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.kind).Layout),
					)
				}),
				kit.Hspace(12),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, macPercent(perf.MacLoad{Cores: cores}.Share(r.cpu))).Layout),
			)
		}))
	}
	if click {
		children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click to open it in Performance").Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *CPU) heatRanked() []perf.HeatRank {
	if u.Perf() == nil {
		return nil
	}
	u.heatRankedBuf = u.Perf().Store().HeatRanked(u.heatRankedBuf[:0])
	return u.heatRankedBuf
}

func (u *CPU) heaviestIn(in func(perf.HeatRank) bool) string {
	for _, r := range u.heatRanked() {
		if in(r) {
			return r.ID
		}
	}
	return ""
}

func (u *CPU) terminalTitle(id string) (title, kind string) {
	switch {
	case id == string(core.CallerConcierge):
		return "Concierge", ""
	case strings.HasPrefix(id, "service:"):
		_, name, _ := strings.Cut(strings.TrimPrefix(id, "service:"), "\x00")
		return name, "sandbox service"
	}
	if ag, ok := u.State().AgentForPane(core.ID(id)); ok {
		return u.State().AgentTitle(ag.ID), ""
	}
	if _, wt, _, ok := u.State().Pane(core.ID(id)); ok {
		if tab, ok := u.State().TabOfPane(core.ID(id)); ok && tab.Title != "" {
			return wt.DisplayName() + " · " + tab.Title, "shell tab"
		}
		return wt.DisplayName(), "shell tab"
	}
	return "a terminal", ""
}

func (u *CPU) AgentCPUMark(gtx layout.Context, ms *CpuMarkState, label string, ag core.Agent) (layout.Dimensions, bool) {
	terminal := string(ag.PaneID)
	m, ok := u.HeatOf(perf.HeatTerminal(terminal))
	if !ok {
		return layout.Dimensions{}, false
	}
	return u.cpuMark(gtx, &ms.Click, &ms.Tip, label, m, terminal), true
}

func (u *CPU) WorktreeCPUMark(gtx layout.Context, ms *CpuMarkState, spaceName string, wt *core.Worktree) layout.Dimensions {
	m, ok := u.HeatOf(perf.HeatWorktree(string(wt.ID)))
	if !ok {
		return layout.Dimensions{}
	}
	id, label := string(wt.ID), "cpu:worktree:"+spaceName+"/"+wt.DisplayName()
	reveal := u.heaviestIn(func(r perf.HeatRank) bool { return r.WorktreeID == id })
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.cpuMark(gtx, &ms.Click, &ms.Tip, label, m, reveal)
	})
}

func (u *CPU) SpaceCPUMark(gtx layout.Context, ms *CpuMarkState, sp *core.Space) layout.Dimensions {
	m, ok := u.HeatOf(perf.HeatSpace(string(sp.ID)))
	if !ok {
		return layout.Dimensions{}
	}
	id, label := string(sp.ID), "cpu:space:"+sp.Name
	reveal := u.heaviestIn(func(r perf.HeatRank) bool { return r.SpaceID == id })
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.cpuMark(gtx, &ms.Click, &ms.Tip, label, m, reveal)
	})
}

func (u *CPU) AgentCPUTip(gtx layout.Context, ms *CpuMarkState, ag *core.Agent, row image.Point) {
	if !ms.Tip.Showing(gtx.Now) {
		return
	}
	terminal := string(ag.PaneID)
	u.cpuRowTip(gtx, ms, perf.HeatTerminal(terminal), "cpu:agent:"+string(ag.ID), row, func(m perf.HeatMark) layout.Widget {
		return u.terminalCPUTip(terminal, m, true)
	})
}

func (u *CPU) AgentCPUBox(ag core.Agent) layout.Widget {
	terminal := string(ag.PaneID)
	m, ok := u.HeatOf(perf.HeatTerminal(terminal))
	if !ok {
		return nil
	}
	return u.terminalCPUTip(terminal, m, false)
}

func (u *CPU) WorktreeCPUBox(wt *core.Worktree) layout.Widget {
	id := string(wt.ID)
	m, ok := u.HeatOf(perf.HeatWorktree(id))
	if !ok {
		return nil
	}
	return u.groupCPUTip(wt.DisplayName(), m, false, func(r perf.HeatRank) bool { return r.WorktreeID == id })
}

func (u *CPU) WorktreeCPUTip(gtx layout.Context, ms *CpuMarkState, spaceName string, wt *core.Worktree, row image.Point) {
	if !ms.Tip.Showing(gtx.Now) {
		return
	}
	id, name := string(wt.ID), wt.DisplayName()
	u.cpuRowTip(gtx, ms, perf.HeatWorktree(id), "cpu:worktree:"+spaceName+"/"+name, row, func(m perf.HeatMark) layout.Widget {
		return u.groupCPUTip(name, m, true, func(r perf.HeatRank) bool { return r.WorktreeID == id })
	})
}

func (u *CPU) SpaceCPUTip(gtx layout.Context, ms *CpuMarkState, sp *core.Space, row image.Point) {
	if !ms.Tip.Showing(gtx.Now) {
		return
	}
	id, name := string(sp.ID), sp.Name
	u.cpuRowTip(gtx, ms, perf.HeatSpace(id), "cpu:space:"+name, row, func(m perf.HeatMark) layout.Widget {
		return u.groupCPUTip(name, m, true, func(r perf.HeatRank) bool { return r.SpaceID == id })
	})
}

func sinceText(since, now time.Time) string {
	if now.Sub(since) < time.Minute {
		return "under a minute"
	}
	return core.FormatDuration(now.Sub(since))
}
