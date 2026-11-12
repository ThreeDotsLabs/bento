package ui

import (
	"fmt"
	"image/color"
	"io"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type sandboxesView struct {
	pick                     combo
	shown                    core.ID
	list                     widget.List
	measure, cancel, details widget.Clickable
	anyway, wait, again2     widget.Clickable
	showDetails              bool
	busy                     string
	verify, checks           widget.Clickable
	showChecks               bool
	again, settings          widget.Clickable
	agents                   []widget.Clickable
	runs, copy               widget.Clickable
	showRuns                 bool
	all                      widget.Clickable
	showAll                  bool
	disk                     sandboxSettings
	vmsAsked                 bool
	vmStop, vmDelete         []widget.Clickable
	deleteOK, deleteNo       widget.Clickable
	deleting                 core.ID
	vmClean                  []widget.Clickable
	cleanOK, cleanNo         widget.Clickable
	cleaning                 core.ID
}

func (u *UI) openSandboxes(spaceID core.ID) {
	u.sink.Push(core.OpenSandboxes{SpaceID: spaceID})
}

func (u *UI) sandboxesSpaceFor(active core.ID) core.ID {
	if sp, ok := u.state.Space(active); ok && sp.Sandbox.On() {
		return active
	}
	for _, sp := range u.state.Spaces {
		if sp.Sandbox.On() {
			return sp.ID
		}
	}
	return active
}

func (u *UI) sandboxesPage(gtx layout.Context, pane core.Pane) layout.Dimensions {
	v := &u.sbxPage
	if v.list.Axis != layout.Vertical {
		v.list.Axis = layout.Vertical
		v.pick.ed.SingleLine, v.pick.ed.Submit = true, true
	}
	sp, ok := u.state.Space(pane.ShowsSpace)
	if !ok {
		sp, ok = u.state.Space(u.state.ActiveSpaceID)
	}
	if !ok {
		return u.label(theme.FontUI, theme.TextSize, theme.TextDim, "No spaces yet.").Layout(gtx)
	}
	if v.shown != sp.ID {
		v.shown = sp.ID
		v.pick.setText(sp.Name)
	}
	var names []string
	for _, s := range u.state.Spaces {
		names = append(names, s.Name)
	}
	v.pick.options = names
	v.pick.update(gtx)
	if text := strings.TrimSpace(v.pick.ed.Text()); text != "" && text != sp.Name {
		for _, s := range u.state.Spaces {
			if s.Name == text {
				u.openSandboxes(s.ID)
			}
		}
	}
	if v.settings.Clicked(gtx) {
		u.openSettingsAt(pageSandboxing)
	}
	return u.materialList(gtx, &v.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.sandboxesCards(gtx, v, sp)
		})
	})
}

func (u *UI) sandboxesCards(gtx layout.Context, v *sandboxesView, sp core.Space) layout.Dimensions {
	third := func(w layout.Widget) layout.FlexChild { return layout.Flexed(1, w) }
	gap := hspace(14)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sandboxesHeader(gtx, v) }),
		vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				third(func(gtx layout.Context) layout.Dimensions { return u.thisMacCard(gtx, v) }), gap,
				third(func(gtx layout.Context) layout.Dimensions { return u.speedCard(gtx, v, sp) }), gap,
				third(func(gtx layout.Context) layout.Dimensions { return u.isolationCard(gtx, v, sp) }),
			)
		}),
		vspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(2, func(gtx layout.Context) layout.Dimensions {
					return u.compareCard(gtx, v)
				}), gap,
				third(func(gtx layout.Context) layout.Dimensions { return u.diskCard(gtx, v) }),
			)
		}),
		vspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.vmsCard(gtx, v) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.speedTableCard(gtx, v, sp) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.agentsCard(gtx, v, sp) }),
	)
}

func (u *UI) sandboxesHeader(gtx layout.Context, v *sandboxesView) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Sandboxes").Layout)
		}),
		hspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Dp(280)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.comboField("sandboxes-space", "For the space", &v.pick, "")(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &v.settings, "btn:sandboxes-settings", "Defaults for new spaces: Settings › Sandboxing…")
			})
		}),
	)
}

func (u *UI) sbCard(gtx layout.Context, id, title string, action, body layout.Widget) layout.Dimensions {
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if action == nil {
								return layout.Dimensions{}
							}
							return action(gtx)
						}),
					)
				}),
				vspace(8),
				layout.Rigid(body),
			)
		})
	})(gtx)
}

func (u *UI) para(label string, colour color.NRGBA, text string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, colour, text)
		l.MaxLines = 0
		if label == "" {
			return l.Layout(gtx)
		}
		return u.area(label, l.Layout)(gtx)
	})
}

