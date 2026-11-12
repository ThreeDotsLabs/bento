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

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
)

type Pad struct {
	Router    *input.Router
	AllLabels bool
}

func (p *Pad) Anchor(t scene.Target) (image.Rectangle, bool) {
	var found image.Rectangle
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
				found, ok = n.Desc.Bounds, true
				return true
			}
			if walk(n.Children) {
				return true
			}
		}
		return false
	}
	walk(p.Router.AppendSemantics(nil))
	return found, ok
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
	walk(p.Router.AppendSemantics(nil))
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
