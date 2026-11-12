package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const cpuTipCommands = 3

const cpuChipPins = 1.3

func (u *UI) heatOf(key string) (perf.HeatMark, bool) {
	if u.perf == nil {
		return perf.HeatMark{}, false
	}
	return u.perf.Store().HeatOf(key)
}

func (u *UI) cpuMark(gtx layout.Context, click *widget.Clickable, tip *tooltip, id string, m perf.HeatMark, reveal string) layout.Dimensions {
	if click.Clicked(gtx) && reveal != "" {
		u.showCPUUse(reveal)
	}
	return u.hoverArea(gtx, tip, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
			dims := u.cpuMarkFace(gtx, m)
			defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
			pointer.CursorPointer.Add(gtx.Ops)
			return dims
		}))
	})
}

func (u *UI) cpuRowTip(gtx layout.Context, st *rowState, key, id string, row image.Point, content func(perf.HeatMark) layout.Widget) {
	if !st.cpuTip.showing(gtx.Now) || u.modal() != "" {
		return
	}
	if m, ok := u.heatOf(key); ok {
		u.tooltipBox(gtx, "tooltip:"+id, row, tipRight, 440, content(m))
	}
}

func (u *UI) cpuMarkFace(gtx layout.Context, m perf.HeatMark) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(badgeGlyph)
			u.cpuChip(gtx, px)
			return layout.Dimensions{Size: image.Pt(px, px)}
		}),
		layout.Rigid(layout.Spacer{Width: 3}.Layout),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, macPercent(m.OfMac())).Layout),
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

func (u *UI) tileCPUMark(gtx layout.Context, terminal string) layout.Dimensions {
	m, ok := u.heatOf(perf.HeatTerminal(terminal))
	if !ok {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad}.Layout(gtx, labelledBox("cpu:tile:"+terminal, func(gtx layout.Context) layout.Dimensions {
		return u.cpuMarkFace(gtx, m)
	}))
}

func (u *UI) cpuChip(gtx layout.Context, px int) {
	w := badgeStrokeWidth(px)
	u.strokes.glyph(gtx, strokeChip, px, w, theme.CPUHeat)
	u.strokes.glyph(gtx, strokeChipPins, px, float32(px)*cpuChipPins/12, theme.CPUHeat)
	u.strokes.glyph(gtx, fillChipDie, px, w, theme.CPUHeat)
}

func (u *UI) terminalCPUTip(terminal string, m perf.HeatMark) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var rows []cpuTipRow
		for _, p := range u.cpuPrograms(terminal, cpuTipCommands) {
			kind := ""
			if p.n > 1 {
				kind = fmt.Sprintf("×%d", p.n)
			}
			rows = append(rows, cpuTipRow{name: p.text, kind: kind, cpu: p.cpu, mono: true})
		}
		head := fmt.Sprintf("%s of the Mac · %s · for %s", macPercent(m.OfMac()), coresOf(m.CPU, m.Cores), sinceText(m.Since, gtx.Now))
		return u.cpuTip(gtx, head, rows, m.Cores)
	}
}

func (u *UI) groupCPUTip(name string, m perf.HeatMark, in func(perf.HeatRank) bool) layout.Widget {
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
		return u.cpuTip(gtx, head, rows, m.Cores)
	}
}

type cpuTipRow struct {
	name, kind string
	cpu        float64
	mono       bool
}

const cpuTipLetters = 52

func (u *UI) cpuTip(gtx layout.Context, head string, rows []cpuTipRow, cores int) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, head).Layout)}
	for _, r := range rows {
		children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			face, name := theme.FontUI, r.name
			if r.mono {
				face, name = theme.FontMono, cutMiddle(r.name, cpuTipLetters)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(face, theme.TextSizeSmall, theme.TextDim, name)
					l.MaxLines = 1
					if r.kind == "" {
						return l.Layout(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, l.Layout),
						hspace(6),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.kind).Layout),
					)
				}),
				hspace(12),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, macPercent(perf.MacLoad{Cores: cores}.Share(r.cpu))).Layout),
			)
		}))
	}
	children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click to open it in Performance").Layout))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) heatRanked() []perf.HeatRank {
	if u.perf == nil {
		return nil
	}
	u.heatRankedBuf = u.perf.Store().HeatRanked(u.heatRankedBuf[:0])
	return u.heatRankedBuf
}

func (u *UI) heaviestIn(in func(perf.HeatRank) bool) string {
	for _, r := range u.heatRanked() {
		if in(r) {
			return r.ID
		}
	}
	return ""
}

