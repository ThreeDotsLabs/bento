package findview

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SearchSource interface {
	StartSearch(wts []core.ID, q grep.Query, overlay map[string]string) int
	SearchResults(id int) (matches []grep.Match, stats grep.Stats, running bool, errMsg string)
	CancelSearch(id int)
}

func (u *FindView) SetSearchSource(s SearchSource) { u.SearchSrc = s }

const findDebounce = 150 * time.Millisecond

const findVisibleRows = 8

const findStaleOpacity = 0.45

type FindState struct {
	Query                    widget.Editor
	typedAt                  time.Time
	Mask                     kit.Combo
	maskWT                   core.ID
	maskVersion              uint64
	rowsTag                  int
	scrollRest               float32
	matchCase, words, regex  widget.Clickable
	caseOn, wordsOn, regexOn bool
	scopeThis, scopeAll      widget.Clickable
	allWorktrees             bool
	focused                  bool

	runID    int
	lastQ    grep.Query
	lastWTs  string
	due      time.Time
	results  []grep.Match
	Stale    bool
	stats    grep.Stats
	running  bool
	err      string
	selected int
	scroll   int
	clicks   []widget.Clickable
	toPanel  widget.Clickable
	Panel    FindPanel
}

type FindPanel struct {
	Open    bool
	Wt      core.ID
	Query   string
	Results []grep.Match
	running bool
	Stats   grep.Stats
	Folded  map[string]bool
	clicks  map[string]*widget.Clickable
	close   widget.Clickable
	list    widget.List
	runID   int
	Usages  bool
}

func (f *FindState) findQuery() grep.Query {
	return grep.Query{Text: f.Query.Text(), Regex: f.regexOn, CaseSensitive: f.caseOn, WholeWord: f.wordsOn, Mask: strings.TrimSpace(f.Mask.Ed.Text())}
}

func (u *FindView) OpenFindInFiles() {
	f := &u.Find
	if f.Query.Text() == "" || !f.Query.SingleLine {
		f.Query.SingleLine, f.Query.Submit = true, true
		f.Mask.Ed.SingleLine = true
		f.caseOn, f.wordsOn, f.regexOn = u.State().Settings.FindCase, u.State().Settings.FindWords, u.State().Settings.FindRegex
	}
	if text, ok := u.ActiveSelectionLine(); ok {
		kit.SetEditorText(&f.Query, text)
	}
	f.selected, f.scroll = 0, 0
	if u.State().Settings.Editor.FindPanel {
		u.ShowToolWindow(uiview.TwFind)
		u.SetFocusArea(uiview.AreaFind)
		u.Find.focused = false
		return
	}
	u.SetPopupList(uiview.PopupList{Kind: uiview.PopupFindInFiles})
	f.focused = false
	f.due = time.Time{}
	if f.Query.Text() != "" {
		f.due = time.Now()
	}
}

func (u *FindView) findWorktrees() []core.ID {
	wt, ok := u.DockWorktree()
	if !ok {
		return nil
	}
	if !u.Find.allWorktrees {
		return []core.ID{wt.ID}
	}
	sp, _ := u.DockSpace()
	var out []core.ID
	for _, w := range sp.Worktrees {
		out = append(out, w.ID)
	}
	return out
}

const findMaskOptions = 12

func (u *FindView) syncMaskOptions(f *FindState) {
	wt, ok := u.DockWorktree()
	if !ok || u.EditorSrc() == nil {
		return
	}
	paths, version, ok := u.EditorSrc().FileList(wt.ID)
	if !ok || (f.Mask.Options != nil && f.maskWT == wt.ID && f.maskVersion == version) {
		return
	}
	f.maskWT, f.maskVersion = wt.ID, version
	f.Mask.Options = grep.SuggestMasks(paths, findMaskOptions)
}

func (f *FindState) toggleByChord(gtx layout.Context, chord FindOptions) {
	chord = settleOptionChords(gtx, &f.Query, f.typedAt, chord)
	f.caseOn, f.wordsOn, f.regexOn = f.caseOn != chord.MatchCase, f.wordsOn != chord.Words, f.regexOn != chord.Regex
}

