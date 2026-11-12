package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type LangSource interface {
	LangStatus(wt core.ID, path string) lang.Status
	InstallServer(langID string)
	DeclineServer(langID string)
	UseOutdated(langID string)
	RestartServer(wt core.ID, path string)
	StopServer(wt core.ID, path string)
	OpenDocument(wt core.ID, path, text string)
	ChangeDocument(wt core.ID, path, text string)
	SavedDocument(wt core.ID, path string)
	CloseDocument(wt core.ID, path string)
	Navigate(kind lang.Kind, wt core.ID, path string, line, col int) int
	NavResult(id int) (locs []lang.Location, done bool, errMsg string)
	Symbols(query string) int
	SymbolResult(id int) ([]lang.Location, bool)
	SelectionLadder(wt core.ID, path string, version uint64, line, col int) (lang.Ladder, bool)
	SemanticSpans(wt core.ID, path string, version uint64) ([][]highlight.Span, bool)
	Arrows(wt core.ID, path string, version uint64) (map[int]lang.Arrow, bool)
}

func (u *UI) SetLangSource(s LangSource) { u.langSrc = s }

const docChangeDebounce = 150 * time.Millisecond

type navRequest struct {
	id      int
	sent    bool
	kind    lang.Kind
	from    buffer.Pos
	at      buffer.Pos
	version uint64
	word    string
	inFile  bool
}

func (st *editorState) navText() string {
	if st.nav == nil || st.navMovedOn() {
		return ""
	}
	switch st.nav.kind {
	case lang.Definition:
		return "Finding declaration…"
	case lang.TypeDefinition:
		return "Finding type declaration…"
	case lang.Implementation:
		return "Finding implementations…"
	case lang.References:
		return "Finding usages…"
	}
	return "Finding…"
}

func (u *UI) langStatus(st *editorState) lang.Status {
	if u.langSrc == nil || st.path == "" {
		return lang.Status{State: "none", Language: highlight.Language(st.path)}
	}
	return u.langSrc.LangStatus(st.wt, st.path)
}

func langText(s lang.Status) string {
	if s.Server == "" {
		return ""
	}
	name := s.Server
	if s.Version != "" {
		name += " " + s.Version
	}
	switch s.State {
	case "ready":
		return name + " · ready"
	case "loading":
		if s.Detail != "" {
			return name + " · " + s.Detail
		}
		return name + " · loading…"
	case "starting":
		return name + " · starting…"
	case "installing":
		return name + " · installing…"
	case "locating":
		return s.Server + " · looking…"
	case "missing":
		return s.Server + " · not installed"
	case "off":
		return s.Server + " · off in Settings"
	case "outdated":
		return name + " · outdated"
	case "failed":
		return name + " · failed"
	}
	return name + " · off"
}

func (v *editorPane) openDocument(u *UI, st *editorState) {
	if u.langSrc == nil || st.buf == nil || st.docOpen {
		return
	}
	st.docOpen = true
	u.langSrc.OpenDocument(st.wt, st.path, st.buf.Text())
	st.docVersion = st.buf.Version()
}

func (v *editorPane) syncDocument(u *UI, st *editorState, gtx layout.Context) {
	if u.langSrc == nil || st.buf == nil || !st.docOpen || st.docVersion == st.buf.Version() {
		return
	}
	due := st.lastEdit.Add(docChangeDebounce)
	if gtx.Now.Before(due) {
		u.wakeAt(due)
		return
	}
	st.docVersion = st.buf.Version()
	u.langSrc.ChangeDocument(st.wt, st.path, st.buf.Text())
}

func (v *editorPane) closeDocument(u *UI, st *editorState) {
	if u.langSrc == nil || !st.docOpen {
		return
	}
	st.docOpen = false
	u.langSrc.CloseDocument(st.wt, st.path)
}

