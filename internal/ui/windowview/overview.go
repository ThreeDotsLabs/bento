package windowview

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	OvBarH       unit.Dp = theme.TitleBarHeight
	OvHintH      unit.Dp = 34
	ovSide       unit.Dp = 36
	ovCardTop    unit.Dp = 76
	ovCardBottom unit.Dp = 14
	ovCardHead   unit.Dp = 44
	ovCardRadius unit.Dp = 14
	ovHeadStep   unit.Dp = 30
	ovHeadIn     unit.Dp = 22
)

type OverviewView struct {
	Opening, wasOpen                                      bool
	Board                                                 OvBoard
	Deck                                                  ovDeckView
	Arrival                                               uiview.OvArrival
	Look                                                  ovLook
	stack                                                 ovStack
	Balloons                                              ovBalloons
	Undo                                                  ovUndo
	menuUndo                                              bool
	Motion                                                ovMotion
	area                                                  image.Rectangle
	heldBack                                              map[core.ID]bool
	noticesShown                                          bool
	noticesBtn                                            widget.Clickable
	noticeWords                                           ovNoticeWords
	Cur                                                   ovFront
	CurID                                                 core.ID
	newer                                                 core.ApprovalCard
	Drawing                                               core.ID
	prW                                                   ovPRWidgets
	files                                                 ovFilesW
	Cards                                                 ovCardState
	expect                                                ovExpect
	spaceBtn, allSpacesBtn, clockBtn, closeBtn, shellsBtn widget.Clickable
	spaceMenu                                             menus.Menu
	spaceTip                                              kit.Tooltip
	match                                                 agentMatcher
	sizeFit, sizeLess, sizeMore                           widget.Clickable
	barEnd                                                int
	barFit                                                OvFit
	BarPx, barWords                                       int
	barLead                                               int
	ShellsChip                                            image.Rectangle
	deckNow                                               []core.DeckCard
	putBackNow                                            []core.DeckCard
	labels                                                ovLabels
	Hints                                                 []ovHint
	HintRoom                                              []int
	hintBtns                                              map[string]*widget.Clickable
	fromPanel                                             core.ID
	tree                                                  ovTree
}

type OvItem struct {
	PaneID, TabID, WorktreeID, SpaceID, AgentID core.ID
	Turn                                        core.Turn
	Waits                                       bool
	For                                         core.WaitKind
	Hidden                                      bool
}

type OvShown struct {
	It     OvItem
	Space  *core.Space
	wt     *core.Worktree
	tab    *core.Tab
	pane   *core.Pane
	Agent  *core.Agent
	Title  string
	marks  agentMarks
	row    int
	Rect   image.Rectangle
	Gap    bool
	rested bool
	Scan   string
}

func (s *OvShown) status() core.Status {
	if s.Agent == nil {
		return core.Idle
	}
	if s.It.Turn.Kind == core.TurnAsk {
		return core.Blocked
	}
	return s.Agent.Status
}

type ovLabels struct {
	n                             core.DeckCounts
	working                       int
	wait, rest                    string
	failN, failTip                string
	size                          string
	sizePct                       int
	shells, shellsRun, shellsFail int
	shellsOn                      bool
	shellsIn                      string
	shellsN, shellsID, shellsTip  string
	shellsFailN                   string
	shellsCountID                 string
}

func (u *WindowView) OverviewOpen() bool { return u.State().Overview.Open }

func (u *WindowView) OverviewInside() bool { return u.State().InFront() != "" }

func (u *WindowView) OverviewFilter() *uiview.TreeFilter {
	f := u.TreeFilterFor(overviewNamesKey)
	f.Hint, f.Noun = "Find an agent or a shell", "agent or shell"
	return f
}

const overviewNamesKey = "overview-names"

func (u *WindowView) ToggleOverview() {
	if u.OverviewOpen() || u.Overview.Opening {
		u.CloseOverview()
		return
	}
	v := &u.Overview
	v.Opening = true
	v.Board.reveal = true
	u.SetFocusArea(uiview.AreaOverview)
	u.CountUse(func(c *reportpb.Usage) { c.Overview.Opened++ })
	u.Sink().Push(core.SetOverviewOpen{Open: true})
	v.Deck.openedAt = u.Now()
}

func (u *WindowView) CloseOverview() { u.LeaveOverview(false) }

func (u *WindowView) LeaveOverview(away bool) {
	v := &u.Overview
	v.Opening = false
	v.letNoticesGo(u)
	v.leftBehind(u)
	v.Look.close()
	u.OverviewFilter().Close()
	if u.OverviewOpen() {
		u.Sink().Push(core.SetOverviewOpen{Away: away})
	}
	if u.FocusArea() == uiview.AreaOverview {
		u.SetFocusArea(uiview.AreaPane)
	}
	u.SetFocusedTab("")
}

func (v *OverviewView) leftBehind(u *WindowView) {
	v.tree = ovTree{}
	v.Board.wantWorktree = ""
	v.Balloons.left(u)
	v.Motion.left()
}

func LeavesOverview(cmd core.Command) bool {
	switch c := cmd.(type) {
	case core.NewTab:
		return !c.Background
	case core.SelectChange:
		return c.Open
	case core.SelectTab, core.FocusAgent, core.OpenWorktree, core.SelectSpace, core.ReopenTab, core.OpenInSystemEditor, core.OpenInBento,
		core.OpenFile, core.ShowPast,
		core.OpenPR, core.OpenBranchReview, core.OpenPerformance, core.OpenUsageTab, core.OpenSandboxes, core.OpenComposeLogs, core.OpenShip,
		core.OpenRecent:
		return true
	case core.OpenLink:
		return linkOpensInWindow(c)
	}
	return false
}

func linkOpensInWindow(c core.OpenLink) bool {
	if c.System {
		return false
	}
	switch c.Kind {
	case core.LinkPath:
		return true
	case core.LinkURL, core.LinkOSC8:
		scheme, _, ok := strings.Cut(c.Target, ":")
		return ok && strings.EqualFold(scheme, "file")
	}
	return false
}

