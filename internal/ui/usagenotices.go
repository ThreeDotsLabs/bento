package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func noticeFoot(n core.Notice) (body, foot string) {
	if n.Kind != core.UsageWarnNotice && n.Kind != core.UsageBudgetNotice {
		return n.Body, ""
	}
	body, foot, _ = strings.Cut(n.Body, "\n")
	return body, foot
}

func (u *UI) noticeFootLine(gtx layout.Context, n core.Notice, indent unit.Dp) layout.Dimensions {
	_, foot := noticeFoot(n)
	if foot == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: indent, Right: 6, Top: 8}.Layout(gtx, u.Area("notice-foot:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, foot)
		l.MaxLines = 0
		return l.Layout(gtx)
	}))
}
