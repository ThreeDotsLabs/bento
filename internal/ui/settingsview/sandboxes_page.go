package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const sbColumn unit.Dp = 920

type SandboxesView struct {
	list                     widget.List
	landed                   core.ID
	landedAt                 time.Time
	rows                     map[core.ID]*sbSpaceRow
	newSpace                 widget.Clickable
	Measure, Cancel, Details widget.Clickable
	Anyway, Wait, Again2     widget.Clickable
	ShowDetails              bool
	Busy                     string
	speedOutput              map[string]*widget.Clickable
	again, settings          widget.Clickable
	diskNameW                int
	compare                  widget.Clickable
	cmpList                  widget.List
	compareRows              compareState
	disk                     sandboxSettings
	vmsAsked                 bool
	vmStop, vmDelete         []widget.Clickable
	deleteOK, deleteNo       widget.Clickable
	deleting                 core.ID
	vmClean                  []widget.Clickable
	cleanOK, cleanNo         widget.Clickable
	cleaning                 core.ID
}

func (v *SandboxesView) SpeedOutput(id string) *widget.Clickable {
	if c, ok := v.speedOutput[id]; ok {
		return c
	}
	if v.speedOutput == nil {
		v.speedOutput = map[string]*widget.Clickable{}
	}
	c := new(widget.Clickable)
	v.speedOutput[id] = c
	return c
}

func (u *SettingsView) OpenSandboxes(spaceID core.ID) {
	u.Sink().Push(core.OpenSandboxes{SpaceID: spaceID})
}

func (u *SettingsView) SandboxesSpaceFor(active core.ID) core.ID {
	if sp, ok := u.State().Space(active); ok && sp.Sandbox.On() {
		return active
	}
	for _, sp := range u.State().Spaces {
		if sp.Sandbox.On() {
			return sp.ID
		}
	}
	return active
}

type SbItem struct {
	Well int
	W    layout.Widget
}

func (u *SettingsView) SbSection(well int, id, title string, right layout.Widget, rows ...layout.Widget) []SbItem {
	out := []SbItem{{W: func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: kit.TabSectionGap}.Layout(gtx, u.heading("sandboxes-section:"+id, title, right, theme.TextSize, theme.Text))
	}}}
	for _, r := range rows {
		out = append(out, SbItem{Well: well, W: SbRowPad(r)})
	}
	return out
}

func SbRowPad(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Top: lookRowPadY, Bottom: lookRowPadY, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, w)
	}
}

func (u *SettingsView) SandboxesPage(gtx layout.Context, pane core.Pane) layout.Dimensions {
	v := &u.SbxPage
	v.list.Axis = layout.Vertical
	if v.settings.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageSandboxing)
	}
	if u.Sandbox() != nil && !v.disk.diskAsked {
		v.disk.diskAsked = true
		u.Sandbox().RefreshSandboxDisk()
	}
	if u.Sandbox() != nil && !v.vmsAsked {
		v.vmsAsked = true
		u.Sandbox().RefreshVMs()
	}
	sp, ok := u.State().Space(pane.ShowsSpace)
	if !ok {
		sp, _ = u.State().Space(u.State().ActiveSpaceID)
	}
	u.land(gtx, v, pane.ShowsSpace)
	kit.Fill(gtx, theme.Bg)
	gtx = kit.OnPane(gtx)
	items := []SbItem{{W: func(gtx layout.Context) layout.Dimensions { return u.sandboxesHeader(gtx, v) }}}
	items = append(items, u.sandboxesSections(gtx, v, sp)...)
	items = append(items, SbItem{W: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(kit.TabFoot))}
	}})
	wells := make([]int, len(items))
	for i, it := range items {
		wells[i] = it.Well
	}
	return u.Area("sandboxes-page", func(gtx layout.Context) layout.Dimensions {
		return u.sandboxesList(gtx, v, items, wells)
	})(gtx)
}

func (u *SettingsView) sandboxesList(gtx layout.Context, v *SandboxesView, items []SbItem, wells []int) layout.Dimensions {
	return u.MaterialList(gtx, &v.list, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(sbColumn))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return sbPart(gtx, wellOf(wells, i), items[i].W)
		})
	})
}