func (u *WindowView) GoToAgent(id core.ID) {
	ag, ok := u.State().Agent(id)
	if !ok {
		return
	}
	if u.OverviewOpen() {
		u.Overview.Open(u, ag.PaneID)
		return
	}
	u.Sink().Push(core.FocusAgent{ID: ag.ID})
}

func (u *WindowView) HoldForCard(cmd core.Command) bool {
	if u.ToTab || !u.OverviewOpen() {
		return false
	}
	var pane core.ID
	switch c := cmd.(type) {
	case core.FocusAgent:
		ag, ok := u.State().Agent(c.ID)
		if !ok {
			return false
		}
		pane = ag.PaneID
	case core.SelectTab:
		p, ok := u.CardOfTab(c.ID)
		if !ok {
			return false
		}
		pane = p
	default:
		return false
	}
	u.Overview.Open(u, pane)
	return true
}

func (u *WindowView) LeaveForTab(cmd core.Command) {
	u.ToTab = true
	defer func() { u.ToTab = false }()
	u.Sink().Push(cmd)
}

func (u *WindowView) SyncOverview() {
	v := &u.Overview
	open := u.OverviewOpen()
	if !open && v.wasOpen {
		v.leftBehind(u)
	}
	if open && !v.wasOpen {
		v.Deck.openAt = u.Now()
	}
	if open && !v.wasOpen && !v.Opening && u.Modal() == "" {
		u.SetFocusArea(uiview.AreaOverview)
	}
	v.wasOpen = open
	if open {
		v.Opening = false
	}
	switch {
	case open && u.FocusArea() == uiview.AreaAgents && u.OverviewInside():
		u.SetFocusArea(uiview.AreaOverview)
		v.Deck.FocusFor = ""
	case u.DockHasKeys():
	case open && u.FocusedToolWindow() != uiview.TwNone && u.ToolWindowShown(u.FocusedToolWindow()):
		u.SetFocusArea(uiview.AreaOverview)
	case open && u.FocusArea() != uiview.AreaOverview && u.Modal() == "":
		u.CloseOverview()
	case !open && !v.Opening && u.FocusArea() == uiview.AreaOverview:
		u.SetFocusArea(uiview.AreaPane)
		u.SetFocusedTab("")
	}
	if !u.OverviewInside() {
		v.Deck.FocusFor, v.Deck.focusWait = "", false
	}
	if !open && !u.NavAsked() {
		v.Cards.ByHistory = false
	}
	if !open && len(v.heldBack) > 0 {
		v.letNoticesGo(u)
	}
	if !open && u.Pinch() != nil {
		u.Pinch()()
	}
}

func (u *WindowView) OverviewEscape() bool {
	if !u.OverviewOpen() && !u.Overview.Opening {
		return false
	}
	v := &u.Overview
	switch f := u.OverviewFilter(); {
	case v.Board.drag.cancel(), v.Board.cancelGutter():
	case u.Peeking():
		u.ClosePeek()
	case u.PanelInOverview():
		v.Board.toBoard(u)
	case u.DockHasKeys():
		u.SetFocusArea(uiview.AreaOverview)
		u.SetLeaveField(u.InField())
		v.Deck.FocusFor = ""
	case v.Look.open():
		v.Look.close()
	case f.Open:
		f.Close()
	case u.OverviewInside() && v.frontDecides(u) && u.InField():
		u.SetLeaveField(true)
	case v.FrontTerminal(u):
		v.Deck.FocusFor = ""
	case u.OverviewInside():
		v.putBack(u)
	default:
		u.CloseOverview()
	}
	return true
}

func (u *WindowView) OvResolve(s *OvShown) bool {
	if s.It.PaneID == core.CallerConcierge {
		s.pane, s.Title = &uiview.ConciergePane, "Concierge"
		return true
	}
	p, ok := u.Overview.Board.placeOf(u, s.It.PaneID)
	if !ok {
		return false
	}
	sp, wt, tab, pane := p.space, p.wt, p.tab, p.pane
	s.Space, s.wt, s.tab, s.pane = sp, wt, tab, pane
	s.It.SpaceID, s.It.WorktreeID, s.It.TabID = sp.ID, wt.ID, tab.ID
	s.Agent = nil
	if ag := p.agent; ag != nil {
		s.Agent = ag
		s.It.AgentID = ag.ID
		s.It.Turn = u.State().TurnOf(ag)
		s.It.Waits = s.It.Turn.Kind == core.TurnAsk && (s.It.Turn.For != core.WaitNone || s.It.Turn.Read)
		s.It.For = s.It.Turn.For
	}
	if s.Agent != nil && len(u.State().ShipScans) > 0 {
		s.Scan, _ = u.State().AgentScan(*s.Agent)
	}
	switch {
	case s.Agent != nil:
		s.Title = u.AgentTitle(s.Agent)
	case tab.Title != "" && !uiview.IsNumber(tab.Title):
		s.Title = tab.Title
	case pane.Title != "":
		s.Title = pane.Title
	default:
		s.Title = "shell"
	}
	return true
}

func (v *OverviewView) ShownOf(id core.ID) (*OvShown, bool) {
	if id == "" {
		return nil, false
	}
	for i := range v.Board.Shown {
		if v.Board.Shown[i].It.PaneID == id && !v.Board.Shown[i].Gap {
			return &v.Board.Shown[i], true
		}
	}
	for i := range v.Deck.extra {
		if v.Deck.extra[i].It.PaneID == id {
			return &v.Deck.extra[i], true
		}
	}
	return nil, false
}

