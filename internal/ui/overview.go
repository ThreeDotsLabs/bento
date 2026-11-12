package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovBarH       unit.Dp = theme.TitleBarHeight
	ovHintH      unit.Dp = 34
	ovSide       unit.Dp = 36
	ovCardTop    unit.Dp = 76
	ovCardBottom unit.Dp = 14
	ovCardHead   unit.Dp = 44
	ovCardRadius unit.Dp = 14
	ovHeadStep   unit.Dp = 30
	ovHeadIn     unit.Dp = 22
)

type overviewView struct {
	opening, wasOpen                                      bool
	board                                                 ovBoard
	deck                                                  ovDeckView
	arrival                                               ovArrival
	look                                                  ovLook
	stack                                                 ovStack
	balloons                                              ovBalloons
	undo                                                  ovUndo
	menuUndo                                              bool
	motion                                                ovMotion
	area                                                  image.Rectangle
	heldBack                                              map[core.ID]bool
	noticesShown                                          bool
	noticesBtn                                            widget.Clickable
	noticeWords                                           ovNoticeWords
	cur                                                   ovFront
	curID                                                 core.ID
	newer                                                 core.ApprovalCard
	drawing                                               core.ID
	prW                                                   ovPRWidgets
	files                                                 ovFilesW
	cards                                                 ovCardState
	expect                                                ovExpect
	spaceBtn, allSpacesBtn, clockBtn, closeBtn, shellsBtn widget.Clickable
	spaceMenu                                             menu
	match                                                 agentMatcher
	sizeFit, sizeLess, sizeMore                           widget.Clickable
	barEnd                                                int
	barFit                                                ovFit
	barPx, barWords                                       int
	barLead                                               int
	shellsChip                                            image.Rectangle
	deckNow                                               []core.DeckCard
	labels                                                ovLabels
	hints                                                 []ovHint
	hintRoom                                              []int
	hintBtns                                              map[string]*widget.Clickable
	fromPanel                                             core.ID
	tree                                                  ovTree
}

type ovItem struct {
	PaneID, TabID, WorktreeID, SpaceID, AgentID core.ID
	Turn                                        core.Turn
	Waits                                       bool
	For                                         core.WaitKind
	Hidden                                      bool
}

type ovShown struct {
	it     ovItem
	space  *core.Space
	wt     *core.Worktree
	tab    *core.Tab
	pane   *core.Pane
	agent  *core.Agent
	title  string
	marks  agentMarks
	row    int
	rect   image.Rectangle
	gap    bool
	rested bool
	scan   string
}

func (s *ovShown) status() core.Status {
	if s.agent == nil {
		return core.Idle
	}
	if s.it.Turn.Kind == core.TurnAsk {
		return core.Blocked
	}
	return s.agent.Status
}

