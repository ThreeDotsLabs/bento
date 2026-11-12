package ui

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
)

const (
	ovPauseDip   = 400 * time.Millisecond
	ovPauseDepth = 0.85
	ovPauseFade  = 1400 * time.Millisecond
	ovFlashFor   = 300 * time.Millisecond
	ovPromptWait = 2 * time.Second
)

type ovPause struct {
	id     core.ID
	at     time.Time
	pause  time.Duration
	sent   string
	did    bool
	ship   core.ID
	turn   time.Time
	held   key.Name
	prompt bool
	turnAt time.Time
}

func ovPauseAlpha(t, pause time.Duration, reduced bool) float32 {
	switch {
	case t >= pause:
		return 0
	case reduced:
		return ovPauseDepth
	case t < ovPauseDip:
		return 1 - (1-ovPauseDepth)*float32(t)/float32(ovPauseDip)
	}
	fade := min(ovPauseFade, pause-ovPauseDip)
	from := pause - fade
	if t < from {
		return ovPauseDepth
	}
	q := float64(t-from) / float64(max(fade, 1))
	return ovPauseDepth * float32(1+math.Cos(math.Pi*q)) / 2
}

func (d *ovDeckView) pausing(id core.ID) bool { return id != "" && d.pause.id == id }

func (d *ovDeckView) startPause(u *UI, v *overviewView, id core.ID, p ovPause, working bool) {
	p.id, p.at = id, u.now
	p.pause = u.state.Settings.SendPauseFor(working)
	if c, ok := deckCard(v.deckNow, id); ok {
		p.turn = c.Turn.Since
	}
	if ag, ok := u.state.AgentForPane(id); ok && p.prompt {
		p.turnAt = ag.TurnAt
	} else {
		p.prompt = false
	}
	d.typed, d.waited, d.elsewhere, d.waitFor, d.escaped = false, false, false, core.WaitNone, false
	d.text.Reset()
	d.choice = ""
	d.pause = p
	d.latePrompt = ovPause{}
	if p.pause <= 0 && !p.prompt {
		d.endPause(u, v)
		return
	}
	u.wakeAt(u.now)
	u.wakeAt(p.at.Add(p.pause))
	if p.prompt {
		u.wakeAt(p.at.Add(ovPromptWait))
	}
}

func (d *ovDeckView) followPause(u *UI, v *overviewView, front core.ID, now time.Time) {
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
				d.keep(u)
				d.latePrompt = late
			}
			return
		}
		p.prompt = false
		if now.Sub(p.at) > ovPauseDip {
			p.at = now.Add(-ovPauseDip)
		}
		u.wakeAt(p.at.Add(p.pause))
	}
	if !now.Before(p.at.Add(p.pause)) {
		d.endPause(u, v)
	}
}

func (d *ovDeckView) followLatePrompt(u *UI, v *overviewView, front core.ID) {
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
	p.at, p.prompt, p.held = u.now, false, ""
	d.pause = p
	if p.pause <= 0 {
		d.endPause(u, v)
		return
	}
	u.wakeAt(p.at.Add(p.pause))
}

func (d *ovDeckView) promptTaken(u *UI, id core.ID, turnAt time.Time) bool {
	ag, ok := u.state.AgentForPane(id)
	return !ok || ag.TurnPrompted && !ag.TurnAt.Equal(turnAt)
}

func (d *ovDeckView) keep(u *UI) {
	if d.pause.id == "" && d.latePrompt.id == "" {
		return
	}
	d.pause = ovPause{}
	d.latePrompt = ovPause{}
	u.wakeAt(u.now)
}

func (d *ovDeckView) endPause(u *UI, v *overviewView) {
	p := d.pause
	d.pause = ovPause{}
	id := p.id
	d.gone = id
	if p.held != "" {
		d.sentHeld = ovSentHeld{id: id, name: p.held, last: u.now}
	}
	v.undo.pushSend(u, id, u.state.Overview.Deck)
	did := "you sent " + quoteShort(p.sent)
	if p.did {
		did = "you " + p.sent
	}
	if d.fromTab && !d.othersWait(v, id) {
		u.sink.Push(core.DeckSent{PaneID: id})
		u.notePlaceDid(id, did)
		u.closeOverview()
		return
	}
	if d.leavesABalloon(u, v, id) {
		v.balloons.sent(u, v, id, p.sent)
		if x := v.balloons.list[len(v.balloons.list)-1]; x.pane == id {
			x.did, x.card = p.did, p.ship
			if !p.turn.IsZero() {
				x.sinceTurn = p.turn
			}
		}
	}
	if !d.expectNext(u, v, id) {
		v.board.flashAt(u, id)
	}
	u.sink.Push(core.DeckSent{PaneID: id})
	u.notePlaceDid(id, did)
}

func (d *ovDeckView) dropPause(u *UI) {
	d.latePrompt = ovPause{}
	if d.pause.id == "" {
		return
	}
	id := d.pause.id
	d.pause = ovPause{}
	u.sink.Push(core.DeckSent{PaneID: id})
}

func (d *ovDeckView) pauseAlpha(u *UI, id core.ID, now time.Time) float32 {
	if id != "" && id == d.gone {
		return 0
	}
	if !d.pausing(id) {
		return 1
	}
	if !u.reduceMotion {
		u.wakeAt(now)
	}
	t := now.Sub(d.pause.at)
	if d.pause.prompt {
		t = min(t, ovPauseDip)
		return ovPauseAlpha(t, max(d.pause.pause, ovPauseDip+1), u.reduceMotion)
	}
	return ovPauseAlpha(t, d.pause.pause, u.reduceMotion)
}

func (d *ovDeckView) pausePresses(u *UI, gtx layout.Context, id core.ID, card image.Rectangle) {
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

func modifierKey(n key.Name) bool {
	switch n {
	case key.NameShift, key.NameCtrl, key.NameAlt, key.NameSuper, key.NameCommand:
		return true
	}
	return false
}

func (d *ovDeckView) sentWords(u *UI, v *overviewView, id core.ID) string {
	sent := strings.TrimSpace(d.text.String())
	if d.choice != "" {
		sent = d.choice
	}
	if sent == "" {
		sent = d.answerWords(u, v, id)
	}
	return sent
}

type ovSentHeld struct {
	id   core.ID
	name key.Name
	last time.Time
}

func (h *ovSentHeld) swallows(id core.ID, e key.Event, now time.Time) bool {
	if h.name == "" || id != h.id || e.Name != h.name {
		return false
	}
	if e.State == key.Release || now.Sub(h.last) > guardRepeat {
		*h = ovSentHeld{}
		return false
	}
	h.last = now
	return true
}
