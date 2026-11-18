package storyboard

import (
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
)

type Pad struct {
	Router    *input.Router
	Scale     float32
	AllLabels bool
	tree      []input.SemanticNode
}

func (p *Pad) Frame(ops *op.Ops) {
	p.Router.Frame(ops)
	p.tree = nil
}

func (p *Pad) Forget() { p.tree = nil }

func (p *Pad) Semantics() []input.SemanticNode {
	if p.tree == nil {
		p.tree = p.Router.AppendSemantics(nil)
	}
	return p.tree
}

func (p *Pad) Anchor(t scene.Target) (image.Rectangle, bool) {
	n, ok := p.node(t)
	return n.Desc.Bounds, ok
}

func (p *Pad) node(t scene.Target) (input.SemanticNode, bool) {
	var found input.SemanticNode
	ok := false
	seen := 0
	var walk func([]input.SemanticNode) bool
	walk = func(nodes []input.SemanticNode) bool {
		for _, n := range nodes {
			l := n.Desc.Label
			if (t.Label != "" && l == t.Label) || (t.Label == "" && l != "" && strings.HasPrefix(l, t.Prefix) && strings.HasSuffix(l, t.Suffix)) {
				if seen < t.Nth {
					seen++
					continue
				}
				found, ok = n, true
				return true
			}
			if walk(n.Children) {
				return true
			}
		}
		return false
	}
	walk(p.Semantics())
	return found, ok
}

func (p *Pad) holds(ts []scene.Target, t scene.Target) bool {
	var has func([]input.SemanticNode) bool
	has = func(nodes []input.SemanticNode) bool {
		for _, n := range nodes {
			if l := n.Desc.Label; l != "" && (t.Label != "" && l == t.Label || t.Label == "" && strings.HasPrefix(l, t.Prefix) && strings.HasSuffix(l, t.Suffix)) {
				return true
			}
			if has(n.Children) {
				return true
			}
		}
		return false
	}
	for _, o := range ts {
		if n, ok := p.node(o); ok && has(n.Children) {
			return true
		}
	}
	return false
}

func (p *Pad) inset() int { return int(pressInset * max(p.Scale, 1)) }

func (p *Pad) Blanks(t scene.Target, inset int) (left, right image.Rectangle) {
	n, ok := p.node(t)
	if !ok {
		return image.Rectangle{}, image.Rectangle{}
	}
	a := n.Desc.Bounds
	first, parts := a.Max.X, false
	var walk func([]input.SemanticNode)
	walk = func(nodes []input.SemanticNode) {
		for _, c := range nodes {
			if l := c.Desc.Label; l != "" {
				first = min(first, c.Desc.Bounds.Min.X)
				parts = parts || anchorName(l)
			}
			walk(c.Children)
		}
	}
	walk(n.Children)
	pad := first - a.Min.X
	if parts || first == a.Max.X || pad < 2*inset {
		return image.Rectangle{}, image.Rectangle{}
	}
	return image.Rect(a.Min.X+inset, a.Min.Y+inset, first, a.Max.Y-inset),
		image.Rect(a.Max.X-pad, a.Min.Y+inset, a.Max.X-inset, a.Max.Y-inset)
}

func (p *Pad) Buttons(r image.Rectangle) map[string]image.Rectangle {
	out := map[string]image.Rectangle{}
	var walk func([]input.SemanticNode)
	walk = func(nodes []input.SemanticNode) {
		for _, n := range nodes {
			l := n.Desc.Label
			if (strings.HasPrefix(l, "btn:") || strings.HasPrefix(l, "ship:approve") || strings.HasPrefix(l, "ship:reject") || strings.HasPrefix(l, "ship:send-back")) && n.Desc.Bounds.Overlaps(r) {
				out[l] = n.Desc.Bounds
			}
			walk(n.Children)
		}
	}
	walk(p.Semantics())
	return out
}

func anchorName(l string) bool {
	i := strings.IndexByte(l, ':')
	return i > 0 && !strings.ContainsAny(l[:i], " ")
}

func (p *Pad) PressPoint(t scene.Target, x float32, inset int, fits func(f32.Point) bool) (f32.Point, bool) {
	a, ok := p.Anchor(t)
	if !ok {
		return f32.Point{}, false
	}
	if x != 0 {
		return At(a, x), true
	}
	left, right := p.Blanks(t, inset)
	if right.Empty() {
		return Centre(a), true
	}
	var tries []f32.Point
	for _, b := range []image.Rectangle{left, right} {
		c := Centre(b)
		tries = append(tries, c, f32.Pt(c.X, (float32(b.Min.Y)+c.Y)/2))
	}
	for _, c := range tries {
		if (fits == nil || fits(c)) && !p.overOthers(c, t) {
			return c, true
		}
	}
	for _, c := range tries {
		if fits == nil || fits(c) {
			return c, true
		}
	}
	return tries[0], true
}

func (p *Pad) overOthers(c f32.Point, t scene.Target) bool {
	b := handBox.Mul(max(p.Scale, 1))
	box := image.Rectangle{Min: c.Round(), Max: c.Round().Add(image.Pt(int(b.X), int(b.Y)))}
	return len(p.OtherButtons(box, t)) > 0
}

