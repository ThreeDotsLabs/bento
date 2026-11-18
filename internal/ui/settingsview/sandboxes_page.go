package settingsview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SandboxesView struct {
	pick                     kit.Combo
	shown                    core.ID
	list                     widget.List
	Measure, Cancel, Details widget.Clickable
	Anyway, Wait, Again2     widget.Clickable
	ShowDetails              bool
	Busy                     string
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

func (u *SettingsView) SandboxesPage(gtx layout.Context, pane core.Pane) layout.Dimensions {
	v := &u.SbxPage
	if v.list.Axis != layout.Vertical {
		v.list.Axis = layout.Vertical
		v.pick.Ed.SingleLine, v.pick.Ed.Submit = true, true
	}
	sp, ok := u.State().Space(pane.ShowsSpace)
	if !ok {
		sp, ok = u.State().Space(u.State().ActiveSpaceID)
	}
	if !ok {
		return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No spaces yet.").Layout(gtx)
	}
	if v.shown != sp.ID {
		v.shown = sp.ID
		v.pick.SetText(sp.Name)
	}
	var names []string
	for _, s := range u.State().Spaces {
		names = append(names, s.Name)
	}
	v.pick.Options = names
	v.pick.Update(gtx)
	if text := strings.TrimSpace(v.pick.Ed.Text()); text != "" && text != sp.Name {
		for _, s := range u.State().Spaces {
			if s.Name == text {
				u.OpenSandboxes(s.ID)
			}
		}
	}
	if v.settings.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageSandboxing)
	}
	return u.MaterialList(gtx, &v.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.sandboxesCards(gtx, v, sp)
		})
	})
}

func (u *SettingsView) sandboxesCards(gtx layout.Context, v *SandboxesView, sp core.Space) layout.Dimensions {
	third := func(w layout.Widget) layout.FlexChild { return layout.Flexed(1, w) }
	gap := kit.Hspace(14)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sandboxesHeader(gtx, v) }),
		kit.Vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				third(func(gtx layout.Context) layout.Dimensions { return u.thisMacCard(gtx, v) }), gap,
				third(func(gtx layout.Context) layout.Dimensions { return u.SpeedCard(gtx, v, sp) }), gap,
				third(func(gtx layout.Context) layout.Dimensions { return u.isolationCard(gtx, v, sp) }),
			)
		}),
		kit.Vspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(2, func(gtx layout.Context) layout.Dimensions {
					return u.compareCard(gtx, v)
				}), gap,
				third(func(gtx layout.Context) layout.Dimensions { return u.diskCard(gtx, v) }),
			)
		}),
		kit.Vspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.vmsCard(gtx, v) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SpeedTableCard(gtx, v, sp) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.agentsCard(gtx, v, sp) }),
	)
}

func (u *SettingsView) sandboxesHeader(gtx layout.Context, v *SandboxesView) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Sandboxes").Layout)
		}),
		kit.Hspace(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Dp(280)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.ComboField("sandboxes-space", "For the space", &v.pick, "")(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.dimLink(gtx, &v.settings, "btn:sandboxes-settings", "Defaults for new spaces: Settings › Sandboxing ›")
			})
		}),
	)
}

func (u *SettingsView) SbCard(gtx layout.Context, id, title string, action, body layout.Widget) layout.Dimensions {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Well, gtx.Dp(lookWellR))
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

func (u *SettingsView) confirmRow(gtx layout.Context, no *widget.Clickable, noID string, ok *widget.Clickable, okID, verb string, ready bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, no, noID, "Cancel", false)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ready {
				return u.Button(gtx, ok, okID, verb, false)
			}
			return u.DangerButton(gtx, ok, okID, verb)
		}),
	)
}

func (u *SettingsView) thisMacCard(gtx layout.Context, v *SandboxesView) layout.Dimensions {
	if v.again.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
	action := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Area("sandbox-checked", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.checkedAgo()).Layout)),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &v.again, "btn:sandbox-check-again", "Check Again", false)
			}),
		)
	}
	return u.SbCard(gtx, "sandboxes-card:mac", "This Mac", action, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.detectedRows()...)
	})
}

