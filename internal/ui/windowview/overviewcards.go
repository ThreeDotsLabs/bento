package windowview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	OvViewReply    ovView = "reply"
)

type ovFront struct {
	kind          ovKind
	Card          core.ApprovalCard
	pr            uiview.PrAfter
	reply, prompt bool
	concierge     bool
}

func (f ovFront) decides() bool { return f.kind != ovKindTerminal }

func (f ovFront) shipPR() bool { return f.kind == ovKindShip && f.pr.Needs() }

var (
	ovTerminalViews  = []ovView{ovViewTerminal}
	ovCardViews      = []ovView{ovViewMain, ovViewTerminal}
	ovReplyCardViews = []ovView{OvViewReply, ovViewMain, ovViewTerminal}
)

func (u *WindowView) viewsOf(f ovFront) []ovView {
	switch {
	case f.kind == ovKindTerminal, u.askIsItsTerminal(f):
		return ovTerminalViews
	case f.kind == ovKindShip:
		return u.ShipViews(f.Card)
	case f.kind == ovKindCard && f.reply:
		return ovReplyCardViews
	}
	return ovCardViews
}

func (u *WindowView) askIsItsTerminal(f ovFront) bool {
	switch f.kind {
	case ovKindMCP:
		return !f.concierge
	case ovKindCard:
		return f.Card.Caller != core.CallerConcierge && u.OneLocalStep(f.Card)
	}
	return false
}

func OvShipView(f ovFront, w ovView) bool {
	return f.kind == ovKindShip && w != ovViewTerminal
}

func (u *WindowView) frontOf(s *OvShown) ovFront {
	f := u.frontKindOf(s)
	f.reply, f.prompt = replyIn(s, f)
	return f
}

func replyIn(s *OvShown, f ovFront) (reply, prompt bool) {
	if s.Agent == nil || !s.Agent.Reply().Has() || f.kind != ovKindCard {
		return false, false
	}
	return true, s.Agent.Held()
}

func (u *WindowView) frontKindOf(s *OvShown) ovFront {
	id := s.It.PaneID
	if id == core.CallerConcierge {
		c, _ := u.BarCard(core.CallerConcierge)
		if !c.Open() && u.McpWaitOf(id) != uiview.McpWaitNone {
			return ovFront{kind: ovKindMCP, concierge: true}
		}
		return ovFront{kind: ovKindConcierge, Card: c}
	}
	if s.Agent == nil || s.It.Waits && s.It.For != core.WaitCard && s.It.For != core.WaitSignIn && s.It.For != core.WaitRead && s.It.For != core.WaitPR && u.McpWaitOf(id) != uiview.McpWaitPrompt {
		return ovFront{}
	}
	if c, ok := u.BarCard(id); ok {
		if c.IsShip() {
			f := ovFront{kind: ovKindShip, Card: c}
			if p, ok := u.prWaitOf(s.It); ok && !uiview.ShipTabOpen(c) && !c.Running() {
				f.pr = p
			}
			return f
		}
		if c.Open() || u.McpWaitOf(id) == uiview.McpWaitNone {
			return ovFront{kind: ovKindCard, Card: c}
		}
	}
	if u.McpWaitOf(id) != uiview.McpWaitNone {
		return ovFront{kind: ovKindMCP}
	}
	if p, ok := u.prWaitOf(s.It); ok {
		return ovFront{kind: ovKindPR, pr: p}
	}
	return ovFront{}
}

