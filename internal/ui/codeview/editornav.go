package codeview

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
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

func (u *CodeView) SetLangSource(s LangSource) { u.LangSrc = s }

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

func (st *EditorState) NavText() string {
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

func (u *CodeView) LangStatus(st *EditorState) lang.Status {
	if u.LangSrc == nil || st.Path == "" {
		return lang.Status{State: "none", Language: highlight.Language(st.Path)}
	}
	return u.LangSrc.LangStatus(st.Wt, st.Path)
}

func LangText(s lang.Status) string {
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

func (v *EditorPane) openDocument(u *CodeView, st *EditorState) {
	if u.LangSrc == nil || st.Buf == nil || st.docOpen {
		return
	}
	st.docOpen = true
	u.LangSrc.OpenDocument(st.Wt, st.Path, st.Buf.Text())
	st.docVersion = st.Buf.Version()
}

func (v *EditorPane) syncDocument(u *CodeView, st *EditorState, gtx layout.Context) {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen || st.docVersion == st.Buf.Version() {
		return
	}
	due := st.lastEdit.Add(docChangeDebounce)
	if gtx.Now.Before(due) {
		u.WakeAt(due)
		return
	}
	st.docVersion = st.Buf.Version()
	u.LangSrc.ChangeDocument(st.Wt, st.Path, st.Buf.Text())
}

func (v *EditorPane) closeDocument(u *CodeView, st *EditorState) {
	if u.LangSrc == nil || !st.docOpen {
		return
	}
	st.docOpen = false
	u.LangSrc.CloseDocument(st.Wt, st.Path)
}

func (v *EditorPane) layoutLangStrips(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	s := u.LangStatus(st)
	l := lang.ForPath(st.Path)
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
		return u.stripBar(gtx, "editor:lsp-install", theme.Accent, text, []uiview.StripAction{
			{Id: "editor:lsp-install-go", Label: "Install", Primary: true, Do: func() { u.LangSrc.InstallServer(l.ID) }},
			{Id: "editor:lsp-install-no", Label: "Not now", Do: func() { u.LangSrc.DeclineServer(l.ID) }},
		})
	case "outdated":
		text := fmt.Sprintf("%s %s on your PATH answers wrong on this module: %s", s.Server, s.Version, s.Detail)
		return u.stripBar(gtx, "editor:lsp-outdated", theme.StatusColor(core.Working), text, []uiview.StripAction{
			{Id: "editor:lsp-update", Label: "Update to " + s.Pinned, Primary: true, Do: func() { u.LangSrc.InstallServer(l.ID) }},
			{Id: "editor:lsp-keep", Label: "Keep", Do: func() { u.LangSrc.UseOutdated(l.ID) }},
		})
	case "failed":
		return u.stripBar(gtx, "editor:lsp-failed", theme.Danger, s.Server+" stopped: "+s.Detail, []uiview.StripAction{
			{Id: "editor:lsp-restart", Label: "Restart", Primary: true, Do: func() { u.LangSrc.RestartServer(st.Wt, st.Path) }},
		})
	}
	return layout.Dimensions{}
}

func (st *EditorState) wordAt(p buffer.Pos) string {
	if st.Buf == nil {
		return ""
	}
	r := st.Buf.WordAt(p)
	if r.Empty() {
		return ""
	}
	return st.Buf.Slice(r)
}

func (v *EditorPane) navigate(u *CodeView, st *EditorState, kind lang.Kind, at buffer.Pos, inFile bool) {
	if u.LangSrc == nil || st.Buf == nil || st.rev != "" {
		return
	}
	req := &navRequest{kind: kind, from: st.Caret(), at: at, version: st.Buf.Version(), word: st.wordAt(at), inFile: inFile}
	switch s := u.LangStatus(st); s.State {
	case "ready", "loading":
		v.sendNav(u, st, req)
	case "starting", "locating", "installing":
	default:
		u.editorNotice("No language server", LangText(s))
		return
	}
	st.nav = req
	u.WakeAt(time.Now().Add(30 * time.Millisecond))
}

func (v *EditorPane) sendNav(u *CodeView, st *EditorState, req *navRequest) {
	req.id = u.LangSrc.Navigate(req.kind, st.Wt, st.Path, req.at.Line, req.at.Col)
	req.sent = true
}

func (st *EditorState) dropNav() { st.nav = nil }

func (st *EditorState) navMovedOn() bool {
	return st.Buf == nil || st.Caret() != st.nav.from || st.Buf.Version() != st.nav.version
}

func (v *EditorPane) pollNav(u *CodeView, st *EditorState, wt core.Worktree, gtx layout.Context) {
	if st.nav == nil || u.LangSrc == nil {
		return
	}
	if st.navMovedOn() {
		st.dropNav()
		return
	}
	if !st.nav.sent {
		switch s := u.LangStatus(st); s.State {
		case "ready", "loading":
			v.sendNav(u, st, st.nav)
		case "starting", "locating", "installing":
			u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
			return
		default:
			st.dropNav()
			u.editorNotice("No language server", LangText(s))
			return
		}
	}
	locs, done, errMsg := u.LangSrc.NavResult(st.nav.id)
	if !done {
		u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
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
			if l.WorktreeID == string(st.Wt) && l.Path == st.Path {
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

func (v *EditorPane) atLocation(st *EditorState, l lang.Location, at buffer.Pos) bool {
	if l.Path != st.Path || (l.WorktreeID != "" && l.WorktreeID != string(st.Wt)) {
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

func (v *EditorPane) jumpTo(u *CodeView, st *EditorState, l lang.Location) {
	if !v.hosted && l.WorktreeID == string(st.Wt) && l.Path == st.Path && st.Buf != nil {
		from := st.Caret()
		st.SetCaret(buffer.Pos{Line: l.Line - 1, Col: l.Col})
		st.PendingReveal, st.PendingCentre = true, true
		st.revealInDoc(l.Line)
		if tab := u.tabOfPane(st.paneID); tab != "" {
			u.Sink().Push(core.NavJump{TabID: tab, FromLine: from.Line + 1, FromCol: from.Col, Line: l.Line, Col: l.Col})
		}
		return
	}
	if l.WorktreeID != "" {
		u.Sink().Push(core.OpenFile{WorktreeID: core.ID(l.WorktreeID), Path: l.Path, Line: l.Line, Col: l.Col})
		return
	}
	u.Sink().Push(core.OpenFile{WorktreeID: st.Wt, Path: l.Path, Line: l.Line, Col: l.Col, Scratch: true, Pin: true})
}

func (v *EditorPane) showUsages(u *CodeView, st *EditorState, wt core.Worktree, req navRequest, locs []lang.Location) {
	if len(locs) == 0 {
		u.editorNotice("No usages found", "for "+req.word)
		return
	}
	if u.State().Settings.Editor.UsagesPopup {
		u.openNavChooser(v, st, req, locs)
		return
	}
	var matches []grep.Match
	for _, l := range locs {
		p := l.Path
		if l.WorktreeID != string(st.Wt) && l.WorktreeID != "" {
			if w, ok := u.WorktreeByID(core.ID(l.WorktreeID)); ok {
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
	u.SetFindPanel(findview.FindPanel{Open: true, Wt: wt.ID, Query: "usages of " + req.word, Results: matches, Stats: grep.Stats{Matches: len(matches), Files: len(files)}, Folded: map[string]bool{}, Usages: true})
}

type NavPopup struct {
	Nav      *navChooser
	symQuery string
	symDue   time.Time
	symID    int
}

type NavPopupRef struct {
	*NavPopup
	*uiview.PopupList
}

type navChooser struct {
	pane     core.ID
	host     *EditorState
	code     *EditorPane
	title    string
	Locs     []lang.Location
	headings bool
}

func (u *CodeView) openNavChooser(v *EditorPane, st *EditorState, req navRequest, locs []lang.Location) {
	title := fmt.Sprintf("%ss of %s · %d", strings.ToUpper(req.kind.String()[:1])+req.kind.String()[1:], req.word, len(locs))
	if req.kind == lang.Definition {
		title = fmt.Sprintf("Declaration of %s · %d targets", req.word, len(locs))
	}
	c := &navChooser{pane: st.paneID, title: title, Locs: locs}
	if v.hosted {
		c.host, c.code = st, v
	}
	u.OpenNavPopup(NavPopup{Nav: c}, uiview.PopupList{Kind: uiview.PopupNavChooser})
}

func (u *CodeView) LayoutNavChooser(gtx layout.Context) {
	p := u.NavPopupRef()
	c := p.Nav
	code := &u.Code
	st, ok := u.Code.States[c.pane]
	if c.host != nil {
		code, st, ok = c.code, c.host, true
	}
	if c == nil || !ok {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	n := len(c.Locs)
	pick := func() {
		if p.Selected < 0 || p.Selected >= n {
			return
		}
		l := c.Locs[p.Selected]
		u.ClearPopup()
		code.jumpTo(u, st, l)
		u.SetFocusArea(uiview.AreaPane)
		u.SetRefocus()
	}
	for {
		ev, ok := gtx.Event(DigitFilters(&p.Tag,
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn, Optional: keymap.Shortcut()},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := u.PopupDigitRow(uiview.FieldDigit(e, "")); i >= 0 {
			p.Selected = i
			pick()
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			p.Selected = (p.Selected + 1) % n
		case key.NameUpArrow:
			p.Selected = (p.Selected - 1 + n) % n
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range c.Locs {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			pick()
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, GotoFileRows, n)
	u.Overlay(gtx, layout.N, 120, 640, "popup:nav", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.LabelledBox("nav:title", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, c.title).Layout)),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↑↓ ↩ · Esc").Layout),
					)
				})
			}),
		}
		for i := p.Scroll; i < min(p.Scroll+GotoFileRows, n); i++ {
			children = append(children, layout.Rigid(u.navRow(c, i)))
		}
		children = append(children, kit.Vspace(6))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *CodeView) navRow(c *navChooser, i int) layout.Widget {
	p := u.NavPopupRef()
	l := c.Locs[i]
	where := fmt.Sprintf("%s:%d", l.Path, l.Line)
	if l.WorktreeID != "" {
		if w, ok := u.WorktreeByID(core.ID(l.WorktreeID)); ok && w.ID != u.State().ActiveWorktreeID {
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
		return u.ClickRow(gtx, &p.Clicks[i], fmt.Sprintf("nav:%s:%d", l.Path, l.Line), i == p.Selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					u.RowNumber(fmt.Sprintf("nav:%s:%d", l.Path, l.Line), u.PopupRowKey(i)),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, text).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where).Layout),
				)
			})
		})
	}
}

