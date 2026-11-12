package ui

import (
	"fmt"
	"image"
	"image/color"
	"iter"
	"path"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/alecthomas/chroma/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type diffRowKind int

const (
	diffFold diffRowKind = iota
	diffLine
)

type diffRow struct {
	kind         diffRowKind
	header       string
	left, right  *gitdiff.Line
	line         *gitdiff.Line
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

func (r diffRow) lineOn(side core.ThreadSide, unified bool) (*gitdiff.Line, int) {
	if unified {
		if r.line == nil {
			return nil, 0
		}
		if side == core.SideOld {
			if r.line.Kind == gitdiff.AddedLine {
				return nil, 0
			}
			return r.line, r.line.OldNo
		}
		if r.line.Kind == gitdiff.Removed {
			return nil, 0
		}
		return r.line, r.line.NewNo
	}
	if side == core.SideOld {
		if r.left == nil {
			return nil, 0
		}
		return r.left, r.left.OldNo
	}
	if r.right == nil {
		return nil, 0
	}
	return r.right, r.right.NewNo
}

type lineSelection struct {
	active bool
	side   core.ThreadSide
	from   int
	to     int
}

type diffPane struct {
	list widget.List
	revertBlocks
	blame        diffBlame
	hbar         widget.Scrollbar
	key          string
	rows         []diffRow
	words        map[*gitdiff.Line][]gitdiff.Span
	expandAllBtn widget.Clickable
	wrapBtn      widget.Clickable
	img          imageView
	md           mdDiff
	outline      mdOutline
	doc          *docMode
	scope        core.CommitScope
	scopeChip    scopeCombo
	live         liveState
	find         diffFind
	textSel      textSelection
	fresh        []bool
	freshCount   int
	onlyNew      bool
	onlyNewBtn   widget.Clickable
	oldHunkBtns  []widget.Clickable
	reveal       map[int]gapReveal
	revealGen    int
	places       threadPlaces
	foldButtons  []foldButtons
	text         []string
	textOK       bool
	diff         gitdiff.FileDiff
	wt           core.ID
	path         string
	pr           int
	branch       bool

	unified                 bool
	builtUnified            bool
	builtScope              string
	lead                    lineAnchor
	edge, edgeDir           int
	edgeUntil               time.Time
	viewLoaded              bool
	prev, next, side, unify widget.Clickable
	openEditor, besideBtn   widget.Clickable
	kind                    diffKindMemo
	markReviewed            widget.Clickable
	hunkTicks               []widget.Clickable
	cellH, cellW            int
	textH, ascent           int
	metric                  unit.Metric
	glyphRun                cellRun
	cols                    []int
	fontSize                unit.Sp
	fontFamily, fontWeight  string
	lexer                   chroma.Lexer
	tokens                  map[string][]chroma.Token
	tokensPath              string
	markdown                highlight.Markdown
	isMD                    bool
	styled                  bool
	mdSpans                 map[string][]highlight.Span
	segs                    []string
	lines                   diffLines

	rowTags   []int
	hover     int
	hoverSide core.ThreadSide
	sel       lineSelection
	frame     int

	rowMenu  menu
	menuRow  int
	menuSide core.ThreadSide

	scrollX int
	maxCols int
	textW   int
	hscroll int
	wrap    bool

	scrollTo core.ID
	backTo   diffBack

	edit diffEdit
	nav  diffNav

	src     diffSrc
	seg     string
	noTicks bool
	quiet   bool

	read readTrack

	beside      core.ID
	besideBelow bool
	besideFrac  float32
	besideClose widget.Clickable
	besideFlip  widget.Clickable
}

func (v *diffPane) setUnified(u *UI, on bool) {
	v.unified = on
	u.sink.Push(core.SetDiffUnified{On: on})
}

func (v *diffPane) showBeside(paneID core.ID) {
	v.beside = paneID
	if v.besideFrac == 0 {
		v.besideFrac = 0.45
	}
}

type diffSrc struct {
	path   string
	pr     int
	branch bool
	scope  core.CommitScope
	ship   *diffShip
}

func (u *UI) diffTabSrc(wt core.Worktree) diffSrc {
	s := diffSrc{path: wt.Changes.Selected}
	switch {
	case u.branchDiffActive(wt):
		s.path, s.branch, s.scope = wt.PR.Branch.Selected, true, wt.PR.Branch.Scope
	case u.prDiffActive(wt):
		s.path, s.pr, s.scope = wt.PR.Selected, wt.PR.Number, wt.PR.Scope
	}
	return s
}

func (v *diffPane) layout(u *UI, gtx layout.Context, wt core.Worktree, src diffSrc) layout.Dimensions {
	fill(gtx, theme.Bg)
	v.measure(u, gtx)
	v.frame++
	v.on = false
	v.wrap = u.state.Settings.DiffWrap
	if !v.viewLoaded {
		v.viewLoaded = true
		v.unified = u.state.Settings.DiffUnified
		v.md.picks = [2]bool{u.state.Settings.DiffRendered, u.state.Settings.DiffRenderedHTML}
		v.pickRendered(v.path)
	}
	if v.wrap {
		v.scrollX = 0
	}
	v.seg = ""
	if s := src.ship; s != nil {
		v.seg, v.noTicks = s.f.seg, true
	}
	if v.seg == "" {
		u.restoreNote(wt, "diff", core.ApprovalCard{})
	}
	v.src = src
	sel, pr, branch, scope := src.path, src.pr, src.branch, src.scope
	if pr != v.pr || branch != v.branch {
		v.pr, v.branch = pr, branch
		v.key = ""
	}
	if !core.SelectedFile(sel) {
		if src.ship != nil {
			return u.emptyHint(gtx, "Nothing changed here.")
		}
		return u.emptyHint(gtx, "Select a file in the Commit tool window.")
	}
	v.pickRendered(sel)
	v.highlightFor(sel)
	v.styled = v.isMD && !u.state.Settings.Editor.MarkdownPlainSource
	v.lines.newFrame(diffLinesStamp{size: v.fontSize, family: v.fontFamily, weight: v.fontWeight, metric: v.metric, palette: theme.Current(), styled: v.styled, shaper: u.th.Shaper})
	var d gitdiff.FileDiff
	loaded := false
	if scope != v.scope {
		v.scope, v.key = scope, ""
	}
	switch {
	case !scope.All() && u.history != nil:
		d, loaded = u.history.ScopeDiff(wt.ID, pr, scope, sel)
	case branch:
		d, loaded = u.branches.BranchDiff(wt.ID, sel)
	case pr > 0:
		d, loaded = u.pulls.PRDiff(wt.ID, pr, sel)
	case u.changes != nil:
		d, loaded = u.changes.Diff(wt.ID, sel)
	}
	if !loaded && v.key != "" && v.wt == wt.ID && v.path == sel {
		d, loaded = v.diff, true
	}
	v.md.shown = v.md.on && v.canRender(u, sel)
	v.editSession(u, gtx, wt.ID, sel, v.editable(u))
	v.editInput(u, gtx, wt)
	if v.md.shown && v.doc == nil {
		v.readOnlyKeys(u, gtx, sel)
	}
	v.navSession(u, gtx, wt, sel)
	d, loaded = v.edit.current(u, d, loaded)
	if v.prev.Clicked(gtx) {
		v.stepHunk(-1)
	}
	if v.next.Clicked(gtx) {
		v.stepHunk(1)
	}
	if v.side.Clicked(gtx) {
		v.setUnified(u, false)
	}
	if v.expandAllBtn.Clicked(gtx) {
		v.toggleExpandAll(u)
	}
	if v.wrapBtn.Clicked(gtx) {
		u.toggleDiffWrap()
	}
	if v.unify.Clicked(gtx) {
		v.setUnified(u, true)
	}
	if v.md.chip.Clicked(gtx) {
		v.setRendered(u, !v.md.on)
		u.sink.Push(core.SetDiffRendered{On: v.md.on, HTML: isHTMLPath(sel)})
	}
	if v.openEditor.Clicked(gtx) {
		line, col := v.sourcePlace()
		u.openSource(wt.ID, sel, line, col)
	}
	if v.besideBtn.Clicked(gtx) {
		u.toggleBeside(v, wt)
	}
	if v.markReviewed.Clicked(gtx) {
		u.toggleReviewed(v, wt)
	}
	if loaded {
		v.handleFolds(gtx)
		if u.texts != nil {
			v.text, v.textOK = u.texts.DiffText(wt.ID, pr, branch, scope, sel, hunkKey(d))
		}
		if v.edit.rowsOK {
			v.text, v.textOK = v.edit.lines, true
		}
		own := v.edit.rowsOK && (v.edit.edited || strings.HasPrefix(v.key, v.viewKey(wt.ID, sel)+"\x00") && v.edit.builtOK && v.edit.rowsVer == v.edit.builtVer)
		if v.onlyNewBtn.Clicked(gtx) {
			v.onlyNew = !v.onlyNew
		}
		for i := range v.oldHunkBtns {
			if v.oldHunkBtns[i].Clicked(gtx) {
				v.onlyNew = false
			}
		}
		c := &u.review.composer
		busy := (c.open && c.path == sel) || v.sel.active || v.textSel.on || v.textSel.dragging || v.md.textSel.on || v.md.textSel.dragging
		if !own && strings.HasPrefix(v.key, v.viewKey(wt.ID, sel)+"\x00") && v.liveHoldBack(u, gtx, sel, hunkKey(d), busy) {
			d = v.diff
			v.edit.rowsOK = false
			if u.texts != nil {
				v.text, v.textOK = u.texts.DiffText(wt.ID, pr, branch, scope, sel, hunkKey(d))
			}
		}
		v.diff = d
		v.on = v.revertable(u)
		v.updateFresh(u, wt, sel, v.fileMark(u, wt, sel))
		if !v.md.shown {
			v.syncPlaces(u, wt.ID, sel, d, false)
		}
		before := len(v.rows)
		var old []diffRow
		oldFirst := v.list.List.Position.First
		if own && v.buildKey(wt.ID, sel, d) != v.key {
			v.editReveal(d, v.rows)
		} else if v.edit.reveal {
			v.editReveal(d, nil)
		}
		rebuild := v.buildKey(wt.ID, sel, d) != v.key
		if rebuild {
			old = slices.Clone(v.rows)
		}
		v.build(wt.ID, sel, d)
		if v.doc == nil {
			content, quiet := "", false
			if s := src.ship; s != nil {
				content, quiet = s.f.content, s.f.quiet || s.f.group == "ship:left"
			} else {
				content = u.diffContent(wt, v, sel)
			}
			v.readSetup(wt, sel, content, quiet, v.fileMark(u, wt, sel) == core.Reviewed)
		}
		v.edit.builtOK, v.edit.builtVer, v.edit.edited = v.edit.rowsOK, v.edit.rowsVer, false
		switch {
		case own && hunkKey(d) != v.live.hunks:
			v.live.hunks, v.live.pending, v.live.waiting = hunkKey(d), "", false
			if old != nil {
				if j := anchorRow(old, v.rows, oldFirst); j >= 0 {
					v.list.List.Position.First = j
				}
			}
			v.remapLive(old)
		case hunkKey(d) != v.live.hunks:
			v.startLive(u, gtx, old, oldFirst, hunkKey(d))
		case rebuild:
			v.remapLive(old)
		}
		if c.open && c.path == sel && c.seg == v.seg && (len(v.rows) != before || c.anchor < 0) {
			if i := v.rowOfLine(c.side, c.end); i >= 0 {
				c.anchor = i
			}
		}
		v.scrollToThread(u, sel)
		v.scrollBack(sel)
		v.followCaret()
		v.findInput(u, gtx)
	}
	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(v.toolbar(u, wt, sel, d)),
			layout.Rigid(hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if src.ship != nil {
					return u.shipMarkStrip(gtx, src.ship.f)
				}
				return u.layoutBatchBar(gtx, wt)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutEditStrips(u, gtx) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				switch {
				case !loaded:
					return u.loadingHint(gtx, "Reading diff…")
				case v.drawsSVG(u, sel):
					v.readWhole(u, gtx, wt)
					return v.layoutImages(u, gtx, wt, sel, v.fileHash(u, wt, sel))
				case d.Binary && u.images != nil && diffimage.Is(sel):
					v.readWhole(u, gtx, wt)
					return v.layoutImages(u, gtx, wt, sel, v.fileHash(u, wt, sel))
				case d.Binary:
					v.readWhole(u, gtx, wt)
					if sizes := sizesWords(d.OldSize, d.NewSize); sizes != "" {
						return u.emptyHint(gtx, "Binary file, no text diff: "+sizes+".")
					}
					return u.emptyHint(gtx, "Binary file, no text diff.")
				case v.kindOf(d) != "":
					if v.kind.why != "toobig" {
						v.readWhole(u, gtx, wt)
					}
					return u.emptyHint(gtx, v.kind.words+": Jump to Source opens it.")
				case len(d.Hunks) == 0 && !(v.edit.touched && v.edit.builtOK):
					v.readWhole(u, gtx, wt)
					return u.emptyHint(gtx, "No changes in "+path.Base(sel)+".")
				case v.md.on && v.canRender(u, sel):
					v.read.shown.reset()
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
				v.rowMenu.layout(u, rgtx, func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Max
					gtx.Constraints = layout.Exact(size)
					sa := clip.Rect{Max: size}.Push(gtx.Ops)
					semanticArea(gtx, "diff:rows")
					sa.Pop()
					v.dragScrollbars(gtx, size)
					v.readDragRow(u, gtx, wt, sel, size.X)
					stack := v.handleScroll(gtx)
					v.read.shown.reset()
					layoutList(gtx, &v.list.List, len(v.rows), func(gtx layout.Context, i int) layout.Dimensions {
						dims := v.layoutRow(u, gtx, wt, sel, i)
						if v.blame.heights != nil {
							v.blame.heights[i] = dims.Size.Y
						}
						v.read.shown.add(i, dims.Size.Y)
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
				}, v.lineMenuItems(u, wt, sel))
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
	_, _, pane, ok := u.state.Pane(v.beside)
	if !ok || pane.Kind != core.PaneAgent {
		v.beside = ""
		return content(gtx)
	}
	return v.layoutBeside(u, gtx, pane, content)
}

func (v *diffPane) contextKey() core.ThreadContext {
	switch {
	case v.doc != nil:
		return core.ThreadContext{Kind: core.ContextFile}
	case v.branch:
		return core.ThreadContext{Kind: core.ContextBranch}
	case v.pr > 0:
		return core.ThreadContext{Kind: core.ContextPR, PR: v.pr}
	}
	return core.ThreadContext{}
}

func (v *diffPane) threadContext(u *UI, wt core.Worktree) core.ThreadContext {
	c := v.contextKey()
	c.Range = v.scope.Range()
	switch {
	case c.Kind == core.ContextPR && u.pulls != nil:
		if d, ok := u.pulls.PRDetail(wt.ID, c.PR); ok {
			c.Base, c.Commit = d.PR.BaseRef, d.PR.HeadOID
		}
	case c.Kind == core.ContextBranch && u.branches != nil:
		if info, ok := u.branches.BranchInfo(wt.ID); ok {
			c.Base, c.Commit = info.Base, info.Point.Head
		}
	}
	return c
}

func (v *diffPane) scrollToThread(u *UI, sel string) {
	if v.scrollTo == "" || len(v.rows) == 0 {
		return
	}
	_, t, ok := u.state.Thread(v.scrollTo)
	if !ok {
		v.scrollTo = ""
		return
	}
	if t.Path != sel {
		return
	}
	if v.md.on && v.canRender(u, sel) {
		if v.mdScrollToThread(u, sel, t) {
			v.scrollTo = ""
		}
		return
	}
	if pl, ok := v.places.placeOf(t.ID); ok {
		if i := v.rowOfLine(pl.side, pl.end); i >= 0 {
			v.list.List.ScrollTo(max(i-3, 0))
		}
	}
	v.scrollTo = ""
}

type diffBack struct {
	path   string
	pr     int
	branch bool
	at     lineAnchor
}

func (v *diffPane) scrollBack(sel string) {
	b := v.backTo
	if !b.at.ok || len(v.rows) == 0 {
		return
	}
	if b.path == sel && b.pr == v.pr && b.branch == v.branch {
		v.list.List.Position = layout.Position{First: v.rowOfLead(b.at)}
	}
	v.backTo = diffBack{}
}

func (v *diffPane) inView(cur core.NavPlace) (core.LineRef, bool) {
	if v.path != cur.Path || v.pr != cur.PR || v.branch != cur.Branch || v.md.shown || len(v.rows) == 0 {
		return core.LineRef{}, false
	}
	if pos := v.list.List.Position; pos.First == 0 && pos.Offset == 0 {
		return core.LineRef{}, true
	}
	a := v.leadLine(v.unified)
	if !a.ok {
		return core.LineRef{}, false
	}
	return core.LineRef{Line: a.no, Old: a.side == core.SideOld}, true
}

func (u *UI) toggleBeside(v *diffPane, wt core.Worktree) {
	if v.beside != "" {
		v.beside = ""
		return
	}
	id, newAgent := u.defaultAgent(wt, v.path)
	if newAgent {
		return
	}
	if ag, ok := u.state.Agent(id); ok {
		v.showBeside(ag.PaneID)
	}
}

func (u *UI) toggleReviewed(v *diffPane, wt core.Worktree) {
	switch {
	case v.src.ship != nil:
		if v.src.ship.reviewed != nil {
			v.src.ship.reviewed(wt)
		}
	case v.pr > 0 || v.branch:
		u.markSelectedTreeReviewed(wt)
	default:
		u.markSelectedReviewed()
	}
}

func (v *diffPane) layoutBeside(u *UI, gtx layout.Context, pane core.Pane, content layout.Widget) layout.Dimensions {
	if v.besideClose.Clicked(gtx) {
		v.beside = ""
		return content(gtx)
	}
	if v.besideFlip.Clicked(gtx) {
		v.besideBelow = !v.besideBelow
	}
	ag, _ := u.state.AgentForPane(pane.ID)
	axis := layout.Horizontal
	if v.besideBelow {
		axis = layout.Vertical
	}
	agentPane := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 28, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad + 2, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						flip := u.icons.down
						if v.besideBelow {
							flip = u.icons.sideBySide
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.dotWidget(u.state.AgentStatus(&ag), false)),
							hspace(theme.PadSmall),
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, truncate(u.agentLabel(ag), 36)).Layout),
							hspace(theme.PadSmall),
							layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+u.activityText(ag, gtx.Now)).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.iconButton(gtx, &v.besideFlip, "beside:flip", flip, false, 22)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.iconButton(gtx, &v.besideClose, "beside:close", u.icons.close, false, 22)
							}),
						)
					})
				})
			}),
			layout.Rigid(hline(theme.Border)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.area("beside:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
					return u.term.layout(u, gtx, pane, u.shells(pane.ID))
				})(gtx)
			}),
		)
	}
	frac := v.besideFrac
	return layout.Flex{Axis: axis}.Layout(gtx,
		layout.Flexed(1-frac, content),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if axis == layout.Horizontal {
				return vline(theme.Border)(gtx)
			}
			return hline(theme.Border)(gtx)
		}),
		layout.Flexed(frac, agentPane),
	)
}