func (u *FindView) tickFind(gtx layout.Context, f *FindState) {
	if u.SearchSrc == nil {
		return
	}
	wts := u.findWorktrees()
	key := fmt.Sprint(wts)
	q := f.findQuery()
	if q != f.lastQ || key != f.lastWTs {
		f.lastQ, f.lastWTs = q, key
		f.due = gtx.Now.Add(findDebounce)
		f.stats, f.err, f.running = grep.Stats{}, "", false
		f.Stale = len(f.results) > 0
		if strings.TrimSpace(q.Text) == "" {
			f.dropResults()
		}
		if f.runID != 0 {
			u.SearchSrc.CancelSearch(f.runID)
			f.runID = 0
		}
	}
	if !f.due.IsZero() {
		if gtx.Now.Before(f.due) {
			u.WakeAt(f.due)
			return
		}
		f.due = time.Time{}
		if strings.TrimSpace(q.Text) == "" || len(wts) == 0 {
			f.dropResults()
			return
		}
		overlay := map[string]string{}
		for _, wt := range wts {
			for p, t := range u.FindOverlay(wt) {
				overlay[p] = t
			}
		}
		f.runID = u.SearchSrc.StartSearch(wts, q, overlay)
		f.running = true
	}
	if f.runID != 0 {
		matches, stats, running, errMsg := u.SearchSrc.SearchResults(f.runID)
		if f.Stale && running && len(matches) == 0 && errMsg == "" {
			f.running = true
		} else {
			if f.Stale {
				f.dropResults()
			}
			f.results, f.stats, f.running, f.err = matches, stats, running, errMsg
		}
		if running {
			u.WakeAt(gtx.Now.Add(50 * time.Millisecond))
		}
	}
}

func (f *FindState) dropResults() {
	f.results, f.Stale = nil, false
	f.selected, f.scroll = 0, 0
}

func (f *FindState) searching() bool {
	return strings.TrimSpace(f.lastQ.Text) != "" && f.err == "" && (!f.due.IsZero() || f.running)
}

func (f *FindState) live() int {
	if f.Stale {
		return 0
	}
	return len(f.results)
}

func (u *FindView) findOpen(m grep.Match, pin bool) {
	wt, ok := u.DockWorktree()
	if !ok {
		return
	}
	p := m.Path
	target := wt.ID
	if u.Find.allWorktrees {
		sp, _ := u.DockSpace()
		for _, w := range sp.Worktrees {
			if strings.HasPrefix(p, w.DisplayName()+"/") {
				target, p = w.ID, strings.TrimPrefix(p, w.DisplayName()+"/")
				break
			}
		}
	}
	u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.SearchResult++ })
	u.PushCmd(core.OpenFile{WorktreeID: target, Path: p, Line: m.Line, Col: m.Col, Pin: pin})
	u.SetFocusArea(uiview.AreaPane)
	u.SetRefocus()
}

func (u *FindView) moveResultsToPanel() {
	f := &u.Find
	wt, _ := u.DockWorktree()
	f.Panel = FindPanel{Open: true, Wt: wt.ID, Query: f.Query.Text(), Results: append([]grep.Match(nil), f.results[:f.live()]...), running: f.running, Stats: f.stats, runID: f.runID, Folded: map[string]bool{}}
	u.ClearPopup()
	u.SetFocusArea(uiview.AreaPane)
	u.SetRefocus()
}

