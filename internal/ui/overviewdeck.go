package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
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
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ovHow uint8

const (
	ovCame ovHow = iota + 1
	ovNext
	ovByHand
	ovMoved
)

type ovDeckView struct {
	extra                                                            []ovShown
	front                                                            core.ID
	how                                                              ovHow
	since                                                            time.Time
	expect                                                           core.ID
	expectHow                                                        ovHow
	openedAt                                                         time.Time
	wanted                                                           core.ID
	openAt                                                           time.Time
	fromTab                                                          bool
	focusFor                                                         core.ID
	focusWait                                                        bool
	rootFocus                                                        bool
	cardR, pileR, stackR                                             image.Rectangle
	drawnR                                                           image.Rectangle
	drawnA                                                           float32
	cameOut, windowWas                                               bool
	typed                                                            bool
	text                                                             strings.Builder
	choice                                                           string
	waited                                                           bool
	waitFor                                                          core.WaitKind
	elsewhere                                                        bool
	escPassed, escaped                                               bool
	pause                                                            ovPause
	latePrompt                                                       ovPause
	gone                                                             core.ID
	pauseTag                                                         int
	sentHeld                                                         ovSentHeld
	doneBtn, interruptBtn, copyBtn, restartBtn, closeBtn, openTabBtn widget.Clickable
	headFit                                                          ovFit
	boardBtn                                                         widget.Clickable
	agentCloseBtn                                                    widget.Clickable
	againBtn, sendBtn                                                widget.Clickable
	behindFor                                                        core.ID
	behindTitle, behindKey, behindWord, behindText, behindLabel      string
	behindBtn                                                        widget.Clickable
	heads                                                            [2]widget.Clickable
	pileRows                                                         [2]rowState
	rowU                                                             *UI
	rowS                                                             *ovShown
	rowPos, rowBehind                                                string
	beforeW, afterW                                                  layout.Widget
	pileMore                                                         [2]ovPileMore
	signs                                                            rowState
	word                                                             ovWordLabel
	labelsFor                                                        core.ID
	headLabel, whereLabel, nowLabel                                  string
	scrim                                                            int
	pile                                                             []core.DeckCard
	prev                                                             core.ID
}

func (d *ovDeckView) build(u *UI, v *overviewView) {
	d.extra = d.extra[:0]
	for _, c := range v.deckNow {
		if c.PaneID == core.CallerConcierge {
			s := ovShown{it: ovItem{PaneID: core.CallerConcierge, Turn: c.Turn, Waits: true, For: c.Turn.For}}
			u.ovResolve(&s)
			d.extra = append(d.extra, s)
		}
	}
	switch front := u.state.InFront(); {
	case front == core.CallerConcierge && len(d.extra) == 0:
		s := ovShown{it: ovItem{PaneID: core.CallerConcierge}}
		u.ovResolve(&s)
		d.extra = append(d.extra, s)
	case front != "" && front != core.CallerConcierge:
		if _, ok := v.board.find(front); !ok {
			s := ovShown{it: ovItem{PaneID: front}}
			if u.ovResolve(&s) {
				d.extra = append(d.extra, s)
			}
		}
	}
	for _, c := range v.deckNow {
		if c.Shell() {
			d.extraShell(u, v, c.PaneID, c.Turn)
		}
	}
	if front := u.state.InFront(); front != "" && front != core.CallerConcierge {
		d.extraShell(u, v, front, core.Turn{})
	}
	d.pile = u.state.Pile(v.deckNow)
	if next, ok := u.state.NextCard(d.pile); ok && next.PaneID != d.pile[0].PaneID {
		i := slices.IndexFunc(d.pile, func(c core.DeckCard) bool { return c.PaneID == next.PaneID })
		copy(d.pile[1:i+1], d.pile[:i])
		d.pile[0] = next
	}
	d.prev = ""
	behind := u.state.Overview.Deck.Behind
	for i := len(behind) - 1; i >= 0; i-- {
		if behind[i] != u.state.InFront() {
			if _, ok := v.shownOf(behind[i]); ok {
				d.prev = behind[i]
				break
			}
		}
	}
}

func (d *ovDeckView) moved(u *UI, v *overviewView, id core.ID, how ovHow) {
	d.expect, d.expectHow = id, how
	v.arrival.touch(u.now)
}

func (d *ovDeckView) follow(u *UI, gtx layout.Context, v *overviewView) {
	if !u.overviewOpen() {
		d.dropPause(u)
		d.front, d.fromTab, d.gone = "", false, ""
		return
	}
	if d.wanted != "" {
		id := d.wanted
		d.wanted = ""
		if _, ok := v.shownOf(id); ok && u.state.InFront() != id {
			v.open(u, id)
			return
		}
	}
	front := u.state.InFront()
	if front != d.front {
		d.met(u, v, front, gtx.Now)
	}
	d.backFromElsewhere(u, v, front, gtx.Now)
	if front == "" {
		d.arrivals(u, gtx, v)
		return
	}
	d.followLatePrompt(u, v, front)
	if d.pausing(front) {
		d.followPause(u, v, front, gtx.Now)
		return
	}
	d.answeredElsewhere(u, v, front)
}

func (d *ovDeckView) backFromElsewhere(u *UI, v *overviewView, front core.ID, now time.Time) {
	back := u.windowFocused && !d.windowWas
	d.windowWas = u.windowFocused
	if back && d.cameOut && front != "" && front == v.arrival.card {
		v.arrival.arrive(front, now, v.arrival.choice)
	}
	if u.windowFocused {
		d.cameOut = false
	}
}

func (d *ovDeckView) met(u *UI, v *overviewView, front core.ID, now time.Time) {
	how := ovCame
	switch {
	case front == "":
		how = 0
	case front == d.expect:
		how = d.expectHow
	case !d.openedAt.IsZero() && now.Sub(d.openedAt) < time.Second:
		how = ovCame
	}
	switch {
	case front == "":
		d.fromTab = false
	case !d.openAt.IsZero() && now.Sub(d.openAt) < time.Second:
		d.fromTab = true
	}
	d.openAt = time.Time{}
	if d.pause.id != front {
		d.dropPause(u)
	}
	d.gone = ""
	d.front, d.how, d.since = front, how, now
	d.expect, d.expectHow, d.openedAt = "", 0, time.Time{}
	v.balloons.back(front)
	v.motion.land(front)
	v.motion.met(u, front, now)
	d.typed, d.waited, d.elsewhere, d.waitFor = false, false, false, core.WaitNone
	d.escaped = false
	d.text.Reset()
	d.choice = ""
	d.focusFor, d.focusWait = "", false
	d.rootFocus = front == ""
	if v.cards.viewFor != front {
		v.cards.view, v.cards.viewFor = "", ""
	}
	v.cards.held, v.cards.deciding, v.cards.withdrawnAt = core.ApprovalCard{}, "", time.Time{}
	if front == "" {
		return
	}
	if c, ok := deckCard(v.deckNow, front); ok && c.Asks() {
		d.waited, d.waitFor = true, c.Turn.For
	}
	if how == ovCame || how == ovNext {
		c, _ := deckCard(v.deckNow, front)
		v.arrival.arrive(front, now, choiceWait(c.Turn))
		d.cameOut = !u.windowFocused
	}
}

