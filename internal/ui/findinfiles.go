package ui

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

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type SearchSource interface {
	StartSearch(wts []core.ID, q grep.Query, overlay map[string]string) int
	SearchResults(id int) (matches []grep.Match, stats grep.Stats, running bool, errMsg string)
	CancelSearch(id int)
}

func (u *UI) SetSearchSource(s SearchSource) { u.searchSrc = s }

const findDebounce = 150 * time.Millisecond

const findVisibleRows = 8

const findStaleOpacity = 0.45

type findState struct {
	query                    widget.Editor
	typedAt                  time.Time
	mask                     combo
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
	stale    bool
	stats    grep.Stats
	running  bool
	err      string
	selected int
	scroll   int
	clicks   []widget.Clickable
	toPanel  widget.Clickable
	panel    findPanel
}

type findPanel struct {
	open    bool
	wt      core.ID
	query   string
	results []grep.Match
	running bool
	stats   grep.Stats
	folded  map[string]bool
	clicks  map[string]*widget.Clickable
	close   widget.Clickable
	list    widget.List
	runID   int
	usages  bool
}

func (f *findState) findQuery() grep.Query {
	return grep.Query{Text: f.query.Text(), Regex: f.regexOn, CaseSensitive: f.caseOn, WholeWord: f.wordsOn, Mask: strings.TrimSpace(f.mask.ed.Text())}
}

func (u *UI) openFindInFiles() {
	f := &u.find
	if f.query.Text() == "" || !f.query.SingleLine {
		f.query.SingleLine, f.query.Submit = true, true
		f.mask.ed.SingleLine = true
		f.caseOn, f.wordsOn, f.regexOn = u.state.Settings.FindCase, u.state.Settings.FindWords, u.state.Settings.FindRegex
	}
	if st, _, ok := u.activeEditor(); ok && st.buf != nil {
		if s := st.sels[min(st.primary, len(st.sels)-1)]; !s.Range().Empty() && s.Range().Start.Line == s.Range().End.Line {
			setEditorText(&f.query, st.buf.Slice(s.Range()))
		}
	}
	f.selected, f.scroll = 0, 0
	if u.state.Settings.Editor.FindPanel {
		u.showToolWindow(twFind)
		u.focusArea = areaFind
		u.find.focused = false
		return
	}
	u.popup = popupState{kind: popupFindInFiles}
	f.focused = false
	f.due = time.Time{}
	if f.query.Text() != "" {
		f.due = time.Now()
	}
}

func (u *UI) findWorktrees() []core.ID {
	wt, ok := u.dockWorktree()
	if !ok {
		return nil
	}
	if !u.find.allWorktrees {
		return []core.ID{wt.ID}
	}
	sp, _ := u.dockSpace()
	var out []core.ID
	for _, w := range sp.Worktrees {
		out = append(out, w.ID)
	}
	return out
}

func (u *UI) findOverlay(wt core.ID) map[string]string {
	out := map[string]string{}
	for _, st := range u.code.states {
		if st.wt == wt && st.buf != nil && st.dirty() {
			out[st.path] = st.buf.Text()
		}
	}
	if st := u.diff.edit.st; st != nil && st.wt == wt && st.dirty() {
		out[st.path] = st.buf.Text()
	}
	return out
}

const findMaskOptions = 12

func (u *UI) syncMaskOptions(f *findState) {
	wt, ok := u.dockWorktree()
	if !ok || u.editorSrc == nil {
		return
	}
	paths, version, ok := u.editorSrc.FileList(wt.ID)
	if !ok || (f.mask.options != nil && f.maskWT == wt.ID && f.maskVersion == version) {
		return
	}
	f.maskWT, f.maskVersion = wt.ID, version
	f.mask.options = grep.SuggestMasks(paths, findMaskOptions)
}

