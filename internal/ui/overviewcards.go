package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ovKind uint8

const (
	ovKindTerminal ovKind = iota
	ovKindShip
	ovKindCard
	ovKindConcierge
	ovKindPR
	ovKindMCP
)

type ovView = string

const (
	ovViewMain     ovView = "main"
	ovViewTerminal ovView = core.ShipViewTerminal
	ovViewReply    ovView = "reply"
)

type ovFront struct {
	kind          ovKind
	card          core.ApprovalCard
	pr            prAfter
	reply, prompt bool
}

func (f ovFront) decides() bool { return f.kind != ovKindTerminal }

var (
	ovTerminalViews  = []ovView{ovViewTerminal}
	ovCardViews      = []ovView{ovViewMain, ovViewTerminal}
	ovReplyCardViews = []ovView{ovViewReply, ovViewMain, ovViewTerminal}
)

func (u *UI) viewsOf(f ovFront) []ovView {
	switch {
	case f.kind == ovKindTerminal:
		return ovTerminalViews
	case f.kind == ovKindShip:
		return u.shipViews(f.card)
	case f.kind == ovKindCard && f.reply:
		return ovReplyCardViews
	}
	return ovCardViews
}

func ovShipView(f ovFront, w ovView) bool {
	return f.kind == ovKindShip && w != ovViewTerminal
}

func (u *UI) frontOf(s *ovShown) ovFront {
	f := u.frontKindOf(s)
	f.reply, f.prompt = replyIn(s, f)
	return f
}

func replyIn(s *ovShown, f ovFront) (reply, prompt bool) {
	if s.agent == nil || !s.agent.Reply().Has() || f.kind != ovKindCard {
		return false, false
	}
	return true, s.agent.Held()
}

func (u *UI) frontKindOf(s *ovShown) ovFront {
	id := s.it.PaneID
	if id == core.CallerConcierge {
		c, _ := u.barCard(core.CallerConcierge)
		if !c.Open() && u.mcpWaitOf(id) != mcpWaitNone {
			return ovFront{kind: ovKindMCP}
		}
		return ovFront{kind: ovKindConcierge, card: c}
	}
	if s.agent == nil || s.it.Waits && s.it.For != core.WaitCard && s.it.For != core.WaitSignIn && s.it.For != core.WaitRead && s.it.For != core.WaitPR && u.mcpWaitOf(id) != mcpWaitPrompt {
		return ovFront{}
	}
	if c, ok := u.barCard(id); ok {
		if c.IsShip() {
			return ovFront{kind: ovKindShip, card: c}
		}
		if c.Open() || u.mcpWaitOf(id) == mcpWaitNone {
			return ovFront{kind: ovKindCard, card: c}
		}
	}
	if u.mcpWaitOf(id) != mcpWaitNone {
		return ovFront{kind: ovKindMCP}
	}
	if p, ok := u.prWaitOf(s.it); ok {
		return ovFront{kind: ovKindPR, pr: p}
	}
	return ovFront{}
}

type ovCardState struct {
	view        ovView
	viewFor     core.ID
	left        map[core.ID]ovView
	byHistory   bool
	held        core.ApprovalCard
	deciding    core.ID
	withdrawnAt time.Time
	replyFocus  core.ID
	viewBtns    [4]widget.Clickable
	viewPtrs    [4]*widget.Clickable
	viewLabels  [4]string
	viewIDs     [4]string
	viewTips    [4]string
	showNewer   widget.Clickable
}

