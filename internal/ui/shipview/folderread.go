package shipview

import (
	"image"
	"path/filepath"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func folderReadOf(card core.ApprovalCard) (core.ApprovalItem, bool) {
	if len(card.Items) != 1 || card.Items[0].Kind != core.KindFolderRead || !card.Open() {
		return core.ApprovalItem{}, false
	}
	return card.Items[0], true
}

func (u *ShipView) folderReadCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, h *uiview.CardHome) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	now := gtx.Now
	if w.Approve.Clicked(gtx) && !u.Guarded(h, now) {
		u.Sink().Push(core.ApproveCard{CardID: card.ID, At: now})
	}
	if w.Reject.Clicked(gtx) {
		u.Sink().Push(core.RejectCard{CardID: card.ID, At: now})
	}
	shown := it.Param(core.FolderReadParamShown)
	id := "card:" + string(card.Caller)
	lines := []struct{ name, label, text string }{
		{"who", "Who", core.FolderReadWho(u.State().Settings.Concierge.AgentKind().Display())},
		{"what", "What", core.FolderReadWhat},
		{"where", "Where", core.FolderReadWhere(shown)},
		{"until", "Until", core.FolderReadUntil(shown, filepath.Base(it.Param(core.FolderReadParamPath)))},
		{"not", "Not", core.FolderReadNot},
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(uiview.ConciergeCardWide))
	return u.Area(id+":folder-read", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Batch, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			kids := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Area(id+":head", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, core.FolderReadHead(shown)).Layout)),
							kit.Vspace(2),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, core.FolderReadSub).Layout),
						)
					})
				}),
				layout.Rigid(kit.Hline(theme.Border)),
			}
			row := id + ":row:" + string(it.ID)
			for _, l := range lines {
				l := l
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: 3, Bottom: 3}.Layout(gtx, u.Area(row+":"+l.name, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(72)
								return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, l.label).Layout(gtx)
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								lb := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, l.text)
								lb.MaxLines = 3
								return lb.Layout(gtx)
							}),
						)
					}))
				}))
			}
			kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, image.Pt(gtx.Constraints.Max.X, gtx.Dp(44)), theme.Surface)
				return layout.Inset{Left: 12, Right: 8, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &w.Reject, id+":reject", core.FolderReadNo, false)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &w.Approve, id+":approve", core.FolderReadAllow(shown), true)
						}),
					)
				})
			}))
			return u.Area(row+":sec:grant", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
			})(gtx)
		})
	})(gtx)
}
