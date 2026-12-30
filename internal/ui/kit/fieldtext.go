package kit

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type FieldText uint8

const (
	FieldWords FieldText = iota
	FieldCode
	FieldCodeAsked
	FieldNumber
)

func (t FieldText) Face() font.Font {
	switch t {
	case FieldCode, FieldCodeAsked:
		return theme.FontMono
	case FieldNumber:
		return theme.Digits(theme.FontUI)
	}
	return theme.FontUI
}

func (u *Kit) FieldEditor(es material.EditorStyle, t FieldText) layout.Widget {
	es.Font = t.Face()
	if t != FieldCodeAsked || es.Hint == "" || es.Editor.Len() > 0 {
		return es.Layout
	}
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, es.TextSize, es.HintColor, es.Hint)
		l.Alignment, l.LineHeight, l.LineHeightScale = es.Editor.Alignment, es.LineHeight, es.LineHeightScale
		if !es.Editor.SingleLine {
			l.MaxLines = 0
		}
		hgtx := gtx
		hgtx.Constraints.Min.Y = 0
		m := op.Record(gtx.Ops)
		hint := l.Layout(hgtx)
		call := m.Stop()
		m = op.Record(gtx.Ops)
		line := l
		line.Font, line.MaxLines = es.Font, 1
		typed := line.Layout(hgtx)
		m.Stop()
		up := typed.Size.Y - typed.Baseline
		gtx.Constraints.Min.Y = max(gtx.Constraints.Min.Y, typed.Size.Y, hint.Size.Y)
		es.Hint = ""
		dims := es.Layout(gtx)
		defer op.Offset(image.Pt(0, up-(hint.Size.Y-hint.Baseline))).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: dims.Size, Baseline: dims.Size.Y - up}
	}
}
