package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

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
	sbState   unit.Dp = 210
	sbEnd     unit.Dp = 156
	sbWide    unit.Dp = 600
	sbNameCol unit.Dp = 150
	sbIndent          = thingTile + thingGap
	sbLit             = 3 * time.Second
)

type sbRow struct{ Mark, Words, State, End layout.Widget }

func (u *SettingsView) sbRowView(gtx layout.Context, r sbRow) layout.Dimensions {
	wide := gtx.Constraints.Max.X >= gtx.Dp(sbWide)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	fixed := func(w unit.Dp, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(w)
			gtx.Constraints = layout.Constraints{Min: image.Pt(px, 0), Max: image.Pt(px, gtx.Constraints.Max.Y)}
			if content == nil {
				return layout.Dimensions{Size: image.Pt(px, 0)}
			}
			d := content(gtx)
			d.Size.X = px
			return d
		})
	}
	children := []layout.FlexChild{
		fixed(thingTile, r.Mark), kit.Hspace(thingGap),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			room := gtx.Constraints.Max.X
			gtx.Constraints.Min = image.Point{}
			words := r.Words
			if !wide && r.State != nil {
				words = func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(r.Words), kit.Vspace(3), layout.Rigid(r.State))
				}
			}
			d := words(gtx)
			d.Size.X = room
			return d
		}),
	}
	if wide && r.State != nil {
		children = append(children, kit.Hspace(16), fixed(sbState, r.State))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		least := 0
		if wide && r.State != nil {
			least = gtx.Dp(sbEnd)
		}
		if r.End == nil {
			return layout.Dimensions{Size: image.Pt(least, 0)}
		}
		gtx.Constraints.Min = image.Pt(min(least, gtx.Constraints.Max.X), 0)
		return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return layout.Inset{Left: 12}.Layout(gtx, r.End)
		})
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

type SbPlace struct {
	ID, Name     string
	Run          isolation.Run
	Waits        string
	Button       *uiview.IsolationButton
	ButtonID     string
	Verify, Stop func()
	Report       layout.Widget
	Iso          *uiview.IsolationRunState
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
	choose     widget.Clickable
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
					return u.Button(gtx, &v.newSpace, "btn:sandboxes-new-space", "New Space…", false)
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
	how := ""
	for i := range u.State().Spaces {
		sp := u.State().Spaces[i]
		if how == "" && u.neverVerified(sp) {
			how = verifyHow
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return u.sbSpaceRowView(gtx, v, sp, busy) })
	}
	if v.compare.Clicked(gtx) {
		u.OpenSandboxCompare()
	}
	compare := func(gtx layout.Context) layout.Dimensions {
		return u.iconSmallButton(gtx, &v.compare, "btn:sandboxes-compare", u.Icons().SideBySide, "Compare Sandbox Types…")
	}
	out := u.SbSection(well, "spaces", "Spaces", compare, rows...)
	if how != "" {
		head := out[0].W
		out[0].W = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(head), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 10}.Layout(gtx, u.Area("sandboxes-verify-how", u.NoteColour(how, theme.TextDim)))
			}))
		}
	}
	return out
}

var verifyHow = fmt.Sprintf("Verify starts a sandbox as bento's agents get it, without your secrets, and tries %d ways out of it. It takes about a minute.", len(probe.Order))

func (u *SettingsView) neverVerified(sp core.Space) bool {
	return sp.Sandbox.On() && u.Sandbox() != nil && u.Sandbox().SandboxVerifyRun(sp.ID).State == isolation.Never && u.Sandbox().SandboxVerify(sp.ID).At.IsZero()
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
			return "Docker, by " + e.Name, theme.TextDim, ""
		}
		if e, ok := det.Down(); ok {
			return "Docker: " + e.DownWords(), SbRed(), e.Name
		}
		return "Docker isn't found", SbRed(), "Docker"
	}
	return sp.Sandbox.Type.Name(), theme.TextDim, ""
}

