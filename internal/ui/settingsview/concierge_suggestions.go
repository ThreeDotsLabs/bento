package settingsview

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type suggestionList struct {
	strip widget.Clickable
	open  bool
	list  widget.List
	btns  map[string]*widget.Clickable
	tab   kit.RegionWalk
	keys  bool
}

func (l *suggestionList) button(id string, i int) *widget.Clickable {
	key := fmt.Sprintf("%s:%d", id, i)
	if l.btns == nil {
		l.btns = map[string]*widget.Clickable{}
	}
	if l.btns[key] == nil {
		l.btns[key] = new(widget.Clickable)
	}
	return l.btns[key]
}

func (u *SettingsView) UnfoldSuggestions() {
	u.Concierge.suggestions.open = true
	u.Concierge.hintsOpen, u.Concierge.hintsFolded = false, true
}

const suggestionsPart = "concierge-suggestions"

func (u *SettingsView) SuggestionsTakeKeys(gtx layout.Context) bool {
	if len(ListedSuggestions(u.State())) == 0 {
		return false
	}
	u.UnfoldSuggestions()
	u.Concierge.suggestions.keys = true
	gtx.Execute(key.FocusCmd{Tag: &u.Concierge.suggestions.strip})
	return true
}

func (u *SettingsView) suggestionKeys(gtx layout.Context) {
	l := &u.Concierge.suggestions
	if !l.keys || u.Modal() != "" {
		return
	}
	on := u.WalkPart(gtx, &l.tab, suggestionsPart, &l.strip) || gtx.Source.Focused(&l.strip)
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &l.strip, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			on = false
		}
	}
	if on {
		return
	}
	l.keys = false
	if u.FocusArea() == uiview.AreaConcierge {
		u.RefocusConcierge()
	}
}

type suggestedAsk struct {
	id  string
	ask core.ConciergeType
}

func (u *SettingsView) AskInNewChat(id string, ask core.ConciergeType) {
	s := suggestedAsk{id: id, ask: ask}
	if u.cardWaits() {
		u.Concierge.asking, u.Concierge.suggested = true, &s
		return
	}
	u.sendSuggested(s)
}

func (u *SettingsView) sendSuggested(s suggestedAsk) {
	u.Concierge.suggested = nil
	u.Sink().Push(core.SuggestionActed{ID: s.id})
	u.Sink().Push(s.ask)
}

type ListedSuggestion struct {
	ID     string
	Notice core.Notice
}

func ListedSuggestions(s *core.State) []ListedSuggestion {
	marks := s.Settings.Suggestions.ByID
	var out []ListedSuggestion
	for id, m := range marks {
		if sg, _ := s.SuggestionOf(id); s.SuggestionListed(id) && !stands(s, id) {
			out = append(out, ListedSuggestion{ID: id, Notice: s.ListedSuggestionNotice(sg, m.Subject)})
		}
	}
	slices.SortFunc(out, func(a, b ListedSuggestion) int {
		if c := marks[b.ID].When().Compare(marks[a.ID].When()); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func stands(s *core.State, id string) bool {
	return slices.ContainsFunc(s.Notices, func(n core.Notice) bool { return n.Suggestion == id })
}

func (u *SettingsView) suggestionRows() []layout.FlexChild {
	l := &u.Concierge.suggestions
	listed := ListedSuggestions(u.State())
	if len(listed) == 0 {
		if why := u.SetUpWhy(); why != "" && u.suggestionHeld() {
			return []layout.FlexChild{layout.Rigid(u.suggestionStripHeld(why)), layout.Rigid(kit.Hline(theme.Border))}
		}
		return nil
	}
	out := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if l.strip.Clicked(gtx) {
			if l.open {
				l.open = false
			} else {
				u.UnfoldSuggestions()
			}
		}
		if l.open && u.State().Settings.Suggestions.Dot {
			u.Sink().Push(core.SuggestionsListOpened{})
		}
		return u.TabPart(gtx, suggestionsPart, func(gtx layout.Context) layout.Dimensions {
			u.PassOver(&l.strip)
			rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.suggestionStrip(gtx, len(listed)) })}
			if l.open {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.suggestionItems(gtx, listed) }))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})}
	return append(out, layout.Rigid(kit.Hline(theme.Border)))
}

func (u *SettingsView) suggestionHeld() bool {
	return slices.ContainsFunc(u.State().SuggestionsDue(u.Now()), func(d core.SuggestionDue) bool {
		sg, _ := u.State().SuggestionOf(d.ID)
		return !sg.Own
	})
}

func (u *SettingsView) suggestionStripHeld(why string) layout.Widget {
	return u.Area("concierge:suggestions", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextFaint, "Suggestions").Layout),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, u.Area("concierge:suggestions-why", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
					l.MaxLines = 0
					return l.Layout(gtx)
				})),
			)
		})
	})
}