func deckCard(deck []core.DeckCard, id core.ID) (core.DeckCard, bool) {
	for _, c := range deck {
		if c.PaneID == id {
			return c, true
		}
	}
	return core.DeckCard{}, false
}

func (d *ovDeckView) arrivals(u *UI, gtx layout.Context, v *overviewView) {
	ask, ok := u.state.DeckUnseen(v.deckNow)
	if ok {
		if at, settled := settled(ask, gtx.Now); !settled {
			u.wakeAt(at)
			ok = false
		}
	}
	if !ok {
		v.arrival.comes("", gtx.Now, ovBusy{}, false)
		return
	}
	busy := ovBusy{
		menu:   u.anyMenuOpen() || v.boardMenuOpen(),
		find:   u.overviewFilter().active(),
		look:   v.look.open(),
		modal:  u.modal() != "",
		press:  u.buttons != 0 || v.board.drag.id != "",
		window: u.dockHasKeys() && (ask.PaneID != core.CallerConcierge || windowOfArea(u.focusArea) != twConcierge),
	}
	come, wake := v.arrival.comes(ask.PaneID, gtx.Now, busy, false)
	if !wake.IsZero() {
		u.wakeAt(wake)
	}
	if !come {
		if p, _ := v.arrival.pulsing(gtx.Now, ovStackPulse); p {
			u.wakeAt(gtx.Now.Add(16 * time.Millisecond))
		}
		return
	}
	d.moved(u, v, ask.PaneID, ovCame)
	v.motion.comeFrom(v.cardPlace(u, ask.PaneID), ovArriveFor, 0)
	u.sink.Push(core.DeckOpen{PaneID: ask.PaneID})
}

func (v *overviewView) boardMenuOpen() bool {
	if v.spaceMenu.area.Active() || v.board.hiddenMenu.area.Active() {
		return true
	}
	for _, w := range v.board.w {
		if w.menu.area.Active() {
			return true
		}
	}
	return false
}

func (d *ovDeckView) answeredElsewhere(u *UI, v *overviewView, front core.ID) {
	c, ok := deckCard(v.deckNow, front)
	asks := ok && c.Asks()
	if d.elsewhere && asks {
		d.elsewhere, d.typed, d.choice = false, false, ""
		d.text.Reset()
		d.waitFor = c.Turn.For
		return
	}
	if !d.waited || d.elsewhere || asks {
		return
	}
	if d.waitFor == core.WaitQuestion && d.typed {
		d.send(u, v, front)
		return
	}
	if v.curDecided() {
		return
	}
	if d.escaped {
		d.waited, d.escaped, d.waitFor = false, false, core.WaitNone
		return
	}
	d.elsewhere = true
}

func (v *overviewView) keyPasses(u *UI, id core.ID, e key.Event) bool {
	if id == core.CallerConcierge && id != u.state.InFront() && v.takesConciergeEsc(u, e) {
		return false
	}
	if v.deck.sentHeld.swallows(id, e, u.now) {
		return false
	}
	if id != u.state.InFront() || id == "" {
		return true
	}
	v.arrival.keyEvent(e, u.now)
	if p := &v.deck.pause; v.deck.pausing(id) && p.held != "" && e.Name == p.held {
		if e.State == key.Release {
			p.held = ""
			return true
		}
		return false
	}
	esc := e.Name == key.NameEscape && e.Modifiers == 0
	if e.State != key.Press {
		return !esc || v.deck.escPassed
	}
	if esc {
		v.deck.escPassed = false
		if v.overCard(u) {
			u.overviewEscape()
			return false
		}
	}
	if v.deck.elsewhere {
		v.deck.leaveElsewhere(u, v, id)
		return false
	}
	if !v.arrival.passes(id, e, u.now) {
		u.wakeAt(u.now.Add(guardBlink))
		return false
	}
	if n, ok := ctrlDigit(e); ok {
		v.openDigit(u, n)
		return false
	}
	if esc {
		v.deck.escPassed = true
	}
	return true
}

func (v *overviewView) overCard(u *UI) bool {
	return u.peeking() || u.panelInOverview() || v.look.open() || u.overviewFilter().open
}

func (v *overviewView) textPasses(u *UI, id core.ID, text string) bool {
	if id != u.state.InFront() || id == "" {
		return true
	}
	if v.deck.elsewhere {
		v.deck.leaveElsewhere(u, v, id)
		return false
	}
	if !v.arrival.textPasses(id, text, u.now) {
		u.wakeAt(u.now.Add(guardBlink))
		return false
	}
	return true
}

func ctrlDigit(e key.Event) (int, bool) {
	if e.Modifiers != key.ModCtrl || len(e.Name) != 1 || e.Name[0] < '1' || e.Name[0] > '9' {
		return 0, false
	}
	return int(e.Name[0] - '0'), true
}

func (v *overviewView) sentToPane(u *UI, id core.ID, e key.Event, text string) {
	d := &v.deck
	if id == "" || id != u.state.InFront() {
		return
	}
	if (d.pausing(id) || d.latePrompt.id == id) && (text != "" || e.State == key.Press && !modifierKey(e.Name)) {
		d.keep(u)
	}
	send := false
	choice := d.waited && (d.waitFor == core.WaitPermission || d.waitFor == core.WaitPlan)
	pick := ""
	switch {
	case text != "":
		if isDigitText(text) && choice {
			send, pick = true, text
			break
		}
		switch {
		case isDigitText(text) && d.waited && d.waitFor == core.WaitQuestion && !d.typed:
			if t := u.shells(id); t != nil {
				d.choice = choiceWords(t.Snapshot(), text)
			}
		default:
			d.choice = ""
		}
		d.typed = true
		d.text.WriteString(text)
	case e.State != key.Press || e.Modifiers != 0:
	case e.Name == key.NameEscape:
		d.escaped = d.waited
	case e.Name == key.NameReturn || e.Name == key.NameEnter:
		if strings.HasPrefix(strings.TrimSpace(d.text.String()), "/") {
			d.text.Reset()
			d.typed = false
			d.choice = ""
			return
		}
		send = d.typed && d.waitFor != core.WaitQuestion || choice
		if choice && !d.typed {
			pick = "❯"
		}
		if d.waited && d.waitFor == core.WaitQuestion && !d.typed {
			if t := u.shells(id); t != nil {
				d.choice = choiceWords(t.Snapshot(), "❯")
			}
			d.typed = true
		}
	}
	if send {
		prompt := d.typed && !choice
		d.choice = ""
		if t := u.shells(id); t != nil && pick != "" {
			d.choice = choiceWords(t.Snapshot(), pick)
		}
		d.sendAs(u, v, id, prompt)
		if d.pausing(id) && text == "" {
			d.pause.held = e.Name
		}
	}
}

