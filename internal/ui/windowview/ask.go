package windowview

import (
	"fmt"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const askGap unit.Dp = 8

const askCursorRows = 4

const (
	askGrow   = 120 * time.Millisecond
	askTravel = unit.Dp(6)
)

type askItem struct {
	key   string
	Kind  uiview.SlotKind
	ref   core.AskRef
	at    time.Time
	card  core.ID
	group int
}

type askSpot struct {
	lo, hi int
	foot   bool
}

func (s askSpot) room() int { return max(s.hi-s.lo, 0) }

type askRoom struct {
	top, bottom           int
	guardTop, guardBottom int
	young                 bool
}

func askPlace(r askRoom, want, gap int) askSpot {
	top := askSpot{lo: r.top, hi: r.bottom}
	foot := askSpot{lo: r.top, hi: r.bottom, foot: true}
	if r.guardBottom > r.guardTop {
		top.hi = min(r.bottom, r.guardTop-gap)
		foot.lo = max(r.top, r.guardBottom+gap)
	}
	first, second := top, foot
	if r.young {
		first, second = foot, top
	}
	switch {
	case first.room() >= want:
		return first
	case second.room() >= want:
		return second
	case first.room() >= second.room():
		return first
	}
	return second
}

type PaneAsks struct {
	Items, next              []askItem
	sorted                   []askItem
	seenAt                   map[string]time.Time
	front                    string
	edge                     askEdge
	Folded                   bool
	small                    string
	head                     uiview.AskHeadParts
	foldFn, shrinkFn, growFn func()
	pickFn                   func(string)
	sheet                    asksheet.Sheet
	shown                    string
	landed                   time.Time
	Frame                    uint64
	onScreen                 bool
	termTop                  int
	spot                     askSpot
	spotFor                  string
	spotPane                 image.Point
	grown, leaving           time.Time
	cmdReturn                time.Time
	walked, swapped          bool
	fold, unfold, walk       widget.Clickable
	unfoldBtn                widget.Clickable
	drawn                    image.Rectangle
	spotFind                 bool
	pane                     core.ID
	home                     uiview.PromptHome
	sig                      string
	squeezed, overCursor     bool
	tight                    bool
	keysTag                  int
	sel                      int
	selSet                   bool
	tab                      kit.RegionWalk
	tabOn                    bool
	carry                    []string
	carryAt                  time.Time
	moved                    string
	handed                   []key.Event
	digitFrame               uint64
	away                     bool
	byHand, judgeable        bool
	byUser                   bool
	ghost                    askItem
	ghostAt                  time.Time
	hover                    gesture.Hover
	hovered                  bool
}

func (u *WindowView) PaneAsksOf(caller core.ID, home uiview.PromptHome) *PaneAsks {
	k := uiview.PromptKey{Caller: caller, Home: home}
	if u.Asks == nil {
		u.Asks = map[uiview.PromptKey]*PaneAsks{}
	}
	w := u.Asks[k]
	if w == nil {
		if len(u.Asks) > 64 {
			for k, x := range u.Asks {
				if x.Frame+600 < u.FrameN() {
					delete(u.Asks, k)
				}
			}
		}
		w = &PaneAsks{pane: caller, home: home}
		u.Asks[k] = w
	}
	return w
}

func (u *WindowView) collectPaneAsks(pane core.Pane, ag core.Agent, hasAgent bool, urg [uiview.SlotKinds]int8, home uiview.PromptHome, now time.Time, out []askItem) []askItem {
	st := u.PromptStateOf(pane.ID, home)
	st.Asks = st.Asks[:0]
	if urg[uiview.SlotPrompt] > 0 || home == uiview.PromptColumn || u.PromptCount(pane.ID) > 0 {
		st.Asks = u.CollectAsks(pane.ID, st.Asks)
	}
	for _, a := range st.Asks {
		if a.Ref.Kind == core.AskRead {
			if g := u.ReadGroupOf(st, a); len(g) > 0 && g[0].Ref != a.Ref {
				continue
			}
		}
		out = append(out, askItem{key: uiview.PromptID(a.Ref), Kind: uiview.SlotPrompt, ref: a.Ref, at: a.At, group: 1})
	}
	if home == uiview.PromptColumn {
		return out
	}
	return u.collectOtherAsks(pane, ag, hasAgent, urg, now, out)
}

func (u *WindowView) WalkAsks(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, urg [uiview.SlotKinds]int8, home uiview.PromptHome) *PaneAsks {
	w := u.PaneAsksOf(pane.ID, home)
	if w.Frame == u.FrameN() && u.FrameN() != 0 {
		return w
	}
	w.onScreen = w.Frame+1 == u.FrameN()
	w.Frame = u.FrameN()
	w.next = u.collectPaneAsks(pane, ag, hasAgent, urg, home, gtx.Now, w.next[:0])
	if w.seenAt == nil {
		w.seenAt = map[string]time.Time{}
	}
	arrived := false
	for i := range w.next {
		n := &w.next[i]
		seen, ok := w.seenAt[n.key]
		if !ok {
			seen, arrived = gtx.Now, true
			w.seenAt[n.key] = seen
		}
		if n.at.IsZero() {
			n.at = seen
		}
	}
	for k := range w.seenAt {
		if !slices.ContainsFunc(w.next, func(n askItem) bool { return n.key == k }) {
			delete(w.seenAt, k)
		}
	}
	sorted := append(w.sorted[:0], w.next...)
	w.sorted = sorted
	slices.SortStableFunc(sorted, func(a, b askItem) int {
		if a.group != b.group {
			return a.group - b.group
		}
		return a.at.Compare(b.at)
	})
	if w.ghost.key != "" && (!w.onScreen || !w.hovered && u.HandsAt().After(w.ghostAt) || slices.ContainsFunc(sorted, func(n askItem) bool { return n.key == w.ghost.key })) {
		w.ghost, w.shown = askItem{}, ""
	}
	if w.ghost.key == "" && w.onScreen && !w.Folded && strings.HasPrefix(w.shown, "card:") && !slices.ContainsFunc(sorted, func(n askItem) bool { return n.key == w.shown }) {
		if i := slices.IndexFunc(w.Items, func(n askItem) bool { return n.key == w.shown }); i >= 0 {
			if c, ok := u.itemCard(w.Items[i]); ok && c.State == core.CardWithdrawn {
				w.ghost, w.ghostAt = w.Items[i], gtx.Now
			}
		}
	}
	if w.ghost.key != "" {
		sorted = append([]askItem{w.ghost}, sorted...)
		w.front = w.ghost.key
	}
	if len(sorted) == 0 {
		w.Items = w.Items[:0]
		w.front, w.shown, w.Folded, w.spotFor, w.squeezed, w.overCursor = "", "", false, "", false, false
		w.small, w.leaving = "", time.Time{}
		w.ringNext("", gtx.Now)
		w.away = false
		return w
	}
	has := func(key string) bool {
		return key != "" && slices.ContainsFunc(sorted, func(n askItem) bool { return n.key == key })
	}
	keep := w.onScreen && !w.Folded
	front := ""
	switch {
	case keep && has(w.front):
		front = w.front
	case keep && has(w.shown):
		front = w.shown
	default:
		w.front = ""
		front = sorted[0].key
	}
	if w.front == "" {
		at := slices.IndexFunc(sorted, func(n askItem) bool { return n.key == front })
		walk := append(w.Items[:0], sorted[at])
		for i, n := range sorted {
			if i != at {
				walk = append(walk, n)
			}
		}
		w.Items = walk
	} else {
		w.Items = append(w.Items[:0], sorted...)
	}
	arm := false
	if arrived && (w.shown == "" || w.Folded) {
		was := w.Folded
		w.Folded, w.squeezed, w.overCursor, w.byHand = home != uiview.PromptColumn && u.readingElsewhere(pane.ID), false, false, false
		if !w.Folded && w.shown == "" {
			w.grown = gtx.Now
		}
		arm = was && !w.Folded
	}
	item := w.frontItem()
	sig := u.frontSig(pane.ID, home, item)
	switch {
	case item.key != w.shown:
		arm = true
		if w.shown != "" && gtx.Focused(&w.keysTag) {
			u.PromptGiveKeysBack(pane.ID)
		}
		w.ringNext(item.key, gtx.Now)
		w.shown, w.spotFor, w.byUser, w.byHand = item.key, "", false, false
	case sig != w.sig:
		arm = true
	}
	if arm {
		w.small = ""
	}
	w.sig = sig
	if arm {
		w.landed, w.swapped = gtx.Now, true
	}
	w.walked = false
	if item.Kind == uiview.SlotPrompt {
		u.PromptStateOf(pane.ID, home).Front = item.ref
	}
	u.askWindowFocus(gtx, pane.ID, w, item)
	return w
}

func (u *WindowView) frontSig(pane core.ID, home uiview.PromptHome, it askItem) string {
	switch it.Kind {
	case uiview.SlotPrompt:
		if it.ref.Kind != core.AskRead {
			return ""
		}
		st := u.PromptStateOf(pane, home)
		for i := range u.State().MCP.GitHubReads {
			if r := &u.State().MCP.GitHubReads[i]; r.ID == it.ref.ID {
				g := u.ReadGroupOf(st, uiview.PromptAsk{Ref: it.ref, At: r.At, Read: *r})
				return uiview.Itoa(len(g))
			}
		}
	case uiview.SlotApproval:
		if card, ok := u.itemCard(it); ok {
			_, notes := u.CardBatch(card)
			held := u.AskHeldProposal(card.ID)
			return fmt.Sprint(u.ApprovesOnAsk(card), len(card.Items), notes > 0, card.State, held)
		}
	}
	return ""
}

func (w *PaneAsks) frontItem() askItem {
	if w.front != "" {
		for _, it := range w.Items {
			if it.key == w.front {
				return it
			}
		}
		w.front = ""
	}
	if len(w.Items) == 0 {
		return askItem{}
	}
	return w.Items[0]
}

func (w *PaneAsks) Deaf(u *WindowView, now time.Time) bool {
	if !w.leaving.IsZero() {
		return true
	}
	if w.home == uiview.PromptOverview {
		if g, until := u.Overview.Arrival.Guarding(w.pane, now); g {
			u.WakeAt(until)
			return true
		}
	}
	held, until := uiview.JustCame(w.landed, now)
	if held {
		u.WakeAt(until)
	}
	return held
}

func (w *PaneAsks) PressDeaf(u *WindowView, now time.Time) bool {
	if !w.leaving.IsZero() {
		return true
	}
	if w.home == uiview.PromptOverview {
		if g, until := u.Overview.Arrival.Guarding(w.pane, now); g {
			u.WakeAt(until)
			return true
		}
	}
	held, until := uiview.JustCameForPress(w.landed, now)
	if held {
		u.WakeAt(until)
	}
	return held
}

func (u *WindowView) readingElsewhere(pane core.ID) bool {
	st := u.Term.State(pane)
	if st.scrolled > 0 || st.Find.Open || u.InfoShownFor(pane) {
		return true
	}
	if st.Slot.Opened || st.Slot.Details != "" {
		return true
	}
	if u.Shells() != nil {
		if t := u.Shells()(pane); t != nil {
			if s, ok := t.SelectionText(); ok && s != "" {
				return true
			}
		}
	}
	if _, ok := u.SendBackHere(pane); ok {
		return true
	}
	if card, ok := u.State().ProposalOf(pane); ok && u.NoteHere(card, "card") {
		return true
	}
	return false
}

func (u *WindowView) AskShown(pane core.ID, home uiview.PromptHome) bool {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	return w != nil && len(w.Items) > 0 && !w.Folded
}

func (u *WindowView) LayoutAsk(gtx layout.Context, pane core.Pane, size image.Point, top int, home uiview.PromptHome) {
	w := u.PaneAsksOf(pane.ID, home)
	w.termTop = top
	if len(w.Items) == 0 {
		w.drawn = image.Rectangle{}
		return
	}
	if w.fold.Clicked(gtx) {
		w.Folded, w.byHand = true, true
		u.WakeAt(gtx.Now)
	}
	if w.walk.Clicked(gtx) && len(w.Items) > 1 {
		w.walkOn()
		u.WakeAt(gtx.Now)
	}
	if !w.leaving.IsZero() && (w.Folded || gtx.Now.Sub(w.leaving) >= askGrow) {
		w.Folded, w.leaving = true, time.Time{}
	}
	if w.Folded || u.askInSheet(pane.ID, w.frontItem()) {
		w.drawn = image.Rectangle{}
		u.askTabGone(gtx, pane.ID, w)
		return
	}
	front := w.frontItem()
	st := u.Term.State(pane.ID)
	gap := gtx.Dp(askGap)
	r := askRoom{top: top + gap, bottom: size.Y - gap, young: st.scrollback == 0 && !st.altScreen}
	if st.Find.Open && !st.Scroll.find.Empty() {
		r.top = max(r.top, top+st.Scroll.find.Max.Y+gap)
	}
	if row := st.cursorRow - st.scrolled; st.cursorRow >= 0 && row >= 0 && st.rows > 0 && u.Term.CellH > 0 {
		inset, cell := gtx.Dp(theme.Pad), u.Term.CellH
		r.guardTop = top + inset + max(row-askCursorRows, 0)*cell
		r.guardBottom = top + inset + (row+1)*cell
	}
	diff := false
	if front.Kind == uiview.SlotApproval {
		if card, ok := u.itemCard(front); ok {
			diff = u.AskDiffOpen(card)
		}
	}
	w.edge.update(u, gtx, diff, size.X)
	width := u.askWidth(gtx, diff, size.X)
	if width <= 0 || r.bottom <= r.top {
		w.drawn = image.Rectangle{}
		return
	}
	least := 0
	measure := func(maxH int) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(maxH, 0))}
		if w.tight {
			cg = asksheet.Tight(cg)
		}
		u.AskShrink = 0
		dims := u.askCard(cg, pane, w, front, home)
		least = dims.Size.Y - u.AskShrink
		return m.Stop(), dims
	}
	var call op.CallOp
	var dims layout.Dimensions
	findOpen := st.Find.Open && !st.Scroll.find.Empty()
	if w.spotFor != front.key || w.spotPane != size || w.spotFind != findOpen {
		w.spotFind = findOpen
		w.tight = false
		call, dims = measure(r.bottom - r.top)
		if least > r.bottom-r.top {
			w.tight = true
			call, dims = measure(r.bottom - r.top)
		}
		w.spot = askPlace(r, dims.Size.Y, gap)
		if w.overCursor {
			w.spot = askSpot{lo: r.top, hi: r.bottom}
		}
		w.spotFor, w.spotPane = front.key, size
		if w.spot.room() < least && w.byUser && !w.overCursor {
			w.overCursor = true
			w.spot = askSpot{lo: r.top, hi: r.bottom}
		}
		if w.spot.room() < least {
			w.Folded, w.squeezed, w.spotFor, w.byHand = true, true, "", false
			w.drawn = image.Rectangle{}
			u.WakeAt(gtx.Now)
			return
		}
		if dims.Size.Y > w.spot.room() {
			call, dims = measure(w.spot.room())
		}
	} else {
		call, dims = measure(w.spot.room())
	}
	y := w.spot.lo
	if w.spot.foot {
		y = w.spot.hi - dims.Size.Y
	}
	x := gtx.Dp(uiview.AskSide)
	rect := image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x+dims.Size.X, y+dims.Size.Y)}
	if rect != w.drawn {
		u.WakeAt(gtx.Now)
	}
	w.drawn = rect
	at := rect.Min
	alpha := float32(1)
	if since := gtx.Now.Sub(w.grown); !u.ReduceMotion() && !uiview.StillFrames && since >= 0 && since < askGrow {
		f := easeOutCubic(float32(since) / float32(askGrow))
		travel := int(float32(gtx.Dp(askTravel)) * (1 - f))
		if w.spot.foot {
			at.Y += travel
		} else {
			at.Y -= travel
		}
		alpha = 0.25 + 0.75*f
		u.WakeAt(gtx.Now)
	}
	if !w.leaving.IsZero() {
		f := easeOutCubic(1 - float32(gtx.Now.Sub(w.leaving))/float32(askGrow))
		travel := int(float32(gtx.Dp(askTravel)) * (1 - f))
		if w.spot.foot {
			at.Y += travel
		} else {
			at.Y -= travel
		}
		alpha = 0.25 + 0.75*f
		u.WakeAt(gtx.Now)
	}
	if pane.ID == u.CornerPane() && home == uiview.PromptPane {
		if !w.spot.foot {
			u.PingsTop = max(u.PingsTop, rect.Max.Y)
		} else if u.PingsBottom == 0 || rect.Min.Y < u.PingsBottom {
			u.PingsBottom = rect.Min.Y
		}
	}
	func() {
		defer op.Offset(at).Push(gtx.Ops).Pop()
		if alpha < 1 {
			defer paint.PushOpacity(gtx.Ops, alpha).Pop()
		}
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: w, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}); !ok {
				break
			}
		}
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		event.Op(gtx.Ops, w)
		w.hovered = w.hover.Update(gtx.Source)
		w.hover.Add(gtx.Ops)
		area.Pop()
		call.Add(gtx.Ops)
	}()
	w.edge.layout(gtx, pane.ID, rect.Max.X, rect.Min.Y, rect.Dy())
}