func (v *diffPane) measure(u *UI, gtx layout.Context) {
	size, family, weight := u.diffFontSize(), u.state.Settings.TerminalFont, u.state.Settings.TerminalWeight
	if v.cellH != 0 && v.fontSize == size && v.fontFamily == family && v.fontWeight == weight && v.metric == gtx.Metric {
		return
	}
	v.fontSize, v.fontFamily, v.fontWeight, v.metric = size, family, weight, gtx.Metric
	var ops op.Ops
	m := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1000, 1000)}, Metric: gtx.Metric}
	dims := u.label(u.diffFont(gtx, false), size, theme.Text, "M").Layout(m)
	v.cellW = u.cellWidth(gtx, u.diffFont(gtx, false), size)
	v.cellH = dims.Size.Y + gtx.Dp(3)
	v.textH, v.ascent = dims.Size.Y, dims.Size.Y-dims.Baseline
}

func (v *diffPane) toolbar(u *UI, wt core.Worktree, sel string, d gitdiff.FileDiff) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return hbar(gtx, theme.ToolHeaderHeight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:prev", "", keymap.PreviousChange, tipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.prev, "diff:prev", u.icons.up, false, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:next", "", keymap.NextChange, tipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.next, "diff:next", u.icons.down, false, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:open-editor", "Jump to Source", "", tipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.openEditor, "diff:open-editor", u.icons.edit, false, 22)
						})
					}),
					hspace(theme.Pad),
					layout.Rigid(vline(theme.BorderLight)),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:side-by-side", "", keymap.ToggleUnified, tipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.side, "diff:side-by-side", u.icons.sideBySide, !v.unified, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:unified", "", keymap.ToggleUnified, tipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.unify, "diff:unified", u.icons.unified, v.unified, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:expand-all", "", keymap.DiffExpandAll, tipBelow, func(gtx layout.Context) layout.Dimensions {
							lit := v.expanded()
							if v.md.on && v.canRender(u, sel) {
								lit = v.md.whole
							}
							return u.iconButton(gtx, &v.expandAllBtn, "diff:expand-all", u.icons.expandAll, lit, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:wrap", "", keymap.DiffSoftWrap, tipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.wrapBtn, "diff:wrap", u.icons.wrap, v.wrap, 22)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return v.renderChip(u, gtx, sel)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						src := fileSource{number: v.pr, branch: v.branch}
						if v.src.ship != nil || !u.hasScopeCombo(wt, src) {
							return layout.Dimensions{}
						}
						det := github.Detail{}
						if v.pr > 0 && u.pulls != nil {
							det, _ = u.pulls.PRDetail(wt.ID, v.pr)
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.layoutScopeChip(gtx, &v.scopeChip, "diff:scope-chip", wt, src, det)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						label := sel
						switch {
						case v.src.ship != nil && v.src.ship.f.label != "":
							label = sel + " · " + v.src.ship.f.label
						case v.pr > 0:
							label = fmt.Sprintf("PR #%d · %s", v.pr, sel)
						case v.branch && u.branches != nil:
							info, _ := u.branches.BranchInfo(wt.ID)
							label = fmt.Sprintf("%s → %s · %s", wt.Branch, info.Base, sel)
						}
						return u.area("diff:path:"+label, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, label).Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						from := u.navFrom()
						if from == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx,
							u.area("diff:from", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, from).Layout))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.live.rewritten || !v.hasBars() {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.outlineTag(gtx, "diff:rewritten", "File largely rewritten", theme.Accent)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						kind := u.fileKind(wt, fileSource{number: v.pr, branch: v.branch}, sel)
						label, ok := quietKindLabel(kind)
						if !ok {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.outlineTag(gtx, "diff:kind:"+label, label, theme.TextDim)
						})
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						n := len(d.Hunks)
						s := fmt.Sprintf("%d differences", n)
						if n == 1 {
							s = "1 difference"
						}
						if v.md.on && v.canRender(u, sel) && len(v.md.pairs) > 0 {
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
							return labelledBox("diff:edge", u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, hint).Layout)(gtx)
						}
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:batch", "", keymap.SendBatch, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
							return u.batchButton(gtx, wt)
						})
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						mark := v.fileMark(u, wt, sel)
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.actionTip(gtx, "diff:mark-reviewed", "Mark Reviewed", keymap.MarkReviewed, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
									return u.reviewedBox(gtx, &v.markReviewed, "diff:mark-reviewed", mark, v.staleLabel())
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if v.fresh == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.chip(gtx, &v.onlyNewBtn, "diff:only-new", "Only new", v.onlyNew)
								})
							}),
						)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "diff:beside", "", keymap.AgentBeside, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.besideBtn, "diff:beside", u.icons.beside, v.beside != "", 22)
						})
					}),
				)
			})
		})
	}
}