func (v *overviewView) readFront(u *UI) {
	b := &v.cards
	id := u.state.InFront()
	s, ok := v.shownOf(id)
	if id == "" || !ok {
		v.cur, v.curID = ovFront{}, ""
		if u.state.Overview.Open {
			b.byHistory = false
		}
		return
	}
	f := u.frontOf(s)
	v.newer = core.ApprovalCard{}
	switch {
	case f.card.ID != "" && b.held.ID == f.card.ID && f.card.Proposal > b.held.Proposal:
		v.newer, f.card = f.card, b.held
	case f.decides() && f.card.ID != "" || f.kind == ovKindPR:
		b.held = f.card
	case b.held.ID != "" && b.held.Caller == id && (f.kind == ovKindTerminal && !s.it.Waits):
		f.kind, f.card = ovKindShip, b.held
		if !b.held.IsShip() {
			f.kind = ovKindCard
		}
	}
	if b.held.Caller != id {
		b.held = core.ApprovalCard{}
	}
	v.cur, v.curID = f, id
	views := u.viewsOf(f)
	if b.viewFor != id || !slices.Contains(views, b.view) {
		b.view, b.viewFor = views[0], id
		if f.kind == ovKindTerminal {
			b.view = ovViewTerminal
		}
		if first := u.state.ShipFirstView(f.card); f.kind == ovKindShip && f.card.Open() && slices.Contains(views, first) {
			b.view = first
		}
		if f.kind == ovKindShip && !shipTabOpen(f.card) && !f.card.Running() && slices.Contains(views, ovViewTerminal) {
			b.view = ovViewTerminal
		}
		if b.view == ovViewReply && s.agent.Reply().Read {
			b.view = views[1]
		}
		left, ok := b.left[id]
		want := b.byHistory && ok && slices.Contains(views, left)
		b.byHistory = false
		if want {
			b.view = left
		} else if f.kind == ovKindShip && f.card.Open() && f.card.Proposal > 1 && s.wt != nil && u.changedSinceReview(*s.wt, f.card) != "" {
			b.view, v.files.round2 = core.ShipViewChanges, f.card.ID
		}
	}
}

func (v *overviewView) frontView() ovView {
	if v.curID == "" {
		return ovViewTerminal
	}
	return v.cards.view
}

func (v *overviewView) frontTerminal(u *UI) bool {
	return u.overviewInside() && v.frontView() == ovViewTerminal
}

func (v *overviewView) frontDecides(u *UI) bool {
	return u.overviewInside() && v.cur.decides() && v.frontView() != ovViewTerminal
}

func (v *overviewView) frontAsks(u *UI) bool {
	return v.frontDecides(u) && (v.cur.kind == ovKindPR || v.cur.kind == ovKindMCP || v.cur.card.Open())
}

func (v *overviewView) cycleView(u *UI) {
	views := u.viewsOf(v.cur)
	if !u.overviewInside() || len(views) < 2 {
		return
	}
	at := 0
	for i, w := range views {
		if w == v.cards.view {
			at = i
		}
	}
	v.setView(u, views[(at+1)%len(views)])
}

func (v *overviewView) setView(u *UI, w ovView) {
	if v.cards.view == w {
		return
	}
	v.cards.view, v.cards.viewFor = w, v.curID
	if v.cards.left == nil {
		v.cards.left = map[core.ID]ovView{}
	}
	v.cards.left[v.curID] = w
	v.deck.focusFor = ""
	if w == ovViewReply {
		v.cards.replyFocus = v.curID
	}
	u.keyAt = u.now
}

var conciergePane = core.Pane{ID: core.CallerConcierge, Kind: core.PaneConcierge}

func (u *UI) prWaitOf(it ovItem) (prAfter, bool) {
	if it.AgentID == "" || it.WorktreeID == "" || it.For != core.WaitPR {
		return prAfter{}, false
	}
	p, ok := u.prAfterOf(it.WorktreeID)
	if !ok || !p.needs() || p.answered {
		return prAfter{}, false
	}
	return p, true
}