func choiceWords(snap term.Snapshot, pick string) string {
	for row := snap.Rows - 1; row >= 0; row-- {
		var line strings.Builder
		for _, c := range snap.Cells[row*snap.Cols : (row+1)*snap.Cols] {
			if c.Text == "" {
				line.WriteByte(' ')
				continue
			}
			line.WriteString(c.Text)
		}
		text := strings.TrimSpace(line.String())
		if pick == "❯" {
			if !strings.HasPrefix(text, "❯") {
				continue
			}
			text = strings.TrimSpace(strings.TrimPrefix(text, "❯"))
		} else {
			text = strings.TrimSpace(strings.TrimPrefix(text, "❯"))
			if !strings.HasPrefix(text, pick+".") {
				continue
			}
		}
		n, label, ok := strings.Cut(text, ".")
		if !ok {
			continue
		}
		return strings.TrimSpace(n) + " · " + strings.TrimSpace(label)
	}
	if pick == "❯" {
		return ""
	}
	return pick
}

func (d *ovDeckView) send(u *UI, v *overviewView, id core.ID) { d.sendAs(u, v, id, false) }

func (d *ovDeckView) sendAs(u *UI, v *overviewView, id core.ID, prompt bool) {
	working := false
	if ag, ok := u.state.AgentForPane(id); ok {
		working = !d.waited && ag.Status == core.Working
	}
	d.startPause(u, v, id, ovPause{sent: d.sentWords(u, v, id), prompt: prompt}, working)
}

func (d *ovDeckView) leavesABalloon(u *UI, v *overviewView, id core.ID) bool {
	if d.othersWait(v, id) {
		return true
	}
	if v.tileRectOf(id).Empty() {
		return true
	}
	c, ok := u.state.CardOf(id)
	return ok && c.IsShip()
}

func (d *ovDeckView) othersWait(v *overviewView, id core.ID) bool {
	return slices.ContainsFunc(v.deckNow, func(c core.DeckCard) bool { return c.PaneID != id })
}

func (d *ovDeckView) answerWords(u *UI, v *overviewView, id core.ID) string {
	if d.waitFor == core.WaitPermission {
		return "the permission"
	}
	if d.waitFor == core.WaitPlan {
		return "the plan"
	}
	return "an answer"
}

func (d *ovDeckView) expectNext(u *UI, v *overviewView, leaving core.ID) bool {
	v.motion.comeFrom(v.pileRect(), ovNextFor, ovNextAfter)
	for _, c := range d.pile {
		if c.PaneID != leaving {
			d.expect, d.expectHow = c.PaneID, ovNext
			return true
		}
	}
	for _, c := range v.deckNow {
		if c.PaneID != leaving {
			d.expect, d.expectHow = c.PaneID, ovNext
			return true
		}
	}
	return false
}

func (d *ovDeckView) leaveElsewhere(u *UI, v *overviewView, id core.ID) {
	d.elsewhere = false
	v.balloons.elsewhere(u, v, id)
	v.motion.fly(id, d.cardR, image.Rectangle{}, ovLeaveFor, true, u.now)
	d.expectNext(u, v, id)
	u.sink.Push(core.DeckLeave{PaneID: id})
}

func (d *ovDeckView) next(u *UI, v *overviewView) {
	if !u.overviewInside() || len(d.pile) == 0 {
		return
	}
	v.undo.push(u, "Skip to the Next Card", core.RestoreDeck{Deck: u.state.Overview.Deck})
	d.moved(u, v, d.pile[0].PaneID, ovMoved)
	v.motion.fly(u.state.InFront(), d.cardR, d.pileR, ovStepFor, false, u.now)
	v.motion.comeFrom(d.pileR, ovStepFor, 0)
	u.notePlaceDid(u.state.InFront(), "you skipped it with ⌘↑")
	u.sink.Push(core.DeckNext{})
}

func (d *ovDeckView) back(u *UI, v *overviewView) {
	if !u.overviewInside() || d.prev == "" {
		return
	}
	v.undo.push(u, "Go Back a Card", core.RestoreDeck{Deck: u.state.Overview.Deck})
	d.moved(u, v, d.prev, ovMoved)
	v.motion.fly(u.state.InFront(), d.cardR, d.pileR, ovStepFor, false, u.now)
	below := d.cardR.Add(image.Pt(0, d.cardR.Dy()/8)).Inset(d.cardR.Dx() / 40)
	v.motion.comeFrom(below, ovStepFor, 0)
	u.sink.Push(core.DeckBack{})
}

func (d *ovDeckView) done(u *UI, v *overviewView) {
	id := u.state.InFront()
	if id == "" {
		return
	}
	if g, _ := v.arrival.guarding(id, u.now); g {
		v.arrival.heldAt = u.now
		return
	}
	d.doneWith(u, v, id)
}

func canDone(u *UI, s *ovShown) bool {
	if s.agent == nil || s.agent.Status == core.Working {
		return false
	}
	_, ok := u.state.ResultOf(s.agent.ID)
	return ok
}

func (d *ovDeckView) doneWith(u *UI, v *overviewView, id core.ID) {
	ag, ok := u.state.AgentForPane(id)
	if !ok {
		d.shellDone(u, v, id)
		return
	}
	r, ok := u.state.ResultOf(ag.ID)
	if !ok {
		return
	}
	name := u.agentTitle(&ag)
	v.undo.push(u, fmt.Sprintf("Done on %q", name), core.RestoreResults{Results: []core.AgentResult{r}}, core.RestoreDeck{Deck: u.state.Overview.Deck})
	u.notePlaceDid(id, "Done")
	if id == u.state.InFront() {
		v.motion.fly(id, d.cardR, v.tileRectOf(id), ovLeaveFor, false, u.now)
		d.expectNext(u, v, id)
		u.sink.Push(core.DeckDone{PaneID: id})
		return
	}
	u.sink.Push(core.DoneWith{AgentIDs: []core.ID{ag.ID}})
}

func (d *ovDeckView) interrupt(u *UI, id core.ID) {
	t := u.shells(id)
	if t == nil {
		return
	}
	_, _ = t.SendKey(key.Event{Name: "C", Modifiers: key.ModCtrl, State: key.Press}, "")
	if ag, ok := u.state.AgentForPane(id); ok {
		u.sink.Push(core.AgentInterrupted{AgentID: ag.ID})
	}
}