func (v *diffPane) handleScroll(gtx layout.Context) clip.Stack {
	limit := v.maxScroll(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.hscroll, Kinds: pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -v.scrollX, Max: limit - v.scrollX}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			v.scrollX += int(e.Scroll.X)
		}
	}
	v.scrollX = min(max(v.scrollX, 0), limit)
	stack := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &v.hscroll)
	return stack
}

func (v *diffPane) maxScroll(gtx layout.Context) int {
	if v.textW <= 0 || v.wrap {
		return 0
	}
	return max(0, v.maxCols*v.cellW+gtx.Dp(theme.Pad)-v.textW)
}

func (v *diffPane) diffBars(gtx layout.Context, size image.Point) (vt, ht image.Rectangle, vs, ve, hs, he float32) {
	grab := gtx.Dp(12)
	vs, ve = listViewport(v.list.Position, len(v.rows), size.Y)
	if vs > 0 || ve < 1 {
		vt = image.Rect(size.X-grab, 0, size.X, size.Y)
	}
	if limit := v.maxScroll(gtx); limit > 0 && v.textW > 0 {
		total := float32(v.textW + limit)
		ht = image.Rect(gtx.Dp(theme.DiffLineNoWidth+theme.DiffGutterWidth), size.Y-grab, size.X, size.Y)
		hs, he = float32(v.scrollX)/total, float32(v.scrollX+v.textW)/total
	}
	return
}

