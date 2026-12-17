package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	sbNameCol    unit.Dp = 150
	sbSandboxCol unit.Dp = 170
	sbAgentsCol  unit.Dp = 80
	sbLinesMin   unit.Dp = 220
	sbLit                = 3 * time.Second
)

type SbPlace struct {
	ID, Name     string
	Run          isolation.Run
	Waits        string
	Button       *uiview.IsolationButton
	ButtonID     string
	Verify, Stop func()
	Report       layout.Widget
	NoVerify     bool
	Says         string
	Changed      bool
	Summed       string
	SummedAt     time.Time
}

type sbSpaceRow struct {
	press      widget.Clickable
	open       bool
	verify     uiview.IsolationButton
	iso        uiview.IsolationRunState
	agents     []widget.Clickable
	runs, copy widget.Clickable
	showRuns   bool
	settings   widget.Clickable
	hit        bool
}

func (v *SandboxesView) spaceRow(id core.ID) *sbSpaceRow {
	if v.rows == nil {
		v.rows = map[core.ID]*sbSpaceRow{}
	}
	r := v.rows[id]
	if r == nil {
		r = &sbSpaceRow{}
		v.rows[id] = r
	}
	return r
}

func (u *SettingsView) spacesSection(gtx layout.Context, v *SandboxesView, well int) []SbItem {
	var rows []layout.Widget
	if len(u.State().Spaces) == 0 {
		if v.newSpace.Clicked(gtx) {
			u.OpenNewSpaceSheet()
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("sandboxes-no-spaces", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "No spaces yet").Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.newSpace, "btn:sandboxes-new-space", "New Space…", false)
				}),
			)
		})
	}
	busy := ""
	if u.Sandbox() != nil {
		for i := range u.State().Spaces {
			sp := &u.State().Spaces[i]
			if u.Sandbox().SandboxVerifyRun(sp.ID).State == isolation.Running {
				busy = sp.Name
			}
		}
	}
	for i := range u.State().Spaces {
		sp := u.State().Spaces[i]
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return u.sbSpaceRowView(gtx, v, sp, busy) })
	}
	if v.compare.Clicked(gtx) {
		u.OpenSandboxCompare()
	}
	compare := func(gtx layout.Context) layout.Dimensions {
		return u.iconSmallButton(gtx, &v.compare, "btn:sandboxes-compare", u.Icons().SideBySide, "Compare Sandbox Types…")
	}
	return u.SbSection(well, "spaces", "Spaces", compare, rows...)
}

func (u *SettingsView) iconSmallButton(gtx layout.Context, c *widget.Clickable, id string, ic *widget.Icon, label string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kit.ButtonPlain, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
		word := u.ButtonLabel(kit.ButtonSmall, label)(ink)
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(12)
					gtx.Constraints = layout.Exact(image.Pt(sz, sz))
					return kit.DrawIcon(gtx, ic, ink)
				}),
				kit.Hspace(5),
				layout.Rigid(word),
			)
		}
	})
}

func (u *SettingsView) spaceRowIndex(id core.ID) int {
	for i := range u.State().Spaces {
		if u.State().Spaces[i].ID == id {
			return 2 + i
		}
	}
	return -1
}

func (u *SettingsView) land(gtx layout.Context, v *SandboxesView, id core.ID) {
	if id == "" || id == v.landed {
		return
	}
	v.landed, v.landedAt = id, gtx.Now
	if i := u.spaceRowIndex(id); i > 6 {
		v.list.Position = layout.Position{First: i - 1, BeforeEnd: true}
	}
}

func (u *SettingsView) sandboxWords(sp core.Space) (words string, ink color.NRGBA, down string) {
	switch sp.Sandbox.Type {
	case core.SandboxNone:
		return "No sandbox", uiview.SbAmber(), ""
	case core.SandboxDocker:
		if u.Sandbox() == nil {
			return "Docker", theme.TextDim, ""
		}
		det, ok := u.Sandbox().SandboxDetection()
		if !ok {
			return "Docker", theme.TextDim, ""
		}
		if e, ok := det.Engine(u.State().Sandboxing.Engine); ok {
			if e.Name == "Docker" {
				return "Docker", theme.TextDim, ""
			}
			return "Docker · " + e.Name, theme.TextDim, ""
		}
		if e, ok := det.Down(); ok {
			return "Docker · " + e.Name + " isn't running", SbRed(), e.Name
		}
		return "Docker isn't found", SbRed(), "Docker"
	}
	return sp.Sandbox.Type.Name(), theme.TextDim, ""
}