func (f *findState) toggleByChord(gtx layout.Context, chord findOptions) {
	chord = settleOptionChords(gtx, &f.query, f.typedAt, chord)
	f.caseOn, f.wordsOn, f.regexOn = f.caseOn != chord.matchCase, f.wordsOn != chord.words, f.regexOn != chord.regex
}

func (u *UI) tickFind(gtx layout.Context, f *findState) {
	if u.searchSrc == nil {
		return
	}
	wts := u.findWorktrees()
	key := fmt.Sprint(wts)
	q := f.findQuery()
	if q != f.lastQ || key != f.lastWTs {
		f.lastQ, f.lastWTs = q, key
		f.due = gtx.Now.Add(findDebounce)
		f.stats, f.err, f.running = grep.Stats{}, "", false
		f.stale = len(f.results) > 0
		if strings.TrimSpace(q.Text) == "" {
			f.dropResults()
		}
		if f.runID != 0 {
			u.searchSrc.CancelSearch(f.runID)
			f.runID = 0
		}
	}
	if !f.due.IsZero() {
		if gtx.Now.Before(f.due) {
			u.wakeAt(f.due)
			return
		}
		f.due = time.Time{}
		if strings.TrimSpace(q.Text) == "" || len(wts) == 0 {
			f.dropResults()
			return
		}
		overlay := map[string]string{}
		for _, wt := range wts {
			for p, t := range u.findOverlay(wt) {
				overlay[p] = t
			}
		}
		f.runID = u.searchSrc.StartSearch(wts, q, overlay)
		f.running = true
	}
	if f.runID != 0 {
		matches, stats, running, errMsg := u.searchSrc.SearchResults(f.runID)
		if f.stale && running && len(matches) == 0 && errMsg == "" {
			f.running = true
		} else {
			if f.stale {
				f.dropResults()
			}
			f.results, f.stats, f.running, f.err = matches, stats, running, errMsg
		}
		if running {
			u.wakeAt(gtx.Now.Add(50 * time.Millisecond))
		}
	}
}

func (f *findState) dropResults() {
	f.results, f.stale = nil, false
	f.selected, f.scroll = 0, 0
}

func (f *findState) searching() bool {
	return strings.TrimSpace(f.lastQ.Text) != "" && f.err == "" && (!f.due.IsZero() || f.running)
}

func (f *findState) live() int {
	if f.stale {
		return 0
	}
	return len(f.results)
}

func (u *UI) findOpen(m grep.Match, pin bool) {
	wt, ok := u.dockWorktree()
	if !ok {
		return
	}
	p := m.Path
	target := wt.ID
	if u.find.allWorktrees {
		sp, _ := u.dockSpace()
		for _, w := range sp.Worktrees {
			if strings.HasPrefix(p, w.DisplayName()+"/") {
				target, p = w.ID, strings.TrimPrefix(p, w.DisplayName()+"/")
				break
			}
		}
	}
	u.sink.Push(core.OpenFile{WorktreeID: target, Path: p, Line: m.Line, Col: m.Col, Pin: pin})
	u.focusArea = areaPane
	u.refocus = true
}

func (u *UI) moveResultsToPanel() {
	f := &u.find
	wt, _ := u.dockWorktree()
	f.panel = findPanel{open: true, wt: wt.ID, query: f.query.Text(), results: append([]grep.Match(nil), f.results[:f.live()]...), running: f.running, stats: f.stats, runID: f.runID, folded: map[string]bool{}}
	u.popup = popupState{}
	u.focusArea = areaPane
	u.refocus = true
}

