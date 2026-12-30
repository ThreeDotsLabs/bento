package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type infoSection int

const (
	infoRunsIn infoSection = iota
	infoMCP
	infoAllowed
	infoCommand
	infoStarted
	infoSections
)

var (
	infoSectionNames = [infoSections]string{"Runs in", "MCP", "Allowed", "Command", "Started"}
	infoSectionKeys  = [infoSections]string{"runs-in", "mcp", "allowed", "command", "started"}
)

type infoPanel struct {
	pane                      core.ID
	fresh                     bool
	seen, drawn               time.Time
	focused                   bool
	fold                      [infoSections]widget.Clickable
	change                    [infoSections]widget.Clickable
	calls                     widget.Clickable
	actions                   map[string]*widget.Clickable
	checked                   map[string]bool
	restart                   widget.Clickable
	shell, more, account      widget.Clickable
	moreMenu                  menus.Menu
	ports                     []widget.Clickable
	list                      widget.List
	read                      kit.ReadingList
	press                     byte
	keys                      []event.Filter
	copy                      widget.Clickable
	copied                    time.Time
	revoke                    map[string]*widget.Clickable
	fromSpace, fromEverywhere widget.Clickable
	allowed                   infoAllowedCounts
}

const infoFresh = 300 * time.Millisecond

func (u *UI) OpenAgentInfo(pane core.ID) {
	if _, _, p, ok := u.state.Pane(pane); !ok || p.Kind != core.PaneAgent {
		return
	}
	if u.popup.Kind == uiview.PopupInfo && u.popup.info != nil && u.popup.info.pane == pane {
		return
	}
	c := &infoPanel{pane: pane, fresh: true, actions: map[string]*widget.Clickable{}, checked: map[string]bool{}, revoke: map[string]*widget.Clickable{}}
	c.list.Axis = layout.Vertical
	c.moreMenu.Area.Activation = pointer.ButtonPrimary
	c.moreMenu.Area.AbsolutePosition = true
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupInfo}, info: c})
}

func (c *infoPanel) owns(m *menus.Menu) bool {
	return c != nil && m == &c.moreMenu
}

func (u *UI) InfoShownFor(pane core.ID) bool {
	return u.popup.Kind == uiview.PopupInfo && u.popup.info != nil && u.popup.info.pane == pane
}

func (u *UI) agentToInform(worktree bool) (pane, focus core.ID, ok bool) {
	tab, ok := u.state.ActiveTab()
	if !ok {
		return "", "", false
	}
	if ag, ok := u.state.AgentForPane(tab.Active().ID); ok {
		return ag.PaneID, "", true
	}
	if !worktree {
		return "", "", false
	}
	for _, p := range tab.Panes {
		if p.Kind == core.PaneAgent {
			return p.ID, "", true
		}
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return "", "", false
	}
	var best *core.Agent
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if ag.WorktreeID == wt.ID && (best == nil || ag.LastEventAt.After(best.LastEventAt)) {
			best = ag
		}
	}
	if best == nil {
		return "", "", false
	}
	return best.PaneID, best.ID, true
}

func (u *UI) agentInfoAction(worktree bool) {
	pane, focus, ok := u.agentToInform(worktree)
	if !ok {
		return
	}
	if focus != "" {
		u.sink.Push(core.FocusAgent{ID: focus})
	}
	u.OpenAgentInfo(pane)
}

