package windowview

import (
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	ovPauseDip   = 400 * time.Millisecond
	OvPauseDepth = 0.85
	ovPauseFade  = 1400 * time.Millisecond
	ovFlashFor   = 300 * time.Millisecond
	ovPromptWait = 2 * time.Second
)

type ovPause struct {
	id       core.ID
	at       time.Time
	pause    time.Duration
	sent     string
	did      bool
	ship     core.ID
	unsend   *ovUnsend
	turn     time.Time
	held     key.Name
	prompt   bool
	turnAt   time.Time
	returned bool
}

func OvPauseAlpha(t, pause time.Duration, reduced bool) float32 {
	switch {
	case t >= pause:
		return 0
	case reduced:
		return OvPauseDepth
	case t < ovPauseDip:
		return 1 - (1-OvPauseDepth)*float32(t)/float32(ovPauseDip)
	}
	fade := min(ovPauseFade, pause-ovPauseDip)
	from := pause - fade
	if t < from {
		return OvPauseDepth
	}
	q := float64(t-from) / float64(max(fade, 1))
	return OvPauseDepth * float32(1+math.Cos(math.Pi*q)) / 2
}

func (d *ovDeckView) pausing(id core.ID) bool { return id != "" && d.pause.id == id }

func (d *ovDeckView) startPause(u *WindowView, v *OverviewView, id core.ID, p ovPause, working bool) {
	p.id, p.at = id, u.Now()
	p.pause = u.State().Settings.SendPauseFor(working)
	if c, ok := deckCard(v.deckNow, id); ok {
		p.turn = c.Turn.Since
	}
	if ag, ok := u.State().AgentForPane(id); ok && p.prompt {
		p.turnAt = ag.TurnAt
	} else {
		p.prompt = false
	}
	d.typed, d.waited, d.Elsewhere, d.waitFor, d.escaped = false, false, false, core.WaitNone, false
	d.text.Reset()
	d.choice = ""
	d.pause = p
	d.latePrompt = ovPause{}
	if p.pause <= 0 && !p.prompt {
		d.endPause(u, v)
		return
	}
	u.WakeAt(u.Now())
	u.WakeAt(p.at.Add(p.pause))
	if p.prompt {
		u.WakeAt(p.at.Add(ovPromptWait))
	}
}

func (d *ovDeckView) followPause(u *WindowView, v *OverviewView, front core.ID, now time.Time) {
	p := &d.pause
	if !d.pausing(front) {
		return
	}
	if c, ok := deckCard(v.deckNow, front); ok && c.Asks() && !c.Turn.Since.Before(p.at) {
		d.keep(u)
		d.waited, d.waitFor = true, c.Turn.For
		return
	}
	if p.prompt {
		if !d.promptTaken(u, front, p.turnAt) {
			if !now.Before(p.at.Add(ovPromptWait)) {
				late := *p
				late.returned = false
				d.keep(u)
				d.latePrompt = late
			}
			return
		}
		if p.returned {
			d.endPause(u, v)
			return
		}
		p.prompt = false
		if now.Sub(p.at) > ovPauseDip {
			p.at = now.Add(-ovPauseDip)
		}
		u.WakeAt(p.at.Add(p.pause))
	}
	if !now.Before(p.at.Add(p.pause)) {
		d.endPause(u, v)
	}
}

func (d *ovDeckView) followLatePrompt(u *WindowView, v *OverviewView, front core.ID) {
	p := d.latePrompt
	if front == "" || p.id != front {
		return
	}
	if c, ok := deckCard(v.deckNow, front); ok && c.Asks() && !c.Turn.Since.Before(p.at) {
		d.keep(u)
		d.waited, d.waitFor = true, c.Turn.For
		return
	}
	if !d.promptTaken(u, front, p.turnAt) {
		return
	}
	d.latePrompt = ovPause{}
	p.at, p.prompt, p.held = u.Now(), false, ""
	d.pause = p
	if p.pause <= 0 {
		d.endPause(u, v)
		return
	}
	u.WakeAt(p.at.Add(p.pause))
}

func (d *ovDeckView) returnInPause(u *WindowView, v *OverviewView) {
	p := &d.pause
	if p.prompt {
		p.returned = true
		return
	}
	d.endPause(u, v)
}