func (u *SettingsView) macPlace(gtx layout.Context, v *SandboxesView, r *sbSpaceRow, sp core.Space, busy, down string) SbPlace {
	p := SbPlace{ID: "mac", Name: "This Mac", Button: &r.verify, ButtonID: "btn:verify:" + sp.Name}
	if !sp.Sandbox.On() {
		p.NoVerify, p.Says = true, "its agents reach everything you do"
		return p
	}
	if u.Sandbox() == nil {
		return p
	}
	p.Run = u.Sandbox().SandboxVerifyRun(sp.ID)
	if st := u.Sandbox().SandboxVerify(sp.ID); p.Run.State == isolation.Never && !st.At.IsZero() && st.Problem == "" {
		p.Summed, p.SummedAt = strings.TrimSuffix(st.Result.Sentence, "."), st.At
	}
	p.Changed = RunOlderThanSandbox(p.Run, sp)
	switch {
	case down != "":
		p.Waits = "Verify needs " + down + " running"
	case busy != "" && busy != sp.Name:
		p.Waits = "after " + busy + "'s checks"
	}
	p.Verify = func() { u.Sandbox().VerifySandbox(sp.ID) }
	p.Stop = func() { u.Sandbox().StopVerifySandbox(sp.ID) }
	if p.Run.State != isolation.Never {
		run := p.Run
		p.Report = func(gtx layout.Context) layout.Dimensions {
			return uiview.IsolationRun(u.Kit, gtx, &r.iso, uiview.IsolationRunProps{
				ID: "verify-run:" + sp.Name, Run: run, ReduceMotion: u.ReduceMotion(),
				Settings: func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox) },
				Copy:     func(report string) { uiview.CopyText(gtx, report) },
				Output:   u.OutputBox,
			})
		}
	}
	return p
}

func RunOlderThanSandbox(run isolation.Run, sp core.Space) bool {
	return run.Key != "" && run.State != isolation.Never && run.State != isolation.Running && run.Key != sandbox.Key(sp.Sandbox)
}

func spaceRunsHere(st *core.State, sp core.Space) bool {
	for i := range sp.Worktrees {
		if st.WorktreePlace(sp.Worktrees[i]).FoldersOnThisMac() {
			return true
		}
	}
	return len(sp.Worktrees) == 0
}