func (v *OverviewView) Layout(u *WindowView) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		gtx.Constraints = layout.Exact(size)
		kit.FillRect(gtx, size, theme.Bg)
		v.followMenuUndo(u)
		v.deckNow = u.State().DeckNow(v.deckNow)
		v.putBackNow = u.State().PutBackCards(v.putBackNow)
		v.fitBar(u, gtx, size.X)
		v.Board.input(u, gtx)
		v.Board.build(u, gtx, v, size)
		v.Deck.build(u, v)
		v.readFront(u)
		v.follow(u, gtx)
		v.labels.sync(u, v)
		if v.countsWidth(u, gtx) != v.barWords {
			u.WakeAt(gtx.Now)
		}
		if t, ok := NextAgeChange(u.State().Agents, gtx.Now); ok {
			u.WakeAt(t)
		}
		barH, hintH := v.BarPx, u.ovHintPx(gtx)
		area := image.Rect(0, barH, size.X, size.Y-hintH)
		v.area = area
		dt := v.Motion.tick(gtx.Now)
		func() {
			defer op.Offset(area.Min).Push(gtx.Ops).Pop()
			bgtx := gtx
			bgtx.Constraints = layout.Exact(area.Size())
			if !u.OverviewInside() && v.Look.open() {
				bgtx = bgtx.Disabled()
			}
			v.Board.layout(u, bgtx, v)
			v.stack.layout(u, bgtx, v)
		}()
		v.Deck.layout(u, gtx, v, area, dt)
		v.Balloons.layout(u, gtx, v, area)
		v.Look.layout(u, gtx, v, area)
		v.Motion.flyersLayout(u, gtx, v, dt)
		v.notices(u, gtx, area)
		func() {
			gtx := gtx
			gtx.Constraints = layout.Exact(image.Pt(size.X, barH))
			v.bar(u, gtx)
			v.barFit.Done()
		}()
		func() {
			if hintH == 0 {
				return
			}
			defer op.Offset(image.Pt(0, size.Y-hintH)).Push(gtx.Ops).Pop()
			gtx := gtx
			gtx.Constraints = layout.Exact(image.Pt(size.X, hintH))
			kit.LabelledBox("overview:hints", func(gtx layout.Context) layout.Dimensions {
				v.hintLine(u, gtx)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})(gtx)
		}()
		return layout.Dimensions{Size: size}
	}
}

func (v *OverviewView) follow(u *WindowView, gtx layout.Context) {
	v.expectCard(u)
	v.Deck.follow(u, gtx, v)
	v.Balloons.follow(u, gtx, v)
	if u.OverviewInside() {
		v.followDecision(u, gtx.Now)
	}
}

func (l *ovLabels) sync(u *WindowView, v *OverviewView) {
	var n core.DeckCounts
	n.Count(v.deckNow)
	n.Count(v.putBackNow)
	working := 0
	for i := range u.State().Agents {
		if u.State().Agents[i].Status == core.Working && u.State().TurnOf(&u.State().Agents[i]).Kind == core.TurnNone {
			working++
		}
	}
	if (l.wait != "" || l.failN != "") && l.n == n && l.working == working {
		return
	}
	l.n, l.working = n, working
	l.failN, l.failTip = "", ""
	if n.Failed > 0 {
		l.failN = strconv.Itoa(n.Failed) + " failed"
		l.failTip = "1 shell command failed: its card waits in the deck"
		if n.Failed > 1 {
			l.failTip = l.failN + " shell commands: their cards wait in the deck"
		}
	}
	agents := n.Asks + n.Finished + n.Interrupted
	switch {
	case len(u.State().Agents) == 0:
		l.wait = "No agents"
	case agents == 0 && n.Failed > 0:
		l.wait = ""
	case agents == 0:
		l.wait = "Nothing waits for you"
	case n.Asks > 0:
		l.wait = waitForYou(n.Asks)
	case n.Finished > 0:
		l.wait = fmt.Sprintf("%d finished", n.Finished)
	default:
		l.wait = fmt.Sprintf("%d interrupted", n.Interrupted)
	}
	var parts []string
	if n.Asks > 0 && n.Finished > 0 {
		parts = append(parts, fmt.Sprintf("%d finished", n.Finished))
	}
	if n.Interrupted > 0 && n.Asks+n.Finished > 0 {
		parts = append(parts, fmt.Sprintf("%d interrupted", n.Interrupted))
	}
	if working > 0 {
		parts = append(parts, fmt.Sprintf("%d working", working))
	}
	l.rest = ""
	if len(parts) > 0 {
		l.rest = " · " + strings.Join(parts, " · ")
	}
}

func (l *ovLabels) waitInk() kit.Colour {
	switch {
	case l.n.Asks > 0:
		return theme.StatusColor(core.Blocked)
	case l.n.Finished > 0:
		return theme.StatusColor(core.Done)
	case l.n.Interrupted > 0:
		return theme.StatusColor(core.Interrupted)
	}
	return theme.TextDim
}

