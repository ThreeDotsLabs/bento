package kit

import (
	"gioui.org/layout"
	"gioui.org/widget"
)

type RadioGroup struct {
	Value   string
	keys    []string
	clicks  []*widget.Clickable
	changed bool
	members []*widget.Clickable
	arrows  Arrows
}

func (g *RadioGroup) Moved(gtx layout.Context, key string) bool {
	return g.arrows == ArrowMoves && Moved(gtx, g.Click(key), g.Value == key)
}

func (g *RadioGroup) Click(key string) *widget.Clickable {
	for i, k := range g.keys {
		if k == key {
			return g.clicks[i]
		}
	}
	g.keys = append(g.keys, key)
	g.clicks = append(g.clicks, new(widget.Clickable))
	return g.clicks[len(g.clicks)-1]
}

func (g *RadioGroup) Update(gtx layout.Context) bool {
	g.read(gtx)
	changed := g.changed
	g.changed = false
	return changed
}

func (g *RadioGroup) read(gtx layout.Context) {
	for i, c := range g.clicks {
		if c.Clicked(gtx) && g.keys[i] != g.Value {
			g.Value, g.changed = g.keys[i], true
		}
	}
}

func (u *Kit) RadioChoices(gtx layout.Context, g *RadioGroup, arrows Arrows, keys ...string) {
	g.read(gtx)
	g.arrows = arrows
	g.members = g.members[:0]
	on := -1
	for i, k := range keys {
		g.members = append(g.members, g.Click(k))
		if k == g.Value {
			on = i
		}
	}
	u.Choices(gtx, g.members, on, arrows)
}
