package windowview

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
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ovHow uint8

const (
	ovCame ovHow = iota + 1
	ovNext
	ovByHand
	ovMoved
)

type ovDeckView struct {
	extra                                                            []OvShown
	front                                                            core.ID
	how                                                              ovHow
	since                                                            time.Time
	expect                                                           core.ID
	expectHow                                                        ovHow
	openedAt                                                         time.Time
	wanted                                                           core.ID
	openAt                                                           time.Time
	fromTab                                                          bool
	FocusFor                                                         core.ID
	focusWait                                                        bool
	RootFocus                                                        bool
	CardR                                                            image.Rectangle
	DrawnR                                                           image.Rectangle
	DrawnA                                                           float32
	cameOut, windowWas                                               bool
	typed                                                            bool
	text                                                             strings.Builder
	choice                                                           string
	waited                                                           bool
	waitFor                                                          core.WaitKind
	Elsewhere                                                        bool
	escPassed, escaped                                               bool
	pause                                                            ovPause
	latePrompt                                                       ovPause
	gone                                                             core.ID
	goneHeard                                                        bool
	pauseTag                                                         int
	sentHeld                                                         OvSentHeld
	doneBtn, interruptBtn, copyBtn, restartBtn, closeBtn, openTabBtn widget.Clickable
	HeadFit                                                          OvFit
	boardBtn                                                         widget.Clickable
	agentCloseBtn                                                    widget.Clickable
	againBtn, sendBtn                                                widget.Clickable
	behindFor                                                        core.ID
	behindTitle, behindKey, behindWord, behindText, behindLabel      string
	behindBtn                                                        widget.Clickable
	heads                                                            [2]widget.Clickable
	Coming                                                           core.ID
	pileRows                                                         [2]RowState
	rowS                                                             *OvShown
	rowPos, rowBehind                                                string
	beforeW, afterW                                                  layout.Widget
	pileMore                                                         [2]ovPileMore
	signs                                                            RowState
	word                                                             ovWordLabel
	labelsFor                                                        core.ID
	headLabel, whereLabel, nowLabel                                  string
	scrim                                                            int
	pile                                                             []core.DeckCard
	prev                                                             core.ID
}

func (d *ovDeckView) build(u *WindowView, v *OverviewView) {
	d.extra = d.extra[:0]
	for _, c := range v.deckNow {
		if c.PaneID == core.CallerConcierge {
			s := OvShown{It: OvItem{PaneID: core.CallerConcierge, Turn: c.Turn, Waits: true, For: c.Turn.For}}
			u.OvResolve(&s)
			d.extra = append(d.extra, s)
		}
	}
	switch front := u.State().InFront(); {
	case front == core.CallerConcierge && len(d.extra) == 0:
		s := OvShown{It: OvItem{PaneID: core.CallerConcierge}}
		u.OvResolve(&s)
		d.extra = append(d.extra, s)
	case front != "" && front != core.CallerConcierge:
		if _, ok := v.Board.Find(front); !ok {
			s := OvShown{It: OvItem{PaneID: front}}
			if u.OvResolve(&s) {
				d.extra = append(d.extra, s)
			}
		}
	}
	for _, c := range v.deckNow {
		if c.Shell() {
			d.extraShell(u, v, c.PaneID, c.Turn)
		}
	}
	if front := u.State().InFront(); front != "" && front != core.CallerConcierge {
		d.extraShell(u, v, front, core.Turn{})
	}
	d.pile = u.State().Pile(v.deckNow)
	if next, ok := u.State().NextCard(d.pile); ok && next.PaneID != d.pile[0].PaneID {
		i := slices.IndexFunc(d.pile, func(c core.DeckCard) bool { return c.PaneID == next.PaneID })
		copy(d.pile[1:i+1], d.pile[:i])
		d.pile[0] = next
	}
	d.prev = ""
	behind := u.State().Overview.Deck.Behind
	for i := len(behind) - 1; i >= 0; i-- {
		if behind[i] != u.State().InFront() {
			if _, ok := v.ShownOf(behind[i]); ok {
				d.prev = behind[i]
				break
			}
		}
	}
}

func (d *ovDeckView) moved(u *WindowView, v *OverviewView, id core.ID, how ovHow) {
	d.expect, d.expectHow = id, how
	v.Arrival.Touch(u.Now())
}