func (u *UI) layoutInfo(gtx layout.Context, c *infoPanel, size image.Point, top int) {
	c.fresh, c.drawn = false, gtx.Now
	if u.clickedOutside(gtx, uiview.PopupIDs[uiview.PopupInfo]) {
		u.Escape()
		return
	}
	sp, wt, pane, ok := u.state.Pane(c.pane)
	if !ok {
		u.ClosePopup()
		return
	}
	if !c.focused {
		c.focused = gtx.Source.Focused(&u.popup.Tag)
		gtx.Execute(key.FocusCmd{Tag: &u.popup.Tag})
	}
	if u.infoKeys(gtx, c) {
		return
	}
	pad := gtx.Dp(theme.PadSmall + 4)
	width := min(gtx.Dp(560), size.X-2*pad)
	height := max((size.Y-top)*17/20, gtx.Dp(160))
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	macro := op.Record(gtx.Ops)
	u.TabScoped(g, uiview.PopupIDs[uiview.PopupInfo], func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, 8, u.Area(uiview.PopupIDs[uiview.PopupInfo], func(gtx layout.Context) layout.Dimensions {
			return kit.TakesKeysOnPress(gtx, &c.press, &u.popup.Tag, func(gtx layout.Context) layout.Dimensions {
				return u.infoBody(gtx, c, sp, wt, pane)
			})
		}))
	})
	panel := macro.Stop()

	deferred := op.Record(gtx.Ops)
	far := gtx.Dp(20000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.Area(uiview.PopupIDs[uiview.PopupInfo]+":scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	at := op.Offset(image.Pt(pad, top+gtx.Dp(theme.PadSmall))).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	at.Pop()
	kit.Defer(gtx, deferred.Stop())
}

func (u *UI) infoKeys(gtx layout.Context, c *infoPanel) bool {
	p := &u.popup
	if c.keys == nil {
		c.keys = append([]event.Filter{key.FocusFilter{Target: &p.Tag}, key.Filter{Focus: &p.Tag, Name: key.NameEscape}}, kit.ReadingFilters(&p.Tag, false)...)
	}
	for {
		ev, ok := gtx.Event(c.keys...)
		if !ok {
			return false
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			u.Escape()
			return true
		}
		c.read.Key(&c.list.List, e)
	}
}

func (u *UI) infoLeave(then func()) {
	u.ClosePopup()
	then()
}

func (u *UI) infoBody(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane) layout.Dimensions {
	ag, _ := u.state.AgentForPane(pane.ID)
	r := u.PaneRuns(pane)
	mcpView := u.infoMCPRows(sp, wt, pane, c)
	u.infoClicks(gtx, c, sp, wt, pane, mcpView)
	if u.popup.Kind != uiview.PopupInfo {
		return layout.Dimensions{}
	}
	var groups []layout.FlexChild
	group := func(name string, rows []layout.Widget) {
		if len(rows) == 0 {
			return
		}
		top := unit.Dp(16)
		if len(groups) > 0 {
			top = 18
		}
		groups = append(groups, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: top, Left: infoWall, Right: infoWall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Area("info-group:"+name, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, name).Layout)),
					kit.Vspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								children := make([]layout.FlexChild, len(rows))
								for i, w := range rows {
									children[i] = layout.Rigid(w)
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
							})
						})
					}),
				)
			})
		}))
	}
	var needs []layout.Widget
	if text, ok := u.infoWouldGet(sp, pane, ag); ok {
		needs = append(needs, func(gtx layout.Context) layout.Dimensions { return u.infoRestartLine(gtx, c, text) })
	}
	for _, row := range mcpView.needs {
		needs = append(needs, func(gtx layout.Context) layout.Dimensions { return u.infoMCPNeeds(gtx, c, row) })
	}
	group("Needs you", needs)
	var now []layout.Widget
	if running := u.infoRunningNow(gtx, ag); len(running) > 0 {
		now = append(now, func(gtx layout.Context) layout.Dimensions { return u.infoRunningBlock(gtx, running) })
	}
	if marks := u.infoMarksNow(ag); len(marks) > 0 {
		now = append(now, func(gtx layout.Context) layout.Dimensions { return u.infoMarksBlock(gtx, marks) })
	}
	group("Now", now)
	runs := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return u.infoFacts(gtx, wt, pane, ag) }}
	for s := infoSection(0); s < infoSections; s++ {
		if u.infoUnknown(s, pane, gtx.Now) {
			continue
		}
		open := u.infoFolds[s]
		runs = append(runs, func(gtx layout.Context) layout.Dimensions {
			return u.infoSectionRow(gtx, c, s, open, sp, pane, r, mcpView)
		})
		if open {
			runs = append(runs, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: infoIn, Right: infoIn, Top: 2, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.infoSectionBody(gtx, c, s, sp, wt, pane, r, mcpView)
				})
			})
		}
	}
	group("How it runs", runs)
	groups = append(groups, kit.Vspace(16))
	c.read.Laid(gtx, 1)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoHead(gtx, c, sp, wt, pane, ag) }),
		layout.Rigid(kit.Hline(theme.BorderLight)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return u.MaterialList(gtx, &c.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, groups...)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoFooter(gtx, c, sp, wt, pane) }),
	)
}

const (
	infoWall    unit.Dp = 16
	infoIn      unit.Dp = 14
	infoNameW   unit.Dp = 124
	infoRowPad  unit.Dp = 8
	infoChevron unit.Dp = 14
)

func (u *UI) infoUnknown(s infoSection, pane core.Pane, now time.Time) bool {
	switch s {
	case infoMCP:
		return pane.MCP == nil
	case infoCommand:
		return pane.Started == nil
	case infoStarted:
		return !pane.Starting.Active() && len(pane.LastStart.Steps) == 0 && pane.Sandbox.Started.IsZero()
	}
	return false
}

func (u *UI) infoFacts(gtx layout.Context, wt core.Worktree, pane core.Pane, ag core.Agent) layout.Dimensions {
	facts := uiview.AgentMetricsFacts(ag)
	facts = append(facts, uiview.Fact{Name: "When bento quits", Value: strings.ReplaceAll(u.state.WhenBentoQuits(pane, wt), "Bento", "bento"), ID: "info-when-quits"})
	children := make([]layout.FlexChild, 0, len(facts))
	for _, f := range facts {
		children = append(children, layout.Rigid(u.Area("info-fact:"+f.Name, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.Digits(theme.FontUI), theme.TextSize, theme.TextDim, f.Value)
			l.Alignment, l.LineHeightScale, l.MaxLines = text.End, theme.Leading, 3
			value := layout.Widget(l.Layout)
			if f.ID != "" {
				value = u.Area(f.ID, value)
			}
			return layout.Inset{Left: infoIn, Right: infoIn, Top: infoRowPad, Bottom: infoRowPad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.infoLine(gtx, f.Name, value, nil)
			})
		})))
	}
	return u.Area("info-metrics", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) infoLine(gtx layout.Context, name string, value layout.Widget, arrow *widget.Icon) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
			l.MaxLines, l.LineHeightScale = 1, theme.Leading
			return l.Layout(gtx)
		}),
		kit.Hspace(24),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return value(gtx)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if arrow == nil {
				return layout.Dimensions{Size: image.Pt(gtx.Dp(infoChevron), 0)}
			}
			return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, arrow, infoChevron, theme.TextFaint)
			})
		}),
	)
}

