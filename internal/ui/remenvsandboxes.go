package ui

import (
	"image"
	"image/color"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) shownRemEnvs() []core.RemEnv {
	if u.remEnvSrc == nil {
		return nil
	}
	var out []core.RemEnv
	for _, h := range u.state.Settings.RemEnvs {
		if h.Setup.State == core.SetupDone {
			out = append(out, h)
		}
	}
	return out
}

type remEnvSbWidgets struct {
	verify uiview.IsolationButton
	iso    uiview.IsolationRunState
}

type remEnvSbAgain struct{ again widget.Clickable }

func (u *UI) SbRemEnvPlaces(gtx layout.Context, sp core.Space) []settingsview.SbPlace {
	var out []settingsview.SbPlace
	for _, h := range u.shownRemEnvs() {
		if !spaceRunsOn(sp, h.ID) {
			continue
		}
		key := h.ID + "/" + sp.ID
		if u.remEnvSb == nil {
			u.remEnvSb = map[core.ID]*remEnvSbWidgets{}
		}
		w := u.remEnvSb[key]
		if w == nil {
			w = &remEnvSbWidgets{}
			u.remEnvSb[key] = w
		}
		run, ran := u.remEnvSrc.RemEnvIsolationRun(h.ID)
		mine := ran && run.Space == sp.Name
		p := settingsview.SbPlace{ID: string(h.ID), Name: h.Name, Button: &w.verify, ButtonID: "btn:sandboxes-remenv-verify:" + string(h.ID) + ":" + sp.Name}
		if mine {
			p.Run = run
			p.Changed = settingsview.RunOlderThanSandbox(run, sp)
		}
		if ran && !mine && run.State == isolation.Running {
			p.Waits = "after " + run.Space + "'s checks"
		}
		p.Verify = func() { u.remEnvSrc.VerifyRemEnvIsolation(h.ID, sp.ID) }
		p.Stop = func() { u.remEnvSrc.StopRemEnvIsolation(h.ID) }
		if mine && run.State != isolation.Never {
			p.Iso = &w.iso
			p.Report = u.remEnvIsolationRun(h, run, &w.iso, "sandboxes-remenv-verify:"+string(h.ID), false)
		}
		out = append(out, p)
	}
	return out
}

func spaceRunsOn(sp core.Space, id core.ID) bool {
	for i := range sp.Worktrees {
		if sp.Worktrees[i].RemEnv == id {
			return true
		}
	}
	return false
}

func (u *UI) SbRemEnvGroups(gtx layout.Context) []settingsview.SbPlaceGroup {
	var out []settingsview.SbPlaceGroup
	for _, h := range u.shownRemEnvs() {
		if u.remEnvAgain == nil {
			u.remEnvAgain = map[core.ID]*remEnvSbAgain{}
		}
		a := u.remEnvAgain[h.ID]
		if a == nil {
			a = &remEnvSbAgain{}
			u.remEnvAgain[h.ID] = a
		}
		if a.again.Clicked(gtx) {
			u.remEnvSrc.RemEnvCheckAgain(h.ID)
		}
		g := settingsview.SbPlaceGroup{ID: "remenv:" + string(h.ID), Name: h.Name, Again: &a.again, AgainID: "btn:sandboxes-remenv-check:" + string(h.ID)}
		if !h.Looked.IsZero() {
			g.When = "checked " + uiview.Ago(gtx.Now, h.Looked)
		}
		r := remEnvDocker(h)
		r.ID, r.Type, r.Name = g.ID+":docker", core.SandboxDocker, "Docker"
		if l, _ := u.remEnvSrc.RemEnvLive(h.ID); l.Problem != "" {
			was := strings.ToLower(r.State)
			if r.Under != "" {
				was += ", " + r.Under
			}
			r.State, r.Under, r.Ink = "Can't be reached", "when last seen: "+was, settingsview.SbRed()
		}
		g.Rows = []layout.Widget{u.SbRunnerRow(r)}
		out = append(out, g)
	}
	return out
}

func remEnvDocker(h core.RemEnv) settingsview.SbRunner {
	d := h.Facts.Docker
	of := func(why string, running bool, version string) settingsview.SbRunner {
		r := settingsview.SbRunner{Why: why, State: "Not running", Ink: settingsview.StateFine()}
		if running {
			r.State, r.Under = "Running", shortVersion(version)
		}
		return r
	}
	switch {
	case h.Docker == remenv.AnswerMachine && d.Machine.Path != "":
		return of("The machine's own", d.Machine.Running, d.Machine.Version)
	case d.Account.Installed:
		return of("In the account "+h.Account(), d.Account.Running, d.Account.Version)
	}
	return settingsview.SbRunner{Why: "No Docker there when bento last looked", State: "Not found", Ink: settingsview.StateFine()}
}