func (d *ovDeckView) hints(u *UI, v *overviewView, out []ovHint) []ovHint {
	back, next := keyWord(u.hint(keymap.OverviewPrevious)), keyWord(u.hint(keymap.OverviewNext))
	if u.vimOn() {
		back, next = "⌥J", "⌥K"
	}
	if d.prev != "" {
		if s, ok := v.shownOf(d.prev); ok {
			out = append(out, ovHint{keys: back, does: s.title, id: "back", strong: true, run: func() { d.back(u, v) }})
		}
	}
	out = append(out, ovHint{keys: keyWord(u.hint(keymap.OverviewStepOut)), does: "Back to Board", id: "board", strong: true, run: func() { v.fold(u) }})
	if front := u.state.InFront(); front != "" && front != core.CallerConcierge {
		if c, waits := deckCard(v.deckNow, front); !waits || c.Shell() {
			out = append(out, ovHint{keys: keyWord(u.hint(keymap.OverviewOpenTab)), does: "Open Its Tab", id: "open-tab", run: func() { v.openTab(u, front) }})
		}
	}
	if len(d.pile) > 0 {
		if s, ok := v.shownOf(d.pile[0].PaneID); ok {
			out = append(out, ovHint{keys: next, does: s.title, id: "next", strong: true, run: func() { d.next(u, v) }})
		}
	}
	return out
}

func cardRect(gtx layout.Context, area image.Rectangle) image.Rectangle {
	side := gtx.Dp(ovSide)
	return image.Rect(area.Min.X+side, area.Min.Y+gtx.Dp(ovCardTop), area.Max.X-side, area.Max.Y-gtx.Dp(ovCardBottom))
}

func (d *ovDeckView) layout(u *UI, gtx layout.Context, v *overviewView, area image.Rectangle, dt time.Duration) {
	card := cardRect(gtx, area)
	d.cardR = card
	in, step := gtx.Dp(ovHeadIn), gtx.Dp(ovHeadStep)
	d.pileR = image.Rect(card.Min.X+in, card.Min.Y-step, card.Max.X-in, card.Max.Y-step)
	w, h := gtx.Dp(ovStackW), gtx.Dp(ovStackH)
	board := v.area
	d.stackR = image.Rect(board.Min.X+(board.Dx()-w)/2, board.Max.Y-gtx.Dp(ovStackFoot)-h, board.Min.X+(board.Dx()+w)/2, board.Max.Y-gtx.Dp(ovStackFoot))
	id := u.state.InFront()
	s, ok := v.shownOf(id)
	dim := v.motion.dimAt(u, ok, gtx.Now, dt)
	if dim > 0 {
		func() {
			defer clip.Rect(area).Push(gtx.Ops).Pop()
			defer paint.PushOpacity(gtx.Ops, dim).Pop()
			fillRectAt(gtx, area, ovScrim())
		}()
	}
	if !ok {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.scrim, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			v.fold(u)
		}
	}
	d.focus(u, gtx, v, id)
	func() {
		defer clip.Rect(area).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &d.scrim)
		defer op.Offset(area.Min).Push(gtx.Ops).Pop()
		labelledBox("overview:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: area.Size()} })(gtx)
	}()
	if card.Dx() <= 0 || card.Dy() <= gtx.Dp(ovCardHead) {
		return
	}
	d.pileHeads(u, gtx, v, card)
	r, alpha := v.motion.cardAt(u, id, card, gtx.Now, dt)
	pa := d.pauseAlpha(u, id, gtx.Now)
	alpha *= pa
	d.drawnR, d.drawnA = r, alpha
	if pa < 1 && r == card {
		func() {
			defer paint.PushOpacity(gtx.Ops, min(pa*3, 1)).Pop()
			fillRoundRectAt(gtx, card, theme.Surface, gtx.Dp(ovCardRadius))
		}()
	}
	func() {
		if alpha < 1 {
			defer paint.PushOpacity(gtx.Ops, max(alpha, 0)).Pop()
		}
		if r != card {
			defer transformTo(gtx, card, r).Pop()
		} else {
			defer op.Offset(card.Min).Push(gtx.Ops).Pop()
		}
		gtx := gtx
		gtx.Constraints = layout.Exact(card.Size())
		d.card(u, gtx, v, s)
	}()
	d.pausePresses(u, gtx, id, card)
}

func ovScrim() colour {
	return colour{R: 9, G: 10, B: 13, A: 0xcc}
}

func (d *ovDeckView) focus(u *UI, gtx layout.Context, v *overviewView, id core.ID) {
	switch {
	case u.modal() != "":
		d.focusFor = ""
	case d.focusFor != id:
		d.focusFor, d.focusWait = id, true
		u.wakeAt(gtx.Now)
	case d.focusWait:
		d.focusWait = false
		var tag event.Tag = &u.rootTag
		if v.frontView() == ovViewTerminal || v.frontView() == ovViewReply && v.cards.replyFocus == id {
			tag = &u.term.state(id).tag
		}
		v.cards.replyFocus = ""
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
}

func (d *ovDeckView) pileHeads(u *UI, gtx layout.Context, v *overviewView, card image.Rectangle) {
	n := min(len(d.pile), 2)
	for i := n - 1; i >= 0; i-- {
		c := d.pile[i]
		s, ok := v.shownOf(c.PaneID)
		if !ok {
			continue
		}
		btn := &d.heads[i]
		st := &d.pileRows[i]
		resumed := s.agent != nil && resumable(*s.agent) && st.resume.Clicked(gtx)
		if resumed {
			u.sink.Push(core.ResumeInterrupted{AgentID: s.agent.ID})
		}
		cpu := s.agent != nil && st.cpu.Clicked(gtx)
		if cpu {
			u.showCPUUse(string(c.PaneID))
		}
		if btn.Clicked(gtx) && !resumed && !cpu {
			v.undo.push(u, "Skip to "+s.title, core.RestoreDeck{Deck: u.state.Overview.Deck})
			d.moved(u, v, c.PaneID, ovMoved)
			u.sink.Push(core.DeckNext{To: c.PaneID})
		}
		in, step := gtx.Dp(ovHeadIn)*(i+1), gtx.Dp(ovHeadStep)*(i+1)
		r := image.Rect(card.Min.X+in, card.Min.Y-step, card.Max.X-in, card.Min.Y-step+gtx.Dp(ovCardHead))
		more := ""
		if i == n-1 && len(d.pile) > n {
			more = "+" + strconv.Itoa(len(d.pile)-n) + " more waiting"
		}
		func() {
			defer op.Offset(r.Min).Push(gtx.Ops).Pop()
			gtx := gtx
			gtx.Constraints = layout.Exact(r.Size())
			btn.Layout(gtx, labelled("overview-pile:"+string(c.PaneID), func(gtx layout.Context) layout.Dimensions {
				return d.head(u, gtx, s, c, i, more)
			}))
		}()
	}
}

func (d *ovDeckView) head(u *UI, gtx layout.Context, s *ovShown, c core.DeckCard, i int, more string) layout.Dimensions {
	size := gtx.Constraints.Max
	rad := gtx.Dp(12)
	fill := theme.Mix(theme.Surface, theme.Bg, float32(i)*0.4)
	rr := clip.RRect{Rect: image.Rectangle{Max: size}, NW: rad, NE: rad}
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, fill, rad)
	u.strokes.rrect(gtx, rr.Rect, rad, 1, theme.Border)
	ink := theme.Text
	if i > 0 {
		ink = theme.TextDim
	}
	word, wordInk := tileWord(u, s, gtx.Now)
	gtx.Constraints = layout.Exact(image.Pt(size.X, gtx.Dp(ovHeadStep)))
	if ovAgentRow(s) {
		a := u.overview.board.agentLinesOn(u, s, &d.pileRows[i])
		if more != "" {
			pm := &d.pileMore[i]
			pm.u, pm.more = u, more
			if pm.w == nil {
				pm.w = pm.layout
			}
			a.before = pm.w
		}
		lines := u.agentLinesFor(a)
		dims := layout.Inset{Left: 16 - theme.Pad, Right: 16 - theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return ovMid(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, lines.title)
			})
		})
		u.agentSignsTips(gtx, lines.signs, dims.Size)
		return dims
	}
	return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return ovMid(gtx, func(gtx layout.Context) layout.Dimensions { return d.headRow(u, gtx, s, ink, more, word, wordInk) })
	})
}