func (u *UI) infoClicks(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane, mv infoMCPView) {
	for s := infoSection(0); s < infoSections; s++ {
		if c.fold[s].Clicked(gtx) {
			if u.infoFolds == nil {
				u.infoFolds = map[infoSection]bool{}
			}
			u.infoFolds[s] = !u.infoFolds[s]
			u.WakeAt(gtx.Now)
		}
	}
	if c.change[infoRunsIn].Clicked(gtx) {
		u.infoLeave(func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox) })
		return
	}
	if c.change[infoMCP].Clicked(gtx) {
		u.infoLeave(func() { u.OpenSpaceMCP(sp) })
		return
	}
	if ag, ok := u.state.AgentForPane(pane.ID); ok {
		for _, g := range u.state.GrantsOf(ag.ID) {
			if b := c.revoke[shellGrantKey(g)]; b != nil && b.Clicked(gtx) {
				u.sink.Push(core.RevokeShellGrant{AgentID: g.AgentID, PaneID: g.PaneID, Seq: g.Seq})
			}
		}
	}
	for _, g := range u.state.StandingOf(pane.ID) {
		if b := c.revoke[settingsview.StandingKey(g)]; b != nil && b.Clicked(gtx) {
			u.sink.Push(core.RevokeGrant{Grant: g.Ref, At: time.Now()})
		}
	}
	if c.fromSpace.Clicked(gtx) {
		u.infoLeave(func() { u.OpenSpacePermissions(sp, settingsview.PermChosenAll) })
		return
	}
	if c.fromEverywhere.Clicked(gtx) {
		u.infoLeave(func() { u.OpenSettingsAt(uiview.PagePermissions) })
		return
	}
	if c.change[infoCommand].Clicked(gtx) {
		u.infoLeave(func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabAgent) })
		return
	}
	if c.calls.Clicked(gtx) {
		u.infoLeave(func() { u.OpenMCPCalls(wt.ID, pane.ID) })
		return
	}
	for _, x := range mv.rows {
		ctl := u.SignInControlsOf("info:" + x.use.URL)
		if x.status.SignIn != nil {
			u.SignInExtras(gtx, ctl, *x.status.SignIn)
		}
		b := c.actions[x.use.Name]
		if b == nil || !b.Clicked(gtx) {
			continue
		}
		name, url := x.use.Name, x.use.URL
		u.McpRowAct(x.status, ctl, url, gtx.Now, func() {
			u.infoLeave(func() {
				if slices.ContainsFunc(u.McpWaiting(pane), func(w core.MCPServerUse) bool { return w.Name == name }) {
					u.ReviewServer(pane.ID, name)
					return
				}
				u.OpenSpaceMCP(sp, name)
			})
		})
		return
	}
	if c.restart.Clicked(gtx) {
		u.infoLeave(func() { u.Restart([]core.ID{pane.ID}, core.PendingRestart{}) })
		return
	}
	if c.shell.Clicked(gtx) {
		u.infoLeave(func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, InSandbox: true}) })
		return
	}
	if c.copy.Clicked(gtx) {
		uiview.CopyText(gtx, core.CommandText(pane.Started))
		c.copied = gtx.Now
	}
	for i, r := range u.infoForwards(pane.ID) {
		if i < len(c.ports) && c.ports[i].Clicked(gtx) && !r.Dormant() {
			u.forwardSrc.OpenForward(pane.ID, r.Port)
		}
	}
}

func (u *UI) infoForwards(pane core.ID) []forward.Row {
	if u.forwardSrc == nil {
		return nil
	}
	var out []forward.Row
	for _, r := range u.forwardSrc.PaneForwards(pane).Rows {
		if r.IsForwarded() {
			out = append(out, r)
		}
	}
	return out
}

func (u *UI) infoHead(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane, ag core.Agent) layout.Dimensions {
	name := kit.CmpOr(ag.Name, "agent")
	title := func(gtx layout.Context) layout.Dimensions {
		text, id := name, "info-name"
		if whole := u.infoWholeTitle(ag); whole != "" {
			text, id = whole, "info-task"
		}
		l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, text)
		l.MaxLines, l.LineHeightScale = 2, 1.3
		return u.Area(id, l.Layout)(gtx)
	}
	status := u.state.AgentStatus(&ag)
	where := func(gtx layout.Context) layout.Dimensions {
		words := func(ink kit.Colour, s string) layout.FlexChild {
			return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, ink, s).Layout)
		}
		ink := theme.TextDim
		if status == core.Blocked {
			ink = theme.StatusColor(status)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			words(ink, infoStateWords(status)),
			words(theme.TextDim, ", "+name+" in "+sp.Name+" › "+wt.DisplayName()))
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.programTile(gtx, "", uiview.TabTile{Agent: u.tabAgentKind(pane)}, theme.Popup, u.DotWidget(status, false))
				}),
				kit.Hspace(12),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Area("info-title", title)),
						kit.Vspace(2),
						layout.Rigid(u.Area("info-where", where)),
					)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoAccountChip(gtx, c, ag) }),
			)
		}),
	}
	return layout.Inset{Left: infoWall, Right: 12, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func infoStateWords(s core.Status) string {
	if s == core.Blocked {
		return "Waits for you"
	}
	return uiview.UpperFirst(s.String())
}

func (u *UI) infoAccountChip(gtx layout.Context, c *infoPanel, ag core.Agent) layout.Dimensions {
	acc, ok := u.state.PaneAccount(ag.PaneID)
	name := acc.Name
	if words, onRemEnv := u.state.RemEnvPaneAccountWords(ag.PaneID); onRemEnv {
		name, ok = words, true
	}
	if !ok {
		return layout.Dimensions{}
	}
	if c.account.Clicked(gtx) {
		u.infoLeave(func() {
			u.sink.Push(core.FocusAgent{ID: ag.ID})
			u.OpenUsagePopup()
		})
	}
	return u.QuietControl(gtx, &c.account, "info-account", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, name).Layout),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Dropdown, 14, theme.TextDim)
			}),
		)
	})
}

