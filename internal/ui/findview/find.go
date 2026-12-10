package findview

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type FindBar struct {
	Open       bool
	Query      widget.Editor
	Last       string
	LastOpts   FindOptions
	Finder     *Finder
	Err        string
	Matches    []FindMatch
	Cur        int
	next       widget.Clickable
	prev       widget.Clickable
	close      widget.Clickable
	optCase    widget.Clickable
	optWords   widget.Clickable
	optRegex   widget.Clickable
	history    widget.Clickable
	histMenu   menus.Menu
	OwnCount   bool
	FocusQuery bool
	typedAt    time.Time
}

type FindMatch struct {
	Row, Col, Length int
}

func (u *FindView) FindOpts() FindOptions {
	st := u.State().Settings
	return FindOptions{MatchCase: st.FindCase, Words: st.FindWords, Regex: st.FindRegex}
}

func (f *FindBar) OpenBar(gtx layout.Context) {
	f.Open = true
	f.Query.SingleLine, f.Query.Submit = true, true
	f.Query.SetCaret(f.Query.Len(), 0)
	f.FocusQuery = true
	gtx.Execute(key.FocusCmd{Tag: &f.Query})
}

func (u *FindView) FindBarInput(gtx layout.Context, f *FindBar) (step int, changed, closed bool) {
	if !f.Open {
		return 0, false, false
	}
	if f.FocusQuery {
		f.FocusQuery = false
		gtx.Execute(key.FocusCmd{Tag: &f.Query})
	}
	opts := u.FindOpts()
	toggled := false
	var chord FindOptions
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.Query, Name: key.NameReturn, Required: key.ModShift},
			key.Filter{Focus: &f.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &f.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &f.Query, Name: key.NameF3, Optional: key.ModShift},
			key.Filter{Focus: &f.Query, Name: "C", Required: key.ModAlt},
			key.Filter{Focus: &f.Query, Name: "W", Required: key.ModAlt},
			key.Filter{Focus: &f.Query, Name: "X", Required: key.ModAlt},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			if h := u.State().Settings.FindHistory; f.Query.Len() == 0 && len(h) > 0 {
				f.Query.SetText(h[0])
				f.Query.SetCaret(f.Query.Len(), f.Query.Len())
				continue
			}
			step++
		case key.NameF3:
			if e.Modifiers.Contain(key.ModShift) {
				step--
			} else {
				step++
			}
		case "C":
			chord.MatchCase = !chord.MatchCase
		case "W":
			chord.Words = !chord.Words
		case "X":
			chord.Regex = !chord.Regex
		default:
			step--
		}
	}
	for {
		ev, ok := f.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			step++
			u.PushCmd(core.RememberFind{Query: f.Query.Text()})
		case widget.ChangeEvent:
			f.typedAt = gtx.Now
		}
	}
	if chord = settleOptionChords(gtx, &f.Query, f.typedAt, chord); chord != (FindOptions{}) {
		opts.MatchCase, opts.Words, opts.Regex = opts.MatchCase != chord.MatchCase, opts.Words != chord.Words, opts.Regex != chord.Regex
		toggled = true
	}
	if f.next.Clicked(gtx) {
		step++
	}
	if f.prev.Clicked(gtx) {
		step--
	}
	if f.optCase.Clicked(gtx) {
		opts.MatchCase, toggled = !opts.MatchCase, true
	}
	if f.optWords.Clicked(gtx) {
		opts.Words, toggled = !opts.Words, true
	}
	if f.optRegex.Clicked(gtx) {
		opts.Regex, toggled = !opts.Regex, true
	}
	if toggled {
		u.PushCmd(core.SetFindOptions{Case: opts.MatchCase, Words: opts.Words, Regex: opts.Regex})
	}
	if f.close.Clicked(gtx) {
		u.CloseBar(f)
		return 0, false, true
	}
	query := f.Query.Text()
	if query != f.Last || opts != f.LastOpts || toggled {
		f.Last, f.LastOpts = query, opts
		fd, err := CompileFind(query, opts)
		f.Finder, f.Err = fd, ""
		if err != nil {
			f.Err = err.Error()
		}
		changed = true
	}
	return step, changed, false
}

func (u *FindView) CloseBar(f *FindBar) {
	f.Open = false
	if q := f.Query.Text(); strings.TrimSpace(q) != "" {
		u.PushCmd(core.RememberFind{Query: q})
	}
}

func settleOptionChords(gtx layout.Context, ed *widget.Editor, typedAt time.Time, chord FindOptions) FindOptions {
	if chord == (FindOptions{}) || typedAt.IsZero() || gtx.Now.Sub(typedAt) > kit.HeldWait {
		return chord
	}
	return dropChordSymbol(ed, chord)
}

