package uiview

import (
	"slices"
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/prsend"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type PrSendFrom struct {
	Number int
	Title  string
	Failed []string
	Unread string
	News   string
	Weak   []string
	One    bool
	Text   string
	By     core.ID
}

func PrSendFromNeed(n core.PRNeed) PrSendFrom {
	return PrSendFrom{Number: n.Number, Title: n.Title, Failed: n.Failed, Weak: n.Weak, Unread: n.ChecksUnread, News: n.News}
}

type PrSend struct {
	Ed                          widget.Editor
	Open, Focus                 bool
	From                        PrSendFrom
	Bar                         core.ID
	To                          ReviewTarget
	ToSet                       bool
	DeafUntil                   time.Time
	SendArrow                   widget.Clickable
	SendMenu                    menus.Menu
	Facts                       prsend.Facts
	Key                         PrSendKey
	Filled                      string
	Made                        bool
	Send, Cancel, Merge, Change widget.Clickable
	links                       map[string]*widget.Clickable
	Items                       []prsend.Item
	Running                     string
	ticked                      map[string]*widget.Bool
	Head                        string
	Refill                      bool
	Sends                       int
	Last                        PrSent
}

type PrSent struct {
	Text     string
	Agent    core.ID
	At       time.Time
	Answered bool
	Was      *core.PRHandled
	Draft    string
	From     PrSendFrom
	Facts    prsend.Facts
	Key      PrSendKey
	Items    []prsend.Item
	Running  string
	Filled   string
}

type PrSendKey struct {
	Number            int
	News              string
	Failed            []string
	Read              time.Time
	Reading, SignedIn bool
	Err               string
}

func (k PrSendKey) Same(o PrSendKey) bool {
	return k.Number == o.Number && k.News == o.News && k.Read.Equal(o.Read) && slices.Equal(k.Failed, o.Failed) &&
		k.Reading == o.Reading && k.SignedIn == o.SignedIn && k.Err == o.Err
}

func (ps *PrSend) Link(id string) *widget.Clickable {
	if ps.links == nil {
		ps.links = map[string]*widget.Clickable{}
	}
	c, ok := ps.links[id]
	if !ok {
		c = &widget.Clickable{}
		ps.links[id] = c
	}
	return c
}

func (ps *PrSend) Point(from PrSendFrom) {
	same := ps.From.Number == from.Number && ps.From.One == from.One && ps.From.Text == from.Text
	changed := ps.From.News != from.News || !slices.Equal(ps.From.Failed, from.Failed)
	switch {
	case !same || changed && from.One:
		from.Failed = slices.Clone(from.Failed)
		ps.From, ps.Made, ps.Items, ps.Running, ps.Head, ps.Refill = from, false, nil, "", "", false
	case changed:
		from.Failed = slices.Clone(from.Failed)
		ps.From = from
	}
	ps.From.By = from.By
}

func (ps *PrSend) Put(text string) bool {
	if ps.Ed.Text() != ps.Filled {
		return false
	}
	ps.Ed.SetText(text)
	ps.Ed.SetCaret(ps.Ed.Len(), ps.Ed.Len())
	return true
}

func (ps *PrSend) Edit(text string) {
	if text != ps.Ed.Text() {
		start, end := ps.Ed.Selection()
		atEnd := ps.Ed.Text() == ps.Filled
		ps.Ed.SetText(text)
		n := ps.Ed.Len()
		if atEnd {
			start, end = n, n
		}
		ps.Ed.SetCaret(min(start, n), min(end, n))
	}
	ps.Filled = prsend.Compose(ps.Items, ps.Running)
}

func (ps *PrSend) Ticks() bool { return !ps.From.One && ps.From.Text == "" }

func (ps *PrSend) SetTick(i int, on bool) {
	if i < 0 || i >= len(ps.Items) || ps.Items[i].On == on {
		return
	}
	text := ps.Ed.Text()
	if on {
		text = prsend.Tick(text, ps.Items, i, ps.Running)
	} else {
		text = prsend.Untick(text, ps.Items, i)
	}
	ps.Edit(text)
}

func (ps *PrSend) TickOf(key string) *widget.Bool {
	if ps.ticked == nil {
		ps.ticked = map[string]*widget.Bool{}
	}
	b, ok := ps.ticked[key]
	if !ok {
		b = &widget.Bool{}
		ps.ticked[key] = b
	}
	return b
}

func (ps *PrSend) NothingTicked() bool {
	if !ps.Ticks() || len(ps.Items) == 0 {
		return false
	}
	return !slices.ContainsFunc(ps.Items, func(it prsend.Item) bool { return it.On })
}
