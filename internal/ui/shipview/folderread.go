package shipview

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var readFolderOpts = uiview.PathOpts{Kind: filepick.Folder, Title: "The folder the Concierge may read", Button: "Choose Folder"}

func (u *ShipView) folderReadCard(gtx layout.Context, card core.ApprovalCard, h *uiview.CardHome) layout.Dimensions {
	if len(card.Items) > 1 {
		return u.folderReadsCard(gtx, card, h)
	}
	it := card.Items[0]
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
	asks := []layout.FlexChild{
		layout.Rigid(u.PathFieldLabelled(fieldID, "", ed, "~/src/my-project", opts)),
	}
	if why != "" {
		ink := theme.Danger
		if why == core.FolderReadEmpty {
			ink = theme.TextDim
		}
		asks = append(asks, kit.Vspace(4), layout.Rigid(u.Area(fieldID+":why", u.wrapped(theme.FontUI, theme.TextSizeNote, ink, why))))
	}
	waits := ""
	if it.Problem != "" {
		waits = why
	}
	return u.folderReadFrame(gtx, card, h, folderReadParts{
		title: core.FolderReadTitle, line: it.Detail, row: id + ":row:" + string(it.ID), asks: asks,
		until: core.FolderReadUntil(shown, filepath.Base(shown)), not: core.FolderReadNot,
		allow: core.FolderReadAllow(shown), greyed: it.Problem != "", waits: waits,
	})
}

func (u *ShipView) folderReadsCard(gtx layout.Context, card core.ApprovalCard, h *uiview.CardHome) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	now := gtx.Now
	id := "card:" + string(card.Caller)
	waits := card.FolderReadWaits()
	if w.Approve.Clicked(gtx) && waits == "" && !u.Guarded(h, now) {
		u.CountUse(func(c *reportpb.Usage) { c.Concierge.FolderReadFrom.Guessed++ })
		u.Sink().Push(core.ApproveCard{CardID: card.ID, At: now})
	}
	var asks []layout.FlexChild
	for i, it := range card.Items {
		if i > 0 {
			asks = append(asks, kit.Vspace(8))
		}
		asks = append(asks, layout.Rigid(u.folderReadRow(gtx, card, it, id+":row:"+string(it.ID))))
	}
	return u.folderReadFrame(gtx, card, h, folderReadParts{
		title: core.FolderReadsTitle(len(card.Items)), line: card.Items[0].Param(core.FolderReadParamLine), row: id + ":row:" + string(card.Items[0].ID), asks: asks,
		until: core.FolderReadUntilEach, not: core.FolderReadNotThese,
		allow: card.ActionLabel(), greyed: waits != "", waits: waits,
	})
}

func (u *ShipView) folderReadRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, id string) layout.Widget {
	r := u.RowOf(card, it, false)
	if r.Tick.Clicked(gtx) && it.Problem == "" {
		u.Sink().Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID, Off: !it.Off})
	}
	folder, under, ink := theme.Text, it.Detail, theme.TextDim
	if it.Problem != "" {
		folder, under, ink = theme.TextFaint, it.Problem, theme.Danger
	}
	words := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area(id+":folder", u.wrapped(theme.FontMono, theme.TextSizeNote, folder, it.Param(core.FolderReadParamShown)))),
			kit.Vspace(2),
			layout.Rigid(u.Area(id+":why", u.wrapped(theme.FontUI, theme.TextSizeNote, ink, under))),
		)
	}
	box, press := u.CheckboxGreyed(id+":tick", false, ""), layout.Widget(words)
	if it.Problem == "" {
		box = u.TickBox(&r.Tick, id+":tick", !it.Off, kit.WordsElsewhere()).Layout
		press = kit.TickPress(&r.Tick, words)
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := box(gtx)
				dims.Size.X = gtx.Dp(24)
				return dims
			}),
			layout.Flexed(1, press),
		)
	}
}

func (u *ShipView) wrapped(f font.Font, size unit.Sp, ink color.NRGBA, text string) layout.Widget {
	lb := u.Label(f, size, ink, text)
	lb.MaxLines = 6
	return lb.Layout
}

func hyphensHeld(text string) string { return strings.ReplaceAll(text, "-", "-\u2060") }

type folderReadParts struct {
	title, line, row, until, not, allow string
	asks                                []layout.FlexChild
	greyed                              bool
	waits                               string
}

func (u *ShipView) folderReadFrame(gtx layout.Context, card core.ApprovalCard, h *uiview.CardHome, p folderReadParts) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	id := "card:" + string(card.Caller)
	if w.Reject.Clicked(gtx) {
		u.Sink().Push(core.RejectCard{CardID: card.ID, At: gtx.Now})
	}
	lines := []struct{ name, label, text string }{
		{"who", "Who", core.FolderReadWho(u.State().ConciergeKind().Display())},
		{"what", "What", core.FolderReadWhat},
		{"until", "Until", p.until},
		{"not", "Not", hyphensHeld(p.not)},
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(uiview.ConciergeCardWide))
	return u.Area(id+":folder-read", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Batch, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			head := append([]layout.FlexChild{
				layout.Rigid(u.Area(id+":head", u.wrapped(theme.FontUIBold, theme.TextSize, theme.Text, p.title))),
				kit.Vspace(2),
				layout.Rigid(u.wrapped(theme.FontUI, theme.TextSizeNote, theme.TextDim, p.line)),
				kit.Vspace(8),
			}, p.asks...)
			kids := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head...)
					})
				}),
				layout.Rigid(kit.Hline(theme.Border)),
			}
			for _, l := range lines {
				l := l
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: 3, Bottom: 3}.Layout(gtx, u.Area(p.row+":"+l.name, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(72)
								return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, l.label).Layout(gtx)
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return u.wrapped(theme.FontUI, theme.TextSizeNote, theme.Text, l.text)(gtx)
							}),
						)
					}))
				}))
			}
			kids = append(kids, kit.Vspace(6))
			h.List.Axis = layout.Vertical
			ask := layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return u.MaterialList(gtx, &h.List, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
				})
			})
			foot := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, image.Pt(gtx.Constraints.Max.X, gtx.Dp(44)), theme.Surface)
				return layout.Inset{Left: 12, Right: 8, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &w.Reject, id+":reject", core.FolderReadNo, false)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if p.greyed {
								return u.DisabledButton(gtx, id+":approve", p.allow, p.waits)
							}
							return u.Button(gtx, &w.Approve, id+":approve", p.allow, true)
						}),
					)
				})
			})
			return u.Area(p.row+":sec:grant", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ask, foot)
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
