package asksheet

import (
	"image"
	"math"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const UndoFor = "for 10 s"

const DrainFrame = time.Second / 60

func UndoChord() string { return keymap.Spell("⌘Z") }

type Result struct {
	ID         string
	UndoID     string
	Mark       ResultMark
	What, Line string
	LineWords  layout.Widget
	Next       []Action
	Undo       bool
	UndoFor    string
	Drains     bool
	Left       float32
	DrainFor   time.Duration
	Dots       []Item
	Small      bool
}

type ResultMark uint8

const (
	ResultDone ResultMark = iota
	ResultNo
	ResultFailed
	ResultNone
)

type Action struct {
	ID, Label string
	Primary   bool
}

type ResultLine struct {
	undo     widget.Clickable
	next     []widget.Clickable
	dots     widget.Clickable
	dotsMenu menus.Menu
	picked   string
}

type ResultPress struct {
	Undo bool
	Next string
	Dots string
}

func (s *ResultLine) Layout(m *menus.Menus, gtx layout.Context, r *Result) (layout.Dimensions, ResultPress) {
	var press ResultPress
	press.Dots, s.picked = s.picked, ""
	if s.undo.Clicked(gtx) && r.Undo {
		press.Undo = true
	}
	for len(s.next) < len(r.Next) {
		s.next = append(s.next, widget.Clickable{})
	}
	for i := range r.Next {
		if s.next[i].Clicked(gtx) {
			press.Next = r.Next[i].ID
		}
	}
	gtx.Constraints.Min.Y = 0
	words := func(gtx layout.Context) layout.Dimensions {
		what := para(m, theme.FontUI, theme.TextSize, theme.Text, r.What)
		if r.Line == "" && !r.Drains {
			return m.Area(r.ID+":what", what)(gtx)
		}
		rows := []layout.FlexChild{layout.Rigid(m.Area(r.ID+":what", what))}
		if r.Line != "" {
			line := m.Area(r.ID+":line", para(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Line))
			if r.LineWords != nil {
				line = r.LineWords
			}
			rows = append(rows, kit.Vspace(1), layout.Rigid(line))
		}
		if r.Drains {
			rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drainLine(m, gtx, r.ID, r.Left, r.DrainFor)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	size := kit.ButtonRegular
	if r.Small {
		size = kit.ButtonSmall
	}
	actions := func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(r.Next)+4)
		if len(r.Dots) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.dotsMenu.LayoutLazy(m, gtx, func(gtx layout.Context) layout.Dimensions {
					s.dotsMenu.Area.Activation = pointer.ButtonPrimary
					return m.IconButton(gtx, &s.dots, r.ID+":dots", m.Icons().More, s.dotsMenu.Area.Active(), 26)
				}, func() []menus.MenuItem { return menuItems(r.Dots, func(id string) { s.picked = id }) })
			}))
		}
		for i := range r.Next {
			a := r.Next[i]
			c := &s.next[i]
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kind := kit.ButtonPlain
				if a.Primary {
					kind = kit.ButtonPrimary
				}
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return m.ButtonWith(gtx, c, r.ID+":next:"+a.ID, kind, size, m.ButtonLabel(size, a.Label))
				})
			}))
		}
		if r.Undo {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return m.ButtonWith(gtx, &s.undo, kit.CmpOr(r.UndoID, r.ID+":undo"), kit.ButtonPlain, size, chordLabel(m, Button{Label: "Undo", Chord: UndoChord()}))
					})
				}),
			)
			if !r.Drains {
				children = append(children,
					kit.Hspace(6),
					layout.Rigid(m.Area(r.ID+":undo-for", m.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, kit.CmpOr(r.UndoFor, UndoFor)).Layout)),
				)
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	mark := func(gtx layout.Context) layout.Dimensions {
		text, ink := "✓", theme.StatusColor(core.Done)
		switch r.Mark {
		case ResultNo:
			text, ink = "–", theme.TextDim
		case ResultFailed:
			text, ink = "✕", theme.Text
		case ResultNone:
			return layout.Dimensions{}
		}
		return layout.Inset{Right: 10}.Layout(gtx, kit.LabelledBox(r.ID+":mark", m.Label(theme.FontUIBold, theme.TextSize, ink, text).Layout))
	}
	rec := op.Record(gtx.Ops)
	ga := gtx
	ga.Constraints.Min = image.Point{}
	ad := actions(ga)
	acall := rec.Stop()
	least := gtx.Dp(220)
	if gtx.Constraints.Max.X-ad.Size.X < least {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, layout.Rigid(mark), layout.Flexed(1, words))
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { acall.Add(gtx.Ops); return ad }),
		), press
	}
	if r.Small {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(mark),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.WordsThen(gtx, 4, words, func(gtx layout.Context) layout.Dimensions { acall.Add(gtx.Ops); return ad })
			}),
		), press
	}
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(mark),
		layout.Flexed(1, words),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { acall.Add(gtx.Ops); return ad }),
	)
	return dims, press
}

func drainLine(m *menus.Menus, gtx layout.Context, id string, left float32, over time.Duration) layout.Dimensions {
	left = min(max(left, 0), 1)
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(2))
	if left > 0 && left < 1 {
		next := 250 * time.Millisecond
		if over > 0 && size.X > 0 {
			next = max(over/time.Duration(size.X), DrainFrame)
		}
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(next)})
	}
	return m.Area(id+":drain", func(gtx layout.Context) layout.Dimensions {
		fill := int(math.Round(float64(size.X) * float64(left)))
		if fill > 0 {
			m.Area(id+":drain-left", func(gtx layout.Context) layout.Dimensions {
				r := image.Pt(fill, size.Y)
				defer clip.Rect{Max: r}.Push(gtx.Ops).Pop()
				paint.ColorOp{Color: theme.TextFaint}.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				return layout.Dimensions{Size: r}
			})(gtx)
		}
		return layout.Dimensions{Size: size}
	})(gtx)
}

func ResultPad(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return layout.Inset{Top: 10, Bottom: 10, Left: 16, Right: 12}.Layout(gtx, content)
}

func ResultFrame(k *kit.Kit, gtx layout.Context, content layout.Widget) layout.Dimensions {
	return k.Surface(gtx, gtx.Dp(Radius), func(gtx layout.Context) layout.Dimensions {
		return ResultPad(gtx, content)
	})
}