func (d *ovDeckView) follow(u *WindowView, gtx layout.Context, v *OverviewView) {
	if !u.OverviewOpen() {
		d.dropPause(u)
		d.front, d.fromTab, d.gone = "", false, ""
		return
	}
	if d.wanted != "" {
		id := d.wanted
		d.wanted = ""
		if _, ok := v.ShownOf(id); ok && u.State().InFront() != id {
			v.Open(u, id)
			return
		}
	}
	front := u.State().InFront()
	if front != d.front || d.backAfterSend(front) {
		d.met(u, v, front, gtx.Now)
	}
	d.backFromElsewhere(u, v, front, gtx.Now)
	d.Coming = ""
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

func (d *ovDeckView) backAfterSend(front core.ID) bool {
	if d.gone == "" || front != d.gone {
		return false
	}
	if !d.goneHeard {
		d.goneHeard = true
		return false
	}
	return true
}

func (d *ovDeckView) backFromElsewhere(u *WindowView, v *OverviewView, front core.ID, now time.Time) {
	back := u.WindowFocused() && !d.windowWas
	d.windowWas = u.WindowFocused()
	if back && d.cameOut && front != "" && front == v.Arrival.Card {
		v.Arrival.Arrive(front, now, v.Arrival.Choice)
	}
	if u.WindowFocused() {
		d.cameOut = false
	}
}

func (d *ovDeckView) met(u *WindowView, v *OverviewView, front core.ID, now time.Time) {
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
	v.Balloons.back(front)
	d.typed, d.waited, d.Elsewhere, d.waitFor = false, false, false, core.WaitNone
	d.escaped = false
	d.text.Reset()
	d.choice = ""
	d.FocusFor, d.focusWait = "", false
	d.RootFocus = front == ""
	if v.Cards.viewFor != front {
		v.Cards.view, v.Cards.viewFor = "", ""
	}
	v.Cards.held, v.Cards.deciding, v.Cards.withdrawnAt = core.ApprovalCard{}, "", time.Time{}
	if front == "" {
		return
	}
	if c, ok := deckCard(v.deckNow, front); ok && c.Asks() {
		d.waited, d.waitFor = true, c.Turn.For
	}
	if how == ovCame || how == ovNext {
		c, _ := deckCard(v.deckNow, front)
		v.Arrival.Arrive(front, now, ChoiceWait(c.Turn))
		d.cameOut = !u.WindowFocused()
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

func (d *ovDeckView) arrivals(u *WindowView, gtx layout.Context, v *OverviewView) {
	ask, ok := u.State().DeckUnseen(v.deckNow)
	if !ok {
		v.Arrival.Comes("", gtx.Now, uiview.OvBusy{}, false)
		return
	}
	busy := uiview.OvBusy{
		Menu:   u.AnyMenuOpen() || v.boardMenuOpen(),
		Find:   u.OverviewFilter().Active(),
		Look:   v.Look.open(),
		Modal:  u.Modal() != "",
		Press:  u.Buttons() != 0 || v.Board.drag.id != "",
		Window: u.DockHasKeys() && (ask.PaneID != core.CallerConcierge || u.FocusedToolWindow() != uiview.TwConcierge),
	}
	if at, settled := Settled(ask, gtx.Now); !settled {
		u.WakeAt(at)
		if !busy.Any() {
			d.Coming = ask.PaneID
		}
		v.Arrival.Comes("", gtx.Now, uiview.OvBusy{}, false)
		return
	}
	come, wake := v.Arrival.Comes(ask.PaneID, gtx.Now, busy, false)
	if !wake.IsZero() {
		u.WakeAt(wake)
		d.Coming = ask.PaneID
	}
	if !come {
		if p, end := v.Arrival.Pulsing(gtx.Now, ovStackPulse); p {
			u.WakeAt(end)
		}
		return
	}
	d.moved(u, v, ask.PaneID, ovCame)
	u.Sink().Push(core.DeckOpen{PaneID: ask.PaneID})
}

func (v *OverviewView) boardMenuOpen() bool {
	if v.spaceMenu.Area.Active() || v.Board.hiddenMenu.Area.Active() {
		return true
	}
	for _, w := range v.Board.w {
		if w.menu.Area.Active() {
			return true
		}
	}
	return false
}

func (d *ovDeckView) answeredElsewhere(u *WindowView, v *OverviewView, front core.ID) {
	c, ok := deckCard(v.deckNow, front)
	asks := ok && c.Asks()
	if d.Elsewhere && asks {
		d.Elsewhere, d.typed, d.choice = false, false, ""
		d.text.Reset()
		d.waitFor = c.Turn.For
		return
	}
	if !d.waited || d.Elsewhere || asks {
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
	d.Elsewhere = true
}

func (v *OverviewView) keyPasses(u *WindowView, id core.ID, e key.Event) bool {
	if id == core.CallerConcierge && id != u.State().InFront() && v.takesConciergeEsc(u, e) {
		return false
	}
	if v.Deck.sentHeld.Swallows(id, e, u.Now()) {
		return false
	}
	if id != u.State().InFront() || id == "" {
		return true
	}
	v.Arrival.KeyEvent(e, u.Now())
	if p := &v.Deck.pause; v.Deck.pausing(id) && p.held != "" && e.Name == p.held {
		if e.State == key.Release {
			p.held = ""
			return true
		}
		return false
	}
	if v.Deck.pausing(id) && e.State == key.Press && e.Modifiers == 0 && (e.Name == key.NameReturn || e.Name == key.NameEnter) {
		v.Deck.pause.held = e.Name
		v.Deck.returnInPause(u, v)
		return false
	}
	esc := e.Name == key.NameEscape && e.Modifiers == 0
	if e.State != key.Press {
		return !esc || v.Deck.escPassed
	}
	if esc {
		v.Deck.escPassed = false
		if v.overCard(u) {
			u.OverviewEscape()
			return false
		}
	}
	if v.Deck.Elsewhere {
		v.Deck.leaveElsewhere(u, v, id)
		return false
	}
	if !v.Arrival.Passes(id, e, u.Now()) {
		u.WakeAt(u.Now().Add(uiview.GuardBlink))
		return false
	}
	if n, ok := ctrlDigit(e); ok {
		v.openDigit(u, n)
		return false
	}
	if esc {
		v.Deck.escPassed = true
	}
	return true
}

func (v *OverviewView) overCard(u *WindowView) bool {
	return u.Peeking() || u.PanelInOverview() || v.Look.open() || u.OverviewFilter().Open
}

func (v *OverviewView) textPasses(u *WindowView, id core.ID, text string) bool {
	if id != u.State().InFront() || id == "" {
		return true
	}
	if v.Deck.Elsewhere {
		v.Deck.leaveElsewhere(u, v, id)
		return false
	}
	if !v.Arrival.TextPasses(id, text, u.Now()) {
		u.WakeAt(u.Now().Add(uiview.GuardBlink))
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

func (v *OverviewView) sentToPane(u *WindowView, id core.ID, e key.Event, text string) {
	d := &v.Deck
	if id == "" || id != u.State().InFront() {
		return
	}
	if (d.pausing(id) || d.latePrompt.id == id) && (text != "" || e.State == key.Press && !ModifierKey(e.Name)) {
		d.keep(u)
	}
	send := false
	choice := d.waited && (d.waitFor == core.WaitPermission || d.waitFor == core.WaitPlan)
	pick := ""
	switch {
	case text != "":
		if uiview.IsDigitText(text) && choice {
			send, pick = true, text
			break
		}
		switch {
		case uiview.IsDigitText(text) && d.waited && d.waitFor == core.WaitQuestion && !d.typed:
			if t := u.Shells()(id); t != nil {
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
			if t := u.Shells()(id); t != nil {
				d.choice = choiceWords(t.Snapshot(), "❯")
			}
			d.typed = true
		}
	}
	if send {
		prompt := d.typed && !choice
		d.choice = ""
		if t := u.Shells()(id); t != nil && pick != "" {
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

func (d *ovDeckView) send(u *WindowView, v *OverviewView, id core.ID) { d.sendAs(u, v, id, false) }

func (d *ovDeckView) sendAs(u *WindowView, v *OverviewView, id core.ID, prompt bool) {
	working := false
	if ag, ok := u.State().AgentForPane(id); ok {
		working = !d.waited && ag.Status == core.Working
	}
	d.startPause(u, v, id, ovPause{sent: d.sentWords(u, v, id), prompt: prompt}, working)
}

func (d *ovDeckView) leavesABalloon(u *WindowView, v *OverviewView, id core.ID) bool {
	if d.othersWait(v, id) {
		return true
	}
	if v.TileRectOf(id).Empty() {
		return true
	}
	c, ok := u.State().CardOf(id)
	return ok && c.IsShip()
}

func (d *ovDeckView) othersWait(v *OverviewView, id core.ID) bool {
	return slices.ContainsFunc(v.deckNow, func(c core.DeckCard) bool { return c.PaneID != id })
}

func (d *ovDeckView) answerWords(u *WindowView, v *OverviewView, id core.ID) string {
	if d.waitFor == core.WaitPermission {
		return "the permission"
	}
	if d.waitFor == core.WaitPlan {
		return "the plan"
	}
	return "an answer"
}

func (d *ovDeckView) expectNext(u *WindowView, v *OverviewView, leaving core.ID) bool {
	next := d.nextAfter(v, leaving)
	if next == "" {
		return false
	}
	d.expect, d.expectHow = next, ovNext
	return true
}

func (d *ovDeckView) nextAfter(v *OverviewView, leaving core.ID) core.ID {
	for _, c := range d.pile {
		if c.PaneID != leaving {
			return c.PaneID
		}
	}
	for _, c := range v.deckNow {
		if c.PaneID != leaving {
			return c.PaneID
		}
	}
	return ""
}

func (d *ovDeckView) leaveElsewhere(u *WindowView, v *OverviewView, id core.ID) {
	d.Elsewhere = false
	v.Balloons.elsewhere(u, v, id)
	d.expectNext(u, v, id)
	u.Sink().Push(core.DeckLeave{PaneID: id})
}

func (d *ovDeckView) next(u *WindowView, v *OverviewView) {
	if !u.OverviewInside() || len(d.pile) == 0 {
		return
	}
	v.Undo.push(u, "Skip to the Next Card", core.RestoreDeck{Deck: u.State().Overview.Deck})
	d.moved(u, v, d.pile[0].PaneID, ovMoved)
	u.notePlaceDid(u.State().InFront(), "you skipped it with "+u.Hint(keymap.OverviewNext))
	u.Sink().Push(core.DeckNext{})
}

func (d *ovDeckView) back(u *WindowView, v *OverviewView) {
	if !u.OverviewInside() || d.prev == "" {
		return
	}
	v.Undo.push(u, "Go Back a Card", core.RestoreDeck{Deck: u.State().Overview.Deck})
	d.moved(u, v, d.prev, ovMoved)
	u.Sink().Push(core.DeckBack{})
}

func (d *ovDeckView) done(u *WindowView, v *OverviewView) {
	id := u.State().InFront()
	if id == "" {
		return
	}
	if g, _ := v.Arrival.Guarding(id, u.Now()); g {
		v.Arrival.HeldAt = u.Now()
		return
	}
	d.doneWith(u, v, id)
}

func canDone(u *WindowView, s *OvShown) bool {
	if s.Agent == nil || s.Agent.Status == core.Working {
		return false
	}
	_, ok := u.State().ResultOf(s.Agent.ID)
	return ok
}

func (d *ovDeckView) doneWith(u *WindowView, v *OverviewView, id core.ID) {
	ag, ok := u.State().AgentForPane(id)
	if !ok {
		d.shellDone(u, v, id)
		return
	}
	r, ok := u.State().ResultOf(ag.ID)
	if !ok {
		return
	}
	u.CountUse(func(c *reportpb.Usage) { c.Overview.CardMarkedDone++ })
	name := u.AgentTitle(&ag)
	v.Undo.push(u, fmt.Sprintf("Done on %q", name), core.RestoreResults{Results: []core.AgentResult{r}}, core.RestoreDeck{Deck: u.State().Overview.Deck})
	u.notePlaceDid(id, "Done")
	if id == u.State().InFront() {
		d.expectNext(u, v, id)
		u.Sink().Push(core.DeckDone{PaneID: id})
		return
	}
	u.Sink().Push(core.DoneWith{AgentIDs: []core.ID{ag.ID}})
}

func interruptKey() string { return keymap.Spell("⌃C") }

func (d *ovDeckView) interrupt(u *WindowView, id core.ID) {
	t := u.Shells()(id)
	if t == nil {
		return
	}
	_, _ = t.SendKey(key.Event{Name: "C", Modifiers: key.ModCtrl, State: key.Press}, "")
	if ag, ok := u.State().AgentForPane(id); ok {
		u.Sink().Push(core.AgentInterrupted{AgentID: ag.ID})
	}
}

func (d *ovDeckView) hints(u *WindowView, v *OverviewView, out []ovHint) []ovHint {
	back, next := keyWord(u.Hint(keymap.OverviewPrevious)), keyWord(u.Hint(keymap.OverviewNext))
	if u.VimOn() {
		back, next = keymap.Spell("⌥J"), keymap.Spell("⌥K")
	}
	if front := u.State().InFront(); d.pausing(front) && !d.pause.returned {
		out = append(out, ovHint{keys: keyWord(u.Hint(keymap.OverviewStepIn)), Does: d.pauseLeadsTo(v, front), Id: "pause-return", strong: true, run: func() { d.returnInPause(u, v) }})
	}
	if d.prev != "" {
		if s, ok := v.ShownOf(d.prev); ok {
			out = append(out, ovHint{keys: back, Does: s.Title, Id: "back", strong: true, run: func() { d.back(u, v) }})
		}
	}
	out = append(out, ovHint{keys: keyWord(u.Hint(keymap.OverviewStepOut)), Does: "Back to Board", Id: "board", strong: true, run: func() { v.putBack(u) }})
	if front := u.State().InFront(); front != "" && front != core.CallerConcierge {
		if c, waits := deckCard(v.deckNow, front); !waits || c.Shell() {
			out = append(out, ovHint{keys: keyWord(u.Hint(keymap.OverviewOpenTab)), Does: "Open Its Tab", Id: "open-tab", run: func() { v.openTab(u, front) }})
		}
	}
	if len(d.pile) > 0 {
		if s, ok := v.ShownOf(d.pile[0].PaneID); ok {
			out = append(out, ovHint{keys: next, Does: s.Title, Id: "next", strong: true, run: func() { d.next(u, v) }})
		}
	}
	return out
}

func cardRect(gtx layout.Context, area image.Rectangle) image.Rectangle {
	side := gtx.Dp(ovSide)
	return image.Rect(area.Min.X+side, area.Min.Y+gtx.Dp(ovCardTop), area.Max.X-side, area.Max.Y-gtx.Dp(ovCardBottom))
}

func (d *ovDeckView) layout(u *WindowView, gtx layout.Context, v *OverviewView, area image.Rectangle) {
	card := cardRect(gtx, area)
	d.CardR = card
	id := u.State().InFront()
	s, ok := v.ShownOf(id)
	if !ok {
		return
	}
	d.veilTiles(gtx, v, area)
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
		kit.LabelledBox("overview:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: area.Size()} })(gtx)
	}()
	if card.Dx() <= 0 || card.Dy() <= gtx.Dp(ovCardHead) {
		return
	}
	d.pileHeads(u, gtx, v, card)
	alpha := d.pauseAlpha(u, id, gtx.Now)
	d.DrawnR, d.DrawnA = card, alpha
	if alpha < 1 {
		func() {
			defer paint.PushOpacity(gtx.Ops, min(alpha*3, 1)).Pop()
			rad := gtx.Dp(ovCardRadius)
			kit.FillRoundRectAt(gtx, card, theme.TerminalOf(u.TerminalModeNow()).BG, rad)
			head := image.Rect(card.Min.X, card.Min.Y, card.Max.X, min(card.Min.Y+d.cardHeadHeight(gtx), card.Max.Y))
			fill := ovCardHeadFill(u, s)
			kit.FillRoundRectAt(gtx, head, fill, rad)
			kit.FillRectAt(gtx, image.Rect(head.Min.X, max(head.Max.Y-rad, head.Min.Y), head.Max.X, head.Max.Y), fill)
		}()
	}
	func() {
		if alpha < 1 {
			defer paint.PushOpacity(gtx.Ops, max(alpha, 0)).Pop()
		}
		defer op.Offset(card.Min).Push(gtx.Ops).Pop()
		gtx := gtx
		gtx.Constraints = layout.Exact(card.Size())
		d.card(u, gtx, v, s)
	}()
	if alpha <= 0 {
		func() {
			defer clip.Rect(card).Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &d.scrim)
		}()
	}
	d.pausePresses(u, gtx, id, card)
}

func (d *ovDeckView) veilTiles(gtx layout.Context, v *OverviewView, area image.Rectangle) {
	b := &v.Board
	defer clip.Rect(b.GridR.Add(area.Min).Intersect(area)).Push(gtx.Ops).Pop()
	rad := gtx.Dp(ovTileR)
	veil := OvVeil()
	for i := range b.Cells {
		r := b.Shown[i].Rect.Sub(b.scroll).Add(area.Min)
		if !r.Overlaps(area) {
			continue
		}
		kit.FillRoundRectAt(gtx, r.Inset(-1), veil, rad+1)
	}
}

func OvVeil() kit.Colour {
	c := OvGround()
	c.A = 0xcc
	if theme.Current() == theme.Light {
		c.A = 0x99
	}
	return c
}

func (d *ovDeckView) focus(u *WindowView, gtx layout.Context, v *OverviewView, id core.ID) {
	switch {
	case u.Modal() != "":
		d.FocusFor = ""
	case d.FocusFor != id:
		d.FocusFor, d.focusWait = id, true
		u.WakeAt(gtx.Now)
	case d.focusWait:
		d.focusWait = false
		var tag event.Tag = u.RootFocusTag()
		if v.FrontView() == ovViewTerminal || v.FrontView() == OvViewReply && v.Cards.replyFocus == id {
			tag = &u.Term.State(id).Tag
		}
		v.Cards.replyFocus = ""
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
}

func (d *ovDeckView) pileHeads(u *WindowView, gtx layout.Context, v *OverviewView, card image.Rectangle) {
	n := min(len(d.pile), 2)
	for i := n - 1; i >= 0; i-- {
		c := d.pile[i]
		s, ok := v.ShownOf(c.PaneID)
		if !ok {
			continue
		}
		btn := &d.heads[i]
		st := &d.pileRows[i]
		resumed := s.Agent != nil && uiview.Resumable(u.State(), *s.Agent) && st.Resume.Clicked(gtx)
		if resumed {
			u.Sink().Push(core.ResumeInterrupted{AgentID: s.Agent.ID})
		}
		cpu := s.Agent != nil && st.cpuMark.Click.Clicked(gtx)
		if cpu {
			u.ShowCPUUse(string(c.PaneID))
		}
		if btn.Clicked(gtx) && !resumed && !cpu {
			v.Undo.push(u, "Skip to "+s.Title, core.RestoreDeck{Deck: u.State().Overview.Deck})
			d.moved(u, v, c.PaneID, ovMoved)
			u.Sink().Push(core.DeckNext{To: c.PaneID})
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
			btn.Layout(gtx, kit.Labelled("overview-pile:"+string(c.PaneID), func(gtx layout.Context) layout.Dimensions {
				return d.head(u, gtx, s, c, i, more)
			}))
		}()
	}
}

func (d *ovDeckView) head(u *WindowView, gtx layout.Context, s *OvShown, c core.DeckCard, i int, more string) layout.Dimensions {
	size := gtx.Constraints.Max
	rad := gtx.Dp(12)
	fill := theme.Mix(theme.Surface, theme.Bg, float32(i)*0.4)
	rr := clip.RRect{Rect: image.Rectangle{Max: size}, NW: rad, NE: rad}
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, fill, rad)
	u.Strokes.Rrect(gtx, rr.Rect, rad, 1, theme.Border)
	ink := theme.Text
	if i > 0 {
		ink = theme.TextDim
	}
	word, wordInk := tileWord(u, s, gtx.Now)
	gtx.Constraints = layout.Exact(image.Pt(size.X, gtx.Dp(ovHeadStep)))
	if ovAgentRow(s) {
		a := u.Overview.Board.agentLinesOn(u, s, &d.pileRows[i])
		if more != "" {
			pm := &d.pileMore[i]
			pm.more = more
			if pm.w == nil {
				pm.w = func(gtx layout.Context) layout.Dimensions { return pm.layout(u, gtx) }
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

func (d *ovDeckView) headRow(u *WindowView, gtx layout.Context, s *OvShown, ink kit.Colour, more, word string, wordInk kit.Colour) layout.Dimensions {
	{
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Overview.Board.dot(u, gtx, s) }),
			kit.Hspace(9),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !u.ovSeveralSpaces() || s.Space == nil {
					return layout.Dimensions{}
				}
				space := u.Overview.Board.tileW(s.It.PaneID).spaceOf(s.Space.Name)
				return layout.Inset{Right: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, space).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSize, ink, s.Title)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			kit.Hspace(9),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if s.wt == nil {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, s.wt.DisplayName())
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if more == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 10}.Layout(gtx, u.Area("overview-pile-more:"+more, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, more).Layout))
			}),
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, wordInk, word).Layout),
		)
	}
}

func whereOf(s *OvShown) string {
	if s.Space == nil || s.wt == nil {
		return "bento"
	}
	return s.Space.Name + " / " + s.wt.DisplayName()
}

func (d *ovDeckView) card(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown) {
	size := gtx.Constraints.Max
	rad := gtx.Dp(ovCardRadius)
	u.Surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.TerminalOf(u.TerminalModeNow()).BG, rad)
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
		u.Area("overview:card:"+string(s.It.PaneID), func(gtx layout.Context) layout.Dimensions {
			return v.cardBody(u, gtx, s, gtx.Constraints.Max)
		})(gtx)
	}()
	headCall.Add(gtx.Ops)
	kit.FillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.Border)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, rad, 1, theme.BorderLight)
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