func (u *UI) infoWouldGet(sp core.Space, pane core.Pane, ag core.Agent) (string, bool) {
	parts := u.RestartChanges(sp, pane, ag)
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

func (u *UI) RestartChanges(sp core.Space, pane core.Pane, ag core.Agent) []string {
	if pane.Started == nil || pane.AgentPick != "" || pane.SandboxPick != nil {
		return nil
	}
	want, ok := u.NewAgentCommand(sp.ID, core.AgentKindOfName(ag.Name), core.CommandInputs{})
	if !ok {
		return nil
	}
	added, removed := core.CommandChanges(pane.Started, want)
	var parts []string
	for _, l := range added {
		parts = append(parts, "+ "+l.Text)
	}
	for _, l := range removed {
		parts = append(parts, "− "+l.Text)
	}
	return parts
}

func (u *UI) infoRestartLine(gtx layout.Context, c *infoPanel, text string) layout.Dimensions {
	return u.Area("info-restart", func(gtx layout.Context) layout.Dimensions {
		return u.infoNeedsRow(gtx, "Its settings changed since it started", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
			l.MaxLines, l.LineHeightScale = 2, theme.Leading
			return u.Area("info-restart:words", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "A new agent would get").Layout),
					kit.Hspace(6),
					layout.Flexed(1, l.Layout),
				)
			})(gtx)
		}, func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &c.restart, "btn:info-restart", "Restart", false)
		})
	})(gtx)
}

func (u *UI) infoNeedsRow(gtx layout.Context, what string, why, act layout.Widget) layout.Dimensions {
	return layout.Inset{Left: infoIn, Right: infoIn, Top: 7, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, what)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					kit.Vspace(1),
					layout.Rigid(why),
				)
			}),
			kit.Hspace(16),
			layout.Rigid(act),
		)
	})
}

func (u *UI) amberMark(gtx layout.Context) layout.Dimensions {
	d := gtx.Dp(6)
	kit.FillEllipse(gtx, image.Rect(0, 0, d, d), uiview.SbAmber())
	return layout.Dimensions{Size: image.Pt(d, d), Baseline: 0}
}

type infoSeg struct {
	text         string
	amber, wider bool
}

func (u *UI) infoSectionRow(gtx layout.Context, c *infoPanel, s infoSection, open bool, sp core.Space, pane core.Pane, r uiview.PaneRun, mv infoMCPView) layout.Dimensions {
	var segs []infoSeg
	switch s {
	case infoRunsIn:
		segs = u.infoRunsInSummary(pane, r, gtx.Now)
	case infoMCP:
		segs = mv.summary
	case infoAllowed:
		segs = u.infoAllowedSummary(c, sp, pane)
	case infoCommand:
		segs = []infoSeg{{text: settingsview.CommandWords(pane)}}
	case infoStarted:
		segs = []infoSeg{{text: startedSummary(pane, gtx.Now)}}
	}
	id := "info-section:" + infoSectionKeys[s]
	state, arrow := "folded", u.icons.Collapsed
	if open {
		state, arrow = "open", u.icons.Expanded
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return u.Area(id+":summary", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.Digits(theme.FontUI), theme.TextSize, theme.TextDim, infoPlain(segs))
					l.Alignment, l.LineHeightScale, l.MaxLines = text.End, theme.Leading, 2
					return u.infoLine(gtx, infoSectionNames[s], l.Layout, arrow)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoMarked(gtx, segs) }),
			)
		})(gtx)
	}
	mgtx := gtx.Disabled()
	mgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(2*infoIn), 0)
	m := op.Record(gtx.Ops)
	dims := row(mgtx)
	m.Stop()
	height := unit.Dp(float32(dims.Size.Y)/gtx.Metric.PxPerDp) + 2*infoRowPad
	return u.ClickRow(gtx, &c.fold[s], id+":"+state, false, height, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: infoIn - 4, Right: infoIn - 4}.Layout(gtx, row)
	})
}

func (u *UI) infoActions(gtx layout.Context, c *infoPanel, s infoSection, pane core.Pane) layout.Dimensions {
	var row []layout.FlexChild
	if s == infoCommand && pane.Started != nil {
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := "Copy"
			if !c.copied.IsZero() && gtx.Now.Sub(c.copied) < 2*time.Second {
				label = "Copied"
				u.WakeAt(c.copied.Add(2 * time.Second))
			}
			return u.SmallButton(gtx, &c.copy, "btn:info-copy", label, false)
		}), kit.Hspace(theme.Pad))
	}
	if s == infoRunsIn || s == infoMCP || s == infoCommand {
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &c.change[s], "btn:info-change:"+infoSectionKeys[s], "Change in Space Settings…", false)
		}))
	}
	if len(row) == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

func infoPlain(segs []infoSeg) string {
	var plain []string
	for _, sg := range segs {
		if !sg.wider && !sg.amber {
			plain = append(plain, sg.text)
		}
	}
	return strings.Join(plain, ", ")
}