type ovLabels struct {
	asks, results, working        int
	wait, rest                    string
	failed                        int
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

func (u *UI) overviewOpen() bool { return u.state.Overview.Open }

func (u *UI) overviewInside() bool { return u.state.InFront() != "" }

func (u *UI) overviewFilter() *treeFilter {
	f := u.treeFilterFor(overviewNamesKey)
	f.hint, f.noun = "Find an agent or a shell", "agent or shell"
	return f
}

const overviewNamesKey = "overview-names"

func (u *UI) toggleOverview() {
	if u.overviewOpen() || u.overview.opening {
		u.closeOverview()
		return
	}
	if !u.beta(core.BetaOverview) {
		return
	}
	v := &u.overview
	v.opening = true
	v.board.reveal = true
	u.focusArea = areaOverview
	u.sink.Push(core.SetOverviewOpen{Open: true})
	v.deck.openedAt = u.now
}

func (u *UI) closeOverview() { u.leaveOverview(false) }

func (u *UI) leaveOverview(away bool) {
	v := &u.overview
	v.opening = false
	v.letNoticesGo(u)
	v.leftBehind(u)
	v.look.close()
	u.overviewFilter().close()
	if u.overviewOpen() {
		u.sink.Push(core.SetOverviewOpen{Away: away})
	}
	if u.focusArea == areaOverview {
		u.focusArea = areaPane
	}
	u.focusedTab = ""
}

func (v *overviewView) leftBehind(u *UI) {
	v.tree = ovTree{}
	v.board.wantWorktree = ""
	v.balloons.left(u)
	v.motion.left()
}

func leavesOverview(cmd core.Command) bool {
	switch c := cmd.(type) {
	case core.NewTab:
		return !c.Background
	case core.SelectChange:
		return c.Open
	case core.SelectTab, core.FocusAgent, core.OpenWorktree, core.SelectSpace, core.ReopenTab, core.OpenInSystemEditor, core.OpenInBento,
		core.OpenFile, core.ShowPast,
		core.OpenPR, core.OpenBranchReview, core.OpenPerformance, core.OpenSandboxes, core.OpenComposeLogs, core.OpenShip,
		core.OpenRecent:
		return true
	case core.OpenLink:
		return linkOpensInWindow(c)
	}
	return false
}

func linkOpensInWindow(c core.OpenLink) bool {
	switch c.Kind {
	case core.LinkPath:
		return true
	case core.LinkURL, core.LinkOSC8:
		scheme, _, ok := strings.Cut(c.Target, ":")
		return ok && strings.EqualFold(scheme, "file")
	}
	return false
}

func (u *UI) goToAgent(id core.ID) {
	ag, ok := u.state.Agent(id)
	if !ok {
		return
	}
	if u.overviewOpen() {
		u.overview.open(u, ag.PaneID)
		return
	}
	u.sink.Push(core.FocusAgent{ID: ag.ID})
}

func (u *UI) holdForCard(cmd core.Command) bool {
	if u.toTab || !u.overviewOpen() {
		return false
	}
	var pane core.ID
	switch c := cmd.(type) {
	case core.FocusAgent:
		ag, ok := u.state.Agent(c.ID)
		if !ok {
			return false
		}
		pane = ag.PaneID
	case core.SelectTab:
		p, ok := u.cardOfTab(c.ID)
		if !ok {
			return false
		}
		pane = p
	default:
		return false
	}
	u.overview.open(u, pane)
	return true
}

func (u *UI) leaveForTab(cmd core.Command) {
	u.toTab = true
	defer func() { u.toTab = false }()
	u.sink.Push(cmd)
}

func (u *UI) syncOverview() {
	v := &u.overview
	open := u.overviewOpen()
	if !open && v.wasOpen {
		v.leftBehind(u)
	}
	if open && !v.wasOpen {
		v.deck.openAt = u.now
	}
	if open && !v.wasOpen && !v.opening && u.modal() == "" {
		u.focusArea = areaOverview
	}
	v.wasOpen = open
	if open {
		v.opening = false
	}
	switch {
	case open && u.focusArea == areaAgents && u.overviewInside():
		u.focusArea = areaOverview
		v.deck.focusFor = ""
	case u.dockHasKeys():
	case open && windowOfArea(u.focusArea) != twNone && u.docks.shown(windowOfArea(u.focusArea)):
		u.focusArea = areaOverview
	case open && u.focusArea != areaOverview && u.modal() == "":
		u.closeOverview()
	case !open && !v.opening && u.focusArea == areaOverview:
		u.focusArea = areaPane
		u.focusedTab = ""
	}
	if !u.overviewInside() {
		v.deck.focusFor, v.deck.focusWait = "", false
	}
	if !open && !u.navAsked {
		v.cards.byHistory = false
	}
	if !open && len(v.heldBack) > 0 {
		v.letNoticesGo(u)
	}
	if !open && u.pinch != nil {
		u.pinch()
	}
}

func (u *UI) overviewEscape() bool {
	if !u.overviewOpen() && !u.overview.opening {
		return false
	}
	v := &u.overview
	switch f := u.overviewFilter(); {
	case v.board.drag.cancel(), v.board.cancelGutter():
	case u.peeking():
		u.closePeek()
	case u.panelInOverview():
		v.board.toBoard(u)
	case u.dockHasKeys():
		u.focusArea = areaOverview
		u.leaveField = u.inField
		v.deck.focusFor = ""
	case v.look.open():
		v.look.close()
	case f.open:
		f.close()
	case u.overviewInside() && v.frontDecides(u) && u.inField:
		u.leaveField = true
	case v.frontTerminal(u):
		v.deck.focusFor = ""
	case u.overviewInside():
		v.fold(u)
	default:
		u.closeOverview()
	}
	return true
}

func (u *UI) ovResolve(s *ovShown) bool {
	if s.it.PaneID == core.CallerConcierge {
		s.pane, s.title = &conciergePane, "Concierge"
		return true
	}
	p, ok := u.overview.board.placeOf(u, s.it.PaneID)
	if !ok {
		return false
	}
	sp, wt, tab, pane := p.space, p.wt, p.tab, p.pane
	s.space, s.wt, s.tab, s.pane = sp, wt, tab, pane
	s.it.SpaceID, s.it.WorktreeID, s.it.TabID = sp.ID, wt.ID, tab.ID
	s.agent = nil
	if ag := p.agent; ag != nil {
		s.agent = ag
		s.it.AgentID = ag.ID
		s.it.Turn = u.state.TurnOf(ag)
		s.it.Waits = s.it.Turn.Kind == core.TurnAsk && (s.it.Turn.For != core.WaitNone || s.it.Turn.Read)
		s.it.For = s.it.Turn.For
	}
	if s.agent != nil && len(u.state.ShipScans) > 0 {
		s.scan, _ = u.state.AgentScan(*s.agent)
	}
	switch {
	case s.agent != nil:
		s.title = u.agentTitle(s.agent)
	case tab.Title != "" && !isNumber(tab.Title):
		s.title = tab.Title
	case pane.Title != "":
		s.title = pane.Title
	default:
		s.title = "shell"
	}
	return true
}

func (v *overviewView) shownOf(id core.ID) (*ovShown, bool) {
	if id == "" {
		return nil, false
	}
	for i := range v.board.shown {
		if v.board.shown[i].it.PaneID == id && !v.board.shown[i].gap {
			return &v.board.shown[i], true
		}
	}
	for i := range v.deck.extra {
		if v.deck.extra[i].it.PaneID == id {
			return &v.deck.extra[i], true
		}
	}
	return nil, false
}

func (v *overviewView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		gtx.Constraints = layout.Exact(size)
		fillRect(gtx, size, theme.Bg)
		v.followMenuUndo(u)
		v.deckNow = u.state.DeckNow(v.deckNow)
		v.fitBar(u, gtx, size.X)
		v.board.input(u, gtx)
		v.board.build(u, gtx, v, size)
		v.deck.build(u, v)
		v.readFront(u)
		v.follow(u, gtx)
		v.labels.sync(u, v)
		if v.countsWidth(u, gtx) != v.barWords {
			u.wakeAt(gtx.Now)
		}
		if t, ok := nextAgeChange(u.state.Agents, gtx.Now); ok {
			u.wakeAt(t)
		}
		barH, hintH := v.barPx, u.ovHintPx(gtx)
		area := image.Rect(0, barH, size.X, size.Y-hintH)
		v.area = area
		dt := v.motion.tick(gtx.Now)
		func() {
			defer op.Offset(area.Min).Push(gtx.Ops).Pop()
			bgtx := gtx
			bgtx.Constraints = layout.Exact(area.Size())
			if !u.overviewInside() && v.look.open() {
				bgtx = bgtx.Disabled()
			}
			v.board.layout(u, bgtx, v)
			v.stack.layout(u, bgtx, v)
		}()
		v.deck.layout(u, gtx, v, area, dt)
		v.balloons.layout(u, gtx, v, area)
		v.look.layout(u, gtx, v, area)
		v.motion.flyersLayout(u, gtx, v, dt)
		v.notices(u, gtx, area)
		func() {
			gtx := gtx
			gtx.Constraints = layout.Exact(image.Pt(size.X, barH))
			v.bar(u, gtx)
			v.barFit.done()
		}()
		func() {
			if hintH == 0 {
				return
			}
			defer op.Offset(image.Pt(0, size.Y-hintH)).Push(gtx.Ops).Pop()
			gtx := gtx
			gtx.Constraints = layout.Exact(image.Pt(size.X, hintH))
			labelledBox("overview:hints", func(gtx layout.Context) layout.Dimensions {
				v.hintLine(u, gtx)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})(gtx)
		}()
		return layout.Dimensions{Size: size}
	}
}