func (u *UI) cardWords(s *ovShown) string {
	f := u.frontOf(s)
	switch f.kind {
	case ovKindPR:
		return f.pr.words()
	case ovKindMCP:
		return u.mcpWords(s.it.PaneID)
	case ovKindShip:
		c := f.card
		switch {
		case c.Open() && c.Proposal > 1:
			return shipToWord(c) + " · proposal " + itoa(c.Proposal)
		case c.Open():
			return shipToWord(c)
		case c.Running() && c.CommitsOnly():
			return "committing: " + shipTrailRunning(c)
		case c.Running():
			return "shipping: " + shipTrailRunning(c)
		}
		return strings.ToLower(u.shipEndedShort(c))
	case ovKindConcierge, ovKindCard:
		c := f.card
		if c.ID == "" {
			return ""
		}
		if c.Open() {
			what := "to approve"
			if c.Caller == core.CallerConcierge && conciergeStarts(c) {
				what = "to start"
			}
			if len(c.Items) > 0 {
				return what + ": " + c.Items[0].Title
			}
			return what
		}
		return u.cardTitle(c)
	}
	return ""
}

func conciergeStarts(c core.ApprovalCard) bool {
	for _, it := range c.Items {
		if it.Kind == core.KindCreateWorktree {
			return true
		}
	}
	return false
}

func (v *overviewView) decide(u *UI, gtx layout.Context, send bool) {
	if !v.frontAsks(u) {
		return
	}
	id := u.state.InFront()
	if g, _ := v.arrival.guarding(id, gtx.Now); g {
		v.arrival.heldAt = gtx.Now
		return
	}
	f := v.cur
	if v.newer.ID != "" {
		v.arrival.heldAt = gtx.Now
		return
	}
	switch f.kind {
	case ovKindShip:
		s, ok := v.shownOf(id)
		if !ok || s.wt == nil || f.card.ID != v.cards.held.ID {
			return
		}
		u.shipDecide(gtx, *s.wt, f.card, send)
	case ovKindCard, ovKindConcierge:
		if wt, ok := u.worktreeByID(f.card.WorktreeID); ok && u.composerChord(gtx, wt, send) {
			return
		}
		u.cardDecide(f.card, send, gtx.Now)
	case ovKindMCP:
		switch u.mcpWaitOf(id) {
		case mcpWaitSignIn:
			u.mcpPrimary(id, promptOverview)
		case mcpWaitPrompt:
			if !send {
				u.mcpPrimary(id, promptOverview)
			}
		default:
			if !send && u.mcpPrimary(id, promptOverview) {
				v.deck.decided(u, v, id, "Allowed")
			}
		}
	case ovKindPR:
		if !send {
			if s, ok := v.shownOf(id); ok && s.agent != nil {
				v.sendPR(u, s, f.pr)
			}
		}
	}
}

func (u *UI) cardDecide(card core.ApprovalCard, send bool, now time.Time) {
	if !card.Open() {
		return
	}
	threads, batch := u.cardBatch(card)
	if send || batch > 0 {
		if batch == 0 {
			return
		}
		u.sink.Push(core.ReviseCard{CardID: card.ID, Threads: threads, At: now})
		return
	}
	if card.Blocked() == "" {
		u.sink.Push(core.ApproveCard{CardID: card.ID, At: now})
	}
}

func (v *overviewView) followDecision(u *UI, now time.Time) {
	b := &v.cards
	c := b.held
	front := u.state.InFront()
	if c.ID == "" || c.Caller != front {
		b.deciding, b.withdrawnAt = "", time.Time{}
		return
	}
	switch {
	case c.Open():
		b.deciding = c.ID
	case b.deciding == c.ID && c.State == core.CardWithdrawn:
		b.deciding, b.withdrawnAt = "", now
	case b.deciding == c.ID && c.State == core.CardRejected && !c.MCP:
		b.deciding = ""
		v.deck.discarded(u, v, front, c.ID)
	case b.deciding == c.ID:
		b.deciding = ""
		v.deck.decided(u, v, front, decisionWords(c))
		if c.IsShip() && (c.Running() || c.State == core.CardDone) {
			if v.deck.pausing(front) {
				v.deck.pause.ship = c.ID
			} else {
				v.balloons.shipping(front, c.ID)
			}
		}
	}
	if !b.withdrawnAt.IsZero() && u.keyAt.After(b.withdrawnAt) {
		b.withdrawnAt = time.Time{}
		v.deck.expectNext(u, v, front)
		u.sink.Push(core.DeckLeave{PaneID: front})
	}
}