func (u *UI) infoMarked(gtx layout.Context, segs []infoSeg) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	var rows []layout.FlexChild
	for _, sg := range segs {
		if !sg.wider && !sg.amber {
			continue
		}
		rows = append(rows, kit.Vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if sg.wider {
						return layout.Inset{Right: 5, Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Caution(gtx, "info-wider", kit.CautionSizeSmall)
						})
					}
					return layout.Inset{Right: 6, Top: 6}.Layout(gtx, u.amberMark)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sg.text)
					l.MaxLines, l.LineHeightScale = 3, theme.Leading
					return l.Layout(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) infoSectionBody(gtx layout.Context, c *infoPanel, s infoSection, sp core.Space, wt core.Worktree, pane core.Pane, r uiview.PaneRun, mv infoMCPView) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch s {
			case infoRunsIn:
				return u.infoRunsInBody(gtx, c, pane, r)
			case infoMCP:
				return u.infoMCPBody(gtx, c, pane, mv)
			case infoAllowed:
				return u.infoAllowedBody(gtx, c, sp, pane)
			case infoCommand:
				if pane.Started == nil {
					return u.NoteColour(settingsview.CommandSummary(pane), theme.TextDim)(gtx)
				}
				return u.infoCommandLines(gtx, sp, pane)
			}
			return u.infoStartedBody(gtx, pane)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoActions(gtx, c, s, pane) }),
	)
}

type infoRow struct {
	name, value string
	amber       bool
}

func infoSandboxed(pane core.Pane, r uiview.PaneRun) bool {
	return r.Sb.On() && !pane.Sandbox.Unsandboxed
}

func (u *UI) infoRunsInSummary(pane core.Pane, r uiview.PaneRun, now time.Time) []infoSeg {
	if h, ok := u.paneRemEnv(pane); ok {
		return []infoSeg{{text: "Docker on " + h.Name}, {text: "in the account " + h.Account()}}
	}
	if !infoSandboxed(pane, r) {
		what := "No sandbox"
		if pane.Sandbox.Unsandboxed {
			what = "No sandbox this once"
		}
		return []infoSeg{{text: what}, {text: "Runs as you on your Mac", wider: true}}
	}
	sb := uiview.InfoStartedIn(pane, r)
	name := sb.Type.Name()
	if r.Picked {
		name += " · this tab only"
	}
	segs := []infoSeg{{text: name}}
	if l := infoLooser(sb); len(l) > 0 {
		names := make([]string, 0, len(l))
		for _, x := range l {
			names = append(names, x.Short)
		}
		segs = append(segs, infoSeg{text: kit.Plural(len(l), "setting", "settings") + " wider: " + strings.Join(names, ", "), wider: true})
	} else if sb.Preset != "" {
		segs = append(segs, infoSeg{text: uiview.PresetWord(sb.Preset)})
	}
	if !pane.Sandbox.Started.IsZero() {
		segs = append(segs, infoSeg{text: "up " + upText(now.Sub(pane.Sandbox.Started))})
	}
	var lacks []restart.Lack
	for _, l := range restart.Restartable(u.PaneLacks(pane)) {
		if strings.HasPrefix(l.Key, "sandbox:") {
			lacks = append(lacks, l)
		}
	}
	if len(lacks) > 0 {
		segs = append(segs, infoSeg{text: "a restart gives it " + u.lackWords(lacks), amber: true})
	}
	return segs
}

func infoLooser(sb core.Sandbox) []sandbox.Loosening {
	return sandbox.Loosenings(sb, "")
}

func upText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(max(d, 0).Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
}

func (u *UI) infoRunsInRows(pane core.Pane, r uiview.PaneRun) []infoRow {
	if h, ok := u.paneRemEnv(pane); ok {
		rows := []infoRow{
			{name: "Where", value: "a container in Docker on " + h.Name + ", in the account " + h.Account()},
			{name: "Files", value: "its worktree there, git as the space's Git row says"},
			{name: "Network", value: "as the space's Network row says for " + h.Name},
			{name: "Credentials", value: "none of this Mac's: no token, key or secret of it reaches the container"},
		}
		if in := pane.StartedIn; in != nil && in.NoAsking {
			rows = append(rows, infoRow{name: sandbox.OptEdits.Name(), value: "Allow: this agent doesn't ask before them", amber: true})
		}
		return rows
	}
	if !infoSandboxed(pane, r) {
		perm := "claude asks before each tool, as in your terminal"
		if pane.Sandbox.SkipsPermissions {
			perm = "skipped: it asks for nothing"
		}
		return []infoRow{
			{name: "Files", value: "every file you can reach", amber: true},
			{name: "Network", value: "your Mac's network, localhost included", amber: true},
			{name: "Credentials", value: "yours: the Keychain, ~/.ssh, cloud sign-ins", amber: true},
			{name: "Permissions", value: perm, amber: pane.Sandbox.SkipsPermissions},
			u.infoGitHubRow(pane),
		}
	}
	sb := uiview.InfoStartedIn(pane, r)
	ps := pane.Sandbox
	looser := map[sandbox.Option]string{}
	for _, l := range infoLooser(sb) {
		if _, ok := looser[l.Opt]; !ok {
			looser[l.Opt] = l.Line
		}
	}
	row := func(o sandbox.Option, value string) infoRow {
		_, amber := looser[o]
		return infoRow{name: o.Name(), value: uiview.UpperFirst(value), amber: amber}
	}
	network := sandbox.PartValue(sb, sandbox.OptNetwork)
	if l, ok := looser[sandbox.OptNetwork]; ok {
		_, why, _ := strings.Cut(l, ": ")
		network = sandbox.NetworkName(sb.Net()) + ": " + why
	}
	docker := sandbox.PartValue(sb, sandbox.OptDocker)
	if l, ok := looser[sandbox.OptDocker]; ok {
		_, why, _ := strings.Cut(l, ": ")
		docker += ": " + why
	}
	rows := []infoRow{row(sandbox.OptNetwork, network), row(sandbox.OptDocker, docker)}
	if sb.Type.Containers() {
		image := sandbox.PartValue(sb, sandbox.OptImage)
		if ps.ClaudeVersion != "" {
			image += " · " + infoAgentKind(pane).Display() + " " + ps.ClaudeVersion
		}
		rows = append(rows, row(sandbox.OptImage, image))
	}
	rows = append(rows, row(sandbox.OptGit, sandbox.PartValue(sb, sandbox.OptGit)), row(sandbox.OptWorktrees, sandbox.PartValue(sb, sandbox.OptWorktrees)))
	if sb.Type.Containers() {
		kind := infoAgentKind(pane)
		rows = append(rows, row(sandbox.OptHome, kind.BoxHomeWords(sb.Home)), row(sandbox.OptSkills, skillsInfoWords(kind, sb.Skills)))
	}
	rows = append(rows, row(sandbox.OptSecrets, secretsWords(sb, ps.Missing)))
	for _, o := range []sandbox.Option{sandbox.OptEdits, sandbox.OptCaches, sandbox.OptSetup, sandbox.OptSudo, sandbox.OptTools, sandbox.OptGPU, sandbox.OptExtras} {
		if _, ok := looser[o]; ok {
			rows = append(rows, row(o, sandbox.PartValue(sb, o)))
		}
	}
	if ps.MemoryMB > 0 {
		rows = append(rows, infoRow{name: "Memory", value: "Up to " + settingsview.MemoryText(ps.MemoryMB)})
	}
	if len(ps.VMWithout) > 0 {
		rows = append(rows, infoRow{name: "Not in the VM yet", value: strings.Join(ps.VMWithout, ", ") + ": other agents ran in the VM when this one started; they come at the VM's next start"})
	}
	return append(rows, u.infoGitHubRow(pane))
}