func (u *SettingsView) sbSpaceRowView(gtx layout.Context, v *SandboxesView, sp core.Space, busy string) layout.Dimensions {
	r := v.spaceRow(sp.ID)
	words, ink, down := u.sandboxWords(sp)
	var places []SbPlace
	remote := u.SbRemEnvPlaces(gtx, sp)
	if spaceRunsHere(u.State(), sp) || len(remote) == 0 {
		places = append(places, u.macPlace(gtx, v, r, sp, busy, down))
	}
	places = append(places, remote...)
	outer := r.press.Clicked(gtx)
	r.hit = false
	for i := range places {
		p := &places[i]
		if p.NoVerify || p.Button == nil {
			continue
		}
		running := p.Run.State == isolation.Running
		verify, stop := p.Button.Pressed(gtx, running)
		r.hit = r.hit || verify || stop
		if verify && p.Verify != nil && p.Waits == "" {
			p.Verify()
		}
		if stop && p.Stop != nil {
			p.Stop()
		}
	}
	forced := false
	for _, p := range places {
		vw := p.Run.ViewAt(gtx.Now)
		if _, bad := vw.Counted(); p.Run.State == isolation.Running || p.Run.State == isolation.Failed || bad > 0 || vw.Limited() > 0 {
			forced = true
		}
	}
	open := r.open || forced
	now := u.sandboxedIn(sp.ID)
	agents := 0
	for _, n := range now {
		if n.pane.AgentID != "" {
			agents++
		}
	}
	lit := sp.ID == v.landed && gtx.Now.Sub(v.landedAt) < sbLit
	if lit {
		gtx.Execute(op.InvalidateCmd{At: v.landedAt.Add(sbLit)})
	}
	head := func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(sbNameCol+sbSandboxCol+sbAgentsCol+sbLinesMin) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						u.sbCol(sbNameCol, func(gtx layout.Context) layout.Dimensions {
							return u.Area("sandboxes-space-name:"+sp.Name, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, sp.Name).Layout)(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							text := words
							if agents > 0 {
								text += " · " + kit.Plural(agents, "agent", "agents")
							}
							l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
							l.MaxLines = 2
							return layout.Inset{Top: 1}.Layout(gtx, u.Area("sandboxes-space-sandbox:"+sp.Name, l.Layout))
						}),
					)
				}),
				kit.Vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.placeLines(gtx, sp, places, lit) }),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			u.sbCol(sbNameCol, func(gtx layout.Context) layout.Dimensions {
				return u.firstLineInMiddle(gtx, theme.FontUIMedium, theme.TextSize, u.Area("sandboxes-space-name:"+sp.Name, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, sp.Name).Layout))
			}),
			u.sbCol(sbSandboxCol, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, words)
				l.MaxLines = 2
				return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSizeNote, u.Area("sandboxes-space-sandbox:"+sp.Name, l.Layout))
			}),
			u.sbCol(sbAgentsCol, func(gtx layout.Context) layout.Dimensions {
				if agents == 0 {
					return layout.Dimensions{}
				}
				return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSizeNote, u.Area("sandboxes-space-agents:"+sp.Name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, kit.Plural(agents, "agent", "agents")).Layout))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.placeLines(gtx, sp, places, lit)
			}),
		)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return r.press.Layout(gtx, kit.LabelledBox("sandboxes-space-head:"+sp.Name, head))
		})}
		if open {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				in := layout.Inset{Top: 8, Left: sbNameCol}
				if gtx.Constraints.Max.X < gtx.Dp(sbNameCol+sbSandboxCol+sbAgentsCol+sbLinesMin) {
					in.Left = 0
				}
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.openSpace(gtx, v, r, sp, now, places)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	dims := kit.LabelledBox("sandboxes-space:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
		if !lit {
			return body(gtx)
		}
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pad := gtx.Dp(lookRowPadX)
			kit.FillRectAt(gtx, image.Rect(-pad, -gtx.Dp(lookRowPadY), gtx.Constraints.Min.X+pad, gtx.Constraints.Min.Y+gtx.Dp(lookRowPadY)), theme.Mix(theme.Well, theme.Accent, 0.14))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{}.Layout(gtx, kit.LabelledBox("sandboxes-space-lit:"+sp.Name, body))
		})
	})(gtx)
	if outer && !r.hit {
		r.open = !r.open
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (u *SettingsView) sbCol(w unit.Dp, content layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		width := min(gtx.Dp(w), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
		return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			d := content(gtx)
			d.Size.X = gtx.Constraints.Max.X
			return d
		})
	})
}