func (v *OverviewView) bar(u *WindowView, gtx layout.Context) layout.Dimensions {
	f, fit := u.OverviewFilter(), &v.barFit
	if v.clockBtn.Clicked(gtx) {
		u.CountAction(keymap.OverviewRecent, analytics.Click)
		u.OpenOverviewRecent()
	}
	if v.closeBtn.Clicked(gtx) {
		u.CountAction(keymap.ToggleOverview, analytics.Click)
		u.CloseOverview()
	}
	v.spaceBtn.Clicked(gtx)
	v.spaceMenu.Area.Activation = pointer.ButtonPrimary
	if v.allSpacesBtn.Clicked(gtx) {
		v.showSpace(u, "", "Show All Spaces")
	}
	lead, space := u.spaceWords()
	spaceWords := lead + space + " ▾"
	if fit.Compact {
		spaceWords = space + " ▾"
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			v.barLead = gtx.Dp(16)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					dims := u.Area("toolwindow:overview", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Overview").Layout)(gtx)
					v.barLead += dims.Size.X + gtx.Dp(14)
					return dims
				}),
				fit.space(14),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					dims := v.spaceMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
						dims := u.HoverArea(gtx, &v.spaceTip, func(gtx layout.Context) layout.Dimensions {
							return u.QuietControl(gtx, &v.spaceBtn, "overview:space", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, spaceWords).Layout)
						})
						if tip := u.spaceTip(); tip != "" && v.spaceTip.Showing(gtx.Now) && !v.spaceMenu.Area.Active() && u.Modal() == "" {
							u.TooltipBox(gtx, "tooltip:overview:space", dims.Size, kit.TipBelow, 320, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip).Layout)
						}
						return dims
					}, func() []menus.MenuItem { return v.SpacesMenu(u) })
					v.barLead += dims.Size.X
					return dims
				}),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					if len(u.State().Overview.HiddenSpaces) == 0 {
						return layout.Dimensions{}
					}
					dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &v.allSpacesBtn, "overview:all-spaces", "All Spaces")
					})
					v.barLead += dims.Size.X
					return dims
				}),
				fit.rigid(func(gtx layout.Context) layout.Dimensions { return v.shellsToggle(u, gtx, space) }),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					if len(v.Board.hidden) == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.Board.hiddenMenuOf(u, gtx) })
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if !f.Open {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
					}
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Dp(340), gtx.Constraints.Max.X)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						count := ""
						if f.Active() {
							count = uiview.FilterCount(v.Board.Found, v.Board.tiles(), "tiles")
						}
						return u.LayoutTreeFilter(gtx, f, "overview", uiview.AreaOverview, count, f.Active() && v.Board.Found == 0)
					})
				}),
				fit.rigid(func(gtx layout.Context) layout.Dimensions { return v.noticesBell(u, gtx) }),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "overview:recent", "Recent", keymap.OverviewRecent, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.clockBtn, "overview:recent", u.Icons().History, u.OverviewRecentOpen(), 28)
					})
				}),
				fit.space(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if fit.Two {
						return layout.Dimensions{}
					}
					return v.counts(u, gtx, gtx.Constraints.Max.X-v.endRoom(gtx))
				}),
				fit.space(14),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sizeControl(u, gtx, !fit.Compact) }),
						kit.Hspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.closeButton(u, gtx, !fit.Compact) }),
					)
					v.barEnd = dims.Size.X
					return dims
				}),
			)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, OvBarH-1, theme.Surface, row)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !fit.Two {
				return layout.Dimensions{}
			}
			return kit.Hbar(gtx, ovRow2, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 16, Right: 12, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.counts(u, gtx, gtx.Constraints.Max.X)
				})
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
	)
}

func (v *OverviewView) fitBar(u *WindowView, gtx layout.Context, width int) {
	lead, space := u.spaceWords()
	note := func(f font.Font, size unit.Sp, text string) int { return v.Board.widthIn(u, gtx, f, size, text) }
	drop := note(theme.FontUI, theme.TextSize, lead+space+" ▾") - note(theme.FontUI, theme.TextSize, space+" ▾") +
		gtx.Dp(6+4) + note(theme.FontUIMedium, theme.TextSizeNote, "Size") +
		gtx.Dp(7+12) + note(theme.FontUI, theme.TextSizeSmall, "esc")
	v.barWords = v.countsWidth(u, gtx)
	first := v.barFit.Fixed == 0
	if v.barFit.Decide(width-gtx.Dp(16+12), v.barWords, drop) || first {
		u.WakeAt(gtx.Now)
	}
	v.BarPx = v.barFit.height(gtx, OvBarH)
}

func (v *OverviewView) countsWidth(u *WindowView, gtx layout.Context) int {
	l := &v.labels
	sep := ""
	if l.wait != "" && l.failN != "" {
		sep = " · "
	}
	return v.Board.Width(u, gtx, false, theme.TextSize, l.wait+sep+l.failN+l.rest)
}

func (v *OverviewView) endRoom(gtx layout.Context) int {
	end := v.barEnd
	if end == 0 {
		end = gtx.Dp(280)
	}
	return end + gtx.Dp(14)
}

func (v *OverviewView) counts(u *WindowView, gtx layout.Context, room int) layout.Dimensions {
	l, b := &v.labels, &v.Board
	wait, rest, sep := l.wait, l.rest, ""
	if wait == "" {
		wait, rest = strings.TrimPrefix(rest, " · "), ""
	}
	if wait != "" && l.failN != "" {
		sep = " · "
	}
	if b.Width(u, gtx, false, theme.TextSize, wait+sep+l.failN+rest) > room {
		rest = ""
	}
	return u.Area("overview:counts:"+l.wait+l.rest, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(room, 0)
		first := u.Label(theme.FontUIMedium, theme.TextSize, l.waitInk(), wait)
		first.MaxLines = 1
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(first.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, rest).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.failN == "" {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, sep).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.TextTip(gtx, "overview:counts-failed", l.failTip, u.Area("overview:counts-failed:"+l.failN, u.Label(theme.FontUIMedium, theme.TextSize, theme.PRClosed, l.failN).Layout))
					}),
				)
			}),
		)
	})(gtx)
}

