package ui

import (
	"fmt"
	"gioui.org/font"
	"image"
	"image/color"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const AutosaveIdle = 15 * time.Second

const autosaveDelay = time.Second

const highlightDebounce = 120 * time.Millisecond

const reloadFlash = 4 * time.Second

type editorPane struct {
	states                      map[core.ID]*editorState
	segs                        []string
	ink                         color.NRGBA
	inked                       bool
	cellW, cellH, ascent, textH int
	glyphRun                    cellRun
	cols                        []int
	fontSize                    unit.Sp
	fontFamily, fontWeight      string
	metric                      unit.Metric
	altTap                      time.Time
	altArmed                    bool
	hosted                      bool
	discarded                   map[*editorState]uint64
	closing                     []*editorState
}

type editorState struct {
	tag    int
	paneID core.ID
	wt     core.ID
	path   string

	buf        *buffer.Buffer
	sels       []buffer.Selection
	vbar, hbar widget.Scrollbar
	primary    int

	diskVersion     string
	loaded          bool
	missing         bool
	loadErr         string
	conflict        bool
	conflictGone    bool
	conflictText    string
	conflictVer     string
	conflictWho     string
	conflictAsked   time.Time
	conflictLines   int
	conflictCounted conflictCount
	savedVersion    uint64
	savePending     bool
	saveErr         string
	dropped         bool
	droppedAt       uint64

	hl         highlight.Highlighter
	hlPlain    bool
	spans      [][]highlight.Span
	spansVer   uint64
	spansPlain bool
	hlRunning  bool
	hlAgain    bool
	hlDue      time.Time
	hlResult   chan hlResult

	scrollY, scrollX int
	viewW, viewH     int
	gutterW          int

	changed       map[int]bool
	changedVer    uint64
	vcs           vcsMarks
	branchMarks   map[int]buffer.LineMark
	branchHave    bool
	branchBase    string
	branchMissing bool
	branchLines   []string
	branchStale   bool
	branchSeen    uint64
	branchDue     time.Time
	branchRunning bool
	branchResult  chan branchResult
	flash         buffer.Range
	flashUntil    time.Time

	lastEdit  time.Time
	lastInput time.Time
	gotoSeen  int
	reported  buffer.Pos
	wasShown  bool
	focused   bool

	plus      editorPlus
	dragging  bool
	dragSel   int
	dragPt    imagePoint
	dragStep  time.Time
	dragRest  f32.Point
	clicks    int
	lastClick time.Time
	clickPos  buffer.Pos

	find                                     findBar
	matches                                  []editorMatch
	matchVer                                 uint64
	replace                                  bool
	replaceWith                              widget.Editor
	wantPaste                                bool
	replaceBtn, replaceAllBtn, toggleReplace widget.Clickable
	pendingReveal, pendingCentre             bool
	width                                    int
	widthVer                                 uint64
	extendStack                              [][]buffer.Selection
	extendLast                               []buffer.Selection
	extendVer                                uint64
	extendFrom                               buffer.Pos
	threads                                  map[core.ID]*editorThread
	cards                                    []core.Thread
	cardH                                    map[int]int
	frame                                    int
	composerSeen                             bool
	wrap                                     struct {
		width   int
		indent  bool
		version uint64
		prefix  []int32
		starts  [][]int
		hang    []int
	}
	colDrag         bool
	colAnchor       buffer.Pos
	colMoved        bool
	docOpen         bool
	docVersion      uint64
	nav             *navRequest
	sem             [][]highlight.Span
	semVer          uint64
	semSpansVer     uint64
	vim             vimState
	vimChipBtn      widget.Clickable
	vimMenu         menu
	vimUndoOnTurnOn int
	vimWasOn        bool

	menu     menu
	menuLine int

	blame       blameView
	past        *editorState
	root        *editorState
	rev         string
	revCompare  bool
	revBase     string
	revBasePath string
	revTitle    string
	revLine     int
	navPast     *core.PastRev
	pastSeen    *core.PastRev
	theirs      bool
	revBaseText string
	conflictOf  *editorState
	wantFocus   int

	doc        *diffPane
	docVer     uint64
	rendered   bool
	docFocused bool
	lastSource string
	nudged     bool
	toolbar    mdToolbar
	split      splitState

	words wordCount

	img       imageView
	svgSource bool
	svgBtns   [2]widget.Clickable
}

type editorMatch struct{ r buffer.Range }

type hlResult struct {
	version uint64
	spans   [][]highlight.Span
	plain   bool
}

func (v *editorPane) state(id core.ID) *editorState {
	if v.states == nil {
		v.states = map[core.ID]*editorState{}
	}
	st, ok := v.states[id]
	if !ok {
		st = &editorState{paneID: id, primary: 0, changed: map[int]bool{}, menuLine: -1}
		v.states[id] = st
	}
	return st
}

func (u *UI) editorFontSize() unit.Sp {
	if s := u.state.Settings.Editor.FontSize; s > 0 {
		return unit.Sp(s)
	}
	if s := u.state.Settings.DiffFontSize; s > 0 {
		return unit.Sp(s)
	}
	return editorDefaultSize
}

const editorDefaultSize unit.Sp = 13

func (u *UI) editorWeight() string {
	if w := u.state.Settings.Editor.FontWeight; w != "" {
		return w
	}
	return theme.DefaultEditorWeight
}

func (u *UI) editorFont(gtx layout.Context, bold bool) font.Font {
	return blended(gtx, theme.MonoFont(u.state.Settings.TerminalFont, u.editorWeight(), bold), u.editorFontSize(), theme.Current() == theme.Dark, u.state.Settings.TerminalThickness)
}

func (u *UI) diffFont(gtx layout.Context, bold bool) font.Font {
	st := u.state.Settings
	return blended(gtx, theme.MonoFont(st.TerminalFont, st.TerminalWeight, bold), u.diffFontSize(), theme.Current() == theme.Dark, st.TerminalThickness)
}

func (u *UI) activeEditor() (*editorState, core.Worktree, bool) {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneEditor {
		return nil, core.Worktree{}, false
	}
	wt, _ := u.state.ActiveWorktree()
	return u.code.state(tab.Active().ID).shown(), wt, true
}

func (u *UI) editorFocused() bool {
	st, _, ok := u.activeEditor()
	return ok && st.focused && u.focusArea == areaPane
}

func (v *editorPane) bind(u *UI, st *editorState, wt core.Worktree, pane core.Pane) {
	if st.wt == wt.ID && st.path == pane.Path {
		return
	}
	if st.path != "" && u.editorSrc != nil {
		u.editorSrc.UnwatchFile(st.wt, st.path)
	}
	v.closeDocument(u, st)
	*st = editorState{tag: st.tag, paneID: pane.ID, wt: wt.ID, path: pane.Path, changed: map[int]bool{}, gotoSeen: -1, menuLine: -1}
	st.find.query.SingleLine, st.find.query.Submit = true, true
	if u.editorSrc != nil {
		u.editorSrc.WatchFile(wt.ID, pane.Path)
	}
	st.hlPlain = u.state.Settings.Editor.MarkdownPlainSource
	st.hl = sourceHighlighter(pane.Path, st.hlPlain)
}

func sourceHighlighter(path string, plain bool) highlight.Highlighter {
	hl := highlight.ForPath(path)
	if md, ok := hl.(highlight.Markdown); ok && plain {
		return md.Chroma
	}
	return hl
}

func (v *editorPane) sync(u *UI, st *editorState, gtx layout.Context) {
	if u.editorSrc == nil {
		return
	}
	text, version, state, msg := u.editorSrc.ReadFile(st.wt, st.path)
	switch state {
	case core.FileLoading:
		return
	case core.FileError:
		st.loadErr = msg
		if st.buf == nil {
			st.buf = buffer.New("")
			st.loaded = true
			st.sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
		}
		return
	case core.FileMissing:
		if st.buf == nil {
			st.buf = buffer.New("")
			st.loaded, st.missing = true, true
			st.sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
			st.diskVersion = version
		} else if !st.missing && st.diskVersion != version {
			st.missing = true
			st.diskVersion = version
			if st.buf.Dirty() && !st.savePending {
				v.raiseConflict(u, st, "", version, true)
			}
		} else if st.conflict && st.conflictGone && !st.buf.Dirty() {
			v.dropConflict(st)
		}
		return
	}
	st.loadErr, st.missing = "", false
	if st.buf == nil {
		st.buf = buffer.New(text)
		st.loaded = true
		st.diskVersion = version
		st.sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
		st.savedVersion = st.buf.Version()
		v.scheduleHighlight(st, gtx)
		return
	}
	if version == st.diskVersion {
		return
	}
	if st.savePending {
		return
	}
	if st.buf.Dirty() {
		v.raiseConflict(u, st, text, version, false)
		return
	}
	v.reload(u, st, gtx, text, version)
}

func (v *editorPane) reload(u *UI, st *editorState, gtx layout.Context, text, version string) {
	edits := st.buf.Replace(text, st.sels)
	st.lastEdit = gtx.Now
	st.diskVersion = version
	v.dropConflict(st)
	st.buf.MarkSaved()
	st.savedVersion = st.buf.Version()
	st.sels = mapSelections(st.sels, edits, st.buf)
	if r, ok := insertedLines(edits); ok {
		st.flash, st.flashUntil = r, gtx.Now.Add(reloadFlash)
		u.wakeAt(st.flashUntil)
	}
	v.scheduleHighlight(st, gtx)
}

func insertedLines(edits []buffer.Edit) (buffer.Range, bool) {
	rs := buffer.InsertedRanges(edits)
	if len(rs) == 0 {
		return buffer.Range{}, false
	}
	out := rs[0]
	for _, r := range rs[1:] {
		if r.Start.Less(out.Start) {
			out.Start = r.Start
		}
		if out.End.Less(r.End) {
			out.End = r.End
		}
	}
	return out, true
}

func mapSelections(sels []buffer.Selection, edits []buffer.Edit, buf *buffer.Buffer) []buffer.Selection {
	out := make([]buffer.Selection, 0, len(sels))
	for _, s := range sels {
		s.Anchor = buf.ClampPos(buffer.MapPos(s.Anchor, edits, buffer.Left))
		s.Head = buf.ClampPos(buffer.MapPos(s.Head, edits, buffer.Left))
		out = append(out, s)
	}
	return normalizeSelections(out)
}

func (v *editorPane) scheduleHighlight(st *editorState, gtx layout.Context) {
	if st.hl == nil {
		return
	}
	if _, none := st.hl.(highlight.None); none {
		return
	}
	st.hlDue = gtx.Now.Add(highlightDebounce)
}

func (v *editorPane) runHighlight(u *UI, st *editorState, gtx layout.Context) {
	if plain := u.state.Settings.Editor.MarkdownPlainSource; plain != st.hlPlain {
		st.hlPlain = plain
		st.hl = sourceHighlighter(st.path, plain)
		st.hlAgain = true
	}
	if st.hlResult != nil {
		select {
		case r := <-st.hlResult:
			st.hlRunning = false
			if r.version == st.buf.Version() && r.plain == st.hlPlain {
				st.spans, st.spansVer, st.spansPlain = r.spans, r.version, r.plain
			} else {
				st.hlAgain = true
			}
		default:
		}
	}
	if st.hlDue.IsZero() && !st.hlAgain {
		return
	}
	if st.hlRunning {
		u.wakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	if !st.hlDue.IsZero() && gtx.Now.Before(st.hlDue) {
		u.wakeAt(st.hlDue)
		return
	}
	st.hlDue, st.hlAgain = time.Time{}, false
	if st.spansVer == st.buf.Version() && st.spans != nil && st.spansPlain == st.hlPlain {
		return
	}
	lines := make([]string, st.buf.LineCount())
	for i := range lines {
		lines[i] = st.buf.Line(i)
	}
	version := st.buf.Version()
	hl, plain := st.hl, st.hlPlain
	if st.hlResult == nil {
		st.hlResult = make(chan hlResult, 1)
	}
	ch := st.hlResult
	st.hlRunning = true
	crash.Go("highlighting "+st.path, func() {
		ch <- hlResult{version: version, spans: hl.Highlight(lines), plain: plain}
	})
}

func (u *UI) editorNotice(title, body string) {
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: title, Body: body, Info: true}})
}