func (u *FindView) LayoutFindInFiles(gtx layout.Context) {
	p := u.PopupList()
	f := &u.Find
	if !f.focused {
		f.focused = true
		gtx.Execute(key.FocusCmd{Tag: &f.Query})
	}
	u.syncMaskOptions(f)
	f.Mask.Update(gtx)
	n := f.live()
	var chord FindOptions
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &f.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &f.Query, Name: key.NameReturn, Optional: keymap.Shortcut()},
			key.Filter{Focus: &f.Query, Name: key.NameEscape},
			key.Filter{Focus: &f.Mask.Ed, Name: key.NameEscape},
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
		case key.NameEscape:
			if f.Mask.CloseCombo() {
				continue
			}
			if f.runID != 0 && u.SearchSrc != nil {
				u.SearchSrc.CancelSearch(f.runID)
			}
			u.Escape()
			return
		case key.NameDownArrow:
			if n > 0 {
				f.selected = (f.selected + 1) % n
			}
		case key.NameUpArrow:
			if n > 0 {
				f.selected = (f.selected - 1 + n) % n
			}
		case key.NameReturn:
			if e.Modifiers.Contain(keymap.Shortcut()) {
				u.moveResultsToPanel()
				return
			}
			if n > 0 {
				m := f.results[f.selected]
				u.ClearPopup()
				u.findOpen(m, false)
				return
			}
		case "C":
			chord.MatchCase = !chord.MatchCase
		case "W":
			chord.Words = !chord.Words
		case "X":
			chord.Regex = !chord.Regex
		}
	}
	for {
		ev, ok := f.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			f.typedAt = gtx.Now
		case widget.SubmitEvent:
			if n > 0 {
				m := f.results[f.selected]
				u.ClearPopup()
				u.findOpen(m, false)
				return
			}
		}
	}
	f.toggleByChord(gtx, chord)
	if f.matchCase.Clicked(gtx) {
		f.caseOn = !f.caseOn
	}
	if f.words.Clicked(gtx) {
		f.wordsOn = !f.wordsOn
	}
	if f.regex.Clicked(gtx) {
		f.regexOn = !f.regexOn
	}
	if f.scopeThis.Clicked(gtx) {
		f.allWorktrees = false
	}
	if f.scopeAll.Clicked(gtx) {
		f.allWorktrees = true
	}
	if f.toPanel.Clicked(gtx) {
		u.moveResultsToPanel()
		return
	}
	for i := range min(len(f.clicks), len(f.results)) {
		if f.clicks[i].Clicked(gtx) && !f.Stale {
			m := f.results[i]
			u.ClearPopup()
			u.findOpen(m, false)
			return
		}
	}
	u.tickFind(gtx, f)
	n = len(f.results)
	for len(f.clicks) < n {
		f.clicks = append(f.clicks, widget.Clickable{})
	}
	if f.selected >= n {
		f.selected = max(n-1, 0)
	}
	rowH := float32(gtx.Dp(theme.MenuRowHeight))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.rowsTag, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok || e.Kind != pointer.Scroll || n == 0 {
			continue
		}
		f.scrollRest += e.Scroll.Y / rowH
		rows := int(f.scrollRest)
		f.scrollRest -= float32(rows)
		f.scroll = min(max(f.scroll+rows, 0), max(n-findVisibleRows, 0))
		f.selected = min(max(f.selected, f.scroll), f.scroll+findVisibleRows-1)
	}
	f.scroll = kit.ScrollToShow(f.scroll, f.selected, findVisibleRows, n)
	wt, _ := u.DockWorktree()
	sp, _ := u.DockSpace()
	u.Overlay(gtx, layout.N, 90, 980, "popup:find-in-files", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		count := ""
		switch {
		case f.err != "":
			count = f.err
		case f.searching() && f.live() == 0:
			count = "Searching…"
		case f.running:
			count = fmt.Sprintf("%d matches so far…", len(f.results))
		case f.lastQ.Text != "" && f.runID != 0:
			count = fmt.Sprintf("%d matches in %d files", f.stats.Matches, f.stats.Files)
			if f.stats.Truncated {
				count += " · more not shown"
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 40, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Find in Files").Layout),
							kit.Hspace(theme.Pad),
							layout.Rigid(kit.LabelledBox("find-in-files:count", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, count).Layout)),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "File mask:").Layout),
							kit.Hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Max.X = gtx.Dp(200)
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return u.ComboBox("find-mask", &f.Mask, "*.go, !*_test.go")(gtx)
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Search, theme.IconInline, theme.TextDim)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, u.Area("field:find-in-files", func(gtx layout.Context) layout.Dimensions {
							es := u.Editor(&f.Query, "Search")
							es.Font = theme.FontMono
							return es.Layout(gtx)
						})),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.findToggle(gtx, &f.matchCase, "find-in-files:case", "Cc", keymap.Spell("Match case (⌥C)"), f.caseOn)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.findToggle(gtx, &f.words, "find-in-files:words", "W", keymap.Spell("Words (⌥W)"), f.wordsOn)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.findToggle(gtx, &f.regex, "find-in-files:regex", ".*", keymap.Spell("Regex (⌥X)"), f.regexOn)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Chip(gtx, &f.scopeThis, "find-in-files:scope-this", "In "+wt.DisplayName(), !f.allWorktrees)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Chip(gtx, &f.scopeAll, "find-in-files:scope-all", "All worktrees of "+sp.Name, f.allWorktrees)
						}),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(theme.MenuRowHeight) * findVisibleRows
				if n == 0 {
					msg := "type to search"
					switch {
					case f.searching():
						msg = "Searching…"
					case strings.TrimSpace(f.lastQ.Text) != "" && f.runID != 0:
						msg = "nothing found"
					}
					return layout.Inset{Left: 14, Top: 10}.Layout(gtx, kit.LabelledBox("find-in-files:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
				}
				children := []layout.FlexChild{}
				for i := f.scroll; i < min(f.scroll+findVisibleRows, n); i++ {
					children = append(children, layout.Rigid(u.findRow(f, i)))
				}
				macro := op.Record(gtx.Ops)
				dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				rows := macro.Stop()
				stack := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
				event.Op(gtx.Ops, &f.rowsTag)
				if f.Stale {
					fade := paint.PushOpacity(gtx.Ops, findStaleOpacity)
					rows.Add(gtx.Ops)
					fade.Pop()
				} else {
					rows.Add(gtx.Ops)
				}
				stack.Pop()
				return dims
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n == 0 {
					return layout.Dimensions{}
				}
				return u.findPreview(gtx, f.results[f.selected])
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keymap.Spell("↑↓ move · ↩ opens · ⌘↩ opens the results in a panel · Esc closes")).Layout),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &f.toPanel, "find-in-files:to-panel", "Open in Find Panel", false)
						}),
					)
				})
			}),
		)
	})
}