func (u *UI) layoutFindInFiles(gtx layout.Context) {
	p := &u.popup
	f := &u.find
	if !f.focused {
		f.focused = true
		gtx.Execute(key.FocusCmd{Tag: &f.query})
	}
	u.syncMaskOptions(f)
	f.mask.update(gtx)
	n := f.live()
	var chord findOptions
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.query, Name: key.NameUpArrow},
			key.Filter{Focus: &f.query, Name: key.NameDownArrow},
			key.Filter{Focus: &f.query, Name: key.NameReturn, Optional: key.ModCommand},
			key.Filter{Focus: &f.query, Name: key.NameEscape},
			key.Filter{Focus: &f.mask.ed, Name: key.NameEscape},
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
		case key.NameEscape:
			if f.mask.closeCombo() {
				continue
			}
			if f.runID != 0 && u.searchSrc != nil {
				u.searchSrc.CancelSearch(f.runID)
			}
			u.escape()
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
			if e.Modifiers.Contain(key.ModCommand) {
				u.moveResultsToPanel()
				return
			}
			if n > 0 {
				m := f.results[f.selected]
				u.popup = popupState{}
				u.findOpen(m, false)
				return
			}
		case "C":
			chord.matchCase = !chord.matchCase
		case "W":
			chord.words = !chord.words
		case "X":
			chord.regex = !chord.regex
		}
	}
	for {
		ev, ok := f.query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			f.typedAt = gtx.Now
		case widget.SubmitEvent:
			if n > 0 {
				m := f.results[f.selected]
				u.popup = popupState{}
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
		if f.clicks[i].Clicked(gtx) && !f.stale {
			m := f.results[i]
			u.popup = popupState{}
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
	f.scroll = scrollToShow(f.scroll, f.selected, findVisibleRows, n)
	wt, _ := u.dockWorktree()
	sp, _ := u.dockSpace()
	u.overlay(gtx, layout.N, 90, 980, "popup:find-in-files", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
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
				return hbar(gtx, 40, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Find in Files").Layout),
							hspace(theme.Pad),
							layout.Rigid(labelledBox("find-in-files:count", u.label(theme.FontUI, theme.TextSize, theme.TextDim, count).Layout)),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "File mask:").Layout),
							hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Max.X = gtx.Dp(200)
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return u.comboBox("find-mask", &f.mask, "*.go, !*_test.go")(gtx)
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.search, theme.IconInline, theme.TextDim)
						}),
						hspace(theme.Pad),
						layout.Flexed(1, u.area("field:find-in-files", func(gtx layout.Context) layout.Dimensions {
							es := u.editor(&f.query, "Search")
							es.Font = theme.FontMono
							return es.Layout(gtx)
						})),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.findToggle(gtx, &f.matchCase, "find-in-files:case", "Cc", "Match case (⌥C)", f.caseOn)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.findToggle(gtx, &f.words, "find-in-files:words", "W", "Words (⌥W)", f.wordsOn)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.findToggle(gtx, &f.regex, "find-in-files:regex", ".*", "Regex (⌥X)", f.regexOn)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.chip(gtx, &f.scopeThis, "find-in-files:scope-this", "In "+wt.DisplayName(), !f.allWorktrees)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.chip(gtx, &f.scopeAll, "find-in-files:scope-all", "All worktrees of "+sp.Name, f.allWorktrees)
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.BorderLight)),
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
					return layout.Inset{Left: 14, Top: 10}.Layout(gtx, labelledBox("find-in-files:empty", u.label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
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
				if f.stale {
					fade := paint.PushOpacity(gtx.Ops, findStaleOpacity)
					rows.Add(gtx.Ops)
					fade.Pop()
				} else {
					rows.Add(gtx.Ops)
				}
				stack.Pop()
				return dims
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n == 0 {
					return layout.Dimensions{}
				}
				return u.findPreview(gtx, f.results[f.selected])
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↑↓ move · ↩ opens · ⌘↩ opens the results in a panel · Esc closes").Layout),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &f.toPanel, "find-in-files:to-panel", "Open in Find Panel", false)
						}),
					)
				})
			}),
		)
	})
}

func (u *UI) findToggle(gtx layout.Context, c *widget.Clickable, id, glyph, tip string, on bool) layout.Dimensions {
	return u.tipped(gtx, "tip:"+id, tip, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(fmt.Sprintf("%s:%t", id, on), func(gtx layout.Context) layout.Dimensions {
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
					return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, colour, glyph).Layout)
				},
			)
		}))
	})
}

