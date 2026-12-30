package codeview

import (
	"fmt"
	"image"
	"image/color"
	"iter"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/alecthomas/chroma/v2"
)

type diffRowKind int

const (
	DiffFold diffRowKind = iota
	DiffLine
)

type DiffRow struct {
	Kind         diffRowKind
	header       string
	Left, Right  *gitdiff.Line
	Line         *gitdiff.Line
	hunk         int
	first        bool
	gap, hidden  int
	from, to     int
	up, down     bool
	expanded     bool
	reviewedHunk bool
	block        int
	blockFirst   bool
}

func (r DiffRow) LineOn(side core.ThreadSide, unified bool) (*gitdiff.Line, int) {
	if unified {
		if r.Line == nil {
			return nil, 0
		}
		if side == core.SideOld {
			if r.Line.Kind == gitdiff.AddedLine {
				return nil, 0
			}
			return r.Line, r.Line.OldNo
		}
		if r.Line.Kind == gitdiff.Removed {
			return nil, 0
		}
		return r.Line, r.Line.NewNo
	}
	if side == core.SideOld {
		if r.Left == nil {
			return nil, 0
		}
		return r.Left, r.Left.OldNo
	}
	if r.Right == nil {
		return nil, 0
	}
	return r.Right, r.Right.NewNo
}

type lineSelection struct {
	active bool
	side   core.ThreadSide
	from   int
	to     int
}

type DiffPane struct {
	List widget.List
	revertBlocks
	blame        diffBlame
	hbar         widget.Scrollbar
	key          string
	Rows         []DiffRow
	words        map[*gitdiff.Line][]gitdiff.Span
	expandAllBtn kit.ActionClick
	wrapBtn      kit.ActionClick
	img          ImageView
	Md           mdDiff
	outline      mdOutline
	doc          *docMode
	scope        core.CommitScope
	scopeChip    uiview.ScopeCombo
	live         liveState
	Find         diffFind
	TextSel      textSelection
	caret        readCaret
	caretKeys    int
	caretSaid    string
	readH        int
	typedOn      bool
	caretF, mdF  keyFilters
	fresh        []bool
	freshCount   int
	onlyNew      bool
	onlyNewBtn   widget.Clickable
	oldHunkBtns  []widget.Clickable
	reveal       map[int]gapReveal
	revealGen    int
	places       threadPlaces
	foldButtons  []foldButtons
	Text         []string
	TextOK       bool
	Diff         gitdiff.FileDiff
	Wt           core.ID
	Path         string
	Pr           int
	Branch       bool
	Listed       core.BranchList
	branchMark   string
	Commit       string

	Unified                 bool
	builtUnified            bool
	builtScope              string
	lead                    LineAnchor
	edge, edgeDir           int
	edgeUntil               time.Time
	viewLoaded              bool
	prev, next, side, unify kit.ActionClick
	openEditor              widget.Clickable
	besideBtn               kit.ActionClick
	kind                    diffKindMemo
	markReviewed            kit.ActionClick
	hunkTicks               []widget.Clickable
	CellH, CellW            int
	textH, ascent           int
	Metric                  unit.Metric
	glyphRun                uiview.CellRun
	cols                    []int
	FontSize                unit.Sp
	FontFamily, FontWeight  string
	Lexer                   chroma.Lexer
	lineSpans               map[string][]highlight.Span
	tokensPath              string
	markdown                highlight.Markdown
	isMD                    bool
	Styled                  bool
	mdSpans                 map[string][]highlight.Span
	segs                    []string
	Lines                   uiview.DiffLines

	rowTags   []int
	Hover     int
	hoverSide core.ThreadSide
	sel       lineSelection
	Frame     int

	rowMenu  menus.Menu
	MenuRow  int
	menuSide core.ThreadSide
	menuCol  int

	ScrollX int
	maxCols int
	textW   int
	hscroll int
	Wrap    bool

	ScrollTo core.ID
	BackTo   DiffBack

	Edit   diffEdit
	shared *diffEdit
	nav    diffNav

	src     uiview.DiffSrc
	Seg     string
	NoTicks bool
	Quiet   bool

	Read readTrack

	beside      core.ID
	besideBelow bool
	besideFrac  float32
	besideClose widget.Clickable
	besideFlip  widget.Clickable
}

func (v *DiffPane) SetUnified(u *CodeView, on bool) {
	v.Unified = on
	u.Sink().Push(core.SetDiffUnified{On: on})
}

func (v *DiffPane) showBeside(paneID core.ID) {
	v.beside = paneID
	if v.besideFrac == 0 {
		v.besideFrac = 0.45
	}
}

func (u *CodeView) DiffTabSrc(wt core.Worktree) uiview.DiffSrc {
	s := uiview.DiffSrc{Path: wt.Changes.Selected}
	switch {
	case wt.PR.Branch.History.InDiff && u.Commits() != nil:
		s.Path, s.Commit = wt.PR.Branch.History.DiffPath, wt.PR.Branch.History.DiffOID
	case u.BranchDiffActive(wt):
		s.Path, s.Branch, s.List, s.Scope = wt.PR.Branch.Selected, true, u.BranchList(wt), wt.PR.Branch.Scope
	case u.PrDiffActive(wt):
		s.Path, s.Pr, s.Scope = wt.PR.Selected, wt.PR.Number, wt.PR.Scope
	}
	return s
}