type ovCardState struct {
	view        ovView
	viewFor     core.ID
	left        map[core.ID]ovView
	ByHistory   bool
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

func (v *OverviewView) readFront(u *WindowView) {
	b := &v.Cards
	id := u.State().InFront()
	s, ok := v.ShownOf(id)
	if id == "" || !ok {
		v.Cur, v.CurID = ovFront{}, ""
		if u.State().Overview.Open {
			b.ByHistory = false
		}
		return
	}
	f := u.frontOf(s)
	v.newer = core.ApprovalCard{}
	switch {
	case f.Card.ID != "" && b.held.ID == f.Card.ID && f.Card.Proposal > b.held.Proposal:
		v.newer, f.Card = f.Card, b.held
	case f.decides() && f.Card.ID != "" || f.kind == ovKindPR:
		b.held = f.Card
	case b.held.ID != "" && b.held.Caller == id && (f.kind == ovKindTerminal && !s.It.Waits):
		f.kind, f.Card = ovKindShip, b.held
		if !b.held.IsShip() {
			f.kind = ovKindCard
		}
	}
	if b.held.Caller != id {
		b.held = core.ApprovalCard{}
	}
	v.Cur, v.CurID = f, id
	views := u.viewsOf(f)
	if b.viewFor != id || !slices.Contains(views, b.view) {
		b.view, b.viewFor = views[0], id
		if f.kind == ovKindTerminal {
			b.view = ovViewTerminal
		}
		if first := u.State().ShipFirstView(f.Card); f.kind == ovKindShip && f.Card.Open() && slices.Contains(views, first) {
			b.view = first
		}
		if f.kind == ovKindShip && !uiview.ShipTabOpen(f.Card) && !f.Card.Running() && !f.shipPR() && slices.Contains(views, ovViewTerminal) {
			b.view = ovViewTerminal
		}
		if b.view == OvViewReply && s.Agent.Reply().Read {
			b.view = views[1]
		}
		left, ok := b.left[id]
		want := b.ByHistory && ok && slices.Contains(views, left)
		b.ByHistory = false
		if want {
			b.view = left
		} else if f.kind == ovKindShip && f.Card.Open() && f.Card.Proposal > 1 && s.wt != nil && u.changedSinceReview(*s.wt, f.Card) != "" {
			b.view, v.files.round2 = core.ShipViewChanges, f.Card.ID
		}
	}
}

func (v *OverviewView) FrontView() ovView {
	if v.CurID == "" {
		return ovViewTerminal
	}
	return v.Cards.view
}

func (v *OverviewView) FrontTerminal(u *WindowView) bool {
	return u.OverviewInside() && v.FrontView() == ovViewTerminal
}

func (v *OverviewView) frontDecides(u *WindowView) bool {
	return u.OverviewInside() && v.Cur.decides() && v.FrontView() != ovViewTerminal
}

func (v *OverviewView) FrontAsks(u *WindowView) bool {
	return v.frontDecides(u) && (v.Cur.kind == ovKindPR || v.Cur.kind == ovKindMCP || v.Cur.Card.Open() || v.shipPRShows(u))
}

func (v *OverviewView) Decides(u *WindowView, send bool) bool {
	return v.FrontAsks(u) || send && u.OverviewInside() && u.askIsItsTerminal(v.Cur) && v.Cur.Card.Open()
}

func (v *OverviewView) HasViews(u *WindowView) bool {
	return u.OverviewInside() && len(u.viewsOf(v.Cur)) > 1
}

func (v *OverviewView) CycleView(u *WindowView) {
	views := u.viewsOf(v.Cur)
	if !u.OverviewInside() || len(views) < 2 {
		return
	}
	at := 0
	for i, w := range views {
		if w == v.Cards.view {
			at = i
		}
	}
	v.setView(u, views[(at+1)%len(views)])
}

func (v *OverviewView) setView(u *WindowView, w ovView) {
	if v.Cards.view == w {
		return
	}
	v.Cards.view, v.Cards.viewFor = w, v.CurID
	if v.Cards.left == nil {
		v.Cards.left = map[core.ID]ovView{}
	}
	v.Cards.left[v.CurID] = w
	v.Deck.FocusFor = ""
	if w == OvViewReply {
		v.Cards.replyFocus = v.CurID
	}
	u.SetKeyAt(u.Now())
}

func (v *OverviewView) reviewInPlace(u *WindowView, card core.ApprovalCard) bool {
	if !u.OverviewInside() || v.CurID != card.Caller || v.Cur.kind != ovKindShip {
		return false
	}
	views := u.viewsOf(v.Cur)
	to := core.ShipViewChanges
	if first := u.State().ShipFirstView(card); slices.Contains(views, first) {
		to = first
	}
	if !slices.Contains(views, to) {
		return false
	}
	u.ShipLand(uiview.HomeOverviewShip, card)
	v.setView(u, to)
	u.WakeAt(u.Now())
	return true
}

func (u *WindowView) prWaitOf(it OvItem) (uiview.PrAfter, bool) {
	if it.AgentID == "" || it.WorktreeID == "" || it.For != core.WaitPR {
		return uiview.PrAfter{}, false
	}
	p, ok := u.PrAfterOf(it.WorktreeID)
	if !ok || !p.Needs() || p.Answered {
		return uiview.PrAfter{}, false
	}
	return p, true
}

func (u *WindowView) cardWords(s *OvShown, now time.Time) string {
	f := u.frontOf(s)
	switch f.kind {
	case ovKindPR:
		return f.pr.Words()
	case ovKindMCP:
		return u.mcpWords(s.It.PaneID)
	case ovKindShip:
		c := f.Card
		switch {
		case f.shipPR():
			return f.pr.Words()
		case c.Open() && c.Proposal > 1:
			return uiview.ShipToWord(c) + " · proposal " + uiview.Itoa(c.Proposal)
		case c.Open():
			return uiview.ShipToWord(c)
		case c.Running() && c.CommitsOnly():
			u.WakeAt(now.Add(time.Second - now.Sub(now.Truncate(time.Second))))
			return "committing: " + shipTrailRunning(c, now)
		case c.Running():
			u.WakeAt(now.Add(time.Second - now.Sub(now.Truncate(time.Second))))
			return "shipping: " + shipTrailRunning(c, now)
		}
		return strings.ToLower(u.shipEndedShort(c))
	case ovKindConcierge, ovKindCard:
		c := f.Card
		if c.ID == "" {
			return ""
		}
		if c.Open() {
			what := "to approve"
			if _, hand := c.HandRows(); hand || c.Caller == core.CallerConcierge && conciergeStarts(c) {
				what = core.HandWord
			}
			if len(c.Items) > 0 {
				return what + ": " + c.Items[0].Title
			}
			return what
		}
		return u.CardTitle(c)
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

func (v *OverviewView) Decide(u *WindowView, gtx layout.Context, send bool) {
	if send && u.OverviewInside() && u.askIsItsTerminal(v.Cur) && v.Cur.Card.Open() {
		if g, _ := v.Arrival.Guarding(u.State().InFront(), gtx.Now); g {
			v.Arrival.HeldAt = gtx.Now
			return
		}
		u.cardDecide(v.Cur.Card, true, gtx.Now)
		return
	}
	if !v.FrontAsks(u) {
		return
	}
	id := u.State().InFront()
	if g, _ := v.Arrival.Guarding(id, gtx.Now); g {
		v.Arrival.HeldAt = gtx.Now
		return
	}
	f := v.Cur
	if v.newer.ID != "" {
		v.Arrival.HeldAt = gtx.Now
		return
	}
	switch f.kind {
	case ovKindShip:
		s, ok := v.ShownOf(id)
		if !ok || s.wt == nil || f.Card.ID != v.Cards.held.ID {
			return
		}
		if v.shipPRShows(u) {
			if !send {
				v.sendPR(u, s, v.prFieldFrom(u, f))
			}
			return
		}
		u.ShipDecide(gtx, *s.wt, f.Card, send)
	case ovKindCard, ovKindConcierge:
		if wt, ok := u.WorktreeByID(f.Card.WorktreeID); ok && u.ComposerChord(gtx, wt, send) {
			return
		}
		u.cardDecide(f.Card, send, gtx.Now)
	case ovKindMCP:
		switch u.McpWaitOf(id) {
		case uiview.McpWaitSignIn:
			u.McpPrimary(id, uiview.PromptOverview)
		case uiview.McpWaitPrompt:
			if !send {
				u.McpPrimary(id, uiview.PromptOverview)
			}
		default:
			if !send && u.McpPrimary(id, uiview.PromptOverview) {
				v.Deck.decided(u, v, id, "Allowed")
			}
		}
	case ovKindPR:
		if !send {
			if s, ok := v.ShownOf(id); ok && s.Agent != nil {
				v.sendPR(u, s, v.prFieldFrom(u, f))
			}
		}
	}
}

func (u *WindowView) cardDecide(card core.ApprovalCard, send bool, now time.Time) {
	if !card.Open() {
		return
	}
	threads, batch := u.CardBatch(card)
	if send || batch > 0 {
		if batch == 0 {
			return
		}
		u.Sink().Push(core.ReviseCard{CardID: card.ID, Threads: threads, At: now})
		return
	}
	if card.Blocked() == "" {
		u.ApproveCard(core.ApproveCard{CardID: card.ID, At: now})
	}
}

func (v *OverviewView) followDecision(u *WindowView, now time.Time) {
	b := &v.Cards
	c := b.held
	front := u.State().InFront()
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
		v.Deck.discarded(u, v, front, c.ID)
	case b.deciding == c.ID:
		b.deciding = ""
		v.Deck.decided(u, v, front, decisionWords(c))
		if c.IsShip() && (c.Running() || c.State == core.CardDone) {
			if v.Deck.pausing(front) {
				v.Deck.pause.ship = c.ID
			} else {
				v.Balloons.shipping(front, c.ID)
			}
		}
	}
	if !b.withdrawnAt.IsZero() && u.KeyAt().After(b.withdrawnAt) {
		b.withdrawnAt = time.Time{}
		v.Deck.expectNext(u, v, front)
		u.Sink().Push(core.DeckLeave{PaneID: front})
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

func (v *OverviewView) withdrawn() bool { return !v.Cards.withdrawnAt.IsZero() }

func (v *OverviewView) curDecided() bool {
	return v.Cards.held.ID != "" && !v.Cards.held.Open()
}

func (v *OverviewView) decisionBody(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	if v.newer.ID != "" {
		bar := v.newerBar(u, gtx, s)
		gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-bar, 0)))
		defer op.Offset(image.Pt(0, bar)).Push(gtx.Ops).Pop()
		gtx = gtx.Disabled()
		size = gtx.Constraints.Max
	}
	if g, _ := v.Arrival.Guarding(s.It.PaneID, gtx.Now); g {
		gtx = gtx.Disabled()
	}
	f := v.Cur
	switch f.kind {
	case ovKindPR:
		return v.prBody(u, gtx, s, f.pr)
	case ovKindMCP:
		return v.mcpBody(u, gtx, s)
	}
	kit.FillRect(gtx, size, theme.Bg)
	if f.Card.ID == "" {
		return u.EmptyHint(gtx, "Nothing pending here.")
	}
	v.Drawing = f.Card.ID
	defer func() { v.Drawing = "" }()
	pad := gtx.Dp(24)
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		card := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if f.Card.Open() {
				gtx.Constraints.Min.Y = 0
			}
			return u.ApprovalCard(gtx, f.Card, true)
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
				layout.Flexed(2, lines), kit.Hspace(16), layout.Flexed(3, card))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(3, card), kit.Hspace(16), layout.Flexed(2, lines))
	})
}

