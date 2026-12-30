package settingsview

import (
	"image"
	"math"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var LevelWords = [3]string{"Off", "Ask", "Allow"}

const LevelNameColumn unit.Dp = 200

var levelTrackLook = func() uiview.SegLook {
	look := uiview.SegLookOf(kit.ButtonSmall)
	look.Track = LookLine
	return look
}()

const levelSegsMax = 8

const levelPadMin unit.Dp = 5

func (u *SettingsView) LevelTrack(gtx layout.Context, segs []widget.Clickable, tips []kit.Tooltip, ids, words []string, on int, arrows kit.Arrows, state string, tip func(int) string) layout.Dimensions {
	return u.levelTrackIn(gtx, segs, tips, ids, words, on, arrows, state, tip, nil, nil)
}

func (u *SettingsView) levelTrackIn(gtx layout.Context, segs []widget.Clickable, tips []kit.Tooltip, ids, words []string, on int, arrows kit.Arrows, state string, tip func(int) string, whys []string, wide []bool) layout.Dimensions {
	greyed := func(i int) bool { return i < len(whys) && whys[i] != "" }
	look := levelTrackLook
	segH := u.SegHeight(gtx, look)
	gtx.Constraints.Min = image.Point{}
	n := min(len(segs), levelSegsMax)
	var members [levelSegsMax]*widget.Clickable
	for i := range n {
		members[i] = &segs[i]
	}
	u.Choices(gtx, members[:n], on, arrows)
	inset := gtx.Dp(look.Inset)
	var calls [levelSegsMax]op.CallOp
	var at [levelSegsMax]int
	x := inset
	lay := func() {
		x = inset
		for i := range n {
			m := op.Record(gtx.Ops)
			g := gtx
			g.Constraints.Max.X = math.MaxInt32 / 2
			var d layout.Dimensions
			look := look
			look.Caution = i < len(wide) && wide[i]
			switch {
			case greyed(i):
				d = u.levelSegmentGreyed(g, look, segH, &segs[i], ids[i], words[i], whys[i], i == on, true)
			case tip != nil && i < len(tips):
				d = u.levelSegmentTipped(g, look, segH, &segs[i], &tips[i], ids[i], words[i], i == on, tip, i)
			default:
				d = u.levelSegment(g, look, segH, &segs[i], ids[i], words[i], i == on)
			}
			calls[i], at[i] = m.Stop(), x
			x += d.Size.X
		}
	}
	lay()
	if over := x + inset - gtx.Constraints.Max.X; over > 0 && n > 0 && look.PadX > levelPadMin {
		pad := (2*n*gtx.Dp(look.PadX) - over) / (2 * n)
		look.PadX = max(levelPadMin, unit.Dp(float32(pad)/gtx.Metric.PxPerDp))
		lay()
	}
	size := image.Pt(x+inset, segH+2*inset)
	if state != "" {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		semantic.LabelOp(state).Add(gtx.Ops)
	}
	kit.WellFace(gtx, size)
	for i := range n {
		st := op.Offset(image.Pt(at[i], inset)).Push(gtx.Ops)
		calls[i].Add(gtx.Ops)
		st.Pop()
		if arrows == kit.ArrowMoves && !greyed(i) && kit.Moved(gtx, &segs[i], i == on) {
			hint := keymap.Spell("Space to set ") + words[i]
			if tip != nil {
				hint += " · " + tip(i)
			}
			u.MoveHint(gtx, size, image.Pt(at[i], inset), "move-hint:"+ids[i], hint)
		}
	}
	return layout.Dimensions{Size: size, Baseline: inset}
}

func (u *SettingsView) levelSegmentTipped(gtx layout.Context, look uiview.SegLook, height int, c *widget.Clickable, t *kit.Tooltip, id, word string, lit bool, tip func(int) string, i int) layout.Dimensions {
	dims := u.RingedInside(gtx, c, gtx.Dp(look.SegR), func(gtx layout.Context) layout.Dimensions {
		return u.HoverArea(gtx, t, func(gtx layout.Context) layout.Dimensions {
			return u.levelSegmentFace(gtx, look, height, c, id, word, lit)
		})
	})
	if t.Showing(gtx.Now) {
		words := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip(i))
		words.MaxLines = 0
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipAbove, 320, words.Layout)
	}
	return dims
}

func (u *SettingsView) levelSegment(gtx layout.Context, look uiview.SegLook, height int, c *widget.Clickable, id, word string, lit bool) layout.Dimensions {
	return u.RingedInside(gtx, c, gtx.Dp(look.SegR), func(gtx layout.Context) layout.Dimensions {
		return u.levelSegmentFace(gtx, look, height, c, id, word, lit)
	})
}

func (u *SettingsView) levelSegmentGreyed(gtx layout.Context, look uiview.SegLook, height int, c *widget.Clickable, id, word, why string, lit, faint bool) layout.Dimensions {
	return u.RingedInside(gtx, c, gtx.Dp(look.SegR), func(gtx layout.Context) layout.Dimensions {
		return u.TipWith(gtx, id, why, "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
			return u.GreyedMember(gtx, c, func(gtx layout.Context) layout.Dimensions {
				return kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions {
					return u.levelSegmentInk(gtx, look, height, c, id, word, lit, faint)
				})
			})
		})
	})
}

