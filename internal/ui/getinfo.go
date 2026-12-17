package ui

import (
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
	showAll                   widget.Clickable
	showingAll                bool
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

func (u *UI) agentInfoAction(worktree bool) {
	tab, ok := u.state.ActiveTab()
	if !ok {
		return
	}
	if ag, ok := u.state.AgentForPane(tab.Active().ID); ok {
		u.OpenAgentInfo(ag.PaneID)
		return
	}
	if !worktree {
		return
	}
	for _, p := range tab.Panes {
		if p.Kind == core.PaneAgent {
			u.OpenAgentInfo(p.ID)
			return
		}
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return
	}
	var best *core.Agent
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if ag.WorktreeID == wt.ID && (best == nil || ag.LastEventAt.After(best.LastEventAt)) {
			best = ag
		}
	}
	if best == nil {
		return
	}
	u.sink.Push(core.FocusAgent{ID: best.ID})
	u.OpenAgentInfo(best.PaneID)
}

func (u *UI) infoOpen(s infoSection, needs bool) bool {
	if open, ok := u.infoFolds[s]; ok {
		return open
	}
	return needs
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
	height := max((size.Y-top)*7/10, gtx.Dp(160))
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
	needs := [infoSections]bool{infoMCP: len(mcpView.needs) > 0}
	hline := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 7}.Layout(gtx, kit.Hline(theme.BorderLight))
	}
	bodyLeft := unit.Dp(34)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoHead(gtx, c, sp, wt, pane, ag) }),
		layout.Rigid(hline),
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, u.Area("info-metrics", u.NoteColour(uiview.AgentMetricsWords(ag), theme.TextDim)))
	}))
	if running := u.infoRunningNow(gtx, ag); len(running) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoRunningBlock(gtx, running)
		}))
	}
	if marks := u.infoMarksNow(ag); len(marks) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoMarksBlock(gtx, marks)
		}))
	}
	for s := infoSection(0); s < infoSections; s++ {
		open := u.infoOpen(s, needs[s])
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoSectionRow(gtx, c, s, open, sp, pane, r, mcpView)
		}))
		if open {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: bodyLeft, Right: 14, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.infoSectionBody(gtx, c, s, sp, wt, pane, r, mcpView)
				})
			}))
		}
		children = append(children, layout.Rigid(hline))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoFooter(gtx, c, sp, wt, pane) }))
	c.read.Laid(gtx, 1)
	return u.MaterialList(gtx, &c.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) infoClicks(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane, mv infoMCPView) {
	for s := infoSection(0); s < infoSections; s++ {
		if c.fold[s].Clicked(gtx) {
			if u.infoFolds == nil {
				u.infoFolds = map[infoSection]bool{}
			}
			u.infoFolds[s] = !u.infoOpen(s, s == infoMCP && len(mv.needs) > 0)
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
	if c.showAll.Clicked(gtx) {
		c.showingAll = !c.showingAll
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
	title := name + " · " + wt.DisplayName() + " Info"
	where := sp.Name + " › " + wt.DisplayName() + " · " + u.state.AgentStatus(&ag).String()
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title)
					l.MaxLines = 1
					return u.Area("info-title", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoAccountChip(gtx, c, ag) }),
			)
		}),
		kit.Vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where)
			l.MaxLines = 1
			return u.Area("info-where", l.Layout)(gtx)
		}),
	}
	quits := u.state.WhenBentoQuits(pane, wt)
	children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "When Bento quits").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Spacer{Width: 8}.Layout(gtx) }),
			layout.Flexed(1, u.Area("info-when-quits", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, quits).Layout)),
		)
	}))
	if whole := u.infoWholeTitle(ag); whole != "" {
		children = append(children, kit.Vspace(4), layout.Rigid(u.Area("info-task", u.NoteColour(whole, theme.Text))))
	}
	if text, ok := u.infoWouldGet(sp, pane, ag); ok {
		children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoRestartLine(gtx, c, text)
		}))
	}
	return layout.Inset{Left: 16, Right: 12, Top: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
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
	return "A new agent would get " + strings.Join(parts, ", "), true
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
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.amberMark),
			kit.Hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
				l.MaxLines = 2
				return u.Area("info-restart:words", l.Layout)(gtx)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &c.restart, "btn:info-restart", "Restart")
			}),
		)
	})(gtx)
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
		segs = []infoSeg{{text: settingsview.CommandSummary(pane)}}
	case infoStarted:
		segs = []infoSeg{{text: startedSummary(pane, gtx.Now)}}
	}
	id := "info-section:" + infoSectionKeys[s]
	state := "folded"
	if open {
		state = "open"
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return u.ClickRow(gtx, &c.fold[s], id+":"+state, false, 34, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				arrow := u.icons.Collapsed
				if open {
					arrow = u.icons.Expanded
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, arrow, 14, theme.TextDim)
					}),
					kit.Hspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = min(gtx.Dp(86), gtx.Constraints.Max.X)
						return u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, infoSectionNames[s]).Layout(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.Area(id+":summary", func(gtx layout.Context) layout.Dimensions { return u.infoSegs(gtx, segs) })(gtx)
					}),
				)
			})
		})
	}
	var side layout.Widget
	switch {
	case s == infoCommand && pane.Started != nil:
		side = func(gtx layout.Context) layout.Dimensions {
			label := "Copy"
			if !c.copied.IsZero() && gtx.Now.Sub(c.copied) < 2*time.Second {
				label = "Copied"
				u.WakeAt(c.copied.Add(2 * time.Second))
			}
			return u.Link(gtx, &c.copy, "btn:info-copy", label)
		}
	case open && s == infoRunsIn, open && s == infoMCP, open && s == infoCommand:
		side = func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &c.change[s], "btn:info-change:"+infoSectionKeys[s], "Change in Space Settings…")
		}
	}
	if s == infoCommand && open && pane.Started != nil {
		copySide := side
		side = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(copySide),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &c.change[s], "btn:info-change:"+infoSectionKeys[s], "Change in Space Settings…")
				}),
			)
		}
	}
	if side == nil {
		return row(gtx)
	}
	g := gtx
	g.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	sd := side(g)
	call := m.Stop()
	reserve := sd.Size.X + gtx.Dp(14) + gtx.Dp(theme.Pad)
	dims := layout.Inset{Right: pxDp(gtx, reserve)}.Layout(gtx, row)
	at := op.Offset(image.Pt(dims.Size.X-sd.Size.X-gtx.Dp(14), (dims.Size.Y-sd.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	return dims
}

func (u *UI) infoSegs(gtx layout.Context, segs []infoSeg) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 3*len(segs))
	for i, sg := range segs {
		if i > 0 {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout))
		}
		switch {
		case sg.wider:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Caution(gtx, "info-wider", kit.CautionSizeSmall)
				})
			}))
		case sg.amber:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 4, Bottom: 1}.Layout(gtx, u.amberMark)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sg.text)
			l.MaxLines = 1
			return l.Layout(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) infoSectionBody(gtx layout.Context, c *infoPanel, s infoSection, sp core.Space, wt core.Worktree, pane core.Pane, r uiview.PaneRun, mv infoMCPView) layout.Dimensions {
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
		return []infoSeg{{text: what}, {text: "runs as you on your Mac", amber: true}}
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
		segs = append(segs, infoSeg{text: "lacks " + u.lackWords(lacks) + ": a restart gives it", amber: true})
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
		return []infoRow{
			{name: "Where", value: "a container in Docker on " + h.Name + ", in the account " + h.Account()},
			{name: "Files", value: "its worktree there, git as the space's Git row says"},
			{name: "Network", value: "as the space's Network row says for " + h.Name},
			{name: "Credentials", value: "none of this Mac's: no token, key or secret of it reaches the container"},
		}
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
		network = sandbox.NetworkName(sb.Network) + ": " + why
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
			image += " · Claude Code " + ps.ClaudeVersion
		}
		rows = append(rows, row(sandbox.OptImage, image))
	}
	rows = append(rows, row(sandbox.OptGit, sandbox.PartValue(sb, sandbox.OptGit)), row(sandbox.OptWorktrees, sandbox.PartValue(sb, sandbox.OptWorktrees)))
	if sb.Type.Containers() {
		rows = append(rows, row(sandbox.OptHome, homeWords(sb.Home)), row(sandbox.OptSkills, skillsInfoWords(sb.Skills)))
	}
	rows = append(rows, row(sandbox.OptSecrets, secretsWords(sb, ps.Missing)))
	for _, o := range []sandbox.Option{sandbox.OptCaches, sandbox.OptSetup, sandbox.OptSudo, sandbox.OptTools, sandbox.OptGPU, sandbox.OptExtras} {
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

func homeWords(h core.HomeMode) string {
	switch h {
	case core.HomeShared:
		return "a copy of ~/.claude, made once"
	case core.HomeNone:
		return "nothing of ~/.claude"
	}
	return "~/.claude's CLAUDE.md and plugins, read-only"
}

func skillsInfoWords(m core.SkillsMode) string {
	switch m {
	case core.SkillsOff:
		return "off"
	case core.SkillsWrite:
		return "~/.claude/skills (Codex: ~/.agents/skills), read and write"
	}
	return "~/.claude/skills (Codex: ~/.agents/skills), read-only"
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
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, row.value)
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !row.amber {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, u.amberMark)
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
						return u.Caution(gtx, id, kit.CautionSizeSmall)
					}),
					kit.Hspace(6),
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
				layout.Rigid(u.amberMark), kit.Hspace(6),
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
					w := min(gtx.Dp(120), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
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
		return []infoSeg{{text: kit.Plural(len(v.rows), "server", "servers") + " as Claude Code has them"}, {text: "no sandbox"}}
	}
	var n [settingsview.McpGroups]int
	for _, r := range v.rows {
		n[r.status.Group]++
	}
	var segs []infoSeg
	if n[settingsview.McpGroupOn] > 0 {
		segs = append(segs, infoSeg{text: kit.Plural(n[settingsview.McpGroupOn], "server", "servers") + " ready"})
	}
	if n[settingsview.McpGroupNeedsYou] > 0 {
		segs = append(segs, infoSeg{text: uiview.Itoa(n[settingsview.McpGroupNeedsYou]) + " need you", amber: true})
	}
	if n[settingsview.McpGroupOff] > 0 {
		segs = append(segs, infoSeg{text: uiview.Itoa(n[settingsview.McpGroupOff]) + " off"})
	}
	if n[settingsview.McpGroupNotHeld] > 0 {
		segs = append(segs, infoSeg{text: uiview.Itoa(n[settingsview.McpGroupNotHeld]) + " not held by bento"})
	}
	return segs
}