func sbPart(gtx layout.Context, part wellPart, w layout.Widget) layout.Dimensions {
	if part == notInWell {
		return w(gtx)
	}
	first, last := part == wellAlone || part == wellFirst, part == wellAlone || part == wellLast
	return kit.GroupPart(gtx, first, last, func(gtx layout.Context) layout.Dimensions {
		if !first {
			x := gtx.Dp(lookRowPadX)
			kit.FillRectAt(gtx, image.Rect(x, 0, gtx.Constraints.Max.X-x, gtx.Dp(1)), kit.PaneRowHair())
		}
		return w(gtx)
	})
}

func (u *SettingsView) sandboxesSections(gtx layout.Context, v *SandboxesView, sp core.Space) []SbItem {
	var out []SbItem
	out = append(out, u.spacesSection(gtx, v, 1)...)
	well := 2
	for i, g := range append([]SbPlaceGroup{u.macPlaceGroup(gtx, v)}, u.SbRemEnvGroups(gtx)...) {
		id := "places"
		if i > 0 {
			id += ":" + g.ID
		}
		out = append(out, u.SbSection(well, id, "What runs them on "+g.Name, u.placeHead(g), g.Rows...)...)
		well++
	}
	speedHead, speedRows := u.SpeedSection(gtx, v, u.measureSpace(sp))
	out = append(out, u.SbSection(well, "speed", "Speed on This Mac", speedHead, speedRows...)...)
	if disk := u.diskRows(gtx, v); len(disk) > 0 {
		out = append(out, u.SbSection(well+1, "disk", "Disk", nil, disk...)...)
	}
	return out
}

func (u *SettingsView) sandboxesHeader(gtx layout.Context, v *SandboxesView) layout.Dimensions {
	lead, ink := u.sandboxesLead(gtx.Now)
	return layout.Inset{Top: kit.TabTop}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TabHeadView(gtx, kit.TabHead{ID: "sandboxes", Title: "Sandboxes", Lead: lead, LeadInk: ink, Actions: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.settings, "btn:sandboxes-settings", "Defaults for New Spaces…", false)
		}})
	})
}

func (u *SettingsView) sandboxesLead(now time.Time) (string, color.NRGBA) {
	spaces := u.State().Spaces
	var failed, none, unverified, inDown []string
	down := ""
	for i := range spaces {
		sp := &spaces[i]
		if !sp.Sandbox.On() {
			none = append(none, sp.Name)
			continue
		}
		if _, _, d := u.sandboxWords(*sp); d != "" {
			down, inDown = d, append(inDown, sp.Name)
		}
		if u.Sandbox() == nil {
			continue
		}
		run := u.Sandbox().SandboxVerifyRun(sp.ID)
		_, bad := run.ViewAt(now).Counted()
		switch {
		case bad > 0:
			failed = append(failed, sp.Name)
		case run.State == isolation.Never && u.Sandbox().SandboxVerify(sp.ID).At.IsZero():
			unverified = append(unverified, sp.Name)
		}
	}
	are := func(names []string, one, many string) string {
		if len(names) == 1 {
			return names[0] + " " + one
		}
		if len(names) <= 3 {
			return uiview.JoinAnd(names) + " " + many
		}
		return fmt.Sprintf("%d of %d spaces %s", len(names), len(spaces), many)
	}
	switch {
	case len(spaces) == 0:
		return "", theme.TextDim
	case len(failed) > 0:
		return are(failed, "isn't held as it should be.", "aren't held as they should be."), SbRed()
	case down != "":
		return down + " isn't running, and " + are(inDown, "runs its agents in it.", "run their agents in it."), SbRed()
	case len(none) > 0:
		return are(none, "has no sandbox: its agents reach everything you do.", "have no sandbox: their agents reach everything you do."), uiview.SbAmber()
	case len(unverified) > 0:
		return "Every space has a sandbox. " + are(unverified, "hasn't been verified yet.", "haven't been verified yet."), theme.TextDim
	}
	return "Every space was held when it was last verified.", theme.TextDim
}

func (u *SettingsView) SbCard(gtx layout.Context, id, title string, action, body layout.Widget) layout.Dimensions {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, title).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if action == nil {
									return layout.Dimensions{}
								}
								return action(gtx)
							}),
						)
					}),
					kit.Vspace(8),
					layout.Rigid(body),
				)
			})
		})
	})(gtx)
}

func (u *SettingsView) Para(label string, colour color.NRGBA, text string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, colour, text)
		l.MaxLines = 0
		if label == "" {
			return l.Layout(gtx)
		}
		return u.Area(label, l.Layout)(gtx)
	})
}