func (d *ovDeckView) headRow(u *UI, gtx layout.Context, s *ovShown, ink colour, more, word string, wordInk colour) layout.Dimensions {
	{
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.overview.board.dot(u, gtx, s) }),
			hspace(9),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.state.Overview.Space != "" || s.space == nil {
					return layout.Dimensions{}
				}
				space := u.overview.board.tileW(s.it.PaneID).spaceOf(s.space.Name)
				return layout.Inset{Right: 6}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextFaint, space).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIBold, theme.TextSize, ink, s.title)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			hspace(9),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if s.wt == nil {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, s.wt.DisplayName())
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if more == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 10}.Layout(gtx, u.area("overview-pile-more:"+more, u.label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, more).Layout))
			}),
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, wordInk, word).Layout),
		)
	}
}

func whereOf(s *ovShown) string {
	if s.space == nil || s.wt == nil {
		return "bento"
	}
	return s.space.Name + " / " + s.wt.DisplayName()
}

func (d *ovDeckView) card(u *UI, gtx layout.Context, v *overviewView, s *ovShown) {
	size := gtx.Constraints.Max
	rad := gtx.Dp(ovCardRadius)
	u.surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.TerminalOf(u.terminalMode()).BG, rad)
	m := op.Record(gtx.Ops)
	headH := func() int {
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y))
		return d.cardHead(u, gtx, v, s).Size.Y
	}()
	headCall := m.Stop()
	y := headH + 1
	if bh := d.banner(u, gtx, v, s, y); bh > 0 {
		y += bh
	}
	func() {
		defer clip.RRect{Rect: image.Rect(0, y, size.X, size.Y), SE: rad, SW: rad}.Push(gtx.Ops).Pop()
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-y, 0)))
		u.area("overview:card:"+string(s.it.PaneID), func(gtx layout.Context) layout.Dimensions {
			return v.cardBody(u, gtx, s, gtx.Constraints.Max)
		})(gtx)
	}()
	headCall.Add(gtx.Ops)
	fillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.Border)
	u.strokes.rrect(gtx, image.Rectangle{Max: size}, rad, 1, theme.BorderLight)
}

const (
	ovCardPadTop unit.Dp = 8
	ovCardPadBot unit.Dp = 8
	ovCardRow1   unit.Dp = 22
	ovCardRowGap unit.Dp = 4
	ovCardRow2   unit.Dp = 28
	ovCardNowMin unit.Dp = 160
	ovCardNowGap unit.Dp = 16
)

func (d *ovDeckView) cardHeadHeight(gtx layout.Context) int {
	h := ovCardPadTop + ovCardRow1 + ovCardRowGap + ovCardRow2 + ovCardPadBot
	if d.headFit.two {
		h += ovCardRowGap + ovCardRow2
	}
	return gtx.Dp(h)
}

func (d *ovDeckView) cardHead(u *UI, gtx layout.Context, v *overviewView, s *ovShown) layout.Dimensions {
	id := s.it.PaneID
	rad := gtx.Dp(ovCardRadius)
	fill := theme.Surface
	if ovHeadAsks(u, s) {
		fill = theme.BlockedTint
	}
	at, of := u.state.DeckPlace(v.deckNow)
	pos := ""
	if at > 0 {
		pos = fmt.Sprintf("%d of %d", at, of)
	}
	word, wordInk := tileWord(u, s, gtx.Now)
	word = signedWord(s, word)
	if d.elsewhere {
		word, wordInk = "answered elsewhere", theme.TextDim
	}
	if w := u.cardWords(s); w != "" {
		word = w
	}
	if d.doneBtn.Clicked(gtx) {
		d.done(u, v)
	}
	if d.interruptBtn.Clicked(gtx) {
		d.interrupt(u, id)
	}
	if d.boardBtn.Clicked(gtx) {
		v.fold(u)
	}
	if d.openTabBtn.Clicked(gtx) {
		v.openTab(u, id)
	}
	if d.agentCloseBtn.Clicked(gtx) {
		v.closeAgent(u, id)
	}
	if s.agent != nil && resumable(*s.agent) && d.signs.resume.Clicked(gtx) {
		u.sink.Push(core.ResumeInterrupted{AgentID: s.agent.ID})
	}
	shellFail := s.agent == nil && s.pane != nil && s.pane.Ended.Mark()
	if shellFail {
		if d.againBtn.Clicked(gtx) {
			d.shellAgain(u, v, id)
		}
		if d.sendBtn.Clicked(gtx) {
			news, _ := u.shellNewsOf(id)
			u.openShellNote(id, news)
		}
	}
	btn := ""
	switch {
	case shellFail:
		btn = "Shell"
	case s.agent != nil && s.agent.Status == core.Working:
		btn = "Interrupt"
	case canDone(u, s):
		btn = "Done"
	}
	blink := v.arrival.blinking(gtx.Now)
	if blink {
		u.wakeAt(gtx.Now.Add(guardBlink))
	}
	behind := d.behindWords(u, v, id)
	if d.behindBtn.Clicked(gtx) && behind != "" {
		v.undo.push(u, "Skip to "+d.behindTitle, core.RestoreDeck{Deck: u.state.Overview.Deck})
		d.moved(u, v, d.behindFor, ovMoved)
		u.sink.Push(core.DeckNext{To: d.behindFor})
	}
	if g, until := v.arrival.guarding(id, gtx.Now); g {
		labelledBox("overview-guard:"+string(id), nothing)(gtx)
		u.wakeAt(until)
	}
	now, nowInk := u.overview.board.nowLine(u, s, gtx.Now)
	var lines agentLines
	if ovAgentRow(s) {
		lines = d.agentLines(u, s, fill, pos, blink, behind)
	}
	d.fitHead(u, gtx, s, now, btn, d.underWidth(u, gtx, s, now, lines))
	size := image.Pt(gtx.Constraints.Max.X, d.cardHeadHeight(gtx))
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, fill, rad)
	fillRectAt(gtx, image.Rect(0, size.Y-rad, size.X, size.Y), fill)
	gtx.Constraints = layout.Exact(size)
	fit := &d.headFit
	inset := cardInset(s)
	rowRight := unit.Dp(0)
	if ovAgentRow(s) {
		rowRight = theme.Pad
	}
	labelledBox(d.labelsOf(id).headLabel, func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := func(h unit.Dp, w layout.Widget) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(h)))
					return ovMid(gtx, w)
				})
			}
			keys := !fit.compact
			views := func(gtx layout.Context) layout.Dimensions {
				if !fit.two {
					return v.viewSwitch(u, gtx, s, keys)
				}
				return layout.Inset{Right: rowRight}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.viewSwitch(u, gtx, s, keys) })
			}
			buttons := func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: rowRight}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return d.cardButtons(u, gtx, v, s, btn, keys) })
			}
			nowLine := func(gtx layout.Context) layout.Dimensions { return d.cardNow(u, gtx, s, btn, now, nowInk) }
			if ovAgentRow(s) {
				nowLine = func(gtx layout.Context) layout.Dimensions {
					width := gtx.Constraints.Max.X
					var dims layout.Dimensions
					switch {
					case lines.under != nil:
						dims = lines.under(gtx)
					case s.agent.Status == core.Working:
						dims = agentNowLine(u, gtx, d.labelsOf(id).nowLabel, now, nowInk)
					}
					dims.Size.X = width
					return dims
				}
			}
			children := []layout.FlexChild{
				row(ovCardRow1, func(gtx layout.Context) layout.Dimensions {
					if ovAgentRow(s) {
						dims := layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, lines.title)
						u.agentSignsTips(gtx, lines.signs, dims.Size)
						return dims
					}
					return d.cardTop(u, gtx, s, fill, pos, word, wordInk, btn, blink, behind)
				}),
				vspace(ovCardRowGap),
				row(ovCardRow2, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, nowLine),
						fit.space(ovCardNowGap),
						fit.rigid(views),
						fit.rigid(func(gtx layout.Context) layout.Dimensions {
							if fit.two {
								return layout.Dimensions{}
							}
							return buttons(gtx)
						}),
					)
				}),
			}
			if fit.two {
				children = append(children, vspace(ovCardRowGap), row(ovCardRow2, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						fit.rigid(buttons),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})(gtx)
	d.headFit.done()
	return layout.Dimensions{Size: size}
}

