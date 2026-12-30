package shipview

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	nowAfterMax unit.Dp = 210
	nowAfterLow unit.Dp = 130
)

type changeOnPage struct {
	it    core.ApprovalItem
	ch    core.SettingChange
	words uiview.SettingWords
}

type changeWord = func(gtx layout.Context, ch core.SettingChange, yours bool) layout.Dimensions

func (u *ShipView) changesOnPage(card core.ApprovalCard) (here []changeOnPage, elsewhere int) {
	at := u.ShownPageKey()
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off {
			continue
		}
		if !u.drawnOnPage(ch, at) {
			elsewhere++
			continue
		}
		onCard, _ := spacesettings.ChangeOnCard(u.State(), card, it)
		var w uiview.SettingRowWidgets
		here = append(here, changeOnPage{it: it, ch: onCard, words: *w.WordsFor(onCard)})
	}
	return here, elsewhere
}

func (u *ShipView) drawnOnPage(ch core.SettingChange, at string) bool {
	if PageOfChange(ch).Key() == at {
		return true
	}
	if ch.ThisMac() {
		return false
	}
	on := func(t uiview.SpaceTab) bool { return at == string(ch.SpaceID)+":"+uiview.SpaceTabID(t) }
	return on(uiview.TabOfKey(ch.Key)) || ch.Key == "mac.github-reads" && on(uiview.SpaceTabGitHub)
}

func changeEnds(ch core.SettingChange) string {
	p := PageOfChange(ch)
	if ch.ThisMac() {
		return "On this Mac, until you change it in Settings › " + p.Name + "."
	}
	who := "Every agent in " + ch.SpaceName
	if ch.Side == core.SideTeam {
		who += ", your teammates' too once you commit and push it"
	}
	ends := "change"
	if p.Tab == uiview.SpaceTabScripts {
		ends = "revoke"
	}
	return who + ", until you " + ends + " it in Settings › " + p.Name + "."
}

func (u *ShipView) ProposalNowAfter(card core.ApprovalCard, word changeWord) layout.Widget {
	if u.ShipProposalWin().Compare {
		return nil
	}
	here, elsewhere := u.changesOnPage(card)
	if len(here) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		var ends []string
		for _, r := range here {
			if e := changeEnds(r.ch); r.ch.Looser() && !slices.Contains(ends, e) {
				ends = append(ends, e)
			}
		}
		room := nowAfterMax
		if gtx.Constraints.Max.Y < gtx.Dp(520) {
			room = nowAfterLow
		}
		return u.Area("proposal-now-after", func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			narrow := gtx.Constraints.Max.X < gtx.Dp(nowAfterNarrow)
			var children []layout.FlexChild
			nowW := u.nowWidth(gtx, here)
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, min(gtx.Constraints.Max.Y, gtx.Dp(room))
				l := &u.ShipProposalWin().Changes
				l.Axis = layout.Vertical
				return u.MaterialList(gtx, l, len(here), func(gtx layout.Context, i int) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if i == 0 {
								return layout.Dimensions{}
							}
							return asksheet.Hair(gtx, false)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.nowAfterRow(gtx, card, here[i], narrow, nowW, word)
						}),
					)
				})
			}))
			line := func(id, text string) {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, false) }), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: asksheet.RowPadX(), Right: asksheet.RowPadX(), Top: 8, Bottom: 9}.Layout(gtx, u.Area(id, u.NoteColour(text, theme.TextDim)))
				}))
			}
			if len(ends) > 0 {
				line("proposal-ends", strings.Join(ends, " "))
			}
			if elsewhere > 0 {
				line("proposal-elsewhere", "With "+kit.Plural(elsewhere, "change", "changes")+" on the other pages listed at the left.")
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})(gtx)
	}
}

const (
	nowAfterName   unit.Dp = 170
	nowAfterNarrow unit.Dp = 460
)

const (
	nowAfterArrow unit.Dp = 12
	nowAfterGap   unit.Dp = 10
)