func infoAgentKind(pane core.Pane) core.AgentKind {
	return cmp.Or(pane.AgentRan, core.AgentKindOfName(pane.Name))
}

func skillsInfoWords(kind core.AgentKind, m core.SkillsMode) string {
	f, _ := core.FactsOf(kind)
	switch m {
	case core.SkillsOff:
		return "off"
	case core.SkillsWrite:
		return f.BoxSkills + ", read and write"
	}
	return f.BoxSkills + ", read-only"
}

func secretsWords(sb core.Sandbox, missing []string) string {
	n := len(sb.Secrets)
	if n == 0 {
		return "none"
	}
	if len(missing) == 0 {
		return kit.Plural(n, "secret", "secrets")
	}
	return fmt.Sprintf("%d of %d secrets · %s didn't resolve", n-len(missing), n, strings.Join(missing, ", "))
}

func (u *UI) infoGitHubRow(pane core.Pane) infoRow {
	row := infoRow{name: "GitHub"}
	got := slices.ContainsFunc(pane.MCP, func(x core.MCPServerUse) bool {
		return mcp.Source(x.Source) == mcp.FromBento && x.Name == mcp.GitHubName && mcp.Route(x.Route) == mcp.ThroughBento
	})
	switch {
	case pane.ManagedMCP:
		row.value = "No reads through bento: your organisation manages MCP on this Mac"
	case got:
		row.value = "read through bento's github server"
		if u.pulls != nil {
			if auth := u.pulls.GitHubAuth(); auth.LoggedIn && auth.Login != "" {
				row.value += " as " + auth.Login
			}
		}
		row.value += "; writes wait on a card"
		row.value = uiview.UpperFirst(row.value)
	case pane.MCP == nil:
		row.value = "Not recorded at its start"
	default:
		row.value = "No reads through bento: it started without a GitHub sign-in"
	}
	return row
}

func (u *UI) infoRunsInBody(gtx layout.Context, c *infoPanel, pane core.Pane, r uiview.PaneRun) layout.Dimensions {
	rows := u.infoRunsInRows(pane, r)
	children := make([]layout.FlexChild, 0, len(rows)+4)
	anyAmber := false
	for _, row := range rows {
		anyAmber = anyAmber || row.amber
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoValueRow(gtx, "info-runs:"+row.name, row.name, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.NoteColour(row.value, theme.Text)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !row.amber {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Caution(gtx, "info-runs:"+row.name, kit.CautionSizeSmall)
						})
					}),
				)
			})
		}))
	}
	ports := u.infoForwards(pane.ID)
	if len(c.ports) < len(ports) {
		c.ports = make([]widget.Clickable, len(ports))
	}
	for i, r := range ports {
		label := fmt.Sprintf("%d → %s", r.Port, forwardAddressWords(r))
		id := fmt.Sprintf("port:%d", r.Port)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoValueRow(gtx, "info-runs:port", "Forwarded", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !forwardReachesOthers(r) {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.openMark(gtx, id, theme.TextDim) })
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if r.Dormant() {
							return u.Area(id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, label).Layout)(gtx)
						}
						return u.Link(gtx, &c.ports[i], id, label)
					}),
				)
			})
		}))
	}
	if anyAmber {
		children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			words := "looser than Balanced"
			if !infoSandboxed(pane, r) {
				words = "not held by a sandbox"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Caution(gtx, "info-runs", kit.CautionSizeSmall) }), kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoValueRow(gtx layout.Context, id, name string, value layout.Widget) layout.Dimensions {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Dp(infoNameW), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name)
					l.MaxLines, l.LineHeightScale = 2, theme.Leading
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, value),
			)
		})
	})(gtx)
}