func ovCardHeadFill(u *WindowView, s *OvShown) kit.Colour {
	if OvHeadAsks(u, s) {
		return theme.BlockedTint
	}
	return theme.Surface
}

func (d *ovDeckView) cardHeadHeight(gtx layout.Context) int {
	h := ovCardPadTop + ovCardRow1 + ovCardRowGap + ovCardRow2 + ovCardPadBot
	if d.HeadFit.Two {
		h += ovCardRowGap + ovCardRow2
	}
	return gtx.Dp(h)
}

func (d *ovDeckView) cardHead(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown) layout.Dimensions {
	id := s.It.PaneID
	rad := gtx.Dp(ovCardRadius)
	fill := ovCardHeadFill(u, s)
	at, of := u.State().DeckPlace(v.deckNow)
	pos := ""
	if at > 0 {
		pos = fmt.Sprintf("%d of %d", at, of)
	}
	word, wordInk := tileWord(u, s, gtx.Now)
	word = signedWord(s, word)
	if d.Elsewhere {
		word, wordInk = "answered elsewhere", theme.TextDim
	}
	if w := u.cardWords(s, gtx.Now); w != "" {
		word = w
	}
	if d.doneBtn.Clicked(gtx) {
		d.done(u, v)
	}
	if d.interruptBtn.Clicked(gtx) {
		d.interrupt(u, id)
	}
	if d.boardBtn.Clicked(gtx) {
		v.putBack(u)
	}
	if d.openTabBtn.Clicked(gtx) {
		v.openTab(u, id)
	}
	if d.agentCloseBtn.Clicked(gtx) {
		v.closeAgent(u, id)
	}
	if s.Agent != nil && uiview.Resumable(u.State(), *s.Agent) && d.signs.Resume.Clicked(gtx) {
		u.Sink().Push(core.ResumeInterrupted{AgentID: s.Agent.ID})
	}
	shellFail := s.Agent == nil && s.pane != nil && s.pane.Ended.Mark()
	if shellFail {
		if d.againBtn.Clicked(gtx) {
			d.shellAgain(u, v, id)
		}
		if d.sendBtn.Clicked(gtx) {
			news, _ := u.ShellNewsOf(id)
			u.OpenShellNote(id, news)
		}
	}
	btn := ""
	switch {
	case shellFail:
		btn = "Shell"
	case s.Agent != nil && s.Agent.Status == core.Working:
		btn = "Interrupt"
	case canDone(u, s):
		btn = "Done"
	}
	blink := v.Arrival.Blinking(gtx.Now)
	if blink {
		u.WakeAt(gtx.Now.Add(uiview.GuardBlink))
	}
	behind := d.behindWords(u, v, id)
	if d.behindBtn.Clicked(gtx) && behind != "" {
		v.Undo.push(u, "Skip to "+d.behindTitle, core.RestoreDeck{Deck: u.State().Overview.Deck})
		d.moved(u, v, d.behindFor, ovMoved)
		u.Sink().Push(core.DeckNext{To: d.behindFor})
	}
	if g, until := v.Arrival.Guarding(id, gtx.Now); g {
		kit.LabelledBox("overview-guard:"+string(id), menus.Nothing)(gtx)
		u.WakeAt(until)
	}
	now, nowInk := u.Overview.Board.nowLine(u, s, gtx.Now)
	var lines agentLines
	if ovAgentRow(s) {
		lines = d.agentLines(u, s, fill, pos, blink, behind)
	}
	d.fitHead(u, gtx, s, now, btn, d.underWidth(u, gtx, s, now, lines))
	size := image.Pt(gtx.Constraints.Max.X, d.cardHeadHeight(gtx))
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, fill, rad)
	kit.FillRectAt(gtx, image.Rect(0, size.Y-rad, size.X, size.Y), fill)
	gtx.Constraints = layout.Exact(size)
	fit := &d.HeadFit
	inset := cardInset(s)
	rowRight := unit.Dp(0)
	if ovAgentRow(s) {
		rowRight = theme.Pad
	}
	kit.LabelledBox(d.labelsOf(id).headLabel, func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := func(h unit.Dp, w layout.Widget) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(h)))
					return ovMid(gtx, w)
				})
			}
			keys := !fit.Compact
			views := func(gtx layout.Context) layout.Dimensions {
				if !fit.Two {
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
					case s.Agent.Status == core.Working:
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
				kit.Vspace(ovCardRowGap),
				row(ovCardRow2, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, nowLine),
						fit.space(ovCardNowGap),
						fit.rigid(views),
						fit.rigid(func(gtx layout.Context) layout.Dimensions {
							if fit.Two {
								return layout.Dimensions{}
							}
							return buttons(gtx)
						}),
					)
				}),
			}
			if fit.Two {
				children = append(children, kit.Vspace(ovCardRowGap), row(ovCardRow2, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						fit.rigid(buttons),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})(gtx)
	d.HeadFit.Done()
	return layout.Dimensions{Size: size}
}

