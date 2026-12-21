package codeview

import (
	"fmt"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	popupBody = theme.TextSize
	popupGap  = 8
)

func (u *CodeView) mdPopupStyle(gtx layout.Context) *MdStyle {
	set := u.State().Settings
	size := u.EditorFontSize()
	key := MdStyleKey{Mode: theme.Current(), Face: theme.FontUI, Mono: set.TerminalFont, Weight: u.EditorWeight(), Body: size,
		Look: fmt.Sprintf("popup:%d:%d", gtx.Sp(size), set.TerminalThickness)}
	if r := u.MdRef(); r.popup != nil && r.popupKey == key {
		return r.popup
	}
	dark := key.Mode == theme.Dark
	mono := uiview.Blended(gtx, theme.MonoFont(set.TerminalFont, u.EditorWeight(), false), size, dark, set.TerminalThickness)
	strong := uiview.Blended(gtx, theme.MonoFont(set.TerminalFont, u.EditorWeight(), true), size, dark, set.TerminalThickness)
	st := PopupStyle(key, mono, strong)
	u.MdRef().popup, u.MdRef().popupKey = st, key
	return st
}

func PopupStyle(k MdStyleKey, mono, strong font.Font) *MdStyle {
	st := TalkStyle(k)
	text, bold := mdWeights(k.Mode)
	gap := float32(popupGap) / float32(popupBody)
	st.Body = popupBody
	st.Text, st.Strong = text, bold
	st.Mono, st.MonoStrong = mono, strong
	st.Line = 1.45
	head := MdHeadStyle{Size: 1, Line: 1.45, Weight: font.SemiBold, Above: gap, Below: gap / 2}
	st.Head = [6]MdHeadStyle{head, head, head, head, head, head}
	st.Gap, st.RuleGap = gap, gap
	st.ItemGap = 0.15
	st.MarkerWidth, st.BulletPad = 1.4, 0.45
	st.Code = float32(k.Body) / float32(popupBody)
	st.TableCode = st.Code
	st.CodeColour = theme.Text
	st.CodeComment = theme.TextDim
	st.CodeBox = ProseBox{}
	st.LinkLine = true
	st.Pre.Size, st.Pre.Fill, st.Pre.PadX, st.Pre.PadY = st.Code, theme.Hover, 0.6, 0.5
	st.Pre.Line = 1.45
	st.Table.Size = 1
	return st
}
