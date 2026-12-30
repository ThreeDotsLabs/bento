package asksheet

import (
	"image"
	"math"
	"strconv"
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

func UndoChord(k *kit.Kit) string { return k.KeyHere(keymap.UndoClose) }

type Result struct {
	ID            string
	UndoID        string
	Mark          ResultMark
	What, Line    string
	LineWords     layout.Widget
	Next          []Action
	Undo          bool
	UndoFor       string
	Drains        bool
	Left          float32
	DrainFor      time.Duration
	Dots          []Item
	FeedbackAbout layout.Widget
	Small         bool
	Rows          []string
	Close         layout.Widget
	Took          layout.Widget
	Lit           string
	UndoKey       string
	KeysFaint     bool
	LitOver       bool
}

type ResultMark uint8

const (
	ResultDone ResultMark = iota
	ResultNo
	ResultFailed
	ResultNone
	ResultWarn
	ResultWaiting
)

const resultMarkSize = theme.IconInline

type Action struct {
	ID, Label string
	Primary   bool
	Key       string
}

type ResultLine struct {
	undo     widget.Clickable
	next     []widget.Clickable
	dots     widget.Clickable
	dotsMenu menus.Menu
	picked   string
}

func (s *ResultLine) DotsMenu() *menus.Menu { return &s.dotsMenu }

func (s *ResultLine) Click(undo bool, i int) {
	switch {
	case undo:
		s.undo.Click()
	case i >= 0 && i < len(s.next):
		s.next[i].Click()
	}
}

type ResultPress struct {
	Undo bool
	Next string
	Dots string
}

func (s *ResultLine) Layout(m *menus.Menus, gtx layout.Context, r *Result) (layout.Dimensions, ResultPress) {
	gtx = litOver(gtx, r.LitOver && r.Lit != "")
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
		what := sentences(m, theme.FontUI, theme.TextSize, theme.Text, r.What)
		if r.Took != nil {
			title := what
			what = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, title),
					layout.Rigid(r.Took),
				)
			}
		}
		if r.Line == "" && !r.Drains {
			return m.Area(r.ID+":what", what)(gtx)
		}
		rows := []layout.FlexChild{layout.Rigid(m.Area(r.ID+":what", what))}
		if r.Line != "" {
			line := m.Area(r.ID+":line", sentences(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Line))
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
					dims := m.IconButton(gtx, &s.dots, r.ID+":dots", m.Icons().More, s.dotsMenu.Area.Active(), 26)
					if r.Lit == "dots" {
						litRing(m, gtx, r.ID+":dots", dims.Size, dims.Size)
					}
					return dims
				}, func() []menus.MenuItem { return menuItems(r.Dots, func(id string) { s.picked = id }) })
			}))
		}
		if r.FeedbackAbout != nil {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 2}.Layout(gtx, r.FeedbackAbout)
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
					id := r.ID + ":next:" + a.ID
					label := m.ButtonLabel(size, a.Label)
					if a.Key != "" {
						label = chordLabel(m, Button{Label: a.Label, Kind: kind, Chord: a.Key, ChordFaint: r.KeysFaint})
					}
					dims := m.ButtonWith(gtx, c, id, kind, size, label)
					if r.Lit == a.ID && r.Lit != "" {
						litRing(m, gtx, id, dims.Size, dims.Size)
					}
					return dims
				})
			}))
		}
		if r.Undo {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						id := kit.CmpOr(r.UndoID, r.ID+":undo")
						undo := Button{Label: "Undo", Chord: UndoChord(m.Kit)}
						if r.UndoKey != "" {
							undo.Chord, undo.ChordFaint = r.UndoKey, r.KeysFaint
						}
						dims := m.ButtonWith(gtx, &s.undo, id, kit.ButtonPlain, size, chordLabel(m, undo))
						if r.Lit == "undo" {
							litRing(m, gtx, id, dims.Size, dims.Size)
						}
						return dims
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
		box := func(name string, w layout.Widget) layout.Dimensions {
			return layout.Inset{Right: 10}.Layout(gtx, kit.LabelledBox(r.ID+":"+name, m.OnLine(theme.TextSize, resultMarkSize, w)))
		}
		switch r.Mark {
		case ResultNo:
			return box("mark", func(gtx layout.Context) layout.Dimensions {
				return kit.DrawStepMark(gtx, kit.StepSkipped, resultMarkSize)
			})
		case ResultFailed:
			return box("mark", func(gtx layout.Context) layout.Dimensions { return kit.FailMark(gtx, gtx.Dp(resultMarkSize)) })
		case ResultNone:
			return layout.Dimensions{}
		case ResultWaiting:
			return layout.Inset{Right: 10}.Layout(gtx, kit.LabelledBox(r.ID+":mark-waiting", m.Loader(theme.StatusColor(core.Working), kit.LoaderSize{Box: 14, Text: theme.TextSize})))
		case ResultWarn:
			return box("mark-warn", func(gtx layout.Context) layout.Dimensions { return kit.FailMark(gtx, gtx.Dp(resultMarkSize)) })
		}
		return box("mark", func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, m.Icons().CheckOK, resultMarkSize, theme.StatusColor(core.Done))
		})
	}
	rec := op.Record(gtx.Ops)
	ga := gtx
	ga.Constraints.Min = image.Point{}
	ad := actions(ga)
	acall := rec.Stop()
	if len(r.Rows) > 0 {
		return listed(m, gtx, r, mark, func(gtx layout.Context) layout.Dimensions { acall.Add(gtx.Ops); return ad }), press
	}
	marked := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, layout.Rigid(mark), layout.Flexed(1, words))
	}
	least := gtx.Dp(220)
	if gtx.Constraints.Max.X-ad.Size.X < least {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return marked(gtx)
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
		layout.Flexed(1, marked),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { acall.Add(gtx.Ops); return ad }),
	)
	return dims, press
}