func decisionWords(c core.ApprovalCard) string {
	switch c.State {
	case core.CardRevising:
		return "sent it back"
	case core.CardRejected:
		return "discarded it"
	}
	if c.IsShip() {
		return "shipped it"
	}
	return "approved it"
}

func (v *overviewView) withdrawn() bool { return !v.cards.withdrawnAt.IsZero() }

func (v *overviewView) curDecided() bool {
	return v.cards.held.ID != "" && !v.cards.held.Open()
}

func (v *overviewView) decisionBody(u *UI, gtx layout.Context, s *ovShown, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	if v.newer.ID != "" {
		bar := v.newerBar(u, gtx, s)
		gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-bar, 0)))
		defer op.Offset(image.Pt(0, bar)).Push(gtx.Ops).Pop()
		gtx = gtx.Disabled()
		size = gtx.Constraints.Max
	}
	if g, _ := v.arrival.guarding(s.it.PaneID, gtx.Now); g {
		gtx = gtx.Disabled()
	}
	f := v.cur
	switch f.kind {
	case ovKindPR:
		return v.prBody(u, gtx, s, f.pr)
	case ovKindMCP:
		return v.mcpBody(u, gtx, s)
	}
	fillRect(gtx, size, theme.Bg)
	if f.card.ID == "" {
		return u.emptyHint(gtx, "Nothing waits to be decided here.")
	}
	v.drawing = f.card.ID
	defer func() { v.drawing = "" }()
	pad := gtx.Dp(24)
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		card := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return u.approvalCard(gtx, f.card, true)
		}
		lines := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return v.lastLines(u, gtx, s, gtx.Constraints.Max.Y)
		}
		if size.X < gtx.Dp(760)+2*pad {
			return card(gtx)
		}
		if f.kind == ovKindConcierge {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(2, lines), hspace(16), layout.Flexed(3, card))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(3, card), hspace(16), layout.Flexed(2, lines))
	})
}

func (v *overviewView) lastLines(u *UI, gtx layout.Context, s *ovShown, h int) layout.Dimensions {
	id := s.it.PaneID
	head := "Its last lines"
	switch {
	case id == core.CallerConcierge:
		head = "The chat, last lines"
	case s.agent != nil:
		head = s.agent.Name + "'s last lines"
	}
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return u.boxPadded(gtx, theme.BorderLight, theme.TerminalOf(u.terminalMode()).BG, theme.Pad, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.area("overview-last-lines:"+string(id), u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout)),
			vspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				v.paneRows(u, gtx, id, size, 0.8)
				return layout.Dimensions{Size: size}
			}),
		)
	})
}

