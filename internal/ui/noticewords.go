package ui

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const copiedFor = 2 * time.Second

func (u *UI) copiedWords(at, now time.Time) string {
	if !at.IsZero() && now.Sub(at) < copiedFor {
		u.WakeAt(at.Add(copiedFor))
		return "Copied"
	}
	return "Copy"
}

func (u *UI) noticeWords(n core.Notice, label, shown, all string, face font.Font, size unit.Sp) layout.Widget {
	return u.noticeWordsBy(n, label, "", shown, all, face, size, windowview.NoticeBodyLines)
}

const noticeSaidLines = 6

func (u *UI) noticeSaid(n core.Notice, label, by, line string) layout.Widget {
	return u.noticeWordsBy(n, label, by, line, line, theme.FontMono, theme.TextSizeMono, noticeSaidLines)
}

func (u *UI) noticeWordsBy(n core.Notice, label, by, shown, all string, face font.Font, size unit.Sp, lines int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := u.noticeButtons(n.ID)
		id := string(n.ID)
		if b.ShowAll.Clicked(gtx) {
			b.WordsOpen = !b.WordsOpen
			if b.WordsOpen {
				u.CountUse(func(c *reportpb.Usage) { c.Notifications.CutWordsShown++ })
			}
		}
		if b.CopyWords.Clicked(gtx) && b.WordsOpen {
			u.pendingCopy, b.CopiedAt = all, gtx.Now
			u.WakeAt(gtx.Now)
		}
		toggle := func(gtx layout.Context, text string) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.Link(gtx, &b.ShowAll, "notice-show-all:"+id, text)
			})
		}
		if !b.WordsOpen {
			l := u.Label(face, size, theme.TextDim, shown)
			l.MaxLines = lines
			if by != "" {
				l = u.SaidLine(shown, lines)
			}
			var cut bool
			words := kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
				dims, c := labelCut(gtx, l)
				cut = c
				return dims
			})
			if by != "" {
				words = u.SaidBy(by, words)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(words),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !cut {
						return layout.Dimensions{}
					}
					return toggle(gtx, "Show All")
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if by == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 4}.Layout(gtx, u.SaidLabel(by).Layout)
			}),
			layout.Rigid(kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
				return u.noticeWordsBox(gtx, n, b, shown, face, size)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return toggle(gtx, "Show Less") }),
		)
	}
}

func (u *UI) noticeWordsBox(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons, text string, face font.Font, size unit.Sp) layout.Dimensions {
	id := string(n.ID)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, u.noticeBoxMax)
	copyWords := "Copy"
	if !b.CopiedAt.IsZero() && gtx.Now.Sub(b.CopiedAt) < copiedFor {
		copyWords = "Copied"
		u.WakeAt(b.CopiedAt.Add(copiedFor))
	}
	m := op.Record(gtx.Ops)
	inner := layout.Inset{Top: 4, Bottom: 6, Left: 8, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &b.CopyWords, "notice-copy:"+id, copyWords)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				b.WordsList.Axis = layout.Vertical
				return u.MaterialList(gtx, &b.WordsList, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						u.TextField(&b.WordsSel, u.focusArea)
						if b.WordsSel.Text() != text {
							b.WordsSel.SetText(text)
						}
						return b.WordsSel.Layout(gtx, u.Th.Shaper, face, size, codeview.ColourMaterial(gtx, theme.TextDim), codeview.ColourMaterial(gtx, theme.TextSelection))
					})
				})
			}),
		)
	})
	call := m.Stop()
	b.WordsBoxH = inner.Size.Y
	box := image.Rectangle{Max: inner.Size}
	defer clip.UniformRRect(box, gtx.Dp(theme.Radius)).Push(gtx.Ops).Pop()
	kit.FillRect(gtx, inner.Size, theme.Surface)
	call.Add(gtx.Ops)
	return kit.LabelledBox("notice-words:"+id, func(layout.Context) layout.Dimensions { return inner })(gtx)
}