func (v *OverviewView) sizeControl(u *WindowView, gtx layout.Context, word bool) layout.Dimensions {
	o, b, l := &u.State().Overview, &v.Board, &v.labels
	if v.sizeFit.Clicked(gtx) {
		b.setSize(u, sizePct(o), !o.Fit)
	}
	if v.sizeLess.Clicked(gtx) {
		u.CountAction(keymap.OverviewZoomOut, analytics.Click)
		b.zoomBy(u, -1)
	}
	if v.sizeMore.Clicked(gtx) {
		u.CountAction(keymap.OverviewZoomIn, analytics.Click)
		b.zoomBy(u, 1)
	}
	if pct := sizePct(o); l.size == "" || l.sizePct != pct {
		l.size, l.sizePct = strconv.Itoa(pct)+"%", pct
	}
	ink := theme.Text
	if o.Fit {
		ink = theme.TextFaint
	}
	m := op.Record(gtx.Ops)
	dims := u.Area("overview:size", func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !word {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 6, Right: 4}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "Size").Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.TipWith(gtx, "overview:size:fit", "Tiles fill the board", "", kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return v.sizeButton(u, gtx, &v.sizeFit, "overview:size:fit", "Fit", o.Fit)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 4, Right: 4}.Layout(gtx, uiview.Vrule(theme.BorderLight, 14))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "overview:size:smaller", "Smaller tiles and text", keymap.OverviewZoomOut, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return v.sizeButton(u, gtx, &v.sizeLess, "overview:size:smaller", "−", false)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "overview:size:pct", "A tile and its text: 100% is a quarter of the board, 200% all of it", keymap.OverviewZoomReset, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(38)
						return layout.Center.Layout(gtx, u.Area("overview:size:"+l.size, u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, l.size).Layout))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "overview:size:larger", "Larger tiles and text", keymap.OverviewZoomIn, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return v.sizeButton(u, gtx, &v.sizeMore, "overview:size:larger", "+", false)
					})
				}),
			)
		})
	})(gtx)
	call := m.Stop()
	u.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(6), 1, theme.BorderLight)
	call.Add(gtx.Ops)
	return dims
}

func (v *OverviewView) sizeButton(u *WindowView, gtx layout.Context, c *widget.Clickable, id, word string, on bool) layout.Dimensions {
	return u.Ringed(gtx, c, gtx.Dp(4), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(on).Add(gtx.Ops)
			m := op.Record(gtx.Ops)
			dims := layout.Inset{Left: 8, Right: 8, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(10)
				return layout.Center.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, word).Layout)
			})
			call := m.Stop()
			if held, over := u.Held(c, id), c.Hovered(); on || held || over {
				kit.FillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, kit.ToolFill(on, held), gtx.Dp(4))
			}
			call.Add(gtx.Ops)
			return dims
		}))
	})
}

func (v *OverviewView) shellsToggle(u *WindowView, gtx layout.Context, space string) layout.Dimensions {
	b, l, o := &v.Board, &v.labels, &u.State().Overview
	if v.shellsBtn.Clicked(gtx) {
		name := "Show Shells"
		if o.Shells {
			name = "Hide Shells"
		}
		v.Undo.push(u, name, core.SetOverviewShells{Show: o.Shells})
		u.Sink().Push(core.SetOverviewShells{Show: !o.Shells})
		o.Shells = !o.Shells
	}
	v.ShellsChip = image.Rectangle{}
	if b.shells == 0 {
		return layout.Dimensions{}
	}
	if l.shellsN == "" || l.shells != b.shells || l.shellsRun != b.shellsRunning || l.shellsFail != b.shellsFailed || l.shellsOn != o.Shells || l.shellsIn != space {
		l.shells, l.shellsRun, l.shellsFail, l.shellsOn, l.shellsIn = b.shells, b.shellsRunning, b.shellsFailed, o.Shells, space
		l.shellsN = strconv.Itoa(b.shells)
		l.shellsFailN = ""
		if b.shellsFailed > 0 && !o.Shells {
			l.shellsFailN = strconv.Itoa(b.shellsFailed) + " failed"
		}
		l.shellsCountID = "overview:shells-count:" + l.shellsN
		verb, state := "Show", "off"
		if o.Shells {
			verb, state = "Hide", "on"
		}
		l.shellsID = "overview:shells:" + state
		l.shellsTip = verb + " shells: " + l.shellsN + " in " + space
		if b.shellsRunning > 0 {
			l.shellsTip += ", " + strconv.Itoa(b.shellsRunning) + " running"
		}
		if b.shellsFailed > 0 {
			l.shellsTip += ", " + strconv.Itoa(b.shellsFailed) + " whose command failed"
		}
	}
	on := o.Shells
	return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.TipWith(gtx, "overview:shells", l.shellsTip, "", kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
			c := &v.shellsBtn
			return u.Ringed(gtx, c, gtx.Dp(6), func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.Labelled(l.shellsID, func(gtx layout.Context) layout.Dimensions {
					semantic.SelectedOp(on).Add(gtx.Ops)
					ink := theme.TextDim
					if on {
						ink = theme.Accent
					}
					m := op.Record(gtx.Ops)
					dims := layout.Inset{Left: 8, Right: 9, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return promptGlyph(u, gtx, 12, ink) }),
							kit.Hspace(5),
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, "Shells").Layout),
							kit.Hspace(5),
							layout.Rigid(u.Area(l.shellsCountID, u.Label(theme.FontUI, theme.TextSizeNote, ink, l.shellsN).Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if l.shellsFailN == "" {
									return layout.Dimensions{}
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, ink, " · ").Layout),
									layout.Rigid(u.Area("overview:shells-failed:"+l.shellsFailN, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.PRClosed, l.shellsFailN).Layout)),
								)
							}),
						)
					})
					call := m.Stop()
					r := image.Rectangle{Max: dims.Size}
					if held, over := u.Held(c, l.shellsID), c.Hovered(); on || held || over {
						kit.FillRoundRectAt(gtx, r, kit.ToolFill(on, held), gtx.Dp(6))
					}
					u.Strokes.Rrect(gtx, r, gtx.Dp(6), 1, theme.BorderLight)
					call.Add(gtx.Ops)
					return dims
				}))
			})
		})
		at := image.Pt(v.barLead+gtx.Dp(10), (gtx.Dp(OvBarH-1)-dims.Size.Y)/2)
		v.ShellsChip = image.Rectangle{Min: at, Max: at.Add(dims.Size)}
		return dims
	})
}

