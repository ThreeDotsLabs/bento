package ui

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type moveRestartRow struct {
	id   string
	pane core.ID
	line string
}

type moveRestarts []moveRestartRow

const moveRestartPrefix = "move-restart:"

func (u *UI) moveRestartTicks(spec *uiview.ConfirmSpec, wt, remEnv core.ID, from, id string) moveRestarts {
	to := u.state.PlaceName(remEnv)
	var progs []core.MoveShellProgram
	for _, p := range u.state.MoveShellPrograms(wt, remEnv) {
		if !p.Agent {
			progs = append(progs, p)
		}
	}
	var out moveRestarts
	for _, p := range progs {
		name := "Start it again on " + to
		if len(progs) > 1 {
			name = "Start " + p.Program + " again on " + to
		}
		row := uiview.ConfirmRow{Id: moveRestartPrefix + string(p.Pane) + id, Name: name, Prose: true, Tick: true}
		if p.Line == "" {
			row.Greyed = u.lineStart(p.NoLine)
		} else {
			row.What = core.MoveRestartWords(middle(p.Line, 60), from)
		}
		spec.Rows = append(spec.Rows, row)
		out = append(out, moveRestartRow{id: row.Id, pane: p.Pane, line: p.Line})
	}
	return out
}

func (m moveRestarts) picked(t sheetTicks, on []bool) []core.MoveRestart {
	var out []core.MoveRestart
	for _, r := range m {
		if r.line != "" && t.on(on, r.id) {
			out = append(out, core.MoveRestart{Pane: r.pane, Line: r.line})
		}
	}
	return out
}

func (m moveRestarts) ids() []string {
	var out []string
	for _, r := range m {
		out = append(out, r.id)
	}
	return out
}

func (u *UI) moveProgramsDrawn(wt, remEnv core.ID) string {
	var b strings.Builder
	for _, p := range u.state.MoveShellPrograms(wt, remEnv) {
		if !p.Agent {
			b.WriteString(string(p.Pane) + "=" + p.Line + p.NoLine + "|")
		}
	}
	return b.String()
}

func ticksByID(rows []uiview.ConfirmRow, ticks []widget.Bool) map[string]bool {
	out := map[string]bool{}
	i := 0
	for _, r := range rows {
		if !r.Tick {
			continue
		}
		if i < len(ticks) {
			out[r.Id] = ticks[i].Value
		}
		i++
	}
	return out
}

func (u *UI) tickStop(d *dialogState, r uiview.ConfirmRow, tick int) event.Tag {
	if r.Greyed != "" {
		return u.GreyedTag(d.id() + ":row:" + r.Id + ":tick")
	}
	if tick < len(d.ticks) {
		return &d.ticks[tick]
	}
	return nil
}

func (u *UI) tickFocused(gtx layout.Context, d *dialogState) (string, int) {
	tick := 0
	for _, r := range d.sheetSpec().Rows {
		if !r.Tick {
			continue
		}
		if t := u.tickStop(d, r, tick); t != nil && gtx.Source.Focused(t) {
			return r.Id, tick
		}
		tick++
	}
	return "", -1
}

func (u *UI) refocusTick(gtx layout.Context, d *dialogState, id string, at int) {
	if id == "" {
		return
	}
	var stops []event.Tag
	to := -1
	for _, r := range d.sheetSpec().Rows {
		if !r.Tick {
			continue
		}
		if r.Id == id {
			to = len(stops)
		}
		stops = append(stops, u.tickStop(d, r, len(stops)))
	}
	if len(stops) == 0 {
		return
	}
	if to < 0 {
		to = min(at, len(stops)-1)
	}
	if t := stops[to]; t != nil && !gtx.Source.Focused(t) {
		gtx.Execute(key.FocusCmd{Tag: t})
	}
}

func (d *dialogState) keepTicks(rows []uiview.ConfirmRow, kept map[string]bool) {
	i := 0
	for _, r := range rows {
		if !r.Tick {
			continue
		}
		if v, ok := kept[r.Id]; ok && i < len(d.ticks) {
			d.ticks[i].Value = v
		}
		i++
	}
}

func (u *UI) moveForwardsRow(spec *uiview.ConfirmSpec, wt, remEnv core.ID, to, id string) {
	words := u.state.MoveForwardsWords(wt, remEnv, to)
	if words == "" {
		return
	}
	for i := range spec.Rows {
		if spec.Rows[i].Id == "move-tabs"+id {
			spec.Rows[i].What += "; " + words
			return
		}
	}
	name, what := u.state.MoveForwardsParts(wt, remEnv, to)
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-ports" + id, Kind: "Ports", Name: name, What: what, Prose: true})
}