func (v *diffPane) dragScrollbars(gtx layout.Context, size image.Point) {
	vt, ht, vs, ve, hs, he := v.diffBars(gtx, size)
	if !vt.Empty() {
		if d := scrollbarDelta(gtx, &v.list.Scrollbar, layout.Vertical, vt, vs, ve); d != 0 {
			v.list.List.ScrollBy(d * float32(len(v.rows)))
		}
	}
	if !ht.Empty() {
		limit := v.maxScroll(gtx)
		d := scrollbarDelta(gtx, &v.hbar, layout.Horizontal, ht, hs, he)
		v.scrollX = min(max(v.scrollX+int(d*float32(v.textW+limit)), 0), limit)
	}
}

func (v *diffPane) scrollbars(gtx layout.Context, size image.Point) {
	vt, ht, vs, ve, hs, he := v.diffBars(gtx, size)
	layoutScrollbar(gtx, &v.hbar, layout.Horizontal, ht, hs, he)
	layoutScrollbar(gtx, &v.list.Scrollbar, layout.Vertical, vt, vs, ve)
}

func (v *diffPane) changeMarks(gtx layout.Context, size image.Point) {
	if vt, _, _, _, _, _ := v.diffBars(gtx, size); vt.Empty() || len(v.rows) == 0 {
		return
	}
	kindOf := func(r diffRow) string {
		if r.kind != diffLine {
			return ""
		}
		added := r.right != nil && r.right.Kind == gitdiff.AddedLine || r.line != nil && r.line.Kind == gitdiff.AddedLine
		removed := r.left != nil && r.left.Kind == gitdiff.Removed || r.line != nil && r.line.Kind == gitdiff.Removed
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
	n := len(v.rows)
	for i := 0; i < n; {
		kind := kindOf(v.rows[i])
		j := i + 1
		for j < n && kindOf(v.rows[j]) == kind {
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
			scrollMark(gtx, size, i*size.Y/n, j*size.Y/n, colour, fmt.Sprintf("diff:scroll-mark:%d:%s", i, kind))
		}
		i = j
	}
}

func (v *diffPane) lineMenuItems(u *UI, wt core.Worktree, sel string) []menuItem {
	var items []menuItem
	if ls, ok := v.selectionLines(); ok {
		items = append(items,
			menuItem{id: "diff-copy", label: "Copy", hint: u.hint(keymap.EditCopy), action: func() { v.copySelection(u) }},
			menuItem{id: "diff-comment-selection", label: "Comment on Selection…", action: func() { v.openComposerFor(u, wt, sel, ls) }},
			separator(),
		)
	}
	if i := v.menuRow; i >= 0 && i < len(v.rows) && v.rows[i].kind == diffLine {
		side := v.menuSide
		l, no := v.rows[i].lineOn(side, v.unified)
		if l == nil {
			side = core.SideNew
			if v.menuSide == core.SideNew {
				side = core.SideOld
			}
			l, no = v.rows[i].lineOn(side, v.unified)
		}
		if l != nil {
			s := lineSelection{side: side, from: i, to: i}
			label := fmt.Sprintf("Comment on Line %d…", no)
			if v.selected(i, side) && v.sel.from != v.sel.to {
				s = lineSelection{side: side, from: v.sel.from, to: v.sel.to}
				_, a := v.rows[min(s.from, s.to)].lineOn(side, v.unified)
				_, b := v.rows[max(s.from, s.to)].lineOn(side, v.unified)
				label = fmt.Sprintf("Comment on Lines %d–%d…", a, b)
			}
			text := l.Text
			items = append(items,
				menuItem{id: "diff-comment", label: label, hint: u.hint(keymap.CommentOnLines), action: func() { v.openComposerFor(u, wt, sel, s) }},
				menuItem{id: "diff-copy-line", label: "Copy Line", action: func() { u.pendingCopy = text }},
				separator(),
			)
		}
	}
	items = append(items, v.revertMenuItems(u, wt, sel)...)
	if n := u.state.BatchCount(wt.ID); n > 0 {
		items = append(items,
			menuItem{id: "diff-send-batch", label: "Send Batch to Agent… (" + plural(n, "comment", "comments") + ")", hint: u.hint(keymap.SendBatch), action: func() {
				u.openBatchSheet(wt, u.targetFor(wt, sel))
			}},
			separator(),
		)
	}
	items = append(items,
		menuItem{id: "diff-zoom-in", label: "Zoom In", hint: u.hint(keymap.DiffZoomIn), action: func() { u.zoomDiff(+1) }},
		menuItem{id: "diff-zoom-out", label: "Zoom Out", hint: u.hint(keymap.DiffZoomOut), action: func() { u.zoomDiff(-1) }},
		menuItem{id: "diff-zoom-reset", label: "Reset Font Size", hint: u.hint(keymap.DiffZoomReset), disabled: u.state.Settings.DiffFontSize == 0, action: func() { u.zoomDiff(0) }},
		separator(),
		menuItem{id: "diff-soft-wrap", label: "Soft-Wrap Lines", hint: u.hint(keymap.DiffSoftWrap), ticked: v.wrap, action: func() { u.toggleDiffWrap() }},
		separator(),
		menuItem{id: "diff-open-in-editor", label: "Jump to Source", action: func() {
			line := 0
			if i := v.menuRow; i >= 0 && i < len(v.rows) && v.rows[i].kind == diffLine {
				if l, no := v.rows[i].lineOn(core.SideNew, v.unified); l != nil {
					line = no
				}
			}
			u.openSource(wt.ID, sel, line, 0)
		}},
		menuItem{id: "diff-open-system-editor", label: "Open in System Editor", action: func() {
			u.sink.Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, sel)})
		}},
		menuItem{id: "diff-mark-reviewed", label: "Mark Reviewed", hint: u.hint(keymap.MarkReviewed), action: func() { u.toggleReviewed(v, wt) }},
	)
	items = append(items, menuItem{id: "diff-annotate", label: "Annotate with Git Blame", ticked: v.blame.on,
		disabled: !v.canBlame(u, wt, sel), action: func() { v.blame.on = !v.blame.on }})
	switch {
	case v.pr == 0 && !v.branch:
		items = append(items, separator(), u.moveFilesItem("diff-move-to-worktree", wt, []string{sel}), u.moveIntoFilesItem("diff-move-into-worktree", wt, []string{sel}), menuItem{id: "diff-delete-file", label: u.deleteLabel("Delete File"), danger: true, action: func() {
			u.deleteCommitFiles(wt, []gitdiff.File{{Path: sel}})
		}})
	case v.src.ship == nil && u.prs.branchFilesDeletable():
		items = append(items, separator(), menuItem{id: "diff-delete-file", label: u.deleteLabel("Delete File"), danger: true, action: func() {
			u.deleteTreeFiles(wt, []prFileRow{{path: sel}})
		}})
	}
	return items
}

