package storyboard

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/input"
)

const (
	BeforePress   = 450 * time.Millisecond
	AfterPress    = 800 * time.Millisecond
	AfterKey      = 1000 * time.Millisecond
	AfterStep     = 300 * time.Millisecond
	openedFor     = 3 * time.Second
	filmPressLead = 400 * time.Millisecond
	restSlop      = 1.5
)

type beat int

const (
	beatNone beat = iota
	beatStep
	beatClick
	beatKey
)

func (p *Player) beatOver() bool {
	switch p.after {
	case beatClick:
		p.watchOpened()
		return p.t >= max(p.pressAt, p.movedAt)+AfterPress || p.t >= p.pressAt+openedFor+AfterPress
	case beatKey:
		if p.answered != "" && p.s.state.InFront() == p.answered {
			if p.t >= p.doneAt+8*time.Second {
				p.err = fmt.Errorf("%s stayed in front 8 s after the key that answered it", p.answered)
			}
			return false
		}
		return p.t >= p.doneAt+AfterKey
	case beatStep:
		return p.t >= p.doneAt+AfterStep
	}
	return true
}

func (p *Player) clicked() {
	p.after, p.pressAt, p.movedAt, p.doneAt = beatClick, p.t, p.t, p.t
	p.sig = p.viewSig()
}

func (p *Player) keyed() { p.after, p.doneAt = beatKey, p.t }

func (p *Player) stepped() { p.after, p.doneAt = beatStep, p.t }

func (p *Player) watchOpened() {
	if p.sigAt == p.t {
		return
	}
	p.sigAt = p.t
	if s := p.viewSig(); s != p.sig {
		p.sig, p.movedAt = s, p.t
	}
}

func (p *Player) viewSig() uint64 {
	return semanticSig(p.s.pad.Semantics())
}

var livesOn = []string{"term-word:", "term-cursor:", "change-unread:"}

func semanticSig(nodes []input.SemanticNode) uint64 {
	h := fnv.New64a()
	var walk func([]input.SemanticNode)
	var b [8]byte
	walk = func(nodes []input.SemanticNode) {
		for _, n := range nodes {
			if l := n.Desc.Label; anchorName(l) && !slices.ContainsFunc(livesOn, func(p string) bool { return strings.HasPrefix(l, p) }) {
				_, _ = h.Write([]byte(l))
				at := n.Desc.Bounds.Min
				for i, v := range []int{at.X, at.Y} {
					b[i*4], b[i*4+1], b[i*4+2], b[i*4+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
				}
				_, _ = h.Write(b[:])
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	return h.Sum64()
}

func (p *Player) noteRest() {
	at := p.handPoint()
	if d := at.Sub(p.restPt); !p.handOn || d.X*d.X+d.Y*d.Y > restSlop*restSlop {
		p.restPt, p.restFrom = at, p.t
	}
}

func (p *Player) rested() bool { return p.handOn && p.t-p.restFrom >= BeforePress }

func (p *Player) notePressed(what string) {
	p.pressNote = what
}

func (p *Player) noteKeyed(chord string) {
	p.keyNote = chord
	if p.onKey != nil {
		p.onKey(chord)
	}
}

func (p *Player) noteStep(what string) {
	p.stepNote = what
	if p.onStep != nil {
		p.onStep(what)
	}
}

func (p *Player) Pressed() (click, key string) { return p.pressNote, p.keyNote }

func (p *Player) Began() string { return p.stepNote }

func greyTarget(h GreyHand) string {
	switch {
	case h.Icon:
		return "grey-icon"
	case h.Tab > 0:
		return "grey-tab:" + strconv.Itoa(h.Tab)
	}
	return "grey:" + h.On
}