func (p *Pad) OtherButtons(r image.Rectangle, t scene.Target) []string {
	a, _ := p.Anchor(t)
	var out []string
	for l, b := range p.Buttons(r) {
		if l != t.Label && !b.Overlaps(a) {
			out = append(out, l)
		}
	}
	return out
}

func (p *Pad) Labels() []string {
	var out []string
	seen := map[string]bool{}
	var walk func([]input.SemanticNode)
	walk = func(nodes []input.SemanticNode) {
		for _, n := range nodes {
			if l := n.Desc.Label; l != "" && (strings.Contains(l, ":") || p.AllLabels) && !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
			walk(n.Children)
		}
	}
	walk(p.Semantics())
	return out
}

func (p *Pad) Click(pt f32.Point, b pointer.Buttons, mods key.Modifiers) {
	p.Router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt, Modifiers: mods},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: pt, Modifiers: mods},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pt, Modifiers: mods},
	)
}

func (p *Pad) Move(pt f32.Point) {
	p.Router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt})
}

func (p *Pad) Hits(t scene.Target, pt f32.Point) bool {
	hit, ok := p.Router.SemanticAt(pt)
	if !ok {
		return false
	}
	n, ok := p.node(t)
	if !ok {
		return false
	}
	var has func(input.SemanticNode, input.SemanticID) bool
	has = func(n input.SemanticNode, id input.SemanticID) bool {
		if n.ID == id {
			return true
		}
		for _, c := range n.Children {
			if has(c, id) {
				return true
			}
		}
		return false
	}
	if has(n, hit) {
		return true
	}
	if h, ok := p.byID(hit); ok && (h.Desc.Label == "" || n.Desc.Bounds.In(h.Desc.Bounds)) {
		return true
	}
	var holds func([]input.SemanticNode) (bool, bool)
	holds = func(nodes []input.SemanticNode) (found, under bool) {
		for _, c := range nodes {
			if c.ID == n.ID {
				return true, false
			}
			if f, u := holds(c.Children); f {
				return true, u || c.ID == hit
			}
		}
		return false, false
	}
	_, under := holds(p.Semantics())
	return under
}

func (p *Pad) byID(id input.SemanticID) (input.SemanticNode, bool) {
	var found input.SemanticNode
	ok := false
	var walk func([]input.SemanticNode)
	walk = func(nodes []input.SemanticNode) {
		for _, n := range nodes {
			if n.ID == id {
				found, ok = n, true
				return
			}
			walk(n.Children)
		}
	}
	walk(p.Semantics())
	return found, ok
}

func (p *Pad) ScrollAt(pt f32.Point, dy float32) {
	p.Router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: pt, Scroll: f32.Pt(0, dy)})
}

func (p *Pad) Leave() {
	p.Router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(-1e4, -1e4)})
}

func (p *Pad) Press(c Chord) {
	p.Router.Queue(
		key.Event{Name: c.Name, Modifiers: c.Mods, State: key.Press},
		key.Event{Name: c.Name, Modifiers: c.Mods, State: key.Release},
	)
}

func (p *Pad) Type(s string) {
	sel := p.Router.EditorState().Selection.Range
	pos := min(sel.Start, sel.End) + utf8.RuneCountInString(s)
	p.Router.Queue(key.EditEvent{Range: sel, Text: s}, key.SelectionEvent{Start: pos, End: pos})
}

func At(r image.Rectangle, x float32) f32.Point {
	c := Centre(r)
	if x == 0 {
		return c
	}
	return f32.Pt(float32(r.Min.X)+x*float32(r.Dx()), c.Y)
}

func Centre(r image.Rectangle) f32.Point {
	c := r.Min.Add(r.Size().Div(2))
	return f32.Pt(float32(c.X), float32(c.Y))
}

type Chord struct {
	Name key.Name
	Mods key.Modifiers
}

var modGlyphs = map[rune]key.Modifiers{'⌘': key.ModCommand, '⇧': key.ModShift, '⌥': key.ModAlt, '⌃': key.ModCtrl}

var keyWords = map[string]key.Name{
	"Return": key.NameReturn, "Esc": key.NameEscape, "Tab": key.NameTab, "Space": key.NameSpace,
	"Up": key.NameUpArrow, "Down": key.NameDownArrow, "Left": key.NameLeftArrow, "Right": key.NameRightArrow,
	"Backspace": key.NameDeleteBackward,
}

func ParseChord(s string) (Chord, error) {
	var c Chord
	rest := strings.TrimSpace(s)
	for rest != "" {
		r, n := utf8.DecodeRuneInString(rest)
		m, ok := modGlyphs[r]
		if !ok {
			break
		}
		c.Mods |= m
		rest = strings.TrimSpace(rest[n:])
	}
	if name, ok := keyWords[rest]; ok {
		c.Name = name
		return c, nil
	}
	if utf8.RuneCountInString(rest) == 1 {
		c.Name = key.Name(strings.ToUpper(rest))
		return c, nil
	}
	return Chord{}, fmt.Errorf("%q is no chord the demo knows", s)
}
