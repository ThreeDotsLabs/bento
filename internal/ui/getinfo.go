package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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
	moreMenu                  menu
	ports                     []widget.Clickable
	list                      widget.List
	copy                      widget.Clickable
	copied                    time.Time
	revoke                    map[string]*widget.Clickable
	fromSpace, fromEverywhere widget.Clickable
	allowed                   infoAllowedCounts
}

const infoFresh = 300 * time.Millisecond

func (u *UI) openAgentInfo(pane core.ID) {
	if _, _, p, ok := u.state.Pane(pane); !ok || p.Kind != core.PaneAgent {
		return
	}
	if u.popup.kind == popupInfo && u.popup.info != nil && u.popup.info.pane == pane {
		return
	}
	c := &infoPanel{pane: pane, fresh: true, actions: map[string]*widget.Clickable{}, checked: map[string]bool{}, revoke: map[string]*widget.Clickable{}}
	c.list.Axis = layout.Vertical
	c.moreMenu.area.Activation = pointer.ButtonPrimary
	c.moreMenu.area.AbsolutePosition = true
	u.openPopup(popupState{kind: popupInfo, info: c})
}

func (c *infoPanel) owns(m *menu) bool {
	return c != nil && m == &c.moreMenu
}

func (u *UI) infoShownFor(pane core.ID) bool {
	return u.popup.kind == popupInfo && u.popup.info != nil && u.popup.info.pane == pane
}