func (v *DiffPane) Layout(u *CodeView, gtx layout.Context, wt core.Worktree, src uiview.DiffSrc) layout.Dimensions {
	kit.Fill(gtx, theme.Bg)
	v.Measure(u, gtx)
	v.Frame++
	v.on = false
	v.Wrap = u.State().Settings.DiffWrap
	if !v.viewLoaded {
		v.viewLoaded = true
		v.Unified = u.State().Settings.DiffUnified
		v.Md.On = u.State().Settings.DiffRendered
	}
	if v.Wrap {
		v.ScrollX = 0
	}
	v.Seg = ""
	if s := src.Ship; s != nil {
		v.Seg, v.NoTicks = s.F.Seg, true
	}
	if v.Seg == "" {
		u.RestoreNote(wt, "diff", core.ApprovalCard{})
	}
	v.src = src
	sel, pr, branch, scope := src.Path, src.Pr, src.Branch, src.Scope
	if pr != v.Pr || branch != v.Branch || src.List != v.Listed || src.Commit != v.Commit {
		v.Pr, v.Branch, v.Listed, v.Commit = pr, branch, src.List, src.Commit
		v.key = ""
	}
	v.branchMark = ""
	if branch {
		v.branchMark = u.BranchMarkKey(wt.ID, src.List, sel)
	}
	if !core.SelectedFile(sel) {
		if src.Ship != nil {
			return u.EmptyHint(gtx, "Nothing changed here.")
		}
		return u.EmptyHint(gtx, "Select a file in the Commit tool window.")
	}
	v.HighlightFor(sel)
	v.Styled = v.isMD && !u.State().Settings.Editor.MarkdownPlainSource
	v.Lines.NewFrame(uiview.DiffLinesStamp{Size: v.FontSize, Family: v.FontFamily, Weight: v.FontWeight, Metric: v.Metric, Palette: theme.Current(), Styled: v.Styled, Shaper: u.Th.Shaper})
	var d gitdiff.FileDiff
	loaded := false
	if scope != v.scope {
		v.scope, v.key = scope, ""
	}
	switch {
	case v.Commit != "":
		if u.Commits() != nil {
			d, loaded = u.Commits().CommitDiff(wt.ID, v.Commit, sel)
		}
	case !scope.All() && u.History() != nil:
		d, loaded = u.History().ScopeDiff(wt.ID, pr, scope, sel)
	case branch:
		d, loaded = u.Branches().BranchDiff(wt.ID, src.List, sel)
	case pr > 0:
		d, loaded = u.Pulls().PRDiff(wt.ID, pr, sel)
	case u.Changes() != nil:
		d, loaded = u.Changes().Diff(wt.ID, sel)
	}
	if !loaded && v.key != "" && v.Wt == wt.ID && v.Path == sel {
		d, loaded = v.Diff, true
	}
	v.Md.Shown = v.Md.On && v.canRender(u, sel)
	v.readingView(u, gtx)
	v.editSession(u, gtx, wt.ID, sel, v.editable(u))
	v.editInput(u, gtx, wt)
	if v.Md.Shown && v.doc == nil {
		v.readOnlyKeys(u, gtx, sel)
	} else if !v.editable(u) || v.goneFromDisk() {
		v.caretInput(u, gtx, sel)
	}
	v.navSession(u, gtx, wt, sel)
	d, loaded = v.ed().current(u, d, loaded)
	if v.prev.Clicked(gtx) {
		u.ShareClick(keymap.PreviousChange)
		v.StepHunk(-1)
	}
	if v.next.Clicked(gtx) {
		u.ShareClick(keymap.NextChange)
		v.StepHunk(1)
	}
	if v.side.Clicked(gtx) {
		u.ShareClick(keymap.ToggleUnified)
		v.SetUnified(u, false)
	}
	if v.expandAllBtn.Clicked(gtx) {
		u.ShareClick(keymap.DiffExpandAll)
		v.ToggleExpandAll(u)
	}
	if v.wrapBtn.Clicked(gtx) {
		u.ShareClick(keymap.DiffSoftWrap)
		u.ToggleDiffWrap()
	}
	if v.unify.Clicked(gtx) {
		u.ShareClick(keymap.ToggleUnified)
		v.SetUnified(u, true)
	}
	if v.Md.chip.Clicked(gtx) {
		v.SetRendered(u, !v.Md.On)
		u.Sink().Push(core.SetDiffRendered{On: v.Md.On})
	}
	if v.openEditor.Clicked(gtx) {
		line, col := v.sourcePlace()
		u.OpenSource(wt.ID, sel, line, col)
	}
	if v.besideBtn.Clicked(gtx) {
		u.ShareClick(keymap.AgentBeside)
		u.ToggleBeside(v, wt)
	}
	if v.markReviewed.Clicked(gtx) {
		u.ShareClick(keymap.MarkReviewed)
		u.toggleReviewed(v, wt)
	}
	if loaded {
		v.HandleFolds(gtx)
		if u.Texts != nil {
			v.Text, v.TextOK = u.Texts.DiffText(wt.ID, pr, branch && !v.branchOnDisk(), v.textScope(), sel, hunkKey(d))
		}
		if v.ed().rowsOK {
			v.Text, v.TextOK = v.ed().lines, true
		}
		own := v.ed().rowsOK && (v.ed().edited || strings.HasPrefix(v.key, v.viewKey(wt.ID, sel)+"\x00") && v.ed().builtOK && v.ed().rowsVer == v.ed().builtVer)
		if v.onlyNewBtn.Clicked(gtx) {
			v.onlyNew = !v.onlyNew
		}
		for i := range v.oldHunkBtns {
			if v.oldHunkBtns[i].Clicked(gtx) {
				v.onlyNew = false
			}
		}
		c := &u.ReviewRef().Composer
		busy := (c.Open && c.Path == sel) || v.sel.active || v.TextSel.On || v.TextSel.dragging || v.Md.TextSel.On || v.Md.TextSel.dragging
		if !own && strings.HasPrefix(v.key, v.viewKey(wt.ID, sel)+"\x00") && v.liveHoldBack(u, gtx, sel, hunkKey(d), busy) {
			d = v.Diff
			v.ed().rowsOK = false
			if u.Texts != nil {
				v.Text, v.TextOK = u.Texts.DiffText(wt.ID, pr, branch && !v.branchOnDisk(), v.textScope(), sel, hunkKey(d))
			}
		}
		v.Diff = d
		v.on = v.revertable(u)
		v.updateFresh(u, wt, sel, v.fileMark(u, wt, sel))
		if !v.Md.Shown {
			v.syncPlaces(u, wt.ID, sel, d, false)
		}
		before := len(v.Rows)
		var old []DiffRow
		oldFirst := v.List.List.Position.First
		if own && v.buildKey(wt.ID, sel, d) != v.key {
			v.editReveal(d, v.Rows)
		} else if v.ed().reveal {
			v.editReveal(d, nil)
		}
		rebuild := v.buildKey(wt.ID, sel, d) != v.key
		if rebuild {
			old = slices.Clone(v.Rows)
		}
		v.Build(wt.ID, sel, d)
		if v.doc == nil {
			content, quiet := "", false
			if s := src.Ship; s != nil {
				content, quiet = s.F.Content, s.F.Quiet || s.F.Group == "ship:left"
			} else {
				content = u.diffContent(wt, v, sel)
			}
			v.readSetup(wt, sel, content, quiet, v.fileMark(u, wt, sel) == core.Reviewed)
		}
		v.ed().builtOK, v.ed().builtVer, v.ed().edited = v.ed().rowsOK, v.ed().rowsVer, false
		switch {
		case own && hunkKey(d) != v.live.hunks:
			v.live.hunks, v.live.pending, v.live.waiting = hunkKey(d), "", false
			if old != nil {
				if j := AnchorRow(old, v.Rows, oldFirst); j >= 0 {
					v.List.List.Position.First = j
				}
			}
			v.remapLive(old)
		case hunkKey(d) != v.live.hunks:
			v.startLive(u, gtx, old, oldFirst, hunkKey(d))
		case rebuild:
			v.remapLive(old)
		}
		if c.Open && c.Path == sel && c.Seg == v.Seg && (len(v.Rows) != before || c.Anchor < 0) {
			if i := v.rowOfLine(c.Side, c.End); i >= 0 {
				c.Anchor = i
			}
		}
		v.scrollToThread(u, sel)
		v.scrollBack(sel)
		v.arriveCaret(u, gtx)
		v.followCaret()
		v.findInput(u, gtx)
	}
	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(v.toolbar(u, wt, sel, d)),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if src.Ship != nil {
					return u.ShipMarkStrip(gtx, src.Ship.F)
				}
				return u.LayoutBatchBar(gtx, wt)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutEditStrips(u, gtx) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				switch {
				case !loaded:
					return u.LoadingHint(gtx, "Reading diff…", u.readLoad(wt.ID, "git is reading", "the diff", "load/diff"))
				case v.Commit == "" && v.drawsSVG(u, sel):
					v.readWhole(u, gtx, wt)
					return v.layoutImages(u, gtx, wt, sel, v.pictureVersion(u, wt, sel))
				case d.Binary && u.Images != nil && diffimage.Is(sel) && v.Commit == "":
					v.readWhole(u, gtx, wt)
					return v.layoutImages(u, gtx, wt, sel, v.pictureVersion(u, wt, sel))
				case d.Binary:
					v.readWhole(u, gtx, wt)
					if sizes := sizesWords(d.OldSize, d.NewSize); sizes != "" {
						return u.EmptyHint(gtx, "Binary file, no text diff: "+sizes+".")
					}
					return u.EmptyHint(gtx, "Binary file, no text diff.")
				case v.kindOf(d) != "":
					if v.kind.why != "toobig" {
						v.readWhole(u, gtx, wt)
					}
					return u.EmptyHint(gtx, v.kind.words+": Jump to Source opens it.")
				case len(d.Hunks) == 0 && !(v.ed().touched && v.ed().builtOK):
					v.readWhole(u, gtx, wt)
					return u.EmptyHint(gtx, "No changes in "+path.Base(sel)+".")
				case v.Md.On && v.canRender(u, sel):
					v.Read.shown.reset()
					dims := v.layoutRendered(u, gtx, wt, sel)
					if v.doc == nil {
						v.readRenderedShown(u, gtx, wt, gtx.Constraints.Max.Y)
					}
					return dims
				}
				full := gtx.Constraints.Max
				bw := v.blameWidth(u, gtx, wt, sel, full)
				if bw > 0 {
					clear(v.blame.heights)
					if v.blame.heights == nil {
						v.blame.heights = map[int]int{}
					}
				}
				rgtx := gtx
				rgtx.Constraints = layout.Exact(image.Pt(full.X-bw, full.Y))
				off := op.Offset(image.Pt(bw, 0)).Push(gtx.Ops)
				v.rowMenu.Layout(u.MenusOf(), rgtx, func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Max
					gtx.Constraints = layout.Exact(size)
					sa := clip.Rect{Max: size}.Push(gtx.Ops)
					kit.SemanticArea(gtx, "diff:rows")
					sa.Pop()
					v.dragScrollbars(gtx, size)
					v.readDragRow(u, gtx, wt, sel, size.X)
					stack := v.handleScroll(gtx)
					v.Read.shown.reset()
					kit.LayoutList(gtx, &v.List.List, len(v.Rows), func(gtx layout.Context, i int) layout.Dimensions {
						dims := v.LayoutRow(u, gtx, wt, sel, i)
						if v.blame.heights != nil {
							v.blame.heights[i] = dims.Size.Y
						}
						v.Read.shown.add(i, dims.Size.Y)
						return dims
					})
					stack.Pop()
					if v.doc == nil {
						v.readShown(u, gtx, wt, size.Y)
					}
					v.ageLive()
					v.scrollbars(gtx, size)
					v.changeMarks(gtx, size)
					v.liveMarks(gtx, size)
					v.findMarks(gtx, size)
					v.layoutLiveChips(u, gtx, size)
					v.layoutFind(u, gtx, size)
					return layout.Dimensions{Size: size}
				}, v.LineMenuItems(u, wt, sel))
				off.Pop()
				if bw > 0 {
					v.layoutBlame(u, gtx, wt, sel, image.Pt(bw, full.Y))
				}
				return layout.Dimensions{Size: full}
			}),
		)
	}
	if v.beside == "" {
		return content(gtx)
	}
	_, _, pane, ok := u.State().Pane(v.beside)
	if !ok || pane.Kind != core.PaneAgent {
		v.beside = ""
		return content(gtx)
	}
	return v.layoutBeside(u, gtx, pane, content)
}

func (v *DiffPane) textScope() core.CommitScope {
	if v.Commit != "" {
		return core.CommitScopeOf(v.Commit, false)
	}
	return v.scope
}

func (v *DiffPane) FileSource() uiview.FileSource {
	if v.Commit != "" {
		return uiview.FileSource{Commit: v.Commit}
	}
	return uiview.FileSource{Number: v.Pr, Branch: v.Branch, List: v.Listed}
}

func (v *DiffPane) branchSides(wt core.Worktree, info gitdiff.BranchInfo) string {
	base := info.Base
	if info.IsBase && info.Point.Ref != "" {
		base = info.Point.Name()
	}
	switch {
	case v.Listed == core.BranchUncommitted, v.Listed == core.BranchAll && info.IsBase && info.Point.Ref == "":
		return "files on disk → last commit"
	case v.Listed == core.BranchAll:
		return "files on disk → " + base
	}
	return wt.Branch + " → " + base
}

func (v *DiffPane) ownChanges() bool { return v.Pr == 0 && !v.Branch && v.Commit == "" }

func (v *DiffPane) contextKey() core.ThreadContext {
	switch {
	case v.doc != nil:
		return core.ThreadContext{Kind: core.ContextFile}
	case v.Commit != "":
		return core.ThreadContext{Kind: core.ContextCommit, Commit: v.Commit}
	case v.Branch:
		return core.ThreadContext{Kind: core.ContextBranch}
	case v.Pr > 0:
		return core.ThreadContext{Kind: core.ContextPR, PR: v.Pr}
	}
	return core.ThreadContext{}
}

func (v *DiffPane) threadContext(u *CodeView, wt core.Worktree) core.ThreadContext {
	c := v.contextKey()
	c.Range = v.scope.Range()
	switch {
	case c.Kind == core.ContextPR && u.Pulls() != nil:
		if d, ok := u.Pulls().PRDetail(wt.ID, c.PR); ok {
			c.Base, c.Commit = d.PR.BaseRef, d.PR.HeadOID
		}
	case c.Kind == core.ContextBranch && u.Branches() != nil:
		if info, ok := u.Branches().BranchInfo(wt.ID); ok {
			c.Base, c.Commit = info.Base, info.Point.Head
		}
	}
	return c
}

func (v *DiffPane) scrollToThread(u *CodeView, sel string) {
	if v.ScrollTo == "" || len(v.Rows) == 0 {
		return
	}
	_, t, ok := u.State().Thread(v.ScrollTo)
	if !ok {
		v.ScrollTo = ""
		return
	}
	if t.Path != sel {
		return
	}
	if v.Md.On && v.canRender(u, sel) {
		if v.mdScrollToThread(u, sel, t) {
			v.ScrollTo = ""
		}
		return
	}
	if pl, ok := v.places.placeOf(t.ID); ok {
		if i := v.rowOfLine(pl.side, pl.end); i >= 0 {
			v.List.List.ScrollTo(max(i-3, 0))
		}
	}
	v.ScrollTo = ""
}