func (v *OverviewView) lastLines(u *WindowView, gtx layout.Context, s *OvShown, h int) layout.Dimensions {
	id := s.It.PaneID
	head := "Its last lines"
	switch {
	case id == core.CallerConcierge:
		head = "The chat, last lines"
	case s.Agent != nil:
		head = s.Agent.Name + "'s last lines"
	}
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return u.BoxPadded(gtx, theme.BorderLight, theme.TerminalOf(u.TerminalModeNow()).BG, theme.Pad, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("overview-last-lines:"+string(id), u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout)),
			kit.Vspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				v.paneRows(u, gtx, id, size, 0.8)
				return layout.Dimensions{Size: size}
			}),
		)
	})
}

func (v *OverviewView) paneRows(u *WindowView, gtx layout.Context, id core.ID, size image.Point, scale float32) {
	t := u.Shells()(id)
	if t == nil || size.X <= 0 || size.Y <= 0 {
		return
	}
	tp := &u.Term
	tp.sc = theme.TerminalOf(u.TerminalModeNow())
	tp.Measure(u, gtx)
	u.TermWatch.Drew(t)
	fit := int(float32(size.Y) / (float32(tp.CellH) * scale))
	snap := t.Snapshot()
	from, n := TileRows(snap, true, fit)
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
	tp.drawRows(u, gtx, sub, &u.Term.State(id).Drawn, nil, nil, false)
}