func listed(m *menus.Menus, gtx layout.Context, r *Result, mark, actions layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	var cd layout.Dimensions
	if r.Close != nil {
		cd = r.Close(cgtx)
	}
	ccall := rec.Stop()
	rec = op.Record(gtx.Ops)
	md := mark(cgtx)
	mcall := rec.Stop()

	column := func(gtx layout.Context) layout.Dimensions {
		what := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-cd.Size.X, 0)
			gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
			return m.Area(r.ID+":what", sentences(m, theme.FontUI, theme.TextSize, theme.Text, r.What))(gtx)
		}
		children := []layout.FlexChild{layout.Rigid(what), kit.Vspace(1)}
		for i, row := range r.Rows {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := m.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, row)
				l.MaxLines, l.Truncator = 1, "…"
				return m.Area(r.ID+":row:"+strconv.Itoa(i), l.Layout)(gtx)
			}))
		}
		if r.Line != "" {
			line := m.Area(r.ID+":line", sentences(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Line))
			if r.LineWords != nil {
				line = r.LineWords
			}
			children = append(children, kit.Vspace(6), layout.Rigid(line))
		}
		if r.Drains {
			children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drainLine(m, gtx, r.ID, r.Left, r.DrainFor)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	dims := layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { mcall.Add(gtx.Ops); return md }),
				layout.Flexed(1, column),
			)
		}),
		kit.Vspace(8),
		layout.Rigid(actions),
	)
	y := 0
	if md.Size.Y > 0 {
		y = (md.Size.Y - cd.Size.Y) / 2
	}
	st := op.Offset(image.Pt(dims.Size.X-cd.Size.X, y)).Push(gtx.Ops)
	ccall.Add(gtx.Ops)
	st.Pop()
	return dims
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

var ResultInset = layout.Inset{Top: 10, Bottom: 10, Left: 16, Right: 12}

func ResultPad(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return ResultInset.Layout(gtx, content)
}

func ResultFrame(k *kit.Kit, gtx layout.Context, content layout.Widget) layout.Dimensions {
	return k.Surface(gtx, gtx.Dp(theme.RadiusWindow), func(gtx layout.Context) layout.Dimensions {
		return ResultPad(gtx, content)
	})
}