func (v *overviewView) paneRows(u *UI, gtx layout.Context, id core.ID, size image.Point, scale float32) {
	t := u.shells(id)
	if t == nil || size.X <= 0 || size.Y <= 0 {
		return
	}
	tp := &u.term
	tp.sc = theme.TerminalOf(u.terminalMode())
	tp.measure(u, gtx)
	u.termWatch.drew(t)
	fit := int(float32(size.Y) / (float32(tp.cellH) * scale))
	snap := t.Snapshot()
	from, n := tileRows(snap, true, fit)
	if n <= 0 {
		return
	}
	sub := snap
	if from != 0 || n != snap.Rows {
		sub.Rows = n
		sub.Cells = snap.Cells[from*snap.Cols : (from+n)*snap.Cols]
		sub.Wrapped = nil
		if len(snap.RowHash) >= from+n {
			sub.RowHash = snap.RowHash[from : from+n]
		} else {
			sub.RowHash = nil
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	tp.drawRows(u, gtx, sub, &u.term.state(id).drawn, nil, nil, false)
}

func (v *overviewView) conciergeChat(u *UI, gtx layout.Context, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	t := u.shells(core.CallerConcierge)
	if t == nil {
		fillRect(gtx, size, theme.Bg)
		return u.emptyHint(gtx, "The Concierge is not running.")
	}
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.TerminalOf(u.terminalMode()).BG, gtx.Dp(theme.Radius))
	return u.term.layout(u, gtx, conciergePane, t)
}

type ovPRWidgets struct {
	dismiss, show, merge widget.Clickable
	list                 widget.List
}

func (v *overviewView) prBody(u *UI, gtx layout.Context, s *ovShown, p prAfter) layout.Dimensions {
	w := &v.prW
	size := gtx.Constraints.Max
	fillRect(gtx, size, theme.Bg)
	var ps *prSend
	if s.wt != nil && s.agent != nil {
		ps = u.prSendFor(s.wt.ID, s.agent.ID, prSendFromNeed(p.need))
	}
	if w.dismiss.Clicked(gtx) {
		u.sink.Push(core.HandlePR{WorktreeID: s.it.WorktreeID})
		v.deck.decided(u, v, s.it.PaneID, "dismissed it")
	}
	if w.show.Clicked(gtx) && s.wt != nil {
		u.closeOverview()
		u.sink.Push(core.OpenPR{WorktreeID: s.wt.ID, Number: p.need.Number, Title: p.need.Title, As: core.TabBranch})
	}
	if w.merge.Clicked(gtx) && s.wt != nil {
		u.closeOverview()
		u.mergeAnyway(s.wt.ID, p.need.Number)
	}
	if ps != nil && ps.send.Clicked(gtx) {
		v.sendPR(u, s, p)
	}
	type part struct {
		top unit.Dp
		w   layout.Widget
	}
	var parts []part
	text := func(top unit.Dp, id, t string, f font.Font, size unit.Sp, ink colour) {
		parts = append(parts, part{top, func(gtx layout.Context) layout.Dimensions {
			return u.area(id, u.label(f, size, ink, t).Layout)(gtx)
		}})
	}
	text(18, "overview-pr:title", "Pull request #"+itoa(p.need.Number)+" needs you", theme.FontUIMedium, theme.TextSizeDisplay, theme.Text)
	text(theme.PadSmall, "overview-pr:pr", p.need.Title, theme.FontUI, theme.TextSizeNote, theme.TextDim)
	if ps != nil {
		parts = append(parts, part{theme.Pad * 2, func(gtx layout.Context) layout.Dimensions {
			return u.prSendBody(gtx, *s.wt, ps, false)
		}})
	}
	bypass := ps != nil && ps.facts.bypass && ps.facts.blocks()
	w.list.Axis = layout.Vertical
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.materialList(gtx, &w.list, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: 28, Right: 28, Top: parts[i].top}.Layout(gtx, parts[i].w)
			})
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: 28, Right: 28, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						children := []layout.FlexChild{
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.button(gtx, &w.dismiss, "overview-pr:dismiss", "Dismiss", false)
							}),
						}
						if bypass {
							children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.button(gtx, &w.merge, "overview-pr:merge-anyway", "Merge Anyway…", false)
							}))
						}
						children = append(children,
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.button(gtx, &w.show, "overview-pr:show", "Show Pull Request", false)
							}),
						)
						if ps != nil {
							children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.shipButton(gtx, &ps.send, "overview-pr:send", "Send", u.hint(keymap.ShipApprove), buttonPrimary)
							}))
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
					})
				},
			)
		}),
	)
}

func (v *overviewView) sendPR(u *UI, s *ovShown, p prAfter) {
	if s.agent == nil || s.wt == nil {
		return
	}
	ps := u.prSendFor(s.wt.ID, s.agent.ID, prSendFromNeed(p.need))
	if !ps.made {
		u.prSendFill(s.wt.ID, ps)
	}
	if u.prSendGo(s.wt.ID, ps) {
		v.deck.decided(u, v, s.it.PaneID, "sent it the pull request's news")
	}
}

