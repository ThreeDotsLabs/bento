package core

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
)

const PaneEditor PaneKind = "editor"

type EditorSettings struct {
	OpenInNewTab            bool              `json:"openInNewTab,omitempty"`
	NoHoverDocs             bool              `json:"noHoverDocs,omitempty"`
	FormatOnSave            []string          `json:"formatOnSave,omitempty"`
	Autosave                string            `json:"autosave,omitempty"`
	NoModifiedMark          bool              `json:"noModifiedMark,omitempty"`
	FontSize                float64           `json:"fontSize,omitempty"`
	FontWeight              string            `json:"fontWeight,omitempty"`
	SoftWrap                bool              `json:"softWrap,omitempty"`
	Wrap                    string            `json:"wrap,omitempty"`
	WrapPatterns            string            `json:"wrapPatterns,omitempty"`
	WrapNoIndent            bool              `json:"wrapNoIndent,omitempty"`
	Vim                     bool              `json:"vim,omitempty"`
	VimYanksOnly            bool              `json:"vimYanksOnly,omitempty"`
	VimHintsOff             bool              `json:"vimHintsOff,omitempty"`
	VimBannerOff            bool              `json:"vimBannerOff,omitempty"`
	VimNudgesOff            bool              `json:"vimNudgesOff,omitempty"`
	UsagesPopup             bool              `json:"usagesPopup,omitempty"`
	FindPanel               bool              `json:"findPanel,omitempty"`
	MarkdownView            string            `json:"markdownView,omitempty"`
	MarkdownFullWidth       bool              `json:"markdownFullWidth,omitempty"`
	MarkdownFace            string            `json:"markdownFace,omitempty"`
	MarkdownSizeFixed       float64           `json:"markdownSizeFixed,omitempty"`
	MarkdownSizeStep        int               `json:"markdownSizeStep,omitempty"`
	MarkdownWidth           string            `json:"markdownWidth,omitempty"`
	MarkdownNoOutline       bool              `json:"markdownNoOutline,omitempty"`
	MarkdownNoImages        bool              `json:"markdownNoImages,omitempty"`
	MarkdownNoRemoteImages  bool              `json:"markdownNoRemoteImages,omitempty"`
	MarkdownPlainSource     bool              `json:"markdownPlainSource,omitempty"`
	NoWordCount             bool              `json:"noWordCount,omitempty"`
	InlineBlame             bool              `json:"inlineBlame,omitempty"`
	MarkdownNoSmartLists    bool              `json:"markdownNoSmartLists,omitempty"`
	MarkdownNoRenumber      bool              `json:"markdownNoRenumber,omitempty"`
	MarkdownNoBracketPair   bool              `json:"markdownNoBracketPair,omitempty"`
	MarkdownNoWrapSelection bool              `json:"markdownNoWrapSelection,omitempty"`
	MarkdownNoPasteLink     bool              `json:"markdownNoPasteLink,omitempty"`
	MarkdownSmartHintSeen   bool              `json:"markdownSmartHintSeen,omitempty"`
	SplitRatio              float64           `json:"splitRatio,omitempty"`
	Servers                 map[string]string `json:"servers,omitempty"`
}

const (
	AutosaveDefault = ""
	AutosaveDelay   = "delay"
	AutosaveFocus   = "focus"
	AutosaveWindow  = "window"
	AutosaveOff     = "off"
)

var AutosaveModes = []string{AutosaveDefault, AutosaveDelay, AutosaveFocus, AutosaveWindow, AutosaveOff}

func AutosaveLabel(mode string) string {
	switch mode {
	case AutosaveDelay:
		return "After delay (1 s)"
	case AutosaveFocus:
		return "On focus change"
	case AutosaveWindow:
		return "On window change"
	case AutosaveOff:
		return "Off"
	}
	return "On app or tab switch, idle, close, commit"
}

const (
	WrapMatching = ""
	WrapOff      = "off"
	WrapAll      = "all"
)

const (
	WrapOn = "on"
)

const DefaultWrapPatterns = "*.md; *.markdown; *.txt; *.rst; *.adoc"