func (v *OverviewView) conciergeChat(u *WindowView, gtx layout.Context, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	t := u.Shells()(core.CallerConcierge)
	if t == nil {
		kit.FillRect(gtx, size, theme.Bg)
		return u.EmptyHint(gtx, "The Concierge is not running.")
	}
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.TerminalOf(u.TerminalModeNow()).BG, gtx.Dp(theme.Radius))
	return u.Term.Layout(u, gtx, uiview.ConciergePane, t)
}

type ovPRWidgets struct {
	dismiss, show, merge widget.Clickable
	list                 widget.List
	field                widget.List
}

func (v *OverviewView) prBody(u *WindowView, gtx layout.Context, s *OvShown, p uiview.PrAfter) layout.Dimensions {
	w := &v.prW
	size := gtx.Constraints.Max
	kit.FillRect(gtx, size, theme.Bg)
	var ps *uiview.PrSend
	if s.wt != nil && s.Agent != nil {
		ps = u.PrSendFor(s.wt.ID, v.prFieldFrom(u, v.Cur))
	}
	v.prFootClicks(u, gtx, s, p, ps)
	type part struct {
		top unit.Dp
		w   layout.Widget
	}
	var parts []part
	text := func(top unit.Dp, id, t string, f font.Font, size unit.Sp, ink kit.Colour) {
		parts = append(parts, part{top, func(gtx layout.Context) layout.Dimensions {
			return u.Area(id, u.Label(f, size, ink, t).Layout)(gtx)
		}})
	}
	text(18, "overview-pr:title", "Pull request #"+uiview.Itoa(p.Need.Number)+" needs you", theme.FontUIMedium, theme.TextSizeDisplay, theme.Text)
	text(theme.PadSmall, "overview-pr:pr", p.Need.Title, theme.FontUI, theme.TextSizeNote, theme.TextDim)
	if ps != nil {
		parts = append(parts, part{theme.Pad * 2, func(gtx layout.Context) layout.Dimensions {
			return v.prField(u, gtx, s, ps)
		}})
	}
	w.list.Axis = layout.Vertical
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.MaterialList(gtx, &w.list, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: 28, Right: 28, Top: parts[i].top}.Layout(gtx, parts[i].w)
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.prFoot(u, gtx, s, ps) }),
	)
}