func (u *FindView) findToggle(gtx layout.Context, c *widget.Clickable, id, glyph, tip string, on bool) layout.Dimensions {
	return u.Tipped(gtx, "tip:"+id, tip, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(fmt.Sprintf("%s:%t", id, on), func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					switch {
					case on:
						kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(3))
					case c.Hovered():
						kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(3))
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					colour := theme.TextDim
					if on {
						colour = theme.Accent
					}
					return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, colour, glyph).Layout)
				},
			)
		}))
	})
}

func (u *FindView) findRow(f *FindState, i int) layout.Widget {
	m := f.results[i]
	return func(gtx layout.Context) layout.Dimensions {
		return u.ClickRow(gtx, &f.clicks[i], fmt.Sprintf("find-in-files:%s:%d", m.Path, m.Line), i == f.selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.matchLine(gtx, m)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%s %d", m.Path, m.Line)).Layout),
				)
			})
		})
	}
}

func (u *FindView) matchLine(gtx layout.Context, m grep.Match) layout.Dimensions {
	text := strings.TrimLeft(m.Text, " \t")
	cut := len([]rune(m.Text)) - len([]rune(text))
	const maxLen = 160
	runes := []rune(text)
	if len(runes) > maxLen {
		runes = append(runes[:maxLen], '…')
		text = string(runes)
	}
	pieces := []layout.FlexChild{}
	pos := 0
	for _, sp := range m.Spans {
		s, e := sp[0]-cut, sp[1]-cut
		if s < pos || s >= len(runes) {
			continue
		}
		e = min(e, len(runes))
		if s > pos {
			pieces = append(pieces, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, string(runes[pos:s])).Layout))
		}
		lit := string(runes[s:e])
		pieces = append(pieces, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.DiffAddWord, gtx.Dp(2))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, lit).Layout)
		}))
		pos = e
	}
	if pos < len(runes) {
		pieces = append(pieces, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, string(runes[pos:])).Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, pieces...)
}