func (u *UI) reviewedBox(gtx layout.Context, c *widget.Clickable, id string, mark core.MarkState, staleLabel string) layout.Dimensions {
	return u.reviewedBoxHint(gtx, c, id, mark, staleLabel, u.hint(keymap.MarkReviewed))
}

func (u *UI) reviewedBoxHint(gtx layout.Context, c *widget.Clickable, id string, mark core.MarkState, staleLabel, hint string) layout.Dimensions {
	ic, colour, label := u.icons.unchecked, theme.TextDim, "Reviewed"
	switch mark {
	case core.Reviewed:
		ic, colour = u.icons.checked, theme.StatusColor(core.Done)
	case core.Stale:
		colour, label = theme.StatusColor(core.Working), staleLabel
	}
	return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if c.Hovered() {
					fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(theme.Radius))
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, ic, 16, colour)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if hint == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)
						}),
					)
				})
			},
		)
	}))
}

func (v *diffPane) viewKey(wt core.ID, sel string) string {
	return fmt.Sprintf("%s\x00%d\x00%v\x00%s\x00%v\x00%s", wt, v.pr, v.branch, sel, v.unified, v.scope.Range())
}

func (v *diffPane) buildKey(wt core.ID, sel string, d gitdiff.FileDiff) string {
	return fmt.Sprintf("%s\x00%s\x00%d\x00%t\x00%d\x00%s\x00%d", v.viewKey(wt, sel), hunkKey(d), v.revealGen, v.textOK, len(v.text), v.freshKey(), v.places.islandGen)
}

func (v *diffPane) highlightFor(sel string) {
	if v.tokensPath == sel {
		return
	}
	v.tokensPath = sel
	v.tokens = map[string][]chroma.Token{}
	v.lines.forget()
	v.lexer = highlight.Lexer(sel)
	v.markdown, v.isMD = highlight.ForPath(sel).(highlight.Markdown)
	v.mdSpans = nil
}

func (v *diffPane) build(wt core.ID, sel string, d gitdiff.FileDiff) {
	view := v.viewKey(wt, sel)
	key := v.buildKey(wt, sel, d)
	if key == v.key {
		return
	}
	sameView := strings.HasPrefix(v.key, view+"\x00")
	sameFile := strings.HasPrefix(v.key, fmt.Sprintf("%s\x00%d\x00%v\x00%s\x00", wt, v.pr, v.branch, sel))
	if !sameFile {
		v.reveal = nil
	}
	lead := v.lead
	v.lead = lineAnchor{}
	if switched := !sameView && sameFile && v.builtUnified != v.unified && v.builtScope == v.scope.Range(); switched {
		lead = v.leadLine(v.builtUnified)
	} else if !sameView {
		lead = lineAnchor{}
	}
	if !sameView {
		v.live.reset()
	}
	v.key, v.diff, v.wt, v.path = key, d, wt, sel
	v.builtUnified, v.builtScope = v.unified, v.scope.Range()
	v.rows = v.rows[:0]
	v.hover, v.sel, v.menuRow = -1, lineSelection{}, -1
	if !sameView || !v.edit.rowsOK {
		v.scrollX = 0
	}
	v.maxCols = 0
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			v.maxCols = max(v.maxCols, cells(l.Text))
		}
	}
	for len(v.hunkTicks) < len(d.Hunks) {
		v.hunkTicks = append(v.hunkTicks, widget.Clickable{})
	}
	v.words = lineWords(d)
	for i := range d.Hunks {
		h := &d.Hunks[i]
		v.rows = append(v.rows, v.gapRows(d, i)...)
		if v.folded(i) {
			v.rows = append(v.rows, diffRow{kind: diffFold, header: h.Header, hunk: i, gap: i, hidden: len(h.Lines), reviewedHunk: true})
			continue
		}
		if v.unified {
			first := true
			for j := range h.Lines {
				r := diffRow{kind: diffLine, line: &h.Lines[j], hunk: i}
				if first && h.Lines[j].Kind != gitdiff.Context {
					r.first, first = true, false
				}
				v.rows = append(v.rows, r)
			}
			continue
		}
		v.rows = append(v.rows, pairLines(h, i)...)
	}
	v.rows = append(v.rows, v.gapRows(d, len(d.Hunks))...)
	v.indexBlocks(d)
	for len(v.rowTags) < len(v.rows) {
		v.rowTags = append(v.rowTags, 0)
	}
	switch {
	case lead.ok:
		v.list.List.Position = layout.Position{First: v.rowOfLead(lead), Offset: lead.offset}
	case !sameView:
		v.list.List.Position = layout.Position{}
	case v.list.List.Position.First >= len(v.rows):
		v.list.List.Position = layout.Position{First: max(len(v.rows)-1, 0)}
	}
}

type lineAnchor struct {
	ok     bool
	side   core.ThreadSide
	no     int
	skip   int
	offset int
}

func (v *diffPane) leadLine(unified bool) lineAnchor {
	pos := v.list.List.Position
	for i := pos.First; i >= 0 && i < len(v.rows); i++ {
		r := v.rows[i]
		if r.kind != diffLine {
			continue
		}
		for _, side := range []core.ThreadSide{core.SideNew, core.SideOld} {
			if _, no := r.lineOn(side, unified); no > 0 {
				return lineAnchor{ok: true, side: side, no: no, skip: i - pos.First, offset: pos.Offset}
			}
		}
	}
	return lineAnchor{}
}

func (v *diffPane) rowOfLead(a lineAnchor) int {
	if i := v.rowOfLine(a.side, a.no); i >= 0 {
		return max(i-a.skip, 0)
	}
	for i, r := range v.rows {
		if r.kind != diffLine {
			continue
		}
		if _, no := r.lineOn(a.side, v.unified); no > a.no {
			return max(i-1, 0)
		}
	}
	return max(len(v.rows)-1, 0)
}

func hunkKey(d gitdiff.FileDiff) string {
	var b strings.Builder
	for _, h := range d.Hunks {
		b.WriteString(h.ID)
		b.WriteByte(',')
	}
	return b.String()
}

func pairLines(h *gitdiff.Hunk, hunk int) []diffRow {
	var rows []diffRow
	first := true
	add := func(r diffRow) {
		r.hunk = hunk
		changed := (r.left != nil && r.left.Kind != gitdiff.Context) || (r.right != nil && r.right.Kind != gitdiff.Context)
		if first && changed {
			r.first, first = true, false
		}
		rows = append(rows, r)
	}
	lines := h.Lines
	for i := 0; i < len(lines); {
		l := &lines[i]
		if l.Kind == gitdiff.Context {
			add(diffRow{kind: diffLine, left: l, right: l})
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
			var r diffRow
			r.kind = diffLine
			if j < len(removed) {
				r.left = removed[j]
			}
			if j < len(added) {
				r.right = added[j]
			}
			add(r)
		}
	}
	return rows
}

func (v *diffPane) fileHash(u *UI, wt core.Worktree, sel string) string {
	if s := v.src.ship; s != nil {
		return s.f.content
	}
	if src, _, ok := u.treeSourceFor(wt); ok && (v.pr > 0 || v.branch) {
		return u.treeHashes(wt, src)[sel]
	}
	return u.commit.insights.Hashes[sel]
}

func (v *diffPane) fileMark(u *UI, wt core.Worktree, sel string) core.MarkState {
	if s := v.src.ship; s != nil {
		return s.file.mark
	}
	if src, _, ok := u.treeSourceFor(wt); ok && (v.pr > 0 || v.branch) {
		return u.treeMark(wt, src, sel, u.treeHashes(wt, src)[sel], u.diffContent(wt, v, sel))
	}
	return wt.Review.Mark(sel, u.commit.insights.Hashes[sel])
}

