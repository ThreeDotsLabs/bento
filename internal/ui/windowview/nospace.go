package windowview

import (
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const NoSpaceWords = "Add your project as a space first."

func (u *WindowView) NoSpaceHint(gtx layout.Context, id string, from func(*reportpb.Usage)) layout.Dimensions {
	if u.NoSpace == nil {
		u.NoSpace = map[string]*widget.Clickable{}
	}
	c := u.NoSpace[id]
	if c == nil {
		c = &widget.Clickable{}
		u.NoSpace[id] = c
	}
	if c.Clicked(gtx) {
		u.CountUse(from)
		u.OpenNewSpaceSheet()
	}
	return u.Area("nospace:"+id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, NoSpaceWords)
				l.Alignment, l.MaxLines = text.Middle, 3
				return l.Layout(gtx)
			}),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, c, "btn:nospace:"+id, kit.ButtonPlain, kit.ButtonRegular,
					u.ChordContent("New Space…", u.Hint(keymap.NewSpace), kit.ButtonPlain, kit.ButtonRegular))
			}),
		)
	})(gtx)
}