func (v *overviewView) follow(u *UI, gtx layout.Context) {
	v.expectCard(u)
	v.deck.follow(u, gtx, v)
	v.balloons.follow(u, gtx, v)
	if u.overviewInside() {
		v.followDecision(u, gtx.Now)
	}
}

func (l *ovLabels) sync(u *UI, v *overviewView) {
	asks, results, working, failed := 0, 0, 0, 0
	for _, c := range v.deckNow {
		switch {
		case c.Asks():
			asks++
		case c.Shell():
			failed++
		default:
			results++
		}
	}
	for i := range u.state.Agents {
		if u.state.Agents[i].Status == core.Working && u.state.TurnOf(&u.state.Agents[i]).Kind == core.TurnNone {
			working++
		}
	}
	if (l.wait != "" || l.failN != "") && l.asks == asks && l.results == results && l.working == working && l.failed == failed {
		return
	}
	l.asks, l.results, l.working, l.failed = asks, results, working, failed
	l.failN, l.failTip = "", ""
	if failed > 0 {
		l.failN = strconv.Itoa(failed) + " failed"
		l.failTip = "1 shell command failed: its card waits in the deck"
		if failed > 1 {
			l.failTip = l.failN + " shell commands: their cards wait in the deck"
		}
	}
	switch n := asks + results; {
	case len(u.state.Agents) == 0:
		l.wait = "No agents"
	case n == 0 && failed > 0:
		l.wait = ""
	case n == 0:
		l.wait = "Nothing waits for you"
	case n == 1:
		l.wait = "1 waits for you"
	default:
		l.wait = fmt.Sprintf("%d wait for you", n)
	}
	var parts []string
	if asks > 0 && results > 0 {
		parts = append(parts, fmt.Sprintf("%d ask", asks), fmt.Sprintf("%d finished", results))
	}
	if working > 0 {
		parts = append(parts, fmt.Sprintf("%d working", working))
	}
	l.rest = ""
	if len(parts) > 0 {
		l.rest = " · " + strings.Join(parts, " · ")
	}
}

func (l *ovLabels) waitInk() colour {
	switch {
	case l.asks > 0:
		return theme.StatusColor(core.Blocked)
	case l.results > 0:
		return theme.StatusColor(core.Done)
	}
	return theme.TextDim
}