func (u *SettingsView) suggestionStrip(gtx layout.Context, n int) layout.Dimensions {
	l := &u.Concierge.suggestions
	chevron := u.Icons().Collapsed
	if l.open {
		chevron = u.Icons().Expanded
	}
	return u.RingedInside(gtx, &l.strip, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return l.strip.Layout(gtx, kit.Labelled("concierge:suggestions", func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, 26, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return uiview.SmallIcon(gtx, chevron, theme.IconChevron)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Suggestions").Layout),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(n)).Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, u.SuggestionsKey()).Layout)
						}),
					)
				})
			})
		}))
	})
}

func (u *SettingsView) suggestionItems(gtx layout.Context, listed []ListedSuggestion) layout.Dimensions {
	l := &u.Concierge.suggestions
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(hintsChatRoom), gtx.Dp(96))
	gtx.Constraints.Min.Y = 0
	l.list.Axis = layout.Vertical
	return u.MaterialList(gtx, &l.list, len(listed), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.suggestionItem(gtx, listed[i])
		})
	})
}

const ParagraphAir unit.Dp = 8

func (u *SettingsView) suggestionItem(gtx layout.Context, it ListedSuggestion) layout.Dimensions {
	words := func(id, text string, face font.Font, ink kit.Colour) layout.Widget {
		return u.Area("suggestion:"+it.ID+":"+id, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(face, theme.TextSize, ink, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	body := uiview.SuggestionWords(it.Notice.Body, u.Hint(keymap.NewWorktree))
	said := words("line", body, theme.FontUI, theme.TextDim)
	if line, rest, _ := strings.Cut(body, "\n"); it.Notice.Lead {
		blocks := []layout.FlexChild{layout.Rigid(words("line", line, theme.FontUI, theme.Text))}
		if rest != "" {
			blocks = append(blocks, kit.Vspace(ParagraphAir), layout.Rigid(kit.LabelledBox("suggestion:"+it.ID+":rest", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, rest)
				l.MaxLines = 0
				return l.Layout(gtx)
			})))
		}
		if it.Notice.Caption != "" {
			blocks = append(blocks, kit.Vspace(ParagraphAir), layout.Rigid(kit.LabelledBox("suggestion:"+it.ID+":caption", u.NoteColour(it.Notice.Caption, theme.TextDim))))
		}
		said = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, blocks...)
		}
	}
	return u.Area("suggestion:"+it.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(words("title", it.Notice.Title, theme.FontUIMedium, theme.Text)),
			kit.Vspace(2),
			layout.Rigid(said),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.suggestionButtons(gtx, it) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				why := u.suggestionWhy(it)
				if why == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 4}.Layout(gtx, u.Area("suggestion:"+it.ID+":why", u.NoteColour(why, uiview.SbAmber())))
			}),
		)
	})(gtx)
}

func (u *SettingsView) suggestionWhy(it ListedSuggestion) string {
	for _, act := range it.Notice.Actions {
		if _, asks := act.Cmd.(core.ConciergeType); asks && !act.InDots {
			return uiview.UpperFirst(u.SetUpWhy())
		}
	}
	return ""
}

func (u *SettingsView) suggestionButtons(gtx layout.Context, it ListedSuggestion) layout.Dimensions {
	l := &u.Concierge.suggestions
	var ws []layout.Widget
	for i, act := range it.Notice.Actions {
		if act.InDots {
			continue
		}
		c, bid := l.button(it.ID, i), fmt.Sprintf("suggestion:%s:do:%d", it.ID, i)
		ask, asks := act.Cmd.(core.ConciergeType)
		if asks {
			if why := u.SetUpWhy(); why != "" {
				ws = append(ws, func(gtx layout.Context) layout.Dimensions {
					return u.Tipped(gtx, "tooltip:"+bid, why, func(gtx layout.Context) layout.Dimensions {
						return u.GreyedStop(gtx, bid, func(gtx layout.Context) layout.Dimensions { return u.disabledRowButton(gtx, bid, act.Label) })
					})
				})
				continue
			}
		}
		if c.Clicked(gtx) {
			if asks {
				u.AskSuggested(it.ID, ask)
			} else {
				u.Sink().Push(core.SuggestionActed{ID: it.ID})
				u.RunCommand(act.Cmd)
			}
		}
		ws = append(ws, u.smallButton(c, bid, act.Label))
	}
	if it.Notice.Open != nil {
		c := l.button(it.ID, len(it.Notice.Actions))
		if c.Clicked(gtx) {
			u.RunCommand(it.Notice.Open)
		}
		ws = append(ws, func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, c, "suggestion:"+it.ID+":docs", it.Notice.OpenLabel)
		})
	}
	return uiview.FlowRowMiddle(gtx, 8, 6, ws...)
}