func dropChordSymbol(ed *widget.Editor, chord FindOptions) FindOptions {
	start, end := ed.Selection()
	text := []rune(ed.Text())
	if start != end || start == 0 || start > len(text) {
		return FindOptions{}
	}
	var own FindOptions
	switch text[start-1] {
	case 'ç':
		own.MatchCase = chord.MatchCase
	case '∑':
		own.Words = chord.Words
	case '≈':
		own.Regex = chord.Regex
	}
	if own != (FindOptions{}) {
		ed.Delete(-1)
	}
	return own
}

func (f *FindBar) count() string {
	switch {
	case f.OwnCount:
		return ""
	case f.Err != "":
		return "Bad pattern"
	case f.Query.Len() == 0:
		return ""
	case len(f.Matches) == 0:
		return "No results"
	}
	return fmt.Sprintf("%d of %d results", f.Cur+1, len(f.Matches))
}

func (f *FindBar) Step(by int) bool {
	n := len(f.Matches)
	if n == 0 {
		f.Cur = 0
		return false
	}
	f.Cur = ((f.Cur+by)%n + n) % n
	return true
}

func (u *FindView) LayoutFindBar(gtx layout.Context, f *FindBar, id, placeholder string) layout.Dimensions {
	opts := u.FindOpts()
	var hist []menus.MenuItem
	for _, q := range u.State().Settings.FindHistory {
		hist = append(hist, menus.MenuItem{Id: "find-history:" + q, Label: q, Action: func() {
			f.Query.SetText(q)
			f.Query.SetCaret(len([]rune(q)), len([]rune(q)))
			f.FocusQuery = true
		}})
	}
	if len(hist) == 0 {
		hist = []menus.MenuItem{{Id: "find-history-empty", Label: "No recent searches", Disabled: true}}
	}
	toggle := func(c *widget.Clickable, tid, glyph, tip string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Tipped(gtx, "tip:"+id+":"+tid, tip, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.Labelled(fmt.Sprintf("%s:%s:%t", id, tid, on), func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							kit.ChipFace(gtx, gtx.Constraints.Min, on, c.Hovered(), u.Held(c, fmt.Sprintf("%s:%s:%t", id, tid, on)))
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							colour := theme.TextDim
							if on {
								colour = theme.Accent
							}
							gtx.Constraints.Min.Y = gtx.Dp(kit.ControlBar.Height())
							return layout.Inset{Left: 5, Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Center.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, colour, glyph).Layout)
							})
						},
					)
				}))
			})
		})
	}
	return u.Surface(gtx, 4, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					f.histMenu.Area.Activation = pointer.ButtonPrimary
					return f.histMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
						return f.history.Layout(gtx, kit.Labelled(id+":history", func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return kit.SmallIconColour(gtx, u.Icons().Search, theme.IconInline, theme.TextDim)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconChevron, theme.TextDim)
									}),
								)
							})
						}))
					}, hist)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(220)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					field := func(gtx layout.Context) layout.Dimensions {
						u.TextField(&f.Query, uiview.AreaPane)
						es := u.Editor(&f.Query, placeholder)
						es.Font, es.TextSize, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.TextFaint, theme.TextSelection
						es.Color = theme.Text
						if f.Err != "" {
							es.Color = theme.Danger
						}
						return u.Area("find:query", es.Layout)(gtx)
					}
					if f.Err == "" {
						return field(gtx)
					}
					return u.Tipped(gtx, "tip:"+id+":error", f.Err, func(gtx layout.Context) layout.Dimensions {
						return kit.LabelledBox(id+":bad-pattern", field)(gtx)
					})
				}),
				toggle(&f.optCase, "case", "Cc", keymap.Spell("Match case ⌥C"), opts.MatchCase),
				toggle(&f.optWords, "words", "W", keymap.Spell("Words ⌥W"), opts.Words),
				toggle(&f.optRegex, "regex", ".*", keymap.Spell("Regex ⌥X"), opts.Regex),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(64)
					c := theme.TextDim
					if f.Err != "" || (f.Query.Len() > 0 && len(f.Matches) == 0) {
						c = theme.Danger
					}
					return u.Area("find:count", u.Label(theme.FontUI, theme.TextSizeSmall, c, f.count()).Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.TextButton(gtx, &f.prev, "find:prev", "↑")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.TextButton(gtx, &f.next, "find:next", "↓")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.TextButton(gtx, &f.close, "find:close", "✕")
				}),
			)
		})
	}))
}

func LastMatchUpTo(matches []FindMatch, row int) int {
	n := sort.Search(len(matches), func(i int) bool { return matches[i].Row > row })
	return max(n-1, 0)
}

func (u *FindView) TextButton(gtx layout.Context, c *widget.Clickable, id, glyph string) layout.Dimensions {
	return u.Ringed(gtx, c, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.Held(c, id), c.Hovered()
			colour := theme.TextDim
			if held || over {
				colour = theme.Text
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if held || over {
						kit.FillRoundRect(gtx, gtx.Constraints.Min, kit.ToolFill(false, held), kit.ButtonRadius(gtx))
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, colour, glyph).Layout)
				},
			)
		}))
	})
}