func (v *OverviewView) prFootClicks(u *WindowView, gtx layout.Context, s *OvShown, p uiview.PrAfter, ps *uiview.PrSend) {
	w := &v.prW
	if w.dismiss.Clicked(gtx) {
		u.Sink().Push(core.HandlePR{WorktreeID: s.It.WorktreeID})
		v.Deck.decided(u, v, s.It.PaneID, "dismissed it")
	}
	if w.show.Clicked(gtx) && s.wt != nil {
		u.CloseOverview()
		u.Sink().Push(core.OpenPR{WorktreeID: s.wt.ID, Number: p.Need.Number, Title: p.Need.Title, As: core.TabBranch})
	}
	if w.merge.Clicked(gtx) && s.wt != nil {
		u.CloseOverview()
		u.MergeAnyway(s.wt.ID, p.Need.Number)
	}
	if ps != nil && ps.Send.Clicked(gtx) {
		v.sendPR(u, s, ps.From)
	}
}

func (v *OverviewView) prFoot(u *WindowView, gtx layout.Context, s *OvShown, ps *uiview.PrSend) layout.Dimensions {
	w := &v.prW
	bypass := ps != nil && ps.Facts.Bypass && ps.Facts.Blocks()
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 28, Right: 28, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &w.dismiss, "overview-pr:dismiss", "Dismiss", false)
					}),
				}
				if bypass {
					children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &w.merge, "overview-pr:merge-anyway", "Merge Anyway…", false)
					}))
				}
				children = append(children,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &w.show, "overview-pr:show", "Show Pull Request", false)
					}),
				)
				if ps != nil && ps.NothingTicked() {
					children = append(children, kit.Hspace(theme.Pad), layout.Rigid(u.PrSendNothing))
				}
				if ps != nil {
					children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.PrSendButton(gtx, *s.wt, ps, "overview-pr:send", false)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		},
	)
}