func (d *ovDeckView) fitHead(u *WindowView, gtx layout.Context, s *OvShown, now, btn string, under int) {
	in := cardInset(s)
	room := gtx.Constraints.Max.X - gtx.Dp(in.Left+in.Right)
	w := func(f font.Font, size unit.Sp, text string) int {
		return u.Overview.Board.widthIn(u, gtx, f, size, text)
	}
	words := min(w(theme.FontUI, theme.TextSize, now), gtx.Dp(ovCardNowMin)) + gtx.Dp(cardNowInset(btn))
	if ovAgentRow(s) {
		words = under
	}
	key := func(h string) int {
		if h == "" {
			return 0
		}
		return gtx.Dp(uiview.ButtonHintGap) + w(theme.FontUI, kit.ButtonText(kit.ButtonRegular), h)
	}
	drop := key(keyWord(u.Hint(keymap.OverviewStepOut)))
	switch btn {
	case "Shell":
		drop += key(u.Hint(keymap.OverviewDone))
	}
	if s.Agent != nil {
		drop += key(u.Hint(keymap.OverviewOpenTab)) + key(u.Hint(keymap.OverviewClose))
		drop += d.actWidth(u, gtx, true) - d.actWidth(u, gtx, false)
	}
	if u.Overview.switchShows(u, s) {
		drop += key(u.Hint(keymap.OverviewView))
	}
	first := d.HeadFit.Fixed == 0
	if d.HeadFit.Decide(room, words, drop) || first {
		u.WakeAt(gtx.Now)
	}
}