func (v *editorPane) layoutLangStrips(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	s := u.langStatus(st)
	l := lang.ForPath(st.path)
	switch s.State {
	case "missing":
		if s.Detail == "declined" {
			return layout.Dimensions{}
		}
		text := fmt.Sprintf("Navigation for %s needs %s %s", s.Language, s.Server, s.Pinned)
		if s.Install != "" {
			text += " · " + s.Install
		}
		if s.Detail != "" {
			text = fmt.Sprintf("Navigation for %s needs %s: %s", s.Language, s.Server, s.Detail)
		}
		return u.stripBar(gtx, "editor:lsp-install", theme.Accent, text, []stripAction{
			{id: "editor:lsp-install-go", label: "Install", primary: true, do: func() { u.langSrc.InstallServer(l.ID) }},
			{id: "editor:lsp-install-no", label: "Not now", do: func() { u.langSrc.DeclineServer(l.ID) }},
		})
	case "outdated":
		text := fmt.Sprintf("%s %s on your PATH answers wrong on this module: %s", s.Server, s.Version, s.Detail)
		return u.stripBar(gtx, "editor:lsp-outdated", theme.StatusColor(core.Working), text, []stripAction{
			{id: "editor:lsp-update", label: "Update to " + s.Pinned, primary: true, do: func() { u.langSrc.InstallServer(l.ID) }},
			{id: "editor:lsp-keep", label: "Keep", do: func() { u.langSrc.UseOutdated(l.ID) }},
		})
	case "failed":
		return u.stripBar(gtx, "editor:lsp-failed", theme.Danger, s.Server+" stopped: "+s.Detail, []stripAction{
			{id: "editor:lsp-restart", label: "Restart", primary: true, do: func() { u.langSrc.RestartServer(st.wt, st.path) }},
		})
	}
	return layout.Dimensions{}
}

func (st *editorState) wordAt(p buffer.Pos) string {
	if st.buf == nil {
		return ""
	}
	r := st.buf.WordAt(p)
	if r.Empty() {
		return ""
	}
	return st.buf.Slice(r)
}

func (v *editorPane) navigate(u *UI, st *editorState, kind lang.Kind, at buffer.Pos, inFile bool) {
	if u.langSrc == nil || st.buf == nil || st.rev != "" {
		return
	}
	req := &navRequest{kind: kind, from: st.caret(), at: at, version: st.buf.Version(), word: st.wordAt(at), inFile: inFile}
	switch s := u.langStatus(st); s.State {
	case "ready", "loading":
		v.sendNav(u, st, req)
	case "starting", "locating", "installing":
	default:
		u.editorNotice("No language server", langText(s))
		return
	}
	st.nav = req
	u.wakeAt(time.Now().Add(30 * time.Millisecond))
}

func (v *editorPane) sendNav(u *UI, st *editorState, req *navRequest) {
	req.id = u.langSrc.Navigate(req.kind, st.wt, st.path, req.at.Line, req.at.Col)
	req.sent = true
}

func (st *editorState) dropNav() { st.nav = nil }

func (st *editorState) navMovedOn() bool {
	return st.buf == nil || st.caret() != st.nav.from || st.buf.Version() != st.nav.version
}