func (u *WindowView) askAtTop(pane core.ID) (image.Rectangle, bool) {
	for _, home := range []uiview.PromptHome{uiview.PromptPane, uiview.PromptOverview} {
		w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
		if w == nil || w.Frame != u.FrameN() || w.drawn.Empty() || w.spot.foot {
			continue
		}
		return w.drawn.Sub(image.Pt(0, w.termTop)), true
	}
	return image.Rectangle{}, false
}

func (u *WindowView) AskAtFoot(pane core.ID, home uiview.PromptHome) (image.Rectangle, bool) {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || w.drawn.Empty() || !w.spot.foot {
		return image.Rectangle{}, false
	}
	return w.drawn, true
}

func (u *WindowView) AskDrawnAt(pane core.ID, home uiview.PromptHome) (image.Rectangle, bool) {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || w.drawn.Empty() {
		return image.Rectangle{}, false
	}
	return w.drawn, true
}

func (u *WindowView) AskCardsUp() (up, placeUnknown bool) {
	for k, w := range u.Asks {
		if w == nil || len(w.Items) == 0 || w.Folded || w.Frame+1 < u.FrameN() {
			continue
		}
		up = true
		placeUnknown = placeUnknown || k.Home != uiview.PromptPane
	}
	return up, placeUnknown
}