func (u *SettingsView) placeLines(gtx layout.Context, sp core.Space, places []SbPlace, lit bool) layout.Dimensions {
	named := len(places) > 1
	howSaid := false
	var lines []layout.FlexChild
	for i, p := range places {
		state, more, ink := placeState(gtx.Now, p)
		how := ""
		if p.Run.State == isolation.Never && p.Summed == "" && !p.NoVerify && !howSaid && p.ID == "mac" {
			how, howSaid = verifyHow(sp), true
		}
		prefix := ""
		if named {
			prefix = "On " + p.Name + " · "
		}
		if i > 0 {
			lines = append(lines, kit.Vspace(4))
		}
		lines = append(lines, layout.Rigid(u.Area("sandboxes-place:"+sp.Name+":"+p.ID, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSizeNote, func(gtx layout.Context) layout.Dimensions {
								return u.placeWords(gtx, sp, p, prefix, state, more, ink)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if how == "" {
								return layout.Dimensions{}
							}
							l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, how)
							l.MaxLines = 0
							return layout.Inset{Top: 2, Right: 12}.Layout(gtx, u.Area("sandboxes-verify-how:"+sp.Name, l.Layout))
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.placeButton(gtx, p, lit)
				}),
			)
		})))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *SettingsView) placeWords(gtx layout.Context, sp core.Space, p SbPlace, prefix, state, more string, ink color.NRGBA) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if prefix == "" {
				return layout.Dimensions{}
			}
			return u.Area("sandboxes-place-name:"+sp.Name+":"+p.ID, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, prefix).Layout)(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			text := state
			if more != "" {
				text += " · " + more
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
			l.MaxLines = 2
			return u.Area("sandboxes-place-state:"+sp.Name+":"+p.ID, l.Layout)(gtx)
		}),
	)
}

func (u *SettingsView) placeButton(gtx layout.Context, p SbPlace, lit bool) layout.Dimensions {
	if p.NoVerify || p.Button == nil || p.Verify == nil {
		return layout.Dimensions{}
	}
	if lit {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.WellFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, kit.LabelledBox("sandboxes-button-ground:"+p.ButtonID, func(gtx layout.Context) layout.Dimensions {
			return u.placeButton(gtx, p, false)
		}))
	}
	running := p.Run.State == isolation.Running
	label := "Verify"
	if p.Run.State != isolation.Never || p.Summed != "" {
		label = "Verify Again"
	}
	if p.Waits != "" && !running {
		return u.Tipped(gtx, "tooltip:"+p.ButtonID, uiview.UpperFirst(p.Waits), func(gtx layout.Context) layout.Dimensions {
			return u.disabledSmallButton(gtx, p.ButtonID, label)
		})
	}
	return p.Button.LayoutSmall(u.Kit, gtx, p.ButtonID, label, running)
}

func placeState(now time.Time, p SbPlace) (state, more string, ink color.NRGBA) {
	ink = theme.TextDim
	if p.NoVerify {
		return p.Says, "", theme.TextDim
	}
	r := p.Run
	vw := r.ViewAt(now)
	_, bad := vw.Counted()
	switch {
	case r.State == isolation.Never && p.Summed != "":
		return uiview.UpperFirst(verifiedAgo(now, p.SummedAt, false)), lowerFirst(p.Summed), ink
	case r.State == isolation.Never:
		state = "Not verified yet"
		if p.Waits != "" {
			more = p.Waits
		}
		return state, more, ink
	case vw.Live:
		return vw.Line(now), "", theme.Text
	case bad > 0:
		return vw.Title(), verifiedAgo(now, r.At, p.Changed), SbRed()
	case vw.Tone() == isolation.ToneLimit:
		return vw.Title(), verifiedAgo(now, r.At, p.Changed), uiview.SbAmber()
	case r.State == isolation.Failed:
		return vw.Title(), r.Err, SbRed()
	case r.State == isolation.Stopped:
		return vw.Title(), uiview.Ago(now, r.At), ink
	}
	return uiview.UpperFirst(verifiedAgo(now, r.At, p.Changed)), lowerFirst(vw.Title()), ink
}

func verifiedAgo(now, at time.Time, changed bool) string {
	out := "verified " + uiview.Ago(now, at)
	if changed {
		out += ", before its sandbox changed"
	}
	return out
}

func verifyHow(sp core.Space) string {
	n := len(probe.Order)
	if sp.Sandbox.Type == core.SandboxMac {
		return fmt.Sprintf("Verify runs a program as bento's agents get it, under this space's profile, without its secrets, and tries %d ways out. About a minute.", n)
	}
	return fmt.Sprintf("Verify starts a container as bento's agents get it, without its secrets, and tries %d ways out. About a minute.", n)
}