func (u *UI) confirmRow(gtx layout.Context, no *widget.Clickable, noID string, ok *widget.Clickable, okID, verb string, ready bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, no, noID, "Cancel", false)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ready {
				return u.button(gtx, ok, okID, verb, false)
			}
			return u.dangerButton(gtx, ok, okID, verb)
		}),
	)
}

func (u *UI) thisMacCard(gtx layout.Context, v *sandboxesView) layout.Dimensions {
	if v.again.Clicked(gtx) && u.sandbox != nil {
		u.sandbox.RefreshSandboxDetection()
	}
	action := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.area("sandbox-checked", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.checkedAgo()).Layout)),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &v.again, "btn:sandbox-check-again", "Check again")
			}),
		)
	}
	return u.sbCard(gtx, "sandboxes-card:mac", "This Mac", action, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.detectedRows()...)
	})
}

func (u *UI) measurable(sp core.Space) []core.SandboxType {
	var out []core.SandboxType
	for _, t := range []core.SandboxType{core.SandboxMac, core.SandboxDocker, core.SandboxVM} {
		if ok, _, _ := u.typeState(t); ok {
			out = append(out, t)
		}
	}
	return out
}

func measuredTypes(ts []core.SandboxType) string {
	if len(ts) == 0 {
		return "nothing: this Mac runs no sandbox yet"
	}
	var names []string
	for _, t := range ts {
		names = append(names, t.Name())
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (u *UI) isolationCard(gtx layout.Context, v *sandboxesView, sp core.Space) layout.Dimensions {
	if v.checks.Clicked(gtx) {
		v.showChecks = !v.showChecks
	}
	if v.verify.Clicked(gtx) && u.sandbox != nil && sp.Sandbox.On() {
		u.sandbox.VerifySandbox(sp.ID)
	}
	var st probe.State
	if u.sandbox != nil {
		st = u.sandbox.SandboxVerify(sp.ID)
	}
	action := func(gtx layout.Context) layout.Dimensions {
		if !sp.Sandbox.On() {
			return layout.Dimensions{}
		}
		label := "Verify"
		if !st.At.IsZero() {
			label = "Verify again"
		}
		return u.busyButton(gtx, &v.verify, "btn:verify", label, true, st.Running)
	}
	return u.sbCard(gtx, "sandboxes-card:isolation", "Isolation of "+sp.Name, action, func(gtx layout.Context) layout.Dimensions {
		if !sp.Sandbox.On() {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				u.para("verify-summary", theme.TextDim, sp.Name+" runs with no sandbox: its agents reach everything you do. Verify tests a space's own sandbox."))
		}
		return u.verifyResults(gtx, sp, st, &v.checks, v.showChecks)
	})
}

func (u *UI) verifyResults(gtx layout.Context, sp core.Space, st probe.State, fold *widget.Clickable, all bool) layout.Dimensions {
	how := "bento starts a short-lived container of this space, with its mounts, network and firewall but no secrets, and tries to get out of it."
	if sp.Sandbox.Type == core.SandboxMac {
		how = "bento runs its own program under this space's profile, with no secrets, and tries to get out of it."
	}
	children := []layout.FlexChild{u.para("verify-summary", theme.TextDim, u.isolationSummary(sp.ID)), vspace(6)}
	if st.Problem != "" {
		children = append(children, u.para("", sbRed(), st.Problem), vspace(6))
	}
	hidden := 0
	for _, a := range st.Result.Attempts {
		if !all && fold != nil && (a.Blocked || a.Skipped != "") {
			hidden++
			continue
		}
		text, col := "blocked · "+a.Why, sbGreen()
		switch {
		case a.Skipped != "":
			text, col = "not tried · "+a.Skipped, theme.TextDim
		case !a.Blocked && a.Chosen:
			text, col = "allowed · your choice", sbAmber()
		case !a.Blocked:
			text, col = "got through · "+a.Why, sbRed()
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.area("verify-check:"+a.Name, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, probe.Labels[a.Name]).Layout),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, col, text).Layout),
				)
			})(gtx)
		}), vspace(3))
	}
	if fold != nil && (hidden > 0 || all) && len(st.Result.Attempts) > 0 {
		text := fmt.Sprintf("Show the %d checks that held", hidden)
		if all {
			text = "Only what got through"
		}
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, fold, "btn:verify-checks", text)
		}))
	}
	if st.At.IsZero() && !st.Running {
		children = append(children, u.para("", theme.TextDim, how))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) compareCard(gtx layout.Context, v *sandboxesView) layout.Dimensions {
	if v.all.Clicked(gtx) {
		v.showAll = !v.showAll
	}
	action := func(gtx layout.Context) layout.Dimensions {
		text := "All of it…"
		if v.showAll {
			text = "Fewer rows"
		}
		return u.link(gtx, &v.all, "btn:compare-all", text)
	}
	return u.sbCard(gtx, "sandboxes-card:compare", "Compare", action, func(gtx layout.Context) layout.Dimensions {
		return u.compareRows(gtx, v.showAll)
	})
}