type DiffBack struct {
	Path   string
	Pr     int
	Branch bool
	At     LineAnchor
}

func (v *DiffPane) scrollBack(sel string) {
	b := v.BackTo
	if !b.At.Ok || len(v.Rows) == 0 {
		return
	}
	if b.Path == sel && b.Pr == v.Pr && b.Branch == v.Branch {
		v.List.List.Position = layout.Position{First: v.rowOfLead(b.At)}
	}
	v.BackTo = DiffBack{}
}

func (v *DiffPane) InView(cur core.NavPlace) (core.LineRef, bool) {
	if v.Path != cur.Path || v.Pr != cur.PR || v.Branch != cur.Branch || v.Md.Shown || len(v.Rows) == 0 {
		return core.LineRef{}, false
	}
	if pos := v.List.List.Position; pos.First == 0 && pos.Offset == 0 {
		return core.LineRef{}, true
	}
	a := v.leadLine(v.Unified)
	if !a.Ok {
		return core.LineRef{}, false
	}
	return core.LineRef{Line: a.No, Old: a.Side == core.SideOld}, true
}

func (u *CodeView) ToggleBeside(v *DiffPane, wt core.Worktree) {
	if v.beside != "" {
		v.beside = ""
		return
	}
	id, newAgent := u.defaultAgent(wt, v.Path)
	if newAgent {
		return
	}
	if ag, ok := u.State().Agent(id); ok {
		u.CountUse(func(c *reportpb.Usage) { c.Diffs.AgentBeside++ })
		v.showBeside(ag.PaneID)
	}
}

func (u *CodeView) toggleReviewed(v *DiffPane, wt core.Worktree) {
	switch {
	case v.src.Ship != nil:
		if v.src.Ship.Reviewed != nil {
			v.src.Ship.Reviewed(wt)
		}
	case v.Commit != "":
		u.MarkCommitFileReviewed(wt)
	case v.Pr > 0 || v.Branch:
		u.MarkSelectedTreeReviewed(wt)
	default:
		u.MarkSelectedReviewed()
	}
}

func (v *DiffPane) layoutBeside(u *CodeView, gtx layout.Context, pane core.Pane, content layout.Widget) layout.Dimensions {
	if v.besideClose.Clicked(gtx) {
		v.beside = ""
		return content(gtx)
	}
	if v.besideFlip.Clicked(gtx) {
		v.besideBelow = !v.besideBelow
	}
	ag, _ := u.State().AgentForPane(pane.ID)
	axis := layout.Horizontal
	if v.besideBelow {
		axis = layout.Vertical
	}
	agentPane := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 28, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad + 2, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						flip := u.Icons().Down
						if v.besideBelow {
							flip = u.Icons().SideBySide
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.DotWidget(u.State().AgentStatus(&ag), false)),
							kit.Hspace(theme.PadSmall),
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, uiview.Truncate(u.AgentLabel(ag), 36)).Layout),
							kit.Hspace(theme.PadSmall),
							layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+u.ActivityText(ag, gtx.Now)).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.IconButton(gtx, &v.besideFlip, "beside:flip", flip, false, 22)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.IconButton(gtx, &v.besideClose, "beside:close", u.Icons().Close, false, 22)
							}),
						)
					})
				})
			}),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.Area("beside:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
					return u.LayoutAgentTerminal(gtx, pane)
				})(gtx)
			}),
		)
	}
	frac := v.besideFrac
	return layout.Flex{Axis: axis}.Layout(gtx,
		layout.Flexed(1-frac, content),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if axis == layout.Horizontal {
				return uiview.Vline(theme.Border)(gtx)
			}
			return kit.Hline(theme.Border)(gtx)
		}),
		layout.Flexed(frac, agentPane),
	)
}

func (v *DiffPane) Measure(u *CodeView, gtx layout.Context) {
	size, family, weight := u.DiffFontSize(), u.State().Settings.TerminalFont, u.State().Settings.TerminalWeight
	if v.CellH != 0 && v.FontSize == size && v.FontFamily == family && v.FontWeight == weight && v.Metric == gtx.Metric {
		return
	}
	v.FontSize, v.FontFamily, v.FontWeight, v.Metric = size, family, weight, gtx.Metric
	var ops op.Ops
	m := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1000, 1000)}, Metric: gtx.Metric}
	dims := u.Label(u.DiffFont(gtx, false), size, theme.Text, "M").Layout(m)
	v.CellW = u.CellWidth(gtx, u.DiffFont(gtx, false), size)
	v.CellH = dims.Size.Y + gtx.Dp(3)
	v.textH, v.ascent = dims.Size.Y, dims.Size.Y-dims.Baseline
}

func (v *DiffPane) toolbar(u *CodeView, wt core.Worktree, sel string, d gitdiff.FileDiff) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Hbar(gtx, theme.ToolHeaderHeight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:prev", "", keymap.PreviousChange, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.prev, keymap.PreviousChange), "diff:prev", u.Icons().Up, false, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:next", "", keymap.NextChange, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.next, keymap.NextChange), "diff:next", u.Icons().Down, false, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:open-editor", "Jump to Source", "", kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &v.openEditor, "diff:open-editor", u.Icons().Edit, false, 22)
						})
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(uiview.Vline(theme.BorderLight)),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:side-by-side", "", keymap.ToggleUnified, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.side, keymap.ToggleUnified), "diff:side-by-side", u.Icons().SideBySide, !v.Unified, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:unified", "", keymap.ToggleUnified, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.unify, keymap.ToggleUnified), "diff:unified", u.Icons().Unified, v.Unified, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:expand-all", "", keymap.DiffExpandAll, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							lit := v.Expanded()
							if v.Md.On && v.canRender(u, sel) {
								lit = v.Md.whole
							}
							return u.IconButton(gtx, u.For(&v.expandAllBtn, keymap.DiffExpandAll), "diff:expand-all", u.Icons().ExpandAll, lit, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:wrap", "", keymap.DiffSoftWrap, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.wrapBtn, keymap.DiffSoftWrap), "diff:wrap", u.Icons().Wrap, v.Wrap, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return v.renderChip(u, gtx, sel)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						src := v.FileSource()
						if v.src.Ship != nil || v.Commit != "" || !u.HasScopeCombo(wt, src) {
							return layout.Dimensions{}
						}
						det := forge.Detail{}
						if v.Pr > 0 && u.Pulls() != nil {
							det, _ = u.Pulls().PRDetail(wt.ID, v.Pr)
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.LayoutScopeChip(gtx, &v.scopeChip, "diff:scope-chip", wt, src, det)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						mono := func(s string) material.LabelStyle {
							return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, s)
						}
						says := func(s string) material.LabelStyle {
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s)
						}
						label, parts := sel, [2]material.LabelStyle{mono(sel)}
						switch {
						case v.src.Ship != nil && v.src.Ship.F.Label != "":
							label = sel + " · " + v.src.Ship.F.Label
							parts[1] = says(" · " + v.src.Ship.F.Label)
						case v.Pr > 0:
							w := uiview.WordsOf(u.Pulls(), wt.ID)
							pr := w.Short + " " + w.Ref(v.Pr) + " · "
							label = pr + sel
							parts[0], parts[1] = says(pr), mono(sel)
						case v.Branch && u.Branches() != nil:
							info, _ := u.Branches().BranchInfo(wt.ID)
							label = v.branchSides(wt, info) + " · " + sel
							parts[0] = mono(label)
						}
						return u.Area("diff:path:"+label, kit.OneLine(parts[:]...))(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						from := u.NavFrom()
						if from == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx,
							u.Area("diff:from", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, from).Layout))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.live.rewritten || !v.hasBars() {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.OutlineTag(gtx, "diff:rewritten", "File largely rewritten", theme.Accent)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						kind := u.FileKind(wt, v.FileSource(), sel)
						label, ok := uiview.QuietKindLabel(kind)
						if !ok {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.OutlineTag(gtx, "diff:kind:"+label, label, theme.TextDim)
						})
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						n := len(d.Hunks)
						s := fmt.Sprintf("%d differences", n)
						if n == 1 {
							s = "1 difference"
						}
						if v.Md.On && v.canRender(u, sel) && len(v.Md.pairs) > 0 {
							n = v.mdChanges()
							s = fmt.Sprintf("%d changes", n)
							switch {
							case n == 1:
								s = "1 change"
							case n == 0 && len(d.Hunks) == 1:
								s = "Reads the same · 1 difference in the source"
							case n == 0 && len(d.Hunks) > 1:
								s = fmt.Sprintf("Reads the same · %d differences in the source", len(d.Hunks))
							}
						}
						if hint := v.edgeHint(u, gtx); hint != "" {
							return kit.LabelledBox("diff:edge", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, hint).Layout)(gtx)
						}
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:batch", "", keymap.SendBatch, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
							return u.BatchButton(gtx, wt)
						})
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						mark := v.fileMark(u, wt, sel)
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.ActionTip(gtx, "diff:mark-reviewed", "Mark Reviewed", keymap.MarkReviewed, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
									return u.reviewedBox(gtx, u.For(&v.markReviewed, keymap.MarkReviewed), "diff:mark-reviewed", mark, v.staleLabel())
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if v.fresh == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.Chip(gtx, &v.onlyNewBtn, "diff:only-new", "Only new", v.onlyNew)
								})
							}),
						)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "diff:beside", "", keymap.AgentBeside, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.besideBtn, keymap.AgentBeside), "diff:beside", u.Icons().Beside, v.beside != "", 22)
						})
					}),
				)
			})
		})
	}
}

func (v *DiffPane) handleScroll(gtx layout.Context) clip.Stack {
	limit := v.maxScroll(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.hscroll, Kinds: pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -v.ScrollX, Max: limit - v.ScrollX}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			v.ScrollX += int(e.Scroll.X)
		}
	}
	v.ScrollX = min(max(v.ScrollX, 0), limit)
	stack := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &v.hscroll)
	return stack
}