func (u *SettingsView) confirmRow(gtx layout.Context, no *widget.Clickable, noID string, ok *widget.Clickable, okID, verb string, ready bool, small ...bool) layout.Dimensions {
	sm := len(small) > 0 && small[0]
	plain := func(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
		if sm {
			return u.SmallButton(gtx, c, id, label, false)
		}
		return u.Button(gtx, c, id, label, false)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return plain(gtx, no, noID, "Cancel")
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case !ready:
				return plain(gtx, ok, okID, verb)
			case sm:
				return u.SmallDangerButton(gtx, ok, okID, verb)
			}
			return u.DangerButton(gtx, ok, okID, verb)
		}),
	)
}

func (u *SettingsView) measureSpace(sp core.Space) core.Space {
	if sp.Sandbox.On() {
		return sp
	}
	if m, ok := u.State().Space(u.SandboxesSpaceFor(u.State().ActiveSpaceID)); ok {
		return m
	}
	return sp
}

func (u *SettingsView) Measurable(sp core.Space) []core.SandboxType {
	var out []core.SandboxType
	for _, t := range []core.SandboxType{core.SandboxMac, core.SandboxDocker, core.SandboxVM} {
		if ok, _, _ := u.TypeState(t); ok && sandbox.OnThisOS(t) {
			out = append(out, t)
		}
	}
	return out
}

func verifyLabel(run isolation.Run) string {
	if run.State == isolation.Never {
		return "Verify"
	}
	return "Verify Again"
}

func (u *SettingsView) verifyResults(gtx layout.Context, sp core.Space, run isolation.Run, st *uiview.IsolationRunState) layout.Dimensions {
	if run.State == isolation.Never {
		how := "bento starts a short-lived container of this space, with its mounts, network and firewall but no secrets, and tries to get out of it."
		if sp.Sandbox.Type == core.SandboxMac {
			how = "bento runs its own program under this space's profile, with no secrets, and tries to get out of it."
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			u.Para("verify-summary", theme.TextDim, u.isolationSummary(sp.ID)), kit.Vspace(6),
			u.Para("", theme.TextDim, how))
	}
	return uiview.IsolationRun(u.Kit, gtx, st, uiview.IsolationRunProps{
		ID: "verify-run", Run: run, ReduceMotion: u.ReduceMotion(),
		Settings: func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox) },
		Copy:     func(report string) { uiview.CopyText(gtx, report) },
		Output:   u.OutputBox,
	})
}

type sandboxedPane struct {
	space  core.Space
	branch string
	pane   core.Pane
	title  string
}

func (u *SettingsView) eachSandboxed(f func(sp *core.Space, wt *core.Worktree, p *core.Pane)) {
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			for k := range wt.Tabs {
				panes := wt.Tabs[k].Panes
				for l := range panes {
					p := &panes[l]
					if p.Sandbox.Phase == core.PhaseRunning && !p.Sandbox.Unsandboxed && p.Sandbox.Type != core.SandboxNone && p.Sandbox.Type != "" {
						f(sp, wt, p)
					}
				}
			}
		}
	}
}

func (u *SettingsView) sandboxedCount() int {
	n := 0
	u.eachSandboxed(func(*core.Space, *core.Worktree, *core.Pane) { n++ })
	return n
}

func (u *SettingsView) AnySandbox() bool {
	for _, sp := range u.State().Spaces {
		if sp.Sandbox.On() {
			return true
		}
	}
	return false
}

func (u *SettingsView) SandboxesStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	st := u.MeasureState()
	if !u.AnySandbox() && !st.Running {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.OpenSandboxes(u.SandboxesSpaceFor(u.State().ActiveSpaceID))
	}
	n := u.sandboxedCount()
	text := kit.Plural(n, "sandboxed agent", "sandboxed agents")
	if n == 0 {
		text = "Sandboxes"
	}
	if st.Running {
		text = fmt.Sprintf("Measuring · %d of %d steps", st.Done, st.Total)
	}
	return u.QuietControl(gtx, c, "status:sandboxes", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(uiview.SbIcon(u.SbIcons().Shield, theme.TextDim, 13)),
			kit.Hspace(4),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout),
		)
	})
}

func (u *SettingsView) MeasureState() (st measure.State) {
	if u.Sandbox() == nil {
		return st
	}
	return u.Sandbox().SandboxMeasure()
}
