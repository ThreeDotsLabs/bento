package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type findBar struct {
	open       bool
	query      widget.Editor
	last       string
	lastOpts   findOptions
	finder     *finder
	err        string
	matches    []findMatch
	cur        int
	next       widget.Clickable
	prev       widget.Clickable
	close      widget.Clickable
	optCase    widget.Clickable
	optWords   widget.Clickable
	optRegex   widget.Clickable
	history    widget.Clickable
	histMenu   menu
	ownCount   bool
	focusQuery bool
	typedAt    time.Time
}

type findMatch struct {
	row, col, length int
}

func (u *UI) findOpts() findOptions {
	st := u.state.Settings
	return findOptions{matchCase: st.FindCase, words: st.FindWords, regex: st.FindRegex}
}

func (f *findBar) openBar(gtx layout.Context) {
	f.open = true
	f.query.SingleLine, f.query.Submit = true, true
	f.query.SetCaret(f.query.Len(), 0)
	f.focusQuery = true
	gtx.Execute(key.FocusCmd{Tag: &f.query})
}

func (u *UI) findBarInput(gtx layout.Context, f *findBar) (step int, changed, closed bool) {
	if !f.open {
		return 0, false, false
	}
	if f.focusQuery {
		f.focusQuery = false
		gtx.Execute(key.FocusCmd{Tag: &f.query})
	}
	opts := u.findOpts()
	toggled := false
	var chord findOptions
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.query, Name: key.NameReturn, Required: key.ModShift},
			key.Filter{Focus: &f.query, Name: key.NameUpArrow},
			key.Filter{Focus: &f.query, Name: key.NameDownArrow},
			key.Filter{Focus: &f.query, Name: key.NameF3, Optional: key.ModShift},
			key.Filter{Focus: &f.query, Name: "C", Required: key.ModAlt},
			key.Filter{Focus: &f.query, Name: "W", Required: key.ModAlt},
			key.Filter{Focus: &f.query, Name: "X", Required: key.ModAlt},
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
			if h := u.state.Settings.FindHistory; f.query.Len() == 0 && len(h) > 0 {
				f.query.SetText(h[0])
				f.query.SetCaret(f.query.Len(), f.query.Len())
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
			chord.matchCase = !chord.matchCase
		case "W":
			chord.words = !chord.words
		case "X":
			chord.regex = !chord.regex
		default:
			step--
		}
	}
	for {
		ev, ok := f.query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			step++
			u.sink.Push(core.RememberFind{Query: f.query.Text()})
		case widget.ChangeEvent:
			f.typedAt = gtx.Now
		}
	}
	if chord = settleOptionChords(gtx, &f.query, f.typedAt, chord); chord != (findOptions{}) {
		opts.matchCase, opts.words, opts.regex = opts.matchCase != chord.matchCase, opts.words != chord.words, opts.regex != chord.regex
		toggled = true
	}
	if f.next.Clicked(gtx) {
		step++
	}
	if f.prev.Clicked(gtx) {
		step--
	}
	if f.optCase.Clicked(gtx) {
		opts.matchCase, toggled = !opts.matchCase, true
	}
	if f.optWords.Clicked(gtx) {
		opts.words, toggled = !opts.words, true
	}
	if f.optRegex.Clicked(gtx) {
		opts.regex, toggled = !opts.regex, true
	}
	if toggled {
		u.sink.Push(core.SetFindOptions{Case: opts.matchCase, Words: opts.words, Regex: opts.regex})
	}
	if f.close.Clicked(gtx) {
		u.closeBar(f)
		return 0, false, true
	}
	query := f.query.Text()
	if query != f.last || opts != f.lastOpts || toggled {
		f.last, f.lastOpts = query, opts
		fd, err := compileFind(query, opts)
		f.finder, f.err = fd, ""
		if err != nil {
			f.err = err.Error()
		}
		changed = true
	}
	return step, changed, false
}

func (u *UI) closeBar(f *findBar) {
	f.open = false
	if q := f.query.Text(); strings.TrimSpace(q) != "" {
		u.sink.Push(core.RememberFind{Query: q})
	}
}

func settleOptionChords(gtx layout.Context, ed *widget.Editor, typedAt time.Time, chord findOptions) findOptions {
	if chord == (findOptions{}) || typedAt.IsZero() || gtx.Now.Sub(typedAt) > heldWait {
		return chord
	}
	return dropChordSymbol(ed, chord)
}

func dropChordSymbol(ed *widget.Editor, chord findOptions) findOptions {
	start, end := ed.Selection()
	text := []rune(ed.Text())
	if start != end || start == 0 || start > len(text) {
		return findOptions{}
	}
	var own findOptions
	switch text[start-1] {
	case 'ç':
		own.matchCase = chord.matchCase
	case '∑':
		own.words = chord.words
	case '≈':
		own.regex = chord.regex
	}
	if own != (findOptions{}) {
		ed.Delete(-1)
	}
	return own
}

func (f *findBar) count() string {
	switch {
	case f.ownCount:
		return ""
	case f.err != "":
		return "Bad pattern"
	case f.query.Len() == 0:
		return ""
	case len(f.matches) == 0:
		return "No results"
	}
	return fmt.Sprintf("%d of %d results", f.cur+1, len(f.matches))
}