func (d *ovDeckView) cardTop(u *WindowView, gtx layout.Context, s *OvShown, fill kit.Colour, pos, word string, wordInk kit.Colour, btn string, blink bool, behind string) layout.Dimensions {
	id := s.It.PaneID
	d.word.prefix = "overview-card-word:"
	h := ovHeadRow{s: s, look: ovCardLook, st: &d.signs, word: word, ink: wordInk, labels: &d.word}
	h.where, h.whereLabel = d.whereOf(s, btn), d.labelsOf(id).whereLabel
	if btn == "Shell" {
		h.name, h.face = s.pane.Ended.Line, theme.FontMonoBold
		news := &core.ShellNews{End: *s.pane.Ended}
		h.lead = kit.LabelledBox("overview-card-disc:"+shellDiscWord(news), func(gtx layout.Context) layout.Dimensions { return u.ShellDisc(gtx, news) })
	}
	if btn == "Shell" || blink {
		h.title = d.cardTitle(u, s, fill, btn, blink)
	}
	if behind != "" || pos != "" && !d.HeadFit.Compact {
		h.before = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if behind == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.QuietControl(gtx, &d.behindBtn, d.behindLabel, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.StatusColor(core.Blocked), behind).Layout)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if pos == "" || d.HeadFit.Compact {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10, Right: 10}.Layout(gtx, u.Area("overview-pos:"+pos, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, pos).Layout))
				}),
			)
		}
	}
	return u.Overview.Board.headRow(u, gtx, h)
}