func (u *UI) agentInfoAction(worktree bool) {
	tab, ok := u.state.ActiveTab()
	if !ok {
		return
	}
	if ag, ok := u.state.AgentForPane(tab.Active().ID); ok {
		u.openAgentInfo(ag.PaneID)
		return
	}
	if !worktree {
		return
	}
	for _, p := range tab.Panes {
		if p.Kind == core.PaneAgent {
			u.openAgentInfo(p.ID)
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
	u.openAgentInfo(best.PaneID)
}

func (u *UI) infoOpen(s infoSection, needs bool) bool {
	if open, ok := u.infoFolds[s]; ok {
		return open
	}
	return needs
}

func (u *UI) layoutInfo(gtx layout.Context, c *infoPanel, size image.Point, top int) {
	c.fresh, c.drawn = false, gtx.Now
	if u.clickedOutside(gtx, popupIDs[popupInfo]) {
		u.escape()
		return
	}
	sp, wt, pane, ok := u.state.Pane(c.pane)
	if !ok {
		u.closePopup()
		return
	}
	if !c.focused {
		c.focused = true
		gtx.Execute(key.FocusCmd{Tag: &u.popup.tag})
	}
	if u.infoKeys(gtx) {
		return
	}
	pad := gtx.Dp(theme.PadSmall + 4)
	width := min(gtx.Dp(560), size.X-2*pad)
	height := max((size.Y-top)*7/10, gtx.Dp(160))
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	macro := op.Record(gtx.Ops)
	u.surface(g, 8, u.area(popupIDs[popupInfo], func(gtx layout.Context) layout.Dimensions {
		return u.infoBody(gtx, c, sp, wt, pane)
	}))
	panel := macro.Stop()

	deferred := op.Record(gtx.Ops)
	far := gtx.Dp(20000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.area(popupIDs[popupInfo]+":scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	at := op.Offset(image.Pt(pad, top+gtx.Dp(theme.PadSmall))).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	at.Pop()
	op.Defer(gtx.Ops, deferred.Stop())
}

func (u *UI) infoKeys(gtx layout.Context) bool {
	p := &u.popup
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.tag}, key.Filter{Focus: &p.tag, Name: key.NameEscape})
		if !ok {
			return false
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && e.Name == key.NameEscape {
			u.escape()
			return true
		}
	}
}

func (u *UI) infoLeave(then func()) {
	u.closePopup()
	then()
}

func (u *UI) infoBody(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane) layout.Dimensions {
	ag, _ := u.state.AgentForPane(pane.ID)
	r := u.paneRuns(pane)
	mcpView := u.infoMCPRows(sp, wt, pane, c)
	u.infoClicks(gtx, c, sp, wt, pane, mcpView)
	if u.popup.kind != popupInfo {
		return layout.Dimensions{}
	}
	needs := [infoSections]bool{infoMCP: len(mcpView.needs) > 0}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoHead(gtx, c, sp, wt, pane, ag) }),
		layout.Rigid(hline(theme.BorderLight)),
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, u.area("info-metrics", u.noteColour(agentMetricsWords(ag), theme.TextDim)))
	}))
	for s := infoSection(0); s < infoSections; s++ {
		open := u.infoOpen(s, needs[s])
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoSectionRow(gtx, c, s, open, sp, pane, r, mcpView)
		}))
		if open {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 30, Right: 14, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.infoSectionBody(gtx, c, s, sp, wt, pane, r, mcpView)
				})
			}))
		}
		children = append(children, layout.Rigid(hline(theme.BorderLight)))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoFooter(gtx, c, sp, wt, pane) }))
	return u.materialList(gtx, &c.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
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
			u.wakeAt(gtx.Now)
		}
	}
	if c.change[infoRunsIn].Clicked(gtx) {
		u.infoLeave(func() { u.openSpaceSettingsOn(sp, spaceTabSandbox) })
		return
	}
	if c.change[infoMCP].Clicked(gtx) {
		u.infoLeave(func() { u.openSpaceMCP(sp) })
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
		if b := c.revoke[standingKey(g)]; b != nil && b.Clicked(gtx) {
			u.sink.Push(core.RevokeGrant{Grant: g.Ref, At: time.Now()})
		}
	}
	if c.fromSpace.Clicked(gtx) {
		u.infoLeave(func() { u.openSpacePermissions(sp, permChosenAll) })
		return
	}
	if c.fromEverywhere.Clicked(gtx) {
		u.infoLeave(func() { u.openSettingsAt(pagePermissions) })
		return
	}
	if c.change[infoCommand].Clicked(gtx) {
		u.infoLeave(func() { u.openSpaceSettingsOn(sp, spaceTabAgent) })
		return
	}
	if c.showAll.Clicked(gtx) {
		c.showingAll = !c.showingAll
	}
	if c.calls.Clicked(gtx) {
		u.infoLeave(func() { u.openMCPCalls(wt.ID, pane.ID) })
		return
	}
	for _, x := range mv.rows {
		ctl := u.signInControlsOf("info:" + x.use.URL)
		if x.status.signIn != nil {
			u.signInExtras(gtx, ctl, *x.status.signIn)
		}
		b := c.actions[x.use.Name]
		if b == nil || !b.Clicked(gtx) {
			continue
		}
		name, url := x.use.Name, x.use.URL
		u.mcpRowAct(x.status, ctl, url, gtx.Now, func() {
			u.infoLeave(func() {
				if slices.ContainsFunc(u.mcpWaiting(pane), func(w core.MCPServerUse) bool { return w.Name == name }) {
					u.reviewServer(pane.ID, name)
					return
				}
				u.openSpaceMCP(sp, name)
			})
		})
		return
	}
	if c.restart.Clicked(gtx) {
		u.infoLeave(func() { u.restart([]core.ID{pane.ID}, core.PendingRestart{}) })
		return
	}
	if c.shell.Clicked(gtx) {
		u.infoLeave(func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, InSandbox: true}) })
		return
	}
	if c.copy.Clicked(gtx) {
		copyText(gtx, core.CommandText(pane.Started))
		c.copied = gtx.Now
	}
	for i, p := range pane.Sandbox.Ports {
		if i < len(c.ports) && c.ports[i].Clicked(gtx) && p.HostURL != "" && u.pulls != nil {
			u.pulls.OpenURL(p.HostURL)
		}
	}
}