func (v *OverviewView) closeButton(u *WindowView, gtx layout.Context, key bool) layout.Dimensions {
	return u.ActionTip(gtx, "overview:close", "Close the Overview", keymap.ToggleOverview, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		return u.ButtonWith(gtx, &v.closeBtn, "overview:close", kit.ButtonPlain, kit.ButtonSmall, func(ink kit.Colour) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonSmall), ink, "Close").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !key || u.OverviewInside() {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, "esc") })
					}),
				)
			}
		})
	})
}

func (v *OverviewView) OpenFirstWaiting(u *WindowView) {
	if len(v.deckNow) == 0 {
		return
	}
	u.CountUse(func(c *reportpb.Usage) { c.Agents.NextThatNeedsYou++ })
	v.Open(u, v.deckNow[0].PaneID)
}

func (u *WindowView) ovHintPx(gtx layout.Context) int {
	if u.Look().Hints {
		return 0
	}
	return gtx.Dp(OvHintH)
}

type ovHint struct {
	keys, Does, Id string
	strong         bool
	run            func()
}

func (v *OverviewView) hintLine(u *WindowView, gtx layout.Context) {
	v.Hints = v.Hints[:0]
	switch {
	case u.OverviewInside():
		v.Hints = v.Deck.hints(u, v, v.Hints)
	case u.PanelInOverview():
		v.Hints = v.Board.panelHints(u, v.Hints)
	case v.Look.open():
		v.Hints = append(v.Hints,
			ovHint{keys: "space", Does: "Close", Id: "look-close", run: func() { v.Look.close() }},
			ovHint{keys: "return", Does: "Open the card", Id: "look-open", run: func() { v.Look.openCard(u, v) }})
	default:
		v.Hints = v.Board.hints(u, v, v.Hints)
	}
	kit.FillRect(gtx, gtx.Constraints.Max, theme.Surface)
	kit.FillRect(gtx, image.Pt(gtx.Constraints.Max.X, 1), theme.Border)
	if v.hintBtns == nil {
		v.hintBtns = map[string]*widget.Clickable{}
	}
	children := make([]layout.FlexChild, 0, 2*len(v.Hints))
	v.hintRooms(u, gtx)
	for i := range v.Hints {
		h := &v.Hints[i]
		c, ok := v.hintBtns[h.Id]
		if !ok {
			c = &widget.Clickable{}
			v.hintBtns[h.Id] = c
		}
		if c.Clicked(gtx) && h.run != nil {
			h.run()
		}
		if v.HintRoom[i] < 0 {
			continue
		}
		if len(children) > 0 {
			children = append(children, kit.Hspace(26))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ink, f := theme.TextDim, theme.FontUI
			if h.strong {
				ink, f = theme.Text, theme.FontUIMedium
			}
			return u.QuietControl(gtx, c, "overview-hint:"+h.Id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, h.keys) }),
					kit.Hspace(7),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(f, theme.TextSizeNote, ink, h.Does)
						l.MaxLines = 1
						gtx.Constraints.Max.X = max(min(gtx.Constraints.Max.X, v.HintRoom[i]), 0)
						return l.Layout(gtx)
					}),
				)
			})
		}))
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X -= gtx.Dp(40)
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

const ovHintKeyRoom unit.Dp = 60

func (v *OverviewView) hintRooms(u *WindowView, gtx layout.Context) {
	n := len(v.Hints)
	v.HintRoom = slices.Grow(v.HintRoom[:0], n)[:n]
	if n == 0 {
		return
	}
	line := gtx.Constraints.Max.X - gtx.Dp(40)
	gap, keyPad := gtx.Dp(26), gtx.Dp(12+7)
	need := func(i int) int {
		h := &v.Hints[i]
		return v.Board.Width(u, gtx, false, theme.TextSizeSmall, h.keys) + keyPad + v.Board.Width(u, gtx, false, theme.TextSizeNote, h.Does)
	}
	total, kept := 0, n
	for i := range v.Hints {
		total += need(i)
		v.HintRoom[i] = v.Board.Width(u, gtx, false, theme.TextSizeNote, v.Hints[i].Does)
	}
	total += (n - 1) * gap
	for i := n - 2; i >= 0 && total > line; i-- {
		if v.Hints[i].strong {
			continue
		}
		total -= need(i) + gap
		v.HintRoom[i], kept = -1, kept-1
	}
	if total <= line {
		return
	}
	room := line - (kept-1)*gap - kept*gtx.Dp(ovHintKeyRoom)
	left := kept
	for i := range v.HintRoom {
		if v.HintRoom[i] >= 0 {
			v.HintRoom[i] = -2
		}
	}
	for left > 0 {
		share, fixed := room/left, false
		for i := range v.Hints {
			if v.HintRoom[i] != -2 {
				continue
			}
			if w := v.Board.Width(u, gtx, false, theme.TextSizeNote, v.Hints[i].Does); w <= share {
				v.HintRoom[i], room, left, fixed = w, room-w, left-1, true
			}
		}
		if !fixed {
			for i := range v.HintRoom {
				if v.HintRoom[i] == -2 {
					v.HintRoom[i] = max(share, 0)
				}
			}
			break
		}
	}
}

func keyWord(chord string) string { return ovKeyWords.Replace(chord) }

var ovKeyWords = strings.NewReplacer("Esc", "esc", "↩", "return", "Tab", "tab", "Space", "space")