func (v *OverviewView) prField(u *WindowView, gtx layout.Context, s *OvShown, ps *uiview.PrSend) layout.Dimensions {
	n := ps.Sends
	dims := u.PrSendBody(gtx, *s.wt, ps, false)
	if ps.Sends != n {
		v.prSent(u, s, ps)
	}
	return dims
}

func (v *OverviewView) prFieldFrom(u *WindowView, f ovFront) uiview.PrSendFrom {
	from := uiview.PrSendFromNeed(f.pr.Need)
	if f.kind == ovKindShip {
		from.By = u.CallerOf(f.Card)
	}
	return from
}

func (v *OverviewView) sendPR(u *WindowView, s *OvShown, from uiview.PrSendFrom) {
	if s.Agent == nil || s.wt == nil {
		return
	}
	ps := u.PrSendFor(s.wt.ID, from)
	if !ps.Made {
		u.PrSendFill(s.wt.ID, ps)
	}
	if u.PrSendGo(s.wt.ID, ps) {
		v.prSent(u, s, ps)
	}
}

func (v *OverviewView) prSent(u *WindowView, s *OvShown, ps *uiview.PrSend) {
	v.Deck.decidedSend(u, v, s.It.PaneID, "sent it the pull request's news", &ovUnsend{wt: s.wt.ID, sent: ps.Last})
}

func (v *OverviewView) shipPRShows(u *WindowView) bool {
	if !v.Cur.shipPR() || v.FrontView() != core.ShipViewChanges {
		return false
	}
	s, ok := v.ShownOf(v.CurID)
	if !ok || s.wt == nil || s.Agent == nil {
		return false
	}
	ps, ok := u.PrSends()[s.wt.ID]
	return !ok || !ps.Open || !ps.From.One
}

func (v *OverviewView) shipPRPart(u *WindowView, gtx layout.Context, s *OvShown, ps *uiview.PrSend, maxH int) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, maxH)
	l := &v.prW.field
	l.Axis = layout.Vertical
	return u.MaterialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Left: 28, Right: 28, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return v.prField(u, gtx, s, ps)
		})
	})
}

func (v *OverviewView) ShipPRHead(u *WindowView) (string, func(), bool) {
	if !v.Cur.shipPR() {
		return "", nil, false
	}
	s, ok := v.ShownOf(v.CurID)
	if !ok || s.wt == nil || s.Agent == nil {
		return "", nil, false
	}
	wt, from := s.wt.ID, v.prFieldFrom(u, v.Cur)
	words := u.PrSendWords(wt, from, false)
	return words, func() {
		ps := u.PrSendFor(wt, from)
		v.setView(u, core.ShipViewChanges)
		ps.Focus = true
		v.Deck.FocusFor, v.Deck.focusWait = v.CurID, false
	}, true
}