func (v *diffPane) hunkStart(i int) bool {
	r := v.rows[i]
	if v.freshCount > 0 {
		if fresh, _ := v.hunkFresh(r.hunk); !fresh || r.reviewedHunk {
			return false
		}
	}
	if r.kind == diffFold {
		return true
	}
	if r.kind != diffLine || r.expanded || (i > 0 && v.rows[i-1].kind == diffFold) {
		return false
	}
	return i == 0 || v.rows[i-1].expanded || v.rows[i-1].hunk != r.hunk
}

func (v *diffPane) stepHunk(step int) {
	if v.md.shown {
		v.mdStep(step)
		return
	}
	if len(v.rows) == 0 {
		return
	}
	pos := v.list.List.Position
	cur := pos.First
	target := -1
	if step > 0 {
		for i := cur + 1; i < len(v.rows); i++ {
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
	v.list.List.ScrollTo(target)
}

const edgeHintFor = 2500 * time.Millisecond

func (v *diffPane) edgeHint(u *UI, gtx layout.Context) string {
	if v.edge != 0 {
		v.edgeDir, v.edgeUntil, v.edge = v.edge, gtx.Now.Add(edgeHintFor), 0
	}
	if !gtx.Now.Before(v.edgeUntil) {
		return ""
	}
	u.wakeAt(v.edgeUntil)
	what, where, act := "last change", "next file", keymap.NextFile
	if v.edgeDir < 0 {
		what, where, act = "first change", "previous file", keymap.PreviousFile
	}
	if hint := u.hint(act); hint != "" {
		return what + " · " + hint + " " + where
	}
	return what
}

func (v *diffPane) expanded() bool {
	if len(v.diff.Hunks) == 0 {
		return false
	}
	for i := 0; i <= len(v.diff.Hunks); i++ {
		if !v.reveal[i].all {
			return false
		}
	}
	return true
}

func (v *diffPane) toggleExpandAll(u *UI) {
	if v.md.on && v.canRender(u, v.path) {
		v.md.whole = !v.md.whole
		return
	}
	v.lead = v.leadLine(v.unified)
	if v.expanded() {
		v.reveal = nil
		v.revealGen++
		return
	}
	v.expandAll()
}

func (v *diffPane) githubThreadsUnder(u *UI, wt core.Worktree, sel string, r diffRow) ([]github.Thread, github.Detail) {
	if v.pr == 0 || r.kind != diffLine {
		return nil, github.Detail{}
	}
	d, ok := u.pulls.PRDetail(wt.ID, v.pr)
	if !ok {
		return nil, d
	}
	var out []github.Thread
	for _, t := range d.Threads {
		if t.Path != sel || t.Line == 0 {
			continue
		}
		side := core.SideNew
		if t.Side == "LEFT" {
			side = core.SideOld
		}
		if _, no := r.lineOn(side, v.unified); no == t.Line {
			out = append(out, t)
		}
	}
	return out, d
}

func (v *diffPane) layoutRow(u *UI, gtx layout.Context, wt core.Worktree, sel string, i int) layout.Dimensions {
	r := v.rows[i]
	width := gtx.Constraints.Max.X
	row := func(gtx layout.Context) layout.Dimensions {
		if r.kind == diffFold {
			dims := v.layoutFold(u, gtx, r, width)
			v.decorateLive(u, gtx, i, width, dims.Size.Y)
			return dims
		}
		h := v.rowHeight(gtx, r, width)
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		if !v.quiet {
			v.handlePointer(u, gtx, wt, sel, i, width, h)
		}
		if v.unified {
			side := core.SideNew
			if r.line != nil && r.line.Kind == gitdiff.Removed {
				side = core.SideOld
			}
			v.drawSide(u, gtx, wt, sel, i, r, r.line, image.Rect(0, 0, width, h), true, side)
			v.decorateUnread(gtx, r, h)
			v.decorateFresh(gtx, r, width, h)
			v.decorateLive(u, gtx, i, width, h)
			return layout.Dimensions{Size: image.Pt(width, h)}
		}
		half := width / 2
		v.drawSide(u, gtx, wt, sel, i, r, r.left, image.Rect(0, 0, half, h), false, core.SideOld)
		fillRectAt(gtx, image.Rect(half, 0, half+1, h), theme.Border)
		v.drawSide(u, gtx, wt, sel, i, r, r.right, image.Rect(half+1, 0, width, h), true, core.SideNew)
		v.decorateUnread(gtx, r, h)
		v.decorateFresh(gtx, r, width, h)
		v.decorateLive(u, gtx, i, width, h)
		return layout.Dimensions{Size: image.Pt(width, h)}
	}
	if v.quiet {
		return row(gtx)
	}
	threads := v.threadsUnder(i)
	ghThreads, detail := v.githubThreadsUnder(u, wt, sel, r)
	c := &u.review.composer
	composerHere := c.open && c.pane == "" && c.path == sel && c.anchor == i && c.ctx.Same(v.contextKey()) && c.seg == v.seg
	if len(threads) == 0 && len(ghThreads) == 0 && !composerHere {
		return row(gtx)
	}
	children := []layout.FlexChild{layout.Rigid(row)}
	for _, t := range ghThreads {
		t := t
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutGitHubThread(gtx, wt, detail, t, true)
		}))
	}
	for _, t := range threads {
		t := t
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutThread(gtx, wt, t, v.frame)
		}))
	}
	if composerHere {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutComposer(gtx, wt)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *diffPane) handlePointer(u *UI, gtx layout.Context, wt core.Worktree, sel string, i, width, h int) {
	if i >= len(v.rowTags) {
		return
	}
	v.readRowPointer(u, gtx, wt, sel, i, width, h)
	defer clip.Rect{Max: image.Pt(width, h)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.rowTags[i])
}

func (v *diffPane) readDragRow(u *UI, gtx layout.Context, wt core.Worktree, sel string, width int) {
	i := -1
	switch {
	case v.edit.dragging:
		i = v.edit.pressRow
	case v.textSel.dragging:
		i = v.textSel.lastRow
	case v.sel.active:
		i = v.sel.from
	}
	if i < 0 || i >= len(v.rows) || i >= len(v.rowTags) || v.rows[i].kind == diffFold {
		return
	}
	v.readRowPointer(u, gtx, wt, sel, i, width, v.rowHeight(gtx, v.rows[i], width))
}