func (u *SettingsView) Measurable(sp core.Space) []core.SandboxType {
	var out []core.SandboxType
	for _, t := range []core.SandboxType{core.SandboxMac, core.SandboxDocker, core.SandboxVM} {
		if ok, _, _ := u.TypeState(t); ok {
			out = append(out, t)
		}
	}
	return out
}

func MeasuredTypes(ts []core.SandboxType) string {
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

func (u *SettingsView) isolationCard(gtx layout.Context, v *SandboxesView, sp core.Space) layout.Dimensions {
	if v.checks.Clicked(gtx) {
		v.showChecks = !v.showChecks
	}
	if v.verify.Clicked(gtx) && u.Sandbox() != nil && sp.Sandbox.On() {
		u.Sandbox().VerifySandbox(sp.ID)
	}
	var st probe.State
	if u.Sandbox() != nil {
		st = u.Sandbox().SandboxVerify(sp.ID)
	}
	action := func(gtx layout.Context) layout.Dimensions {
		if !sp.Sandbox.On() {
			return layout.Dimensions{}
		}
		label := "Verify"
		if !st.At.IsZero() {
			label = "Verify again"
		}
		return u.BusyButton(gtx, &v.verify, "btn:verify", label, false, st.Running)
	}
	return u.SbCard(gtx, "sandboxes-card:isolation", "Isolation of "+sp.Name, action, func(gtx layout.Context) layout.Dimensions {
		if !sp.Sandbox.On() {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				u.Para("verify-summary", theme.TextDim, sp.Name+" runs with no sandbox: its agents reach everything you do. Verify tests a space's own sandbox."))
		}
		return u.verifyResults(gtx, sp, st, &v.checks, v.showChecks)
	})
}

func (u *SettingsView) verifyResults(gtx layout.Context, sp core.Space, st probe.State, fold *widget.Clickable, all bool) layout.Dimensions {
	how := "bento starts a short-lived container of this space, with its mounts, network and firewall but no secrets, and tries to get out of it."
	if sp.Sandbox.Type == core.SandboxMac {
		how = "bento runs its own program under this space's profile, with no secrets, and tries to get out of it."
	}
	children := []layout.FlexChild{u.Para("verify-summary", theme.TextDim, u.isolationSummary(sp.ID)), kit.Vspace(6)}
	if st.Problem != "" {
		children = append(children, u.Para("", theme.Text, "✕ "+st.Problem), kit.Vspace(6))
	}
	hidden := 0
	for _, a := range st.Result.Attempts {
		if !all && fold != nil && (a.Blocked || a.Skipped != "") {
			hidden++
			continue
		}
		text, col, caution := "blocked · "+a.Why, uiview.SbGreen(), false
		switch {
		case a.Skipped != "":
			text, col = "not tried · "+a.Skipped, theme.TextDim
		case !a.Blocked && a.Chosen:
			text, col, caution = "allowed · your choice", theme.TextDim, true
		case !a.Blocked:
			text, col = "✕ got through · "+a.Why, theme.Text
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area("verify-check:"+a.Name, func(gtx layout.Context) layout.Dimensions {
				words := u.Label(theme.FontUI, theme.TextSizeSmall, col, text).Layout
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, probe.Labels[a.Name]).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if caution {
							return u.CautionBefore(gtx, "verify-check:"+a.Name, words)
						}
						return words(gtx)
					}),
				)
			})(gtx)
		}), kit.Vspace(3))
	}
	if fold != nil && (hidden > 0 || all) && len(st.Result.Attempts) > 0 {
		text := fmt.Sprintf("Show the %d checks that held", hidden)
		if all {
			text = "Only what got through"
		}
		children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.dimLink(gtx, fold, "btn:verify-checks", text)
		}))
	}
	if st.At.IsZero() && !st.Running {
		children = append(children, u.Para("", theme.TextDim, how))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) compareCard(gtx layout.Context, v *SandboxesView) layout.Dimensions {
	if v.all.Clicked(gtx) {
		v.showAll = !v.showAll
	}
	action := func(gtx layout.Context) layout.Dimensions {
		text := "All of it…"
		if v.showAll {
			text = "Fewer rows"
		}
		return u.dimLink(gtx, &v.all, "btn:compare-all", text)
	}
	return u.SbCard(gtx, "sandboxes-card:compare", "Compare", action, func(gtx layout.Context) layout.Dimensions {
		return u.compareRows(gtx, v.showAll)
	})
}

