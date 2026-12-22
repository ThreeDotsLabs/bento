package kit

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) InstallLine(gtx layout.Context, copyClick *widget.Clickable, id, line string) layout.Dimensions {
	if copyClick.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(line))})
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			FillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(4))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3, Left: 6, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, line)
						l.MaxLines = 1
						return u.Area(id, l.Layout)(gtx)
					}),
					Hspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.QuietLink(gtx, copyClick, id+":copy", "Copy")
					}),
				)
			})
		},
	)
}

func (u *Kit) InstallOutput(gtx layout.Context, id, output string) layout.Dimensions {
	if strings.TrimSpace(output) == "" {
		output = "Starting…"
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			FillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(5))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, output)
				l.MaxLines = 0
				return u.Area(id, l.Layout)(gtx)
			})
		},
	)
}