func (u *UI) terminalTitle(id string) (title, kind string) {
	switch {
	case id == string(core.CallerConcierge):
		return "Concierge", ""
	case strings.HasPrefix(id, "service:"):
		_, name, _ := strings.Cut(strings.TrimPrefix(id, "service:"), "\x00")
		return name, "sandbox service"
	}
	if ag, ok := u.state.AgentForPane(core.ID(id)); ok {
		return u.state.AgentTitle(ag.ID), ""
	}
	if _, wt, _, ok := u.state.Pane(core.ID(id)); ok {
		if tab, ok := u.state.TabOfPane(core.ID(id)); ok && tab.Title != "" {
			return wt.DisplayName() + " · " + tab.Title, "shell tab"
		}
		return wt.DisplayName(), "shell tab"
	}
	return "a terminal", ""
}

func (u *UI) showCPUUse(terminal string) {
	v := &u.perfTab
	v.init()
	v.expanded["terminal:"+terminal] = true
	v.reveal = terminal
	u.sink.Push(core.OpenPerformance{})
}

func (u *UI) agentCPUMark(gtx layout.Context, st *rowState, ag core.Agent) (layout.Dimensions, bool) {
	terminal := string(ag.PaneID)
	m, ok := u.heatOf(perf.HeatTerminal(terminal))
	if !ok {
		return layout.Dimensions{}, false
	}
	return u.cpuMark(gtx, &st.cpu, &st.cpuTip, st.agentIDsOf(ag.ID).cpu, m, terminal), true
}

func (u *UI) worktreeCPUMark(gtx layout.Context, st *rowState, spaceName string, wt *core.Worktree) layout.Dimensions {
	m, ok := u.heatOf(perf.HeatWorktree(string(wt.ID)))
	if !ok {
		return layout.Dimensions{}
	}
	id, label := string(wt.ID), "cpu:worktree:"+spaceName+"/"+wt.DisplayName()
	reveal := u.heaviestIn(func(r perf.HeatRank) bool { return r.WorktreeID == id })
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.cpuMark(gtx, &st.cpu, &st.cpuTip, label, m, reveal)
	})
}

func (u *UI) spaceCPUMark(gtx layout.Context, st *rowState, sp *core.Space) layout.Dimensions {
	m, ok := u.heatOf(perf.HeatSpace(string(sp.ID)))
	if !ok {
		return layout.Dimensions{}
	}
	id, label := string(sp.ID), "cpu:space:"+sp.Name
	reveal := u.heaviestIn(func(r perf.HeatRank) bool { return r.SpaceID == id })
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.cpuMark(gtx, &st.cpu, &st.cpuTip, label, m, reveal)
	})
}

func (u *UI) agentCPUTip(gtx layout.Context, st *rowState, ag *core.Agent, row image.Point) {
	if !st.cpuTip.showing(gtx.Now) {
		return
	}
	terminal := string(ag.PaneID)
	u.cpuRowTip(gtx, st, perf.HeatTerminal(terminal), "cpu:agent:"+string(ag.ID), row, func(m perf.HeatMark) layout.Widget {
		return u.terminalCPUTip(terminal, m)
	})
}

func (u *UI) worktreeCPUTip(gtx layout.Context, st *rowState, spaceName string, wt *core.Worktree, row image.Point) {
	if !st.cpuTip.showing(gtx.Now) {
		return
	}
	id, name := string(wt.ID), wt.DisplayName()
	u.cpuRowTip(gtx, st, perf.HeatWorktree(id), "cpu:worktree:"+spaceName+"/"+name, row, func(m perf.HeatMark) layout.Widget {
		return u.groupCPUTip(name, m, func(r perf.HeatRank) bool { return r.WorktreeID == id })
	})
}

func (u *UI) spaceCPUTip(gtx layout.Context, st *rowState, sp *core.Space, row image.Point) {
	if !st.cpuTip.showing(gtx.Now) {
		return
	}
	id, name := string(sp.ID), sp.Name
	u.cpuRowTip(gtx, st, perf.HeatSpace(id), "cpu:space:"+name, row, func(m perf.HeatMark) layout.Widget {
		return u.groupCPUTip(name, m, func(r perf.HeatRank) bool { return r.SpaceID == id })
	})
}

func sinceText(since, now time.Time) string {
	if now.Sub(since) < time.Minute {
		return "under a minute"
	}
	return core.FormatDuration(now.Sub(since))
}