func shipTrailRunning(c core.ApprovalCard, at time.Time) string {
	var done, now string
	var after []string
	for _, it := range c.Items {
		if !it.Kind.Ships() || it.Off {
			continue
		}
		switch it.Result {
		case core.ResultDone:
			done = strings.ToLower(uiview.ShipDone(it)[:1]) + uiview.ShipDone(it)[1:]
		case core.ResultRunning:
			now = strings.ToLower(strings.TrimSuffix(uiview.ShipRunning(it), "…"))
			if it.Progress != nil {
				if shown := core.ShownWaits(it.Progress.Waits, at); len(shown) > 0 {
					what, clock := core.WaitWords(shown[len(shown)-1], at)
					now = what + " · " + clock
				}
			}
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
				after = append(after, strings.ToLower(uiview.ShipStepName(it)))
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

func (u *WindowView) shipEndedShort(c core.ApprovalCard) string {
	switch c.State {
	case core.CardRevising:
		return "sent back to " + u.CardCallee(c)
	case core.CardInterrupted:
		return u.CardTitle(c)
	case core.CardDone:
		if it, failed := uiview.FirstUndone(c); failed {
			return uiview.ShipStepName(it) + " did not happen"
		}
	}
	return u.ShipEnded(c)
}

func (v *OverviewView) viewSwitch(u *WindowView, gtx layout.Context, s *OvShown, keys bool) layout.Dimensions {
	if s.It.PaneID != v.CurID {
		return layout.Dimensions{}
	}
	b := &v.Cards
	views := u.viewsOf(v.Cur)
	if len(views) < 2 {
		return layout.Dimensions{}
	}
	btns, labels, ids, tips := b.viewPtrs[:len(views)], b.viewLabels[:len(views)], b.viewIDs[:len(views)], b.viewTips[:len(views)]
	ship := v.Cur.kind == ovKindShip && s.wt != nil
	on := 0
	for i, w := range views {
		btns[i] = &b.viewBtns[i]
		if btns[i].Clicked(gtx) {
			v.setView(u, w)
		}
		labels[i], ids[i] = v.viewName(u, s, w)
		if ship {
			labels[i], ids[i], tips[i] = u.OverviewShipViewName(gtx, &v.files.ship, *s.wt, v.Cur.Card, w)
		}
		if w == b.view {
			on = i
		}
	}
	return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SegmentedTips(gtx, kit.ButtonRegular, "overview-view", btns, labels, ids, tips, on)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				k := u.Hint(keymap.OverviewView)
				if k == "" || !keys {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: uiview.ButtonHintGap}.Layout(gtx, u.Label(theme.FontUI, kit.ButtonText(kit.ButtonRegular), theme.TextDim, k).Layout)
			}),
		)
	})
}

func (v *OverviewView) switchShows(u *WindowView, s *OvShown) bool {
	return s.It.PaneID == v.CurID && len(u.viewsOf(v.Cur)) >= 2
}

func (v *OverviewView) viewName(u *WindowView, s *OvShown, w ovView) (string, string) {
	switch w {
	case ovViewTerminal:
		if s.It.PaneID == core.CallerConcierge {
			return "Chat", "terminal"
		}
		return "Terminal", "terminal"
	case core.ShipViewChanges:
		return "Changes", w
	case core.ShipViewPR:
		return "Pull request", w
	case core.ShipViewMerge:
		return "Merge", w
	case OvViewReply:
		name := "the agent"
		if s.Agent != nil {
			name = s.Agent.Name
		}
		return name + "'s reply", w
	}
	if v.Cur.kind == ovKindPR {
		return "Pull Request", "main"
	}
	return "Card", "main"
}

func (v *OverviewView) frontBatch(u *WindowView) int {
	if !v.Cur.decides() || v.Cur.Card.ID == "" {
		return 0
	}
	_, n := u.CardBatch(v.Cur.Card)
	return n
}

