package shipview

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type prHeadLinks struct {
	conversation   kit.ActionClick
	checks, review widget.Clickable
}

func (v *PullsView) handlePRHead(u *ShipView, gtx layout.Context, wt core.Worktree, n int, title string) {
	if v.titleLink.Clicked(gtx) || v.head.conversation.Clicked(gtx) || v.head.review.Clicked(gtx) {
		u.openConversation(wt, n, title)
	}
	if v.head.checks.Clicked(gtx) {
		u.openConversationAt(wt, n, title, core.PRFocusChecks)
	}
}

func (v *PullsView) prHead(u *ShipView, gtx layout.Context, wt core.Worktree, pr forge.PR, d forge.Detail, n int, errText string) layout.Dimensions {
	w := u.WordsOf(wt.ID)
	title := pr.Title
	if title == "" {
		title = uiview.UpperFirst(w.PR)
	}
	word := PrStateWord(pr)
	state := strings.ToUpper(word[:1]) + word[1:]
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TitleLink(gtx, &v.titleLink, "pulls:open:"+uiview.Itoa(n), title, w.Ref(n))
			}),
			kit.Vspace(3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Area("pulls:state:"+word, func(gtx layout.Context) layout.Dimensions {
						return u.Pill(gtx, PrColour(pr), theme.TextOnAccent, state)
					})),
					kit.Hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if pr.HeadRef == "" {
							return layout.Dimensions{}
						}
						l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, pr.HeadRef+" → "+pr.BaseRef)
						l.MaxLines = 1
						return u.Area("pulls:refs", l.Layout)(gtx)
					}),
				)
			}),
			kit.Vspace(3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.prHeadLinks(u, gtx, pr, d) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if errText == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("pulls:detail-error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, errText).Layout))
			}),
		)
	})
}

func (v *PullsView) prHeadLinks(u *ShipView, gtx layout.Context, pr forge.PR, d forge.Detail) layout.Dimensions {
	checks, review := ChecksWords(pr), ReviewWords(pr)
	checksIcon, checksInk := u.checksGlyph(ChecksLevel(pr))
	line := func(gtx layout.Context, checkWords, reviewWords bool) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ButtonTip(gtx, "pulls:head:conversation", "Open Conversation", &v.head.conversation, keymap.OpenConversation, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.HeadLink(gtx, &v.head.conversation.Clickable, "pulls:head:conversation", u.Icons().Comment, theme.TextDim, uiview.Itoa(conversationCount(d)))
				})
			}),
		}
		if checksIcon != nil {
			words := ""
			if checkWords {
				words = checks
			}
			children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				link := func(gtx layout.Context) layout.Dimensions {
					return u.HeadLink(gtx, &v.head.checks, "pulls:head:checks", checksIcon, checksInk, words)
				}
				if checkWords {
					return link(gtx)
				}
				return u.TextTip(gtx, "pulls:head:checks", checks, link)
			}))
		}
		if review != "" {
			icon, ink := u.Icons().Checked, theme.PROpen
			if pr.ReviewDecision == "CHANGES_REQUESTED" {
				icon, ink = u.Icons().Comment, theme.PRClosed
			} else if pr.ReviewDecision != "APPROVED" {
				icon, ink = u.Icons().Eye, theme.TextDim
			}
			words := ""
			if reviewWords {
				words = review
			}
			children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				link := func(gtx layout.Context) layout.Dimensions {
					return u.HeadLink(gtx, &v.head.review, "pulls:head:review", icon, ink, words)
				}
				if reviewWords {
					return link(gtx)
				}
				return u.TextTip(gtx, "pulls:head:review", review, link)
			}))
		}
		if pr.Threads > 0 {
			children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.IconCount(gtx, "pulls:head:threads", u.Icons().Comment, pr.Threads, theme.CheckPending, kit.Plural(pr.Threads, "review thread", "review threads")+" not resolved")
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	fits := func(checkWords, reviewWords bool) bool {
		m := op.Record(gtx.Ops)
		mg := gtx.Disabled()
		mg.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
		dims := line(mg, checkWords, reviewWords)
		m.Stop()
		return dims.Size.X <= gtx.Constraints.Max.X
	}
	switch {
	case fits(true, true):
		return line(gtx, true, true)
	case fits(true, false):
		return line(gtx, true, false)
	}
	return line(gtx, false, false)
}

func (u *ShipView) openConversationAt(wt core.Worktree, number int, title, focus string) {
	v := &u.PrTab
	v.scrollNews, v.scrollChecks, v.scrollTo = false, focus == core.PRFocusChecks, ""
	u.openConversation(wt, number, title)
}