func (u *WindowView) AskInSheet(pane core.ID, home uiview.PromptHome) bool {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	return w != nil && len(w.Items) > 0 && u.askInSheet(pane, w.frontItem())
}

func (u *WindowView) askInSheet(pane core.ID, front askItem) bool {
	if front.Kind != uiview.SlotApproval {
		return false
	}
	card, ok := u.itemCard(front)
	if !ok {
		return false
	}
	if u.ProposalCard == card.ID {
		return true
	}
	if u.ProposalComes(card) {
		return true
	}
	sheet, ok := u.LargeCard()
	return ok && sheet.ID == card.ID
}

func (u *WindowView) AskFrontCard(w *PaneAsks) (core.ApprovalCard, bool) {
	return u.itemCard(w.frontItem())
}

func (u *WindowView) itemCard(it askItem) (core.ApprovalCard, bool) {
	if it.Kind != uiview.SlotApproval || it.card == "" {
		return core.ApprovalCard{}, false
	}
	return u.State().Card(it.card)
}

func easeOutCubic(f float32) float32 {
	f = 1 - min(max(f, 0), 1)
	return 1 - f*f*f
}

func (u *WindowView) askCard(gtx layout.Context, pane core.Pane, w *PaneAsks, front askItem, home uiview.PromptHome) layout.Dimensions {
	id := "ask:" + string(pane.ID)
	keys := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &w.keysTag)
	keys.Pop()
	u.askTab(gtx, pane.ID, w, front, home, id)
	return u.TabPart(gtx, id, func(gtx layout.Context) layout.Dimensions {
		return u.askCardSheet(gtx, pane, w, front, home, id)
	})
}