func (u *UI) infoHead(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane, ag core.Agent) layout.Dimensions {
	name := cmpOr(ag.Name, "agent")
	title := name + " · " + wt.DisplayName() + " Info"
	where := sp.Name + " › " + wt.DisplayName() + " · " + u.state.AgentStatus(&ag).String()
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title)
					l.MaxLines = 1
					return u.area("info-title", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.infoAccountChip(gtx, c, ag) }),
			)
		}),
		vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where)
			l.MaxLines = 1
			return u.area("info-where", l.Layout)(gtx)
		}),
	}
	if text, ok := u.infoWouldGet(sp, pane, ag); ok {
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoRestartLine(gtx, c, text)
		}))
	}
	return layout.Inset{Left: 16, Right: 12, Top: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) infoAccountChip(gtx layout.Context, c *infoPanel, ag core.Agent) layout.Dimensions {
	acc, ok := u.state.PaneAccount(ag.PaneID)
	if !ok {
		return layout.Dimensions{}
	}
	if c.account.Clicked(gtx) {
		u.infoLeave(func() {
			u.sink.Push(core.FocusAgent{ID: ag.ID})
			u.openUsagePopup()
		})
	}
	return u.quietControl(gtx, &c.account, "info-account", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, acc.Name).Layout),
			hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.dropdown, 14, theme.TextDim)
			}),
		)
	})
}

func (u *UI) infoWouldGet(sp core.Space, pane core.Pane, ag core.Agent) (string, bool) {
	parts := u.restartChanges(sp, pane, ag)
	if len(parts) == 0 {
		return "", false
	}
	return "A new agent would get " + strings.Join(parts, ", "), true
}

func (u *UI) restartChanges(sp core.Space, pane core.Pane, ag core.Agent) []string {
	if pane.Started == nil || pane.AgentPick != "" || pane.SandboxPick != nil {
		return nil
	}
	want, ok := u.newAgentCommand(sp.ID, core.AgentKindOfName(ag.Name), core.CommandInputs{})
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
	return u.area("info-restart", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.amberMark),
			hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
				l.MaxLines = 2
				return u.area("info-restart:words", l.Layout)(gtx)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &c.restart, "btn:info-restart", "Restart")
			}),
		)
	})(gtx)
}

func (u *UI) amberMark(gtx layout.Context) layout.Dimensions {
	d := gtx.Dp(6)
	fillEllipse(gtx, image.Rect(0, 0, d, d), sbAmber())
	return layout.Dimensions{Size: image.Pt(d, d), Baseline: 0}
}

type infoSeg struct {
	text  string
	amber bool
}