func (v *overviewView) bar(u *UI, gtx layout.Context) layout.Dimensions {
	f, fit := u.overviewFilter(), &v.barFit
	if v.clockBtn.Clicked(gtx) {
		u.openOverviewRecent()
	}
	if v.closeBtn.Clicked(gtx) {
		u.closeOverview()
	}
	v.spaceBtn.Clicked(gtx)
	if v.allSpacesBtn.Clicked(gtx) {
		v.showSpace(u, "", "Show All Spaces")
	}
	space := v.spaceName(u)
	spaceWords := "Space: " + space + " ▾"
	if fit.compact {
		spaceWords = space + " ▾"
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			v.barLead = gtx.Dp(16)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					dims := u.withBetaMark(core.BetaOverview, u.area("toolwindow:overview", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Overview").Layout))(gtx)
					v.barLead += dims.Size.X + gtx.Dp(14)
					return dims
				}),
				fit.space(14),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					dims := v.spaceMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.quietControl(gtx, &v.spaceBtn, "overview:space", u.label(theme.FontUI, theme.TextSize, theme.TextDim, spaceWords).Layout)
					}, func() []menuItem { return v.spacesMenu(u) })
					v.barLead += dims.Size.X
					return dims
				}),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					if u.state.Overview.Space == "" {
						return layout.Dimensions{}
					}
					dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &v.allSpacesBtn, "overview:all-spaces", "All Spaces")
					})
					v.barLead += dims.Size.X
					return dims
				}),
				fit.rigid(func(gtx layout.Context) layout.Dimensions { return v.shellsToggle(u, gtx, space) }),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					if len(v.board.hidden) == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.board.hiddenMenuOf(u, gtx) })
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if !f.open {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
					}
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Dp(340), gtx.Constraints.Max.X)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						count := ""
						if f.active() {
							count = filterCount(v.board.found, v.board.tiles(), "tiles")
						}
						return u.layoutTreeFilter(gtx, f, "overview", areaOverview, count, f.active() && v.board.found == 0)
					})
				}),
				fit.rigid(func(gtx layout.Context) layout.Dimensions { return v.noticesBell(u, gtx) }),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "overview:recent", "Recent", keymap.OverviewRecent, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.clockBtn, "overview:recent", u.icons.history, u.overviewRecentOpen(), 28)
					})
				}),
				fit.space(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if fit.two {
						return layout.Dimensions{}
					}
					return v.counts(u, gtx, gtx.Constraints.Max.X-v.endRoom(gtx))
				}),
				fit.space(14),
				fit.rigid(func(gtx layout.Context) layout.Dimensions {
					dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sizeControl(u, gtx, !fit.compact) }),
						hspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.closeButton(u, gtx, !fit.compact) }),
					)
					v.barEnd = dims.Size.X
					return dims
				}),
			)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hbar(gtx, ovBarH-1, theme.Surface, row)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !fit.two {
				return layout.Dimensions{}
			}
			return hbar(gtx, ovRow2, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 16, Right: 12, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.counts(u, gtx, gtx.Constraints.Max.X)
				})
			})
		}),
		layout.Rigid(hline(theme.Border)),
	)
}

func (v *overviewView) spaceName(u *UI) string {
	if sp, ok := u.state.Space(u.state.Overview.Space); ok {
		return sp.Name
	}
	return "all spaces"
}

func (v *overviewView) fitBar(u *UI, gtx layout.Context, width int) {
	space := v.spaceName(u)
	note := func(f font.Font, size unit.Sp, text string) int { return v.board.widthIn(u, gtx, f, size, text) }
	drop := note(theme.FontUI, theme.TextSize, "Space: "+space+" ▾") - note(theme.FontUI, theme.TextSize, space+" ▾") +
		gtx.Dp(6+4) + note(theme.FontUIMedium, theme.TextSizeNote, "Size") +
		gtx.Dp(7+12) + note(theme.FontUI, theme.TextSizeSmall, "esc")
	v.barWords = v.countsWidth(u, gtx)
	first := v.barFit.fixed == 0
	if v.barFit.decide(width-gtx.Dp(16+12), v.barWords, drop) || first {
		u.wakeAt(gtx.Now)
	}
	v.barPx = v.barFit.height(gtx, ovBarH)
}

func (v *overviewView) countsWidth(u *UI, gtx layout.Context) int {
	l := &v.labels
	sep := ""
	if l.wait != "" && l.failN != "" {
		sep = " · "
	}
	return v.board.width(u, gtx, false, theme.TextSize, l.wait+sep+l.failN+l.rest)
}

func (v *overviewView) endRoom(gtx layout.Context) int {
	end := v.barEnd
	if end == 0 {
		end = gtx.Dp(280)
	}
	return end + gtx.Dp(14)
}

func (v *overviewView) counts(u *UI, gtx layout.Context, room int) layout.Dimensions {
	l, b := &v.labels, &v.board
	wait, rest, sep := l.wait, l.rest, ""
	if wait == "" {
		wait, rest = strings.TrimPrefix(rest, " · "), ""
	}
	if wait != "" && l.failN != "" {
		sep = " · "
	}
	if b.width(u, gtx, false, theme.TextSize, wait+sep+l.failN+rest) > room {
		rest = ""
	}
	return u.area("overview:counts:"+l.wait+l.rest, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(room, 0)
		first := u.label(theme.FontUIMedium, theme.TextSize, l.waitInk(), wait)
		first.MaxLines = 1
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(first.Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, rest).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.failN == "" {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, sep).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.textTip(gtx, "overview:counts-failed", l.failTip, u.area("overview:counts-failed:"+l.failN, u.label(theme.FontUIMedium, theme.TextSize, theme.PRClosed, l.failN).Layout))
					}),
				)
			}),
		)
	})(gtx)
}