func (u *WindowView) askTab(gtx layout.Context, pane core.ID, w *PaneAsks, front askItem, home uiview.PromptHome, id string) {
	var answers event.Tag = &w.keysTag
	if front.Kind == uiview.SlotPrompt {
		answers = &u.PromptStateOf(pane, home).Tag
	}
	on := u.WalkPart(gtx, &w.tab, id, answers)
	if w.tabOn && !on && !gtx.Focused(answers) && u.KeyboardNowhere(gtx) {
		u.PromptGiveKeysBack(pane)
	}
	w.tabOn = on
}

func (u *WindowView) askTabGone(gtx layout.Context, pane core.ID, w *PaneAsks) {
	if !w.tabOn {
		return
	}
	if u.KeyboardNowhere(gtx) {
		u.PromptGiveKeysBack(pane)
		w.tabOn = false
		return
	}
	w.tabOn = slices.ContainsFunc(w.tab.Stops(), func(t event.Tag) bool { return gtx.Focused(t) })
}

func (u *WindowView) askCardSheet(gtx layout.Context, pane core.Pane, w *PaneAsks, front askItem, home uiview.PromptHome, id string) layout.Dimensions {
	return u.Surface(gtx, gtx.Dp(asksheet.Radius), u.Area(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return asksheet.Pad(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			switch front.Kind {
			case uiview.SlotPrompt:
				u.SetAskHead(u.askHeadParts(pane.ID, w))
				defer u.SetAskHead(nil)
				return u.Prompt(gtx, pane.ID, home)
			}
			ag, _ := u.State().AgentForPane(pane.ID)
			if front.Kind == uiview.SlotHoldAsk {
				return u.holdAskCard(gtx, pane, ag, w, id)
			}
			if front.Kind == uiview.SlotScript {
				return u.askScriptCard(gtx, pane, w, front, id)
			}
			if front.Kind == uiview.SlotRestart && strings.HasPrefix(front.key, mcpRestartKey) {
				if a, ok := u.McpRestartAsk(pane, ag); ok {
					return u.askRemEnvSheet(gtx, pane, w, a, func(p asksheet.Press) { u.McpRestartAnswer(pane, p) })
				}
			}
			if front.Kind == uiview.SlotRestart {
				if a, ok := u.RestartAsk(pane, ag); ok {
					return u.askRestartCard(gtx, pane, w, front, a)
				}
			}
			if front.Kind == uiview.SlotMCPNew {
				if a, ok := u.McpNewAsk(pane, ag); ok {
					return u.askMcpNewCard(gtx, pane, w, a)
				}
			}
			if front.Kind == uiview.SlotApproval {
				if card, ok := u.itemCard(front); ok && u.ApprovesOnAsk(card) {
					return u.askCardOfChange(gtx, pane, ag, w, card, id)
				}
			}
			return u.askViewCard(gtx, pane, ag, w, front, id)
		})
	}))
}

func (u *WindowView) askFoldControl(w *PaneAsks, id string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Tipped(gtx, "tooltip:"+id+":fold", "Fold", func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &w.fold, id+":fold", u.Icons().Hide, false, 22)
			})
		})
	}
}

func (u *WindowView) askHeadParts(pane core.ID, w *PaneAsks) *uiview.AskHeadParts {
	h := &w.head
	h.Fold = w.foldFn
	if h.Fold == nil {
		w.foldFn = func() {
			w.byHand = true
			if w.home != uiview.PromptColumn && !u.ReduceMotion() && !uiview.StillFrames {
				w.leaving = u.Now()
			} else {
				w.Folded = true
			}
			u.WakeAt(u.Now())
		}
		w.shrinkFn = func() {
			w.small, w.spotFor = w.frontItem().key, ""
			u.WakeAt(u.Now())
		}
		w.growFn = func() {
			w.small, w.spotFor = "", ""
			u.WakeAt(u.Now())
		}
		w.pickFn = func(key string) {
			w.walked, w.front = true, key
			u.WakeAt(u.Now())
		}
		h.Fold = w.foldFn
	}
	h.Shrink, h.Grow, h.Pick = w.shrinkFn, w.growFn, w.pickFn
	h.Small = w.small != "" && w.small == w.frontItem().key
	h.Then = h.Then[:0]
	front := w.frontItem()
	for _, it := range w.Items {
		if it.key == front.key {
			continue
		}
		h.Then = append(h.Then, asksheet.Then{ID: it.key, Title: uiview.UpperFirst(u.askTitle(pane, it))})
	}
	return h
}

func (u *WindowView) askWalk(gtx layout.Context, pane core.ID, w *PaneAsks, id string) layout.Dimensions {
	n := len(w.Items)
	if n < 2 {
		return layout.Dimensions{}
	}
	front := w.frontItem()
	at := slices.IndexFunc(w.Items, func(it askItem) bool { return it.key == front.key })
	next := w.Items[(at+1)%n]
	words := strconv.Itoa(at+1) + " of " + strconv.Itoa(n) + " asks · next: " + u.askTitle(pane, next)
	return u.QuietControl(gtx, &w.walk, id+":walk", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
				l.MaxLines = 1
				return kit.LabelledBox(id+":walk-words", l.Layout)(gtx)
			}),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Collapsed, 12, theme.TextDim)
			}),
		)
	})
}

func (u *WindowView) askTitle(pane core.ID, it askItem) string {
	if it.Kind == uiview.SlotPrompt {
		switch it.ref.Kind {
		case core.AskHeld:
			if c, ok := u.State().Card(it.ref.ID); ok && len(c.Items) > 0 {
				x := c.Items[0]
				return "call " + core.MCPServerWords(x.Param(core.MCPParamServer)) + " · " + x.Param(core.MCPParamTool)
			}
		case core.AskClaude:
			for i := range u.State().MCP.Asks {
				if x := &u.State().MCP.Asks[i]; x.ID == it.ref.ID {
					return "call " + core.MCPServerWords(x.Server) + " · " + x.Tool
				}
			}
		case core.AskRead:
			for i := range u.State().MCP.GitHubReads {
				if r := &u.State().MCP.GitHubReads[i]; r.ID == it.ref.ID {
					a := uiview.PromptAsk{Ref: it.ref, At: r.At, Read: *r}
					if g := u.ReadGroupOf(u.PromptStateOf(pane, uiview.PromptPane), a); len(g) > 0 {
						return "read on GitHub: " + uiview.AndWords(uiview.GroupObjects(g))
					}
					return r.Act()
				}
			}
		}
		return ""
	}
	if ask, ok := u.scriptAskOf(it); ok {
		return core.ScriptAskTitle(u.scriptSpaceName(ask), ask.Script)
	}
	if card, ok := u.itemCard(it); ok && card.Open() && !card.IsShip() {
		if len(card.Items) == 1 {
			return card.Items[0].Title
		}
		return uiview.Changes(len(card.Items)) + ": " + card.Items[0].Title + ", …"
	}
	_, _, p, ok := u.State().Pane(pane)
	if !ok {
		return ""
	}
	ag, _ := u.State().AgentForPane(pane)
	return kit.LowerFirst(u.SlotTitle(p, ag, &u.Term.State(pane).Slot, it.Kind))
}

