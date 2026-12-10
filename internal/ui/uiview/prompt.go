package uiview

import (
	"slices"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

const SwapGuard = 400 * time.Millisecond

const PromptMaxWidth unit.Dp = 720

type PromptHome uint8

const (
	PromptPane PromptHome = iota
	PromptColumn
	PromptOverview
)

func PromptHomeOf(caller core.ID) PromptHome {
	if caller == core.CallerConcierge {
		return PromptColumn
	}
	return PromptPane
}

func (h PromptHome) AnswerHome() string {
	if h == PromptOverview {
		return "Overview card"
	}
	return "prompt"
}

type PromptAsk struct {
	Ref  core.AskRef
	At   time.Time
	Card core.ApprovalCard
	Ask  core.MCPAsk
	Read core.GitHubRead
}

type PromptState struct {
	Asks       []PromptAsk
	Front      core.AskRef
	Shown      core.AskRef
	ShownFrame uint64
	Landed     time.Time
	Seen       uint64
	OnScreen   bool
	Tag        bool
	Sel        int
	Filters    []event.Filter
	OnMuch     bool
	TakeKeys   bool
	Answered   bool
	Split      map[core.ID]bool
}

type PromptWidgets struct {
	Sheet            asksheet.Sheet
	Tick             widget.Bool
	TickSet          bool
	ArgClicks        map[string]*widget.Clickable
	Much             [3]widget.Clickable
	Picked           core.ReadMuch
	MuchHover        [3]gesture.Hover
	MuchPointed      int
	Set              bool
	Frame            uint64
	Showing, Editing bool
	Sent             core.Command
	SentAt           time.Time
	SentAs           string
	Refused          string
	Retry            widget.Clickable
	MacPort          widget.Editor
	MacPortSet       bool
}

func (w *PromptWidgets) ArgClick(name string) *widget.Clickable {
	if w.ArgClicks == nil {
		w.ArgClicks = map[string]*widget.Clickable{}
	}
	c, ok := w.ArgClicks[name]
	if !ok {
		c = &widget.Clickable{}
		w.ArgClicks[name] = c
	}
	return c
}

type PromptKey struct {
	Caller core.ID
	Home   PromptHome
}

func HeldAsk(c *core.ApprovalCard) bool { return c.MCP && c.Open() && len(c.Items) == 1 }

func PromptID(ref core.AskRef) string { return "prompt:" + string(ref.Kind) + ":" + string(ref.ID) }

func PromptLeaks(a PromptAsk) bool { return a.Ref.Kind == core.AskRead && a.Read.Leaks() }

func (w *PromptWidgets) MuchOf(a PromptAsk) core.ReadMuch {
	if a.Ref.Kind != core.AskRead {
		return core.MuchArea
	}
	if w.Set {
		return w.Picked
	}
	if a.Read.Number > 0 {
		return core.MuchObject
	}
	return core.MuchArea
}

type PromptDraw struct {
	Home      PromptHome
	Caller    core.ID
	A         PromptAsk
	St        *PromptState
	W         *PromptWidgets
	Id        string
	Rungs     []core.Rung
	No        core.Refusal
	Much      core.ReadMuch
	Now       time.Time
	Deaf      bool
	PressDeaf bool
	ByPress   bool
	Keys      bool
	Leaks     bool
	Typed     bool
	Blocked   string
	Group     []PromptAsk
	GroupMuch []core.ReadMuch
}

func (p *PromptDraw) Silent() bool {
	if p.ByPress {
		return p.PressDeaf
	}
	return p.Deaf
}

func (p *PromptDraw) Rung(scope core.GrantScope) (core.Rung, bool) {
	for _, r := range p.Rungs {
		if r.Scope == scope {
			return r, true
		}
	}
	return core.Rung{}, false
}

func (p *PromptDraw) Muchs() []core.ReadMuch {
	if p.A.Read.Number > 0 {
		return []core.ReadMuch{core.MuchObject, core.MuchArea, core.MuchRepo}
	}
	return []core.ReadMuch{core.MuchArea, core.MuchRepo}
}

func (p *PromptDraw) MuchStep(d int) core.ReadMuch {
	ms := p.Muchs()
	i := max(slices.Index(ms, p.Much), 0)
	return ms[min(max(i+d, 0), len(ms)-1)]
}

func (p *PromptDraw) PickMuch(m core.ReadMuch) {
	p.W.Picked, p.W.Set = m, true
}