func (v *editorPane) pollNav(u *UI, st *editorState, wt core.Worktree, gtx layout.Context) {
	if st.nav == nil || u.langSrc == nil {
		return
	}
	if st.navMovedOn() {
		st.dropNav()
		return
	}
	if !st.nav.sent {
		switch s := u.langStatus(st); s.State {
		case "ready", "loading":
			v.sendNav(u, st, st.nav)
		case "starting", "locating", "installing":
			u.wakeAt(gtx.Now.Add(100 * time.Millisecond))
			return
		default:
			st.dropNav()
			u.editorNotice("No language server", langText(s))
			return
		}
	}
	locs, done, errMsg := u.langSrc.NavResult(st.nav.id)
	if !done {
		u.wakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	req := *st.nav
	st.nav = nil
	if errMsg != "" {
		u.editorNotice("Could not find the "+req.kind.String(), errMsg)
		return
	}
	if req.inFile {
		var kept []lang.Location
		for _, l := range locs {
			if l.WorktreeID == string(st.wt) && l.Path == st.path {
				kept = append(kept, l)
			}
		}
		locs = kept
	}
	if req.kind == lang.References {
		v.showUsages(u, st, wt, req, locs)
		return
	}
	switch len(locs) {
	case 0:
		u.editorNotice("No "+req.kind.String()+" found", "for "+req.word)
	case 1:
		if req.kind == lang.Definition && v.atLocation(st, locs[0], req.from) {
			v.navigate(u, st, lang.References, req.from, false)
			return
		}
		v.jumpTo(u, st, locs[0])
	default:
		u.openNavChooser(v, st, req, locs)
	}
}

func (v *editorPane) atLocation(st *editorState, l lang.Location, at buffer.Pos) bool {
	if l.Path != st.path || (l.WorktreeID != "" && l.WorktreeID != string(st.wt)) {
		return false
	}
	if l.Line-1 != at.Line {
		return false
	}
	if l.EndCol > l.Col && (at.Col < l.Col || at.Col > l.EndCol) {
		return false
	}
	return true
}

func (v *editorPane) jumpTo(u *UI, st *editorState, l lang.Location) {
	if !v.hosted && l.WorktreeID == string(st.wt) && l.Path == st.path && st.buf != nil {
		from := st.caret()
		st.setCaret(buffer.Pos{Line: l.Line - 1, Col: l.Col})
		st.pendingReveal, st.pendingCentre = true, true
		st.revealInDoc(l.Line)
		if tab := u.tabOfPane(st.paneID); tab != "" {
			u.sink.Push(core.NavJump{TabID: tab, FromLine: from.Line + 1, FromCol: from.Col, Line: l.Line, Col: l.Col})
		}
		return
	}
	if l.WorktreeID != "" {
		u.sink.Push(core.OpenFile{WorktreeID: core.ID(l.WorktreeID), Path: l.Path, Line: l.Line, Col: l.Col})
		return
	}
	u.sink.Push(core.OpenFile{WorktreeID: st.wt, Path: l.Path, Line: l.Line, Col: l.Col, Scratch: true, Pin: true})
}

func (v *editorPane) showUsages(u *UI, st *editorState, wt core.Worktree, req navRequest, locs []lang.Location) {
	if len(locs) == 0 {
		u.editorNotice("No usages found", "for "+req.word)
		return
	}
	if u.state.Settings.Editor.UsagesPopup {
		u.openNavChooser(v, st, req, locs)
		return
	}
	var matches []grep.Match
	for _, l := range locs {
		p := l.Path
		if l.WorktreeID != string(st.wt) && l.WorktreeID != "" {
			if w, ok := u.worktreeByID(core.ID(l.WorktreeID)); ok {
				p = w.DisplayName() + "/" + l.Path
			}
		}
		end := l.EndCol
		if l.EndLine != l.Line || end <= l.Col {
			end = l.Col + len([]rune(req.word))
		}
		matches = append(matches, grep.Match{Path: p, Line: l.Line, Col: l.Col, Text: l.Text, Spans: [][2]int{{l.Col, end}}})
	}
	files := map[string]bool{}
	for _, m := range matches {
		files[m.Path] = true
	}
	u.find.panel = findPanel{open: true, wt: wt.ID, query: "usages of " + req.word, results: matches, stats: grep.Stats{Matches: len(matches), Files: len(files)}, folded: map[string]bool{}, usages: true}
}

type navChooser struct {
	pane     core.ID
	host     *editorState
	code     *editorPane
	title    string
	locs     []lang.Location
	headings bool
}

func (u *UI) openNavChooser(v *editorPane, st *editorState, req navRequest, locs []lang.Location) {
	title := fmt.Sprintf("%ss of %s · %d", strings.ToUpper(req.kind.String()[:1])+req.kind.String()[1:], req.word, len(locs))
	if req.kind == lang.Definition {
		title = fmt.Sprintf("Declaration of %s · %d targets", req.word, len(locs))
	}
	c := &navChooser{pane: st.paneID, title: title, locs: locs}
	if v.hosted {
		c.host, c.code = st, v
	}
	u.popup = popupState{kind: popupNavChooser, nav: c}
}

func (u *UI) layoutNavChooser(gtx layout.Context) {
	p := &u.popup
	c := p.nav
	code := &u.code
	st, ok := u.code.states[c.pane]
	if c.host != nil {
		code, st, ok = c.code, c.host, true
	}
	if c == nil || !ok {
		u.escape()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	n := len(c.locs)
	pick := func() {
		if p.selected < 0 || p.selected >= n {
			return
		}
		l := c.locs[p.selected]
		u.popup = popupState{}
		code.jumpTo(u, st, l)
		u.focusArea = areaPane
		u.refocus = true
	}
	for {
		ev, ok := gtx.Event(digitFilters(&p.tag,
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameReturn, Optional: key.ModCommand},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(fieldDigit(e, "")); i >= 0 {
			p.selected = i
			pick()
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.escape()
			return
		case key.NameDownArrow:
			p.selected = (p.selected + 1) % n
		case key.NameUpArrow:
			p.selected = (p.selected - 1 + n) % n
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.clicks) < n {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range c.locs {
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			pick()
			return
		}
	}
	p.scroll = scrollToShow(p.scroll, p.selected, gotoFileRows, n)
	u.overlay(gtx, layout.N, 120, 640, "popup:nav", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(labelledBox("nav:title", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, c.title).Layout)),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↑↓ ↩ · Esc").Layout),
					)
				})
			}),
		}
		for i := p.scroll; i < min(p.scroll+gotoFileRows, n); i++ {
			children = append(children, layout.Rigid(u.navRow(c, i)))
		}
		children = append(children, vspace(6))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) navRow(c *navChooser, i int) layout.Widget {
	p := &u.popup
	l := c.locs[i]
	where := fmt.Sprintf("%s:%d", l.Path, l.Line)
	if l.WorktreeID != "" {
		if w, ok := u.worktreeByID(core.ID(l.WorktreeID)); ok && w.ID != u.state.ActiveWorktreeID {
			where = w.DisplayName() + " · " + where
		}
	}
	text := strings.TrimSpace(l.Text)
	if l.Name != "" {
		text = l.Name
		if l.Detail != "" {
			where = l.Detail + " · " + where
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.clickRow(gtx, &p.clicks[i], fmt.Sprintf("nav:%s:%d", l.Path, l.Line), i == p.selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					u.rowNumber(fmt.Sprintf("nav:%s:%d", l.Path, l.Line), p.rowKey(i)),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, theme.Text, text).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where).Layout),
				)
			})
		})
	}
}