func (u *WindowView) AskPrimary(pane core.ID, home uiview.PromptHome) bool {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || len(w.Items) == 0 {
		return false
	}
	now := u.Now()
	held := u.KeyRepeat() || !w.cmdReturn.IsZero() && now.Sub(w.cmdReturn) < backHoldRepeat
	w.cmdReturn = now
	if !held {
		u.SetKeyAnswered(key.NameReturn)
	}
	if w.ringMoved() && !held && !w.Deaf(u, now) {
		defer w.answeredOnKeys(now)
	}
	if w.Folded && !w.judgeable {
		if !held {
			u.askUnfoldPressed(layout.Context{Now: now}, w)
		}
		return true
	}
	front := w.frontItem()
	switch front.Kind {
	case uiview.SlotPrompt:
		p, ok := u.PromptOf(pane, home, now)
		if !ok || p.Leaks {
			return false
		}
		if held || w.Deaf(u, now) {
			return true
		}
		return u.PromptAllowOnce(pane, home)
	case uiview.SlotApproval:
		if card, ok := u.itemCard(front); ok && u.ApprovesOnAsk(card) {
			row, handFoot := uiview.HandInFoot(card)
			switch {
			case held:
			case card.IsShip():
				u.reviewOnAsk(card, home == uiview.PromptOverview)
			case handFoot:
				u.handOpenOnAsk(card, row)
			default:
				u.approveOnAsk(card)
			}
			return true
		}
	case uiview.SlotMCPNew:
		if !held && !w.Deaf(u, now) {
			if _, _, p, ok := u.State().Pane(pane); ok {
				u.McpNewAnswer(p, asksheet.Press{Kind: asksheet.PressYes})
				u.askAnswered(w, uiview.StripAction{})
			}
		}
		return true
	case uiview.SlotScript:
		if ask, ok := u.scriptAskOf(front); ok && !held && !w.Deaf(u, now) {
			u.answerScript(w, ask, asksheet.Press{Kind: asksheet.PressYes})
		}
		return true
	case uiview.SlotRestart:
		if !w.Folded && !strings.HasPrefix(front.key, mcpRestartKey) && !u.Term.State(pane).KeepsRun() {
			if _, _, p, ok := u.State().Pane(pane); ok && !held && !w.Deaf(u, now) {
				u.RestartAnswer(p, asksheet.Press{Kind: asksheet.PressYes})
				u.askAnswered(w, uiview.StripAction{})
			}
			return true
		}
	}
	_, _, p, ok := u.State().Pane(pane)
	if !ok {
		return false
	}
	ag, _ := u.State().AgentForPane(pane)
	v := u.askViewOf(layout.Context{Now: now}, p, ag, front)
	main, ok := askMain(v)
	if !ok || main.Chord == "" {
		return false
	}
	if !held && !w.Deaf(u, now) && !main.Busy {
		main.Do()
	}
	return true
}

func (u *WindowView) askTakesReturn(pane core.ID, home uiview.PromptHome) bool {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || len(w.Items) == 0 {
		return false
	}
	front := w.frontItem()
	switch front.Kind {
	case uiview.SlotPrompt:
		p, ok := u.PromptOf(pane, home, u.Now())
		return ok && !p.Leaks
	case uiview.SlotApproval:
		if card, ok := u.itemCard(front); ok && u.ApprovesOnAsk(card) {
			return true
		}
	case uiview.SlotScript, uiview.SlotMCPNew:
		return !u.Term.State(pane).KeepsRun()
	}
	_, _, p, ok := u.State().Pane(pane)
	if !ok {
		return false
	}
	ag, _ := u.State().AgentForPane(pane)
	main, ok := askMain(u.askViewOf(layout.Context{Now: u.Now()}, p, ag, front))
	return ok && main.Chord != ""
}