func (u *UI) infoSectionRow(gtx layout.Context, c *infoPanel, s infoSection, open bool, sp core.Space, pane core.Pane, r paneRun, mv infoMCPView) layout.Dimensions {
	var segs []infoSeg
	switch s {
	case infoRunsIn:
		segs = u.infoRunsInSummary(pane, r, gtx.Now)
	case infoMCP:
		segs = mv.summary
	case infoAllowed:
		segs = u.infoAllowedSummary(c, sp, pane)
	case infoCommand:
		segs = []infoSeg{{text: commandSummary(pane)}}
	case infoStarted:
		segs = []infoSeg{{text: startedSummary(pane, gtx.Now)}}
	}
	id := "info-section:" + infoSectionKeys[s]
	state := "folded"
	if open {
		state = "open"
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return u.clickRow(gtx, &c.fold[s], id+":"+state, false, 34, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				arrow := u.icons.collapsed
				if open {
					arrow = u.icons.expanded
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, arrow, 14, theme.TextDim)
					}),
					hspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = min(gtx.Dp(86), gtx.Constraints.Max.X)
						w := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, infoSectionNames[s]).Layout
						if s == infoMCP {
							w = u.withBetaMark(core.BetaMCP, w)
						}
						return w(gtx)
					}),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.area(id+":summary", func(gtx layout.Context) layout.Dimensions { return u.infoSegs(gtx, segs) })(gtx)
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
				u.wakeAt(c.copied.Add(2 * time.Second))
			}
			return u.link(gtx, &c.copy, "btn:info-copy", label)
		}
	case open && s == infoRunsIn, open && s == infoMCP, open && s == infoCommand:
		side = func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, &c.change[s], "btn:info-change:"+infoSectionKeys[s], "Change in Space Settings…")
		}
	}
	if s == infoCommand && open && pane.Started != nil {
		copySide := side
		side = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(copySide),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &c.change[s], "btn:info-change:"+infoSectionKeys[s], "Change in Space Settings…")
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
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout))
		}
		if sg.amber {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 4, Bottom: 1}.Layout(gtx, u.amberMark)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sg.text)
			l.MaxLines = 1
			return l.Layout(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) infoSectionBody(gtx layout.Context, c *infoPanel, s infoSection, sp core.Space, wt core.Worktree, pane core.Pane, r paneRun, mv infoMCPView) layout.Dimensions {
	switch s {
	case infoRunsIn:
		return u.infoRunsInBody(gtx, c, pane, r)
	case infoMCP:
		return u.infoMCPBody(gtx, c, pane, mv)
	case infoAllowed:
		return u.infoAllowedBody(gtx, c, sp, pane)
	case infoCommand:
		if pane.Started == nil {
			return u.noteColour(commandSummary(pane), theme.TextDim)(gtx)
		}
		return u.infoCommandLines(gtx, sp, pane)
	}
	return u.infoStartedBody(gtx, pane)
}

type infoRow struct {
	name, value string
	amber       bool
}

func infoStartedIn(pane core.Pane, r paneRun) core.Sandbox {
	if sb, ok := sandbox.FromKey(pane.Sandbox.Key); ok {
		return sb
	}
	return r.sb
}

func infoSandboxed(pane core.Pane, r paneRun) bool {
	return r.sb.On() && !pane.Sandbox.Unsandboxed
}

