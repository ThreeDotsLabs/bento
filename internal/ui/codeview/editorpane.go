package codeview

import (
	"fmt"
	"gioui.org/io/input"
	"image"
	"image/color"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const autosaveDelay = time.Second

const highlightDebounce = 120 * time.Millisecond

const reloadFlash = 4 * time.Second

type EditorPane struct {
	States                      map[core.ID]*EditorState
	marksWidth                  int
	segs                        []string
	Ink                         color.NRGBA
	Inked                       bool
	CellW, CellH, ascent, textH int
	pageLines                   int
	glyphRun                    uiview.CellRun
	cols                        []int
	fontSize                    unit.Sp
	fontFamily, fontWeight      string
	metric                      unit.Metric
	altTap                      time.Time
	altArmed                    bool
	hosted                      bool
	typedIn                     analytics.Where
	discarded                   map[*EditorState]uint64
	closing                     []*EditorState
}

type EditorState struct {
	wrote       func()
	Tag         int
	paneID      core.ID
	Wt          core.ID
	Path        string
	readOnly    bool
	editCounted bool

	Buf        *buffer.Buffer
	Sels       []buffer.Selection
	hint       *caretHint
	problems   map[int][]lang.Diagnostic
	problemsOf []lang.Diagnostic
	probe      problemPointer
	hand       kit.Pointed
	vbar, hbar widget.Scrollbar
	Primary    int

	diskVersion     string
	loaded          bool
	missing         bool
	loadErr         string
	Conflict        bool
	conflictGone    bool
	conflictText    string
	conflictVer     string
	conflictWho     string
	conflictAsked   time.Time
	conflictLines   int
	conflictCounted conflictCount
	savedVersion    uint64
	SavePending     bool
	SaveErr         string
	dropped         bool
	droppedAt       uint64

	hl         highlight.Highlighter
	hlPlain    bool
	Spans      [][]highlight.Span
	spansVer   uint64
	spansGen   uint64
	spansPlain bool
	HlRunning  bool
	HlAgain    bool
	HlDue      time.Time
	hlResult   chan hlResult

	ScrollY, ScrollX int
	viewW, viewH     int
	GutterW          int

	changed       map[int]bool
	changedVer    uint64
	vcs           vcsMarks
	BranchMarks   map[int]buffer.LineMark
	branchHave    bool
	branchBase    string
	branchMissing bool
	branchLines   []string
	branchStale   bool
	branchSeen    uint64
	branchDue     time.Time
	branchRunning bool
	branchResult  chan branchResult
	Flash         buffer.Range
	FlashUntil    time.Time

	lastEdit  time.Time
	lastInput time.Time
	ime       kit.IME
	gotoSeen  int
	reported  buffer.Pos
	wasShown  bool
	Focused   bool

	plus      editorPlus
	dragging  bool
	dragSel   int
	dragPt    imagePoint
	dragStep  time.Time
	dragRest  f32.Point
	clicks    int
	lastClick time.Time
	clickPos  buffer.Pos

	Find                                     findview.FindBar
	Matches                                  []editorMatch
	matchVer                                 uint64
	seek                                     bool
	replace                                  bool
	replaceWith                              widget.Editor
	wantPaste                                bool
	replaceBtn, replaceAllBtn, toggleReplace widget.Clickable
	PendingReveal, PendingCentre             bool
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
	colDrag              bool
	colAnchor            buffer.Pos
	colMoved             bool
	docOpen              bool
	docVersion           uint64
	nav                  *navRequest
	format               *formatRequest
	saving               *formatSave
	formatSaid           statusWord
	docs                 *docsPopup
	fail                 *askFail
	waitRestart, waitLog widget.Clickable
	sem                  [][]highlight.Span
	semVer               uint64
	semSpansGen          uint64
	semServer            [][]highlight.Span
	semStale             bool
	vim                  vimState
	vimChipBtn           kit.ActionClick
	vimMenu              menus.Menu
	vimUndoOnTurnOn      int
	vimWasOn             bool

	menu       menus.Menu
	menuLine   int
	menuWord   buffer.Pos
	menuOnWord bool

	blame       blameView
	past        *EditorState
	root        *EditorState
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
	conflictOf  *EditorState
	wantFocus   int

	Doc         *DiffPane
	docVer      uint64
	Rendered    bool
	Live        bool
	docFocused  bool
	lastEditing string
	nudged      bool
	toolbar     mdToolbar
	split       splitState
	shownMD     string
	live        *mdLive

	boxEnd mdBoxEnd

	Words wordCount

	img       ImageView
	svgSource bool
	svgBtns   [2]widget.Clickable
}

type editorMatch struct{ r buffer.Range }

type hlResult struct {
	version uint64
	spans   [][]highlight.Span
	plain   bool
}

func (v *EditorPane) State(id core.ID) *EditorState {
	if v.States == nil {
		v.States = map[core.ID]*EditorState{}
	}
	st, ok := v.States[id]
	if !ok {
		st = &EditorState{paneID: id, Primary: 0, changed: map[int]bool{}, menuLine: -1}
		v.States[id] = st
	}
	return st
}

func (u *CodeView) EditorFontSize() unit.Sp {
	if s := u.State().Settings.Editor.FontSize; s > 0 {
		return unit.Sp(s)
	}
	if s := u.State().Settings.DiffFontSize; s > 0 {
		return unit.Sp(s)
	}
	return editorDefaultSize
}

const editorDefaultSize unit.Sp = 13

func (u *CodeView) EditorWeight() string {
	if w := u.State().Settings.Editor.FontWeight; w != "" {
		return w
	}
	return theme.DefaultEditorWeight
}

func (u *CodeView) EditorFont(gtx layout.Context, bold bool) font.Font {
	return uiview.Blended(gtx, theme.MonoFont(u.State().Settings.TerminalFont, u.EditorWeight(), bold), u.EditorFontSize(), theme.Current() == theme.Dark, u.State().Settings.TerminalThickness)
}

func (u *CodeView) DiffFont(gtx layout.Context, bold bool) font.Font {
	st := u.State().Settings
	return uiview.Blended(gtx, theme.MonoFont(st.TerminalFont, st.TerminalWeight, bold), u.DiffFontSize(), theme.Current() == theme.Dark, st.TerminalThickness)
}

func (u *CodeView) ActiveEditor() (*EditorState, core.Worktree, bool) {
	tab, ok := u.State().ActiveTab()
	if !ok || tab.Kind() != core.PaneEditor {
		return nil, core.Worktree{}, false
	}
	wt, _ := u.State().ActiveWorktree()
	return u.Code.State(tab.Active().ID).Shown(), wt, true
}

func (u *CodeView) EditorFocused() bool {
	st, _, ok := u.ActiveEditor()
	return ok && st.Focused && u.FocusArea() == uiview.AreaPane
}

func (v *EditorPane) bind(u *CodeView, st *EditorState, wt core.Worktree, pane core.Pane) {
	if st.Wt == wt.ID && st.Path == pane.Path {
		return
	}
	if st.Path != "" && u.EditorSrc() != nil {
		u.EditorSrc().UnwatchFile(st.Wt, st.Path)
	}
	v.closeDocument(u, st)
	*st = EditorState{Tag: st.Tag, paneID: pane.ID, Wt: wt.ID, Path: pane.Path, changed: map[int]bool{}, gotoSeen: -1, menuLine: -1}
	st.Find.Query.SingleLine, st.Find.Query.Submit = true, true
	st.readOnly = pane.ReadOnly
	if u.EditorSrc() != nil {
		u.EditorSrc().WatchFile(wt.ID, pane.Path)
	}
	st.hlPlain = u.State().Settings.Editor.MarkdownPlainSource
	st.hl = sourceHighlighter(pane.Path, st.hlPlain)
}

func sourceHighlighter(path string, plain bool) highlight.Highlighter {
	hl := highlight.ForPath(path)
	if md, ok := hl.(highlight.Markdown); ok && plain {
		return md.Chroma
	}
	return hl
}

func (v *EditorPane) sync(u *CodeView, st *EditorState, gtx layout.Context) {
	if u.EditorSrc() == nil {
		return
	}
	text, version, state, msg := u.EditorSrc().ReadFile(st.Wt, st.Path)
	switch state {
	case core.FileLoading:
		return
	case core.FileError:
		st.loadErr = msg
		if st.Buf == nil {
			st.Buf = buffer.New("")
			st.loaded = true
			st.Sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
		}
		return
	case core.FileMissing:
		if st.Buf == nil {
			st.Buf = buffer.New("")
			st.loaded, st.missing = true, true
			st.Sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
			st.diskVersion = version
		} else if !st.missing && st.diskVersion != version {
			st.missing = true
			st.diskVersion = version
			if st.Buf.Dirty() && !st.SavePending {
				v.raiseConflict(u, st, "", version, true)
			}
		} else if st.Conflict && st.conflictGone && !st.Buf.Dirty() {
			v.dropConflict(st)
		}
		return
	}
	st.loadErr, st.missing = "", false
	if st.Buf == nil {
		st.Buf = buffer.New(text)
		st.loaded = true
		st.diskVersion = version
		st.Sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
		st.savedVersion = st.Buf.Version()
		v.scheduleHighlight(st, gtx)
		return
	}
	if version == st.diskVersion {
		return
	}
	if st.SavePending {
		return
	}
	if st.Buf.Dirty() {
		v.raiseConflict(u, st, text, version, false)
		return
	}
	if st.wasShown && st.liveOn() && st.live.holdsRows(gtx) {
		u.WakeAt(gtx.Now.Add(livePoll))
		return
	}
	v.reload(u, st, gtx, text, version)
}

func (v *EditorPane) reload(u *CodeView, st *EditorState, gtx layout.Context, text, version string) {
	edits := st.Buf.Replace(text, st.Sels)
	st.lastEdit = gtx.Now
	st.diskVersion = version
	v.dropConflict(st)
	st.Buf.MarkSaved()
	st.savedVersion = st.Buf.Version()
	st.Sels = mapSelections(st.Sels, edits, st.Buf)
	st.keepLiveTop(edits)
	if r, ok := insertedLines(edits); ok {
		st.Flash, st.FlashUntil = r, gtx.Now.Add(reloadFlash)
		u.WakeAt(st.FlashUntil)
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

func (v *EditorPane) scheduleHighlight(st *EditorState, gtx layout.Context) {
	if st.hl == nil {
		return
	}
	if _, none := st.hl.(highlight.None); none {
		return
	}
	st.HlDue = gtx.Now.Add(highlightDebounce)
}

func (st *EditorState) takeSpans(spans [][]highlight.Span, version uint64, plain bool) {
	st.Spans, st.spansVer, st.spansPlain = spans, version, plain
	st.spansGen++
}

func (v *EditorPane) runHighlight(u *CodeView, st *EditorState, gtx layout.Context) {
	if plain := u.State().Settings.Editor.MarkdownPlainSource; plain != st.hlPlain {
		st.hlPlain = plain
		st.hl = sourceHighlighter(st.Path, plain)
		st.HlAgain = true
	}
	if st.hlResult != nil {
		select {
		case r := <-st.hlResult:
			st.HlRunning = false
			if r.version == st.Buf.Version() && r.plain == st.hlPlain {
				st.takeSpans(r.spans, r.version, r.plain)
			} else {
				st.HlAgain = true
			}
		default:
		}
	}
	if st.HlDue.IsZero() && !st.HlAgain {
		return
	}
	if st.HlRunning {
		u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	if !st.HlDue.IsZero() && gtx.Now.Before(st.HlDue) {
		u.WakeAt(st.HlDue)
		return
	}
	st.HlDue, st.HlAgain = time.Time{}, false
	if st.spansVer == st.Buf.Version() && st.Spans != nil && st.spansPlain == st.hlPlain {
		return
	}
	lines := make([]string, st.Buf.LineCount())
	for i := range lines {
		lines[i] = st.Buf.Line(i)
	}
	version := st.Buf.Version()
	hl, plain := st.hl, st.hlPlain
	if st.hlResult == nil {
		st.hlResult = make(chan hlResult, 1)
	}
	ch := st.hlResult
	st.HlRunning = true
	crash.Go("highlighting "+st.Path, func() {
		ch <- hlResult{version: version, spans: hl.Highlight(lines), plain: plain}
	})
}

const EditorBalloonTime = 6 * time.Second

func (u *CodeView) editorFailed(title, body string) {
	u.editorBalloon(title, body, core.NoticeLineFailed, false)
}

func (u *CodeView) editorSaid(title, body string) {
	u.editorBalloon(title, body, core.NoticeLinePlain, true)
}

func (u *CodeView) editorKept(title, body string) {
	u.editorBalloon(title, body, core.NoticeLineFailed, false)
}

func (u *CodeView) editorBalloon(title, body string, line core.NoticeLine, timed bool) {
	n := core.Notice{Title: title, Body: body, Line: line}
	if timed {
		n.Until = u.Now().Add(EditorBalloonTime)
	}
	u.Sink().Push(core.AddNotice{Notice: n})
}

func (st *EditorState) shiftSpans(edits []buffer.Edit) {
	if st.Spans == nil {
		return
	}
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		from, to := e.Range.Start.Line, e.Range.End.Line
		n := strings.Count(e.Text, "\n")
		if from > len(st.Spans) {
			continue
		}
		if from == to && n == 0 {
			if from < len(st.Spans) {
				st.Spans[from] = SpansAfterEdit(st.Spans[from], e.Range.Start.Col, e.Range.End.Col, utf8.RuneCountInString(e.Text))
			}
			continue
		}
		to = min(to, len(st.Spans)-1)
		rest := append([][]highlight.Span(nil), st.Spans[to+1:]...)
		st.Spans = st.Spans[:from]
		for range n + 1 {
			st.Spans = append(st.Spans, nil)
		}
		st.Spans = append(st.Spans, rest...)
	}
	st.spansGen++
}

func SpansAfterEdit(spans []highlight.Span, from, to, n int) []highlight.Span {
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

func (st *EditorState) changedLines() map[int]bool {
	if st.Buf == nil || !st.Buf.Dirty() {
		return nil
	}
	if st.changed == nil || st.changedVer != st.Buf.Version() {
		st.changed = map[int]bool{}
		for _, l := range st.Buf.ChangedLines() {
			st.changed[l] = true
		}
		st.changedVer = st.Buf.Version()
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

func (v *EditorPane) runBranchMarks(u *CodeView, st *EditorState, gtx layout.Context) {
	r, ok := u.Branches().(branchBaseReader)
	if !ok {
		return
	}
	text, missing, ok := r.BranchBaseFile(st.Wt, st.Path)
	if !ok {
		st.BranchMarks, st.branchHave = nil, false
		return
	}
	version := st.Buf.Version()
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
				st.BranchMarks, st.branchStale = res.marks, false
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
		u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	if gtx.Now.Before(st.branchDue) {
		u.WakeAt(st.branchDue)
		return
	}
	if st.branchResult == nil {
		st.branchResult = make(chan branchResult, 1)
	}
	ch, base, old, lines := st.branchResult, st.branchBase, st.branchLines, st.Buf.Lines()
	st.branchRunning = true
	u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
	crash.Go("branch marks "+st.Path, func() {
		ch <- branchResult{version: version, base: base, marks: buffer.LineMarks(old, lines)}
	})
}

func (st *EditorState) shiftMarks(edits []buffer.Edit) {
	if st.BranchMarks == nil {
		return
	}
	next := make(map[int]buffer.LineMark, len(st.BranchMarks))
	for line, mark := range st.BranchMarks {
		next[buffer.MapPos(buffer.Pos{Line: line}, edits, buffer.Left).Line] = mark
	}
	for _, r := range buffer.InsertedRanges(edits) {
		for l := r.Start.Line; l <= r.End.Line; l++ {
			if next[l] == 0 || next[l] == buffer.LineDeleted {
				next[l] = buffer.LineModified
			}
		}
	}
	st.BranchMarks = next
}

func (st *EditorState) Dirty() bool {
	return st.Buf != nil && st.Buf.Dirty()
}

func (v *EditorPane) save(u *CodeView, st *EditorState) bool {
	return v.saveAs(u, st, true)
}

func (v *EditorPane) saveAs(u *CodeView, st *EditorState, format bool) bool {
	if u.EditorSrc() == nil || st.Buf == nil || st.SavePending {
		return true
	}
	v.checkDisk(u, st)
	if st.Conflict {
		v.AskConflict(u, st)
		return false
	}
	if !st.Dirty() && !st.missing {
		return true
	}
	if format && v.formatAtSave(u, st) {
		st.SavePending, st.SaveErr = true, ""
		return true
	}
	v.write(u, st)
	return true
}

func (v *EditorPane) write(u *CodeView, st *EditorState) {
	st.SavePending, st.SaveErr = true, ""
	st.savedVersion = st.Buf.Version()
	v.reportThreadMoves(u, st)
	u.EditorSrc().SaveFile(st.Wt, st.Path, st.Buf.Text())
	if st.wrote != nil {
		st.wrote()
	}
	if u.LangSrc != nil && st.docOpen {
		if st.docVersion != st.Buf.Version() {
			st.docVersion = st.Buf.Version()
			u.LangSrc.ChangeDocument(st.Wt, st.Path, st.Buf.Text())
		}
		u.LangSrc.SavedDocument(st.Wt, st.Path)
	}
}

func (v *EditorPane) followSave(u *CodeView, st *EditorState) {
	if msg := v.landSave(u, st); msg != "" {
		u.editorKept("Could not save "+path.Base(st.Path), msg)
	}
}

func (v *EditorPane) landSave(u *CodeView, st *EditorState) (failed string) {
	if !st.SavePending || u.EditorSrc() == nil || st.saving != nil {
		return ""
	}
	saving, msg, _ := u.EditorSrc().SaveState(st.Wt, st.Path)
	if saving {
		return ""
	}
	st.SavePending = false
	if msg != "" {
		st.SaveErr = msg
		return msg
	}
	if _, version, _, _ := u.EditorSrc().ReadFile(st.Wt, st.Path); version != "" {
		st.diskVersion = version
	}
	st.missing = false
	if st.Buf.Version() == st.savedVersion {
		st.Buf.MarkSaved()
	}
	return ""
}

func (v *EditorPane) autosave(u *CodeView, st *EditorState, gtx layout.Context, shown bool) {
	if !st.Dirty() || st.SavePending || st.Conflict {
		return
	}
	mode := u.State().Settings.Editor.Autosave
	switch mode {
	case core.AutosaveOff:
		return
	case core.AutosaveDelay:
		if due := st.lastEdit.Add(autosaveDelay); !gtx.Now.Before(due) {
			v.saveAs(u, st, false)
		} else {
			u.WakeAt(due)
		}
	case core.AutosaveFocus:
		if !st.Focused {
			v.save(u, st)
		}
	case core.AutosaveWindow:
		if u.State().WindowAway {
			v.save(u, st)
		}
	default:
		switch {
		case u.State().WindowAway, !shown:
			v.save(u, st)
		case !st.lastEdit.IsZero() && !gtx.Now.Before(st.lastEdit.Add(uiview.AutosaveIdle)):
			v.saveAs(u, st, false)
		case !st.lastEdit.IsZero():
			u.WakeAt(st.lastEdit.Add(uiview.AutosaveIdle))
		}
	}
}

func (u *CodeView) SaveAllEditors() {
	if u.State().Settings.Editor.Autosave == core.AutosaveOff {
		return
	}
	for _, st := range u.Code.States {
		if st.Dirty() {
			u.Code.save(u, st)
		}
	}
	u.saveDiffEdit()
}

func (v *EditorPane) Tick(u *CodeView, gtx layout.Context) {
	tab, ok := u.State().ActiveTab()
	activePane := core.ID("")
	if ok && len(tab.Panes) > 0 {
		activePane = tab.Active().ID
	}
	v.closing = slices.DeleteFunc(v.closing, func(st *EditorState) bool {
		v.pollFormatSave(u, st)
		v.followSave(u, st)
		return !st.SavePending
	})
	for id, st := range v.States {
		if _, _, pane, ok := u.State().Pane(id); !ok || pane.Kind != core.PaneEditor {
			v.followSave(u, st)
			if st.SavePending {
				v.closing = append(v.closing, st)
			}
			if st.Path != "" && u.EditorSrc() != nil {
				u.EditorSrc().UnwatchFile(st.Wt, st.Path)
			}
			st.dropNav()
			v.closeDocument(u, st)
			delete(v.States, id)
			continue
		}
		if st.Buf == nil {
			continue
		}
		v.pollFormatSave(u, st)
		v.followSave(u, st)
		v.sync(u, st, gtx)
		shown := id == activePane
		if st.wasShown && !shown {
			u.Sink().Push(core.SetEditorPos{PaneID: id, Line: st.Caret().Line + 1, Col: st.Caret().Col})
			v.reportThreadMoves(u, st)
			st.dropNav()
		}
		st.wasShown = shown
		v.autosave(u, st, gtx, shown)
	}
}

func (u *CodeView) ReportCaret() {
	tab, ok := u.State().ActiveTab()
	if !ok || tab.Kind() != core.PaneEditor {
		return
	}
	pane := tab.Active()
	st, ok := u.Code.States[pane.ID]
	if !ok || st.Buf == nil || st.Path != pane.Path || st.Caret() == st.reported {
		return
	}
	st.reported = st.Caret()
	u.Sink().Cmds = append(u.Sink().Cmds, core.SetEditorPos{PaneID: pane.ID, Line: st.reported.Line + 1, Col: st.reported.Col})
}

func (st *EditorState) Caret() buffer.Pos {
	if len(st.Sels) == 0 {
		return buffer.Pos{}
	}
	return st.Sels[min(st.Primary, len(st.Sels)-1)].Head
}

func (v *EditorPane) Layout(u *CodeView, gtx layout.Context, wt core.Worktree, pane core.Pane) layout.Dimensions {
	st := v.State(pane.ID)
	v.bind(u, st, wt, pane)
	v.Measure(u, gtx)
	if v.showsImage(u, gtx, st) {
		return v.layoutImage(u, gtx, st)
	}
	v.followPast(u, st, pane)
	if st.past != nil {
		return v.layoutPast(u, gtx, st.past, wt)
	}
	v.sync(u, st, gtx)
	if st.Buf == nil {
		if st.loadErr != "" {
			return u.EmptyHint(gtx, "Cannot read "+pane.Path+": "+st.loadErr)
		}
		return u.LoadingHint(gtx, "Reading "+path.Base(pane.Path)+"…", u.readLoad(wt.ID, "bento is reading", path.Base(pane.Path), "load/file"))
	}
	v.runHighlight(u, st, gtx)
	v.runBranchMarks(u, st, gtx)
	v.syncThreads(u, st)
	v.openDocument(u, st)
	v.syncDocument(u, st, gtx)
	v.pollNav(u, st, wt, gtx)
	v.pollFormat(u, st, gtx)
	v.prefetchLadder(u, st)
	if on := u.VimOn(); on != st.vimWasOn {
		st.vimWasOn = on
		if on {
			v.vimTurnedOn(u, st)
		} else if st.vim.engine != nil {
			st.vim.engine.Reset()
		}
	}
	if pane.Goto != st.gotoSeen {
		opened := st.gotoSeen < 0 && pane.Goto == 0
		st.gotoSeen = pane.Goto
		line := pane.Line
		if line <= 0 && st.Sels == nil {
			line = 1
		}
		if line > 0 {
			at := st.Buf.ClampPos(buffer.Pos{Line: line - 1, Col: pane.Col})
			jump := st.Caret() != at
			if jump {
				st.SetCaret(at)
			}
			if pane.GotoEnd > pane.Col {
				end := st.Buf.ClampPos(buffer.Pos{Line: line - 1, Col: pane.GotoEnd})
				st.Sels, st.Primary = []buffer.Selection{{Anchor: at, Head: end, Goal: -1}}, 0
				jump = true
			}
			st.revealCaret(v, gtx, jump)
			st.reported = st.Caret()
			if !opened && mdOn(st) && (jump || !pane.Returned) {
				st.liveState().jump(jump)
			} else if opened && pane.Line > 0 && mdOn(st) {
				st.liveState().placed = true
			}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutMDBar(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.LayoutBatchBar(gtx, wt) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutSVGBar(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutFindBar(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutStrips(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutLangStrips(u, gtx, st) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutVimBanner(u, gtx, st) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			gtx.Constraints = layout.Exact(size)
			view := u.mdView(st)
			st.Live = view == core.MDLive
			if before := st.shownMD; view != before {
				st.shownMD = view
				if st.Live {
					st.arriveLive(before)
				} else {
					st.leftLive(before, view)
				}
			} else if st.live != nil {
				st.live.jumped = false
			}
			if view != core.MDRendered {
				st.lastEditing = view
			}
			switch view {
			case core.MDRendered, core.MDLive:
				return v.layoutRenderedView(u, gtx, st, wt)
			case core.MDSplit:
				return v.layoutSplitView(u, gtx, st, wt)
			}
			st.Rendered = false
			return v.layoutSource(u, gtx, st, wt, size)
		}),
	)
}

func (v *EditorPane) layoutStrips(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	switch {
	case st.Conflict:
		return v.layoutConflict(u, gtx, st)
	case st.missing && !st.Dirty():
		if d, ok := u.State().FileDeleted(st.Wt, st.Path); ok && d.Trashed != "" {
			return u.stripBar(gtx, "editor:missing", theme.TextDim, st.Path+" was deleted and is in the Trash.", []uiview.StripAction{
				{Id: "editor:restore", Label: "Restore from the Trash", Primary: true, Do: func() {
					u.Sink().Push(core.RestoreDeleted{WorktreeID: st.Wt, Files: []core.TrashedFile{{Path: d.Path, Trashed: d.Trashed}}})
				}},
			})
		}
		return u.stripBar(gtx, "editor:missing", theme.TextDim, path.Base(st.Path)+" was deleted on disk. Typing and saving brings it back.", nil)
	case st.SaveErr != "":
		return u.stripBar(gtx, "editor:save-error", theme.Danger, "Could not save: "+st.SaveErr, []uiview.StripAction{
			{Id: "editor:retry-save", Label: "Retry", Primary: true, Do: func() { st.SaveErr = ""; v.save(u, st) }},
		})
	}
	return layout.Dimensions{}
}

func (v *EditorPane) layoutSource(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, size image.Point) layout.Dimensions {
	switch st.wantFocus {
	case 2:
		st.wantFocus = 1
		u.WakeAt(gtx.Now)
	case 1:
		st.wantFocus = 0
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		u.SetFocusArea(uiview.AreaPane)
	}
	bw := v.blameWidth(u, gtx, st, size)
	text := image.Pt(size.X-bw, size.Y)
	off := op.Offset(image.Pt(bw, 0)).Push(gtx.Ops)
	tgtx := gtx
	tgtx.Constraints = layout.Exact(text)
	st.menu.LayoutLazy(u.MenusOf(), tgtx, func(gtx layout.Context) layout.Dimensions {
		v.handleInput(u, gtx, st, wt)
		v.draw(u, gtx, st, wt)
		return layout.Dimensions{Size: text}
	}, func() []menus.MenuItem { return v.MenuItems(u, st, wt) })
	off.Pop()
	if bw > 0 {
		v.layoutBlame(u, gtx, st, wt, image.Pt(bw, size.Y))
	}
	return layout.Dimensions{Size: size}
}

func (v *EditorPane) MenuItems(u *CodeView, st *EditorState, wt core.Worktree) []menus.MenuItem {
	if st.liveOn() {
		return v.liveMenuItems(u, st, wt)
	}
	items := v.baseMenuItems(u, st, wt)
	if mdOn(st) && st.rev == "" {
		task := menus.MenuItem{Id: "editor-md-task", Label: "Toggle Task", Hint: u.Hint(keymap.MarkdownTask), Of: keymap.MarkdownTask, Action: func() { v.markdownTask(u, st, time.Now()) }}
		items = slices.Insert(items, 4, task)
	}
	return items
}

func (v *EditorPane) baseMenuItems(u *CodeView, st *EditorState, wt core.Worktree) []menus.MenuItem {
	annotate := menus.MenuItem{Id: "editor-annotate", Label: "Annotate with Git Blame", Hint: u.Hint(keymap.EditorAnnotate), Of: keymap.EditorAnnotate,
		Ticked: st.blame.on, Disabled: !v.canBlame(u, st), Line: v.blameWhy(u, st), Action: func() { v.toggleBlame(u, st) }}
	annotate = u.NeedsGitAt(wt.ID, annotate)
	wrap := menus.MenuItem{Id: "editor-soft-wrap", Label: "Soft-Wrap Lines", Hint: u.Hint(keymap.EditorSoftWrap), Of: keymap.EditorSoftWrap, Ticked: u.editorWraps(st), TickSlot: true, Action: func() { u.toggleEditorWrap(st) }}
	if st.rev != "" {
		return []menus.MenuItem{
			{Id: "editor-copy", Label: "Copy", Hint: u.Hint(keymap.EditCopy), Of: keymap.EditCopy, Action: func() { v.Copy(u, st) }},
			{Id: "editor-select-all", Label: "Select All", Hint: u.Hint(keymap.EditSelectAll), Of: keymap.EditSelectAll, Action: func() { st.SelectAll() }},
			menus.Separator(),
			annotate,
			wrap,
			menus.Separator(),
			{Id: "editor-past-close", Label: "Open Current File", Action: func() { v.leavePast(u, st) }},
		}
	}
	items := []menus.MenuItem{
		{Id: "editor-cut", Label: "Cut", Hint: keymap.Spell("⌘X"), Action: func() { v.cut(u, st, time.Now()) }},
		{Id: "editor-copy", Label: "Copy", Hint: u.Hint(keymap.EditCopy), Of: keymap.EditCopy, Action: func() { v.Copy(u, st) }},
		{Id: "editor-paste", Label: "Paste", Hint: keymap.Spell("⌘V"), Action: func() { st.wantPaste = true }},
		{Id: "editor-select-all", Label: "Select All", Hint: u.Hint(keymap.EditSelectAll), Of: keymap.EditSelectAll, Action: func() { st.SelectAll() }},
		menus.Separator(),
	}
	items = append(items, v.reformatItems(u, st)...)
	items = append(items, menus.Separator())
	if touched := st.changesTouched(); v.anyRangeSelected(st) && len(touched) > 1 {
		items = append(items,
			menus.MenuItem{Id: "editor-rollback-change", Label: fmt.Sprintf("Rollback %d Selected Changes", len(touched)), Hint: u.Hint(keymap.EditorRollbackLines), Of: keymap.EditorRollbackLines,
				Action: func() { v.rollbackChanges(u, st, touched, time.Now()) }},
			menus.Separator())
	} else if i := st.menuChange(); i >= 0 {
		items = append(items,
			menus.MenuItem{Id: "editor-show-change", Label: "Show Change", Action: func() { st.vcs.open, st.vcs.at = true, i }},
			menus.MenuItem{Id: "editor-rollback-change", Label: "Rollback Change", Hint: u.Hint(keymap.EditorRollbackLines), Of: keymap.EditorRollbackLines,
				Action: func() { v.rollbackChanges(u, st, []int{i}, time.Now()) }},
			menus.Separator())
	}
	return append(items,
		menus.MenuItem{Id: "editor-comment", Label: "Comment on Lines…", Hint: u.Hint(keymap.EditorCommentLines), Of: keymap.EditorCommentLines, Action: func() { u.commentOnEditorLines(st, wt) }},
		annotate,
		wrap,
		menus.MenuItem{Id: "editor-goto-line", Label: "Go to Line…", Hint: u.Hint(keymap.EditorGotoLine), Of: keymap.EditorGotoLine, Action: func() { u.OpenGotoLine() }},
		onMac(menus.MenuItem{Id: "editor-jump", Label: "Open in System Editor", Action: func() { u.Sink().Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, st.Path)}) }}, u.State().OnRemEnvWhy(wt.Path)),
	)
}

func (v *EditorPane) liveMenuItems(u *CodeView, st *EditorState, wt core.Worktree) []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "editor-cut", Label: "Cut", Hint: keymap.Spell("⌘X"), Action: func() { v.liveCut(u, st, time.Now()) }},
		{Id: "editor-copy", Label: "Copy", Hint: u.Hint(keymap.EditCopy), Of: keymap.EditCopy, Action: func() { v.Copy(u, st) }},
		{Id: "editor-copy-plain", Label: "Copy as Plain Text", Hint: u.Hint(keymap.MarkdownCopyPlain), Of: keymap.MarkdownCopyPlain, Action: func() { v.copyPlain(u, st) }},
		{Id: "editor-paste", Label: "Paste", Hint: keymap.Spell("⌘V"), Action: func() { st.wantPaste = true }},
		{Id: "editor-md-task", Label: "Toggle Task", Hint: u.Hint(keymap.MarkdownTask), Of: keymap.MarkdownTask, Action: func() { v.liveStyle(u, st, keymap.MarkdownTask, time.Now()) }},
		{Id: "editor-select-all", Label: "Select All", Hint: u.Hint(keymap.EditSelectAll), Of: keymap.EditSelectAll, Action: func() { st.SelectAll() }},
		menus.Separator(),
		{Id: "editor-goto-line", Label: "Go to Line…", Hint: u.Hint(keymap.EditorGotoLine), Of: keymap.EditorGotoLine, Action: func() { u.OpenGotoLine() }},
		onMac(menus.MenuItem{Id: "editor-jump", Label: "Open in System Editor", Action: func() { u.Sink().Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, st.Path)}) }}, u.State().OnRemEnvWhy(wt.Path)),
	}
}