func (v *DiffPane) maxScroll(gtx layout.Context) int {
	if v.textW <= 0 || v.Wrap {
		return 0
	}
	return max(0, v.maxCols*v.CellW+gtx.Dp(theme.Pad)-v.textW)
}

func (v *DiffPane) diffBars(gtx layout.Context, size image.Point) (vt, ht image.Rectangle, vs, ve, hs, he float32) {
	grab := gtx.Dp(12)
	vs, ve = listViewport(v.List.Position, len(v.Rows), size.Y)
	if vs > 0 || ve < 1 {
		vt = image.Rect(size.X-grab, 0, size.X, size.Y)
	}
	if limit := v.maxScroll(gtx); limit > 0 && v.textW > 0 {
		total := float32(v.textW + limit)
		ht = image.Rect(gtx.Dp(theme.DiffLineNoWidth+theme.DiffGutterWidth), size.Y-grab, size.X, size.Y)
		hs, he = float32(v.ScrollX)/total, float32(v.ScrollX+v.textW)/total
	}
	return
}

func (v *DiffPane) dragScrollbars(gtx layout.Context, size image.Point) {
	vt, ht, vs, ve, hs, he := v.diffBars(gtx, size)
	if !vt.Empty() {
		if d := uiview.ScrollbarDelta(gtx, &v.List.Scrollbar, layout.Vertical, vt, vs, ve); d != 0 {
			v.List.List.ScrollBy(d * float32(len(v.Rows)))
		}
	}
	if !ht.Empty() {
		limit := v.maxScroll(gtx)
		d := uiview.ScrollbarDelta(gtx, &v.hbar, layout.Horizontal, ht, hs, he)
		v.ScrollX = min(max(v.ScrollX+int(d*float32(v.textW+limit)), 0), limit)
	}
}

func (v *DiffPane) scrollbars(gtx layout.Context, size image.Point) {
	vt, ht, vs, ve, hs, he := v.diffBars(gtx, size)
	uiview.LayoutScrollbar(gtx, &v.hbar, layout.Horizontal, ht, hs, he)
	uiview.LayoutScrollbar(gtx, &v.List.Scrollbar, layout.Vertical, vt, vs, ve)
}

func (v *DiffPane) changeMarks(gtx layout.Context, size image.Point) {
	if vt, _, _, _, _, _ := v.diffBars(gtx, size); vt.Empty() || len(v.Rows) == 0 {
		return
	}
	kindOf := func(r DiffRow) string {
		if r.Kind != DiffLine {
			return ""
		}
		added := r.Right != nil && r.Right.Kind == gitdiff.AddedLine || r.Line != nil && r.Line.Kind == gitdiff.AddedLine
		removed := r.Left != nil && r.Left.Kind == gitdiff.Removed || r.Line != nil && r.Line.Kind == gitdiff.Removed
		switch {
		case added && removed:
			return "modified"
		case added:
			return "added"
		case removed:
			return "deleted"
		}
		return ""
	}
	n := len(v.Rows)
	for i := 0; i < n; {
		kind := kindOf(v.Rows[i])
		j := i + 1
		for j < n && kindOf(v.Rows[j]) == kind {
			j++
		}
		if kind != "" {
			colour := theme.TreeModified
			switch kind {
			case "added":
				colour = theme.TreeAdded
			case "deleted":
				colour = theme.TextFaint
			}
			uiview.ScrollMark(gtx, size, i*size.Y/n, j*size.Y/n, colour, fmt.Sprintf("diff:scroll-mark:%d:%s", i, kind))
		}
		i = j
	}
}

func (v *DiffPane) LineMenuItems(u *CodeView, wt core.Worktree, sel string) []menus.MenuItem {
	var items []menus.MenuItem
	if ls, ok := v.selectionLines(); ok {
		items = append(items,
			menus.MenuItem{Id: "diff-copy", Label: "Copy", Hint: u.Hint(keymap.EditCopy), Of: keymap.EditCopy, Action: func() { v.copySelection(u) }},
			menus.MenuItem{Id: "diff-comment-selection", Label: "Comment on Selection…", Action: func() { v.openComposerFor(u, wt, sel, ls) }},
			menus.Separator(),
		)
	}
	if i := v.MenuRow; i >= 0 && i < len(v.Rows) && v.Rows[i].Kind == DiffLine {
		side := v.menuSide
		l, no := v.Rows[i].LineOn(side, v.Unified)
		if l == nil {
			side = core.SideNew
			if v.menuSide == core.SideNew {
				side = core.SideOld
			}
			l, no = v.Rows[i].LineOn(side, v.Unified)
		}
		if l != nil {
			s := lineSelection{side: side, from: i, to: i}
			label := fmt.Sprintf("Comment on Line %d…", no)
			if v.selected(i, side) && v.sel.from != v.sel.to {
				s = lineSelection{side: side, from: v.sel.from, to: v.sel.to}
				_, a := v.Rows[min(s.from, s.to)].LineOn(side, v.Unified)
				_, b := v.Rows[max(s.from, s.to)].LineOn(side, v.Unified)
				label = fmt.Sprintf("Comment on Lines %d–%d…", a, b)
			}
			text := l.Text
			items = append(items,
				menus.MenuItem{Id: "diff-comment", Label: label, Hint: u.Hint(keymap.CommentOnLines), Of: keymap.CommentOnLines, Action: func() { v.openComposerFor(u, wt, sel, s) }},
				menus.MenuItem{Id: "diff-copy-line", Label: "Copy Line", Action: func() { u.SetPendingCopy(text) }},
				menus.Separator(),
			)
			items = append(items, v.lookupMenuItems(u, wt.ID, sel, side, *l)...)
		}
	}
	items = append(items, v.revertMenuItems(u, wt, sel)...)
	if n := u.State().BatchCount(wt.ID); n > 0 {
		items = append(items,
			menus.MenuItem{Id: "diff-send-batch", Label: "Send Batch to Agent… (" + kit.Plural(n, "comment", "comments") + ")", Hint: u.Hint(keymap.SendBatch), Of: keymap.SendBatch, Action: func() {
				u.OpenBatchSheet(wt, u.TargetFor(wt, sel))
			}},
			menus.Separator(),
		)
	}
	resetHint, noReset := uiview.ResetSizeHint(u.State(), keymap.DiffZoomReset, u.Hint(keymap.DiffZoomReset))
	items = append(items,
		menus.MenuItem{Id: "diff-zoom-in", Label: "Zoom In", Hint: u.Hint(keymap.DiffZoomIn), Of: keymap.DiffZoomIn, Action: func() { u.ZoomDiff(+1) }},
		menus.MenuItem{Id: "diff-zoom-out", Label: "Zoom Out", Hint: u.Hint(keymap.DiffZoomOut), Of: keymap.DiffZoomOut, Action: func() { u.ZoomDiff(-1) }},
		menus.MenuItem{Id: "diff-zoom-reset", Label: "Reset Font Size", Hint: resetHint, Of: keymap.DiffZoomReset, Disabled: noReset, Action: func() { u.ZoomDiff(0) }},
		menus.Separator(),
		menus.MenuItem{Id: "diff-soft-wrap", Label: "Soft-Wrap Lines", Hint: u.Hint(keymap.DiffSoftWrap), Of: keymap.DiffSoftWrap, Ticked: v.Wrap, Action: func() { u.ToggleDiffWrap() }},
		menus.Separator(),
		menus.MenuItem{Id: "diff-open-in-editor", Label: "Jump to Source", Action: func() {
			line := 0
			if i := v.MenuRow; i >= 0 && i < len(v.Rows) && v.Rows[i].Kind == DiffLine {
				if l, no := v.Rows[i].LineOn(core.SideNew, v.Unified); l != nil {
					line = no
				}
			}
			u.OpenSource(wt.ID, sel, line, 0)
		}},
		onMac(menus.MenuItem{Id: "diff-open-system-editor", Label: "Open in System Editor", Action: func() {
			u.Sink().Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, sel)})
		}}, u.State().OnRemEnvWhy(wt.Path)),
		menus.MenuItem{Id: "diff-mark-reviewed", Label: "Mark Reviewed", Hint: u.Hint(keymap.MarkReviewed), Of: keymap.MarkReviewed, Action: func() { u.toggleReviewed(v, wt) }},
	)
	items = append(items, menus.MenuItem{Id: "diff-annotate", Label: "Annotate with Git Blame", Of: keymap.EditorAnnotate, Local: true, Ticked: v.blame.on,
		Disabled: !v.canBlame(u, wt, sel), Line: v.blameWhy(u, wt, sel), Action: func() { v.toggleBlame(u) }})
	switch {
	case v.Commit != "":
	case v.ownChanges():
		items = append(items, menus.Separator(), u.MoveFilesItem("diff-move-to-worktree", wt, []string{sel}), u.MoveIntoFilesItem("diff-move-into-worktree", wt, []string{sel}), onMac(menus.MenuItem{Id: "diff-delete-file", Label: "Delete File", Danger: true, Action: func() {
			u.DeleteCommitFiles(wt, []gitdiff.File{{Path: sel}})
		}}, u.State().RemEnvFileWhy(core.FileOpDelete, wt.ID, wt.ID)))
	case v.src.Ship == nil && u.BranchFilesDeletable():
		items = append(items, menus.Separator(), onMac(menus.MenuItem{Id: "diff-delete-file", Label: "Delete File", Danger: true, Action: func() {
			u.DeleteTreeFiles(wt, []uiview.PrFileRow{{Path: sel}})
		}}, u.State().RemEnvFileWhy(core.FileOpDelete, wt.ID, wt.ID)))
	}
	return items
}

func (u *CodeView) reviewedBox(gtx layout.Context, c *widget.Clickable, id string, mark core.MarkState, staleLabel string) layout.Dimensions {
	return u.reviewedBoxHint(gtx, c, id, mark, staleLabel, u.Hint(keymap.MarkReviewed))
}

func (u *CodeView) reviewedBoxHint(gtx layout.Context, c *widget.Clickable, id string, mark core.MarkState, staleLabel, hint string) layout.Dimensions {
	ic, colour, label := u.Icons().Unchecked, theme.TextDim, "Reviewed"
	switch mark {
	case core.Reviewed:
		ic, colour = u.Icons().Checked, theme.StatusColor(core.Done)
	case core.Stale:
		colour, label = theme.StatusColor(core.Working), staleLabel
	}
	return u.Ringed(gtx, c, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions { return u.reviewedFace(gtx, c, id, ic, colour, label, hint) })
}