func (u *UI) infoRunsInSummary(pane core.Pane, r paneRun, now time.Time) []infoSeg {
	if !infoSandboxed(pane, r) {
		what := "No sandbox"
		if pane.Sandbox.Unsandboxed {
			what = "No sandbox this once"
		}
		return []infoSeg{{text: what}, {text: "runs as you on your Mac", amber: true}}
	}
	sb := infoStartedIn(pane, r)
	name := sb.Type.Name()
	if r.picked {
		name += " · this tab only"
	}
	segs := []infoSeg{{text: name}}
	if n := len(infoLooser(sb)); n > 0 {
		segs = append(segs, infoSeg{text: plural(n, "setting", "settings") + " looser than Balanced", amber: true})
	} else if sb.Preset != "" {
		segs = append(segs, infoSeg{text: presetWord(sb.Preset)})
	}
	if !pane.Sandbox.Started.IsZero() {
		segs = append(segs, infoSeg{text: "up " + upText(now.Sub(pane.Sandbox.Started))})
	}
	var lacks []restart.Lack
	for _, l := range restart.Restartable(u.paneLacks(pane)) {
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

func (u *UI) infoRunsInRows(pane core.Pane, r paneRun) []infoRow {
	if !infoSandboxed(pane, r) {
		perm := "claude asks before each tool, as in your terminal"
		if pane.Sandbox.SkipsPermissions {
			perm = "skipped: it asks for nothing"
		}
		return []infoRow{
			{name: "Files", value: "every file you can reach", amber: true},
			{name: "Network", value: "yours, your Mac's localhost included", amber: true},
			{name: "Credentials", value: "yours: the Keychain, ~/.ssh, cloud sign-ins", amber: true},
			{name: "Permissions", value: perm, amber: pane.Sandbox.SkipsPermissions},
			u.infoGitHubRow(pane),
		}
	}
	sb := infoStartedIn(pane, r)
	ps := pane.Sandbox
	looser := map[sandbox.Option]string{}
	for _, l := range infoLooser(sb) {
		if _, ok := looser[l.Opt]; !ok {
			looser[l.Opt] = l.Line
		}
	}
	row := func(o sandbox.Option, value string) infoRow {
		_, amber := looser[o]
		return infoRow{name: o.Name(), value: upperFirst(value), amber: amber}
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
		rows = append(rows, row(sandbox.OptHome, homeWords(sb.Home)))
	}
	rows = append(rows, row(sandbox.OptSecrets, secretsWords(sb, ps.Missing)))
	for _, o := range []sandbox.Option{sandbox.OptCaches, sandbox.OptSetup, sandbox.OptSudo, sandbox.OptTools, sandbox.OptGPU, sandbox.OptExtras} {
		if _, ok := looser[o]; ok {
			rows = append(rows, row(o, sandbox.PartValue(sb, o)))
		}
	}
	if ps.MemoryMB > 0 {
		rows = append(rows, infoRow{name: "Memory", value: "Up to " + memoryText(ps.MemoryMB)})
	}
	return append(rows, u.infoGitHubRow(pane))
}

func homeWords(h core.HomeMode) string {
	switch h {
	case core.HomeShared:
		return "shared, copied from ~/.claude"
	case core.HomeNone:
		return "nothing of the Mac's"
	}
	return "your CLAUDE.md and skills, read-only"
}

func secretsWords(sb core.Sandbox, missing []string) string {
	n := len(sb.Secrets)
	if n == 0 {
		return "none"
	}
	if len(missing) == 0 {
		return plural(n, "secret", "secrets")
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
		row.value = upperFirst(row.value)
	case pane.MCP == nil:
		row.value = "Not recorded at its start"
	default:
		row.value = "No reads through bento: it started without a GitHub sign-in"
	}
	return row
}

func (u *UI) infoRunsInBody(gtx layout.Context, c *infoPanel, pane core.Pane, r paneRun) layout.Dimensions {
	rows := u.infoRunsInRows(pane, r)
	children := make([]layout.FlexChild, 0, len(rows)+4)
	anyAmber := false
	for _, row := range rows {
		anyAmber = anyAmber || row.amber
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoValueRow(gtx, "info-runs:"+row.name, row.name, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, row.value)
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
	ports := pane.Sandbox.Ports
	if len(c.ports) < len(ports) {
		c.ports = make([]widget.Clickable, len(ports))
	}
	for i, p := range ports {
		if p.HostURL == "" {
			continue
		}
		label := fmt.Sprintf("%d → %s", p.Port, strings.TrimPrefix(p.HostURL, "http://"))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.infoValueRow(gtx, "info-runs:port", "Port", func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &c.ports[i], fmt.Sprintf("port:%d", p.Port), label)
			})
		}))
	}
	if anyAmber {
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			words := "looser than Balanced"
			if !infoSandboxed(pane, r) {
				words = "not held by a sandbox"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.amberMark), hspace(6),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoValueRow(gtx layout.Context, id, name string, value layout.Widget) layout.Dimensions {
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Dp(120), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
				}),
				hspace(theme.Pad),
				layout.Flexed(1, value),
			)
		})
	})(gtx)
}

