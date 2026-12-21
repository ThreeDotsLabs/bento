package shipview

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var readFolderOpts = uiview.PathOpts{Kind: filepick.Folder, Title: "The folder the Concierge may read", Button: "Choose Folder"}

func folderReadOf(card core.ApprovalCard) (core.ApprovalItem, bool) {
	if len(card.Items) != 1 || card.Items[0].Kind != core.KindFolderRead || !card.Open() {
		return core.ApprovalItem{}, false
	}
	return card.Items[0], true
}

func (u *ShipView) folderReadCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, h *uiview.CardHome) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	now := gtx.Now
	id := "card:" + string(card.Caller)
	r := u.RowOf(card, it, false)
	ed, _ := u.FieldOf(card, it, r, core.FolderReadParamShown, false)
	u.TextField(ed, uiview.AreaConcierge)
	typed := strings.TrimRight(strings.TrimSpace(ed.Text()), "/")
	shown := uiview.TildeUI(u.Home(), uiview.ExpandHomeUI(u.Home(), typed))
	if w.Approve.Clicked(gtx) && it.Problem == "" && !u.Guarded(h, now) {
		u.countReadFrom(w, it, ed.Text())
		u.Sink().Push(core.ApproveCard{CardID: card.ID, At: now})
	}
	if w.Reject.Clicked(gtx) {
		u.Sink().Push(core.RejectCard{CardID: card.ID, At: now})
	}
	why := it.Problem
	if why == core.FolderReadLooking {
		why = w.ReadWhy
	} else {
		w.ReadWhy = why
	}
	opts := readFolderOpts
	opts.Take = func(_, picked string) string {
		w.ReadChosen = picked
		return picked
	}
	fieldID := id + ":folder-read:folder"
	lines := []struct{ name, label, text string }{
		{"who", "Who", core.FolderReadWho(u.State().ConciergeKind().Display())},
		{"what", "What", core.FolderReadWhat},
		{"until", "Until", core.FolderReadUntil(shown, filepath.Base(shown))},
		{"not", "Not", core.FolderReadNot},
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(uiview.ConciergeCardWide))
	return u.Area(id+":folder-read", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Batch, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			head := []layout.FlexChild{
				layout.Rigid(u.Area(id+":head", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, core.FolderReadTitle).Layout)),
				kit.Vspace(2),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, core.FolderReadSub).Layout),
				kit.Vspace(8),
				layout.Rigid(u.PathFieldLabelled(fieldID, "", ed, "~/src/my-project", opts)),
			}
			if why != "" {
				ink := theme.Danger
				if why == core.FolderReadEmpty {
					ink = theme.TextDim
				}
				head = append(head, kit.Vspace(4), layout.Rigid(u.Area(fieldID+":why", u.Label(theme.FontUI, theme.TextSizeNote, ink, why).Layout)))
			}
			kids := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head...)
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
			allow := core.FolderReadAllow(shown)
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
							if it.Problem != "" {
								return u.DisabledButton(gtx, id+":approve", allow, why)
							}
							return u.Button(gtx, &w.Approve, id+":approve", allow, true)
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

func (u *ShipView) countReadFrom(w *CardWidgets, it core.ApprovalItem, text string) {
	_, edited := it.Proposed[core.FolderReadParamShown]
	switch {
	case !edited:
		u.CountUse(func(c *reportpb.Usage) { c.Concierge.FolderReadFrom.Guessed++ })
	case w.ReadChosen != "" && text == w.ReadChosen:
		u.CountUse(func(c *reportpb.Usage) { c.Concierge.FolderReadFrom.Chosen++ })
	default:
		u.CountUse(func(c *reportpb.Usage) { c.Concierge.FolderReadFrom.Typed++ })
	}
}
