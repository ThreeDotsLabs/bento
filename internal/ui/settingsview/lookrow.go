package settingsview

import (
	"image"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const LookLabelColumn unit.Dp = 232

var LookLine unit.Dp = kit.ControlSmall.Height()

func inMiddle(gtx layout.Context, h int, w layout.Widget) layout.Dimensions {
	return InMiddle(gtx, h, w)
}

func InMiddle(gtx layout.Context, h int, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min.Y = 0
	d := w(g)
	call := m.Stop()
	top := max((h-d.Size.Y)/2, 0)
	st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	size := image.Pt(d.Size.X, max(d.Size.Y, h))
	return layout.Dimensions{Size: size, Baseline: d.Baseline + size.Y - top - d.Size.Y}
}

func (u *SettingsView) textLine(gtx layout.Context, f font.Font, size unit.Sp) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	h := u.Label(f, size, theme.Text, "Ag").Layout(g).Size.Y
	m.Stop()
	return h
}

func (u *SettingsView) firstLineInMiddle(gtx layout.Context, f font.Font, size unit.Sp, label layout.Widget) layout.Dimensions {
	line := gtx.Dp(LookLine)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min.Y = 0
	d := label(g)
	call := m.Stop()
	first := d.Size.Y
	if first > line {
		first = u.textLine(gtx, f, size)
	}
	top := max((line-first)/2, 0)
	st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(d.Size.X, top+d.Size.Y), Baseline: d.Baseline}
}

const (
	lookRowPadY unit.Dp = 9
	lookRowPadX unit.Dp = 16
	lookRowGap  unit.Dp = 16
)

func LookValueX(gtx layout.Context, w int) int {
	pad := gtx.Dp(lookRowPadX)
	return pad + min(gtx.Dp(LookLabelColumn), (w-2*pad)*2/5) + gtx.Dp(lookRowGap)
}

type LookRow struct {
	ID       string
	Label    string
	Mono     bool
	Sub      string
	SubWraps bool
	Named    string
	Control  layout.Widget
	Word     layout.Widget
	Says     string
	SaysInk  *kit.Colour
	Line     string
	LineW    layout.Widget
	Caution  bool
	Grey     string
	Problem  string
	More     layout.Widget
	Indent   bool
	Before   layout.Widget
	Tip      string
	Fact     bool
}