func (u *SettingsView) sandboxedIn(id core.ID) []sandboxedPane {
	var out []sandboxedPane
	u.eachSandboxed(func(sp *core.Space, wt *core.Worktree, p *core.Pane) {
		if sp.ID != id {
			return
		}
		title := p.Title
		for i := range wt.Tabs {
			for j := range wt.Tabs[i].Panes {
				if wt.Tabs[i].Panes[j].ID == p.ID && wt.Tabs[i].Title != "" {
					title = wt.Tabs[i].Title
				}
			}
		}
		out = append(out, sandboxedPane{space: *sp, branch: wt.Branch, pane: *p, title: title})
	})
	return out
}

func (u *SettingsView) openSpace(gtx layout.Context, v *SandboxesView, r *sbSpaceRow, sp core.Space, now []sandboxedPane, places []SbPlace) layout.Dimensions {
	if len(r.agents) < len(now) {
		r.agents = make([]widget.Clickable, len(now))
	}
	for i, n := range now {
		if r.agents[i].Clicked(gtx) && n.pane.AgentID != "" {
			r.hit = true
			u.Sink().Push(core.FocusAgent{ID: n.pane.AgentID})
		}
	}
	if r.runs.Clicked(gtx) {
		r.hit = true
		r.showRuns = !r.showRuns
	}
	if r.settings.Clicked(gtx) {
		r.hit = true
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
	}
	plan := "Start an agent in " + sp.Name + " to see the exact sandbox bento asks for."
	if u.Sandbox() != nil && sp.Sandbox.On() {
		wt := u.State().ActiveWorktreeID
		if len(sp.Worktrees) > 0 && !spaceHas(sp, wt) {
			wt = sp.Worktrees[0].ID
		}
		if t := u.Sandbox().SandboxPlanText(sp.ID, wt); t != "" {
			plan = t
		}
	}
	if r.copy.Clicked(gtx) {
		r.hit = true
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(plan))})
	}
	var children []layout.FlexChild
	for i, n := range now {
		name := n.pane.Name
		if ag, ok := u.State().AgentForPane(n.pane.ID); ok {
			name = ag.Name
		}
		since := ""
		if !n.pane.Sandbox.Began.IsZero() {
			since = "started " + uiview.Ago(gtx.Now, n.pane.Sandbox.Began)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return r.agents[i].Layout(gtx, kit.LabelledBox("sandboxed:"+string(n.pane.ID), func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, name).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.title == "" || n.title == name {
								return layout.Dimensions{}
							}
							return u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, " · "+n.title).Layout(gtx)
						}),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, n.branch).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if since == "" || gtx.Constraints.Max.X < gtx.Dp(120) {
								return layout.Dimensions{}
							}
							return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · "+since).Layout(gtx)
						}),
					)
				})
			}))
		}))
	}
	if len(now) == 0 {
		children = append(children, layout.Rigid(u.Area("sandboxes-none:"+sp.Name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Nothing of "+sp.Name+" runs in a sandbox now.").Layout)))
	}
	children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !sp.Sandbox.On() {
					return layout.Dimensions{}
				}
				text := "Show Sandbox Commands"
				if r.showRuns {
					text = "Hide Sandbox Commands"
				}
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &r.runs, "btn:sandboxes-runs:"+sp.Name, text, false)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &r.settings, "btn:sandboxes-space-settings:"+sp.Name, "Sandbox Settings of "+sp.Name+"…", false)
			}),
		)
	}))
	if r.showRuns && sp.Sandbox.On() {
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &r.copy, "btn:sandboxes-copy:"+sp.Name, "Copy", false)
		}), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, plan)
			l.MaxLines = 0
			return u.Area("sandboxes-runs-text:"+sp.Name, l.Layout)(gtx)
		}))
	}
	for _, p := range places {
		if p.Report == nil {
			continue
		}
		children = append(children, kit.Vspace(12))
		if len(places) > 1 {
			children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "On "+p.Name).Layout), kit.Vspace(4))
		}
		children = append(children, layout.Rigid(p.Report))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func spaceHas(sp core.Space, wt core.ID) bool {
	for i := range sp.Worktrees {
		if sp.Worktrees[i].ID == wt {
			return true
		}
	}
	return false
}