func (u *FindView) findPreview(gtx layout.Context, m grep.Match) layout.Dimensions {
	wt, ok := u.DockWorktree()
	if !ok || u.EditorSrc() == nil {
		return layout.Dimensions{}
	}
	p := m.Path
	if u.Find.allWorktrees {
		sp, _ := u.DockSpace()
		for _, w := range sp.Worktrees {
			if strings.HasPrefix(p, w.DisplayName()+"/") {
				wt, p = w, strings.TrimPrefix(p, w.DisplayName()+"/")
				break
			}
		}
	}
	text, _, state, _ := u.EditorSrc().ReadFile(wt.ID, p)
	if overlay := u.FindOverlay(wt.ID); overlay[p] != "" {
		text, state = overlay[p], core.FileReady
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, path.Base(p)).Layout),
					kit.Hspace(theme.Pad),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, path.Dir(p)).Layout),
				)
			})
		}),
	}
	if state != core.FileReady {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Bottom: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "reading…").Layout)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	lines := strings.Split(text, "\n")
	from, to := max(m.Line-3, 1), min(m.Line+2, len(lines))
	for i := from; i <= to; i++ {
		line := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			bg := theme.Bg
			if line == m.Line {
				bg = theme.Hover
			}
			return kit.Hbar(gtx, 20, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(40)
							return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(line)).Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if line == m.Line {
								return u.matchLine(gtx, grep.Match{Text: lines[line-1], Spans: m.Spans})
							}
							return u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, strings.ReplaceAll(lines[line-1], "\t", "    ")).Layout(gtx)
						}),
					)
				})
			})
		}))
	}
	children = append(children, kit.Vspace(4))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const findPanelHeight = 260

func (u *FindView) LayoutFindPanel(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	pn := &u.Find.Panel
	if !pn.Open || pn.Wt != wt.ID {
		return layout.Dimensions{}
	}
	if pn.runID != 0 && u.SearchSrc != nil {
		matches, stats, running, _ := u.SearchSrc.SearchResults(pn.runID)
		pn.Results, pn.Stats, pn.running = matches, stats, running
		if !running {
			pn.runID = 0
		} else {
			u.WakeAt(gtx.Now.Add(50 * time.Millisecond))
		}
	}
	if pn.close.Clicked(gtx) {
		pn.Open = false
		return layout.Dimensions{}
	}
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(findPanelHeight), gtx.Dp(findPanelHeight)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, 28, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					title := fmt.Sprintf("Find: %s · %d matches in %d files", pn.Query, pn.Stats.Matches, pn.Stats.Files)
					if pn.Usages {
						title = fmt.Sprintf("%s · %d in %d files", strings.ToUpper(pn.Query[:1])+pn.Query[1:], pn.Stats.Matches, pn.Stats.Files)
					}
					if pn.running {
						title = fmt.Sprintf("Find: %s · %d matches so far…", pn.Query, len(pn.Results))
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.LabelledBox("find-panel:title", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout)),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &pn.close, "find-panel:close", u.Icons().Close, false, 22)
						}),
					)
				})
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			kit.Fill(gtx, theme.Bg)
			return u.layoutFindResults(gtx, pn, "find-panel")
		}),
	)
}

type findGroup struct {
	path    string
	matches []grep.Match
}

func groupMatches(results []grep.Match) []findGroup {
	byPath := map[string]*findGroup{}
	var order []string
	for _, m := range results {
		g, ok := byPath[m.Path]
		if !ok {
			g = &findGroup{path: m.Path}
			byPath[m.Path] = g
			order = append(order, m.Path)
		}
		g.matches = append(g.matches, m)
	}
	sort.Strings(order)
	out := make([]findGroup, 0, len(order))
	for _, p := range order {
		out = append(out, *byPath[p])
	}
	return out
}

