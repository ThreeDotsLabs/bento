package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const agentRemEnvSlowPing = 300 * time.Millisecond

type agentRemEnvTip struct {
	down, busy         string
	head               string
	lines              []string
	foot               string
	load               placeLoad
	loaded             bool
	ping               string
	pingSlow           bool
	speedUp, speedDown string
}

type tipRun struct {
	text string
	font font.Font
	ink  kit.Colour
}

func (t agentRemEnvTip) pingRow() []tipRun {
	if t.ping == "" {
		return nil
	}
	ink := kit.Colour(theme.Text)
	if t.pingSlow {
		ink = theme.Caution
	}
	runs := []tipRun{{"ping ", theme.FontUI, theme.TextDim}, {t.ping + " ms", theme.FontUIMedium, ink}}
	for _, way := range []struct{ speed, word string }{{t.speedUp, " up"}, {t.speedDown, " down"}} {
		if way.speed != "" {
			runs = append(runs, tipRun{" · " + way.speed + way.word, theme.FontUI, theme.TextDim})
		}
	}
	return runs
}

func speedWords(bps float64) string {
	if bps <= 0 {
		return ""
	}
	mb := bps / (1 << 20)
	if mb < 10 {
		return fmt.Sprintf("%.1f MB/s", mb)
	}
	return fmt.Sprintf("%.0f MB/s", mb)
}

func (u *UI) agentRemEnvTipOf(ag core.Agent) (agentRemEnvTip, bool) {
	h, down, ok := u.state.AgentRemEnvOf(&ag)
	if !ok {
		return agentRemEnvTip{}, false
	}
	t := agentRemEnvTip{head: core.RemEnvAgentWords(h)}
	if down {
		t.down = "Can't reach " + h.Name
		if _, _, p, ok := u.state.Pane(ag.PaneID); ok {
			if f, ok := u.state.PaneNotReached(p); ok {
				t.down = core.ReachHover(f, ag)
			}
		}
	} else {
		t.busy = u.RemEnvOverloaded(h)
	}
	wt, _ := u.state.Worktree(ag.WorktreeID)
	account, _ := u.state.RemEnvPaneAccountWords(ag.PaneID)
	for _, line := range []string{core.RemEnvFolderWords(h, wt.Path), core.RemEnvMachineWords(h), account} {
		if line != "" {
			t.lines = append(t.lines, line)
		}
	}
	l := u.remEnvLiveOf(h)
	if l.At.IsZero() {
		t.foot = "no read yet"
		return t, true
	}
	stale := down || l.Problem != ""
	figures := l
	figures.Problem = ""
	t.load, t.loaded = u.remEnvLoadOf(h.Name, figures)
	t.load.faint = stale
	if stale {
		t.foot = "last read " + uiview.AgoWords(u.now.Sub(l.At))
		return t, true
	}
	t.foot = "last 10 min"
	if p, ok := l.Ping(); ok {
		t.ping, t.pingSlow = pingNumber(p), p > agentRemEnvSlowPing
		t.speedUp, t.speedDown = speedWords(l.Up), speedWords(l.Down)
	}
	return t, true
}

func (u *UI) AgentRemEnvBox(gtx layout.Context, ag core.Agent) layout.Dimensions {
	t, ok := u.agentRemEnvTipOf(ag)
	if !ok {
		return layout.Dimensions{}
	}
	gap := layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout)
	var rows []layout.FlexChild
	if t.down != "" {
		rows = append(rows, layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, t.down).Layout), gap)
	}
	if t.busy != "" {
		rows = append(rows, layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Caution, t.busy).Layout), gap)
	}
	rows = append(rows, layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, t.head).Layout))
	for _, line := range t.lines {
		rows = append(rows, gap, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line).Layout))
	}
	rows = append(rows,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(1), 1))
				kit.FillRect(gtx, size, theme.Border)
				return layout.Dimensions{Size: size}
			})
		}),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, t.foot).Layout),
	)
	if t.loaded {
		rows = append(rows, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout), layout.Rigid(u.placeLoadWidget(t.load)))
	}
	if row := t.pingRow(); len(row) > 0 {
		runs := make([]layout.FlexChild, len(row))
		for i, r := range row {
			runs[i] = layout.Rigid(u.Label(r.font, theme.TextSizeSmall, r.ink, r.text).Layout)
		}
		rows = append(rows, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, runs...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