func (u *WindowView) AskRowView(gtx layout.Context, pane core.Pane, w *PaneAsks, home uiview.PromptHome) uiview.SlotView {
	if w.unfold.Clicked(gtx) || w.unfoldBtn.Clicked(gtx) {
		u.askUnfold(gtx, w)
	}
	front := w.frontItem()
	id := "ask-row:" + string(pane.ID)
	v := uiview.SlotView{Strip: id, Accent: theme.Batch, Icon: u.Icons().Lock, IconInk: theme.Batch, TextID: id, Ink: theme.Text, Bold: true, Press: &w.unfold,
		Unfold: &w.unfoldBtn, UnfoldID: id + ":unfold"}
	switch front.Kind {
	case uiview.SlotPrompt:
		st, a, ok := u.PromptFront(pane.ID, home)
		if !ok {
			return v
		}
		group := u.ReadGroupOf(st, a)
		v.Text, v.Note = u.AskHeadOf(a, group), promptArgsLine(a)
		leaks := uiview.PromptLeaks(a)
		if len(group) > 0 {
			v.Note = ""
			leaks = slices.ContainsFunc(group, uiview.PromptLeaks)
		}
		if leaks {
			v.Accent, v.IconInk, v.NoteInk = uiview.SbAmber(), uiview.SbAmber(), uiview.SbAmber()
			v.Note = uiview.LeakWords(a.Read)
			if i := slices.IndexFunc(group, uiview.PromptLeaks); i >= 0 {
				v.Note = uiview.LeakWords(group[i].Read)
			}
			return v
		}
		main := uiview.StripAction{Id: id + ":allow-once", Label: "Allow Once", Primary: true, Do: func() {
			if w.Deaf(u, u.Now()) {
				return
			}
			if p, ok := u.PromptOf(pane.ID, home, u.Now()); ok {
				u.PromptAllow(p, core.ScopeOnce)
			}
		}}
		if a.Ref.Kind == core.AskHeld {
			if why := a.Card.Blocked(); why != "" {
				main.Off = uiview.UpperFirst(why)
			}
		}
		if !u.Term.State(pane.ID).KeepsRun() && main.Off == "" {
			main.Chord = u.BarChord()
		}
		v.Actions = []uiview.StripAction{main}
		room := gtx.Constraints.Max.X - gtx.Dp(260)
		w.judgeable = w.byHand || a.Ref.Kind == core.AskRead ||
			u.TextWidth(gtx, theme.FontUIBold, theme.TextSize, v.Text)+u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, v.Note) <= room
	default:
		ag, _ := u.State().AgentForPane(pane.ID)
		x := u.askViewOf(gtx, pane, ag, front)
		if front.Kind == uiview.SlotPR {
			for i := range x.Actions {
				if a := &x.Actions[i]; strings.HasSuffix(a.Id, ":send") {
					do := a.Do
					a.Do = func() {
						u.askUnfold(gtx, w)
						if !u.PrSendShown(ag.WorktreeID, ag.ID) {
							do()
						}
					}
				}
			}
		}
		u.askViewInput(gtx, w, x)
		v.Accent, v.Icon, v.IconInk, v.Loading = x.Accent, x.Icon, x.IconInk, x.Loading
		if v.Icon == nil {
			v.Icon, v.IconInk = u.Icons().Lock, theme.Batch
		}
		v.Strip, v.Text, v.Note, v.NoteInk = x.Strip, x.Text, x.Note, x.NoteInk
		if front.Kind == uiview.SlotApproval {
			if card, ok := u.itemCard(front); ok && u.ApprovesOnAsk(card) {
				x.Actions = []uiview.StripAction{u.approveOnAskAction(card)}
				if _, only := card.HandRows(); only {
					x.Actions = nil
					if row, ok := uiview.HandInFoot(card); ok {
						x.Actions = []uiview.StripAction{u.handOpenOnAskAction(card, row)}
					}
				}
				if card.IsShip() {
					x.Actions[0] = u.reviewOnAskAction(card, home == uiview.PromptOverview)
				}
				v.Text = u.CardTitle(card)
			}
		}
		if main, ok := askMain(x); ok {
			v.Actions = []uiview.StripAction{main}
		}
		w.judgeable = w.byHand
		if u.askInSheet(pane.ID, front) {
			v.Note, v.NoteInk = kit.LowerFirst(uiview.InSheetWords), theme.TextDim
			if card, ok := u.itemCard(front); ok && card.ID == u.ProposalCard {
				v.Note = kit.LowerFirst(uiview.InFieldWords)
			} else if ok && u.ProposalComes(card) {
				v.Note = kit.LowerFirst(uiview.FieldComingWords)
			}
			v.Actions, v.Unfold, v.Press = nil, nil, nil
			return v
		}
	}
	if !w.judgeable {
		un := uiview.StripAction{Id: id + ":unfold", Label: "Unfold", Primary: true, Do: func() { u.askUnfoldPressed(gtx, w) }}
		if !u.Term.State(pane.ID).KeepsRun() {
			un.Chord = u.BarChord()
		}
		v.Actions, v.Unfold = []uiview.StripAction{un}, nil
	}
	return v
}

func (u *WindowView) askUnfoldPressed(gtx layout.Context, w *PaneAsks) {
	u.askUnfold(gtx, w)
	w.landed, w.swapped = gtx.Now, true
}

func (u *WindowView) approveOnAskAction(card core.ApprovalCard) uiview.StripAction {
	return uiview.StripAction{Id: "card:" + string(card.Caller) + ":approve", Label: u.LiveCard(card).ActionLabel(), Primary: true, Chord: u.BarChord(), Do: func() {
		u.approveOnAsk(card)
	}}
}

func (u *WindowView) handOpenOnAskAction(card core.ApprovalCard, row core.ApprovalItem) uiview.StripAction {
	return uiview.StripAction{Id: "card:" + string(card.Caller) + ":" + uiview.HandOpenName, Label: uiview.HandOpenLabel, Primary: true, Chord: u.BarChord(), Do: func() {
		u.handOpenOnAsk(card, row)
	}}
}

func (u *WindowView) handOpenOnAsk(card core.ApprovalCard, row core.ApprovalItem) {
	if u.AskDeafFor(card.Caller, u.Now()) || u.CardDeaf(card, u.Now()) {
		return
	}
	u.OpenAskedWorktree(card, row)
}

func (u *WindowView) reviewOnAskAction(card core.ApprovalCard, inCard bool) uiview.StripAction {
	return uiview.StripAction{Id: "card:" + string(card.Caller) + ":" + uiview.ShipReviewName, Label: uiview.ShipReviewLabel, Primary: true, Chord: u.BarChord(), Do: func() {
		u.reviewOnAsk(card, inCard)
	}}
}

func (u *WindowView) reviewOnAsk(card core.ApprovalCard, inCard bool) bool {
	if !card.IsShip() || u.AskDeafFor(card.Caller, u.Now()) {
		return false
	}
	u.ReviewShip(card, inCard)
	return true
}

func (u *WindowView) ReviewShip(card core.ApprovalCard, inCard bool) {
	wt := card.ShipFor()
	if wt == "" {
		return
	}
	if inCard && u.Overview.reviewInPlace(u, card) {
		return
	}
	u.Sink().Push(core.OpenShip{WorktreeID: wt})
}

func (u *WindowView) approveOnAsk(card core.ApprovalCard) bool {
	if u.AskDeafFor(card.Caller, u.Now()) || u.CardDeaf(card, u.Now()) || !card.Open() || card.Blocked() != "" || u.State().CardPreparing(card) {
		return false
	}
	_, notes := u.CardBatch(card)
	u.cardDecide(card, false, u.Now())
	if notes == 0 {
		u.ApprovedOnAsk(card.ID)
	}
	return true
}

