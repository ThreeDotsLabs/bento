package kit

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) NoteColour(text string, c Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, c, text)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return l.Layout(gtx)
	}
}

func (u *Kit) Link(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.LinkSized(gtx, c, id, text, theme.TextSizeSmall)
}