func (u *UI) openSymbols() {
	st, _, ok := u.activeEditor()
	if !ok {
		return
	}
	headings := core.RendersPath(st.path) && st.buf != nil
	if u.langSrc == nil && !headings {
		return
	}
	u.popup = popupState{kind: popupSymbols, nav: &navChooser{pane: st.paneID, title: "Go to Symbol", headings: headings}}
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
}

func (u *UI) layoutSymbols(gtx layout.Context) {
	p := &u.popup
	c := p.nav
	st, ok := u.code.states[c.pane]
	if c == nil || !ok {
		u.escape()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	q := strings.TrimSpace(p.query.Text())
	if c.headings {
		if q != p.symQuery || c.locs == nil {
			p.symQuery = q
			c.locs = mdHeadings(st, q)
			p.selected, p.scroll = 0, 0
		}
	} else if q != p.symQuery {
		p.symQuery = q
		p.symDue = gtx.Now.Add(100 * time.Millisecond)
	}
	if !p.symDue.IsZero() {
		if gtx.Now.Before(p.symDue) {
			u.wakeAt(p.symDue)
		} else {
			p.symDue = time.Time{}
			if q != "" {
				p.symID = u.langSrc.Symbols(q)
			} else {
				c.locs, p.symID = nil, 0
			}
		}
	}
	if p.symID != 0 {
		locs, done := u.langSrc.SymbolResult(p.symID)
		if done {
			c.locs, p.symID, p.selected, p.scroll = locs, 0, 0, 0
		} else {
			u.wakeAt(gtx.Now.Add(40 * time.Millisecond))
		}
	}
	n := len(c.locs)
	pick := func() {
		if p.selected < 0 || p.selected >= n {
			return
		}
		l := c.locs[p.selected]
		u.popup = popupState{}
		u.code.jumpTo(u, st, l)
		u.focusArea = areaPane
		u.refocus = true
	}
	if p.pickNow {
		p.pickNow = false
		pick()
		return
	}
	for {
		ev, ok := gtx.Event(digitFilters(&p.query,
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NameReturn},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(fieldDigit(e, p.query.Text())); i >= 0 {
			p.selected = i
			pick()
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.escape()
			return
		case key.NameDownArrow:
			if n > 0 {
				p.selected = (p.selected + 1) % n
			}
		case key.NameUpArrow:
			if n > 0 {
				p.selected = (p.selected - 1 + n) % n
			}
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.clicks) < n {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range c.locs {
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			pick()
			return
		}
	}
	p.scroll = scrollToShow(p.scroll, p.selected, gotoFileRows, n)
	u.overlay(gtx, layout.N, 120, 640, "popup:symbols", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.search, theme.IconInline, theme.TextDim)
						}),
						hspace(theme.Pad),
						layout.Flexed(1, u.area("field:symbols", func(gtx layout.Context) layout.Dimensions {
							hint := "Go to Symbol · a type, function or method name"
							if c.headings {
								hint = "Go to Heading"
							}
							return u.editor(&p.query, hint).Layout(gtx)
						})),
					)
				})
			}),
			layout.Rigid(hline(theme.BorderLight)),
		}
		if n == 0 {
			msg := "type to search the workspace symbols"
			if p.symID != 0 {
				msg = "searching…"
			} else if q != "" {
				msg = "nothing found"
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx, labelledBox("symbols:empty", u.label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
			}))
		}
		for i := p.scroll; i < min(p.scroll+gotoFileRows, n); i++ {
			children = append(children, layout.Rigid(u.navRow(c, i)))
		}
		children = append(children, vspace(6))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *editorPane) semanticSpans(u *UI, st *editorState) [][]highlight.Span {
	if u.langSrc == nil || st.buf == nil || !st.docOpen {
		return st.spans
	}
	version := st.docVersion
	if st.semVer == version && st.semSpansVer == st.spansVer && st.sem != nil {
		return st.sem
	}
	sem, ok := u.langSrc.SemanticSpans(st.wt, st.path, version)
	if !ok {
		return st.spans
	}
	st.sem = mergeSpans(st.spans, sem)
	st.semVer, st.semSpansVer = version, st.spansVer
	return st.sem
}