func (u *UI) perfRemEnvs(gtx layout.Context) layout.Dimensions {
	hs := u.shownRemEnvs()
	if len(hs) == 0 {
		return layout.Dimensions{}
	}
	var rows []layout.FlexChild
	for _, h := range hs {
		h := h
		l, _ := u.remEnvSrc.RemEnvLive(h.ID)
		rows = append(rows,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.perfSection(gtx, h.Name, "what bento runs there, as bento last read it")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfRemEnvTiles(gtx, h, l) }),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfRemEnvChart(gtx, h, l) }),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.perfRemEnvTerms(gtx, h) }),
			kit.Vspace(16),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) perfRemEnvTiles(gtx layout.Context, h core.RemEnv, l remenv.Live) layout.Dimensions {
	s := l.Stats
	busy, busyOf, mem := "not read yet", "", ""
	if !l.At.IsZero() {
		busy = strconv.FormatFloat(s.Load, 'f', 1, 64)
		if s.Cores > 0 {
			busyOf = "of " + strconv.Itoa(s.Cores) + " cores"
		}
		if s.MemoryTotal > 0 {
			mem = remenv.GB(s.MemoryTotal-s.MemoryAvailable) + " of " + remenv.GB(s.MemoryTotal)
		}
	}
	server, ping, pingOf := "", "", ""
	if !l.At.IsZero() {
		server = remenv.MB(s.ServerMemory)
	}
	if p, ok := l.Ping(); ok && l.Problem == "" {
		ping, pingOf = pingNumber(p), "ms"
	}
	disk, diskOf := "", ""
	switch {
	case l.Problem != "":
	case s.DiskTotal > 0:
		disk, diskOf = remenv.GB(s.DiskFree), "of "+remenv.GB(s.DiskTotal)
	case l.Disk.Free > 0:
		disk = remenv.GB(l.Disk.Free)
	}
	diskFree := ""
	if disk != "" {
		diskFree = "free"
	}
	terms := u.remEnvTermRows(h)
	agents := "not read yet"
	if !l.At.IsZero() {
		agents = kit.Plural(s.Agents, "agent", "agents") + " running there"
	}
	tiles := []struct{ id, name, value, rest, sub string }{
		{"busy", h.Name + " busy", busy, busyOf, mem},
		{"disk", "Disk", kit.CmpOr(disk, "—"), diskFree, diskOf},
		{"server", "bento's server memory", kit.CmpOr(server, "—"), "", "of " + h.Name + "'s memory"},
		{"ping", "Ping", kit.CmpOr(ping, "—"), pingOf, "the middle of the last 5 reads"},
		{"terms", "Terminals", strconv.Itoa(len(terms)), "", agents},
	}
	gap := gtx.Dp(8)
	n := len(tiles)
	w := (gtx.Constraints.Max.X - gap*(n-1)) / n
	tile := func(i, nameMin int, nameH *int) layout.Widget {
		t := tiles[i]
		return u.Area("perf-remenv-tile:"+t.id+":"+string(h.ID), func(gtx layout.Context) layout.Dimensions {
			return u.perfRemEnvTile(gtx, string(h.ID), t.id, t.name, t.value, t.rest, t.sub, nameMin, nameH)
		})
	}
	heights, names := make([]int, len(tiles)), make([]int, len(tiles))
	for i := range tiles {
		m := op.Record(gtx.Ops)
		mg := gtx
		mg.Constraints = layout.Exact(image.Pt(w, 0))
		mg.Constraints.Max.Y = gtx.Constraints.Max.Y
		heights[i] = tile(i, 0, &names[i])(mg).Size.Y
		m.Stop()
	}
	nameMin := slices.Max(names)
	tallest := 0
	for i := range tiles {
		tallest = max(tallest, heights[i]-names[i]+nameMin)
	}
	for i := range tiles {
		st := op.Offset(image.Pt(i*(w+gap), 0)).Push(gtx.Ops)
		tg := gtx
		tg.Constraints = layout.Exact(image.Pt(w, tallest))
		var drawn int
		tile(i, nameMin, &drawn)(tg)
		st.Pop()
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tallest)}
}

func (u *UI) perfRemEnvTile(gtx layout.Context, remEnv, id, name, value, rest, sub string, nameMin int, nameH *int) layout.Dimensions {
	return u.Box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 10, Right: 10, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			title := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name)
			title.MaxLines = 0
			under := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
			under.MaxLines = 0
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := u.Area("perf-remenv-tile-name:"+id+":"+remEnv, title.Layout)(gtx)
					*nameH = d.Size.Y
					d.Size.Y = max(d.Size.Y, nameMin)
					return d
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Area("perf-remenv-tile-value:"+id+":"+remEnv, u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, value).Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if rest == "" {
								return layout.Dimensions{}
							}
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " "+rest).Layout(gtx)
						}),
					)
				}),
				layout.Rigid(under.Layout),
			)
		})
	})
}

func (u *UI) perfRemEnvChart(gtx layout.Context, h core.RemEnv, l remenv.Live) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area("perf-remenv-chart-head:"+string(h.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, chartHead(h, l)).Layout)),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.remEnvChartBody(gtx, h, l) }),
	)
}