func (u *CodeView) reviewedFace(gtx layout.Context, c *widget.Clickable, id string, ic *widget.Icon, colour color.NRGBA, label, hint string) layout.Dimensions {
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.PlainFace(gtx, gtx.Constraints.Min, c.Hovered(), u.Held(c, id))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							room := gtx.Dp(16)
							gtx.Constraints = layout.Exact(image.Pt(room, room))
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.CheckFace(gtx, u.Icons().Tick, ic == u.Icons().Checked, c.Hovered(), false)
							})
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if hint == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)
						}),
					)
				})
			},
		)
	}))
}

func (v *DiffPane) viewKey(wt core.ID, sel string) string {
	return fmt.Sprintf("%s\x00%d\x00%v%s\x00%s\x00%v\x00%s", wt, v.Pr, v.Branch, string(v.Listed)+v.Commit, sel, v.Unified, v.scope.Range())
}

func (v *DiffPane) buildKey(wt core.ID, sel string, d gitdiff.FileDiff) string {
	return fmt.Sprintf("%s\x00%s\x00%d\x00%t\x00%d\x00%s\x00%d", v.viewKey(wt, sel), hunkKey(d), v.revealGen, v.TextOK, len(v.Text), v.freshKey(), v.places.islandGen)
}

func (v *DiffPane) HighlightFor(sel string) {
	if v.tokensPath == sel {
		return
	}
	v.tokensPath = sel
	v.lineSpans = map[string][]highlight.Span{}
	v.Lines.Forget()
	v.Lexer = highlight.Lexer(sel)
	v.markdown, v.isMD = highlight.ForPath(sel).(highlight.Markdown)
	v.mdSpans = nil
}

func (v *DiffPane) Build(wt core.ID, sel string, d gitdiff.FileDiff) {
	view := v.viewKey(wt, sel)
	key := v.buildKey(wt, sel, d)
	if key == v.key {
		return
	}
	sameView := strings.HasPrefix(v.key, view+"\x00")
	sameFile := strings.HasPrefix(v.key, fmt.Sprintf("%s\x00%d\x00%v%s\x00%s\x00", wt, v.Pr, v.Branch, string(v.Listed)+v.Commit, sel))
	if !sameFile {
		v.reveal = nil
	}
	lead := v.lead
	v.lead = LineAnchor{}
	if switched := !sameView && sameFile && v.builtUnified != v.Unified && v.builtScope == v.scope.Range(); switched {
		lead = v.leadLine(v.builtUnified)
	} else if !sameView {
		lead = LineAnchor{}
	}
	if !sameView {
		v.live.reset()
	}
	v.key, v.Diff, v.Wt, v.Path = key, d, wt, sel
	v.builtUnified, v.builtScope = v.Unified, v.scope.Range()
	v.Rows = v.Rows[:0]
	v.Hover, v.sel, v.MenuRow = -1, lineSelection{}, -1
	if !sameView || !v.ed().rowsOK {
		v.ScrollX = 0
	}
	v.maxCols = 0
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			v.maxCols = max(v.maxCols, uiview.Cells(l.Text))
		}
	}
	for len(v.hunkTicks) < len(d.Hunks) {
		v.hunkTicks = append(v.hunkTicks, widget.Clickable{})
	}
	v.words = LineWords(d)
	for i := range d.Hunks {
		h := &d.Hunks[i]
		v.Rows = append(v.Rows, v.gapRows(d, i)...)
		if v.folded(i) {
			v.Rows = append(v.Rows, DiffRow{Kind: DiffFold, header: h.Header, hunk: i, gap: i, hidden: len(h.Lines), reviewedHunk: true})
			continue
		}
		if v.Unified {
			first := true
			for j := range h.Lines {
				r := DiffRow{Kind: DiffLine, Line: &h.Lines[j], hunk: i}
				if first && h.Lines[j].Kind != gitdiff.Context {
					r.first, first = true, false
				}
				v.Rows = append(v.Rows, r)
			}
			continue
		}
		v.Rows = append(v.Rows, pairLines(h, i)...)
	}
	v.Rows = append(v.Rows, v.gapRows(d, len(d.Hunks))...)
	v.indexBlocks(d)
	for len(v.rowTags) < len(v.Rows) {
		v.rowTags = append(v.rowTags, 0)
	}
	switch {
	case lead.Ok:
		v.List.List.Position = layout.Position{First: v.rowOfLead(lead), Offset: lead.offset}
	case !sameView:
		v.List.List.Position = layout.Position{}
	case v.List.List.Position.First >= len(v.Rows):
		v.List.List.Position = layout.Position{First: max(len(v.Rows)-1, 0)}
	}
}

type LineAnchor struct {
	Ok     bool
	Side   core.ThreadSide
	No     int
	skip   int
	offset int
}

func (v *DiffPane) leadLine(unified bool) LineAnchor {
	pos := v.List.List.Position
	for i := pos.First; i >= 0 && i < len(v.Rows); i++ {
		r := v.Rows[i]
		if r.Kind != DiffLine {
			continue
		}
		for _, side := range []core.ThreadSide{core.SideNew, core.SideOld} {
			if _, no := r.LineOn(side, unified); no > 0 {
				return LineAnchor{Ok: true, Side: side, No: no, skip: i - pos.First, offset: pos.Offset}
			}
		}
	}
	return LineAnchor{}
}

func (v *DiffPane) rowOfLead(a LineAnchor) int {
	if i := v.rowOfLine(a.Side, a.No); i >= 0 {
		return max(i-a.skip, 0)
	}
	for i, r := range v.Rows {
		if r.Kind != DiffLine {
			continue
		}
		if _, no := r.LineOn(a.Side, v.Unified); no > a.No {
			return max(i-1, 0)
		}
	}
	return max(len(v.Rows)-1, 0)
}

func hunkKey(d gitdiff.FileDiff) string {
	var b strings.Builder
	for _, h := range d.Hunks {
		b.WriteString(h.ID)
		b.WriteByte(',')
	}
	return b.String()
}

func pairLines(h *gitdiff.Hunk, hunk int) []DiffRow {
	var rows []DiffRow
	first := true
	add := func(r DiffRow) {
		r.hunk = hunk
		changed := (r.Left != nil && r.Left.Kind != gitdiff.Context) || (r.Right != nil && r.Right.Kind != gitdiff.Context)
		if first && changed {
			r.first, first = true, false
		}
		rows = append(rows, r)
	}
	lines := h.Lines
	for i := 0; i < len(lines); {
		l := &lines[i]
		if l.Kind == gitdiff.Context {
			add(DiffRow{Kind: DiffLine, Left: l, Right: l})
			i++
			continue
		}
		var removed, added []*gitdiff.Line
		for i < len(lines) && lines[i].Kind == gitdiff.Removed {
			removed = append(removed, &lines[i])
			i++
		}
		for i < len(lines) && lines[i].Kind == gitdiff.AddedLine {
			added = append(added, &lines[i])
			i++
		}
		for j := 0; j < max(len(removed), len(added)); j++ {
			var r DiffRow
			r.Kind = DiffLine
			if j < len(removed) {
				r.Left = removed[j]
			}
			if j < len(added) {
				r.Right = added[j]
			}
			add(r)
		}
	}
	return rows
}

func (v *DiffPane) fileHash(u *CodeView, wt core.Worktree, sel string) string {
	if s := v.src.Ship; s != nil {
		return s.F.Content
	}
	if v.Commit != "" {
		return u.TreeHashes(wt, v.FileSource())[sel]
	}
	if src, _, ok := u.TreeSourceFor(wt); ok && (v.Pr > 0 || v.Branch) {
		return u.TreeHashes(wt, src)[sel]
	}
	return u.CommitHash(sel)
}

func (v *DiffPane) pictureVersion(u *CodeView, wt core.Worktree, sel string) string {
	if !v.Branch {
		return v.fileHash(u, wt, sel)
	}
	return v.fileHash(u, wt, sel) + u.diffContent(wt, v, sel)
}

func (v *DiffPane) fileMark(u *CodeView, wt core.Worktree, sel string) core.MarkState {
	if s := v.src.Ship; s != nil {
		return s.File.Mark
	}
	if v.Commit != "" {
		src := v.FileSource()
		return u.TreeMark(wt, src, sel, u.TreeHashes(wt, src)[sel], u.diffContent(wt, v, sel))
	}
	if src, _, ok := u.TreeSourceFor(wt); ok && (v.Pr > 0 || v.Branch) {
		return u.TreeMark(wt, src, sel, u.TreeHashes(wt, src)[sel], u.diffContent(wt, v, sel))
	}
	return wt.Review.Mark(sel, u.CommitHash(sel))
}

func (v *DiffPane) hunkStart(i int) bool {
	r := v.Rows[i]
	if v.freshCount > 0 {
		if fresh, _ := v.hunkFresh(r.hunk); !fresh || r.reviewedHunk {
			return false
		}
	}
	if r.Kind == DiffFold {
		return true
	}
	if r.Kind != DiffLine || r.expanded || (i > 0 && v.Rows[i-1].Kind == DiffFold) {
		return false
	}
	return i == 0 || v.Rows[i-1].expanded || v.Rows[i-1].hunk != r.hunk
}

func (v *DiffPane) StepHunk(step int) {
	if v.Md.Shown {
		v.mdStep(step)
		return
	}
	if len(v.Rows) == 0 {
		return
	}
	pos := v.List.List.Position
	cur := pos.First
	target := -1
	if step > 0 {
		for i := cur + 1; i < len(v.Rows); i++ {
			if v.hunkStart(i) {
				target = i
				break
			}
		}
	} else {
		for i := cur - 1; i >= 0; i-- {
			if v.hunkStart(i) {
				target = i
				break
			}
		}
	}
	if target < 0 || step > 0 && !pos.BeforeEnd {
		v.edge = step
		return
	}
	v.List.List.ScrollTo(target)
}

const edgeHintFor = 2500 * time.Millisecond

