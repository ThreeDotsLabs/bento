package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var termCopy, termCopied = MustIcon(icons.ContentContentCopy), MustIcon(icons.NavigationCheck)

const termCopyRoom unit.Dp = 26

const TermAround unit.Dp = 9 + 9 + 18

type Term struct {
	ID      string
	Cmd     string
	OneLine bool
	By      string
	Copy    *widget.Clickable
	CopyID  string
	Copied  bool
	Lines   layout.Widget
}

func (u *Kit) TermLabel(words string) material.LabelStyle {
	l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, words)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l
}

func (u *Kit) TermPrompt(gtx layout.Context, id, cmd string) layout.Dimensions {
	return u.termPrompt(gtx, id, cmd, false)
}

func (u *Kit) termPrompt(gtx layout.Context, id, cmd string, oneLine bool) layout.Dimensions {
	typed := u.TermLabel(cmd)
	if oneLine {
		typed.MaxLines = 1
	}
	sign := u.TermLabel("$")
	sign.Color = theme.TextFaint
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(sign.Layout),
		Hspace(theme.Pad),
		layout.Flexed(1, LabelledBox(id, typed.Layout)),
	)
}

func TermCursor(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Dp(7), gtx.Dp(15))
	FillRect(gtx, size, theme.Accent)
	return layout.Dimensions{Size: size}
}

func (u *Kit) TermBlock(gtx layout.Context, t Term) layout.Dimensions {
	return u.Area(t.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		room := unit.Dp(9)
		if t.OneLine {
			room = 5
		}
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: room, Bottom: room, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if t.Copy != nil {
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(termCopyRoom), 0)
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
			}
			var rows []layout.FlexChild
			if t.Cmd != "" {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.termPrompt(gtx, t.ID+":cmd", t.Cmd, t.OneLine) }))
			}
			if t.By != "" {
				rows = append(rows, layout.Rigid(u.SaidLabel(t.By).Layout), Vspace(3))
			}
			if t.Lines != nil {
				rows = append(rows, layout.Rigid(t.Lines))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
		call := m.Stop()
		size := image.Pt(gtx.Constraints.Max.X, dims.Size.Y)
		r := min(gtx.Dp(theme.AreaCorner), size.Y/2)
		FillRoundRect(gtx, size, theme.Bg, r)
		u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, 1, SurfaceEdge())
		inside := clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops)
		call.Add(gtx.Ops)
		inside.Pop()
		if t.Copy != nil {
			side := gtx.Dp(24)
			top := gtx.Dp(6)
			if t.OneLine {
				top = (size.Y - side) / 2
			}
			at := op.Offset(image.Pt(size.X-side-gtx.Dp(6), top)).Push(gtx.Ops)
			ic, tip := termCopy, "Copy"
			if t.Copied {
				ic, tip = termCopied, "Copied"
			}
			g := gtx
			g.Constraints = layout.Exact(image.Pt(side, side))
			u.Tipped(g, t.CopyID+":tip", tip, LabelledBox(tip, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, t.Copy, t.CopyID, ic, t.Copied, 24)
			}))
			at.Pop()
		}
		return layout.Dimensions{Size: size}
	})(gtx)
}