func (d *ovDeckView) pauseLeadsTo(v *OverviewView, id core.ID) string {
	switch {
	case d.fromTab && !d.othersWait(v, id):
		return "Back to the Tab"
	case d.nextAfter(v, id) != "":
		return "Next Card"
	}
	return "Back to Board"
}

func (d *ovDeckView) promptTaken(u *WindowView, id core.ID, turnAt time.Time) bool {
	ag, ok := u.State().AgentForPane(id)
	return !ok || ag.TurnPrompted && !ag.TurnAt.Equal(turnAt)
}

func (d *ovDeckView) keep(u *WindowView) {
	if d.pause.id == "" && d.latePrompt.id == "" {
		return
	}
	d.pause = ovPause{}
	d.latePrompt = ovPause{}
	u.WakeAt(u.Now())
}

func (d *ovDeckView) endPause(u *WindowView, v *OverviewView) {
	p := d.pause
	d.pause = ovPause{}
	id := p.id
	d.gone, d.goneHeard = id, false
	if p.held != "" {
		d.sentHeld = OvSentHeld{Id: id, Name: p.held, Last: u.Now()}
	}
	v.Undo.pushSend(u, id, u.State().Overview.Deck, p.unsend)
	did := "you sent " + quoteShort(p.sent)
	if p.did {
		did = "you " + p.sent
	}
	if d.fromTab && !d.othersWait(v, id) {
		u.Sink().Push(core.DeckSent{PaneID: id})
		u.notePlaceDid(id, did)
		u.CloseOverview()
		return
	}
	if d.leavesABalloon(u, v, id) {
		v.Balloons.sent(u, v, id, p.sent)
		if x := v.Balloons.List[len(v.Balloons.List)-1]; x.pane == id {
			x.did, x.card = p.did, p.ship
			if !p.turn.IsZero() {
				x.sinceTurn = p.turn
			}
		}
	}
	if !d.expectNext(u, v, id) {
		v.Board.flashAt(u, id)
	}
	u.Sink().Push(core.DeckSent{PaneID: id})
	u.notePlaceDid(id, did)
}

func (d *ovDeckView) dropPause(u *WindowView) {
	d.latePrompt = ovPause{}
	if d.pause.id == "" {
		return
	}
	id := d.pause.id
	d.pause = ovPause{}
	u.Sink().Push(core.DeckSent{PaneID: id})
}

func (d *ovDeckView) pauseAlpha(u *WindowView, id core.ID, now time.Time) float32 {
	if id != "" && id == d.gone {
		return 0
	}
	if !d.pausing(id) {
		return 1
	}
	if !u.ReduceMotion() {
		u.WakeAt(now)
	}
	t := now.Sub(d.pause.at)
	if d.pause.prompt {
		t = min(t, ovPauseDip)
		return OvPauseAlpha(t, max(d.pause.pause, ovPauseDip+1), u.ReduceMotion())
	}
	return OvPauseAlpha(t, d.pause.pause, u.ReduceMotion())
}

func (d *ovDeckView) pausePresses(u *WindowView, gtx layout.Context, id core.ID, card image.Rectangle) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.pauseTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press && (d.pausing(id) || d.latePrompt.id == id) {
			d.keep(u)
		}
	}
	if !d.pausing(id) && d.latePrompt.id != id {
		return
	}
	defer clip.Rect(card).Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &d.pauseTag)
}

func ModifierKey(n key.Name) bool {
	switch n {
	case key.NameShift, key.NameCtrl, key.NameAlt, key.NameSuper, key.NameCommand:
		return true
	}
	return false
}

func (d *ovDeckView) sentWords(u *WindowView, v *OverviewView, id core.ID) string {
	sent := strings.TrimSpace(d.text.String())
	if d.choice != "" {
		sent = d.choice
	}
	if sent == "" {
		sent = d.answerWords(u, v, id)
	}
	return sent
}

type OvSentHeld struct {
	Id   core.ID
	Name key.Name
	Last time.Time
}

func (h *OvSentHeld) Swallows(id core.ID, e key.Event, now time.Time) bool {
	if h.Name == "" || id != h.Id || e.Name != h.Name {
		return false
	}
	if e.State == key.Release || now.Sub(h.Last) > uiview.GuardRepeat {
		*h = OvSentHeld{}
		return false
	}
	h.Last = now
	return true
}