func (u *SettingsView) diskCard(gtx layout.Context, v *SandboxesView) layout.Dimensions {
	section := func(title string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 4}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, title).Layout)
		})
	}
	dim := func(text string) layout.FlexChild { return u.Para("", theme.TextDim, text) }
	rows := u.sandboxImageRows(gtx, &v.disk, section, dim)
	if len(rows) == 0 {
		rows = []layout.FlexChild{dim("Docker isn't used on this Mac.")}
	}
	return u.SbCard(gtx, "sandboxes-card:disk", "Disk and bento's image", nil, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

type sandboxedPane struct {
	space  core.Space
	branch string
	pane   core.Pane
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

func (u *SettingsView) sandboxedNow() []sandboxedPane {
	var out []sandboxedPane
	u.eachSandboxed(func(sp *core.Space, wt *core.Worktree, p *core.Pane) {
		out = append(out, sandboxedPane{space: *sp, branch: wt.Branch, pane: *p})
	})
	return out
}

func (u *SettingsView) sandboxedCount() int {
	n := 0
	u.eachSandboxed(func(*core.Space, *core.Worktree, *core.Pane) { n++ })
	return n
}

func (u *SettingsView) agentsCard(gtx layout.Context, v *SandboxesView, sp core.Space) layout.Dimensions {
	now := u.sandboxedNow()
	if len(v.agents) < len(now) {
		v.agents = make([]widget.Clickable, len(now))
	}
	for i, n := range now {
		if v.agents[i].Clicked(gtx) && n.pane.AgentID != "" {
			u.Sink().Push(core.FocusAgent{ID: n.pane.AgentID})
		}
	}
	if v.runs.Clicked(gtx) {
		v.showRuns = !v.showRuns
	}
	plan := "Start an agent in " + sp.Name + " to see the exact sandbox bento asks for."
	if u.Sandbox() != nil {
		if t := u.Sandbox().SandboxPlanText(sp.ID, u.State().ActiveWorktreeID); t != "" {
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
		return u.dimLink(gtx, &v.runs, "btn:sandboxes-runs", text)
	}
	return u.SbCard(gtx, "sandboxes-card:agents", "In sandboxes now", action, func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		if len(now) == 0 {
			children = append(children, u.Para("sandboxes-none", theme.TextDim, "Nothing runs in a sandbox now."))
		}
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
				return v.agents[i].Layout(gtx, kit.LabelledBox("sandboxed:"+string(n.pane.ID), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						col := func(w unit.Dp, text string, colour color.NRGBA, font font.Font) layout.FlexChild {
							return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
								return u.Label(font, theme.TextSizeSmall, colour, text).Layout(gtx)
							})
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							col(180, name, theme.Text, theme.FontUI),
							col(260, n.space.Name+" / "+n.branch, theme.TextDim, theme.FontMono),
							col(140, n.pane.Sandbox.Type.Name(), theme.TextDim, theme.FontUI),
							layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, since).Layout),
						)
					})
				}))
			}))
		}
		if v.showRuns {
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &v.copy, "btn:compare-copy", "Copy", false)
			}), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, plan)
				l.MaxLines = 0
				return u.Area("compare-runs", l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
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