func (d *ovDeckView) fitHead(u *UI, gtx layout.Context, s *ovShown, now, btn string, under int) {
	in := cardInset(s)
	room := gtx.Constraints.Max.X - gtx.Dp(in.Left+in.Right)
	w := func(f font.Font, size unit.Sp, text string) int {
		return u.overview.board.widthIn(u, gtx, f, size, text)
	}
	words := min(w(theme.FontUI, theme.TextSize, now), gtx.Dp(ovCardNowMin)) + gtx.Dp(cardNowInset(btn))
	if ovAgentRow(s) {
		words = under
	}
	key := func(h string) int {
		if h == "" {
			return 0
		}
		return gtx.Dp(buttonHintGap) + w(theme.FontUI, buttonText(buttonRegular), h)
	}
	drop := key(keyWord(u.hint(keymap.OverviewStepOut)))
	switch btn {
	case "Shell":
		drop += key(u.hint(keymap.OverviewDone))
	}
	if s.agent != nil {
		drop += key(u.hint(keymap.OverviewOpenTab)) + key(u.hint(keymap.OverviewClose))
		drop += d.actWidth(u, gtx, true) - d.actWidth(u, gtx, false)
	}
	if u.overview.switchShows(u, s) {
		drop += key(u.hint(keymap.OverviewView))
	}
	first := d.headFit.fixed == 0
	if d.headFit.decide(room, words, drop) || first {
		u.wakeAt(gtx.Now)
	}
}

func (d *ovDeckView) cardTop(u *UI, gtx layout.Context, s *ovShown, fill colour, pos, word string, wordInk colour, btn string, blink bool, behind string) layout.Dimensions {
	id := s.it.PaneID
	d.word.prefix = "overview-card-word:"
	h := ovHeadRow{s: s, look: ovCardLook, st: &d.signs, word: word, ink: wordInk, labels: &d.word}
	h.where, h.whereLabel = d.whereOf(s, btn), d.labelsOf(id).whereLabel
	if btn == "Shell" {
		h.name, h.face = s.pane.Ended.Line, theme.FontMonoBold
		news := &core.ShellNews{End: *s.pane.Ended}
		h.lead = labelledBox("overview-card-disc:"+shellDiscWord(news), func(gtx layout.Context) layout.Dimensions { return u.shellDisc(gtx, news) })
	}
	if btn == "Shell" || blink {
		h.title = d.cardTitle(u, s, fill, btn, blink)
	}
	if behind != "" || pos != "" && !d.headFit.compact {
		h.before = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if behind == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.quietControl(gtx, &d.behindBtn, d.behindLabel, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.StatusColor(core.Blocked), behind).Layout)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if pos == "" || d.headFit.compact {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10, Right: 10}.Layout(gtx, u.area("overview-pos:"+pos, u.label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, pos).Layout))
				}),
			)
		}
	}
	return u.overview.board.headRow(u, gtx, h)
}

func (d *ovDeckView) agentLines(u *UI, s *ovShown, fill colour, pos string, blink bool, behind string) agentLines {
	a := u.overview.board.agentLinesOn(u, s, &d.signs)
	if blink {
		a.wrapTitle = func(title layout.Widget) layout.Widget { return d.blinkBox(s, fill, title) }
	}
	d.rowU, d.rowS, d.rowPos, d.rowBehind = u, s, pos, behind
	if d.beforeW == nil {
		d.beforeW, d.afterW = d.beforeSigns, d.afterSigns
	}
	if behind != "" || pos != "" && !d.headFit.compact {
		a.before = d.beforeW
	}
	a.after = d.afterW
	return u.agentLinesFor(a)
}

func (d *ovDeckView) beforeSigns(gtx layout.Context) layout.Dimensions {
	u, pos, behind := d.rowU, d.rowPos, d.rowBehind
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if behind == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.quietControl(gtx, &d.behindBtn, d.behindLabel, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.StatusColor(core.Blocked), behind).Layout)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if pos == "" || d.headFit.compact {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10, Right: 4}.Layout(gtx, u.area("overview-pos:"+pos, u.label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, pos).Layout))
		}),
	)
}

func (d *ovDeckView) afterSigns(gtx layout.Context) layout.Dimensions {
	return digitBox(d.rowU, gtx, d.rowS.it.PaneID, ovCardLook.digit)
}

func (d *ovDeckView) underWidth(u *UI, gtx layout.Context, s *ovShown, now string, lines agentLines) int {
	if !ovAgentRow(s) {
		return 0
	}
	inset := gtx.Dp(theme.Pad + theme.Dot + theme.Pad)
	words := 0
	switch {
	case lines.under != nil:
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(inset+gtx.Dp(ovCardNowMin)+gtx.Dp(theme.Pad), gtx.Dp(ovCardRow2))}
		words = lines.under(g).Size.X - inset - gtx.Dp(theme.Pad)
		m.Stop()
	case s.agent.Status == core.Working:
		words = u.overview.board.widthIn(u, gtx, theme.FontUI, theme.TextSizeNote, now)
	}
	return min(words, gtx.Dp(ovCardNowMin)) + inset
}