func (s EditorSettings) WrapMode() string {
	if s.Wrap == "" && s.SoftWrap {
		return WrapAll
	}
	return s.Wrap
}

func (s EditorSettings) WrapPatternList() []string {
	src := s.WrapPatterns
	if strings.TrimSpace(src) == "" {
		src = DefaultWrapPatterns
	}
	var out []string
	for _, p := range strings.FieldsFunc(src, func(r rune) bool { return r == ';' || r == ',' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s EditorSettings) WrapsPath(p string) bool {
	switch s.WrapMode() {
	case WrapOff:
		return false
	case WrapAll:
		return true
	}
	name := strings.ToLower(path.Base(p))
	for _, pat := range s.WrapPatternList() {
		if ok, err := path.Match(strings.ToLower(pat), name); err == nil && ok {
			return true
		}
	}
	return false
}

func (p Pane) WrapsIn(s EditorSettings) bool {
	switch p.Wrap {
	case WrapOn:
		return true
	case WrapOff:
		return false
	}
	return s.WrapsPath(p.Path)
}

const (
	MDRendered = "rendered"
	MDLive     = "live"
	MDSplit    = "split"
	MDSource   = "source"
)

const (
	MDFaceQuiet  = "quiet"
	MDFaceBook   = "book"
	MDFaceWriter = "writer"
)

var MDFaces = []string{MDFaceQuiet, MDFaceBook, MDFaceWriter}

const (
	MDWidthNarrow = "narrow"
	MDWidthMedium = "medium"
	MDWidthWide   = "wide"
	MDWidthFull   = "full"
)

var MDWidths = []string{MDWidthNarrow, MDWidthMedium, MDWidthWide, MDWidthFull}

const (
	MDSizeMin     = 12
	MDSizeMax     = 32
	MDSizeStepMax = 8
)

func (s EditorSettings) MDFace() string {
	if s.MarkdownFace == "" {
		return MDFaceQuiet
	}
	return s.MarkdownFace
}

func (s EditorSettings) MDWidth() string {
	switch {
	case s.MarkdownWidth != "":
		return s.MarkdownWidth
	case s.MarkdownFullWidth:
		return MDWidthFull
	}
	return MDWidthMedium
}

func (s EditorSettings) MDSizeAuto() bool { return s.MarkdownSizeFixed == 0 }

func (s EditorSettings) MDOutline() bool { return !s.MarkdownNoOutline }

func (s *EditorSettings) markdownReading() error {
	switch s.MarkdownFace {
	case MDFaceQuiet:
		s.MarkdownFace = ""
	case "", MDFaceBook, MDFaceWriter:
	default:
		return ValidationError{fmt.Sprintf("markdown face %q: want quiet, book or writer", s.MarkdownFace)}
	}
	switch s.MarkdownWidth {
	case "":
		if s.MarkdownFullWidth {
			s.MarkdownWidth = MDWidthFull
		}
	case MDWidthMedium:
		s.MarkdownWidth = ""
	case MDWidthNarrow, MDWidthWide, MDWidthFull:
	default:
		return ValidationError{fmt.Sprintf("markdown width %q: want narrow, medium, wide or full", s.MarkdownWidth)}
	}
	s.MarkdownFullWidth = false
	switch {
	case s.MarkdownSizeFixed < 0:
		return ValidationError{fmt.Sprintf("markdown size %v: want %d to %d, or 0 to follow the display", s.MarkdownSizeFixed, MDSizeMin, MDSizeMax)}
	case s.MarkdownSizeFixed > 0:
		s.MarkdownSizeFixed = min(max(math.Round(s.MarkdownSizeFixed), MDSizeMin), MDSizeMax)
		s.MarkdownSizeStep = 0
	}
	s.MarkdownSizeStep = min(max(s.MarkdownSizeStep, -MDSizeStepMax), MDSizeStepMax)
	return nil
}

var MDViews = []string{MDSource, MDSplit, MDLive, MDRendered}

func (s EditorSettings) MarkdownOpensIn() string {
	if s.MarkdownView == "" {
		return MDRendered
	}
	return s.MarkdownView
}

func IsMarkdownPath(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	}
	return false
}

func (p Pane) MDViewIn(s EditorSettings) string {
	switch {
	case !IsMarkdownPath(p.Path):
		return MDSource
	case p.MDView != "":
		return p.MDView
	}
	return s.MarkdownOpensIn()
}

type SetEditorView struct {
	PaneID ID
	View   string
}

func (SetEditorView) isCommand() {}

type SetEditorWrap struct {
	PaneID ID
	Wrap   string
}

func (SetEditorWrap) isCommand() {}

type OpenFile struct {
	WorktreeID ID
	Path       string
	Line, Col  int
	Pin        bool
	Scratch    bool
	Source     bool
	Preview    bool
	Browse     bool
	Step       bool
	End        int
	Title      string
	ReadOnly   bool
}

func (OpenFile) isCommand() {}

type PastRev struct {
	Commit       string `json:"commit"`
	Path         string `json:"path,omitempty"`
	Previous     string `json:"previous,omitempty"`
	PreviousPath string `json:"previousPath,omitempty"`
	Summary      string `json:"summary,omitempty"`
	Before       bool   `json:"before,omitempty"`
	Line         int    `json:"line,omitempty"`
}

func (p *PastRev) Same(o *PastRev) bool {
	if p == nil || o == nil {
		return p == o
	}
	return p.Commit == o.Commit && p.Path == o.Path && p.Before == o.Before
}

type ShowPast struct {
	WorktreeID ID
	Path       string
	Past       *PastRev
	Pin        bool
}

func (ShowPast) isCommand() {}

type NewScratch struct{ Ext string }

func (NewScratch) isCommand() {}

type ScratchRequested struct {
	WorktreeID ID
	Ext        string
}

func (ScratchRequested) isEvent() {}

type PinEditorTab struct{ TabID ID }

func (PinEditorTab) isCommand() {}

type SetEditorPos struct {
	PaneID    ID
	Line, Col int
}

func (SetEditorPos) isCommand() {}

type NavJump struct {
	TabID             ID
	FromLine, FromCol int
	Line, Col         int
	Anchor            ID
}

func (NavJump) isCommand() {}

const MarkdownSmartNoticeKind = "md-smart"

const LangServerNoticeKind = "lang-server"

const LookingNoticeKind = "lang-looking"

type LangServerAction struct {
	Op         string
	LangID     string
	WorktreeID ID
	Path       string
}

func (LangServerAction) isCommand() {}

const (
	LangServerInstall = "install"
	LangServerRestart = "restart"
	LangServerShowLog = "show-log"
	LangServerFix     = "fix"
)

type SetEditorSettings struct{ Editor EditorSettings }

func (SetEditorSettings) isCommand() {}

type FileOpened struct {
	WorktreeID ID
	PaneID     ID
	Path       string
}

func (FileOpened) isEvent() {}

type FileState int

const (
	FileLoading FileState = iota
	FileReady
	FileMissing
	FileError
)

func EditorTabTitle(p string) string { return path.Base(p) }

func editorTabOf(wt *Worktree, p string) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneEditor && t.only().Path == p {
			return t
		}
	}
	return nil
}

func previewTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneEditor && !t.only().Pinned {
			return t
		}
	}
	return nil
}

func (a *applier) applyEditor(cmd Command) error {
	switch c := cmd.(type) {
	case OpenFile:
		return a.openFile(c)
	case SetFindWindowSearch:
		return a.setFindWindowSearch(c)
	case ShowPast:
		return a.showPast(c)
	case PinEditorTab:
		_, _, t := a.s.tab(c.TabID)
		if t == nil || t.Kind() != PaneEditor {
			return NotFoundError{"editor tab", c.TabID}
		}
		t.only().Pinned = true
		return nil
	case SetEditorPos:
		_, _, pane, ok := a.s.Pane(c.PaneID)
		if !ok || pane.Kind != PaneEditor {
			return NotFoundError{"editor pane", c.PaneID}
		}
		p := a.s.pane(c.PaneID)
		p.Line, p.Col = c.Line, c.Col
		a.noteEditorPos(c.PaneID, c.Line, c.Col)
		return nil
	case NavJump:
		return a.navJump(c)
	case SetEditorView:
		switch c.View {
		case MDSource, MDSplit, MDLive, MDRendered:
		default:
			return ValidationError{fmt.Sprintf("editor view %q: want source, split, live or rendered", c.View)}
		}
		_, _, pane, ok := a.s.Pane(c.PaneID)
		if !ok || pane.Kind != PaneEditor {
			return NotFoundError{"editor pane", c.PaneID}
		}
		a.s.pane(c.PaneID).MDView = c.View
		a.noteEditorView(c.PaneID)
		return nil
	case SetEditorWrap:
		switch c.Wrap {
		case "", WrapOn, WrapOff:
		default:
			return ValidationError{fmt.Sprintf("editor wrap %q: want on, off or empty", c.Wrap)}
		}
		_, _, pane, ok := a.s.Pane(c.PaneID)
		if !ok || pane.Kind != PaneEditor {
			return NotFoundError{"editor pane", c.PaneID}
		}
		a.s.pane(c.PaneID).Wrap = c.Wrap
		a.noteEditorView(c.PaneID)
		return nil
	case SetEditorSettings:
		if err := c.Editor.markdownReading(); err != nil {
			return err
		}
		a.s.Settings.Editor = c.Editor
		a.emit(SettingsChanged{})
		return nil
	case NewScratch:
		_, wt := a.s.worktree(a.s.ActiveWorktreeID)
		if wt == nil {
			return ValidationError{"no worktree is open"}
		}
		ext := strings.TrimSpace(c.Ext)
		if ext != "" && !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		a.emit(ScratchRequested{WorktreeID: wt.ID, Ext: ext})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) showSource(pane *Pane, c OpenFile) {
	if !c.Source || pane.MDViewIn(a.s.Settings.Editor) != MDRendered {
		return
	}
	pane.MDView = MDSource
	if a.s.Settings.Editor.MarkdownView == MDSplit {
		pane.MDView = MDSplit
	}
}

func (a *applier) gotoPos(pane *Pane, line, col int) {
	if line <= 0 {
		return
	}
	pane.Line, pane.Col, pane.GotoEnd = line, max(col, 0), 0
	pane.Goto++
}

func (a *applier) navJump(c NavJump) error {
	_, _, t := a.s.tab(c.TabID)
	if t == nil {
		return NotFoundError{"tab", c.TabID}
	}
	if a.navMoving {
		return nil
	}
	if t.Kind() == PaneEditor {
		pane := t.only()
		a.noteEditorPos(pane.ID, c.FromLine, c.FromCol)
		pane.Line, pane.Col = c.Line, c.Col
	}
	place, ok := a.navPlace(t.ID)
	if !ok {
		return nil
	}
	place.Anchor = c.Anchor
	a.recordNav(place, navJumped)
	return nil
}

func (a *applier) noteEditorPos(paneID ID, line, col int) {
	n := &a.s.Nav
	cur, ok := n.Current()
	if !ok || cur.Kind != PaneEditor {
		return
	}
	_, _, pane, ok := a.s.Pane(paneID)
	if !ok || cur.WorktreeID == "" || cur.Path != pane.Path {
		return
	}
	if _, wt := a.s.worktree(cur.WorktreeID); wt == nil || wt.ID != a.s.ActiveWorktreeID {
		return
	}
	n.Places[n.Cursor].Line, n.Places[n.Cursor].Col = line, col
}

func (s *State) EditorTabs(worktreeID ID) []Tab {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return nil
	}
	var out []Tab
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneEditor {
			out = append(out, *t)
		}
	}
	return out
}

func (e EditorSettings) FormatsOnSave(id string) bool { return slices.Contains(e.FormatOnSave, id) }

func (e *EditorSettings) SetFormatOnSave(id string, on bool) {
	e.FormatOnSave = slices.DeleteFunc(slices.Clone(e.FormatOnSave), func(g string) bool { return g == id })
	if on {
		e.FormatOnSave = append(e.FormatOnSave, id)
		slices.Sort(e.FormatOnSave)
	}
	if len(e.FormatOnSave) == 0 {
		e.FormatOnSave = nil
	}
}