func (d *ovDeckView) agentLines(u *WindowView, s *OvShown, fill kit.Colour, pos string, blink bool, behind string) agentLines {
	a := u.Overview.Board.agentLinesOn(u, s, &d.signs)
	if blink {
		a.wrapTitle = func(title layout.Widget) layout.Widget { return d.blinkBox(s, fill, title) }
	}
	d.rowS, d.rowPos, d.rowBehind = s, pos, behind
	if d.beforeW == nil {
		d.beforeW = func(gtx layout.Context) layout.Dimensions { return d.beforeSigns(u, gtx) }
		d.afterW = func(gtx layout.Context) layout.Dimensions { return d.afterSigns(u, gtx) }
	}
	if behind != "" || pos != "" && !d.HeadFit.Compact {
		a.before = d.beforeW
	}
	a.after = d.afterW
	return u.agentLinesFor(a)
}

func (d *ovDeckView) beforeSigns(u *WindowView, gtx layout.Context) layout.Dimensions {
	pos, behind := d.rowPos, d.rowBehind
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if behind == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, &d.behindBtn, d.behindLabel, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.StatusColor(core.Blocked), behind).Layout)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if pos == "" || d.HeadFit.Compact {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10, Right: 4}.Layout(gtx, u.Area("overview-pos:"+pos, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, pos).Layout))
		}),
	)
}

func (d *ovDeckView) afterSigns(u *WindowView, gtx layout.Context) layout.Dimensions {
	return digitBox(u, gtx, d.rowS.It.PaneID, ovCardLook.digit)
}

func (d *ovDeckView) underWidth(u *WindowView, gtx layout.Context, s *OvShown, now string, lines agentLines) int {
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
	case s.Agent.Status == core.Working:
		words = u.Overview.Board.widthIn(u, gtx, theme.FontUI, theme.TextSizeNote, now)
	}
	return min(words, gtx.Dp(ovCardNowMin)) + inset
}

func (d *ovDeckView) blinkBox(s *OvShown, fill kit.Colour, title layout.Widget) layout.Widget {
	return kit.LabelledBox("overview-blink:"+string(s.It.PaneID), func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, title)
		call := m.Stop()
		kit.FillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Mix(fill, theme.StatusColor(core.Blocked), 0.35), gtx.Dp(6))
		call.Add(gtx.Ops)
		return dims
	})
}

func (d *ovDeckView) cardTitle(u *WindowView, s *OvShown, fill kit.Colour, btn string, blink bool) layout.Widget {
	id := s.It.PaneID
	l := u.Label(theme.FontUIBold, ovCardLook.name, theme.Text, s.Title)
	if btn == "Shell" {
		l = u.Label(theme.FontMonoBold, ovCardLook.name, theme.Text, s.pane.Ended.Line)
	}
	l.MaxLines = 1
	title := l.Layout
	if btn == "Shell" {
		title = u.Area("overview-card-command:"+s.pane.Ended.Line, l.Layout)
	}
	if !blink {
		return title
	}
	return kit.LabelledBox("overview-blink:"+string(id), func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, title)
		call := m.Stop()
		kit.FillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Mix(fill, theme.StatusColor(core.Blocked), 0.35), gtx.Dp(6))
		call.Add(gtx.Ops)
		return dims
	})
}