func (u *WindowView) RunOverviewAction(a keymap.Action) bool {
	v := &u.Overview
	switch a {
	case keymap.OverviewStepIn:
		if !u.OverviewInside() {
			v.Board.openSelected(u, v)
		} else {
			u.ReplyTakesReturn()
		}
	case keymap.OverviewStepOut:
		if u.OverviewInside() {
			v.putBack(u)
		} else {
			u.CloseOverview()
		}
	case keymap.OverviewPutDown:
		if u.OverviewInside() {
			v.fold(u)
		}
	case keymap.OverviewOpenTab:
		v.openTab(u, v.target(u))
	case keymap.OverviewHide:
		v.Board.hide(u, v.target(u))
	case keymap.OverviewClose:
		v.closeAgent(u, v.target(u))
	case keymap.OverviewNext, keymap.OverviewNextPrefix, keymap.NextBlocked:
		if a == keymap.NextBlocked {
			u.CountUse(func(c *reportpb.Usage) { c.Agents.NextThatNeedsYou++ })
		}
		if !u.OverviewInside() {
			v.stack.pickUp(u, v)
			break
		}
		v.Deck.next(u, v)
	case keymap.OverviewPrevious, keymap.OverviewPreviousPrefix, keymap.PreviousBlocked:
		v.Deck.back(u, v)
	case keymap.NewTab:
		u.OpenOverviewNewTab()
	case keymap.OverviewDone:
		v.Deck.done(u, v)
	case keymap.OverviewDoneAll:
		v.doneWithAllFinished(u)
	case keymap.OverviewResumeAll:
		v.resumeAll(u)
	case keymap.OverviewQuickLook:
		switch f := u.OverviewFilter(); {
		case u.OverviewInside():
		case f.Active():
			f.TypeText(" ")
		default:
			v.Look.toggle(u, v, u.State().Overview.Selected)
		}
	case keymap.OverviewUndo:
		v.Undo.undo(u)
	case keymap.OverviewPin:
		v.Balloons.pinNewest(u, v)
	case keymap.OverviewRecent:
		u.OpenOverviewRecent()
	case keymap.OverviewFilter:
		if !u.OverviewInside() {
			u.OverviewFilter().Show()
		}
	case keymap.OverviewZoomIn:
		v.Board.zoomBy(u, 1)
	case keymap.OverviewZoomOut:
		v.Board.zoomBy(u, -1)
	case keymap.OverviewZoomReset:
		v.Board.actualSize(u)
	case keymap.OverviewView:
		v.CycleView(u)
	default:
		return false
	}
	return true
}

func OverviewKeeps(a keymap.Action) bool {
	switch a {
	case keymap.ToggleOverview, keymap.ToggleSpaces, keymap.ToggleAgents, keymap.ToggleCommit, keymap.TogglePullRequests,
		keymap.ToggleFiles, keymap.ToggleCompose, keymap.ToggleConcierge, keymap.HideActiveTool, keymap.FindAction, keymap.SearchEverywhere, keymap.NewTab, keymap.NewWorktree, keymap.Settings,
		keymap.NotificationHistory, keymap.MuteNotifications, keymap.DismissAllNotifications, keymap.ZoomInterfaceIn, keymap.ZoomInterfaceOut, keymap.ZoomInterfaceReset,
		keymap.OverviewUndo, keymap.NavigateBack, keymap.NavigateForward,
		keymap.RecentTabs:
		return true
	}
	for _, info := range keymap.Actions {
		if info.ID == a {
			return info.Scope == keymap.Overview || info.Scope == keymap.Terminal
		}
	}
	return false
}

func (v *OverviewView) target(u *WindowView) core.ID {
	if id := u.State().InFront(); id != "" {
		return id
	}
	return u.State().Overview.Selected
}

func (v *OverviewView) Open(u *WindowView, id core.ID) {
	if id == "" {
		return
	}
	if u.State().InFront() != id {
		u.CountUse(func(c *reportpb.Usage) { c.Overview.CardOpened++ })
	}
	if !u.State().Overview.Open {
		v.Deck.wanted = id
		u.ToggleOverview()
		return
	}
	v.Look.close()
	v.fromPanel = ""
	u.SetFocusArea(uiview.AreaOverview)
	if u.State().InFront() != id {
		name := "Open"
		if s, ok := v.ShownOf(id); ok {
			name = fmt.Sprintf("Open %q", s.Title)
		}
		v.Undo.push(u, name, core.RestoreDeck{Deck: u.State().Overview.Deck})
	}
	v.Deck.moved(u, v, id, ovByHand)
	from := v.cardPlace(u, id)
	if r, ok := v.Balloons.rectOf(id); ok {
		from = r
	}
	if front := u.State().InFront(); front != "" && front != id {
		v.Motion.fly(front, v.Deck.CardR, v.pileRect(), OvStepFor, false, u.Now())
	}
	v.Motion.ComeFrom(from, OvArriveFor, 0)
	u.Sink().Push(core.DeckOpen{PaneID: id})
}

func (v *OverviewView) TileRectOf(id core.ID) image.Rectangle {
	i, ok := v.Board.Find(id)
	if !ok {
		return image.Rectangle{}
	}
	return v.Board.Shown[i].Rect.Sub(v.Board.scroll).Add(v.area.Min)
}

func (v *OverviewView) pileRect() image.Rectangle { return v.Deck.pileR }

func (v *OverviewView) stackRect() image.Rectangle {
	if v.stack.rect.Empty() {
		return image.Rectangle{}
	}
	return v.stack.rect.Add(v.area.Min)
}

func (v *OverviewView) fold(u *WindowView) {
	front := u.State().InFront()
	v.Arrival.Touch(u.Now())
	if v.Deck.pausing(front) {
		defer v.Deck.dropPause(u)
	}
	v.Undo.push(u, "Put the Cards Down", core.RestoreDeck{Deck: u.State().Overview.Deck})
	v.toBoard(u, front)
	if _, waits := deckCard(v.deckNow, front); !waits && front != core.CallerConcierge {
		v.Motion.fly(front, v.Deck.CardR, v.TileRectOf(front), OvStepFor, false, u.Now())
		u.Sink().Push(core.DeckFold{})
		return
	}
	to := v.stackRect()
	if to.Empty() {
		to = v.Deck.stackR
	}
	v.Motion.fly(front, v.Deck.CardR, to, OvStepFor, false, u.Now())
	u.Sink().Push(core.DeckFold{})
	v.Board.selectStack(u)
}