func mergeSpans(base, sem [][]highlight.Span) [][]highlight.Span {
	n := max(len(base), len(sem))
	out := make([][]highlight.Span, n)
	for i := range n {
		var b, s []highlight.Span
		if i < len(base) {
			b = base[i]
		}
		if i < len(sem) {
			s = sem[i]
		}
		if len(s) == 0 {
			out[i] = b
			continue
		}
		var merged []highlight.Span
		for _, sp := range b {
			keep := sp.Kind == highlight.Comment || sp.Kind == highlight.String || sp.Kind == highlight.Escape
			if keep {
				merged = append(merged, sp)
				continue
			}
			cur := sp.Start
			for _, ss := range s {
				if ss.End <= cur || ss.Start >= sp.End {
					continue
				}
				if ss.Start > cur {
					merged = append(merged, highlight.Span{Start: cur, End: ss.Start, Kind: sp.Kind})
				}
				cur = max(cur, ss.End)
			}
			if cur < sp.End {
				merged = append(merged, highlight.Span{Start: cur, End: sp.End, Kind: sp.Kind})
			}
		}
		merged = append(merged, s...)
		sortSpans(merged)
		out[i] = merged
	}
	return out
}

func sortSpans(spans []highlight.Span) {
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j].Start < spans[j-1].Start; j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
}

func (v *editorPane) arrows(u *UI, st *editorState) map[int]lang.Arrow {
	if u.langSrc == nil || st.buf == nil || !st.docOpen {
		return nil
	}
	arrows, _ := u.langSrc.Arrows(st.wt, st.path, st.docVersion)
	return arrows
}

func (v *editorPane) prefetchLadder(u *UI, st *editorState) {
	if u.langSrc == nil || st.buf == nil || !st.docOpen || st.docVersion != st.buf.Version() {
		return
	}
	c := st.ladderPos()
	u.langSrc.SelectionLadder(st.wt, st.path, st.docVersion, c.Line, c.Col)
}

func (u *UI) extendSelectionLSP(st *editorState) bool {
	if u.langSrc == nil || st.buf == nil || !st.docOpen || st.docVersion != st.buf.Version() || len(st.sels) != 1 {
		return false
	}
	c := st.ladderPos()
	ladder, ok := u.langSrc.SelectionLadder(st.wt, st.path, st.docVersion, c.Line, c.Col)
	if !ok {
		return false
	}
	cur := st.sels[0].Range()
	for _, r := range ladder {
		next := buffer.Range{Start: buffer.Pos{Line: r[0], Col: r[1]}, End: buffer.Pos{Line: r[2], Col: r[3]}}
		if encloses(next, cur) {
			st.sels = []buffer.Selection{{Anchor: next.Start, Head: next.End, Goal: -1}}
			st.primary = 0
			return true
		}
	}
	return false
}