func (v *DiffPane) edgeHint(u *CodeView, gtx layout.Context) string {
	if v.edge != 0 {
		v.edgeDir, v.edgeUntil, v.edge = v.edge, gtx.Now.Add(edgeHintFor), 0
	}
	if !gtx.Now.Before(v.edgeUntil) {
		return ""
	}
	u.WakeAt(v.edgeUntil)
	what, where, act := "last change", "next file", keymap.NextFile
	if v.edgeDir < 0 {
		what, where, act = "first change", "previous file", keymap.PreviousFile
	}
	if hint := u.Hint(act); hint != "" {
		return what + " · " + hint + " " + where
	}
	return what
}

func (v *DiffPane) Expanded() bool {
	if len(v.Diff.Hunks) == 0 {
		return false
	}
	for i := 0; i <= len(v.Diff.Hunks); i++ {
		if !v.reveal[i].all {
			return false
		}
	}
	return true
}

func (v *DiffPane) ToggleExpandAll(u *CodeView) {
	if v.Md.On && v.canRender(u, v.Path) {
		v.Md.whole = !v.Md.whole
		return
	}
	v.lead = v.leadLine(v.Unified)
	if v.Expanded() {
		v.reveal = nil
		v.revealGen++
		return
	}
	v.expandAll()
}

func (v *DiffPane) githubThreadsUnder(u *CodeView, wt core.Worktree, sel string, r DiffRow) ([]forge.Thread, forge.Detail) {
	if v.Pr == 0 || r.Kind != DiffLine {
		return nil, forge.Detail{}
	}
	d, ok := u.Pulls().PRDetail(wt.ID, v.Pr)
	if !ok {
		return nil, d
	}
	var out []forge.Thread
	for _, t := range d.Threads {
		if t.Path != sel || t.Line == 0 {
			continue
		}
		side := core.SideNew
		if t.Side == "LEFT" {
			side = core.SideOld
		}
		if _, no := r.LineOn(side, v.Unified); no == t.Line {
			out = append(out, t)
		}
	}
	return out, d
}

func (v *DiffPane) LayoutRow(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i int) layout.Dimensions {
	r := v.Rows[i]
	width := gtx.Constraints.Max.X
	row := func(gtx layout.Context) layout.Dimensions {
		if r.Kind == DiffFold {
			dims := v.layoutFold(u, gtx, r, width)
			v.decorateLive(u, gtx, i, width, dims.Size.Y)
			return dims
		}
		h := v.RowHeight(gtx, r, width)
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		if !v.Quiet {
			v.handlePointer(u, gtx, wt, sel, i, width, h)
		}
		if v.Unified {
			side := core.SideNew
			if r.Line != nil && r.Line.Kind == gitdiff.Removed {
				side = core.SideOld
			}
			v.drawSide(u, gtx, wt, sel, i, r, r.Line, image.Rect(0, 0, width, h), true, side)
			v.decorateUnread(gtx, r, h)
			v.decorateFresh(gtx, r, width, h)
			v.decorateLive(u, gtx, i, width, h)
			return layout.Dimensions{Size: image.Pt(width, h)}
		}
		half := width / 2
		v.drawSide(u, gtx, wt, sel, i, r, r.Left, image.Rect(0, 0, half, h), false, core.SideOld)
		kit.FillRectAt(gtx, image.Rect(half, 0, half+1, h), theme.Border)
		v.drawSide(u, gtx, wt, sel, i, r, r.Right, image.Rect(half+1, 0, width, h), true, core.SideNew)
		v.decorateUnread(gtx, r, h)
		v.decorateFresh(gtx, r, width, h)
		v.decorateLive(u, gtx, i, width, h)
		return layout.Dimensions{Size: image.Pt(width, h)}
	}
	if v.Quiet {
		return row(gtx)
	}
	threads := v.threadsUnder(i)
	ghThreads, detail := v.githubThreadsUnder(u, wt, sel, r)
	c := &u.ReviewRef().Composer
	composerHere := c.Open && c.Pane == "" && c.Path == sel && c.Anchor == i && c.Ctx.Same(v.contextKey()) && c.Seg == v.Seg
	if len(threads) == 0 && len(ghThreads) == 0 && !composerHere {
		return row(gtx)
	}
	children := []layout.FlexChild{layout.Rigid(row)}
	for _, t := range ghThreads {
		t := t
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutGitHubThread(gtx, wt, detail, t, true)
		}))
	}
	for _, t := range threads {
		t := t
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutThread(gtx, wt, t, v.Frame)
		}))
	}
	if composerHere {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutComposer(gtx, wt)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *DiffPane) handlePointer(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i, width, h int) {
	if i >= len(v.rowTags) {
		return
	}
	v.readRowPointer(u, gtx, wt, sel, i, width, h)
	defer clip.Rect{Max: image.Pt(width, h)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.rowTags[i])
}

func (v *DiffPane) readDragRow(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, width int) {
	i := -1
	switch {
	case v.ed().dragging:
		i = v.ed().pressRow
	case v.TextSel.dragging:
		i = v.TextSel.lastRow
	case v.sel.active:
		i = v.sel.from
	}
	if i < 0 || i >= len(v.Rows) || i >= len(v.rowTags) || v.Rows[i].Kind == DiffFold {
		return
	}
	v.readRowPointer(u, gtx, wt, sel, i, width, v.RowHeight(gtx, v.Rows[i], width))
}

func (v *DiffPane) readRowPointer(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i, width, h int) {
	tag := &v.rowTags[i]
	lineNoW := gtx.Dp(theme.DiffLineNoWidth)
	half := width / 2
	sideAt := func(x float32) (core.ThreadSide, bool) {
		if v.Unified {
			return core.SideNew, x < float32(lineNoW)
		}
		if x < float32(half) {
			return core.SideOld, x < float32(lineNoW)
		}
		return core.SideNew, x-float32(half+1) < float32(lineNoW)
	}
	textX := func(x float32, side core.ThreadSide) float32 {
		origin := v.textInset(gtx)
		if !v.Unified && side == core.SideNew {
			origin += half + 1
		}
		return x - float32(origin) + float32(v.ScrollX)
	}
	rowAt := func(y float32) int {
		delta := int(y) / max(h, 1)
		if y < 0 {
			delta = -((int(-y) + h - 1) / max(h, 1))
		}
		return i + delta
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Drag | pointer.Release})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			v.Hover = i
			v.hoverSide, _ = sideAt(e.Position.X)
		case pointer.Leave:
			if v.Hover == i && !v.sel.active {
				v.Hover = -1
			}
		case pointer.Press:
			side, inNumbers := sideAt(e.Position.X)
			if e.Buttons == pointer.ButtonSecondary {
				v.MenuRow, v.menuSide, v.menuCol = i, side, -1
				if l, _ := v.Rows[i].LineOn(side, v.Unified); l != nil && !inNumbers {
					v.menuCol = v.colAt(l.Text, v.wrappedX(l, textX(e.Position.X, side), e.Position.Y))
				}
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			l, _ := v.Rows[i].LineOn(side, v.Unified)
			if !inNumbers {
				if l != nil && e.Modifiers.Contain(keymap.Shortcut()) {
					col := v.colAt(l.Text, v.wrappedX(l, textX(e.Position.X, side), e.Position.Y))
					if v.ed().takes(side, l) {
						v.editPress(u, gtx, i, l, col, 0)
					}
					v.navPress(u, gtx, wt.ID, sel, l, col)
				} else if v.ed().takes(side, l) {
					v.editPress(u, gtx, i, l, v.colAt(l.Text, v.wrappedX(l, textX(e.Position.X, side), e.Position.Y)), e.Modifiers)
				} else if l != nil {
					x := v.wrappedX(l, textX(e.Position.X, side), e.Position.Y)
					v.pressText(i, side, l, x, gtx.Now)
					v.placeCaret(sel, side, l, v.colAt(l.Text, x))
					gtx.Execute(key.FocusCmd{Tag: &v.caretKeys})
				} else {
					v.TextSel = textSelection{}
				}
				continue
			}
			v.TextSel = textSelection{}
			if l == nil {
				continue
			}
			v.sel = lineSelection{active: true, side: side, from: i, to: i}
		case pointer.Drag:
			if v.ed().dragging && v.ed().pressRow == i {
				x := textX(e.Position.X, core.SideNew)
				if to := rowAt(e.Position.Y); to == i {
					l, _ := v.Rows[i].LineOn(core.SideNew, v.Unified)
					x = v.wrappedX(l, x, e.Position.Y)
				}
				v.editDrag(rowAt(e.Position.Y), x)
				continue
			}
			if v.TextSel.dragging && v.TextSel.lastRow == i {
				x := textX(e.Position.X, v.TextSel.side)
				if to := rowAt(e.Position.Y); to == i {
					l, _ := v.Rows[i].LineOn(v.TextSel.side, v.Unified)
					x = v.wrappedX(l, x, e.Position.Y)
				}
				v.dragText(rowAt(e.Position.Y), x)
				continue
			}
			if !v.sel.active || v.sel.from != i {
				continue
			}
			delta := int(e.Position.Y) / max(h, 1)
			if e.Position.Y < 0 {
				delta = -((int(-e.Position.Y) + h - 1) / max(h, 1))
			}
			to := min(max(i+delta, 0), len(v.Rows)-1)
			if l, _ := v.Rows[to].LineOn(v.sel.side, v.Unified); l != nil {
				v.sel.to = to
			}
		case pointer.Release:
			if v.ed().dragging && v.ed().pressRow == i {
				v.ed().dragging = false
				continue
			}
			if v.TextSel.dragging && v.TextSel.lastRow == i {
				v.TextSel.dragging = false
				continue
			}
			if !v.sel.active || v.sel.from != i {
				continue
			}
			v.sel.active = false
			v.openComposerFor(u, wt, sel, v.sel)
		}
	}
}

func (v *DiffPane) openComposerFor(u *CodeView, wt core.Worktree, sel string, s lineSelection) {
	from, to := min(s.from, s.to), max(s.from, s.to)
	start, end := 0, 0
	var hunk string
	for i := from; i <= to; i++ {
		l, no := v.Rows[i].LineOn(s.side, v.Unified)
		if l == nil || no == 0 {
			continue
		}
		if start == 0 || no < start {
			start = no
		}
		if no > end {
			end = no
		}
		if v.Rows[i].hunk < len(v.Diff.Hunks) {
			hunk = v.Diff.Hunks[v.Rows[i].hunk].ID
		}
	}
	if start == 0 {
		return
	}
	v.openComposer(u, wt, sel, hunk, start, end, s.side, uiview.QuoteLines(v.Diff, s.side, start, end), to)
	if !u.OverviewOpen() {
		u.SetFocusArea(uiview.AreaPane)
	}
}