func (u *UI) findRow(f *findState, i int) layout.Widget {
	m := f.results[i]
	return func(gtx layout.Context) layout.Dimensions {
		return u.clickRow(gtx, &f.clicks[i], fmt.Sprintf("find-in-files:%s:%d", m.Path, m.Line), i == f.selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.matchLine(gtx, m)
					}),
					hspace(theme.Pad),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%s %d", m.Path, m.Line)).Layout),
				)
			})
		})
	}
}

func (u *UI) matchLine(gtx layout.Context, m grep.Match) layout.Dimensions {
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
			pieces = append(pieces, layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, theme.Text, string(runes[pos:s])).Layout))
		}
		lit := string(runes[s:e])
		pieces = append(pieces, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRoundRect(gtx, gtx.Constraints.Min, theme.DiffAddWord, gtx.Dp(2))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				u.label(theme.FontMono, theme.TextSizeMono, theme.Text, lit).Layout)
		}))
		pos = e
	}
	if pos < len(runes) {
		pieces = append(pieces, layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, theme.Text, string(runes[pos:])).Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, pieces...)
}

func (u *UI) findPreview(gtx layout.Context, m grep.Match) layout.Dimensions {
	wt, ok := u.dockWorktree()
	if !ok || u.editorSrc == nil {
		return layout.Dimensions{}
	}
	p := m.Path
	if u.find.allWorktrees {
		sp, _ := u.dockSpace()
		for _, w := range sp.Worktrees {
			if strings.HasPrefix(p, w.DisplayName()+"/") {
				wt, p = w, strings.TrimPrefix(p, w.DisplayName()+"/")
				break
			}
		}
	}
	text, _, state, _ := u.editorSrc.ReadFile(wt.ID, p)
	if overlay := u.findOverlay(wt.ID); overlay[p] != "" {
		text, state = overlay[p], core.FileReady
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, path.Base(p)).Layout),
					hspace(theme.Pad),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, path.Dir(p)).Layout),
				)
			})
		}),
	}
	if state != core.FileReady {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Bottom: 8}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "reading…").Layout)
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
			return hbar(gtx, 20, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(40)
							return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(line)).Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if line == m.Line {
								return u.matchLine(gtx, grep.Match{Text: lines[line-1], Spans: m.Spans})
							}
							return u.label(theme.FontMono, theme.TextSizeMono, theme.Text, strings.ReplaceAll(lines[line-1], "\t", "    ")).Layout(gtx)
						}),
					)
				})
			})
		}))
	}
	children = append(children, vspace(4))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const findPanelHeight = 260

func (u *UI) layoutFindPanel(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	pn := &u.find.panel
	if !pn.open || pn.wt != wt.ID {
		return layout.Dimensions{}
	}
	if pn.runID != 0 && u.searchSrc != nil {
		matches, stats, running, _ := u.searchSrc.SearchResults(pn.runID)
		pn.results, pn.stats, pn.running = matches, stats, running
		if !running {
			pn.runID = 0
		} else {
			u.wakeAt(gtx.Now.Add(50 * time.Millisecond))
		}
	}
	if pn.close.Clicked(gtx) {
		pn.open = false
		return layout.Dimensions{}
	}
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(findPanelHeight), gtx.Dp(findPanelHeight)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hbar(gtx, 28, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					title := fmt.Sprintf("Find: %s · %d matches in %d files", pn.query, pn.stats.Matches, pn.stats.Files)
					if pn.usages {
						title = fmt.Sprintf("%s · %d in %d files", strings.ToUpper(pn.query[:1])+pn.query[1:], pn.stats.Matches, pn.stats.Files)
					}
					if pn.running {
						title = fmt.Sprintf("Find: %s · %d matches so far…", pn.query, len(pn.results))
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(labelledBox("find-panel:title", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout)),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &pn.close, "find-panel:close", u.icons.close, false, 22)
						}),
					)
				})
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill(gtx, theme.Bg)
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