func (u *SettingsView) macPlace(gtx layout.Context, v *SandboxesView, r *sbSpaceRow, sp core.Space, busy, down string) SbPlace {
	p := SbPlace{ID: "mac", Name: "This Mac", Button: &r.verify, ButtonID: "btn:verify:" + sp.Name}
	if !sp.Sandbox.On() {
		p.NoVerify, p.Says = true, "agents reach everything you do"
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
		p.Iso = &r.iso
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
	if r.choose.Clicked(gtx) {
		r.hit = true
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
	}
	if down == "" {
		ink = theme.TextDim
	}
	name := func(gtx layout.Context) layout.Dimensions {
		run := words
		if agents > 0 {
			run += ","
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, sp.Name)
				l.MaxLines = 1
				return u.Area("sandboxes-space-name:"+sp.Name, l.Layout)(gtx)
			}),
			kit.Vspace(1),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Area("sandboxes-space-sandbox:"+sp.Name, u.NoteColour(run, ink))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if agents == 0 {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 4}.Layout(gtx, u.Area("sandboxes-space-agents:"+sp.Name, u.NoteColour(kit.Plural(agents, "agent", "agents")+" in it now", theme.TextDim)))
					}),
				)
			}),
		)
	}
	head := func(gtx layout.Context) layout.Dimensions {
		mark := func(gtx layout.Context) layout.Dimensions { return u.SpaceTileAt(gtx, sp.Name, thingTile) }
		if len(places) == 1 {
			p := places[0]
			return kit.LabelBox(gtx, "sandboxes-place:"+sp.Name+":"+p.ID, func(gtx layout.Context) layout.Dimensions {
				return u.sbRowView(gtx, sbRow{Mark: mark, Words: name, State: u.placeStateW(sp, p), End: u.placeButton(r, sp, p)})
			})
		}
		rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.sbRowView(gtx, sbRow{Mark: mark, Words: name})
		})}
		for _, p := range places {
			rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.LabelBox(gtx, "sandboxes-place:"+sp.Name+":"+p.ID, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, "On "+p.Name)
					l.MaxLines = 1
					return u.sbRowView(gtx, sbRow{Words: u.Area("sandboxes-place-name:"+sp.Name+":"+p.ID, l.Layout), State: u.placeStateW(sp, p), End: u.placeButton(r, sp, p)})
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	var headSize image.Point
	body := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := r.press.Layout(gtx, kit.LabelledBox("sandboxes-space-head:"+sp.Name, head))
			headSize = d.Size
			return d
		})}
		if open {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				in := layout.Inset{Top: 10, Bottom: 4, Left: sbIndent}
				if gtx.Constraints.Max.X < gtx.Dp(sbWide) {
					in.Left = 0
				}
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.openSpace(gtx, v, r, sp, now, places)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	dims := kit.LabelledBox("sandboxes-space:"+sp.Name, body)(gtx)
	if lit {
		u.landedMark(gtx, sp.Name, headSize)
	}
	if outer && !r.hit {
		r.open = !r.open
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (u *SettingsView) landedMark(gtx layout.Context, name string, size image.Point) {
	in := gtx.Dp(theme.PadSmall)
	x, y := gtx.Dp(lookRowPadX)-in, gtx.Dp(lookRowPadY)-in
	at := image.Rect(-x, -y, size.X+x, size.Y+y)
	u.Strokes.Band(gtx, at, gtx.Dp(theme.Radius), max(1, gtx.Dp(kit.RingWidth)), kit.RingInk())
	st := op.Offset(at.Min).Push(gtx.Ops)
	kit.LabelBox(gtx, "sandboxes-space-lit:"+name, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: at.Size()} })
	st.Pop()
}

func (u *SettingsView) placeStateW(sp core.Space, p SbPlace) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		state, under, ink := placeState(gtx.Now, p)
		return u.StateWords(gtx, "sandboxes-place-state:"+sp.Name+":"+p.ID, state, under, ink)
	}
}

func (u *SettingsView) placeButton(r *sbSpaceRow, sp core.Space, p SbPlace) layout.Widget {
	if p.NoVerify {
		return func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &r.choose, "btn:sandboxes-choose:"+sp.Name, "Choose Sandbox…", false)
		}
	}
	if p.Button == nil || p.Verify == nil {
		return nil
	}
	running := p.Run.State == isolation.Running
	label := "Verify"
	if p.Run.State != isolation.Never || p.Summed != "" {
		label = "Verify Again"
	}
	return func(gtx layout.Context) layout.Dimensions {
		if p.Waits != "" && !running {
			return u.DisabledButton(gtx, p.ButtonID, label, uiview.UpperFirst(p.Waits))
		}
		return p.Button.Layout(u.Kit, gtx, p.ButtonID, label, false, running)
	}
}