type infoMCPRow struct {
	use    core.MCPServerUse
	status mcpStatus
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
		if mcp.Route(x.Route) == mcp.ThroughBento && u.mcpSrc != nil && !c.checked[x.URL] {
			c.checked[x.URL] = true
			u.mcpSrc.CheckMCPServer(x.URL)
		}
		row := infoMCPRow{use: x, status: u.mcpRowStatus(sp, x)}
		if row.status.group == mcpGroupNeedsYou && !u.beta(core.BetaMCP) {
			row.status.group = mcpGroupNotHeld
		}
		v.rows = append(v.rows, row)
		if row.status.group == mcpGroupNeedsYou {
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
	switch {
	case all(mcp.WhyBetaOff):
		return []infoSeg{{text: plural(len(v.rows), "server", "servers") + " as Claude Code has them"}, {text: "MCP through bento is off"}}
	case all(mcp.WhyNoSandbox):
		return []infoSeg{{text: plural(len(v.rows), "server", "servers") + " as Claude Code has them"}, {text: "no sandbox"}}
	}
	var n [mcpGroups]int
	for _, r := range v.rows {
		n[r.status.group]++
	}
	var segs []infoSeg
	if n[mcpGroupOn] > 0 {
		segs = append(segs, infoSeg{text: plural(n[mcpGroupOn], "server", "servers") + " ready"})
	}
	if n[mcpGroupNeedsYou] > 0 {
		segs = append(segs, infoSeg{text: itoa(n[mcpGroupNeedsYou]) + " need you", amber: true})
	}
	if n[mcpGroupOff] > 0 {
		segs = append(segs, infoSeg{text: itoa(n[mcpGroupOff]) + " off"})
	}
	if n[mcpGroupNotHeld] > 0 {
		segs = append(segs, infoSeg{text: itoa(n[mcpGroupNotHeld]) + " not held by bento"})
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
			foot = append(foot, layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(parts, " · ")).Layout), hspace(theme.Pad))
		}
		foot = append(foot, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, &c.showAll, "btn:info-mcp-all", words)
		}))
	}
	if u.beta(core.BetaMCP) && u.mcpSrc != nil {
		if len(foot) > 0 {
			foot = append(foot, hspace(theme.Pad))
		}
		foot = append(foot, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			_, wt, _, _ := u.state.Pane(pane.ID)
			mine := 0
			for _, e := range u.callsOf(wt.ID, gtx.Now).entries {
				if e.Agent == string(pane.ID) {
					mine++
				}
			}
			return u.link(gtx, &c.calls, "btn:mcp-calls:"+string(pane.ID), fmt.Sprintf("Calls · %d", mine))
		}))
	}
	if len(foot) > 0 {
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, foot...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoMCPServer(gtx layout.Context, c *infoPanel, row infoMCPRow) layout.Dimensions {
	x, s := row.use, row.status
	id := "info-mcp:" + x.Name
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := min(gtx.Dp(120), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, x.Name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if run := s.signIn; run != nil && run.over() {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.signInState(gtx, id+":status", *run) }),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.signInLinks(gtx, u.signInControlsOf("info:"+x.URL), "info-mcp-", x.Name, *run, false)
							}),
						)
					}
					lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ink := s.ink
						if ink == sbAmber() {
							ink = theme.Text
						}
						l := u.label(theme.FontUI, theme.TextSizeNote, ink, s.words)
						l.MaxLines = 2
						return u.area(id+":status", l.Layout)(gtx)
					})}
					if s.detail != "" {
						lines = append(lines, layout.Rigid(u.noteColour(s.detail, theme.TextDim)))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case s.action == "":
						return layout.Dimensions{}
					case s.signIn != nil:
						return u.signInMain(gtx, c.actions[x.Name], u.signInControlsOf("info:"+x.URL), "btn:info-mcp-action:"+x.Name, *s.signIn, signInSmall)
					case s.checking:
						return u.smallBusyButton(gtx, c.actions[x.Name], "btn:info-mcp-action:"+x.Name, s.action)
					}
					return u.smallButton(gtx, c.actions[x.Name], "btn:info-mcp-action:"+x.Name, s.action, false)
				}),
			)
		})
	})(gtx)
}