func shipTrailRunning(c core.ApprovalCard) string {
	var done, now string
	var after []string
	for _, it := range c.Items {
		if !it.Kind.Ships() || it.Off {
			continue
		}
		switch it.Result {
		case core.ResultDone:
			done = "✓ " + strings.ToLower(shipDone(it)[:1]) + shipDone(it)[1:]
		case core.ResultRunning:
			now = strings.ToLower(strings.TrimSuffix(shipRunning(it), "…"))
		case core.ResultPending:
			if now == "" {
				continue
			}
			switch it.Kind {
			case core.KindOpenPR:
				after = append(after, "the PR")
			case core.KindShipReply:
				after = append(after, "the replies")
			case core.KindMergeOn:
				switch core.MergeWhen(it.Param("when")) {
				case core.MergeReady:
					after = append(after, "auto-merge")
				case core.MergeNow:
					after = append(after, "the merge")
				}
			default:
				after = append(after, strings.ToLower(shipStepName(it)))
			}
		}
	}
	parts := make([]string, 0, 3)
	if now != "" {
		parts = append(parts, now)
	}
	if done != "" {
		parts = append([]string{done}, parts...)
	}
	if len(after) > 0 {
		parts = append(parts, "then "+strings.Join(after, ", then "))
	}
	if len(parts) == 0 {
		return "starting"
	}
	return strings.Join(parts, " · ")
}

func (u *UI) shipEndedShort(c core.ApprovalCard) string {
	switch c.State {
	case core.CardRevising:
		return "sent back to " + u.cardCallee(c)
	case core.CardInterrupted:
		return u.cardTitle(c)
	case core.CardDone:
		if it, failed := firstUndone(c); failed {
			return shipStepName(it) + " did not happen"
		}
	}
	return u.shipEnded(c)
}

func (v *overviewView) viewSwitch(u *UI, gtx layout.Context, s *ovShown, keys bool) layout.Dimensions {
	if s.it.PaneID != v.curID {
		return layout.Dimensions{}
	}
	b := &v.cards
	views := u.viewsOf(v.cur)
	if len(views) < 2 {
		return layout.Dimensions{}
	}
	btns, labels, ids, tips := b.viewPtrs[:len(views)], b.viewLabels[:len(views)], b.viewIDs[:len(views)], b.viewTips[:len(views)]
	var c *shipCtx
	if v.cur.kind == ovKindShip && s.wt != nil {
		c = v.shipCtxOf(u, gtx, *s.wt, v.cur.card)
	}
	on := 0
	for i, w := range views {
		btns[i] = &b.viewBtns[i]
		if btns[i].Clicked(gtx) {
			v.setView(u, w)
		}
		labels[i], ids[i] = v.viewName(u, s, w)
		if c != nil {
			labels[i], ids[i], tips[i] = u.shipViewName(c, w)
		}
		if w == b.view {
			on = i
		}
	}
	return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segmentedTips(gtx, buttonRegular, "overview-view", btns, labels, ids, tips, on)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				k := u.hint(keymap.OverviewView)
				if k == "" || !keys {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: buttonHintGap}.Layout(gtx, u.label(theme.FontUI, buttonText(buttonRegular), theme.TextDim, k).Layout)
			}),
		)
	})
}

func (v *overviewView) switchShows(u *UI, s *ovShown) bool {
	return s.it.PaneID == v.curID && len(u.viewsOf(v.cur)) >= 2
}