func (f *findBar) step(by int) bool {
	n := len(f.matches)
	if n == 0 {
		f.cur = 0
		return false
	}
	f.cur = ((f.cur+by)%n + n) % n
	return true
}

func (u *UI) layoutFindBar(gtx layout.Context, f *findBar, id, placeholder string) layout.Dimensions {
	opts := u.findOpts()
	var hist []menuItem
	for _, q := range u.state.Settings.FindHistory {
		hist = append(hist, menuItem{id: "find-history:" + q, label: q, action: func() {
			f.query.SetText(q)
			f.query.SetCaret(len([]rune(q)), len([]rune(q)))
			f.focusQuery = true
		}})
	}
	if len(hist) == 0 {
		hist = []menuItem{{id: "find-history-empty", label: "No recent searches", disabled: true}}
	}
	toggle := func(c *widget.Clickable, tid, glyph, tip string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.tipped(gtx, "tip:"+id+":"+tid, tip, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, labelled(fmt.Sprintf("%s:%s:%t", id, tid, on), func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							switch {
							case on:
								fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(3))
							case c.Hovered():
								fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(3))
							}
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							colour := theme.TextDim
							if on {
								colour = theme.Accent
							}
							return layout.Inset{Left: 5, Right: 5, Top: 2, Bottom: 2}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, colour, glyph).Layout)
						},
					)
				}))
			})
		})
	}
	return u.surface(gtx, 4, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					f.histMenu.area.Activation = pointer.ButtonPrimary
					return f.histMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return f.history.Layout(gtx, labelled(id+":history", func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return smallIconColour(gtx, u.icons.search, theme.IconInline, theme.TextDim)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return smallIconColour(gtx, u.icons.dropdown, theme.IconChevron, theme.TextDim)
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
						u.textField(&f.query, areaPane)
						es := u.editor(&f.query, placeholder)
						es.Font, es.TextSize, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.TextFaint, theme.TextSelection
						es.Color = theme.Text
						if f.err != "" {
							es.Color = theme.Danger
						}
						return u.area("find:query", es.Layout)(gtx)
					}
					if f.err == "" {
						return field(gtx)
					}
					return u.tipped(gtx, "tip:"+id+":error", f.err, func(gtx layout.Context) layout.Dimensions {
						return labelledBox(id+":bad-pattern", field)(gtx)
					})
				}),
				toggle(&f.optCase, "case", "Cc", "Match case ⌥C", opts.matchCase),
				toggle(&f.optWords, "words", "W", "Words ⌥W", opts.words),
				toggle(&f.optRegex, "regex", ".*", "Regex ⌥X", opts.regex),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(64)
					c := theme.TextDim
					if f.err != "" || (f.query.Len() > 0 && len(f.matches) == 0) {
						c = theme.Danger
					}
					return u.area("find:count", u.label(theme.FontUI, theme.TextSizeSmall, c, f.count()).Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.textButton(gtx, &f.prev, "find:prev", "↑")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.textButton(gtx, &f.next, "find:next", "↓")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.textButton(gtx, &f.close, "find:close", "✕")
				}),
			)
		})
	}))
}

func (v *termPane) openFind(gtx layout.Context, st *termTag) { st.find.openBar(gtx) }

func (v *termPane) findInput(u *UI, gtx layout.Context, st *termTag, t Terminal) {
	f := &st.find
	step, changed, closed := u.findBarInput(gtx, f)
	if closed {
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
		return
	}
	if !f.open || (!changed && step == 0) {
		return
	}
	text := t.Text(false)
	f.matches, st.findLines = f.finder.text(text), strings.Count(text, "\n")+1
	snap := t.Snapshot()
	top := snap.ScrollbackLines - snap.ScrollOffset
	if changed {
		f.cur = lastMatchUpTo(f.matches, top+snap.Rows-1)
	}
	if f.step(step) {
		m := f.matches[f.cur]
		if m.row < top || m.row >= top+snap.Rows {
			st.sub = 0
			t.ScrollToRow(max(m.row-st.rows/2, 0))
		}
		selectMatch(t, m)
	}
}

func lastMatchUpTo(matches []findMatch, row int) int {
	n := sort.Search(len(matches), func(i int) bool { return matches[i].row > row })
	return max(n-1, 0)
}

func (v *termPane) layoutFind(u *UI, gtx layout.Context, st *termTag, pane core.Pane) layout.Dimensions {
	return layout.Inset{Top: theme.PadSmall, Right: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.layoutFindBar(gtx, &st.find, "find:"+string(pane.ID), "Find in terminal")
	})
}

func (u *UI) textButton(gtx layout.Context, c *widget.Clickable, id, glyph string) layout.Dimensions {
	return u.ringed(gtx, c, buttonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.held(c, id), c.Hovered()
			colour := theme.TextDim
			if held || over {
				colour = theme.Text
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if held || over {
						fillRoundRect(gtx, gtx.Constraints.Min, toolFill(false, held), buttonRadius(gtx))
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, colour, glyph).Layout)
				},
			)
		}))
	})
}