func (d *ovDeckView) whereOf(s *OvShown, btn string) string {
	if btn == "Shell" {
		return shellCardWhere(s)
	}
	if s.wt == nil {
		return ""
	}
	return s.wt.DisplayName()
}

func cardInset(s *OvShown) layout.Inset {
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

func (d *ovDeckView) cardNow(u *WindowView, gtx layout.Context, s *OvShown, btn, now string, ink kit.Colour) layout.Dimensions {
	return layout.Inset{Left: cardNowInset(btn)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, ink, now)
		l.MaxLines = 1
		return u.Area(d.labelsOf(s.It.PaneID).nowLabel, l.Layout)(gtx)
	})
}

func (d *ovDeckView) behindWords(u *WindowView, v *OverviewView, front core.ID) string {
	c, ok := u.State().DeckUnseen(d.pile)
	if !ok || c.PaneID == front {
		return ""
	}
	s, ok := v.ShownOf(c.PaneID)
	if !ok {
		return ""
	}
	key := u.Hint(keymap.OverviewNext)
	word := " asks · "
	switch {
	case c.Shell():
		word = " failed · "
	case !c.Asks():
		word = " finished · "
	}
	if d.behindFor != c.PaneID || d.behindTitle != s.Title || d.behindKey != key || d.behindWord != word || d.behindText == "" {
		d.behindFor, d.behindTitle, d.behindKey, d.behindWord = c.PaneID, s.Title, key, word
		d.behindText = s.Title + word + key
		d.behindLabel = "overview-behind:" + d.behindText
	}
	return d.behindText
}

func (d *ovDeckView) cardButtons(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown, btn string, keys bool) layout.Dimensions {
	id := s.It.PaneID
	hint := func(h string) string {
		if !keys {
			return ""
		}
		return h
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if btn == "Shell" {
				label, _ := u.ShellSendLabel(id)
				again := "Run Again"
				if s.pane.Kind == core.PaneRun {
					again = "Run"
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.ShipButton(gtx, &d.doneBtn, "overview:done", "Done", hint(u.Hint(keymap.OverviewDone)), kit.ButtonPlain)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.ShipButton(gtx, &d.againBtn, "overview:run-again", again, "", kit.ButtonTintWork)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.ShipButton(gtx, &d.sendBtn, "overview:shell-send", label, "", kit.ButtonPrimary)
						})
					}),
				)
			}
			if s.Agent == nil {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.ShipButton(gtx, &d.openTabBtn, "overview:open-tab", "Open Its Tab", hint(u.Hint(keymap.OverviewOpenTab)), kit.ButtonTintOpen)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return d.agentClose(u, gtx, s, hint(u.Hint(keymap.OverviewClose)))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = d.actWidth(u, gtx, keys)
						if btn != "Done" && btn != "Interrupt" {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
						}
						if btn == "Interrupt" {
							return d.actButton(u, gtx, &d.interruptBtn, "overview:interrupt", "Interrupt", hint(interruptKey()), kit.ButtonTintWork)
						}
						if u.askTakesReturn(s.It.PaneID, uiview.PromptOverview) {
							return d.actButton(u, gtx, &d.doneBtn, "overview:done", "Done", "", kit.ButtonPlain)
						}
						return d.actButton(u, gtx, &d.doneBtn, "overview:done", "Done", hint(u.Hint(keymap.OverviewDone)), kit.ButtonPrimary)
					})
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ShipButton(gtx, &d.boardBtn, "overview:back-to-board", "Back to Board", hint(keyWord(u.Hint(keymap.OverviewStepOut))), kit.ButtonPlain)
			})
		}),
	)
}

func (d *ovDeckView) actWidth(u *WindowView, gtx layout.Context, keys bool) int {
	w := func(f font.Font, text string) int {
		return u.Overview.Board.widthIn(u, gtx, f, kit.ButtonText(kit.ButtonRegular), text)
	}
	button := func(label, key string) int {
		x := 2*gtx.Dp(kit.ButtonPadX) + w(theme.FontUIMedium, label)
		if keys && key != "" {
			x += gtx.Dp(uiview.ButtonHintGap) + w(theme.FontUI, key)
		}
		return x
	}
	return max(button("Interrupt", interruptKey()), button("Done", u.Hint(keymap.OverviewDone)))
}

func (d *ovDeckView) actButton(u *WindowView, gtx layout.Context, c *widget.Clickable, id, label, hint string, kind kit.ButtonKind) layout.Dimensions {
	content := u.ButtonLabel(kit.ButtonRegular, label)
	if hint != "" {
		content = u.ChordContent(label, hint, kind, kit.ButtonRegular)
	}
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		w := content(ink)
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return w(gtx)
		}
	})
}

func (d *ovDeckView) agentClose(u *WindowView, gtx layout.Context, s *OvShown, key string) layout.Dimensions {
	tip := fmt.Sprintf("Close %s in %s (%s; %s to undo). Worktree and changes stay.", s.Agent.Name, whereOf(s), u.Hint(keymap.OverviewClose), u.Hint(keymap.OverviewUndo))
	return u.Tipped(gtx, "overview:close-finished", tip, func(gtx layout.Context) layout.Dimensions {
		return u.ShipButton(gtx, &d.agentCloseBtn, "overview:close-finished", "Close", key, kit.ButtonTintClose)
	})
}

func (d *ovDeckView) banner(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown, y int) int {
	t := u.Shells()(s.It.PaneID)
	if t == nil || s.Agent == nil {
		return 0
	}
	code, exited := t.ExitCode()
	if !exited {
		return 0
	}
	typed := strings.TrimSpace(d.text.String())
	if d.copyBtn.Clicked(gtx) && typed != "" {
		u.SetPendingCopy(typed)
	}
	if d.restartBtn.Clicked(gtx) {
		u.Sink().Push(core.RestartPane{PaneID: s.It.PaneID})
	}
	if d.closeBtn.Clicked(gtx) {
		v.closeAgent(u, s.It.PaneID)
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
			layout.Rigid(u.Area("overview-exited:"+string(s.It.PaneID), u.Label(theme.FontUIBold, theme.TextSize, theme.StatusColor(core.Blocked), fmt.Sprintf("%s exited (code %d)", s.Agent.Name, code)).Layout)),
			kit.Hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, say)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if typed == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &d.copyBtn, "overview:copy-typed", "Copy", false)
				})
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &d.restartBtn, "overview:restart", "Restart", true)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &d.closeBtn, "overview:close-agent", "Close", false)
			}),
		)
	})
	call := m.Stop()
	func() {
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		kit.FillRect(gtx, dims.Size, theme.BlockedTint)
		kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), dims.Size.Y), theme.StatusColor(core.Blocked))
		call.Add(gtx.Ops)
		kit.FillRectAt(gtx, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y), theme.Border)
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