func (v *overviewView) viewName(u *UI, s *ovShown, w ovView) (string, string) {
	switch w {
	case ovViewTerminal:
		if s.it.PaneID == core.CallerConcierge {
			return "Chat", "terminal"
		}
		return "Terminal", "terminal"
	case core.ShipViewChanges:
		return "Changes", w
	case core.ShipViewPR:
		return "Pull request", w
	case core.ShipViewMerge:
		return "Merge", w
	case ovViewReply:
		name := "the agent"
		if s.agent != nil {
			name = s.agent.Name
		}
		return name + "'s reply", w
	}
	if v.cur.kind == ovKindPR {
		return "Pull Request", "main"
	}
	return "Card", "main"
}

func (v *overviewView) frontBatch(u *UI) int {
	if !v.cur.decides() || v.cur.card.ID == "" {
		return 0
	}
	_, n := u.cardBatch(v.cur.card)
	return n
}

func (v *overviewView) nextViewWords(u *UI) (string, bool) {
	views := u.viewsOf(v.cur)
	if v.curID == "" || len(views) < 2 {
		return "", false
	}
	at := 0
	for i, w := range views {
		if w == v.cards.view {
			at = i
		}
	}
	switch next := views[(at+1)%len(views)]; {
	case next == ovViewTerminal && v.curID == core.CallerConcierge:
		return "Show the Chat", true
	case next == ovViewTerminal:
		return "Show Its Terminal", true
	case next == core.ShipViewChanges:
		return "Show the Changes", true
	case next == core.ShipViewPR:
		return "Show the Pull Request", true
	case next == core.ShipViewMerge:
		return "Show the Merge", true
	case next == ovViewReply:
		return "Show the Reply", true
	}
	return "Show the Card", true
}

func (u *UI) tileCardWords(s *ovShown) (string, bool) {
	if s.agent == nil {
		return "", false
	}
	if s.it.Waits && s.it.For != core.WaitCard && s.it.For != core.WaitPR {
		return "", false
	}
	if c, ok := u.state.CardOf(s.it.PaneID); ok && c.IsShip() {
		if it, ok := shipChoice(c); ok {
			return shipToWord(c) + " · " + strings.ToLower(shipStepName(it)) + " needs your choice", true
		}
		switch {
		case c.Open() && c.Proposal > 1:
			return shipToWord(c) + " · proposal " + itoa(c.Proposal), true
		case c.Open():
			return shipToWord(c), true
		case c.Running() && c.CommitsOnly():
			return "committing: " + shipStepNow(c), false
		case c.Running():
			return "shipping: " + shipStepNow(c), false
		}
		return "", false
	}
	if w := u.mcpWords(s.it.PaneID); w != "" {
		return w, true
	}
	if p, ok := u.prWaitOf(s.it); ok {
		what := p.need.News
		if len(p.need.Failed) > 0 {
			what = strings.Join(p.need.Failed, ", ") + " failed"
			if p.need.Failed[0] == "" {
				what = "checks failed"
			}
		}
		return "PR #" + itoa(p.need.Number) + " · " + what, true
	}
	return "", false
}

func shipStepNow(c core.ApprovalCard) string {
	for _, it := range c.Items {
		if it.Result != core.ResultRunning {
			continue
		}
		switch it.Kind {
		case core.KindCommit:
			return "committing"
		case core.KindPush:
			return "pushing"
		case core.KindOpenPR:
			return "opening the PR"
		case core.KindShipReply:
			return "replying"
		case core.KindMergeOn:
			if core.MergeWhen(it.Param("when")) == core.MergeNow {
				return "merging"
			}
			return "enabling auto-merge"
		}
	}
	return "starting"
}

func (v *overviewView) newerBar(u *UI, gtx layout.Context, s *ovShown) int {
	b := &v.cards
	c := v.newer
	if b.showNewer.Clicked(gtx) {
		b.held = c
		v.arrival.arrive(s.it.PaneID, gtx.Now, true)
		v.newer = core.ApprovalCard{}
		u.wakeAt(gtx.Now)
	}
	dims := u.proposalBar(gtx, "overview-newer:"+string(s.it.PaneID), "overview-show-newer", c, &b.showNewer, 28)
	return dims.Size.Y
}