func (v *OverviewView) toBoard(u *WindowView, front core.ID) {
	switch {
	case v.fromPanel == front && v.fromPanel != "":
		v.fromPanel = ""
		if u.OverviewPanelShown() {
			u.SetFocusArea(uiview.AreaAgents)
		}
	case u.DockHasKeys():
		u.SetFocusArea(uiview.AreaOverview)
		u.SetLeaveField(u.InField())
	}
}

func (v *OverviewView) putBack(u *WindowView) {
	front := u.State().InFront()
	if front == "" {
		return
	}
	if v.Deck.pausing(front) {
		v.Deck.endPause(u, v)
		return
	}
	if _, waits := deckCard(v.deckNow, front); !waits {
		v.fold(u)
		return
	}
	if g, _ := v.Arrival.Guarding(front, u.Now()); g {
		v.Arrival.HeldAt = u.Now()
		return
	}
	v.Arrival.Touch(u.Now())
	name := string(front)
	if s, ok := v.ShownOf(front); ok {
		name = s.Title
	}
	v.Undo.push(u, fmt.Sprintf("Back to Board on %q", name), core.RestoreDeck{Deck: u.State().Overview.Deck})
	u.notePlaceDid(front, "you put it back with Back to Board")
	to := v.TileRectOf(front)
	if to.Empty() {
		to = v.Deck.CardR.Inset(v.Deck.CardR.Dx() / 16)
	}
	v.Motion.fly(front, v.Deck.CardR, to, OvLeaveFor, false, u.Now())
	if !v.Deck.expectNext(u, v, front) {
		v.toBoard(u, front)
		if front != core.CallerConcierge {
			v.Board.settleOn(u, front)
		}
	}
	u.Sink().Push(core.DeckPutBack{PaneID: front})
}

func (v *OverviewView) openTab(u *WindowView, id core.ID) {
	if id == "" || id == core.CallerConcierge {
		return
	}
	if _, _, p, ok := u.State().Pane(id); ok {
		if ag, ok := u.State().AgentForPane(p.ID); ok {
			u.CountUse(func(c *reportpb.Usage) { c.Overview.CardTabOpened++ })
			u.LeaveForTab(core.FocusAgent{ID: ag.ID})
			return
		}
	}
	if tab, ok := u.State().TabOfPane(id); ok {
		u.CountUse(func(c *reportpb.Usage) { c.Overview.CardTabOpened++ })
		u.LeaveForTab(core.SelectTab{ID: tab.ID})
	}
}

func (v *OverviewView) resumeAll(u *WindowView) {
	u.Sink().Push(core.ResumeInterrupted{})
}

func (v *OverviewView) closeAgent(u *WindowView, id core.ID) {
	if id == "" || id == core.CallerConcierge {
		return
	}
	tab, ok := u.State().TabOfPane(id)
	if !ok {
		return
	}
	name := id
	if s, ok := v.ShownOf(id); ok {
		name = core.ID(s.Title)
	}
	digits := append([]core.OverviewDigit(nil), u.State().Overview.Digits...)
	deck := u.State().Overview.Deck
	back := []core.Command{core.ReopenTab{ID: tab.ID}, core.RestoreDigits{Digits: digits}, core.RestoreDeck{Deck: deck}}
	v.Undo.push(u, fmt.Sprintf("Close %q", string(name)), back...)
	if u.State().InFront() == id {
		u.Sink().Push(core.DeckLeave{PaneID: id})
	}
	u.CloseTab(tab)
}

func (v *OverviewView) doneWithAllFinished(u *WindowView) {
	var results []core.AgentResult
	for _, c := range v.deckNow {
		if c.Turn.Kind != core.TurnResult {
			continue
		}
		if r, ok := u.State().ResultOf(c.AgentID); ok {
			results = append(results, r)
		}
	}
	if len(results) == 0 {
		return
	}
	v.Undo.push(u, fmt.Sprintf("Done With All Finished (%d)", len(results)),
		core.RestoreResults{Results: results}, core.RestoreDeck{Deck: u.State().Overview.Deck})
	u.Sink().Push(core.DoneWithAllFinished{})
	v.Balloons.notice(u, ovBalloonNote{
		title: fmt.Sprintf("Done with %d finished", len(results)),
		text:  "They rest in their places on the board. Asks stay in the stack.",
		undo:  true,
	})
}

func (v *OverviewView) Scopes(u *WindowView) []keymap.Scope {
	out := []keymap.Scope{keymap.Overview}
	_, files := v.FilesWorktree(u)
	if files {
		out = append(out, keymap.Diff)
	}
	if open, card := u.NoteComposer(); v.FrontAsks(u) && !(open && (files || card != "" && card == v.Cur.Card.ID)) {
		out = append(out, keymap.Ship)
	}
	return out
}

func (u *WindowView) OverviewVimLine(e key.Event) bool {
	if !u.OverviewOpen() || !u.VimOn() || e.Modifiers != key.ModAlt || !u.OverviewInside() {
		return false
	}
	switch e.Name {
	case "K":
		u.Overview.Deck.next(u, &u.Overview)
	case "J":
		u.Overview.Deck.back(u, &u.Overview)
	default:
		return false
	}
	return true
}

func (v *OverviewView) Navigate(u *WindowView, e key.Event) bool {
	if u.OverviewInside() {
		return false
	}
	if v.Look.open() {
		return v.Look.key(u, v, e)
	}
	return v.Board.key(u, v, e)
}

func ovNow(u *WindowView) time.Time { return u.Now() }

func (u *WindowView) chipFace(gtx layout.Context, content layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 9, Right: 9, Top: 3, Bottom: 3}.Layout(gtx, content)
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	kit.FillRoundRectAt(gtx, r, theme.SurfaceRaised, gtx.Dp(6))
	u.Strokes.Rrect(gtx, r, gtx.Dp(6), 1, theme.BorderLight)
	call.Add(gtx.Ops)
	return dims
}

func ovMid(gtx layout.Context, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	})
	return layout.Dimensions{Size: size}
}