func (v *diffPane) readRowPointer(u *UI, gtx layout.Context, wt core.Worktree, sel string, i, width, h int) {
	tag := &v.rowTags[i]
	lineNoW := gtx.Dp(theme.DiffLineNoWidth)
	half := width / 2
	sideAt := func(x float32) (core.ThreadSide, bool) {
		if v.unified {
			return core.SideNew, x < float32(lineNoW)
		}
		if x < float32(half) {
			return core.SideOld, x < float32(lineNoW)
		}
		return core.SideNew, x-float32(half+1) < float32(lineNoW)
	}
	textX := func(x float32, side core.ThreadSide) float32 {
		origin := v.textInset(gtx)
		if !v.unified && side == core.SideNew {
			origin += half + 1
		}
		return x - float32(origin) + float32(v.scrollX)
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
			v.hover = i
			v.hoverSide, _ = sideAt(e.Position.X)
		case pointer.Leave:
			if v.hover == i && !v.sel.active {
				v.hover = -1
			}
		case pointer.Press:
			side, inNumbers := sideAt(e.Position.X)
			if e.Buttons == pointer.ButtonSecondary {
				v.menuRow, v.menuSide = i, side
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			l, _ := v.rows[i].lineOn(side, v.unified)
			if !inNumbers {
				if l != nil && e.Modifiers.Contain(key.ModCommand) {
					col := v.colAt(l.Text, v.wrappedX(l, textX(e.Position.X, side), e.Position.Y))
					if v.edit.takes(side, l) {
						v.editPress(u, gtx, i, l, col, 0)
					}
					v.navPress(u, gtx, wt.ID, sel, l, col)
				} else if v.edit.takes(side, l) {
					v.editPress(u, gtx, i, l, v.colAt(l.Text, v.wrappedX(l, textX(e.Position.X, side), e.Position.Y)), e.Modifiers)
				} else if l != nil {
					v.pressText(i, side, l, v.wrappedX(l, textX(e.Position.X, side), e.Position.Y), gtx.Now)
				} else {
					v.textSel = textSelection{}
				}
				continue
			}
			v.textSel = textSelection{}
			if l == nil {
				continue
			}
			v.sel = lineSelection{active: true, side: side, from: i, to: i}
		case pointer.Drag:
			if v.edit.dragging && v.edit.pressRow == i {
				x := textX(e.Position.X, core.SideNew)
				if to := rowAt(e.Position.Y); to == i {
					l, _ := v.rows[i].lineOn(core.SideNew, v.unified)
					x = v.wrappedX(l, x, e.Position.Y)
				}
				v.editDrag(rowAt(e.Position.Y), x)
				continue
			}
			if v.textSel.dragging && v.textSel.lastRow == i {
				x := textX(e.Position.X, v.textSel.side)
				if to := rowAt(e.Position.Y); to == i {
					l, _ := v.rows[i].lineOn(v.textSel.side, v.unified)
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
			to := min(max(i+delta, 0), len(v.rows)-1)
			if l, _ := v.rows[to].lineOn(v.sel.side, v.unified); l != nil {
				v.sel.to = to
			}
		case pointer.Release:
			if v.edit.dragging && v.edit.pressRow == i {
				v.edit.dragging = false
				continue
			}
			if v.textSel.dragging && v.textSel.lastRow == i {
				v.textSel.dragging = false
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

func (v *diffPane) openComposerFor(u *UI, wt core.Worktree, sel string, s lineSelection) {
	from, to := min(s.from, s.to), max(s.from, s.to)
	start, end := 0, 0
	var hunk string
	for i := from; i <= to; i++ {
		l, no := v.rows[i].lineOn(s.side, v.unified)
		if l == nil || no == 0 {
			continue
		}
		if start == 0 || no < start {
			start = no
		}
		if no > end {
			end = no
		}
		if v.rows[i].hunk < len(v.diff.Hunks) {
			hunk = v.diff.Hunks[v.rows[i].hunk].ID
		}
	}
	if start == 0 {
		return
	}
	v.openComposer(u, wt, sel, hunk, start, end, s.side, quoteLines(v.diff, s.side, start, end), to)
	if !u.overviewOpen() {
		u.focusArea = areaPane
	}
}

func (v *diffPane) commentOnHover(u *UI, wt core.Worktree) {
	if v.path == "" || len(v.rows) == 0 {
		return
	}
	if v.md.on && v.canRender(u, v.path) && len(v.md.pairs) > 0 {
		v.commentOnMDHover(u, wt)
		return
	}
	if v.sel.from != 0 || v.sel.to != 0 {
		v.openComposerFor(u, wt, v.path, lineSelection{side: v.sel.side, from: v.sel.from, to: v.sel.to})
		return
	}
	if s, ok := v.selectionLines(); ok {
		v.openComposerFor(u, wt, v.path, s)
		if c := &u.review.composer; c.open && c.path == v.path && c.seg == v.seg && len(c.quote) > 0 {
			c.suggesting = true
			setEditorText(&c.suggestion, suggestionFrom(c.quote))
		}
		return
	}
	i := v.hover
	if i < 0 {
		for j, r := range v.rows {
			if r.kind == diffLine && r.first {
				i = j
				break
			}
		}
	}
	if i < 0 {
		return
	}
	side := core.SideNew
	if l, _ := v.rows[i].lineOn(side, v.unified); l == nil {
		side = core.SideOld
	}
	v.openComposerFor(u, wt, v.path, lineSelection{side: side, from: i, to: i})
}

func (v *diffPane) selected(i int, side core.ThreadSide) bool {
	if v.sel.from == 0 && v.sel.to == 0 && !v.sel.active {
		return false
	}
	if v.sel.side != side {
		return false
	}
	from, to := min(v.sel.from, v.sel.to), max(v.sel.from, v.sel.to)
	return i >= from && i <= to
}

func (v *diffPane) drawSide(u *UI, gtx layout.Context, wt core.Worktree, sel string, i int, r diffRow, l *gitdiff.Line, rect image.Rectangle, right bool, side core.ThreadSide) {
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
		fillRectAt(gtx, rect, bg)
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
		if v.unified {
			no = l.NewNo
			if l.Kind == gitdiff.Removed {
				no = l.OldNo
			}
		}
		hovered := v.hover == i && v.hoverSide == side && no > 0 && u.modal() == ""
		if hovered {
			px := gtx.Dp(20)
			py := v.cellH - gtx.Dp(2)
			st := op.Offset(image.Pt(gtx.Dp(2), gtx.Dp(1))).Push(gtx.Ops)
			fillRoundRectAt(gtx, image.Rect(0, 0, px, py), theme.Accent, gtx.Dp(theme.Radius))
			pgtx := gtx
			pgtx.Constraints = layout.Exact(image.Pt(px, py))
			layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.add, 14, theme.TextOnAccent)
			})
			st.Pop()
			semanticArea(gtx, fmt.Sprintf("diff-plus:%d:%s", no, side))
		}
		if no > 0 {
			colour := theme.TextFaint
			if bg != (color.NRGBA{}) {
				colour = theme.TextDim
			}
			lgtx := gtx
			lgtx.Constraints = layout.Exact(image.Pt(lineNoW-gtx.Dp(6), v.cellH))
			layout.E.Layout(lgtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, u.label(u.diffFont(gtx, false), theme.TextSizeSmall, colour, fmt.Sprint(no)).Layout)
			})
		}
	}
	if right && r.first && v.pr == 0 && !v.branch && !v.noTicks && !u.state.Settings.ChangesStaged && r.hunk < len(v.hunkTicks) && r.hunk < len(v.diff.Hunks) {
		hk := v.diff.Hunks[r.hunk]
		c := &v.hunkTicks[r.hunk]
		on := wt.Changes.HunkTicked(sel, hk.ID)
		if c.Clicked(gtx) {
			u.sink.Push(core.TickHunk{WorktreeID: wt.ID, Path: sel, HunkID: hk.ID, On: !on})
		}
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(gutterW, v.cellH))
		st := op.Offset(image.Pt(lineNoW, 0)).Push(gtx.Ops)
		c.Layout(cgtx, labelled("hunk-tick:"+fmt.Sprint(r.hunk), func(gtx layout.Context) layout.Dimensions {
			ic, colour := u.icons.unchecked, theme.TextFaint
			if on {
				ic, colour = u.icons.checked, theme.Accent
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, ic, theme.HunkCheckbox+2, colour)
			})
		}))
		st.Pop()
	}
	if v.on && r.blockFirst {
		switch {
		case v.unified:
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
	if v.edit.takes(side, l) {
		textCursor(gtx, image.Rectangle{Min: image.Pt(x, 0), Max: rect.Size()})
	}
	if v.wrap {
		v.drawWrapped(u, gtx, i, side, l, x)
		return
	}
	defer clip.Rect{Min: image.Pt(x, 0), Max: rect.Size()}.Push(gtx.Ops).Pop()
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(v.textW+v.scrollX, rect.Dy())}
	st := op.Offset(image.Pt(x-v.scrollX, 0)).Push(gtx.Ops)
	v.drawTextSelection(gtx, i, side, l, rect.Dy())
	v.drawEdit(gtx, side, l, rect.Dy())
	if !v.selected(i, side) {
		v.drawWords(gtx, l, rect.Dy())
	}
	v.drawHits(u, gtx, i, side, l, rect.Dy())
	v.drawText(u, tgtx, l.Text, v.scrollX)
	v.drawCurrentHit(u, gtx, i, side, l, rect.Dy())
	v.drawCarets(gtx, side, l, rect.Dy(), 0)
	st.Pop()
}

func (v *diffPane) wrapCols(textW int) int {
	return max(textW/max(v.cellW, 1), 1)
}

