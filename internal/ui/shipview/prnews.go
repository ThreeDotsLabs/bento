package shipview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func NewsColour(k core.NewsKind) color.NRGBA {
	switch k {
	case core.NewsFailed, core.NewsAfterMerge, core.NewsPushFailed, core.NewsChanges:
		return theme.StatusColor(core.Blocked)
	case core.NewsApproved, core.NewsPassed, core.NewsChecksPassed, core.NewsMergePassed, core.NewsPushPassed:
		return theme.PROpen
	case core.NewsComment, core.NewsReviewAsked:
		return theme.Accent
	case core.NewsMerged:
		return theme.PRMerged
	case core.NewsClosed:
		return theme.PRClosed
	}
	return theme.TextDim
}

func (u *ShipView) NewsIcon(gtx layout.Context, k core.NewsKind, size unit.Dp) layout.Dimensions {
	return kit.SmallIconColour(gtx, u.NewsGlyph(k), size, NewsColour(k))
}

func (u *ShipView) NewsGlyph(k core.NewsKind) *widget.Icon {
	ic := u.Icons().Pr
	switch k {
	case core.NewsFailed, core.NewsAfterMerge, core.NewsPushFailed, core.NewsChanges:
		ic = u.Icons().CheckFail
	case core.NewsApproved, core.NewsPassed, core.NewsChecksPassed, core.NewsMergePassed, core.NewsPushPassed:
		ic = u.Icons().CheckOK
	case core.NewsComment:
		ic = u.Icons().Comment
	case core.NewsAway:
		ic = u.Icons().Bell
	case core.NewsReviewAsked:
		ic = u.Icons().Eye
	}
	return ic
}

func quoted(gtx layout.Context, w layout.Widget) layout.Dimensions {
	bar, gap := gtx.Dp(2), gtx.Dp(8)
	gtx.Constraints.Max.X -= bar + gap
	gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	paint.FillShape(gtx.Ops, theme.BorderLight, clip.Rect{Max: image.Pt(bar, dims.Size.Y)}.Op())
	t := op.Offset(image.Pt(bar+gap, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(dims.Size.X+bar+gap, dims.Size.Y)}
}

func (u *ShipView) OpenPRKey(k core.PRKey, title, focus string) {
	sp, ok := u.State().Space(k.SpaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	wt, as := sp.Worktrees[0], core.TabPR
	if w, ok := u.prKeyWorktree(k); ok {
		wt, as = w, core.TabBranch
	}
	v := &u.PrTab
	v.newsFor, v.newsFrom = k, u.newsFrom(k)
	v.scrollNews, v.scrollChecks, v.scrollTo = focus == "", focus == core.PRFocusChecks, ""
	if focus != "" && focus != core.PRFocusChecks {
		v.scrollTo = core.ID(focus)
	}
	u.Sink().Push(core.OpenWorktree{ID: wt.ID})
	u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: k.Number, Title: title, As: as})
	u.Sink().Push(core.ReadPR{PR: k})
}

func (u *ShipView) PrNoticeLines(p core.Ping) []layout.FlexChild {
	lines := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 22, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, NewsColour(p.News), p.What).Layout),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.Where).Layout)
					}),
				)
			})
		}),
	}
	if p.Detail != "" {
		detail := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, p.Detail)
		detail.MaxLines = 2
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 22, Right: 8, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if p.Quote {
					return quoted(gtx, detail.Layout)
				}
				return detail.Layout(gtx)
			})
		}))
	}
	return lines
}

func (u *ShipView) PrNoticeFoot(gtx layout.Context, b *PingButtons, id string) layout.Dimensions {
	return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Pull request notifications are on.").Layout),
						kit.Hspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return b.Link(gtx, &b.Settings, "settings", "Settings…", func(gtx layout.Context) layout.Dimensions {
								return u.LinkSized(gtx, &b.Settings, "ping-settings:"+id, "Settings…", theme.TextSizeSmall)
							})
						}),
					)
				})
			}),
		)
	})
}

func (u *ShipView) newsFrom(k core.PRKey) (from time.Time) {
	if n, ok := u.State().NewsOf(k); ok {
		from = n.From
	}
	return from
}

func PrNumber(k core.PRKey) string { return fmt.Sprintf("#%d", k.Number) }

func (u *ShipView) hasNews(k core.PRKey) bool {
	_, ok := u.State().NewsOf(k)
	return ok
}

func (u *ShipView) prUnreadDot(gtx layout.Context, k core.PRKey) layout.Dimensions {
	var level float32
	for _, p := range u.State().Pings {
		if p.Kind == core.PingPR && p.PR == k {
			level = max(level, u.PingPulse(gtx, p))
		}
	}
	return uiview.FilledDot(gtx, theme.Mix(theme.Accent, theme.Text, level*0.7), gtx.Dp(7))
}

func (u *ShipView) PullsUnread() layout.Widget {
	any := false
	for _, n := range u.State().PRNews {
		any = any || n.PR.SpaceID == u.State().ActiveSpaceID
	}
	if !any {
		return nil
	}
	return kit.LabelledBox("strip:pulls:unread", func(gtx layout.Context) layout.Dimensions {
		var level float32
		for _, p := range u.State().Pings {
			if p.Kind == core.PingPR {
				level = max(level, u.PingPulse(gtx, p))
			}
		}
		return layout.Inset{Top: 3, Right: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return uiview.FilledDot(gtx, theme.Mix(theme.Accent, theme.Text, level*0.7), gtx.Dp(7))
		})
	})
}

func (u *ShipView) seenByClick(id string) core.Command {
	if cardID, ok := strings.CutPrefix(id, "card:"); ok {
		return core.SeeHistoryOf{CardID: core.ID(cardID)}
	}
	if k, _, ok := core.ParsePRPingID(core.ID(id)); ok {
		return core.SeeHistoryOf{Stack: core.PRPingID(k)}
	}
	return core.SeeHistoryOf{Stack: core.ID(id)}
}

func (u *ShipView) OpenPage(url string) {
	if u.Pulls() != nil {
		u.Pulls().OpenURL(url)
	}
}