func (st *editorState) shiftSpans(edits []buffer.Edit) {
	if st.spans == nil {
		return
	}
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		from, to := e.Range.Start.Line, e.Range.End.Line
		n := strings.Count(e.Text, "\n")
		if from > len(st.spans) {
			continue
		}
		if from == to && n == 0 {
			if from < len(st.spans) {
				st.spans[from] = spansAfterEdit(st.spans[from], e.Range.Start.Col, e.Range.End.Col, utf8.RuneCountInString(e.Text))
			}
			continue
		}
		to = min(to, len(st.spans)-1)
		rest := append([][]highlight.Span(nil), st.spans[to+1:]...)
		st.spans = st.spans[:from]
		for range n + 1 {
			st.spans = append(st.spans, nil)
		}
		st.spans = append(st.spans, rest...)
	}
}

func spansAfterEdit(spans []highlight.Span, from, to, n int) []highlight.Span {
	delta := n - (to - from)
	out := make([]highlight.Span, 0, len(spans))
	for _, sp := range spans {
		start, end := sp.Start, sp.End
		switch {
		case start >= to:
			start += delta
		case start >= from:
			start = from + n
		}
		switch {
		case end >= to && end > from:
			end += delta
		case end > from:
			end = from + n
		case end == from && from == to && sp.Start < end:
			end += n
		}
		if end > start {
			out = append(out, highlight.Span{Start: start, End: end, Kind: sp.Kind, Style: sp.Style})
		}
	}
	return out
}