func (d *ovDeckView) blinkBox(s *ovShown, fill colour, title layout.Widget) layout.Widget {
	return labelledBox("overview-blink:"+string(s.it.PaneID), func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, title)
		call := m.Stop()
		fillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Mix(fill, theme.StatusColor(core.Blocked), 0.35), gtx.Dp(6))
		call.Add(gtx.Ops)
		return dims
	})
}

func (d *ovDeckView) cardTitle(u *UI, s *ovShown, fill colour, btn string, blink bool) layout.Widget {
	id := s.it.PaneID
	l := u.label(theme.FontUIBold, ovCardLook.name, theme.Text, s.title)
	if btn == "Shell" {
		l = u.label(theme.FontMonoBold, ovCardLook.name, theme.Text, s.pane.Ended.Line)
	}
	l.MaxLines = 1
	title := l.Layout
	if btn == "Shell" {
		title = u.area("overview-card-command:"+s.pane.Ended.Line, l.Layout)
	}
	if !blink {
		return title
	}
	return labelledBox("overview-blink:"+string(id), func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, title)
		call := m.Stop()
		fillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Mix(fill, theme.StatusColor(core.Blocked), 0.35), gtx.Dp(6))
		call.Add(gtx.Ops)
		return dims
	})
}

func (d *ovDeckView) whereOf(s *ovShown, btn string) string {
	if btn == "Shell" {
		return shellCardWhere(s)
	}
	if s.wt == nil {
		return ""
	}
	return s.wt.DisplayName()
}

func cardInset(s *ovShown) layout.Inset {
	in := layout.Inset{Left: 18, Right: 12, Top: ovCardPadTop, Bottom: ovCardPadBot}
	if ovAgentRow(s) {
		in.Left, in.Right = 18-theme.Pad, 12-theme.Pad
	}
	return in
}

func (d *ovDeckView) labelsOf(id core.ID) *ovDeckView {
	if d.labelsFor != id || d.headLabel == "" {
		a := string(id)
		d.labelsFor = id
		d.headLabel, d.whereLabel, d.nowLabel = "overview-card-head:"+a, "overview-card-where:"+a, "overview-card-now:"+a
	}
	return d
}

func cardNowInset(btn string) unit.Dp {
	if btn == "Shell" {
		return 16 + ovCardLook.dotGap
	}
	return 7 + ovCardLook.dotGap
}

func (d *ovDeckView) cardNow(u *UI, gtx layout.Context, s *ovShown, btn, now string, ink colour) layout.Dimensions {
	return layout.Inset{Left: cardNowInset(btn)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSize, ink, now)
		l.MaxLines = 1
		return u.area(d.labelsOf(s.it.PaneID).nowLabel, l.Layout)(gtx)
	})
}

func (d *ovDeckView) behindWords(u *UI, v *overviewView, front core.ID) string {
	c, ok := u.state.DeckUnseen(d.pile)
	if !ok || c.PaneID == front {
		return ""
	}
	s, ok := v.shownOf(c.PaneID)
	if !ok {
		return ""
	}
	key := u.hint(keymap.OverviewNext)
	word := " asks · "
	switch {
	case c.Shell():
		word = " failed · "
	case !c.Asks():
		word = " finished · "
	}
	if d.behindFor != c.PaneID || d.behindTitle != s.title || d.behindKey != key || d.behindWord != word || d.behindText == "" {
		d.behindFor, d.behindTitle, d.behindKey, d.behindWord = c.PaneID, s.title, key, word
		d.behindText = s.title + word + key
		d.behindLabel = "overview-behind:" + d.behindText
	}
	return d.behindText
}

func (d *ovDeckView) cardButtons(u *UI, gtx layout.Context, v *overviewView, s *ovShown, btn string, keys bool) layout.Dimensions {
	id := s.it.PaneID
	hint := func(h string) string {
		if !keys {
			return ""
		}
		return h
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if btn == "Shell" {
				label, _ := u.shellSendLabel(id)
				again := "Run Again"
				if s.pane.Kind == core.PaneRun {
					again = "Run"
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.shipButton(gtx, &d.doneBtn, "overview:done", "Done", hint(u.hint(keymap.OverviewDone)), buttonPlain)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.shipButton(gtx, &d.againBtn, "overview:run-again", again, "", buttonTintWork)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.shipButton(gtx, &d.sendBtn, "overview:shell-send", label, "", buttonPrimary)
						})
					}),
				)
			}
			if s.agent == nil {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.shipButton(gtx, &d.openTabBtn, "overview:open-tab", "Open Its Tab", hint(u.hint(keymap.OverviewOpenTab)), buttonTintOpen)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return d.agentClose(u, gtx, s, hint(u.hint(keymap.OverviewClose)))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = d.actWidth(u, gtx, keys)
						if btn != "Done" && btn != "Interrupt" {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
						}
						if btn == "Interrupt" {
							return d.actButton(u, gtx, &d.interruptBtn, "overview:interrupt", "Interrupt", hint("esc"), buttonTintWork)
						}
						return d.actButton(u, gtx, &d.doneBtn, "overview:done", "Done", hint(u.hint(keymap.OverviewDone)), buttonPrimary)
					})
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipButton(gtx, &d.boardBtn, "overview:back-to-board", "Back to Board", hint(keyWord(u.hint(keymap.OverviewStepOut))), buttonPlain)
			})
		}),
	)
}

func (d *ovDeckView) actWidth(u *UI, gtx layout.Context, keys bool) int {
	w := func(f font.Font, text string) int {
		return u.overview.board.widthIn(u, gtx, f, buttonText(buttonRegular), text)
	}
	button := func(label, key string) int {
		x := 2*gtx.Dp(buttonPadX) + w(theme.FontUIMedium, label)
		if keys && key != "" {
			x += gtx.Dp(buttonHintGap) + w(theme.FontUI, key)
		}
		return x
	}
	return max(button("Interrupt", "esc"), button("Done", u.hint(keymap.OverviewDone)))
}

func (d *ovDeckView) actButton(u *UI, gtx layout.Context, c *widget.Clickable, id, label, hint string, kind buttonKind) layout.Dimensions {
	content := u.buttonLabel(buttonRegular, label)
	if hint != "" {
		content = u.chordContent(label, hint, kind, buttonRegular)
	}
	return u.buttonWith(gtx, c, id, kind, buttonRegular, func(ink color.NRGBA) layout.Widget {
		w := content(ink)
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return w(gtx)
		}
	})
}

func (d *ovDeckView) agentClose(u *UI, gtx layout.Context, s *ovShown, key string) layout.Dimensions {
	tip := fmt.Sprintf("Closes %s's tab in %s (%s). Its worktree and changes stay. ⌘Z brings it back.", s.agent.Name, whereOf(s), u.hint(keymap.OverviewClose))
	return u.tipped(gtx, "overview:close-finished", tip, func(gtx layout.Context) layout.Dimensions {
		return u.shipButton(gtx, &d.agentCloseBtn, "overview:close-finished", "Close", key, buttonTintClose)
	})
}