func (v *OverviewView) nextViewWords(u *WindowView) (string, bool) {
	views := u.viewsOf(v.Cur)
	if v.CurID == "" || len(views) < 2 {
		return "", false
	}
	at := 0
	for i, w := range views {
		if w == v.Cards.view {
			at = i
		}
	}
	switch next := views[(at+1)%len(views)]; {
	case next == ovViewTerminal && v.CurID == core.CallerConcierge:
		return "Show the Chat", true
	case next == ovViewTerminal:
		return "Show Its Terminal", true
	case next == core.ShipViewChanges:
		return "Show the Changes", true
	case next == core.ShipViewPR:
		return "Show the Pull Request", true
	case next == core.ShipViewMerge:
		return "Show the Merge", true
	case next == OvViewReply:
		return "Show the Reply", true
	}
	return "Show the Card", true
}

func (u *WindowView) tileCardWords(s *OvShown, now time.Time) (string, bool) {
	if s.Agent == nil {
		return "", false
	}
	if s.It.Waits && s.It.For != core.WaitCard && s.It.For != core.WaitPR {
		return "", false
	}
	if c, ok := u.State().CardOf(s.It.PaneID); ok && c.IsShip() {
		if it, ok := uiview.ShipChoice(c); ok {
			return uiview.ShipToWord(c) + " · " + strings.ToLower(uiview.ShipStepName(it)) + " needs your choice", true
		}
		switch {
		case c.Open() && c.Proposal > 1:
			return uiview.ShipToWord(c) + " · proposal " + uiview.Itoa(c.Proposal), true
		case c.Open():
			return uiview.ShipToWord(c), true
		case c.Running() && c.CommitsOnly():
			u.WakeAt(now.Add(time.Second - now.Sub(now.Truncate(time.Second))))
			return "committing: " + shipStepNow(c, now), false
		case c.Running():
			u.WakeAt(now.Add(time.Second - now.Sub(now.Truncate(time.Second))))
			return "shipping: " + shipStepNow(c, now), false
		}
		return "", false
	}
	if w := u.mcpWords(s.It.PaneID); w != "" {
		return w, true
	}
	if p, ok := u.prWaitOf(s.It); ok {
		what := p.Need.News
		if len(p.Need.Failed) > 0 {
			what = strings.Join(p.Need.Failed, ", ") + " failed"
			if p.Need.Failed[0] == "" {
				what = "checks failed"
			}
		}
		w := p.Need.PRWords
		return w.Short() + " " + w.Ref(p.Need.Number) + " · " + what, true
	}
	return "", false
}

func shipStepNow(c core.ApprovalCard, now time.Time) string {
	for _, it := range c.Items {
		if it.Result != core.ResultRunning {
			continue
		}
		if it.Progress != nil {
			if shown := core.ShownWaits(it.Progress.Waits, now); len(shown) > 0 {
				what, clock := core.WaitWords(shown[len(shown)-1], now)
				return what + " · " + clock
			}
		}
		switch it.Kind {
		case core.KindNewBranch:
			return "making the branch"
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

func (v *OverviewView) newerBar(u *WindowView, gtx layout.Context, s *OvShown) int {
	b := &v.Cards
	c := v.newer
	if b.showNewer.Clicked(gtx) {
		b.held = c
		v.Arrival.Arrive(s.It.PaneID, gtx.Now, true)
		v.newer = core.ApprovalCard{}
		u.WakeAt(gtx.Now)
	}
	dims := u.ProposalBar(gtx, "overview-newer:"+string(s.It.PaneID), "overview-show-newer", c, &b.showNewer, 28)
	return dims.Size.Y
}

func (v *OverviewView) replyBody(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	if g, _ := v.Arrival.Guarding(s.It.PaneID, gtx.Now); g {
		gtx = gtx.Disabled()
	}
	return u.ReplyTerminal(gtx, *s.Agent, false)
}