func promptArgsLine(a uiview.PromptAsk) string {
	var parts []string
	switch a.Ref.Kind {
	case core.AskHeld:
		it := a.Card.Items[0]
		for _, k := range slices.Sorted(maps.Keys(it.Params)) {
			if name, ok := strings.CutPrefix(k, "arg."); ok {
				parts = append(parts, name+": "+strconv.Quote(oneLine(it.Params[k])))
			}
		}
	case core.AskClaude:
		for _, f := range a.Ask.Fields {
			parts = append(parts, f.Name+": "+oneLine(f.Value))
		}
		if len(parts) == 0 && a.Ask.Args != "" {
			parts = strings.Split(a.Ask.Args, "\n")
		}
	case core.AskRead:
		return uiview.ReadFacts(a.Read)
	}
	return oneLine(strings.Join(parts, ", "))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (u *WindowView) RestingView(gtx layout.Context, pane core.Pane) uiview.SlotView {
	st := u.SandboxTabOf(pane.ID)
	if st.Chip.Clicked(gtx) {
		u.OpenAgentInfo(pane.ID)
	}
	s := &u.Term.State(pane.ID).Slot
	run := s.Run
	if s.RestingID == "" {
		s.RestingID, s.ChipID = "resting:"+string(pane.ID), "sandbox-chip:"+string(pane.ID)
	}
	v := uiview.SlotView{Strip: s.RestingID, Accent: theme.BorderLight, Icon: u.SbIcons().Types[core.SandboxNone], IconInk: theme.TextDim,
		TextID: s.ChipID, Text: "No sandbox", Ink: theme.Text, Note: "runs as you on this Mac and asks before it acts",
		Press: &st.Chip, Opened: u.InfoShownFor(pane.ID)}
	if _, wt, _, ok := u.State().Pane(pane.ID); ok && wt.RemEnv != "" {
		name := "a remote environment"
		if h, ok := u.State().RemEnv(wt.RemEnv); ok {
			name = h.Name
		}
		if pane.Kind == core.PaneShell {
			v.Icon, v.Text, v.Note, v.Press = u.Icons().Server, name, "", nil
			if pane.RemEnvLinkDown {
				v.Note = u.reachNote(pane)
			}
			return v
		}
		v.Icon, v.Text, v.Note = u.Icons().Server, "Docker on "+name, "runs there, in a container"
		if sp, _, _, ok := u.State().Pane(pane.ID); ok && sp.Sandbox.NoNetworkOnRemEnv() {
			v.Note = "runs there, in a container with no network: bento can't keep it off " + name + "'s local network"
			if h, ok := u.State().RemEnv(wt.RemEnv); ok && h.Revision >= core.RemEnvNetworkSince {
				v.Note = "runs there, in a container; its network goes through bento's server there"
			}
		}
		state := u.PaneNotRunning(pane)
		if state != "" {
			v.Note = state
		}
		withState := func(words string) string {
			if state == "" {
				return words
			}
			return state + " · " + words
		}
		if pane.JoinedFrom != "" {
			from := "started from " + pane.JoinedFrom
			waits := slices.ContainsFunc(u.State().MCPAsksOf(pane.ID), func(x core.MCPAsk) bool {
				return u.State().WaitsFor(core.AskRef{Kind: core.AskClaude, ID: x.ID}) != ""
			})
			switch ag, ok := u.State().AgentForPane(pane.ID); {
			case waits:
				from += " · waits for " + pane.JoinedFrom
			case len(u.State().MCPAsksOf(pane.ID)) > 0:
				from += " · to allow"
			case ok && u.State().AgentStatus(&ag) == core.Blocked:
				from += " · to allow"
			}
			v.Note = withState(from)
		}
		if pane.RemEnvAnswered != "" {
			v.Note, v.NoteInk = withState(pane.RemEnvAnswered), theme.Text
		}
		if w, ok := u.RemEnvCopy(pane.ID); ok && !w.Fresh {
			v.Note, v.NoteInk = "claude copied "+kit.Plural(utf8.RuneCountInString(w.Text), "character", "characters"), theme.Text
			v.Actions = append([]uiview.StripAction{u.remEnvCopyAction(pane, w.Text)}, v.Actions...)
		}
		if pane.RemEnvLinkDown {
			v.Note, v.NoteInk = u.reachNote(pane), theme.TextDim
		}
		return v
	}
	typ := pane.Sandbox.Type
	if typ == "" && run.Sb.On() {
		typ = run.Sb.Type
	}
	state := u.PaneNotRunning(pane)
	if typ != "" && typ != core.SandboxNone {
		v.Icon, v.Text, v.Note = u.SbIcons().Types[typ], typ.Name(), kit.CmpOr(state, "starting")
		return v
	}
	v.IconTip = uiview.NoSandboxTip
	if state != "" {
		v.Text, v.Note = "This Mac", state
	}
	return v
}

const (
	DidntStart     = "didn't start"
	NotAttached    = "not attached"
	StartCancelled = "cancelled"
	WaitsForSignIn = "waits for you"
	FileWaitsWord  = WaitsForSignIn
)

func neverRanWord(pane *core.Pane) string {
	if pane == nil {
		return ""
	}
	switch {
	case pane.StopLeft != nil:
		return StopLeftWord(*pane)
	case uiview.NotAttached(*pane):
		return NotAttached
	case pane.StartErrorWaits:
		return FileWaitsWord
	case pane.Sandbox.StartCancelled():
		return StartCancelled
	case uiview.StartStopped(*pane):
		return DidntStart
	case pane.Sandbox.Phase == core.PhasePreparing, pane.Sandbox.Phase == core.PhaseBuilding, pane.Sandbox.Phase == core.PhaseNeedsGrant:
		return ""
	case pane.StartErrorStopped:
		return "stopped for a move"
	case pane.StartError != "":
		return DidntStart
	}
	return ""
}

func StopLeftWord(pane core.Pane) string {
	left := pane.StopLeft
	if left == nil {
		return ""
	}
	place := kit.CmpOr(left.Place, core.ThisMac)
	if left.TakenUp {
		return "running " + core.RunsOn(place) + ", not heard from since the Stop"
	}
	if left.Silent {
		return "may still run " + core.RunsOn(place)
	}
	return "being ended " + core.RunsOn(place)
}

func (u *WindowView) PaneNotRunning(pane core.Pane) string {
	if f, waits := EngineWaits(u.State(), pane); waits {
		if f.Phase == core.EnginePhaseBack && pane.Kind == core.PaneAgent {
			return "starting"
		}
		return "not running"
	}
	if pane.RemEnvLinkDown {
		return u.reachNote(pane)
	}
	if pane.RemEnvEnded {
		return "ended there"
	}
	if why := neverRanWord(&pane); why != "" {
		return why
	}
	if pane.Starting.SignIn != nil {
		return WaitsForSignIn
	}
	switch pane.Sandbox.Phase {
	case core.PhasePreparing, core.PhaseBuilding, core.PhaseNeedsGrant:
		return "starting"
	}
	var t uiview.Terminal
	if u.Shells() != nil {
		t = u.Shells()(pane.ID)
	}
	if uiview.StartActive(pane) {
		if t == nil {
			return "starting"
		}
		if _, exited := t.ExitCode(); !exited {
			return ""
		}
	}
	if t == nil {
		if pane.RemEnvTerm != "" && !pane.RemEnvEnded {
			return ""
		}
		return "not running"
	}
	if _, exited := t.ExitCode(); exited {
		return "not running"
	}
	return ""
}

func (u *WindowView) AskInPlace(gtx layout.Context, pane core.Pane, home uiview.PromptHome) layout.Dimensions {
	w := u.PaneAsksOf(pane.ID, home)
	if w.fold.Clicked(gtx) {
		w.Folded, w.byHand = true, true
		u.WakeAt(gtx.Now)
	}
	if w.walk.Clicked(gtx) && len(w.Items) > 1 {
		w.walkOn()
		u.WakeAt(gtx.Now)
	}
	if len(w.Items) == 0 || w.Folded {
		u.askTabGone(gtx, pane.ID, w)
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	return u.askCard(gtx, pane, w, w.frontItem(), home)
}

func (w *PaneAsks) walkOn() {
	w.walked = true
	at := slices.IndexFunc(w.Items, func(it askItem) bool { return it.key == w.frontItem().key })
	w.front = w.Items[(at+1)%len(w.Items)].key
}

func (u *WindowView) TakeAskKeys(gtx layout.Context, pane core.ID) bool {
	return u.askTakeKeys(gtx, pane)
}

func (u *WindowView) askTakeKeys(gtx layout.Context, pane core.ID) bool {
	home := uiview.PromptHomeOf(pane)
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || len(w.Items) == 0 {
		return false
	}
	w.ringEnd()
	if w.Folded {
		u.askUnfold(gtx, w)
		if w.frontItem().Kind == uiview.SlotPrompt {
			u.PromptStateOf(pane, home).TakeKeys = true
		}
		u.WakeAt(gtx.Now)
		return true
	}
	if w.frontItem().Kind != uiview.SlotPrompt {
		w.selSet = false
		gtx.Execute(key.FocusCmd{Tag: &w.keysTag})
		u.WakeAt(gtx.Now)
		return true
	}
	return u.PromptTakeKeys(gtx, pane)
}

func (u *WindowView) KeyRing(gtx layout.Context, key event.Tag, dims layout.Dimensions) {
	u.RingHere(gtx, key, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius))
}

func (u *WindowView) askKeys(gtx layout.Context, pane core.ID, w *PaneAsks, n, main int) (pressed, lit int) {
	pressed, lit, _ = u.askKeysDigits(gtx, pane, w, n, main, 0)
	return pressed, lit
}

var askDigits = [...]key.Name{"1", "2", "3", "4"}

func (u *WindowView) askKeysDigits(gtx layout.Context, pane core.ID, w *PaneAsks, n, main, more int) (pressed, lit, digit int) {
	pressed, digit = -1, -1
	real := gtx.Focused(&w.keysTag)
	focused := (real || w.ringMoved()) && n > 0
	if !focused {
		w.selSet = false
	} else if !w.selSet || w.sel >= n {
		w.sel, w.selSet = max(main, 0), true
	}
	gone := false
	read := func(e key.Event) {
		switch e.Name {
		case askDigits[0], askDigits[1], askDigits[2], askDigits[3]:
			i := int(e.Name[0] - '1')
			if i >= more || e.Repeat || w.Deaf(u, gtx.Now) {
				return
			}
			u.SetKeyAnswered(e.Name)
			digit = i
		case key.NameLeftArrow:
			w.sel = max(w.sel-1, 0)
		case key.NameRightArrow:
			w.sel = min(w.sel+1, n-1)
		case key.NameReturn, key.NameEnter:
			if e.Repeat || w.Deaf(u, gtx.Now) {
				return
			}
			u.SetKeyAnswered(e.Name)
			pressed = w.sel
		case key.NameEscape:
			w.selSet = false
			u.PromptGiveKeysBack(pane)
			gone = true
		}
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &w.keysTag},
			key.Filter{Focus: &w.keysTag, Name: key.NameLeftArrow},
			key.Filter{Focus: &w.keysTag, Name: key.NameRightArrow},
			key.Filter{Focus: &w.keysTag, Name: key.NameReturn},
			key.Filter{Focus: &w.keysTag, Name: key.NameEnter},
			key.Filter{Focus: &w.keysTag, Name: key.NameEscape},
			key.Filter{Focus: &w.keysTag, Name: askDigits[0]},
			key.Filter{Focus: &w.keysTag, Name: askDigits[1]},
			key.Filter{Focus: &w.keysTag, Name: askDigits[2]},
			key.Filter{Focus: &w.keysTag, Name: askDigits[3]},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || !real || n == 0 || gone {
			continue
		}
		read(e)
	}
	if gone {
		return -1, -1, -1
	}
	if n > 0 {
		for _, e := range w.ringKeys() {
			if pressed >= 0 || digit >= 0 {
				break
			}
			read(e)
		}
	}
	if !focused {
		return -1, -1, -1
	}
	if pressed >= 0 || digit >= 0 {
		lit := w.sel
		w.answeredOnKeys(gtx.Now)
		if real {
			u.PromptGiveKeysBack(pane)
		}
		return pressed, lit, digit
	}
	return pressed, w.sel, digit
}

