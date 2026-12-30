package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type NoticeKind uint8

const (
	NoticeBad NoticeKind = iota
	NoticeWaits
	NoticeDone
)

type Notice struct {
	ID              string
	TitleID, TextID string
	Kind            NoticeKind
	Title           string
	Caution         bool
	Text, Raw       string
	Path            string
	Actions         layout.Widget
	More            layout.Widget
}

const noticeNarrow = 520

const noticeTight = 240

func NoticeBadFill(gtx layout.Context) color.NRGBA {
	step := float32(0.10)
	if !LookDark() {
		step = 0.07
	}
	base := theme.Popup
	if IsOnPane(gtx) {
		base = theme.Bg
	}
	return theme.Mix(base, theme.Danger, step)
}

func NoticeBadInk() color.NRGBA {
	if LookDark() {
		return theme.Mix(theme.Danger, theme.Text, 0.36)
	}
	return theme.Danger
}

func (u *Kit) NoticeView(gtx layout.Context, n Notice) layout.Dimensions {
	icon, ink := "clock-counter-clockwise", color.NRGBA(theme.Batch)
	title := theme.Text
	fill := GroupFillOn(gtx)
	switch n.Kind {
	case NoticeBad:
		icon, ink, title, fill = "x", theme.Danger, NoticeBadInk(), NoticeBadFill(gtx)
	case NoticeDone:
		icon, ink = "check", theme.TextDim
	}
	words := func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, title, n.Title)
			l.MaxLines = 0
			return u.Area(CmpOr(n.TitleID, n.ID+":title"), l.Layout)(gtx)
		})}
		if n.Text != "" {
			rows = append(rows, Vspace(1), layout.Rigid(u.Area(CmpOr(n.TextID, n.ID+":text"), u.NoteColour(n.Text, theme.Text))))
		}
		if n.Path != "" {
			rows = append(rows, Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, n.Path)
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				return u.Area(n.ID+":path", l.Layout)(gtx)
			}))
		}
		if n.Raw != "" {
			rows = append(rows, Vspace(6), layout.Rigid(u.SaidTerm(n.ID+":raw", n.Raw, 0)))
		}
		if n.More != nil {
			rows = append(rows, Vspace(6), layout.Rigid(n.More))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	narrow, tight := gtx.Constraints.Max.X < gtx.Dp(noticeNarrow), gtx.Constraints.Max.X < gtx.Dp(noticeTight)
	actions := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return n.Actions(gtx)
	})
	return u.Area(n.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				FillRoundRect(gtx, gtx.Constraints.Min, fill, min(gtx.Dp(theme.RadiusGroup), gtx.Constraints.Min.Y/2))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 11, Bottom: 11, Left: 16, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					row := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							top := unit.Dp(2)
							if n.Caution {
								top = 0
							}
							return layout.Inset{Top: top, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								if n.Caution {
									return u.Caution(gtx, n.ID, CautionSize)
								}
								px := gtx.Dp(14)
								gtx.Constraints = layout.Exact(image.Pt(px, px))
								if NamedIcon == nil || NamedIcon(icon) == nil {
									return layout.Dimensions{Size: image.Pt(px, px)}
								}
								return DrawIcon(gtx, NamedIcon(icon), ink)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if n.Actions == nil || !narrow || tight {
								return words(gtx)
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(words), Vspace(10), actions)
						}),
					}
					align := layout.Start
					if n.Actions != nil && !narrow {
						row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							return layout.Inset{Left: 16}.Layout(gtx, n.Actions)
						}))
						if n.Text == "" && n.Raw == "" && n.Path == "" && n.More == nil {
							align = layout.Middle
						}
					}
					line := func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: align}.Layout(gtx, row...)
					}
					if n.Actions == nil || !tight {
						return line(gtx)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(line), Vspace(10), actions)
				})
			},
		)
	})(gtx)
}