func (u *CodeView) openSymbols() {
	st, _, ok := u.ActiveEditor()
	if !ok {
		return
	}
	headings := core.RendersPath(st.Path) && st.Buf != nil
	if u.LangSrc == nil && !headings {
		return
	}
	u.OpenNavPopup(NavPopup{Nav: &navChooser{pane: st.paneID, title: "Go to Symbol", headings: headings}}, uiview.PopupList{Kind: uiview.PopupSymbols})
	u.PopupList().Query.SingleLine, u.PopupList().Query.Submit = true, true
}

func (u *CodeView) LayoutSymbols(gtx layout.Context) {
	p := u.NavPopupRef()
	c := p.Nav
	st, ok := u.Code.States[c.pane]
	if c == nil || !ok {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	q := strings.TrimSpace(p.Query.Text())
	if c.headings {
		if q != p.symQuery || c.Locs == nil {
			p.symQuery = q
			c.Locs = mdHeadings(st, q)
			p.Selected, p.Scroll = 0, 0
		}
	} else if q != p.symQuery {
		p.symQuery = q
		p.symDue = gtx.Now.Add(100 * time.Millisecond)
	}
	if !p.symDue.IsZero() {
		if gtx.Now.Before(p.symDue) {
			u.WakeAt(p.symDue)
		} else {
			p.symDue = time.Time{}
			if q != "" {
				p.symID = u.LangSrc.Symbols(q)
			} else {
				c.Locs, p.symID = nil, 0
			}
		}
	}
	if p.symID != 0 {
		locs, done := u.LangSrc.SymbolResult(p.symID)
		if done {
			c.Locs, p.symID, p.Selected, p.Scroll = locs, 0, 0, 0
		} else {
			u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		}
	}
	n := len(c.Locs)
	pick := func() {
		if p.Selected < 0 || p.Selected >= n {
			return
		}
		l := c.Locs[p.Selected]
		u.ClearPopup()
		u.Code.jumpTo(u, st, l)
		u.SetFocusArea(uiview.AreaPane)
		u.SetRefocus()
	}
	if p.PickNow {
		p.PickNow = false
		pick()
		return
	}
	for {
		ev, ok := gtx.Event(DigitFilters(&p.Query,
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameReturn},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := u.PopupDigitRow(uiview.FieldDigit(e, p.Query.Text())); i >= 0 {
			p.Selected = i
			pick()
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			if n > 0 {
				p.Selected = (p.Selected + 1) % n
			}
		case key.NameUpArrow:
			if n > 0 {
				p.Selected = (p.Selected - 1 + n) % n
			}
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range c.Locs {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			pick()
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, GotoFileRows, n)
	u.Overlay(gtx, layout.N, 120, 640, "popup:symbols", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Search, theme.IconInline, theme.TextDim)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, u.Area("field:symbols", func(gtx layout.Context) layout.Dimensions {
							hint := "Go to Symbol · a type, function or method name"
							if c.headings {
								hint = "Go to Heading"
							}
							return u.Editor(&p.Query, hint).Layout(gtx)
						})),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
		}
		if n == 0 {
			msg := "type to search the workspace symbols"
			if p.symID != 0 {
				msg = "searching…"
			} else if q != "" {
				msg = "nothing found"
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx, kit.LabelledBox("symbols:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
			}))
		}
		for i := p.Scroll; i < min(p.Scroll+GotoFileRows, n); i++ {
			children = append(children, layout.Rigid(u.navRow(c, i)))
		}
		children = append(children, kit.Vspace(6))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *EditorPane) semanticSpans(u *CodeView, st *EditorState) [][]highlight.Span {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen {
		return st.Spans
	}
	version := st.docVersion
	if st.semVer == version && st.semSpansVer == st.spansVer && st.sem != nil {
		return st.sem
	}
	sem, ok := u.LangSrc.SemanticSpans(st.Wt, st.Path, version)
	if !ok {
		return st.Spans
	}
	st.sem = mergeSpans(st.Spans, sem)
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

func (v *EditorPane) arrows(u *CodeView, st *EditorState) map[int]lang.Arrow {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen {
		return nil
	}
	arrows, _ := u.LangSrc.Arrows(st.Wt, st.Path, st.docVersion)
	return arrows
}

func (v *EditorPane) prefetchLadder(u *CodeView, st *EditorState) {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen || st.docVersion != st.Buf.Version() {
		return
	}
	c := st.ladderPos()
	u.LangSrc.SelectionLadder(st.Wt, st.Path, st.docVersion, c.Line, c.Col)
}

func (u *CodeView) extendSelectionLSP(st *EditorState) bool {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen || st.docVersion != st.Buf.Version() || len(st.Sels) != 1 {
		return false
	}
	c := st.ladderPos()
	ladder, ok := u.LangSrc.SelectionLadder(st.Wt, st.Path, st.docVersion, c.Line, c.Col)
	if !ok {
		return false
	}
	cur := st.Sels[0].Range()
	for _, r := range ladder {
		next := buffer.Range{Start: buffer.Pos{Line: r[0], Col: r[1]}, End: buffer.Pos{Line: r[2], Col: r[3]}}
		if Encloses(next, cur) {
			st.Sels = []buffer.Selection{{Anchor: next.Start, Head: next.End, Goal: -1}}
			st.Primary = 0
			return true
		}
	}
	return false
}