func (u *UI) infoMCPBody(gtx layout.Context, c *infoPanel, pane core.Pane, v infoMCPView) layout.Dimensions {
	rows := v.needs
	all := c.showingAll || len(v.needs) == 0
	if all {
		rows = v.rows
	}
	children := make([]layout.FlexChild, 0, len(rows)+3)
	for _, row := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoMCPServer(gtx, c, row)
		}))
	}
	foot := []layout.FlexChild{}
	if len(v.needs) > 0 && len(v.rest) > 0 {
		words := "Show Fewer"
		if !all {
			words = "Show All"
			sum := infoMCPSummary(pane, infoMCPView{rows: v.rest})
			parts := make([]string, 0, len(sum))
			for _, s := range sum {
				parts = append(parts, s.text)
			}
			foot = append(foot, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(parts, " · ")).Layout), kit.Hspace(theme.Pad))
		}
		foot = append(foot, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &c.showAll, "btn:info-mcp-all", words)
		}))
	}
	if u.McpSrc != nil {
		if len(foot) > 0 {
			foot = append(foot, kit.Hspace(theme.Pad))
		}
		foot = append(foot, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			_, wt, _, _ := u.state.Pane(pane.ID)
			mine := 0
			for _, e := range u.CallsOf(wt.ID, gtx.Now).Entries {
				if e.Agent == string(pane.ID) {
					mine++
				}
			}
			return u.Link(gtx, &c.calls, "btn:mcp-calls:"+string(pane.ID), fmt.Sprintf("Calls · %d", mine))
		}))
	}
	if len(foot) > 0 {
		children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, foot...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoMCPServer(gtx layout.Context, c *infoPanel, row infoMCPRow) layout.Dimensions {
	x, s := row.use, row.status
	id := "info-mcp:" + x.Name
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Dp(120), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, x.Name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if run := s.SignIn; run != nil && run.Over() {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SignInState(gtx, id+":status", *run) }),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.SignInLinks(gtx, u.SignInControlsOf("info:"+x.URL), "info-mcp-", x.Name, *run, false)
							}),
						)
					}
					lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ink := s.Ink
						if ink == uiview.SbAmber() {
							ink = theme.Text
						}
						l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s.Words)
						l.MaxLines = 2
						return u.Area(id+":status", l.Layout)(gtx)
					})}
					if s.Detail != "" {
						lines = append(lines, layout.Rigid(u.NoteColour(s.Detail, theme.TextDim)))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case s.Action == "":
						return layout.Dimensions{}
					case s.SignIn != nil:
						return u.SignInMain(gtx, c.actions[x.Name], u.SignInControlsOf("info:"+x.URL), "btn:info-mcp-action:"+x.Name, *s.SignIn, uiview.SignInSmall)
					case s.Checking:
						return u.SmallBusyButton(gtx, c.actions[x.Name], "btn:info-mcp-action:"+x.Name, s.Action)
					}
					return u.SmallButton(gtx, c.actions[x.Name], "btn:info-mcp-action:"+x.Name, s.Action, false)
				}),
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
	return layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !sandboxed && !onRemEnv {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &c.shell, "newtab:sandbox-shell", "Shell in This Sandbox", false)
				})
			}),
			layout.Flexed(1, u.FootRoom("info")),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c.moreMenu.Leftward = true
				return c.moreMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.IconButton(gtx, &c.more, "btn:info-more", u.icons.More, c.moreMenu.Area.Active(), 24)
				}, func() []menus.MenuItem { return u.infoMoreItems(gtx, sp, wt, pane, sandboxed) })
			}),
		)
	})
}

func (u *UI) infoMoreItems(gtx layout.Context, sp core.Space, wt core.Worktree, pane core.Pane, sandboxed bool) []menus.MenuItem {
	items := []menus.MenuItem{
		{Id: "info-space-settings", Label: "Space Settings…", Hint: u.Hint(keymap.SpaceSettings), Of: keymap.SpaceSettings, Action: func() { u.infoLeave(func() { u.OpenSpaceSettings(sp) }) }},
		{Id: "info-copy-command", Label: "Copy Command", Disabled: pane.Started == nil, Action: func() { uiview.CopyText(gtx, core.CommandText(pane.Started)) }},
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