func (u *SettingsView) LookRowView(gtx layout.Context, r LookRow) layout.Dimensions {
	if r.Fact {
		return u.factView(gtx, r)
	}
	ink := theme.Text
	if r.Grey != "" {
		ink = theme.TextFaint
	}
	font, size := theme.FontUI, theme.TextSize
	if r.Mono {
		font, size = theme.FontMono, theme.TextSizeMono
	}
	label := func(gtx layout.Context) layout.Dimensions {
		name := func(gtx layout.Context) layout.Dimensions {
			l := u.Label(font, size, ink, r.Label)
			l.MaxLines = 4
			return kit.LabelledBox("setting-label:"+r.ID, l.Layout)(gtx)
		}
		mark := r.Before
		if r.Caution {
			mark = func(gtx layout.Context) layout.Dimensions {
				return u.Caution(gtx, "setting:"+r.ID, kit.CautionSizeSmall)
			}
		}
		if mark != nil {
			plain := name
			name = func(gtx layout.Context) layout.Dimensions {
				first := u.textLine(gtx, font, size)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return inMiddle(gtx, first, mark)
					}),
					kit.Hspace(5),
					layout.Rigid(plain),
				)
			}
		}
		whole := name
		if r.Sub != "" {
			whole = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(name),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Sub)
						l.MaxLines = 1
						if r.SubWraps {
							l.MaxLines = 0
						}
						return kit.LabelledBox("setting-sub:"+r.ID, l.Layout)(gtx)
					}),
				)
			}
		}
		if r.Tip == "" {
			return whole(gtx)
		}
		return u.Tipped(gtx, "setting-tip:"+r.ID, r.Tip, whole)
	}
	line := r.LineW
	if line == nil {
		switch {
		case r.Problem != "":
			line = u.Area("settings-problem:"+r.ID, u.NoteColour(r.Problem, theme.Danger))
		case r.Grey != "":
			line = u.Area("setting-grey:"+r.ID, u.NoteColour(r.Grey, theme.TextDim))
		case r.Line != "":
			line = u.Area("setting-line:"+r.ID, u.NoteColour(r.Line, theme.TextDim))
		}
	}
	if r.Grey != "" && r.Problem == "" && r.Control == nil && r.Says == "" {
		r.Control, line = line, nil
	}
	return u.Area("setting-row:"+r.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Top: lookRowPadY, Bottom: lookRowPadY, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			inner := gtx.Constraints.Max.X
			col := min(gtx.Dp(LookLabelColumn), inner*2/5)
			in := unit.Dp(0)
			if r.Indent {
				in = 14
			}
			across := u.wordWiderThan(gtx, font, size, r, col-gtx.Dp(in)-gtx.Dp(6))
			valueW := max(inner-col-gtx.Dp(lookRowGap), 0)
			var word layout.Dimensions
			var wordCall op.CallOp
			if r.Word != nil {
				m := op.Record(gtx.Ops)
				g := gtx
				g.Constraints.Min = image.Point{}
				g.Constraints.Max.X = valueW
				word = layout.Inset{Left: 8}.Layout(g, r.Word)
				wordCall = m.Stop()
			}
			labelIn := func(width int) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
					return layout.Inset{Left: in, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.firstLineInMiddle(gtx, font, size, label)
					})
				})
			}
			below := func(wordUnder bool) []layout.FlexChild {
				var out []layout.FlexChild
				if wordUnder && r.Word != nil {
					out = append(out, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: -8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							wordCall.Add(gtx.Ops)
							return word
						})
					}))
				}
				if line != nil {
					out = append(out, kit.Vspace(4), layout.Rigid(line))
				}
				if r.More != nil {
					out = append(out, kit.Vspace(8), layout.Rigid(r.More))
				}
				return out
			}
			if r.Says != "" {
				if across {
					col = 0
				}
				return u.saysValue(gtx, r, ink, col, inner, labelIn, below(true))
			}
			ctrl, ctrlCall, fit := u.fitControl(gtx, r.Control, inner, valueW, word.Size.X)
			var says layout.Widget
			if text := lineText(r); fit == fitBeside && r.Word == nil && line != nil && text != "" && ctrl.Size.X > 0 && ctrl.Size.X <= gtx.Dp(switchLike) {
				room := valueW - ctrl.Size.X - gtx.Dp(switchGap)
				if u.oneLine(gtx, theme.FontUI, theme.TextSizeNote, text) <= room {
					says, line = line, nil
				}
			}
			controlLineW := func(wordBeside bool) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return inMiddle(gtx, gtx.Dp(LookLine), func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								ctrlCall.Add(gtx.Ops)
								return ctrl
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !wordBeside || r.Word == nil {
									return layout.Dimensions{}
								}
								wordCall.Add(gtx.Ops)
								return word
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if says == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: switchGap}.Layout(gtx, says)
							}),
						)
					})
				}
			}
			controlLine := func(wordBeside bool) layout.FlexChild {
				return layout.Rigid(controlLineW(wordBeside))
			}
			if fit == fitUnder {
				beside := ctrl.Size.X+word.Size.X <= inner
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{
					labelIn(inner),
					kit.Vspace(6),
					layout.Rigid(u.Area("setting-under:"+r.ID, controlLineW(beside))),
				}, below(!beside)...)...)
			}
			value := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{
					controlLine(fit == fitBeside),
				}, below(fit == fitWordUnder)...)...)
			}
			if across {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					labelIn(inner),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(float32(col)/gtx.Metric.PxPerDp) + lookRowGap}.Layout(gtx, value)
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				labelIn(col),
				kit.Hspace(lookRowGap),
				layout.Flexed(1, value),
			)
		})
	})(gtx)
}