func placeState(now time.Time, p SbPlace) (state, under string, ink color.NRGBA) {
	ink = StateFine()
	if p.NoVerify {
		return "Not held", p.Says, StateWaits()
	}
	r := p.Run
	vw := r.ViewAt(now)
	shown, bad := vw.Counted()
	switch {
	case r.State == isolation.Never && p.Summed != "":
		return uiview.UpperFirst(p.Summed), verifiedAgo(now, p.SummedAt, false), ink
	case r.State == isolation.Never:
		return "Not verified yet", uiview.UpperFirst(p.Waits), ink
	case vw.Live:
		line := vw.Line(now)
		if head, rest, ok := strings.Cut(line, ": "); ok && r.Preparing == "" {
			return head, rest, theme.Text
		}
		return line, "", theme.Text
	case bad > 0:
		return kit.Plural(bad, "check", "checks") + " failed", verifiedAgo(now, r.At, p.Changed), StateBad()
	case vw.Tone() == isolation.ToneLimit:
		return kit.Plural(vw.Limited(), "known limit", "known limits"), verifiedAgo(now, r.At, p.Changed), StateWaits()
	case r.State == isolation.Failed:
		return vw.Title(), "why is below", StateBad()
	case r.State == isolation.Stopped:
		return "Stopped", fmt.Sprintf("after %s, %s", kit.Plural(shown, "check", "checks"), uiview.Ago(now, r.At)), ink
	}
	return "Held", verifiedAgo(now, r.At, p.Changed), ink
}

func verifiedAgo(now, at time.Time, changed bool) string {
	out := "verified " + uiview.Ago(now, at)
	if changed {
		out += ", before its sandbox changed"
	}
	return out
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
	var reports []SbPlace
	offers := false
	for _, p := range places {
		if p.Report == nil {
			continue
		}
		reports = append(reports, p)
		offers = offers || uiview.IsolationOffersSettings(p.Run, p.Run.ViewAt(gtx.Now))
	}
	buttons := u.openSpaceButtons(r, sp, offers)
	var children []layout.FlexChild
	add := func(gap unit.Dp, w layout.Widget) {
		if len(children) > 0 {
			children = append(children, kit.Vspace(gap))
		}
		children = append(children, layout.Rigid(w))
	}
	for _, p := range reports {
		if len(places) > 1 {
			add(18, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "On "+p.Name).Layout)
			children = append(children, kit.Vspace(6))
		}
		if p.Iso != nil {
			p.Iso.Beside = nil
			if len(reports) == 1 {
				p.Iso.Beside, buttons = buttons, nil
			}
		}
		children = append(children, layout.Rigid(p.Report))
	}
	if len(buttons) > 0 {
		add(18, func(gtx layout.Context) layout.Dimensions { return uiview.FlowRowMiddle(gtx, 8, 8, buttons...) })
	}
	if r.showRuns && sp.Sandbox.On() {
		add(14, func(gtx layout.Context) layout.Dimensions { return u.openSpaceCommands(gtx, r, sp) })
	}
	if len(now) > 0 {
		add(14, func(gtx layout.Context) layout.Dimensions { return u.openSpaceAgents(gtx, r, now) })
	} else if len(reports) == 0 {
		add(14, u.Area("sandboxes-none:"+sp.Name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Nothing of "+sp.Name+" runs in a sandbox now.").Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) openSpaceButtons(r *sbSpaceRow, sp core.Space, offered bool) []layout.Widget {
	var out []layout.Widget
	if sp.Sandbox.On() {
		text := "Show Commands"
		if r.showRuns {
			text = "Hide Commands"
		}
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &r.runs, "btn:sandboxes-runs:"+sp.Name, text, false)
		})
	}
	if !offered {
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &r.settings, "btn:sandboxes-space-settings:"+sp.Name, "Sandbox Settings…", false)
		})
	}
	return out
}

func (u *SettingsView) openSpaceCommands(gtx layout.Context, r *sbSpaceRow, sp core.Space) layout.Dimensions {
	wt := u.State().ActiveWorktreeID
	if len(sp.Worktrees) > 0 && !spaceHas(sp, wt) {
		wt = sp.Worktrees[0].ID
	}
	plan := u.sandboxPlanText(sp.ID, wt)
	if r.copy.Clicked(gtx) {
		r.hit = true
		uiview.CopyText(gtx, plan)
	}
	id := "sandboxes-runs-text:" + sp.Name
	var rows []layout.FlexChild
	for _, b := range u.planBlocks(id, plan, u.planMachine(sp, wt), u.planMemOf(sp.ID)) {
		rows = append(rows, layout.Rigid(b))
	}
	if _, isPlan := readPlan(plan); isPlan {
		rows = append(rows, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Button(gtx, &r.copy, "btn:sandboxes-copy:"+sp.Name, "Copy All", false)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *SettingsView) openSpaceAgents(gtx layout.Context, r *sbSpaceRow, now []sandboxedPane) layout.Dimensions {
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
							return u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, ", "+n.title).Layout(gtx)
						}),
						kit.Hspace(10),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, n.branch).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if since == "" || gtx.Constraints.Max.X < gtx.Dp(120) {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, since).Layout)
						}),
					)
				})
			}))
		}))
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