func (v *overviewView) sizeControl(u *UI, gtx layout.Context, word bool) layout.Dimensions {
	o, b, l := &u.state.Overview, &v.board, &v.labels
	if v.sizeFit.Clicked(gtx) {
		b.setSize(u, sizePct(o), !o.Fit)
	}
	if v.sizeLess.Clicked(gtx) {
		b.zoomBy(u, -1)
	}
	if v.sizeMore.Clicked(gtx) {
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
	dims := u.area("overview:size", func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !word {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 6, Right: 4}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "Size").Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.tipWith(gtx, "overview:size:fit", "Tiles fill the board", "", tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return v.sizeButton(u, gtx, &v.sizeFit, "overview:size:fit", "Fit", o.Fit)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 4, Right: 4}.Layout(gtx, vrule(theme.BorderLight, 14))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "overview:size:smaller", "Smaller tiles and text", keymap.OverviewZoomOut, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return v.sizeButton(u, gtx, &v.sizeLess, "overview:size:smaller", "−", false)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "overview:size:pct", "A tile and its text: 100% is a quarter of the board, 200% all of it", keymap.OverviewZoomReset, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(38)
						return layout.Center.Layout(gtx, u.area("overview:size:"+l.size, u.label(theme.FontUIMedium, theme.TextSizeNote, ink, l.size).Layout))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "overview:size:larger", "Larger tiles and text", keymap.OverviewZoomIn, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return v.sizeButton(u, gtx, &v.sizeMore, "overview:size:larger", "+", false)
					})
				}),
			)
		})
	})(gtx)
	call := m.Stop()
	u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(6), 1, theme.BorderLight)
	call.Add(gtx.Ops)
	return dims
}

func (v *overviewView) sizeButton(u *UI, gtx layout.Context, c *widget.Clickable, id, word string, on bool) layout.Dimensions {
	return u.ringed(gtx, c, gtx.Dp(4), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(on).Add(gtx.Ops)
			m := op.Record(gtx.Ops)
			dims := layout.Inset{Left: 8, Right: 8, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(10)
				return layout.Center.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, word).Layout)
			})
			call := m.Stop()
			if held, over := u.held(c, id), c.Hovered(); on || held || over {
				fillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, toolFill(on, held), gtx.Dp(4))
			}
			call.Add(gtx.Ops)
			return dims
		}))
	})
}

func (v *overviewView) shellsToggle(u *UI, gtx layout.Context, space string) layout.Dimensions {
	b, l, o := &v.board, &v.labels, &u.state.Overview
	if v.shellsBtn.Clicked(gtx) {
		name := "Show Shells"
		if o.Shells {
			name = "Hide Shells"
		}
		v.undo.push(u, name, core.SetOverviewShells{Show: o.Shells})
		u.sink.Push(core.SetOverviewShells{Show: !o.Shells})
		o.Shells = !o.Shells
	}
	v.shellsChip = image.Rectangle{}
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
		dims := u.tipWith(gtx, "overview:shells", l.shellsTip, "", tipBelow, func(gtx layout.Context) layout.Dimensions {
			c := &v.shellsBtn
			return u.ringed(gtx, c, gtx.Dp(6), func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, labelled(l.shellsID, func(gtx layout.Context) layout.Dimensions {
					semantic.SelectedOp(on).Add(gtx.Ops)
					ink := theme.TextDim
					if on {
						ink = theme.Accent
					}
					m := op.Record(gtx.Ops)
					dims := layout.Inset{Left: 8, Right: 9, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return promptGlyph(u, gtx, 12, ink) }),
							hspace(5),
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, ink, "Shells").Layout),
							hspace(5),
							layout.Rigid(u.area(l.shellsCountID, u.label(theme.FontUI, theme.TextSizeNote, ink, l.shellsN).Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if l.shellsFailN == "" {
									return layout.Dimensions{}
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, ink, " · ").Layout),
									layout.Rigid(u.area("overview:shells-failed:"+l.shellsFailN, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.PRClosed, l.shellsFailN).Layout)),
								)
							}),
						)
					})
					call := m.Stop()
					r := image.Rectangle{Max: dims.Size}
					if held, over := u.held(c, l.shellsID), c.Hovered(); on || held || over {
						fillRoundRectAt(gtx, r, toolFill(on, held), gtx.Dp(6))
					}
					u.strokes.rrect(gtx, r, gtx.Dp(6), 1, theme.BorderLight)
					call.Add(gtx.Ops)
					return dims
				}))
			})
		})
		at := image.Pt(v.barLead+gtx.Dp(10), (gtx.Dp(ovBarH-1)-dims.Size.Y)/2)
		v.shellsChip = image.Rectangle{Min: at, Max: at.Add(dims.Size)}
		return dims
	})
}