func (v *diffPane) lineRows(l *gitdiff.Line, textW int) int {
	if l == nil {
		return 1
	}
	return len(wrapStarts(l.Text, v.wrapCols(textW)))
}

func (v *diffPane) rowHeight(gtx layout.Context, r diffRow, width int) int {
	if !v.wrap {
		return v.cellH
	}
	x := v.textInset(gtx)
	if v.unified {
		return v.cellH * v.lineRows(r.line, width-x)
	}
	half := width / 2
	return v.cellH * max(v.lineRows(r.left, half-x), v.lineRows(r.right, width-half-1-x))
}

func (v *diffPane) drawWrapped(u *UI, gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, x int) {
	starts := wrapStarts(l.Text, v.wrapCols(v.textW))
	h := v.cellH
	for k, start := range starts {
		x0 := v.colX(start)
		w := v.textW
		if k+1 < len(starts) {
			w = min(v.colX(starts[k+1])-x0, w)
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
		st.Pop()
		clipSt.Pop()
	}
}

func (v *diffPane) wrappedX(l *gitdiff.Line, x, y float32) float32 {
	if !v.wrap || l == nil {
		return x
	}
	starts := wrapStarts(l.Text, v.wrapCols(v.textW))
	k := min(max(int(y)/max(v.cellH, 1), 0), len(starts)-1)
	x0 := float32(v.colX(starts[k]))
	if k+1 < len(starts) {
		x = min(x, float32(v.colX(starts[k+1]))-x0)
	}
	return x0 + max(x, 0)
}

func (v *diffPane) drawWords(gtx layout.Context, l *gitdiff.Line, height int) {
	spans := v.words[l]
	if len(spans) == 0 {
		return
	}
	fill := theme.DiffAddWord
	if l.Kind == gitdiff.Removed {
		fill = theme.DiffDelWord
	}
	for _, sp := range spans {
		x0 := v.colX(cells(l.Text[:sp.Start]))
		x1 := v.colX(cells(l.Text[:sp.End]))
		fillRectAt(gtx, image.Rect(x0, 1, x1, height-1), fill)
	}
}

func lineWords(d gitdiff.FileDiff) map[*gitdiff.Line][]gitdiff.Span {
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
				if old, neu, ok := gitdiff.WordDiff(a.Text, b.Text); ok {
					out[a], out[b] = old, neu
				}
			}
		}
	}
	return out
}

func (v *diffPane) drawText(u *UI, gtx layout.Context, text string, skip int) {
	if len(text) > diffLineMaxBytes {
		v.layoutText(u, gtx, text, skip)
		return
	}
	v.lines.draw(gtx, text, func(gtx layout.Context) {
		v.layoutText(u, gtx, text, 0)
	})
}

func (v *diffPane) layoutText(u *UI, gtx layout.Context, text string, skip int) {
	regular := u.diffFont(gtx, false)
	col := 0
	maxX := gtx.Constraints.Max.X
	for p := range v.pieces(text) {
		f := regular
		if p.style != 0 {
			f = styledFont(regular, u.diffFont(gtx, true), p.style)
		}
		colour := p.colour
		v.segs = appendSegments(v.segs[:0], p.text)
		for _, seg := range v.segs {
			x := v.colX(col)
			col += cells(seg)
			if x >= maxX {
				return
			}
			if v.colX(col) < skip {
				continue
			}
			value := strings.ReplaceAll(seg, "\t", "    ")
			v.drawCells(u, gtx, f, colour, value, x, maxX-x, gtx.Constraints.Max.Y)
			if p.style&highlight.Strike != 0 {
				sy := strikeY(gtx.Constraints.Max.Y, v.textH, v.ascent)
				fillRectAt(gtx, image.Rect(x, sy, v.colX(col), sy+max(gtx.Dp(1), 1)), colour)
			}
		}
	}
}

func (v *diffPane) drawCells(u *UI, gtx layout.Context, f fontFont, colour color.NRGBA, value string, x, maxW, height int) {
	v.cols = appendRuneCols(v.cols[:0], value)
	labelRun(gtx, image.Pt(x, 0), v.cols, v.cellW, height, value)
	baseline := (height-v.textH)/2 + v.ascent
	v.glyphRun.draw(gtx, u.th.Shaper, f, v.fontSize, colour, value, v.cols, v.cellW, maxW, u.stemTable(gtx, f, v.fontSize), image.Pt(x, baseline))
}

type diffPiece struct {
	text   string
	colour color.NRGBA
	style  highlight.Style
}

func (v *diffPane) pieces(text string) iter.Seq[diffPiece] {
	return func(yield func(diffPiece) bool) {
		if !v.styled {
			for _, t := range v.tokenise(text) {
				if t.Value != "" && !yield(diffPiece{text: t.Value, colour: syntaxColour(t.Type)}) {
					return
				}
			}
			return
		}
		runes := []rune(text)
		pos := 0
		for _, sp := range v.markdownSpans(text) {
			if sp.Start > pos && !yield(diffPiece{text: string(runes[pos:sp.Start]), colour: theme.SyntaxText}) {
				return
			}
			if !yield(diffPiece{text: string(runes[sp.Start:sp.End]), colour: spanColour(sp.Kind, sp.Style), style: sp.Style}) {
				return
			}
			pos = sp.End
		}
		if pos < len(runes) {
			yield(diffPiece{text: string(runes[pos:]), colour: theme.SyntaxText})
		}
	}
}

func (v *diffPane) markdownSpans(text string) []highlight.Span {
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

func (v *diffPane) colX(col int) int { return col * v.cellW }

func (v *diffPane) tokenise(text string) []chroma.Token {
	if toks, ok := v.tokens[text]; ok {
		return toks
	}
	var toks []chroma.Token
	if v.lexer != nil {
		if it, err := v.lexer.Tokenise(nil, text); err == nil {
			for t := it(); t != chroma.EOF; t = it() {
				toks = append(toks, t)
			}
		}
	}
	if len(toks) == 0 {
		toks = []chroma.Token{{Type: chroma.Text, Value: text}}
	}
	if v.tokens == nil {
		v.tokens = map[string][]chroma.Token{}
	}
	v.tokens[text] = toks
	return toks
}

func syntaxColour(t chroma.TokenType) color.NRGBA {
	switch {
	case t.InCategory(chroma.Comment):
		return theme.SyntaxComment
	case t.InCategory(chroma.Keyword):
		return theme.SyntaxKeyword
	case t.InCategory(chroma.LiteralString):
		return theme.SyntaxString
	case t.InCategory(chroma.LiteralNumber):
		return theme.SyntaxNumber
	case t == chroma.NameFunction:
		return theme.SyntaxFunction
	case t == chroma.NameClass || t == chroma.NameBuiltin || t == chroma.KeywordType:
		return theme.SyntaxType
	}
	return theme.SyntaxText
}

func (u *UI) strokeRoundRect(gtx layout.Context, size image.Point, c color.NRGBA, radius int) {
	u.strokes.rrect(gtx, image.Rectangle{Max: size}, radius, 1, c)
}

func (v *diffPane) sourcePlace() (line, col int) {
	if e := &v.edit; e.ready() && e.st.focused {
		c := e.st.caret()
		return c.Line + 1, c.Col
	}
	return v.selectedLineNo(), 0
}

func (u *UI) openSource(wt core.ID, path string, line, col int) {
	u.saveDiffEdit()
	u.sink.Push(core.OpenFile{WorktreeID: wt, Path: path, Line: line, Col: col, Pin: true, Source: true})
}

func (v *diffPane) selectedLineNo() int {
	if !v.sel.active {
		return 0
	}
	from := min(v.sel.from, v.sel.to)
	if from < 0 || from >= len(v.rows) || v.rows[from].kind != diffLine {
		return 0
	}
	if l, no := v.rows[from].lineOn(core.SideNew, v.unified); l != nil {
		return no
	}
	return 0
}

type diffKindMemo struct {
	at         *gitdiff.Hunk
	n          int
	why, words string
}

func (v *diffPane) kindOf(d gitdiff.FileDiff) string {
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