type infoMCPRow struct {
	use    core.MCPServerUse
	status uiview.McpStatus
}

type infoMCPView struct {
	rows, needs, rest []infoMCPRow
	summary           []infoSeg
}

func (u *UI) infoMCPRows(sp core.Space, wt core.Worktree, pane core.Pane, c *infoPanel) infoMCPView {
	var v infoMCPView
	for _, x := range pane.MCP {
		if mcp.Source(x.Source) == mcp.FromBento {
			continue
		}
		if mcp.Route(x.Route) == mcp.ThroughBento && u.McpSrc != nil && !c.checked[x.URL] {
			c.checked[x.URL] = true
			u.McpSrc.CheckMCPServer(x.URL)
		}
		row := infoMCPRow{use: x, status: u.McpRowStatus(sp, x)}
		v.rows = append(v.rows, row)
		if row.status.Group == settingsview.McpGroupNeedsYou {
			v.needs = append(v.needs, row)
		} else {
			v.rest = append(v.rest, row)
		}
		if c.actions[x.Name] == nil {
			c.actions[x.Name] = &widget.Clickable{}
		}
	}
	v.summary = infoMCPSummary(pane, v)
	return v
}

func infoMCPSummary(pane core.Pane, v infoMCPView) []infoSeg {
	if pane.MCP == nil {
		return []infoSeg{{text: "not recorded at its start"}}
	}
	if len(v.rows) == 0 {
		return []infoSeg{{text: "no servers but bento's"}}
	}
	all := func(why string) bool {
		return !slices.ContainsFunc(v.rows, func(r infoMCPRow) bool { return r.use.Why != why })
	}
	if all(mcp.WhyNoSandbox) {
		return []infoSeg{{text: kit.Plural(len(v.rows), "server", "servers") + " as " + infoAgentKind(pane).Display() + " has them"}, {text: "no sandbox"}}
	}
	var n [settingsview.McpGroups]int
	for _, r := range v.rows {
		n[r.status.Group]++
	}
	var segs []infoSeg
	if n[settingsview.McpGroupOn] > 0 {
		segs = append(segs, infoSeg{text: kit.Plural(n[settingsview.McpGroupOn], "server", "servers") + " ready"})
	}
	if n[settingsview.McpGroupOff] > 0 {
		segs = append(segs, infoSeg{text: uiview.Itoa(n[settingsview.McpGroupOff]) + " off"})
	}
	if n[settingsview.McpGroupNotHeld] > 0 {
		segs = append(segs, infoSeg{text: uiview.Itoa(n[settingsview.McpGroupNotHeld]) + " not held by bento"})
	}
	if n := n[settingsview.McpGroupNeedsYou]; n > 0 && len(segs) == 0 {
		segs = append(segs, infoSeg{text: uiview.Itoa(n) + " need you"})
	}
	return segs
}

func (u *UI) infoMCPBody(gtx layout.Context, c *infoPanel, pane core.Pane, v infoMCPView) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(v.rest)+2)
	for _, row := range v.rest {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoMCPServer(gtx, c, row)
		}))
	}
	if u.McpSrc != nil {
		children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			_, wt, _, _ := u.state.Pane(pane.ID)
			mine := 0
			for _, e := range u.CallsOf(wt.ID, gtx.Now).Entries {
				if e.Agent == string(pane.ID) {
					mine++
				}
			}
			gtx.Constraints.Min.X = 0
			return u.Link(gtx, &c.calls, "btn:mcp-calls:"+string(pane.ID), fmt.Sprintf("Calls · %d", mine))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoMCPNeeds(gtx layout.Context, c *infoPanel, row infoMCPRow) layout.Dimensions {
	x, s := row.use, row.status
	id := "info-mcp:" + x.Name
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return u.infoNeedsRow(gtx, x.Name, func(gtx layout.Context) layout.Dimensions { return u.infoMCPStatus(gtx, id, x, s, theme.TextDim) },
			func(gtx layout.Context) layout.Dimensions { return u.infoMCPAction(gtx, c, x, s) })
	})(gtx)
}

func (u *UI) infoMCPStatus(gtx layout.Context, id string, x core.MCPServerUse, s uiview.McpStatus, ink kit.Colour) layout.Dimensions {
	if run := s.SignIn; run != nil && run.Over() {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SignInState(gtx, id+":status", *run) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SignInLinks(gtx, u.SignInControlsOf("info:"+x.URL), "info-mcp-", x.Name, *run, false)
			}),
		)
	}
	if s.Ink != uiview.SbAmber() && s.Ink != theme.Text {
		ink = s.Ink
	}
	lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s.Words)
		l.MaxLines = 2
		return u.Area(id+":status", l.Layout)(gtx)
	})}
	if s.Detail != "" {
		lines = append(lines, layout.Rigid(u.NoteColour(s.Detail, theme.TextDim)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) infoMCPAction(gtx layout.Context, c *infoPanel, x core.MCPServerUse, s uiview.McpStatus) layout.Dimensions {
	switch {
	case s.Action == "":
		return layout.Dimensions{}
	case s.SignIn != nil:
		return u.SignInMain(gtx, c.actions[x.Name], u.SignInControlsOf("info:"+x.URL), "btn:info-mcp-action:"+x.Name, *s.SignIn, uiview.SignInSmall)
	case s.Checking:
		return u.SmallBusyButton(gtx, c.actions[x.Name], "btn:info-mcp-action:"+x.Name, s.Action)
	}
	return u.SmallButton(gtx, c.actions[x.Name], "btn:info-mcp-action:"+x.Name, s.Action, false)
}

func (u *UI) infoMCPServer(gtx layout.Context, c *infoPanel, row infoMCPRow) layout.Dimensions {
	x, s := row.use, row.status
	id := "info-mcp:" + x.Name
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Dp(infoNameW), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, x.Name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.infoMCPStatus(gtx, id, x, s, theme.Text) }),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoMCPAction(gtx, c, x, s) }),
			)
		})
	})(gtx)
}