func (u *UI) layoutFindResults(gtx layout.Context, pn *findPanel, prefix string) layout.Dimensions {
	groups := groupMatches(pn.results)
	if pn.clicks == nil {
		pn.clicks = map[string]*widget.Clickable{}
	}
	if pn.folded == nil {
		pn.folded = map[string]bool{}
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
		if pn.folded[g.path] {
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
		return layout.Inset{Left: 14, Top: 10}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout)
	}
	pn.list.Axis = layout.Vertical
	return layoutList(gtx, &pn.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.match == nil {
			c := click("g:" + r.group.path)
			if c.Clicked(gtx) {
				pn.folded[r.group.path] = !pn.folded[r.group.path]
			}
			return u.clickRow(gtx, c, prefix+":file:"+r.group.path, false, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ic := u.icons.expanded
					if pn.folded[r.group.path] {
						ic = u.icons.collapsed
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(u.fileIcon(prefix+":"+r.group.path, r.group.path, theme.IconInline)),
						hspace(theme.PadSmall),
						layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, theme.Text, path.Base(r.group.path)).Layout),
						hspace(theme.Pad),
						layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, path.Dir(r.group.path)).Layout),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, plural(len(r.group.matches), "match", "matches")).Layout),
					)
				})
			})
		}
		m := *r.match
		c := click(fmt.Sprintf("m:%s:%d:%d", m.Path, m.Line, m.Col))
		if c.Clicked(gtx) {
			u.findOpen(m, false)
		}
		return u.clickRow(gtx, c, fmt.Sprintf("%s:%s:%d", prefix, m.Path, m.Line), false, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.Indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(44)
						return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(m.Line)).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.matchLine(gtx, m) }),
				)
			})
		})
	})
}

func (u *UI) layoutFindWindow(gtx layout.Context) layout.Dimensions {
	f := &u.find
	if !f.focused {
		f.focused = true
		gtx.Execute(key.FocusCmd{Tag: &f.query})
	}
	u.tickFind(gtx, f)
	f.panel.results, f.panel.stats, f.panel.running, f.panel.query = f.results, f.stats, f.running || f.searching(), f.query.Text()
	wt, _ := u.dockWorktree()
	f.panel.wt = wt.ID
	var chord findOptions
	for {
		ev, ok := gtx.Event(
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
		case "C":
			chord.matchCase = !chord.matchCase
		case "W":
			chord.words = !chord.words
		case "X":
			chord.regex = !chord.regex
		}
	}
	for {
		ev, ok := f.query.Update(gtx)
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
	return u.toolWindow(gtx, "Find in Files", areaFind, noToolbar, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if gtx.Source.Focused(&f.query) {
						border = theme.Accent
					}
					return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						u.textField(&f.query, areaFind)
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								es := u.editor(&f.query, "Search")
								es.Font, es.TextSize = theme.FontMono, theme.TextSizeMono
								return u.area("field:find-window", es.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.findToggle(gtx, &f.matchCase, "find-window:case", "Cc", "Match case (⌥C)", f.caseOn)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.findToggle(gtx, &f.words, "find-window:words", "W", "Words (⌥W)", f.wordsOn)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.findToggle(gtx, &f.regex, "find-window:regex", ".*", "Regex (⌥X)", f.regexOn)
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
				return layout.Inset{Left: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, labelledBox("find-window:count", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout))
			}),
			layout.Rigid(hline(theme.Border)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				fill(gtx, theme.Bg)
				if f.stale {
					defer paint.PushOpacity(gtx.Ops, findStaleOpacity).Pop()
				}
				return u.layoutFindResults(gtx, &f.panel, "find-window")
			}),
		)
	})
}