func OvStatusWords(s *OvShown, now time.Time) string {
	if s.Agent == nil {
		if s.pane == nil || s.pane.Running.None() {
			return "at its prompt"
		}
		return "running " + strings.Join(s.pane.Running.Argv, " ")
	}
	if s.pane != nil && s.pane.StopLeft != nil {
		return StopLeftWord(*s.pane)
	}
	switch s.status() {
	case core.Blocked:
		switch s.It.For {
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
		case core.WaitHold:
			return "is held: its budget or a rule stopped it"
		}
		if s.stuck != "" {
			return s.stuck
		}
		return "waits on a permission"
	case core.Done:
		return "finished"
	case core.Interrupted:
		return "cut off by a restart"
	case core.Working:
		if s.Scan != "" {
			return s.Scan
		}
		if !s.Agent.API.None() {
			return s.Agent.API.Words(now)
		}
		if s.Agent.Activity != "" {
			return s.Agent.Activity
		}
		return "working"
	}
	if why := neverRanWord(s.pane); why != "" {
		return why
	}
	return "idle"
}

func (v *OverviewView) cardWanted(u *WindowView) {}

func (d *ovDeckView) decided(u *WindowView, v *OverviewView, id core.ID, what string) {
	d.startPause(u, v, id, ovPause{sent: what, did: true}, false)
}

func (d *ovDeckView) decidedSend(u *WindowView, v *OverviewView, id core.ID, what string, un *ovUnsend) {
	d.startPause(u, v, id, ovPause{sent: what, did: true, unsend: un}, false)
}

func (d *ovDeckView) discarded(u *WindowView, v *OverviewView, id, card core.ID) {
	v.Undo.pushDiscard(u, id, card, u.State().Overview.Deck)
	v.Balloons.discarded(u, id, card)
	d.expectNext(u, v, id)
	u.Sink().Push(core.DeckSent{PaneID: id})
	u.notePlaceDid(id, "you discarded it")
}

func (v *OverviewView) cardBody(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) layout.Dimensions {
	switch {
	case s.It.PaneID != v.CurID:
	case OvShipView(v.Cur, v.FrontView()):
		return v.shipStepBody(u, gtx, s, size, v.FrontView())
	case v.FrontView() == OvViewReply && s.Agent != nil:
		return v.replyBody(u, gtx, s, size)
	case v.FrontView() == ovViewMain:
		return v.decisionBody(u, gtx, s, size)
	}
	if s.It.PaneID == core.CallerConcierge {
		return v.conciergeChat(u, gtx, size)
	}
	return v.terminalBody(u, gtx, s, size)
}

func (v *OverviewView) terminalBody(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) layout.Dimensions {
	pane := *s.pane
	t := u.Shells()(pane.ID)
	u.Term.Measure(u, gtx)
	slotH := gtx.Dp(SlotHeight) + 1
	rr := op.Record(gtx.Ops)
	rgtx := gtx
	rgtx.Constraints = layout.Constraints{Max: size}
	rerun := u.Term.RerunBar(u, rgtx, pane, t)
	rerunCall := rr.Stop()
	var note layout.Dimensions
	var noteCall op.CallOp
	if s.Agent == nil && pane.Ended != nil && u.ShellNoteOpen(pane.ID, pane.Ended.Seq) {
		nr := op.Record(gtx.Ops)
		ngtx := gtx
		ngtx.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y/2)}
		news, _ := u.ShellNewsOf(pane.ID)
		note = layout.UniformInset(12).Layout(ngtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(640))
			return u.ShellNoteField(gtx, pane.ID, news)
		})
		noteCall = nr.Stop()
	}
	h := size.Y - slotH - rerun.Size.Y - note.Size.Y
	if h <= 0 {
		return layout.Dimensions{Size: size}
	}
	u.PromptSee(pane.ID, uiview.PromptOverview)
	ag, hasAgent := u.State().AgentForPane(pane.ID)
	bars, n := u.SlotBars(gtx.Now, pane, ag, hasAgent)
	asks := u.WalkAsks(gtx, pane, ag, hasAgent, bars, uiview.PromptOverview)
	kit.FillRect(gtx, size, theme.TerminalOf(u.TerminalModeNow()).BG)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note.Size.Y == 0 {
				return layout.Dimensions{}
			}
			kit.FillRect(gtx, image.Pt(size.X, note.Size.Y), theme.Surface)
			noteCall.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(size.X, note.Size.Y)}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if n == 0 && !(hasAgent && pane.Kind == core.PaneAgent) && (len(asks.Items) == 0 || !asks.Folded) {
				return layout.Dimensions{Size: image.Pt(size.X, slotH)}
			}
			return u.LayoutSlotIn(gtx, pane, ag, bars, n, uiview.PromptOverview)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(size.X, h))
			return u.Term.Layout(u, gtx, pane, t)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			rerunCall.Add(gtx.Ops)
			return rerun
		}),
	)
	footH := rerun.Size.Y
	if t != nil {
		footH += ExitBarHeight(gtx, t)
	}
	u.LayoutAsk(gtx, pane, image.Pt(size.X, size.Y-footH), note.Size.Y+slotH, uiview.PromptOverview)
	if st := u.PromptStateOf(pane.ID, uiview.PromptOverview); st.Answered && s.It.PaneID == v.CurID {
		st.Answered = false
		v.Deck.decided(u, v, s.It.PaneID, "answered it")
	}
	u.SendBackOverTerminal(gtx, pane.ID, size, note.Size.Y+slotH)
	return layout.Dimensions{Size: size}
}

type ovPileMore struct {
	more string
	w    layout.Widget
}

func (m *ovPileMore) layout(u *WindowView, gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: 10, Right: 4}.Layout(gtx, u.Area("overview-pile-more:"+m.more, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, m.more).Layout))
}