func (u *FindView) layoutFindResults(gtx layout.Context, pn *FindPanel, prefix string) layout.Dimensions {
	groups := groupMatches(pn.Results)
	if pn.clicks == nil {
		pn.clicks = map[string]*widget.Clickable{}
	}
	if pn.Folded == nil {
		pn.Folded = map[string]bool{}
	}
	click := func(id string) *widget.Clickable {
		c, ok := pn.clicks[id]
		if !ok {
			c = &widget.Clickable{}
			pn.clicks[id] = c
		}
		return c
	}
	type row struct {
		group *findGroup
		match *grep.Match
	}
	var rows []row
	for i := range groups {
		g := &groups[i]
		rows = append(rows, row{group: g})
		if pn.Folded[g.path] {
			continue
		}
		for j := range g.matches {
			rows = append(rows, row{group: g, match: &g.matches[j]})
		}
	}
	if len(rows) == 0 {
		msg := "nothing found"
		if pn.running {
			msg = "searching…"
		}
		return layout.Inset{Left: 14, Top: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout)
	}
	pn.list.Axis = layout.Vertical
	return kit.LayoutList(gtx, &pn.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.match == nil {
			c := click("g:" + r.group.path)
			if c.Clicked(gtx) {
				pn.Folded[r.group.path] = !pn.Folded[r.group.path]
			}
			return u.ClickRow(gtx, c, prefix+":file:"+r.group.path, false, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ic := u.Icons().Expanded
					if pn.Folded[r.group.path] {
						ic = u.Icons().Collapsed
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.FileIcon(prefix+":"+r.group.path, r.group.path, theme.IconInline)),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, path.Base(r.group.path)).Layout),
						kit.Hspace(theme.Pad),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, path.Dir(r.group.path)).Layout),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kit.Plural(len(r.group.matches), "match", "matches")).Layout),
					)
				})
			})
		}
		m := *r.match
		c := click(fmt.Sprintf("m:%s:%d:%d", m.Path, m.Line, m.Col))
		if c.Clicked(gtx) {
			u.findOpen(m, false)
		}
		return u.ClickRow(gtx, c, fmt.Sprintf("%s:%s:%d", prefix, m.Path, m.Line), false, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.Indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(44)
						return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(m.Line)).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.matchLine(gtx, m) }),
				)
			})
		})
	})
}

func (u *FindView) LayoutFindWindow(gtx layout.Context) layout.Dimensions {
	f := &u.Find
	if !f.focused {
		f.focused = true
		gtx.Execute(key.FocusCmd{Tag: &f.Query})
	}
	u.tickFind(gtx, f)
	f.Panel.Results, f.Panel.Stats, f.Panel.running, f.Panel.Query = f.results, f.stats, f.running || f.searching(), f.Query.Text()
	wt, _ := u.DockWorktree()
	f.Panel.Wt = wt.ID
	var chord FindOptions
	for {
		ev, ok := gtx.Event(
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
		case "C":
			chord.MatchCase = !chord.MatchCase
		case "W":
			chord.Words = !chord.Words
		case "X":
			chord.Regex = !chord.Regex
		}
	}
	for {
		ev, ok := f.Query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok {
			f.typedAt = gtx.Now
		}
	}
	f.toggleByChord(gtx, chord)
	if f.matchCase.Clicked(gtx) {
		f.caseOn = !f.caseOn
	}
	if f.words.Clicked(gtx) {
		f.wordsOn = !f.wordsOn
	}
	if f.regex.Clicked(gtx) {
		f.regexOn = !f.regexOn
	}
	noToolbar := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
	return u.ToolWindow(gtx, "Find in Files", uiview.AreaFind, noToolbar, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if gtx.Source.Focused(&f.Query) {
						border = theme.Accent
					}
					return u.InputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						u.TextField(&f.Query, uiview.AreaFind)
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								es := u.Editor(&f.Query, "Search")
								es.Font, es.TextSize = theme.FontMono, theme.TextSizeMono
								return u.Area("field:find-window", es.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.findToggle(gtx, &f.matchCase, "find-window:case", "Cc", keymap.Spell("Match case (⌥C)"), f.caseOn)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.findToggle(gtx, &f.words, "find-window:words", "W", keymap.Spell("Words (⌥W)"), f.wordsOn)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.findToggle(gtx, &f.regex, "find-window:regex", ".*", keymap.Spell("Regex (⌥X)"), f.regexOn)
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				count := ""
				switch {
				case f.searching() && f.live() == 0:
					count = "Searching…"
				case f.running:
					count = fmt.Sprintf("%d results so far…", len(f.results))
				case f.runID != 0:
					count = fmt.Sprintf("%d results in %d files", f.stats.Matches, f.stats.Files)
				}
				if count == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, kit.LabelledBox("find-window:count", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout))
			}),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				kit.Fill(gtx, theme.Bg)
				if f.Stale {
					defer paint.PushOpacity(gtx.Ops, findStaleOpacity).Pop()
				}
				return u.layoutFindResults(gtx, &f.Panel, "find-window")
			}),
		)
	})
}