func onMac(it menus.MenuItem, why string) menus.MenuItem {
	if why != "" {
		it.Disabled, it.Line, it.Action = true, why, nil
	}
	return it
}

func (st *EditorState) menuChange() int {
	if !st.vcs.ok || st.menuLine < 0 {
		return -1
	}
	return st.vcs.changeAt(st.menuLine)
}

func (u *CodeView) FindOverlay(wt core.ID) map[string]string {
	out := map[string]string{}
	for _, st := range u.Code.States {
		if st.Wt == wt && st.Buf != nil && st.Dirty() {
			out[st.Path] = st.Buf.Text()
		}
	}
	if st := u.DiffRef().Edit.St; st != nil && st.Wt == wt && st.Dirty() {
		out[st.Path] = st.Buf.Text()
	}
	return out
}

func (u *CodeView) ActiveSelectionLine() (string, bool) {
	st, _, ok := u.ActiveEditor()
	if !ok || st.Buf == nil {
		return "", false
	}
	s := st.Sels[min(st.Primary, len(st.Sels)-1)]
	if s.Range().Empty() || s.Range().Start.Line != s.Range().End.Line {
		return "", false
	}
	return st.Buf.Slice(s.Range()), true
}

func (u *CodeView) TextHasKeys(s input.Source) bool {
	if st, _, ok := u.ActiveEditor(); ok && s.Focused(&st.Tag) {
		return true
	}
	if st := u.DiffRef().Edit.St; st != nil && s.Focused(&st.Tag) {
		return true
	}
	return false
}