func (u *WindowView) askKeysHint(gtx layout.Context, pane core.ID, id string, keys bool) layout.Dimensions {
	if u.OverviewInside() && u.State().InFront() == pane {
		return layout.Dimensions{}
	}
	chord := u.Hint(keymap.PromptKeys)
	text := chord + " to choose with the keyboard"
	switch {
	case keys && u.AskRing(uiview.PromptKey{Caller: pane, Home: uiview.PromptHomeOf(pane)}):
		text = "← → and " + keymap.KeyWord(key.NameReturn) + " · any other key goes to the terminal"
	case keys:
		text = "← → and " + keymap.KeyWord(key.NameReturn) + " · Tab the rest · Esc gives the keyboard back"
	case chord == "":
		return layout.Dimensions{}
	case u.Term.State(pane).KeepsRun():
		text = chord + " to answer"
	}
	return layout.Inset{Top: theme.PadSmall, Left: uiview.PromptIndent}.Layout(gtx, u.Area(id+":keys", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, text).Layout))
}

func (u *WindowView) askUnfold(gtx layout.Context, w *PaneAsks) {
	w.Folded, w.grown, w.spotFor, w.small, w.leaving = false, gtx.Now, "", "", time.Time{}
	w.overCursor, w.byUser = w.squeezed, true
	if w.home != uiview.PromptColumn {
		s := &u.Term.State(w.pane).Slot
		s.Opened, s.Details = false, ""
	}
	u.WakeAt(gtx.Now)
}

func (u *WindowView) remEnvCopyAction(pane core.Pane, text string) uiview.StripAction {
	return uiview.StripAction{Id: "btn:remenv-copy:" + string(pane.ID), Label: "Copy",
		Do: func() {
			u.SetPendingCopy(text)
			u.DropRemEnvCopy(pane.ID)
		}}
}

func (u *WindowView) reachNote(pane core.Pane) string {
	if f, ok := u.State().PaneNotReached(pane); ok {
		return core.ReachBarNote(f)
	}
	return "not reached"
}