func (v *DiffPane) CommentOnHover(u *CodeView, wt core.Worktree) {
	if v.Path == "" || len(v.Rows) == 0 {
		return
	}
	if v.Md.On && v.canRender(u, v.Path) && len(v.Md.pairs) > 0 {
		v.commentOnMDHover(u, wt)
		return
	}
	if v.sel.from != 0 || v.sel.to != 0 {
		v.openComposerFor(u, wt, v.Path, lineSelection{side: v.sel.side, from: v.sel.from, to: v.sel.to})
		return
	}
	if s, ok := v.selectionLines(); ok {
		v.openComposerFor(u, wt, v.Path, s)
		if c := &u.ReviewRef().Composer; c.Open && c.Path == v.Path && c.Seg == v.Seg && len(c.Quote) > 0 {
			c.Suggesting = true
			kit.SetEditorText(&c.Suggestion, uiview.SuggestionFrom(c.Quote))
		}
		return
	}
	i := v.Hover
	if i < 0 {
		for j, r := range v.Rows {
			if r.Kind == DiffLine && r.first {
				i = j
				break
			}
		}
	}
	if i < 0 {
		return
	}
	side := core.SideNew
	if l, _ := v.Rows[i].LineOn(side, v.Unified); l == nil {
		side = core.SideOld
	}
	v.openComposerFor(u, wt, v.Path, lineSelection{side: side, from: i, to: i})
}

func (v *DiffPane) selected(i int, side core.ThreadSide) bool {
	if v.sel.from == 0 && v.sel.to == 0 && !v.sel.active {
		return false
	}
	if v.sel.side != side {
		return false
	}
	from, to := min(v.sel.from, v.sel.to), max(v.sel.from, v.sel.to)
	return i >= from && i <= to
}

func (v *DiffPane) drawSide(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i int, r DiffRow, l *gitdiff.Line, rect image.Rectangle, right bool, side core.ThreadSide) {
	bg := color.NRGBA{}
	switch {
	case l == nil && right:
		bg = theme.DiffAddSoft
	case l == nil:
		bg = theme.DiffDelSoft
	case l.Kind == gitdiff.AddedLine:
		bg = theme.DiffAddBg
	case l.Kind == gitdiff.Removed:
		bg = theme.DiffDelBg
	}
	if l != nil && v.selected(i, side) {
		if l.Kind == gitdiff.AddedLine {
			bg = theme.DiffAddSel
		} else {
			bg = theme.Selected
		}
	}
	if bg != (color.NRGBA{}) {
		kit.FillRectAt(gtx, rect, bg)
	}
	defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: rect.Size()}.Push(gtx.Ops).Pop()
	lineNoW := gtx.Dp(theme.DiffLineNoWidth)
	gutterW := gtx.Dp(theme.DiffGutterWidth)
	if l != nil {
		no := l.OldNo
		if right {
			no = l.NewNo
		}
		if v.Unified {
			no = l.NewNo
			if l.Kind == gitdiff.Removed {
				no = l.OldNo
			}
		}
		hovered := v.Hover == i && v.hoverSide == side && no > 0 && u.Modal() == ""
		if hovered {
			px := gtx.Dp(20)
			py := v.CellH - gtx.Dp(2)
			st := op.Offset(image.Pt(gtx.Dp(2), gtx.Dp(1))).Push(gtx.Ops)
			kit.FillRoundRectAt(gtx, image.Rect(0, 0, px, py), theme.Accent, gtx.Dp(theme.Radius))
			pgtx := gtx
			pgtx.Constraints = layout.Exact(image.Pt(px, py))
			layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Add, 14, theme.TextOnAccent)
			})
			st.Pop()
			kit.SemanticArea(gtx, fmt.Sprintf("diff-plus:%d:%s", no, side))
		}
		if no > 0 {
			colour := theme.TextFaint
			if bg != (color.NRGBA{}) {
				colour = theme.TextDim
			}
			lgtx := gtx
			lgtx.Constraints = layout.Exact(image.Pt(lineNoW-gtx.Dp(6), v.CellH))
			layout.E.Layout(lgtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, u.Label(u.DiffFont(gtx, false), theme.TextSizeSmall, colour, fmt.Sprint(no)).Layout)
			})
		}
	}
	if right && r.first && v.ownChanges() && !v.NoTicks && !u.State().Settings.ChangesStaged && r.hunk < len(v.hunkTicks) && r.hunk < len(v.Diff.Hunks) {
		hk := v.Diff.Hunks[r.hunk]
		c := &v.hunkTicks[r.hunk]
		on := wt.Changes.HunkTicked(sel, hk.ID)
		if c.Clicked(gtx) {
			u.Sink().Push(core.TickHunk{WorktreeID: wt.ID, Path: sel, HunkID: hk.ID, On: !on})
		}
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(gutterW, v.CellH))
		st := op.Offset(image.Pt(lineNoW, 0)).Push(gtx.Ops)
		c.Layout(cgtx, kit.Labelled("hunk-tick:"+fmt.Sprint(r.hunk), func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Ringed(gtx, c, gtx.Dp(4), func(gtx layout.Context) layout.Dimensions {
					return u.CheckFace(gtx, u.Icons().Tick, on, c.Hovered(), false)
				})
			})
		}))
		st.Pop()
	}
	if v.on && r.blockFirst {
		switch {
		case v.Unified:
			v.drawRevert(u, gtx, wt, r.block, lineNoW+gutterW, gtx.Dp(revertSlot))
		case !right:
			v.drawRevert(u, gtx, wt, r.block, lineNoW, gutterW)
		}
	}
	if l == nil {
		return
	}
	x := v.textInset(gtx)
	v.textW = max(rect.Dx()-x, 0)
	if v.ed().takes(side, l) {
		textCursor(gtx, image.Rectangle{Min: image.Pt(x, 0), Max: rect.Size()})
	}
	if v.Wrap {
		v.drawWrapped(u, gtx, i, side, l, x)
		return
	}
	defer clip.Rect{Min: image.Pt(x, 0), Max: rect.Size()}.Push(gtx.Ops).Pop()
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(v.textW+v.ScrollX, rect.Dy())}
	st := op.Offset(image.Pt(x-v.ScrollX, 0)).Push(gtx.Ops)
	v.drawTextSelection(gtx, i, side, l, rect.Dy())
	v.drawEdit(gtx, side, l, rect.Dy())
	if !v.selected(i, side) {
		v.drawWords(gtx, l, rect.Dy())
	}
	v.drawHits(u, gtx, i, side, l, rect.Dy())
	v.drawText(u, tgtx, l.Text, v.ScrollX)
	v.drawCurrentHit(u, gtx, i, side, l, rect.Dy())
	v.drawCarets(gtx, side, l, rect.Dy(), 0)
	v.drawPreedit(u, gtx, side, l, rect.Dy(), 0, -1)
	v.drawReadCaret(gtx, side, l, rect.Dy(), 0)
	v.deferDocs(u, gtx, side, l, rect.Dy())
	v.deferWait(u, gtx, side, l, rect.Dy())
	st.Pop()
}

func (v *DiffPane) wrapCols(textW int) int {
	return max(textW/max(v.CellW, 1), 1)
}

func (v *DiffPane) lineRows(l *gitdiff.Line, textW int) int {
	if l == nil {
		return 1
	}
	return len(WrapStarts(l.Text, v.wrapCols(textW)))
}

func (v *DiffPane) RowHeight(gtx layout.Context, r DiffRow, width int) int {
	if !v.Wrap {
		return v.CellH
	}
	x := v.textInset(gtx)
	if v.Unified {
		return v.CellH * v.lineRows(r.Line, width-x)
	}
	half := width / 2
	return v.CellH * max(v.lineRows(r.Left, half-x), v.lineRows(r.Right, width-half-1-x))
}

