package codeview

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const mdPathLink = "bento-path:"

func (s *ProseState) hovered(spans []ProseSpan) []ProseSpan {
	if s.hover == "" {
		return spans
	}
	var out []ProseSpan
	for i, sp := range spans {
		if sp.Link != s.hover {
			continue
		}
		if out == nil {
			out = slices.Clone(spans)
		}
		out[i].Color, out[i].Under = theme.Accent, ProseUnderline(theme.Accent)
	}
	if out == nil {
		s.hover = ""
		return spans
	}
	return out
}

func (u *CodeView) docPathTip(gtx layout.Context, s *ProseState) {
	if s.hover == "" || s.hoverSince.IsZero() {
		return
	}
	if due := s.hoverSince.Add(kit.TooltipDelay); gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return
	}
	text := u.DocPathPreview(strings.TrimPrefix(s.hover, mdPathLink))
	defer op.Offset(s.hoverRect.Min).Push(gtx.Ops).Pop()
	u.TooltipBox(gtx, "tooltip:md-path", s.hoverRect.Size(), kit.TipBelow, 420, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout)
}