func (v *overviewView) closeButton(u *UI, gtx layout.Context, key bool) layout.Dimensions {
	return u.actionTip(gtx, "overview:close", "Close the Overview", keymap.ToggleOverview, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		return u.buttonWith(gtx, &v.closeBtn, "overview:close", buttonPlain, buttonSmall, func(ink colour) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIMedium, buttonText(buttonSmall), ink, "Close").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !key || u.overviewInside() {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, "esc") })
					}),
				)
			}
		})
	})
}

func (v *overviewView) openFirstWaiting(u *UI) {
	if len(v.deckNow) == 0 {
		return
	}
	v.open(u, v.deckNow[0].PaneID)
}

func (v *overviewView) spacesMenu(u *UI) []menuItem {
	items := []menuItem{{id: "overview-space-all", label: "All Spaces", ticked: u.state.Overview.Space == "", action: func() {
		v.showSpace(u, "", "Show All Spaces")
	}}, separator()}
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		items = append(items, menuItem{id: "overview-space:" + sp.Name, label: sp.Name, ticked: u.state.Overview.Space == sp.ID, action: func() {
			v.showSpace(u, sp.ID, "Show Only "+sp.Name)
		}})
	}
	return items
}

func (v *overviewView) showSpace(u *UI, id core.ID, name string) {
	v.board.wantWorktree = ""
	if was := u.state.Overview.Space; was != id {
		v.undo.push(u, name, core.SetOverviewSpace{SpaceID: was})
	}
	u.sink.Push(core.SetOverviewSpace{SpaceID: id})
}

func (u *UI) ovHintPx(gtx layout.Context) int {
	if u.look.Hints {
		return 0
	}
	return gtx.Dp(ovHintH)
}

type ovHint struct {
	keys, does, id string
	strong         bool
	run            func()
}