func (v *DiffPane) drawWrapped(u *CodeView, gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, x int) {
	starts := WrapStarts(l.Text, v.wrapCols(v.textW))
	h := v.CellH
	for k, start := range starts {
		x0 := v.ColX(start)
		w := v.textW
		if k+1 < len(starts) {
			w = min(v.ColX(starts[k+1])-x0, w)
		}
		clipSt := clip.Rect{Min: image.Pt(x, k*h), Max: image.Pt(x+w, (k+1)*h)}.Push(gtx.Ops)
		st := op.Offset(image.Pt(x-x0, k*h)).Push(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints = layout.Constraints{Max: image.Pt(x0+w, h)}
		v.drawTextSelection(gtx, i, side, l, h)
		v.drawEdit(gtx, side, l, h)
		if !v.selected(i, side) {
			v.drawWords(gtx, l, h)
		}
		v.drawHits(u, gtx, i, side, l, h)
		v.drawText(u, tgtx, l.Text, x0)
		v.drawCurrentHit(u, gtx, i, side, l, h)
		end := 0
		if k+1 == len(starts) {
			end = x0 + w
		}
		v.drawCarets(gtx, side, l, h, end)
		to := -1
		if k+1 < len(starts) {
			to = starts[k+1]
		}
		v.drawPreedit(u, gtx, side, l, h, start, to)
		v.drawReadCaret(gtx, side, l, h, end)
		v.deferDocs(u, gtx, side, l, h)
		if k == 0 {
			v.deferWait(u, gtx, side, l, h)
		}
		st.Pop()
		clipSt.Pop()
	}
}

func (v *DiffPane) wrappedX(l *gitdiff.Line, x, y float32) float32 {
	if !v.Wrap || l == nil {
		return x
	}
	starts := WrapStarts(l.Text, v.wrapCols(v.textW))
	k := min(max(int(y)/max(v.CellH, 1), 0), len(starts)-1)
	x0 := float32(v.ColX(starts[k]))
	if k+1 < len(starts) {
		x = min(x, float32(v.ColX(starts[k+1]))-x0)
	}
	return x0 + max(x, 0)
}

func (v *DiffPane) drawWords(gtx layout.Context, l *gitdiff.Line, height int) {
	spans := v.words[l]
	if len(spans) == 0 {
		return
	}
	fill := theme.DiffAddWord
	if l.Kind == gitdiff.Removed {
		fill = theme.DiffDelWord
	}
	for _, sp := range spans {
		x0 := v.ColX(uiview.Cells(l.Text[:sp.Start]))
		x1 := v.ColX(uiview.Cells(l.Text[:sp.End]))
		kit.FillRectAt(gtx, image.Rect(x0, 1, x1, height-1), fill)
	}
}

func LineWords(d gitdiff.FileDiff) map[*gitdiff.Line][]gitdiff.Span {
	out := map[*gitdiff.Line][]gitdiff.Span{}
	for hi := range d.Hunks {
		lines := d.Hunks[hi].Lines
		for i := 0; i < len(lines); {
			if lines[i].Kind != gitdiff.Removed {
				i++
				continue
			}
			start := i
			for i < len(lines) && lines[i].Kind == gitdiff.Removed {
				i++
			}
			mid := i
			for i < len(lines) && lines[i].Kind == gitdiff.AddedLine {
				i++
			}
			for j := 0; j < min(mid-start, i-mid); j++ {
				a, b := &lines[start+j], &lines[mid+j]
				if old, neu, ok := gitdiff.CodeWordDiff(a.Text, b.Text); ok {
					out[a], out[b] = old, neu
				}
			}
		}
	}
	return out
}

func (v *DiffPane) drawText(u *CodeView, gtx layout.Context, text string, skip int) {
	if len(text) > diffLineMaxBytes {
		v.layoutText(u, gtx, text, skip)
		return
	}
	v.Lines.Draw(gtx, text, func(gtx layout.Context) {
		v.layoutText(u, gtx, text, 0)
	})
}

func (v *DiffPane) layoutText(u *CodeView, gtx layout.Context, text string, skip int) {
	regular := u.DiffFont(gtx, false)
	col := 0
	maxX := gtx.Constraints.Max.X
	for p := range v.Pieces(text) {
		f := regular
		if p.Style != 0 {
			f = styledFont(regular, u.DiffFont(gtx, true), p.Style)
		}
		colour := p.Colour
		v.segs = uiview.AppendSegments(v.segs[:0], p.Text)
		for _, seg := range v.segs {
			x := v.ColX(col)
			col += uiview.Cells(seg)
			if x >= maxX {
				return
			}
			if v.ColX(col) < skip {
				continue
			}
			value := strings.ReplaceAll(seg, "\t", "    ")
			v.drawCells(u, gtx, f, colour, value, x, maxX-x, gtx.Constraints.Max.Y)
			if p.Style&highlight.Strike != 0 {
				sy := strikeY(gtx.Constraints.Max.Y, v.textH, v.ascent)
				kit.FillRectAt(gtx, image.Rect(x, sy, v.ColX(col), sy+max(gtx.Dp(1), 1)), colour)
			}
		}
	}
}

func (v *DiffPane) drawCells(u *CodeView, gtx layout.Context, f fontFont, colour color.NRGBA, value string, x, maxW, height int) {
	v.cols = uiview.AppendRuneCols(v.cols[:0], value)
	uiview.LabelRun(gtx, image.Pt(x, 0), v.cols, v.CellW, height, value)
	baseline := (height-v.textH)/2 + v.ascent
	v.glyphRun.Draw(gtx, u.Th.Shaper, f, v.FontSize, colour, value, v.cols, v.CellW, maxW, u.StemTable(gtx, f, v.FontSize), image.Pt(x, baseline))
}

type diffPiece struct {
	Text   string
	Colour color.NRGBA
	Style  highlight.Style
}

func (v *DiffPane) Pieces(text string) iter.Seq[diffPiece] {
	return func(yield func(diffPiece) bool) {
		var spans []highlight.Span
		if v.Styled {
			spans = v.markdownSpans(text)
		} else {
			spans = v.LineSpans(text)
		}
		col, at := 0, 0
		byteAt := func(c int) int {
			for col < c && at < len(text) {
				_, n := utf8.DecodeRuneInString(text[at:])
				at += n
				col++
			}
			return at
		}
		pos := 0
		for _, sp := range spans {
			from := byteAt(sp.Start)
			if from > pos && !yield(diffPiece{Text: text[pos:from], Colour: theme.SyntaxText}) {
				return
			}
			to := byteAt(sp.End)
			if to > from && !yield(diffPiece{Text: text[from:to], Colour: spanColour(sp.Kind, sp.Style), Style: sp.Style}) {
				return
			}
			pos = to
		}
		if pos < len(text) {
			yield(diffPiece{Text: text[pos:], Colour: theme.SyntaxText})
		}
	}
}

func (v *DiffPane) LineSpans(text string) []highlight.Span {
	spans, ok := v.lineSpans[text]
	if !ok {
		spans = highlight.Line(v.Lexer, text)
		if v.lineSpans == nil {
			v.lineSpans = map[string][]highlight.Span{}
		}
		v.lineSpans[text] = spans
	}
	return spans
}

func (v *DiffPane) markdownSpans(text string) []highlight.Span {
	spans, ok := v.mdSpans[text]
	if !ok {
		spans = v.markdown.Line(text)
		if v.mdSpans == nil {
			v.mdSpans = map[string][]highlight.Span{}
		}
		v.mdSpans[text] = spans
	}
	return spans
}

func (v *DiffPane) ColX(col int) int { return col * v.CellW }

func (u *CodeView) StrokeRoundRect(gtx layout.Context, size image.Point, c color.NRGBA, radius int) {
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, radius, 1, c)
}

func (v *DiffPane) sourcePlace() (line, col int) {
	if e := v.ed(); e.ready() && e.St.Focused {
		c := e.St.Caret()
		return c.Line + 1, c.Col
	}
	return v.selectedLineNo(), 0
}

func (u *CodeView) OpenSource(wt core.ID, path string, line, col int) {
	u.saveDiffEdit()
	u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.Diff++ })
	u.Sink().Push(core.OpenFile{WorktreeID: wt, Path: path, Line: line, Col: col, Pin: true, Source: true})
}

func (v *DiffPane) selectedLineNo() int {
	if !v.sel.active {
		return 0
	}
	from := min(v.sel.from, v.sel.to)
	if from < 0 || from >= len(v.Rows) || v.Rows[from].Kind != DiffLine {
		return 0
	}
	if l, no := v.Rows[from].LineOn(core.SideNew, v.Unified); l != nil {
		return no
	}
	return 0
}

type diffKindMemo struct {
	at         *gitdiff.Hunk
	n          int
	why, words string
}

func (v *DiffPane) kindOf(d gitdiff.FileDiff) string {
	var at *gitdiff.Hunk
	if len(d.Hunks) > 0 {
		at = &d.Hunks[0]
	}
	if at != v.kind.at || len(d.Hunks) != v.kind.n {
		v.kind = diffKindMemo{at: at, n: len(d.Hunks)}
		if at != nil {
			v.kind.why, v.kind.words = diffKind(gitdiff.File{}, d)
		}
	}
	return v.kind.why
}

func (v *DiffPane) readSetup(wt core.Worktree, path, content string, quiet, reviewed bool) {
	t := &v.Read
	if t.built != v.key || t.path != path {
		t.built, t.path = v.key, path
		t.keys = gitdiff.ChangeKeys(v.Diff)
		if t.lineAt == nil {
			t.lineAt = map[*gitdiff.Line]int32{}
		}
		clear(t.lineAt)
		t.blockOf, t.done = t.blockOf[:0], t.done[:0]
		t.left = t.left[:0]
		t.sideOf, t.noOf, t.pairsOf = t.sideOf[:0], t.noOf[:0], ""
		b := int32(0)
		for hi := range v.Diff.Hunks {
			lines := v.Diff.Hunks[hi].Lines
			for i := 0; i < len(lines); {
				if lines[i].Kind == gitdiff.Context {
					i++
					continue
				}
				n := int32(0)
				for i < len(lines) && lines[i].Kind == gitdiff.Removed {
					t.lineAt[&lines[i]] = int32(len(t.done))
					t.blockOf, t.done = append(t.blockOf, b), append(t.done, false)
					t.sideOf, t.noOf = append(t.sideOf, true), append(t.noOf, int32(lines[i].OldNo))
					i, n = i+1, n+1
				}
				for i < len(lines) && lines[i].Kind == gitdiff.AddedLine {
					t.lineAt[&lines[i]] = int32(len(t.done))
					t.blockOf, t.done = append(t.blockOf, b), append(t.done, false)
					t.sideOf, t.noOf = append(t.sideOf, false), append(t.noOf, int32(lines[i].NewNo))
					i, n = i+1, n+1
				}
				t.left = append(t.left, n)
				b++
			}
		}
		clear(t.since)
		t.seen = t.seen[:0]
	}
	t.quiet, t.reviewed = quiet, reviewed
	if at := mapIdentity(wt.Review.Seen); at != t.marks || t.content != content || len(t.seen) != len(t.keys) {
		t.marks, t.content = at, content
		t.all = wt.Review.Seen.Has(path, content)
		t.seen = t.seen[:0]
		for _, k := range t.keys {
			t.seen = append(t.seen, t.all || wt.Review.Seen.HasChange(path, k))
		}
		if !t.all && len(t.keys) > 0 {
			t.all = true
			for _, s := range t.seen {
				t.all = t.all && s
			}
		}
	}
}

func (u *CodeView) diffContent(wt core.Worktree, v *DiffPane, sel string) string {
	ch, src, ok := u.DiffChanges(wt, v.Pr, v.Branch, v.scope)
	if !ok {
		return ""
	}
	c := &v.Read.contentOf
	if c.path == sel && c.files == sliceIdentity(ch.Files) && c.pins == sliceIdentity(wt.Changes.Pinned) {
		return c.key
	}
	c.path, c.files, c.pins, c.key = sel, sliceIdentity(ch.Files), sliceIdentity(wt.Changes.Pinned), ""
	for _, f := range ch.Files {
		if f.Path != sel {
			continue
		}
		c.key = u.DiffFileContent(wt, f, src, v.scope, ch.Base)
		if c.key == "" {
			c.path = ""
		}
		break
	}
	return c.key
}

func sliceIdentity[T any](s []T) unsafe.Pointer { return unsafe.Pointer(unsafe.SliceData(s)) }

func mapIdentity[K comparable, V any](m map[K]V) unsafe.Pointer {
	if m == nil {
		return nil
	}
	return *(*unsafe.Pointer)(unsafe.Pointer(&m))
}