func (u *SettingsView) levelSegmentFace(gtx layout.Context, look uiview.SegLook, height int, c *widget.Clickable, id, word string, lit bool) layout.Dimensions {
	return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return u.levelSegmentInside(gtx, look, height, c, id, word, lit)
	}))
}

func (u *SettingsView) levelSegmentInside(gtx layout.Context, look uiview.SegLook, height int, c *widget.Clickable, id, word string, lit bool) layout.Dimensions {
	return u.levelSegmentInk(gtx, look, height, c, id, word, lit, false)
}

func (u *SettingsView) levelSegmentInk(gtx layout.Context, look uiview.SegLook, height int, c *widget.Clickable, id, word string, lit, faint bool) layout.Dimensions {
	semantic.SelectedOp(lit).Add(gtx.Ops)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return u.SegFace(gtx, look, lit, u.Held(c, id), c.Hovered())
		},
		func(gtx layout.Context) layout.Dimensions {
			ink, font := theme.TextDim, theme.FontUIMedium
			switch {
			case lit:
				ink, font = theme.Text, theme.FontUIBold
			case faint:
				ink = theme.TextFaint
			}
			return layout.Inset{Left: look.PadX, Right: look.PadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Pt(0, height)
				said := u.Label(font, look.Text, ink, word).Layout
				if !look.Caution {
					return layout.Center.Layout(gtx, said)
				}
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.CautionBefore(gtx, id, said)
				})
			})
		},
	)
}

type LevelRow struct {
	Id, Name string
	Mono     bool
	Track    layout.Widget
	Fixed    string
	Wider    string
}

func (u *SettingsView) LevelRowView(gtx layout.Context, r LevelRow) layout.Dimensions {
	font := theme.FontUIMedium
	if r.Mono {
		font = theme.FontMono
	}
	name := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(font, theme.TextSizeNote, theme.Text, r.Name)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
	return u.Area(r.Id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							col := min(gtx.Dp(LevelNameColumn), gtx.Constraints.Max.X/2)
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
							if r.Wider == "" {
								return name(gtx)
							}
							return u.CautionBefore(gtx, r.Id, name)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if r.Track == nil {
								l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Fixed)
								l.MaxLines = 2
								return kit.LabelledBox(r.Id+":fixed", l.Layout)(gtx)
							}
							return r.Track(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.Wider == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 2}.Layout(gtx, kit.LabelledBox(r.Id+":wider", u.NoteColour(r.Wider, theme.TextDim)))
				}),
			)
		})
	})(gtx)
}

func (u *SettingsView) LevelLegend(id string, parts [][2]string, tail string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return u.levelLegend(gtx, id, parts, tail) }
}

func (u *SettingsView) levelLegend(gtx layout.Context, id string, parts [][2]string, tail string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	maxW := gtx.Constraints.Max.X
	text := func(s string, word bool, room, x int) image.Point {
		font, ink := theme.FontUI, theme.TextDim
		if word {
			font, ink = theme.FontUIMedium, theme.Text
		}
		g := gtx
		g.Constraints.Max.X = math.MaxInt32 / 2
		l := u.Label(font, theme.TextSizeNote, ink, s)
		l.MaxLines = 1
		if room > 0 {
			g.Constraints.Max.X = room
			l.MaxLines = 0
		}
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := l.Layout(g)
		st.Pop()
		return d.Size
	}
	m := op.Record(gtx.Ops)
	x, y, lineH, width := 0, 0, 0, 0
	place := func(call op.CallOp, size image.Point) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		x += size.X
		lineH, width = max(lineH, size.Y), max(width, x)
	}
	for i, p := range parts {
		pm := op.Record(gtx.Ops)
		w := text(p[0], true, 0, 0)
		mean := text(": "+p[1], false, 0, w.X)
		if w.X+mean.X > maxW {
			pm.Stop()
			pm = op.Record(gtx.Ops)
			w = text(p[0], true, 0, 0)
			mean = text(": "+p[1], false, max(maxW-w.X, 1), w.X)
		}
		body, bodySize := pm.Stop(), image.Pt(w.X+mean.X, max(w.Y, mean.Y))
		if i > 0 {
			sm := op.Record(gtx.Ops)
			dot := text(" · ", false, 0, 0)
			sep := sm.Stop()
			if x+dot.X+bodySize.X > maxW {
				x, y, lineH = 0, y+lineH, 0
			} else {
				place(sep, dot)
			}
		}
		place(body, bodySize)
	}
	if tail != "" {
		tm := op.Record(gtx.Ops)
		dot := text(". ", false, 0, 0)
		tc := tm.Stop()
		place(tc, dot)
		wm := op.Record(gtx.Ops)
		whole := text(tail, false, 0, 0)
		wm.Stop()
		if whole.X > maxW-x {
			x, y, lineH = 0, y+lineH, 0
		}
		rm := op.Record(gtx.Ops)
		rest := text(tail, false, max(maxW-x, 1), 0)
		place(rm.Stop(), rest)
	}
	call := m.Stop()
	size := image.Pt(min(width, maxW), y+lineH)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(id).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func noGitWhy(space string) string { return space + " isn't a git repository: nothing is shared" }