const (
	switchLike unit.Dp = 36
	switchGap  unit.Dp = 12
)

func lineText(r LookRow) string {
	if r.LineW != nil {
		return ""
	}
	return kit.CmpOr(r.Problem, kit.CmpOr(r.Grey, r.Line))
}

func (u *SettingsView) oneLine(gtx layout.Context, f font.Font, size unit.Sp, text string) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	l := u.Label(f, size, theme.Text, text)
	l.MaxLines = 1
	w := l.Layout(g).Size.X
	m.Stop()
	return w
}

func (u *SettingsView) wordWiderThan(gtx layout.Context, f font.Font, size unit.Sp, r LookRow, room int) bool {
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	em, mark := gtx.Sp(size), 0
	if r.Caution || r.Before != nil {
		mark = gtx.Dp(kit.CautionSizeSmall)*9/8 + gtx.Dp(5)
	}
	for i, w := range strings.Fields(r.Label) {
		if utf8.RuneCountInString(w)*em+mark <= room {
			continue
		}
		m := op.Record(gtx.Ops)
		l := u.Label(f, size, theme.Text, w)
		l.MaxLines = 1
		width := l.Layout(g).Size.X
		m.Stop()
		if i == 0 {
			width += mark
		}
		if width > room {
			return true
		}
	}
	return false
}

func (u *SettingsView) saysValue(gtx layout.Context, r LookRow, ink kit.Colour, col, inner int, labelIn func(width int) layout.FlexChild, below []layout.FlexChild) layout.Dimensions {
	words := u.Area("setting-says:"+r.ID, func(gtx layout.Context) layout.Dimensions {
		if r.SaysInk != nil {
			ink = *r.SaysInk
		}
		l := u.Label(theme.FontUI, theme.TextSize, ink, r.Says)
		l.MaxLines = 0
		return l.Layout(gtx)
	})
	under := col < gtx.Dp(LookLabelColumn)
	value := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if under {
			return words(gtx)
		}
		return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSize, words)
	})}
	if r.Control != nil {
		value = append(value, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return r.Control(gtx)
		}))
	}
	value = append(value, below...)
	column := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, value...)
	}
	if under {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, labelIn(inner), kit.Vspace(4), layout.Rigid(column))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		labelIn(col),
		kit.Hspace(lookRowGap),
		layout.Flexed(1, column),
	)
}