func (u *ShipView) nowAfterHead(gtx layout.Context, nowW int) layout.Dimensions {
	head := func(s string) layout.Widget {
		return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	return layout.Inset{Left: asksheet.RowPadX() + nowAfterName, Right: asksheet.RowPadX(), Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = nowW
				return head("Now")(gtx)
			}),
			kit.Hspace(nowAfterGap+nowAfterArrow+nowAfterGap),
			layout.Rigid(head("After")))
	})
}

func (u *ShipView) nowWidth(gtx layout.Context, here []changeOnPage) int {
	m := op.Record(gtx.Ops)
	defer m.Stop()
	g := gtx.Disabled()
	most := max((gtx.Constraints.Max.X-gtx.Dp(nowAfterName))*2/5, 0)
	g.Constraints = layout.Constraints{Max: image.Pt(most, gtx.Constraints.Max.Y)}
	w := 0
	for _, r := range here {
		w = max(w, u.Label(theme.FontUI, theme.TextSize, theme.Text, r.words.Old).Layout(g).Size.X, gtx.Dp(28))
	}
	return w
}

func (u *ShipView) nowAfterRow(gtx layout.Context, card core.ApprovalCard, r changeOnPage, narrow bool, nowW int, word changeWord) layout.Dimensions {
	id := r.ch.Key
	words := func(lid string, bold bool, ink kit.Colour, text string) layout.Widget {
		f := theme.FontUI
		if bold {
			f = theme.FontUIMedium
		}
		l := u.Label(f, theme.TextSize, ink, text)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return u.Area(lid, l.Layout)
	}
	name := words("proposal-change:"+id, false, theme.Text, r.words.Label)
	if r.ch.Looser() {
		plain := name
		name = func(gtx layout.Context) layout.Dimensions { return u.CautionBefore(gtx, "proposal-change:"+id, plain) }
	}
	now := words("proposal-now:"+id, false, theme.TextDim, r.words.Old)
	after := words("proposal-after:"+id, true, theme.Text, r.words.Now)
	arrow := func(gtx layout.Context) layout.Dimensions {
		if kit.NamedIcon == nil || kit.NamedIcon("arrow-right") == nil {
			return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "→").Layout(gtx)
		}
		return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, kit.NamedIcon("arrow-right"), nowAfterArrow, theme.TextDim)
		})
	}
	lets := ""
	switch {
	case r.words.Loosens != "":
		lets = strings.TrimPrefix(r.words.Loosens, uiview.LoosensWord)
	case r.words.Tightens != "":
		lets = tighterWords(r.words.Tightens)
	}
	_, yours := uiview.ValueYours(r.it)
	var end layout.Widget
	if word != nil {
		end = func(gtx layout.Context) layout.Dimensions { return word(gtx, r.ch, yours) }
	}
	values := func(gtx layout.Context) layout.Dimensions {
		old := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !narrow {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = nowW, nowW
			}
			return now(gtx)
		})
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			old, kit.Hspace(nowAfterGap), layout.Rigid(arrow), kit.Hspace(nowAfterGap), layout.Flexed(1, after))
	}
	letsLine := func(gtx layout.Context) layout.Dimensions {
		if lets == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 3}.Layout(gtx,
			u.Area("proposal-lets:"+id, u.NoteColour(strings.TrimSuffix(uiview.UpperFirst(lets), ".")+".", theme.TextDim)))
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: asksheet.RowPadX(), Right: asksheet.RowPadX(), Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if narrow {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if end == nil {
							return name(gtx)
						}
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Flexed(1, name), layout.Rigid(end))
					}),
					layout.Rigid(values), layout.Rigid(letsLine))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(nowAfterName)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
					d := name(gtx)
					d.Size.X = px
					return d
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(values), layout.Rigid(letsLine))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if end == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, end)
				}))
		})
	})}
	if word != nil && RowAsks(r.it) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: asksheet.RowPadX(), Right: asksheet.RowPadX(), Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.ProposalRowLines(gtx, card, r.it, r.ch, false)...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func RowAsks(it core.ApprovalItem) bool {
	_, yours := uiview.ValueYours(it)
	_, since := it.ChangedSince()
	_, newer := it.Newer[core.ChangeParamValue]
	return yours || since || newer || it.Problem != ""
}

func tighterWords(card string) string {
	return "Tighter: " + strings.TrimPrefix(card, "tightens · ")
}