func (st *editorState) changedLines() map[int]bool {
	if st.buf == nil || !st.buf.Dirty() {
		return nil
	}
	if st.changed == nil || st.changedVer != st.buf.Version() {
		st.changed = map[int]bool{}
		for _, l := range st.buf.ChangedLines() {
			st.changed[l] = true
		}
		st.changedVer = st.buf.Version()
	}
	return st.changed
}

type branchBaseReader interface {
	BranchBaseFile(worktreeID core.ID, path string) (text string, missing, ok bool)
}

type branchResult struct {
	version uint64
	base    string
	marks   map[int]buffer.LineMark
}

func (v *editorPane) runBranchMarks(u *UI, st *editorState, gtx layout.Context) {
	r, ok := u.branches.(branchBaseReader)
	if !ok {
		return
	}
	text, missing, ok := r.BranchBaseFile(st.wt, st.path)
	if !ok {
		st.branchMarks, st.branchHave = nil, false
		return
	}
	version := st.buf.Version()
	if !st.branchHave || text != st.branchBase || missing != st.branchMissing {
		st.branchHave, st.branchBase, st.branchMissing = true, text, missing
		st.branchLines = nil
		if !missing {
			st.branchLines = buffer.SplitLines(text)
		}
		st.branchStale, st.branchSeen, st.branchDue = true, version, gtx.Now
	}
	if st.branchResult != nil {
		select {
		case res := <-st.branchResult:
			st.branchRunning = false
			if res.version == version && res.base == st.branchBase {
				st.branchMarks, st.branchStale = res.marks, false
			}
		default:
		}
	}
	if version != st.branchSeen {
		st.branchSeen, st.branchStale, st.branchDue = version, true, gtx.Now.Add(highlightDebounce)
	}
	if !st.branchStale {
		return
	}
	if st.branchRunning {
		u.wakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	if gtx.Now.Before(st.branchDue) {
		u.wakeAt(st.branchDue)
		return
	}
	if st.branchResult == nil {
		st.branchResult = make(chan branchResult, 1)
	}
	ch, base, old, lines := st.branchResult, st.branchBase, st.branchLines, st.buf.Lines()
	st.branchRunning = true
	u.wakeAt(gtx.Now.Add(40 * time.Millisecond))
	crash.Go("branch marks "+st.path, func() {
		ch <- branchResult{version: version, base: base, marks: buffer.LineMarks(old, lines)}
	})
}

func (st *editorState) shiftMarks(edits []buffer.Edit) {
	if st.branchMarks == nil {
		return
	}
	next := make(map[int]buffer.LineMark, len(st.branchMarks))
	for line, mark := range st.branchMarks {
		next[buffer.MapPos(buffer.Pos{Line: line}, edits, buffer.Left).Line] = mark
	}
	for _, r := range buffer.InsertedRanges(edits) {
		for l := r.Start.Line; l <= r.End.Line; l++ {
			if next[l] == 0 || next[l] == buffer.LineDeleted {
				next[l] = buffer.LineModified
			}
		}
	}
	st.branchMarks = next
}

func (st *editorState) dirty() bool {
	return st.buf != nil && st.buf.Dirty()
}

func (v *editorPane) save(u *UI, st *editorState) bool {
	if u.editorSrc == nil || st.buf == nil || st.savePending {
		return true
	}
	v.checkDisk(u, st)
	if st.conflict {
		v.askConflict(u, st)
		return false
	}
	if !st.dirty() && !st.missing {
		return true
	}
	st.savePending, st.saveErr = true, ""
	st.savedVersion = st.buf.Version()
	v.reportThreadMoves(u, st)
	u.editorSrc.SaveFile(st.wt, st.path, st.buf.Text())
	if u.langSrc != nil && st.docOpen {
		if st.docVersion != st.buf.Version() {
			st.docVersion = st.buf.Version()
			u.langSrc.ChangeDocument(st.wt, st.path, st.buf.Text())
		}
		u.langSrc.SavedDocument(st.wt, st.path)
	}
	return true
}

func (v *editorPane) followSave(u *UI, st *editorState) {
	if msg := v.landSave(u, st); msg != "" {
		u.editorNotice("Could not save "+path.Base(st.path), msg)
	}
}

func (v *editorPane) landSave(u *UI, st *editorState) (failed string) {
	if !st.savePending || u.editorSrc == nil {
		return ""
	}
	saving, msg, _ := u.editorSrc.SaveState(st.wt, st.path)
	if saving {
		return ""
	}
	st.savePending = false
	if msg != "" {
		st.saveErr = msg
		return msg
	}
	if _, version, _, _ := u.editorSrc.ReadFile(st.wt, st.path); version != "" {
		st.diskVersion = version
	}
	st.missing = false
	if st.buf.Version() == st.savedVersion {
		st.buf.MarkSaved()
	}
	return ""
}

func (v *editorPane) autosave(u *UI, st *editorState, gtx layout.Context, shown bool) {
	if !st.dirty() || st.savePending || st.conflict {
		return
	}
	mode := u.state.Settings.Editor.Autosave
	switch mode {
	case core.AutosaveOff:
		return
	case core.AutosaveDelay:
		if due := st.lastEdit.Add(autosaveDelay); !gtx.Now.Before(due) {
			v.save(u, st)
		} else {
			u.wakeAt(due)
		}
	case core.AutosaveFocus:
		if !st.focused {
			v.save(u, st)
		}
	case core.AutosaveWindow:
		if u.state.WindowAway {
			v.save(u, st)
		}
	default:
		switch {
		case u.state.WindowAway, !shown:
			v.save(u, st)
		case !st.lastEdit.IsZero() && !gtx.Now.Before(st.lastEdit.Add(AutosaveIdle)):
			v.save(u, st)
		case !st.lastEdit.IsZero():
			u.wakeAt(st.lastEdit.Add(AutosaveIdle))
		}
	}
}

func (u *UI) saveAllEditors() {
	if u.state.Settings.Editor.Autosave == core.AutosaveOff {
		return
	}
	for _, st := range u.code.states {
		if st.dirty() {
			u.code.save(u, st)
		}
	}
	u.saveDiffEdit()
}

func (v *editorPane) tick(u *UI, gtx layout.Context) {
	tab, ok := u.state.ActiveTab()
	activePane := core.ID("")
	if ok && len(tab.Panes) > 0 {
		activePane = tab.Active().ID
	}
	v.closing = slices.DeleteFunc(v.closing, func(st *editorState) bool {
		v.followSave(u, st)
		return !st.savePending
	})
	for id, st := range v.states {
		if _, _, pane, ok := u.state.Pane(id); !ok || pane.Kind != core.PaneEditor {
			v.followSave(u, st)
			if st.savePending {
				v.closing = append(v.closing, st)
			}
			if st.path != "" && u.editorSrc != nil {
				u.editorSrc.UnwatchFile(st.wt, st.path)
			}
			v.closeDocument(u, st)
			delete(v.states, id)
			continue
		}
		if st.buf == nil {
			continue
		}
		v.followSave(u, st)
		v.sync(u, st, gtx)
		shown := id == activePane
		if st.wasShown && !shown {
			u.sink.Push(core.SetEditorPos{PaneID: id, Line: st.caret().Line + 1, Col: st.caret().Col})
			v.reportThreadMoves(u, st)
			st.dropNav()
		}
		st.wasShown = shown
		v.autosave(u, st, gtx, shown)
	}
}

func (u *UI) reportCaret() {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneEditor {
		return
	}
	pane := tab.Active()
	st, ok := u.code.states[pane.ID]
	if !ok || st.buf == nil || st.path != pane.Path || st.caret() == st.reported {
		return
	}
	st.reported = st.caret()
	u.sink.cmds = append(u.sink.cmds, core.SetEditorPos{PaneID: pane.ID, Line: st.reported.Line + 1, Col: st.reported.Col})
}

func (st *editorState) caret() buffer.Pos {
	if len(st.sels) == 0 {
		return buffer.Pos{}
	}
	return st.sels[min(st.primary, len(st.sels)-1)].Head
}

func (v *editorPane) layout(u *UI, gtx layout.Context, wt core.Worktree, pane core.Pane) layout.Dimensions {
	st := v.state(pane.ID)
	v.bind(u, st, wt, pane)
	v.measure(u, gtx)
	if v.showsImage(u, gtx, st) {
		return v.layoutImage(u, gtx, st)
	}
	v.followPast(u, st, pane)
	if st.past != nil {
		return v.layoutPast(u, gtx, st.past, wt)
	}
	v.sync(u, st, gtx)
	if st.buf == nil {
		if st.loadErr != "" {
			return u.emptyHint(gtx, "Cannot read "+pane.Path+": "+st.loadErr)
		}
		return u.loadingHint(gtx, "Reading "+path.Base(pane.Path)+"…")
	}
	v.runHighlight(u, st, gtx)
	v.runBranchMarks(u, st, gtx)
	v.syncThreads(u, st)
	v.openDocument(u, st)
	v.syncDocument(u, st, gtx)
	v.pollNav(u, st, wt, gtx)
	v.prefetchLadder(u, st)
	if on := u.vimOn(); on != st.vimWasOn {
		st.vimWasOn = on
		if on {
			v.vimTurnedOn(u, st)
		} else if st.vim.engine != nil {
			st.vim.engine.Reset()
		}
	}
	if pane.Goto != st.gotoSeen {
		st.gotoSeen = pane.Goto
		line := pane.Line
		if line <= 0 && st.sels == nil {
			line = 1
		}
		if line > 0 {
			at := st.buf.ClampPos(buffer.Pos{Line: line - 1, Col: pane.Col})
			jump := st.caret() != at
			if jump {
				st.setCaret(at)
			}
			st.revealCaret(v, gtx, jump)
			st.reported = st.caret()
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutMDBar(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutBatchBar(gtx, wt) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutSVGBar(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutFindBar(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutStrips(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutLangStrips(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutVimBanner(u, gtx, st) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			gtx.Constraints = layout.Exact(size)
			switch u.mdView(st) {
			case core.MDRendered:
				return v.layoutRenderedView(u, gtx, st, wt)
			case core.MDSplit:
				return v.layoutSplitView(u, gtx, st, wt)
			}
			st.rendered = false
			return v.layoutSource(u, gtx, st, wt, size)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutFindPanel(gtx, wt) }),
	)
}

func (v *editorPane) layoutStrips(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	switch {
	case st.conflict:
		return v.layoutConflict(u, gtx, st)
	case st.missing && !st.dirty():
		if d, ok := u.state.FileDeleted(st.wt, st.path); ok && d.Trashed != "" {
			return u.stripBar(gtx, "editor:missing", theme.TextDim, st.path+" was deleted and is in the Trash.", []stripAction{
				{id: "editor:restore", label: "Restore from the Trash", primary: true, do: func() {
					u.sink.Push(core.RestoreDeleted{WorktreeID: st.wt, Files: []core.TrashedFile{{Path: d.Path, Trashed: d.Trashed}}})
				}},
			})
		}
		return u.stripBar(gtx, "editor:missing", theme.TextDim, path.Base(st.path)+" was deleted on disk. Typing and saving brings it back.", nil)
	case st.saveErr != "":
		return u.stripBar(gtx, "editor:save-error", theme.Danger, "Could not save: "+st.saveErr, []stripAction{
			{id: "editor:retry-save", label: "Retry", primary: true, do: func() { st.saveErr = ""; v.save(u, st) }},
		})
	}
	return layout.Dimensions{}
}

func (v *editorPane) layoutSource(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, size image.Point) layout.Dimensions {
	switch st.wantFocus {
	case 2:
		st.wantFocus = 1
		u.wakeAt(gtx.Now)
	case 1:
		st.wantFocus = 0
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
		u.focusArea = areaPane
	}
	bw := v.blameWidth(u, gtx, st, size)
	text := image.Pt(size.X-bw, size.Y)
	off := op.Offset(image.Pt(bw, 0)).Push(gtx.Ops)
	tgtx := gtx
	tgtx.Constraints = layout.Exact(text)
	st.menu.layoutLazy(u, tgtx, func(gtx layout.Context) layout.Dimensions {
		v.handleInput(u, gtx, st, wt)
		v.draw(u, gtx, st, wt)
		return layout.Dimensions{Size: text}
	}, func() []menuItem { return v.menuItems(u, st, wt) })
	off.Pop()
	if bw > 0 {
		v.layoutBlame(u, gtx, st, wt, image.Pt(bw, size.Y))
	}
	return layout.Dimensions{Size: size}
}

func (v *editorPane) menuItems(u *UI, st *editorState, wt core.Worktree) []menuItem {
	items := v.baseMenuItems(u, st, wt)
	if mdOn(st) && st.rev == "" {
		task := menuItem{id: "editor-md-task", label: "Toggle Task", hint: u.hint(keymap.MarkdownTask), action: func() { v.markdownTask(u, st, time.Now()) }}
		items = slices.Insert(items, 4, task)
	}
	return items
}

func (v *editorPane) baseMenuItems(u *UI, st *editorState, wt core.Worktree) []menuItem {
	annotate := menuItem{id: "editor-annotate", label: "Annotate with Git Blame", hint: u.hint(keymap.EditorAnnotate),
		ticked: st.blame.on, disabled: !v.canBlame(u, st), action: func() { v.toggleBlame(u, st) }}
	annotate = u.needsGitAt(wt.ID, annotate)
	wrap := menuItem{id: "editor-soft-wrap", label: "Soft-Wrap Lines", hint: u.hint(keymap.EditorSoftWrap), ticked: u.editorWraps(st), tickSlot: true, action: func() { u.toggleEditorWrap(st) }}
	if st.rev != "" {
		return []menuItem{
			{id: "editor-copy", label: "Copy", hint: u.hint(keymap.EditCopy), action: func() { v.copy(u, st) }},
			{id: "editor-select-all", label: "Select All", hint: u.hint(keymap.EditSelectAll), action: func() { st.selectAll() }},
			separator(),
			annotate,
			wrap,
			separator(),
			{id: "editor-past-close", label: "Open Current File", action: func() { v.leavePast(u, st) }},
		}
	}
	items := []menuItem{
		{id: "editor-cut", label: "Cut", hint: "⌘X", action: func() { v.cut(u, st, time.Now()) }},
		{id: "editor-copy", label: "Copy", hint: u.hint(keymap.EditCopy), action: func() { v.copy(u, st) }},
		{id: "editor-paste", label: "Paste", hint: "⌘V", action: func() { st.wantPaste = true }},
		{id: "editor-select-all", label: "Select All", hint: u.hint(keymap.EditSelectAll), action: func() { st.selectAll() }},
	}
	if touched := st.changesTouched(); v.anyRangeSelected(st) && len(touched) > 1 {
		items = append(items, separator(),
			menuItem{id: "editor-rollback-change", label: fmt.Sprintf("Rollback %d Selected Changes", len(touched)), hint: u.hint(keymap.EditorRollbackLines),
				action: func() { v.rollbackChanges(u, st, touched, time.Now()) }},
			separator())
	} else if i := st.menuChange(); i >= 0 {
		items = append(items, separator(),
			menuItem{id: "editor-show-change", label: "Show Change", action: func() { st.vcs.open, st.vcs.at = true, i }},
			menuItem{id: "editor-rollback-change", label: "Rollback Change", hint: u.hint(keymap.EditorRollbackLines),
				action: func() { v.rollbackChanges(u, st, []int{i}, time.Now()) }},
			separator())
	}
	return append(items,
		menuItem{id: "editor-comment", label: "Comment on Lines…", hint: u.hint(keymap.EditorCommentLines), action: func() { u.commentOnEditorLines(st, wt) }},
		annotate,
		wrap,
		menuItem{id: "editor-goto-line", label: "Go to Line…", hint: u.hint(keymap.EditorGotoLine), action: func() { u.openGotoLine() }},
		menuItem{id: "editor-jump", label: "Open in System Editor", action: func() { u.sink.Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, st.path)}) }},
	)
}

func (st *editorState) menuChange() int {
	if !st.vcs.ok || st.menuLine < 0 {
		return -1
	}
	return st.vcs.changeAt(st.menuLine)
}