func (d *ovDeckView) banner(u *UI, gtx layout.Context, v *overviewView, s *ovShown, y int) int {
	t := u.shells(s.it.PaneID)
	if t == nil || s.agent == nil {
		return 0
	}
	code, exited := t.ExitCode()
	if !exited {
		return 0
	}
	typed := strings.TrimSpace(d.text.String())
	if d.copyBtn.Clicked(gtx) && typed != "" {
		u.pendingCopy = typed
	}
	if d.restartBtn.Clicked(gtx) {
		u.sink.Push(core.RestartPane{PaneID: s.it.PaneID})
	}
	if d.closeBtn.Clicked(gtx) {
		v.closeAgent(u, s.it.PaneID)
	}
	say := ""
	if typed != "" {
		say = "You had typed: " + quoteShort(typed)
	}
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min.Y = 0
	dims := layout.Inset{Left: 18, Right: 12, Top: 7, Bottom: 7}.Layout(g, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.area("overview-exited:"+string(s.it.PaneID), u.label(theme.FontUIBold, theme.TextSize, theme.StatusColor(core.Blocked), fmt.Sprintf("%s exited (code %d)", s.agent.Name, code)).Layout)),
			hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, say)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if typed == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &d.copyBtn, "overview:copy-typed", "Copy", false)
				})
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &d.restartBtn, "overview:restart", "Restart", true)
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &d.closeBtn, "overview:close-agent", "Close", false)
			}),
		)
	})
	call := m.Stop()
	func() {
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		fillRect(gtx, dims.Size, theme.BlockedTint)
		fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), dims.Size.Y), theme.StatusColor(core.Blocked))
		call.Add(gtx.Ops)
		fillRectAt(gtx, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y), theme.Border)
	}()
	return dims.Size.Y
}

func quoteShort(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:79]) + "…"
	}
	return "“" + s + "”"
}

func ovStatusWords(s *ovShown, now time.Time) string {
	if s.agent == nil {
		if s.pane == nil || s.pane.Running.None() {
			return "at its prompt"
		}
		return "running " + strings.Join(s.pane.Running.Argv, " ")
	}
	switch s.status() {
	case core.Blocked:
		switch s.it.For {
		case core.WaitQuestion:
			return "asks a question"
		case core.WaitPlan:
			return "has a plan to approve"
		case core.WaitCard:
			return "has changes to approve"
		case core.WaitSignIn:
			return "waits for a sign-in"
		case core.WaitRead:
			return "waits for you to allow a read"
		case core.WaitPR:
			return "its pull request needs you"
		case core.WaitStart:
			return "asks how to start"
		}
		return "waits on a permission"
	case core.Done:
		return "finished"
	case core.Interrupted:
		return "cut off by a restart"
	case core.Working:
		if s.scan != "" {
			return s.scan
		}
		if !s.agent.API.None() {
			return s.agent.API.Words(now)
		}
		if s.agent.Activity != "" {
			return s.agent.Activity
		}
		return "working"
	}
	return "idle"
}

func (v *overviewView) cardWanted(u *UI) {}

func (d *ovDeckView) decided(u *UI, v *overviewView, id core.ID, what string) {
	d.startPause(u, v, id, ovPause{sent: what, did: true}, false)
}

func (d *ovDeckView) discarded(u *UI, v *overviewView, id, card core.ID) {
	v.undo.pushDiscard(u, id, card, u.state.Overview.Deck)
	v.balloons.discarded(u, id, card)
	v.motion.fly(id, d.cardR, image.Rectangle{}, ovLeaveFor, true, u.now)
	d.expectNext(u, v, id)
	u.sink.Push(core.DeckSent{PaneID: id})
	u.notePlaceDid(id, "you discarded it")
}

func (v *overviewView) cardBody(u *UI, gtx layout.Context, s *ovShown, size image.Point) layout.Dimensions {
	switch {
	case s.it.PaneID != v.curID:
	case ovShipView(v.cur, v.frontView()):
		return v.shipStepBody(u, gtx, s, size, v.frontView())
	case v.frontView() == ovViewReply && s.agent != nil:
		return v.replyBody(u, gtx, s, size)
	case v.frontView() == ovViewMain:
		return v.decisionBody(u, gtx, s, size)
	}
	if s.it.PaneID == core.CallerConcierge {
		return v.conciergeChat(u, gtx, size)
	}
	return v.terminalBody(u, gtx, s, size)
}

func (v *overviewView) terminalBody(u *UI, gtx layout.Context, s *ovShown, size image.Point) layout.Dimensions {
	pane := *s.pane
	t := u.shells(pane.ID)
	u.term.measure(u, gtx)
	slotH := gtx.Dp(slotHeight) + 1
	rr := op.Record(gtx.Ops)
	rgtx := gtx
	rgtx.Constraints = layout.Constraints{Max: size}
	rerun := u.term.rerunBar(u, rgtx, pane, t)
	rerunCall := rr.Stop()
	var note layout.Dimensions
	var noteCall op.CallOp
	if s.agent == nil && pane.Ended != nil && u.shellNoteOpen(pane.ID, pane.Ended.Seq) {
		nr := op.Record(gtx.Ops)
		ngtx := gtx
		ngtx.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y/2)}
		news, _ := u.shellNewsOf(pane.ID)
		note = layout.UniformInset(12).Layout(ngtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(640))
			return u.shellNoteField(gtx, pane.ID, news)
		})
		noteCall = nr.Stop()
	}
	h := size.Y - slotH - rerun.Size.Y - note.Size.Y
	if h <= 0 {
		return layout.Dimensions{Size: size}
	}
	fillRect(gtx, size, theme.TerminalOf(u.terminalMode()).BG)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note.Size.Y == 0 {
				return layout.Dimensions{}
			}
			fillRect(gtx, image.Pt(size.X, note.Size.Y), theme.Surface)
			noteCall.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(size.X, note.Size.Y)}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ag, hasAgent := u.state.AgentForPane(pane.ID)
			bars, n := u.slotBars(gtx.Now, pane, ag, hasAgent)
			if n == 0 {
				return layout.Dimensions{Size: image.Pt(size.X, slotH)}
			}
			return u.layoutSlot(gtx, pane, ag, bars, n)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(size.X, h))
			return u.term.layout(u, gtx, pane, t)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			rerunCall.Add(gtx.Ops)
			return rerun
		}),
	)
	u.sendBackOverTerminal(gtx, pane.ID, size, note.Size.Y+slotH)
	return layout.Dimensions{Size: size}
}

type ovPileMore struct {
	u    *UI
	more string
	w    layout.Widget
}

func (m *ovPileMore) layout(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: 10, Right: 4}.Layout(gtx, m.u.area("overview-pile-more:"+m.more, m.u.label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, m.more).Layout))
}