func (u *UI) diskCard(gtx layout.Context, v *sandboxesView) layout.Dimensions {
	section := func(title string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 4}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, title).Layout)
		})
	}
	dim := func(text string) layout.FlexChild { return u.para("", theme.TextDim, text) }
	rows := u.sandboxImageRows(gtx, &v.disk, section, dim)
	if len(rows) == 0 {
		rows = []layout.FlexChild{dim("Docker isn't used on this Mac.")}
	}
	return u.sbCard(gtx, "sandboxes-card:disk", "Disk and bento's image", nil, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

type sandboxedPane struct {
	space  core.Space
	branch string
	pane   core.Pane
}

func (u *UI) eachSandboxed(f func(sp *core.Space, wt *core.Worktree, p *core.Pane)) {
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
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

func (u *UI) sandboxedNow() []sandboxedPane {
	var out []sandboxedPane
	u.eachSandboxed(func(sp *core.Space, wt *core.Worktree, p *core.Pane) {
		out = append(out, sandboxedPane{space: *sp, branch: wt.Branch, pane: *p})
	})
	return out
}

func (u *UI) sandboxedCount() int {
	n := 0
	u.eachSandboxed(func(*core.Space, *core.Worktree, *core.Pane) { n++ })
	return n
}

func (u *UI) agentsCard(gtx layout.Context, v *sandboxesView, sp core.Space) layout.Dimensions {
	now := u.sandboxedNow()
	if len(v.agents) < len(now) {
		v.agents = make([]widget.Clickable, len(now))
	}
	for i, n := range now {
		if v.agents[i].Clicked(gtx) && n.pane.AgentID != "" {
			u.sink.Push(core.FocusAgent{ID: n.pane.AgentID})
		}
	}
	if v.runs.Clicked(gtx) {
		v.showRuns = !v.showRuns
	}
	plan := "Start an agent in " + sp.Name + " to see the exact sandbox bento asks for."
	if u.sandbox != nil {
		if t := u.sandbox.SandboxPlanText(sp.ID, u.state.ActiveWorktreeID); t != "" {
			plan = t
		}
	}
	if v.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(plan))})
	}
	action := func(gtx layout.Context) layout.Dimensions {
		text := "Sandbox Commands…"
		if v.showRuns {
			text = "Hide Sandbox Commands"
		}
		return u.link(gtx, &v.runs, "btn:sandboxes-runs", text)
	}
	return u.sbCard(gtx, "sandboxes-card:agents", "In sandboxes now", action, func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		if len(now) == 0 {
			children = append(children, u.para("sandboxes-none", theme.TextDim, "Nothing runs in a sandbox now."))
		}
		for i, n := range now {
			name := n.pane.Name
			if ag, ok := u.state.AgentForPane(n.pane.ID); ok {
				name = ag.Name
			}
			since := ""
			if !n.pane.Sandbox.Began.IsZero() {
				since = "started " + ago(gtx.Now, n.pane.Sandbox.Began)
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.agents[i].Layout(gtx, labelledBox("sandboxed:"+string(n.pane.ID), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						col := func(w unit.Dp, text string, colour color.NRGBA, font font.Font) layout.FlexChild {
							return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
								return u.label(font, theme.TextSizeSmall, colour, text).Layout(gtx)
							})
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							col(180, name, theme.Text, theme.FontUI),
							col(260, n.space.Name+" / "+n.branch, theme.TextDim, theme.FontMono),
							col(140, n.pane.Sandbox.Type.Name(), theme.TextDim, theme.FontUI),
							layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, since).Layout),
						)
					})
				}))
			}))
		}
		if v.showRuns {
			children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &v.copy, "btn:compare-copy", "Copy")
			}), vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, plan)
				l.MaxLines = 0
				return u.area("compare-runs", l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) anySandbox() bool {
	for _, sp := range u.state.Spaces {
		if sp.Sandbox.On() {
			return true
		}
	}
	return false
}

func (u *UI) sandboxesStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	st := u.measureState()
	if !u.anySandbox() && !st.Running {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.openSandboxes(u.sandboxesSpaceFor(u.state.ActiveSpaceID))
	}
	n := u.sandboxedCount()
	text := plural(n, "sandboxed agent", "sandboxed agents")
	if n == 0 {
		text = "Sandboxes"
	}
	if st.Running {
		text = fmt.Sprintf("Measuring · %d of %d steps", st.Done, st.Total)
	}
	return u.quietControl(gtx, c, "status:sandboxes", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(sbIcon(u.sbIcons.shield, theme.TextDim, 13)),
			hspace(4),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout),
		)
	})
}

func (u *UI) measureState() (st measure.State) {
	if u.sandbox == nil {
		return st
	}
	return u.sandbox.SandboxMeasure()
}
