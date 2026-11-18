package kit

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) QuietLink(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.LinkWith(gtx, c, id, text, theme.TextSizeSmall, theme.TextDim, theme.Text, theme.Text)
}