func (u *UI) remEnvChartBody(gtx layout.Context, h core.RemEnv, l remenv.Live) layout.Dimensions {
	id := "perf-remenv-chart-axis:" + string(h.ID) + ":"
	axis := func(word string) layout.Widget {
		return u.Area(id+word, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, word).Layout)
	}
	cores := l.Stats.Cores
	top, mid := "—", ""
	if cores > 0 {
		top, mid = strconv.Itoa(cores), strconv.Itoa(cores/2)
	}
	span := "−30 s"
	if len(l.Loads) > 1 {
		took := l.Loads[len(l.Loads)-1].At.Sub(l.Loads[0].At)
		span = "−" + strconv.Itoa(max(int(took.Round(time.Second)/time.Second), 1)) + " s"
		if took >= time.Minute {
			span = "−" + strconv.Itoa(int(took.Round(time.Minute)/time.Minute)) + " min"
		}
	}
	h0 := gtx.Dp(perfSmallChart)
	left := gtx.Dp(36)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(left, h0))
					return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceBetween, Alignment: layout.End}.Layout(gtx,
						layout.Rigid(axis(top)), layout.Rigid(axis(mid)), layout.Rigid(axis("0")))
				}),
				kit.Hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					loads := make([]float64, len(l.Loads))
					for i, x := range l.Loads {
						loads[i] = x.Load
					}
					return chartArea(gtx, loads, cores, gtx.Constraints.Max.X, h0, theme.Accent)
				}),
			)
		}),
		kit.Vspace(3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(46)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(axis(span)), layout.Rigid(axis("now")))
			})
		}),
	)
}

func (u *UI) perfRemEnvTerms(gtx layout.Context, h core.RemEnv) layout.Dimensions {
	row := func(id, name, sent string, ink color.NRGBA) layout.FlexChild {
		return layout.Rigid(u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, ink, name).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(160)
						return u.Label(theme.FontUI, theme.TextSizeSmall, ink, sent).Layout(gtx)
					}),
				)
			})
		}))
	}
	rows := []layout.FlexChild{row("perf-remenv-terms-head:"+string(h.ID), "Terminal", "Sent to this Mac", theme.TextDim)}
	for _, t := range u.remEnvTermRows(h) {
		rows = append(rows, row("perf-remenv-term:"+t.id, t.name, t.sent, theme.Text))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

type remEnvTermRow struct{ id, name, sent string }

func (u *UI) remEnvTermRows(h core.RemEnv) []remEnvTermRow {
	bytes := u.remEnvSrc.RemEnvTerminalsBytes(h.ID)
	names := map[string]string{}
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if p.RemEnvTerm != "" {
						who := "shell"
						if p.Kind == core.PaneAgent {
							who = string(core.AgentClaude)
							if ag, ok := u.state.AgentForPane(p.ID); ok && ag.Name != "" {
								who = ag.Name
							}
						}
						names[p.RemEnvTerm] = wt.DisplayName() + " · " + who
					}
				}
			}
		}
	}
	var out []remEnvTermRow
	for id, b := range bytes {
		name := names[id]
		if name == "" {
			name = h.Name + "'s own terminal"
		}
		out = append(out, remEnvTermRow{id: id, name: name, sent: remenv.MB(b)})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.sent != b.sent {
			return bytes[a.id] > bytes[b.id]
		}
		if a.name != b.name {
			return a.name < b.name
		}
		return a.id < b.id
	})
	return out
}

func chartArea(gtx layout.Context, loads []float64, cores, w, h int, c color.NRGBA) layout.Dimensions {
	size := image.Pt(w, h)
	for _, at := range []int{0, h / 2, h - 1} {
		kit.FillRectAt(gtx, image.Rect(0, at, w, at+1), theme.Border)
	}
	if len(loads) == 0 || cores <= 0 {
		return layout.Dimensions{Size: size}
	}
	if len(loads) == 1 {
		loads = []float64{loads[0], loads[0]}
	}
	y := func(v float64) float32 {
		v = min(max(v/float64(cores), 0), 1)
		return float32(h) - float32(v)*float32(h)
	}
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(0, float32(h)))
	for i, v := range loads {
		p.LineTo(f32.Pt(float32(i)*float32(w-1)/float32(len(loads)-1), y(v)))
	}
	p.LineTo(f32.Pt(float32(w-1), float32(h)))
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
	return layout.Dimensions{Size: size}
}

func chartHead(h core.RemEnv, l remenv.Live) string {
	w := "CPU · cores busy on " + h.Name + ", of " + strconv.Itoa(l.Stats.Cores)
	switch n := len(l.Loads); {
	case n == 0:
		return w + " · no read yet"
	case n == 1:
		return w + " · one read"
	default:
		return w + " · the last " + strconv.Itoa(n) + " reads"
	}
}