func commandSummary(pane core.Pane) string {
	if pane.StartError != "" {
		return "didn't start: " + pane.StartError
	}
	if len(pane.Started) == 0 {
		if pane.Starting.Active() {
			return "said once it starts"
		}
		return "not recorded: it started before this run of bento"
	}
	program := pane.Started[0].Text
	if i := strings.LastIndexByte(program, '/'); i >= 0 {
		program = program[i+1:]
	}
	flags := 0
	for _, l := range pane.Started[1:] {
		if !l.Ephemeral && l.Depth == 0 && !l.Env && strings.HasPrefix(l.Text, "-") {
			flags++
		}
	}
	parts := []string{program, plural(flags, "flag", "flags")}
	servers := 0
	for _, x := range pane.MCP {
		if r := mcp.Route(x.Route); r != mcp.Off && r != mcp.NotHere {
			servers++
		}
	}
	if servers > 0 {
		parts = append(parts, plural(servers, "MCP server", "MCP servers"))
	}
	return strings.Join(parts, " · ")
}

func (u *UI) infoCommandLines(gtx layout.Context, sp core.Space, pane core.Pane) layout.Dimensions {
	key := "info:" + string(pane.ID)
	v := u.commandViewOf(key)
	for setting, c := range v.links {
		if c.Clicked(gtx) {
			u.infoLeave(func() { u.openCommandSetting(sp, setting) })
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
				return layout.Inset{Top: 8, Bottom: 2}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, envHeading).Layout)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.commandRow(gtx, key, sp, v, l, linksAt(lines, l, i))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func startedSteps(pane core.Pane) []core.StartStep {
	if pane.Starting.Active() {
		return startSteps(pane)
	}
	p := pane
	p.Starting = pane.LastStart
	return startSteps(p)
}

func startedSummary(pane core.Pane, now time.Time) string {
	if pane.Starting.Active() {
		return "starting · " + clockText(now.Sub(pane.Starting.Began))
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
	return began.Format("15:04") + " · took " + clockText(end.Sub(began))
}

func (u *UI) infoStartedBody(gtx layout.Context, pane core.Pane) layout.Dimensions {
	steps := startedSteps(pane)
	if len(steps) == 0 {
		return u.noteColour("bento has no record of this start.", theme.TextDim)(gtx)
	}
	name := u.startAgentName(pane)
	children := make([]layout.FlexChild, 0, len(steps))
	for _, s := range steps {
		children = append(children, layout.Rigid(u.startStepRow(s, name, nil)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) infoFooter(gtx layout.Context, c *infoPanel, sp core.Space, wt core.Worktree, pane core.Pane) layout.Dimensions {
	sandboxed := infoSandboxed(pane, u.paneRuns(pane))
	return layout.Inset{Left: 14, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !sandboxed {
					return layout.Dimensions{}
				}
				return u.button(gtx, &c.shell, "newtab:sandbox-shell", "Shell in This Sandbox", false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c.moreMenu.leftward = true
				return c.moreMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.iconButton(gtx, &c.more, "btn:info-more", u.icons.more, c.moreMenu.area.Active(), 24)
				}, func() []menuItem { return u.infoMoreItems(gtx, sp, wt, pane, sandboxed) })
			}),
		)
	})
}

func (u *UI) infoMoreItems(gtx layout.Context, sp core.Space, wt core.Worktree, pane core.Pane, sandboxed bool) []menuItem {
	items := []menuItem{
		{id: "info-space-settings", label: "Space Settings…", hint: u.hint(keymap.SpaceSettings), action: func() { u.infoLeave(func() { u.openSpaceSettings(sp) }) }},
		{id: "info-copy-command", label: "Copy Command", disabled: pane.Started == nil, action: func() { copyText(gtx, core.CommandText(pane.Started)) }},
	}
	if sandboxed {
		items = append(items, separator(),
			menuItem{id: "info-sandbox-commands", label: "Sandbox Commands…", action: func() { u.infoLeave(func() { u.openSandboxPlan(sp.ID, wt.ID) }) }},
			menuItem{id: "info-sandboxes-page", label: "Sandboxes Page", action: func() { u.infoLeave(func() { u.openSandboxes(sp.ID) }) }},
		)
	}
	return items
}