func (u *UI) infoCommandLines(gtx layout.Context, sp core.Space, pane core.Pane) layout.Dimensions {
	key := "info:" + string(pane.ID)
	v := u.CommandViewOf(key)
	for setting, c := range v.Links {
		if c.Clicked(gtx) {
			u.infoLeave(func() { u.OpenCommandSetting(sp, setting) })
			return layout.Dimensions{}
		}
	}
	lines := pane.Started
	children := make([]layout.FlexChild, 0, len(lines)+1)
	envHead := false
	for i, l := range lines {
		if l.Env && !envHead {
			envHead = true
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 2}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, windowview.EnvHeading).Layout)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CommandRow(gtx, key, sp, v, l, windowview.LinksAt(lines, l, i))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func startedSteps(pane core.Pane) []core.StartStep {
	if pane.Starting.Active() {
		return settingsview.StartSteps(pane)
	}
	p := pane
	p.Starting = pane.LastStart
	return settingsview.StartSteps(p)
}

func startedSummary(pane core.Pane, now time.Time) string {
	if pane.Starting.Active() {
		return "starting · " + settingsview.ClockText(now.Sub(pane.Starting.Began))
	}
	ls := pane.LastStart
	if len(ls.Steps) == 0 {
		if !pane.Sandbox.Started.IsZero() {
			return pane.Sandbox.Started.Format("15:04")
		}
		return "not recorded: it started before this run of bento"
	}
	began := ls.Began
	if b := pane.Sandbox.Began; !b.IsZero() && b.Before(began) {
		began = b
	}
	end := ls.Began.Add(ls.Took())
	return began.Format("15:04") + " · took " + settingsview.ClockText(end.Sub(began))
}

func (u *UI) infoStartedBody(gtx layout.Context, pane core.Pane) layout.Dimensions {
	steps := startedSteps(pane)
	if len(steps) == 0 {
		return u.NoteColour("bento has no record of this start.", theme.TextDim)(gtx)
	}
	name := u.StartAgentName(pane)
	children := make([]layout.FlexChild, 0, len(steps))
	for _, s := range steps {
		children = append(children, layout.Rigid(u.InfoStepRow(s, name)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoFooter(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane) layout.Dimensions {
	sandboxed := infoSandboxed(pane, u.PaneRuns(pane))
	_, onRemEnv := u.paneRemEnv(pane)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Hline(theme.BorderLight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return c.moreMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &c.more, "btn:info-more", u.icons.More, c.moreMenu.Area.Active(), 28)
						}, func() []menus.MenuItem { return u.infoMoreItems(gtx, sp, wt, pane, sandboxed) })
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sandboxed && !onRemEnv {
							return layout.Dimensions{}
						}
						return u.Button(gtx, &c.shell, "newtab:sandbox-shell", "Shell in This Sandbox", false)
					}),
				)
			})
		}),
	)
}

func (u *UI) infoMoreItems(gtx layout.Context, sp core.Space, wt core.Worktree, pane core.Pane, sandboxed bool) []menus.MenuItem {
	notStarted := ""
	if pane.Started == nil {
		notStarted = "not started yet"
	}
	items := []menus.MenuItem{
		{Id: "info-space-settings", Label: "Space Settings…", Hint: u.Hint(keymap.SpaceSettings), Of: keymap.SpaceSettings, Action: func() { u.infoLeave(func() { u.OpenSpaceSettings(sp) }) }},
		menus.MenuItem{Id: "info-copy-command", Label: "Copy Command", Action: func() { uiview.CopyText(gtx, core.CommandText(pane.Started)) }}.Unless(notStarted),
	}
	if sandboxed {
		items = append(items, menus.Separator(),
			menus.MenuItem{Id: "info-sandbox-commands", Label: "Sandbox Commands…", Action: func() { u.infoLeave(func() { u.OpenSandboxPlan(sp.ID, wt.ID) }) }},
			menus.MenuItem{Id: "info-sandboxes-page", Label: "Sandboxes Page", Action: func() { u.infoLeave(func() { u.OpenSandboxes(sp.ID) }) }},
		)
	}
	if pane.Kind == core.PaneAgent {
		items = append(items, menus.Separator())
		for _, it := range u.MoveItems(pane.ID) {
			if act := it.Action; act != nil {
				it.Action = func() { u.infoLeave(act) }
			}
			it.Id = "info-" + it.Id
			items = append(items, it)
		}
	}
	return items
}

func (u *UI) paneRemEnv(pane core.Pane) (core.RemEnv, bool) {
	_, wt, _, ok := u.state.Pane(pane.ID)
	if !ok || wt.RemEnv == "" {
		return core.RemEnv{}, false
	}
	return u.state.RemEnv(wt.RemEnv)
}