func buttonsThenEnd(gtx layout.Context, gap unit.Dp, buttons []layout.Widget, end layout.Widget) layout.Dimensions {
	g := gtx
	g.Constraints.Min = image.Point{}
	all := append(slices.Clip(buttons), end)
	calls := make([]op.CallOp, len(all))
	dims := make([]layout.Dimensions, len(all))
	need := gtx.Dp(gap) * (len(all) - 1)
	for i, w := range all {
		m := op.Record(gtx.Ops)
		dims[i] = w(g)
		calls[i] = m.Stop()
		need += dims[i].Size.X
	}
	maxW, gx := gtx.Constraints.Max.X, gtx.Dp(gap)
	x, y, lineH, width := 0, 0, 0, 0
	for i := range all {
		d := dims[i]
		switch {
		case i == len(all)-1 && need <= maxW:
			x = maxW - d.Size.X
		case x > 0 && x+d.Size.X > maxW:
			x, y, lineH = 0, y+lineH+gx, 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		calls[i].Add(gtx.Ops)
		st.Pop()
		lineH, width = max(lineH, d.Size.Y), max(width, x+d.Size.X)
		x += d.Size.X + gx
	}
	return layout.Dimensions{Size: image.Pt(max(width, gtx.Constraints.Min.X), y+lineH)}
}

type rowFit uint8

const (
	fitBeside rowFit = iota
	fitWordUnder
	fitUnder
)

func (u *SettingsView) fitControl(gtx layout.Context, control layout.Widget, inner, valueW, wordW int) (layout.Dimensions, op.CallOp, rowFit) {
	lay := func(width int) (layout.Dimensions, op.CallOp) {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min = image.Point{}
		g.Constraints.Max.X = max(width, 0)
		if control == nil {
			return layout.Dimensions{Size: image.Pt(0, g.Dp(LookLine))}, m.Stop()
		}
		d := control(g)
		return d, m.Stop()
	}
	room, beside := inner-wordW, valueW-wordW
	d, call := lay(room)
	switch {
	case d.Size.X == room:
		if d2, call2 := lay(beside); d2.Size.X <= beside {
			return d2, call2, fitBeside
		}
		return d, call, fitUnder
	case d.Size.X <= beside:
		return d, call, fitBeside
	case d.Size.X <= valueW:
		return d, call, fitWordUnder
	}
	if d2, call2 := lay(beside); d2.Size.X <= beside && d2.Size.Y > d.Size.Y {
		return d2, call2, fitBeside
	}
	return d, call, fitUnder
}

type wellPart uint8

const (
	notInWell wellPart = iota
	wellAlone
	wellFirst
	wellMiddle
	wellLast
)

func wellOf(wells []int, i int) wellPart {
	w := wells[i]
	if w == 0 {
		return notInWell
	}
	first := i == 0 || wells[i-1] != w
	last := i == len(wells)-1 || wells[i+1] != w
	switch {
	case first && last:
		return wellAlone
	case first:
		return wellFirst
	case last:
		return wellLast
	}
	return wellMiddle
}

func InWell(gtx layout.Context, part wellPart, w layout.Widget) layout.Dimensions {
	return inWell(gtx, part, true, w)
}

func inWell(gtx layout.Context, part wellPart, haired bool, w layout.Widget) layout.Dimensions {
	if part == notInWell {
		return w(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	size := image.Pt(max(dims.Size.X, gtx.Constraints.Min.X), dims.Size.Y)
	r := gtx.Dp(theme.RadiusGroup)
	rr := clip.RRect{Rect: image.Rectangle{Max: size}}
	if part == wellAlone || part == wellFirst {
		rr.NW, rr.NE = r, r
	}
	if part == wellAlone || part == wellLast {
		rr.SW, rr.SE = r, r
	}
	wellFill, hair, hairEnd := kit.GroupFill(), kit.GroupHair(), size.X-gtx.Dp(lookRowPadX)
	paint.FillShape(gtx.Ops, wellFill, rr.Op(gtx.Ops))
	if haired && (part == wellMiddle || part == wellLast) {
		x := gtx.Dp(lookRowPadX)
		kit.FillRectAt(gtx, image.Rect(x, 0, hairEnd, max(gtx.Dp(1), 1)), hair)
	}
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size, Baseline: dims.Baseline}
}

func (u *SettingsView) lookHeading(label, title string, right layout.Widget) layout.Widget {
	return u.heading(label, title, right, theme.TextSize, theme.Text)
}

func (u *SettingsView) stressedHeading(label, title string, right layout.Widget) layout.Widget {
	return u.heading(label, title, right, theme.TextSizeTitle, theme.Text)
}

func (u *SettingsView) ledHeading(label, title, lead string, right layout.Widget) layout.Widget {
	head := u.headingUnder(label, title, right, theme.TextSize, theme.Text, 2)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 8}.Layout(gtx, u.Area(label+":lead", u.NoteColour(lead, theme.TextDim)))
			}),
		)
	}
}

func (u *SettingsView) heading(label, title string, right layout.Widget, size unit.Sp, ink kit.Colour) layout.Widget {
	return u.headingUnder(label, title, right, size, ink, 8)
}

func (u *SettingsView) headingUnder(label, title string, right layout.Widget, size unit.Sp, ink kit.Colour, under unit.Dp) layout.Widget {
	return u.Area(label, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Bottom: under}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, size, ink, title)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if right == nil {
						return layout.Dimensions{}
					}
					return right(gtx)
				}),
			)
		})
	})
}