func (v *overviewView) hintLine(u *UI, gtx layout.Context) {
	v.hints = v.hints[:0]
	switch {
	case u.overviewInside():
		v.hints = v.deck.hints(u, v, v.hints)
	case u.panelInOverview():
		v.hints = v.board.panelHints(u, v.hints)
	case v.look.open():
		v.hints = append(v.hints,
			ovHint{keys: "space", does: "Close", id: "look-close", run: func() { v.look.close() }},
			ovHint{keys: "return", does: "Open the card", id: "look-open", run: func() { v.look.openCard(u, v) }})
	default:
		v.hints = v.board.hints(u, v, v.hints)
	}
	fillRect(gtx, gtx.Constraints.Max, theme.Surface)
	fillRect(gtx, image.Pt(gtx.Constraints.Max.X, 1), theme.Border)
	if v.hintBtns == nil {
		v.hintBtns = map[string]*widget.Clickable{}
	}
	children := make([]layout.FlexChild, 0, 2*len(v.hints))
	v.hintRooms(u, gtx)
	for i := range v.hints {
		h := &v.hints[i]
		c, ok := v.hintBtns[h.id]
		if !ok {
			c = &widget.Clickable{}
			v.hintBtns[h.id] = c
		}
		if c.Clicked(gtx) && h.run != nil {
			h.run()
		}
		if v.hintRoom[i] < 0 {
			continue
		}
		if len(children) > 0 {
			children = append(children, hspace(26))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ink, f := theme.TextDim, theme.FontUI
			if h.strong {
				ink, f = theme.Text, theme.FontUIMedium
			}
			return u.quietControl(gtx, c, "overview-hint:"+h.id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, h.keys) }),
					hspace(7),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(f, theme.TextSizeNote, ink, h.does)
						l.MaxLines = 1
						gtx.Constraints.Max.X = max(min(gtx.Constraints.Max.X, v.hintRoom[i]), 0)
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

func (v *overviewView) hintRooms(u *UI, gtx layout.Context) {
	n := len(v.hints)
	v.hintRoom = slices.Grow(v.hintRoom[:0], n)[:n]
	if n == 0 {
		return
	}
	line := gtx.Constraints.Max.X - gtx.Dp(40)
	gap, keyPad := gtx.Dp(26), gtx.Dp(12+7)
	need := func(i int) int {
		h := &v.hints[i]
		return v.board.width(u, gtx, false, theme.TextSizeSmall, h.keys) + keyPad + v.board.width(u, gtx, false, theme.TextSizeNote, h.does)
	}
	total, kept := 0, n
	for i := range v.hints {
		total += need(i)
		v.hintRoom[i] = v.board.width(u, gtx, false, theme.TextSizeNote, v.hints[i].does)
	}
	total += (n - 1) * gap
	for i := n - 2; i >= 0 && total > line; i-- {
		if v.hints[i].strong {
			continue
		}
		total -= need(i) + gap
		v.hintRoom[i], kept = -1, kept-1
	}
	if total <= line {
		return
	}
	room := line - (kept-1)*gap - kept*gtx.Dp(ovHintKeyRoom)
	left := kept
	for i := range v.hintRoom {
		if v.hintRoom[i] >= 0 {
			v.hintRoom[i] = -2
		}
	}
	for left > 0 {
		share, fixed := room/left, false
		for i := range v.hints {
			if v.hintRoom[i] != -2 {
				continue
			}
			if w := v.board.width(u, gtx, false, theme.TextSizeNote, v.hints[i].does); w <= share {
				v.hintRoom[i], room, left, fixed = w, room-w, left-1, true
			}
		}
		if !fixed {
			for i := range v.hintRoom {
				if v.hintRoom[i] == -2 {
					v.hintRoom[i] = max(share, 0)
				}
			}
			break
		}
	}
}

func keyWord(chord string) string { return ovKeyWords.Replace(chord) }

var ovKeyWords = strings.NewReplacer("Esc", "esc", "↩", "return", "Tab", "tab", "Space", "space")

func (u *UI) runOverviewAction(a keymap.Action) bool {
	v := &u.overview
	switch a {
	case keymap.OverviewStepIn:
		if !u.overviewInside() {
			v.board.openSelected(u, v)
		} else {
			u.replyTakesReturn()
		}
	case keymap.OverviewStepOut:
		if u.overviewInside() {
			v.fold(u)
		} else {
			u.closeOverview()
		}
	case keymap.OverviewOpenTab:
		v.openTab(u, v.target(u))
	case keymap.OverviewHide:
		v.board.hide(u, v.target(u))
	case keymap.OverviewClose:
		v.closeAgent(u, v.target(u))
	case keymap.OverviewNext, keymap.OverviewNextPrefix, keymap.NextBlocked:
		if !u.overviewInside() {
			v.stack.pickUp(u, v)
			break
		}
		v.deck.next(u, v)
	case keymap.OverviewPrevious, keymap.OverviewPreviousPrefix, keymap.PreviousBlocked:
		v.deck.back(u, v)
	case keymap.NewTab:
		u.openOverviewNewTab()
	case keymap.OverviewDone:
		v.deck.done(u, v)
	case keymap.OverviewDoneAll:
		v.doneWithAllFinished(u)
	case keymap.OverviewResumeAll:
		u.sink.Push(core.ResumeInterrupted{})
	case keymap.OverviewQuickLook:
		switch f := u.overviewFilter(); {
		case u.overviewInside():
		case f.active():
			f.typeText(" ")
		default:
			v.look.toggle(u, v, u.state.Overview.Selected)
		}
	case keymap.OverviewUndo:
		v.undo.undo(u)
	case keymap.OverviewPin:
		v.balloons.pinNewest(u, v)
	case keymap.OverviewRecent:
		u.openOverviewRecent()
	case keymap.OverviewFilter:
		if !u.overviewInside() {
			u.overviewFilter().show()
		}
	case keymap.OverviewZoomIn:
		v.board.zoomBy(u, 1)
	case keymap.OverviewZoomOut:
		v.board.zoomBy(u, -1)
	case keymap.OverviewZoomReset:
		v.board.actualSize(u)
	case keymap.OverviewView:
		v.cycleView(u)
	default:
		return false
	}
	return true
}

func overviewKeeps(a keymap.Action) bool {
	switch a {
	case keymap.ToggleOverview, keymap.ToggleSpaces, keymap.ToggleAgents, keymap.ToggleCommit, keymap.TogglePullRequests,
		keymap.ToggleFiles, keymap.ToggleCompose, keymap.ToggleConcierge, keymap.HideActiveTool, keymap.FindAction, keymap.SearchEverywhere, keymap.NewTab, keymap.Settings,
		keymap.NotificationHistory, keymap.MuteNotifications, keymap.ZoomInterfaceIn, keymap.ZoomInterfaceOut, keymap.ZoomInterfaceReset,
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

func (v *overviewView) target(u *UI) core.ID {
	if id := u.state.InFront(); id != "" {
		return id
	}
	return u.state.Overview.Selected
}

func (v *overviewView) open(u *UI, id core.ID) {
	if id == "" {
		return
	}
	if !u.state.Overview.Open {
		v.deck.wanted = id
		u.toggleOverview()
		return
	}
	v.look.close()
	v.fromPanel = ""
	u.focusArea = areaOverview
	if u.state.InFront() != id {
		name := "Open"
		if s, ok := v.shownOf(id); ok {
			name = fmt.Sprintf("Open %q", s.title)
		}
		v.undo.push(u, name, core.RestoreDeck{Deck: u.state.Overview.Deck})
	}
	v.deck.moved(u, v, id, ovByHand)
	from := v.cardPlace(u, id)
	if r, ok := v.balloons.rectOf(id); ok {
		from = r
	}
	if front := u.state.InFront(); front != "" && front != id {
		v.motion.fly(front, v.deck.cardR, v.pileRect(), ovStepFor, false, u.now)
	}
	v.motion.comeFrom(from, ovArriveFor, 0)
	u.sink.Push(core.DeckOpen{PaneID: id})
}

func (v *overviewView) tileRectOf(id core.ID) image.Rectangle {
	i, ok := v.board.find(id)
	if !ok {
		return image.Rectangle{}
	}
	return v.board.shown[i].rect.Sub(v.board.scroll).Add(v.area.Min)
}

func (v *overviewView) pileRect() image.Rectangle { return v.deck.pileR }

func (v *overviewView) stackRect() image.Rectangle {
	if v.stack.rect.Empty() {
		return image.Rectangle{}
	}
	return v.stack.rect.Add(v.area.Min)
}

func (v *overviewView) fold(u *UI) {
	front := u.state.InFront()
	if v.deck.pausing(front) {
		defer v.deck.dropPause(u)
	}
	v.undo.push(u, "Put the Cards Down", core.RestoreDeck{Deck: u.state.Overview.Deck})
	switch {
	case v.fromPanel == front && v.fromPanel != "":
		v.fromPanel = ""
		if u.overviewPanel() != nil {
			u.focusArea = areaAgents
		}
	case u.dockHasKeys():
		u.focusArea = areaOverview
		u.leaveField = u.inField
	}
	if _, waits := deckCard(v.deckNow, front); !waits && front != core.CallerConcierge {
		v.motion.fly(front, v.deck.cardR, v.tileRectOf(front), ovStepFor, false, u.now)
		u.sink.Push(core.DeckFold{})
		return
	}
	to := v.stackRect()
	if to.Empty() {
		to = v.deck.stackR
	}
	v.motion.fly(front, v.deck.cardR, to, ovStepFor, false, u.now)
	u.sink.Push(core.DeckFold{})
	v.board.selectStack(u)
}

func (v *overviewView) openTab(u *UI, id core.ID) {
	if id == "" || id == core.CallerConcierge {
		return
	}
	if _, _, p, ok := u.state.Pane(id); ok {
		if ag, ok := u.state.AgentForPane(p.ID); ok {
			u.leaveForTab(core.FocusAgent{ID: ag.ID})
			return
		}
	}
	if tab, ok := u.state.TabOfPane(id); ok {
		u.leaveForTab(core.SelectTab{ID: tab.ID})
	}
}

func (v *overviewView) closeAgent(u *UI, id core.ID) {
	if id == "" || id == core.CallerConcierge {
		return
	}
	tab, ok := u.state.TabOfPane(id)
	if !ok {
		return
	}
	name := id
	if s, ok := v.shownOf(id); ok {
		name = core.ID(s.title)
	}
	digits := append([]core.OverviewDigit(nil), u.state.Overview.Digits...)
	deck := u.state.Overview.Deck
	back := []core.Command{core.ReopenTab{ID: tab.ID}, core.RestoreDigits{Digits: digits}, core.RestoreDeck{Deck: deck}}
	v.undo.push(u, fmt.Sprintf("Close %q", string(name)), back...)
	if u.state.InFront() == id {
		u.sink.Push(core.DeckLeave{PaneID: id})
	}
	u.closeTab(tab)
}

func (v *overviewView) doneWithAllFinished(u *UI) {
	var results []core.AgentResult
	for _, c := range v.deckNow {
		if c.Turn.Kind != core.TurnResult {
			continue
		}
		if r, ok := u.state.ResultOf(c.AgentID); ok {
			results = append(results, r)
		}
	}
	if len(results) == 0 {
		return
	}
	v.undo.push(u, fmt.Sprintf("Done With All Finished (%d)", len(results)),
		core.RestoreResults{Results: results}, core.RestoreDeck{Deck: u.state.Overview.Deck})
	u.sink.Push(core.DoneWithAllFinished{})
	v.balloons.notice(u, ovBalloonNote{
		title: fmt.Sprintf("Done with %d finished", len(results)),
		text:  "They rest in their places on the board. Asks stay in the stack.",
		undo:  true,
	})
}

func (v *overviewView) scopes(u *UI) []keymap.Scope {
	out := []keymap.Scope{keymap.Overview}
	_, files := v.filesWorktree(u)
	if files {
		out = append(out, keymap.Diff)
	}
	if c := &u.review.composer; v.frontAsks(u) && !(c.open && (files || c.card != "" && c.card == v.cur.card.ID)) {
		out = append(out, keymap.Ship)
	}
	return out
}

func (u *UI) overviewVimLine(e key.Event) bool {
	if !u.overviewOpen() || !u.vimOn() || e.Modifiers != key.ModAlt || !u.overviewInside() {
		return false
	}
	switch e.Name {
	case "K":
		u.overview.deck.next(u, &u.overview)
	case "J":
		u.overview.deck.back(u, &u.overview)
	default:
		return false
	}
	return true
}

func (v *overviewView) navigate(u *UI, e key.Event) bool {
	if u.overviewInside() {
		return false
	}
	if v.look.open() {
		return v.look.key(u, v, e)
	}
	return v.board.key(u, v, e)
}

func ovNow(u *UI) time.Time { return u.now }

func (u *UI) chipFace(gtx layout.Context, content layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 9, Right: 9, Top: 3, Bottom: 3}.Layout(gtx, content)
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	fillRoundRectAt(gtx, r, theme.SurfaceRaised, gtx.Dp(6))
	u.strokes.rrect(gtx, r, gtx.Dp(6), 1, theme.BorderLight)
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
