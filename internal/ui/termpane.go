package ui

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Terminal interface {
	Snapshot() term.Snapshot
	SendKey(ev key.Event, text string) (bool, error)
	Write(p []byte) error
	Resize(cols, rows int) error
	SetMetrics(cellW, cellH, padLeft int)
	Scroll(delta int)
	ScrollToBottom()
	Exited() (bool, error)
	ExitCode() (code int, ok bool)
	Wheel(col, row, lines int)
	Text(vt bool) string
	ScrollToRow(row int)
	SelectRange(startRow, startCol, endRow, endCol int)
	Mouse(ev term.MouseEvent)
	MouseReport(ev term.MouseReport)
	Modes() term.Modes
	TakeCopied() (string, bool)
	ClearScreen() bool
	Reset()
	LinkAt(col, row int) string
	SelectAll()
	ClearSelection()
	SelectionText() (string, bool)
	Paste(text string) error
}

type ShellLookup func(paneID core.ID) Terminal

type termPane struct {
	sc        theme.TerminalScheme
	run       strings.Builder
	runCols   []int
	glyphRun  cellRun
	blocks    []blockCell
	boxes     []boxCell
	braille   []brailleCell
	u         *UI
	tags      map[core.ID]*termTag
	refocus   core.ID
	windowOut bool
	size      unit.Sp
	family    string
	weight    string
	cellW     int
	metric    unit.Metric
	cellH     int
	ascent    int
}

type termTag struct {
	tag                  int
	slot                 paneSlot
	drawn                termRows
	found                termMarks
	findLines            int
	held                 string
	heldAt               time.Time
	lineTyped            bool
	cols, rows           int
	scrollAcc            float32
	sub                  float32
	scroll               termScroll
	onBar                bool
	metricsSet           bool
	pressed              bool
	reporting            bool
	link                 string
	linkKind             core.LinkKind
	linkCells            term.Link
	linkCell             image.Point
	menuLink             string
	menuKind             core.LinkKind
	menuCells            term.Link
	menuFound            core.LinkTargets
	linkAlt              bool
	hover                term.Link
	hoverOn              bool
	hoverTarget          string
	hoverCell            image.Point
	hoverCmd             bool
	hoverLooked          bool
	hoverText            string
	hoverMiss            string
	lastPos              f32.Point
	lastPosOK            bool
	shiftHeld            bool
	pasteWait            bool
	touched              time.Time
	restart              widget.Clickable
	closeTab             widget.Clickable
	fix                  widget.Clickable
	heldBar              heldState
	rerun                rerunState
	find                 findBar
	menu                 menu
	resizedAt            time.Time
	last                 Terminal
	dragEv               pointer.Event
	auto                 int
	autoLast             time.Time
	cursorCol, cursorRow int
	blinkFrom            time.Time
}

func (v *termPane) paneOf(st *termTag) core.ID {
	for id, t := range v.tags {
		if t == st {
			return id
		}
	}
	return ""
}

func (v *termPane) state(id core.ID) *termTag {
	t, ok := v.tags[id]
	if !ok {
		t = &termTag{}
		v.tags[id] = t
	}
	return t
}

func (u *UI) terminalFontSize() unit.Sp {
	if s := u.state.Settings.TerminalFontSize; s > 0 {
		return unit.Sp(s)
	}
	return theme.TextSizeMono
}

func (u *UI) diffFontSize() unit.Sp {
	if s := u.state.Settings.DiffFontSize; s > 0 {
		return unit.Sp(s)
	}
	return u.terminalFontSize()
}

func (u *UI) terminalFont(gtx layout.Context, bold bool) font.Font {
	st := u.state.Settings
	return blended(gtx, theme.MonoFont(st.TerminalFont, st.TerminalWeight, bold), u.terminalFontSize(), u.terminalMode() == theme.Dark, st.TerminalThickness)
}

func (v *termPane) measure(u *UI, gtx layout.Context) {
	size, family, weight := u.terminalFontSize(), u.state.Settings.TerminalFont, u.state.Settings.TerminalWeight
	if v.cellW != 0 && v.size == size && v.family == family && v.weight == weight && v.metric == gtx.Metric {
		return
	}
	v.size, v.family, v.weight, v.metric = size, family, weight, gtx.Metric
	f := u.terminalFont(gtx, false)
	v.cellW = u.cellWidth(gtx, f, size)
	v.cellH, v.ascent = u.cellHeight(gtx, f, size)
	for _, st := range v.tags {
		st.metricsSet = false
	}
}

func (v *termPane) layout(u *UI, gtx layout.Context, pane core.Pane, t Terminal) layout.Dimensions {
	v.sc = theme.TerminalOf(u.terminalMode())
	fill(gtx, v.sc.BG)
	st := v.state(pane.ID)
	tag := &st.tag
	size := gtx.Constraints.Max
	starting := startShown(t, pane, gtx.Now)
	if quiet := pane.Starting.Began.Add(startQuietFor); !starting && startActive(pane) && gtx.Now.Before(quiet) {
		u.wakeAt(quiet)
	}
	var typing Terminal
	if t != nil && (starting || stillGivesWay(t, pane)) {
		if starting {
			typing = t
		}
		t = nil
	}
	if t == nil {
		if typing != nil {
			if v.refocus == pane.ID {
				v.refocus = ""
				gtx.Execute(key.FocusCmd{Tag: tag})
			}
			for {
				if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press}); !ok {
					break
				}
				gtx.Execute(key.FocusCmd{Tag: tag})
			}
			v.handleInput(gtx, st, typing, 0, true)
		} else {
			for {
				if _, ok := gtx.Event(key.FocusFilter{Target: tag}); !ok {
					break
				}
			}
		}
		if pane.StartError != "" {
			v.startErrorInput(u, gtx, st, pane)
		}
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
		semanticArea(gtx, "term:"+string(pane.ID))
		gtx.Constraints = layout.Exact(size)
		if pane.StartError != "" {
			return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.startErrorBar(u, gtx, st, pane)
			})
		}
		if pane.HeldCommand != "" {
			return v.heldCommand(u, gtx, st, pane)
		}
		if sandboxStateShown(pane) || starting {
			return u.sandboxState(gtx, pane)
		}
		return layout.Center.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, "No process running for this tab.").Layout)
	}
	full := size
	exitCode, exited := t.ExitCode()
	size.Y = max(size.Y-exitBarHeight(gtx, t), 0)
	v.measure(u, gtx)
	inset := gtx.Dp(theme.Pad)
	cols := max((size.X-2*inset)/v.cellW, 2)
	rows := max((size.Y-2*inset)/v.cellH, 1)
	if st.last != t {
		st.last, st.cols, st.rows, st.metricsSet = t, 0, 0, false
	}
	if cols != st.cols || rows != st.rows {
		if next := st.resizedAt.Add(resizeEvery); u.pane.dragging() && st.cols > 0 && gtx.Now.Before(next) {
			u.wakeAt(next)
		} else {
			st.cols, st.rows, st.resizedAt = cols, rows, gtx.Now
			_ = t.Resize(cols, rows)
		}
	}
	if !st.metricsSet {
		st.metricsSet = true
		t.SetMetrics(v.cellW, v.cellH, inset)
	}

	if v.refocus == pane.ID {
		v.refocus = ""
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
	u.termWatch.drew(t)
	v.handleInput(gtx, st, t, inset, false)
	v.scrollInput(gtx, st, t, size, inset)
	v.takeCopy(gtx, st, t)
	v.autoscroll(gtx, st, t, inset)
	v.findInput(u, gtx, st, t)
	if exited {
		v.exitInput(u, gtx, st, pane)
	}

	dims := st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
		pointerShape(st, t).Add(gtx.Ops)
		semanticArea(gtx, "term:"+string(pane.ID))
		focused := gtx.Source.Focused(tag) && !v.windowOut

		snap := t.Snapshot()
		if snap.CursorRow >= 0 && snap.ScrollOffset == 0 {
			y := inset + snap.CursorRow*v.cellH
			r := image.Rect(0, y-2*v.cellH, size.X, y+3*v.cellH).Intersect(image.Rectangle{Max: size})
			if !r.Empty() {
				cs := clip.Rect(r).Push(gtx.Ops)
				semanticArea(gtx, "term-input:"+string(pane.ID))
				cs.Pop()
			}
		}
		if snap.ScrollOffset == 0 || snap.Below == nil {
			st.sub = 0
		}
		if snap.CursorCol != st.cursorCol || snap.CursorRow != st.cursorRow || st.blinkFrom.IsZero() {
			st.cursorCol, st.cursorRow, st.blinkFrom = snap.CursorCol, snap.CursorRow, gtx.Now
		}
		if st.hoverOn && !hoverHolds(st, t, snap) {
			st.hoverOn, st.hoverLooked = false, false
		}
		if !st.hoverLooked && st.lastPosOK {
			v.refreshHover(st, t, st.hoverCmd, inset)
		}
		var hover *term.Link
		if st.hoverOn {
			hover = &st.hover
		}
		func() {
			defer op.Offset(image.Pt(inset, inset)).Push(gtx.Ops).Pop()
			if sub := st.subPx(); sub > 0 {
				defer clip.Rect{Min: image.Pt(-inset, 0), Max: image.Pt(size.X-inset, snap.Rows*v.cellH)}.Push(gtx.Ops).Pop()
				defer op.Offset(image.Pt(0, -sub)).Push(gtx.Ops).Pop()
			}
			v.drawGrid(u, gtx, snap, st, focused, st.blinkFrom, hover)
		}()
		if st.find.open {
			v.findTicks(gtx, st, size)
		}
		v.drawScroll(u, gtx, st, pane, snap, size, inset)
		if st.hoverOn {
			v.drawLinkPreview(u, gtx, st, size)
		}
		v.layoutLinkPick(u, gtx, st, size, inset)
		if resuming(t) && !st.find.open {
			u.resumingChip(gtx, size)
		}
		var found image.Rectangle
		defer func() { st.scroll.find = found }()
		if st.find.open {
			gtx := gtx
			gtx.Constraints = layout.Exact(size)
			layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				dims := v.layoutFind(u, gtx, st, pane)
				found = image.Rect(size.X-dims.Size.X, 0, size.X, dims.Size.Y)
				if pane.ID == u.cornerPane {
					u.pingsTop = u.termTop + dims.Size.Y
				}
				return dims
			})
		}
		return layout.Dimensions{Size: size}
	}, func() []menuItem { return u.termMenu(gtx, st, t, pane) })
	if !exited {
		return dims
	}
	defer op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(full.X, full.Y-size.Y))
	v.exitBar(u, gtx, st, pane, exitCode)
	return layout.Dimensions{Size: full}
}

func taskDone(pane core.Pane, code int) bool {
	return pane.Kind == core.PaneTask && code == 0
}

func exitBarHeight(gtx layout.Context, t Terminal) int {
	if t == nil {
		return 0
	}
	if _, exited := t.ExitCode(); !exited {
		return 0
	}
	return gtx.Dp(theme.TabHeight)
}

func exitSays(pane core.Pane, code int) (what string, failed bool) {
	prog := "Process"
	switch pane.Kind {
	case core.PaneAgent:
		prog = core.AgentKindOfName(pane.Name).Name()
	case core.PaneShell:
		prog = "Shell"
	case core.PaneConcierge:
		prog = "The Concierge"
	case core.PaneRun:
		prog = pane.Command
	case core.PaneSignIn:
		prog = "The sign-in's login"
	}
	switch {
	case pane.Kind == core.PaneLogs:
		return "The logs ended: nothing of it is running", false
	case code == -1 && pane.Kind == core.PaneRun:
		return prog + " stopped", false
	case code == -1 && pane.Kind == core.PaneSignIn:
		return prog + " stopped", false
	case code == -1:
		return prog + " killed", false
	case code != 0:
		return fmt.Sprintf("%s exited with code %d", prog, code), true
	}
	return prog + " exited", false
}

func (v *termPane) exitInput(u *UI, gtx layout.Context, st *termTag, pane core.Pane) {
	restart, second := st.restart.Clicked(gtx), st.closeTab.Clicked(gtx)
	switch {
	case pane.Kind == core.PaneConcierge && (restart || second):
		u.sink.Push(core.RestartConcierge{Fresh: second && !restart})
		v.refocus = pane.ID
	case restart:
		u.sink.Push(core.RestartPane{PaneID: pane.ID})
	case second:
		u.sink.Push(u.closePaneCmd(pane.ID))
	}
}

func (v *termPane) exitBar(u *UI, gtx layout.Context, st *termTag, pane core.Pane, code int) layout.Dimensions {
	id, restartID, secondID, second := "exit:"+string(pane.ID), "btn:restart:"+string(pane.ID), "btn:close-pane:"+string(pane.ID), "Close"
	if pane.Kind == core.PaneConcierge {
		id, restartID, secondID, second = "concierge:exited", "btn:concierge-restart", "btn:concierge-fresh", "New Chat"
	}
	bar := func(content layout.Widget) layout.Dimensions {
		dims := hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, content)
		})
		fillRectAt(gtx, image.Rect(0, 0, dims.Size.X, 1), theme.Border)
		return dims
	}
	if taskDone(pane, code) {
		return bar(func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, u.area(id, u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Done · finishing up…").Layout))
		})
	}
	what, failed := exitSays(pane, code)
	ink := theme.TextDim
	if failed {
		ink = theme.Danger
	}
	return bar(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				lbl := u.label(theme.FontUI, theme.TextSize, ink, what)
				lbl.MaxLines, lbl.Truncator = 1, "…"
				return u.area(id, lbl.Layout)(gtx)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &st.restart, restartID, "Restart  ↩", true)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &st.closeTab, secondID, second, false)
			}),
		)
	})
}

func (v *termPane) startErrorInput(u *UI, gtx layout.Context, st *termTag, pane core.Pane) {
	retry := st.restart.Clicked(gtx)
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &st.tag, Name: key.NameReturn})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			retry = true
		}
	}
	if retry {
		u.sink.Push(core.RestartPane{PaneID: pane.ID})
	}
	if st.closeTab.Clicked(gtx) {
		u.sink.Push(u.closePaneCmd(pane.ID))
	}
	if st.fix.Clicked(gtx) {
		sp, _, _, ok := u.state.Pane(pane.ID)
		switch {
		case !ok:
		case pane.StartErrorConversation:
			u.sink.Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Fresh: true})
		case pane.StartErrorFile != "":
			u.openInBento(filepath.Join(sp.Path, pane.StartErrorFile), 0)
		default:
			u.openSpaceSettings(sp)
		}
	}
}

func (v *termPane) startErrorBar(u *UI, gtx layout.Context, st *termTag, pane core.Pane) layout.Dimensions {
	fixLabel := "Space Settings…"
	switch {
	case pane.StartErrorConversation:
		fixLabel = "New Conversation"
	case pane.StartErrorFile != "":
		fixLabel = "Open in Editor"
	}
	return hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.warningTriangle(gtx, gtx.Dp(14))
				}),
				hspace(theme.Pad),
				layout.Flexed(1, u.area("start-error:"+string(pane.ID), u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Agent not started: "+pane.StartError).Layout)),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &st.fix, "btn:start-fix:"+string(pane.ID), fixLabel, false)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &st.restart, "btn:retry:"+string(pane.ID), "Retry  ↩", true)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &st.closeTab, "btn:close-pane:"+string(pane.ID), "Close", false)
				}),
			)
		})
	})
}

func (u *UI) termMenu(gtx layout.Context, st *termTag, t Terminal, pane core.Pane) []menuItem {
	_, hasSel := t.SelectionText()
	items := []menuItem{
		{id: "term-paste", label: "Paste", hint: u.hint(keymap.TerminalPaste), action: func() { u.term.requestPaste(gtx, st) }},
		{id: "term-copy", label: "Copy", hint: u.hint(keymap.TerminalCopy), disabled: !hasSel && !t.Modes().MouseReport, action: func() { u.term.copyOrAsk(gtx, st, t) }},
		{id: "term-select-all", label: "Select All", hint: u.hint(keymap.TerminalSelAll), action: t.SelectAll},
		separator(),
		u.term.scrollMenu(st, t),
		{id: "term-clear", label: "Clear Buffer", hint: u.hint(keymap.TerminalClear), action: func() { t.ClearScreen() }},
		{id: "term-reset", label: "Reset Terminal", action: t.Reset},
		separator(),
		{id: "term-zoom-in", label: "Increase Font Size", hint: u.hint(keymap.TerminalZoomIn), action: func() { u.zoomTerminal(1) }},
		{id: "term-zoom-out", label: "Decrease Font Size", hint: u.hint(keymap.TerminalZoomOut), action: func() { u.zoomTerminal(-1) }},
		{id: "term-zoom-reset", label: "Reset Font Size", hint: u.hint(keymap.TerminalZoomReset), disabled: u.state.Settings.TerminalFontSize == 0, action: func() { u.zoomTerminal(0) }},
		separator(),
	}
	items = append(u.term.linkMenu(gtx, st, pane), items...)
	if ag, ok := u.state.AgentForPane(pane.ID); ok && pane.Kind == core.PaneAgent {
		items = append(items, u.agentGroup(ag, agentAt{info: func() { u.openAgentInfo(pane.ID) }})...)
	} else if pane.Kind != core.PaneConcierge {
		items = append(items, menuItem{id: "rename-tab", label: "Rename", hint: u.hint(keymap.RenameTab), action: func() {
			if tab, ok := u.state.TabOfPane(pane.ID); ok {
				u.startRename(renameTab, tab.ID, tab.Title)
			}
		}})
	}
	return append(items, u.paneMenu(pane)...)
}

func (v *termPane) linkMenu(gtx layout.Context, st *termTag, pane core.Pane) []menuItem {
	link, kind := st.menuLink, st.menuKind
	if link == "" {
		return nil
	}
	open, copyLabel, copied := "Open Link", "Copy Link Address", link
	run := func() { v.u.sink.Push(core.OpenLink{PaneID: pane.ID, Target: link, Kind: kind}) }
	var extra []menuItem
	switch kind {
	case core.LinkPath:
		open, copyLabel = "Open File", "Copy Path"
		cells := st.menuCells
		run = func() { v.openPathLink(st, pane.ID, link, cells) }
		found := st.menuFound
		switch n := len(found.Targets); {
		case n > 1:
			open = "Open File…"
			if found.Targets[0].Dir {
				open = "Show in Files…"
			}
		case n == 1:
			t := found.Targets[0]
			if copied = t.Path; t.WorktreeID == "" || copied == "" {
				copied = t.Full
			}
			if !t.Dir {
				break
			}
			open = "Open in Finder"
			finder := menuItem{id: "term-link-finder", label: "Open in Finder", action: func() {
				v.u.sink.Push(core.OpenLink{PaneID: pane.ID, Target: t.Full, Kind: core.LinkPath})
			}}
			if wt, ok := v.u.worktreeByID(t.WorktreeID); ok {
				open = "Show in Files"
				if t.Path == "" && wt.ID != v.u.state.ActiveWorktreeID {
					open = "Go to Worktree"
				}
				extra = []menuItem{v.u.shellHereItem(wt, t.Path), finder}
			}
		}
	case core.LinkHost:
		copyLabel = "Copy Address"
	}
	items := []menuItem{{id: "term-link-open", label: open, hint: "⌘Click", action: run}}
	if ref, ok := core.IssueRefOf(link); ok && kind != core.LinkPath {
		items = append([]menuItem{{id: "term-link-start", label: "Start Work on This…", hint: ref, action: func() { v.u.startWorkFrom(link) }}, separator()}, items...)
	}
	items = append(items, extra...)
	return append(items,
		menuItem{id: "term-link-copy", label: copyLabel, action: func() { copyText(gtx, copied) }},
		separator(),
	)
}

func (v *termPane) copySelection(gtx layout.Context, t Terminal) bool {
	text, ok := t.SelectionText()
	if !ok || text == "" {
		return false
	}
	copyText(gtx, text)
	return true
}

func (v *termPane) copyOrAsk(gtx layout.Context, st *termTag, t Terminal) {
	if v.copySelection(gtx, t) || !t.Modes().MouseReport {
		return
	}
	st.touched = gtx.Now
	_, _ = t.SendKey(key.Event{Name: "C", Modifiers: key.ModCommand, State: key.Press}, "")
}

func (v *termPane) requestPaste(gtx layout.Context, st *termTag) {
	st.pasteWait = true
	gtx.Execute(clipboard.ReadCmd{Tag: &st.tag})
}

func (v *termPane) runAction(gtx layout.Context, st *termTag, t Terminal, a keymap.Action) bool {
	switch a {
	case keymap.TerminalCopy, keymap.EditCopy:
		return v.copySelection(gtx, t)
	case keymap.TerminalPaste:
		v.requestPaste(gtx, st)
	case keymap.TerminalSelAll, keymap.EditSelectAll:
		t.SelectAll()
	case keymap.TerminalClear:
		return t.ClearScreen()
	case keymap.TerminalFind, keymap.FindInPage:
		v.openFind(gtx, st)
	case keymap.TerminalRerun:
		if v.rerun(gtx, st, t) {
			break
		}
		if st.lineTyped && v.u.promptInFront(v.paneOf(st)) {
			return false
		}
		if !v.u.barPrimary(v.paneOf(st)) && v.paneOf(st) == v.u.state.InFront() {
			v.u.overview.deck.done(v.u, &v.u.overview)
		}
	case keymap.PromptKeys:
		if v.u.overviewInside() {
			v.u.runAction(gtx, keymap.OverviewOpenTab)
			break
		}
		v.u.promptTakeKeys(gtx, v.paneOf(st))
	case keymap.TerminalPageUp, keymap.TerminalPageDown, keymap.TerminalToTop, keymap.TerminalToBottom:
		v.scrollAction(st, t, a)
	case keymap.TerminalZoomIn:
		v.u.zoomTerminal(1)
	case keymap.TerminalZoomOut:
		v.u.zoomTerminal(-1)
	case keymap.TerminalZoomReset:
		v.u.zoomTerminal(0)
	case keymap.SendPrefix:
		sendPrefixTo(v.u.km(), t)
	case keymap.Prefix:
		return false
	default:
		v.u.runAction(gtx, a)
	}
	return true
}

func (v *termPane) prefixScopes(st *termTag) []keymap.Scope {
	if v.paneOf(st) == v.u.state.InFront() && v.u.state.InFront() != "" {
		return []keymap.Scope{keymap.Terminal, keymap.Overview}
	}
	return v.keyScopes(st)
}

func (v *termPane) keyScopes(st *termTag) []keymap.Scope {
	if v.paneOf(st) == core.CallerConcierge || v.u.overviewInside() {
		return []keymap.Scope{keymap.Terminal}
	}
	if view, _, card, ok := v.u.shipTabView(); ok && view == core.ShipViewTerminal && card.Caller == v.paneOf(st) {
		return []keymap.Scope{keymap.Terminal, keymap.Pane, keymap.Ship}
	}
	return []keymap.Scope{keymap.Terminal, keymap.Pane}
}

func (v *termPane) handleInput(gtx layout.Context, st *termTag, t Terminal, inset int, keysOnly bool) {
	tag := &st.tag
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper | key.ModCommand
	flush := func() {
		if st.held != "" {
			t.ClearSelection()
			_ = t.Write([]byte(st.held))
			st.held = ""
			v.typedAtPrompt(st)
			v.inputLine(st, true)
		}
	}
	defer func() {
		if st.held == "" {
			return
		}
		if gtx.Now.Sub(st.heldAt) >= heldWait {
			flush()
			return
		}
		gtx.Execute(op.InvalidateCmd{At: st.heldAt.Add(heldWait)})
	}()
	filters := []event.Filter{
		key.FocusFilter{Target: tag},
		key.Filter{Focus: tag, Optional: mods},
		key.Filter{Focus: tag, Name: key.NameTab, Optional: mods},
		key.Filter{Focus: tag, Name: key.NameEscape, Optional: mods},
		transfer.TargetFilter{Target: tag, Type: "application/text"},
	}
	if !keysOnly {
		filters = append(filters, pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Leave | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1000, Max: 1000}})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.SnippetEvent, key.CompositionEvent, key.SelectionEvent:
		case key.Event:
			if editingChord(e) != nil {
				st.held = ""
			} else {
				flush()
			}
		default:
			flush()
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			if e.Focus {
				v.u.paneTookFocus(v.paneOf(st))
			}
		case transfer.DataEvent:
			if !st.pasteWait {
				continue
			}
			st.pasteWait = false
			if v.u.continueHolds(v.paneOf(st)) {
				continue
			}
			r := e.Open()
			b, err := io.ReadAll(r)
			_ = r.Close()
			if err == nil && len(b) > 0 {
				_ = t.Paste(string(b))
				v.typedAtPrompt(st)
				v.inputLine(st, true)
				v.u.overview.sentToPane(v.u, v.paneOf(st), key.Event{}, string(b))
			}
			if err == nil && len(b) == 0 && v.u.sandbox != nil {
				v.u.sandbox.PasteWithoutText(v.paneOf(st))
			}
		case key.EditEvent:
			st.touched = gtx.Now
			if v.u.eatPrefixText() {
				continue
			}
			if v.u.continueHolds(v.paneOf(st)) {
				continue
			}
			if !v.u.overview.textPasses(v.u, v.paneOf(st), e.Text) {
				continue
			}
			st.blinkFrom = gtx.Now
			v.u.handsAt = gtx.Now
			st.held, st.heldAt = e.Text, gtx.Now
			if isASCII(e.Text) {
				flush()
			}
			v.u.overview.sentToPane(v.u, v.paneOf(st), key.Event{}, e.Text)
		case key.Event:
			v.u.handsAt = gtx.Now
			if e.Name == key.NameCommand {
				v.refreshHover(st, t, e.State == key.Press, inset)
			}
			if e.State == key.Press {
				st.blinkFrom, st.touched = gtx.Now, gtx.Now
			}
			if !v.u.overview.keyPasses(v.u, v.paneOf(st), e) {
				continue
			}
			if v.u.prefixRelease(e) {
				continue
			}
			if v.u.modal() == "" && v.u.prefixKey(gtx, e, v.prefixScopes(st), func(a keymap.Action) {
				v.runAction(gtx, st, t, a)
			}) {
				continue
			}
			if v.u.armPrefix(gtx, e) {
				continue
			}
			if code, exited := t.ExitCode(); exited && e.State == key.Press && e.Name == key.NameReturn && e.Modifiers == 0 {
				if v.paneOf(st) == core.CallerConcierge {
					v.u.sink.Push(core.RestartConcierge{})
					continue
				}
				if _, _, pane, ok := v.u.state.Pane(v.paneOf(st)); ok && !taskDone(pane, code) {
					v.u.sink.Push(core.RestartPane{PaneID: pane.ID})
				}
				continue
			}
			if e.State == key.Press && e.Name == key.NameEscape && e.Modifiers == 0 {
				if v.u.modal() != "" || len(v.u.menus) > 0 && v.u.anyMenuOpen() {
					v.u.escape()
					continue
				}
			}
			if e.Name == key.NameEscape && e.Modifiers == 0 && v.u.state.Settings.BlockAgentEscape {
				id := v.paneOf(st)
				_, _, pane, ok := v.u.state.Pane(id)
				if id == core.CallerConcierge || ok && pane.Kind == core.PaneAgent {
					if e.State == key.Press {
						t.ClearSelection()
					}
					continue
				}
			}
			held := v.u.continueHolds(v.paneOf(st))
			if a, ok := v.u.paneMatch(e, v.keyScopes(st)...); ok {
				if !v.runAction(gtx, st, t, a) && !held {
					_, _ = t.SendKey(e, "")
				}
				continue
			}
			if held {
				continue
			}
			if b := editingChord(e); b != nil {
				t.ClearSelection()
				_ = t.Write(b)
				v.typedAtPrompt(st)
				continue
			}
			if skipKey(e) {
				continue
			}
			if v.pasteInSandbox(st, e) {
				continue
			}
			_, typed := keymap.FromEvent(e)
			if typed {
				t.ClearSelection()
			}
			if sent, _ := t.SendKey(e, ""); sent && typed {
				v.typedAtPrompt(st)
				if e.State == key.Press && (e.Name == key.NameReturn && e.Modifiers == 0 || isInterrupt(e)) {
					if e.Name == key.NameReturn && st.lineTyped {
						v.wroteToCaller(gtx, st)
					}
					v.inputLine(st, false)
				}
			}
			v.u.overview.sentToPane(v.u, v.paneOf(st), e, "")
			if isInterrupt(e) {
				id := v.paneOf(st)
				if _, _, pane, ok := v.u.state.Pane(id); ok && pane.AgentID != "" {
					v.u.sink.Push(core.AgentInterrupted{AgentID: pane.AgentID})
				}
				if card, ok := v.u.state.CardOf(id); ok && card.Open() && id == core.CallerConcierge {
					v.u.sink.Push(core.InterruptCaller{Caller: id, At: gtx.Now})
				}
			}
		case pointer.Event:
			if v.u.modal() != "" {
				continue
			}
			onBar := e.Kind != pointer.Scroll && !st.pressed && !st.reporting && st.scroll.holds(e.Position)
			if e.Kind != pointer.Scroll {
				st.shiftHeld = e.Modifiers.Contain(key.ModShift)
				st.onBar = onBar && e.Kind != pointer.Leave
				st.lastPos, st.lastPosOK = e.Position, e.Kind != pointer.Leave && !onBar
				v.refreshHover(st, t, e.Modifiers.Contain(key.ModCommand), inset)
			}
			if onBar && e.Kind == pointer.Press {
				continue
			}
			switch e.Kind {
			case pointer.Press:
				st.touched = gtx.Now
				gtx.Execute(key.FocusCmd{Tag: tag})
				if !v.u.overviewInside() {
					v.u.focusArea = areaPane
				}
				v.u.paneTookFocus(v.paneOf(st))
				if v.paneOf(st) == core.CallerConcierge {
					v.u.focusArea = areaConcierge
					v.u.lastToolWindow = twConcierge
				}
				if !e.Buttons.Contain(pointer.ButtonPrimary) {
					m := v.mouseEvent(term.MousePress, e, inset)
					st.menuLink, st.menuKind, st.menuCells, _ = v.linkAt(st, t, m.Col, m.Row)
					st.menuFound = core.LinkTargets{}
					if st.menuKind == core.LinkPath {
						st.menuFound, _ = v.u.pathTargets(v.paneOf(st), st.menuLink)
					}
					break
				}
				if e.Modifiers.Contain(key.ModCommand) {
					m := v.mouseEvent(term.MousePress, e, inset)
					if target, kind, cells, ok := v.linkAt(st, t, m.Col, m.Row); ok {
						st.link, st.linkKind, st.linkAlt = target, kind, e.Modifiers.Contain(key.ModAlt)
						st.linkCells, st.linkCell = cells, image.Pt(m.Col, m.Row)
						break
					}
				}
				if reportsMouse(t, e) {
					st.reporting = true
					t.MouseReport(v.mouseReport(term.MousePress, term.MouseLeft, e, inset))
					break
				}
				st.pressed = true
				m := v.mouseEvent(term.MousePress, e, inset)
				m.Extend = e.Modifiers.Contain(key.ModShift) && !t.Modes().MouseReport
				t.Mouse(m)
			case pointer.Move:
				if reportsMouse(t, e) {
					t.MouseReport(v.mouseReport(term.MouseDrag, term.MouseNone, e, inset))
				}
			case pointer.Drag:
				if st.reporting {
					r := v.mouseReport(term.MouseDrag, term.MouseLeft, e, inset)
					r.AnyPressed = true
					t.MouseReport(r)
				}
				if st.pressed {
					st.dragEv = e
					y := e.Position.Y - float32(inset)
					switch {
					case y < 0:
						st.auto = -1
					case int(y) >= st.rows*v.cellH:
						st.auto = 1
					default:
						st.auto = 0
					}
					t.Mouse(v.mouseEvent(term.MouseDrag, e, inset))
				}
			case pointer.Release, pointer.Cancel:
				if e.Kind == pointer.Release {
					st.touched = gtx.Now
				}
				if st.link != "" {
					if e.Kind == pointer.Release && v.onPressedLink(st, e, inset) {
						pane := v.paneOf(st)
						if wt, ok := v.u.pullNewWorktree(pane, st.link); ok && !st.linkAlt {
							v.u.sink.Push(core.OpenWorktree{ID: wt.ID})
							v.u.openCreatePR(wt)
						} else if st.linkKind == core.LinkPath {
							v.openPathLink(st, pane, st.link, st.linkCells)
						} else {
							v.u.sink.Push(core.OpenLink{PaneID: pane, Target: st.link, Kind: st.linkKind})
						}
					}
					st.link = ""
				}
				if st.reporting {
					st.reporting = false
					t.MouseReport(v.mouseReport(term.MouseRelease, term.MouseLeft, e, inset))
				}
				if st.pressed {
					st.pressed = false
					st.auto = 0
					t.Mouse(v.mouseEvent(term.MouseRelease, e, inset))
					if !v.u.state.Settings.NoCopyOnSelect {
						v.copySelection(gtx, t)
					}
				}
			case pointer.Scroll:
				if term.WheelScrolls(t.Modes()) {
					v.scrollBy(st, t, e.Scroll.Y)
					if st.pressed {
						t.Mouse(v.mouseEvent(term.MouseDrag, st.dragEv, inset))
					}
					break
				}
				if st.scrollAcc*e.Scroll.Y < 0 {
					st.scrollAcc = 0
				}
				st.scrollAcc += e.Scroll.Y
				lines := int(st.scrollAcc) / v.cellH
				if lines != 0 {
					st.hoverLooked = false
					st.scrollAcc -= float32(lines * v.cellH)
					m := v.mouseEvent(term.MouseDrag, e, inset)
					t.Wheel(m.Col, m.Row, lines)
					if st.pressed {
						t.Mouse(v.mouseEvent(term.MouseDrag, st.dragEv, inset))
					}
				}
			}
		}
	}
}

func (v *termPane) onPressedLink(st *termTag, e pointer.Event, inset int) bool {
	x, y := e.Position.X-float32(inset), e.Position.Y-float32(inset)
	if x < 0 || y < 0 || int(x) >= st.cols*v.cellW || int(y) >= st.rows*v.cellH {
		return false
	}
	col, row := v.cellAt(st, e.Position, inset)
	if len(st.linkCells.Spans) == 0 {
		return image.Pt(col, row) == st.linkCell
	}
	return st.linkCells.Contains(col, row)
}

const resizeEvery = 50 * time.Millisecond

const copyGrace = 2 * time.Second

func (v *termPane) takeCopy(gtx layout.Context, st *termTag, t Terminal) {
	text, ok := t.TakeCopied()
	if !ok || text == "" || st.touched.IsZero() || gtx.Now.Sub(st.touched) > copyGrace {
		return
	}
	copyText(gtx, text)
}

func (v *termPane) autoscroll(gtx layout.Context, st *termTag, t Terminal, inset int) {
	if !st.pressed || st.auto == 0 {
		return
	}
	const tick = 40 * time.Millisecond
	if gtx.Now.Sub(st.autoLast) >= tick {
		st.autoLast = gtx.Now
		y := float64(st.dragEv.Position.Y) - float64(inset)
		var dist float64
		if st.auto < 0 {
			dist = -y
		} else {
			dist = y - float64(st.rows*v.cellH)
		}
		step := 1 + min(int(dist)/max(v.cellH, 1), 7)
		st.sub = 0
		t.Scroll(st.auto * step)
		t.Mouse(v.mouseEvent(term.MouseDrag, st.dragEv, inset))
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(tick)})
}

func pointerShape(st *termTag, t Terminal) pointer.Cursor {
	switch {
	case st.onBar:
		return pointer.CursorDefault
	case st.hoverOn && st.hoverCmd:
		return pointer.CursorPointer
	case t.Modes().MouseReport && !st.shiftHeld:
		return pointer.CursorDefault
	}
	return pointer.CursorText
}

func (v *termPane) linkAt(st *termTag, t Terminal, col, row int) (target string, kind core.LinkKind, cells term.Link, ok bool) {
	if uri := t.LinkAt(col, row); uri != "" {
		cells, _ = term.FindHyperlink(t.LinkAt, st.cols, st.rows, col, row)
		return uri, core.LinkOSC8, cells, true
	}
	snap := t.Snapshot()
	l, ok, cut, cutOK := term.FindLinks(snap, col, row)
	if cutOK {
		if l, _, ok := v.cutPathLink(st, cut); ok && l.Contains(col, row) {
			return l.Text, core.LinkPath, l, true
		}
	}
	if !ok {
		if l, ok = v.word(snap, col, row); !ok {
			return "", 0, term.Link{}, false
		}
	}
	kind = core.LinkURL
	switch l.Kind {
	case term.LinkPath:
		if l, target, _, ok = v.textPathLink(st, snap, l, true); !ok {
			return "", 0, term.Link{}, false
		}
		return target, core.LinkPath, l, true
	case term.LinkHost:
		kind = core.LinkHost
	}
	return l.Text, kind, l, true
}

func (v *termPane) cutPathLink(st *termTag, cut term.Link) (term.Link, core.LinkTargets, bool) {
	if v.u.links == nil {
		return cut, core.LinkTargets{}, false
	}
	l, found, ok := v.pathLink(st, cut)
	return l, found, ok && found.Whole
}

func (v *termPane) word(snap term.Snapshot, col, row int) (term.Link, bool) {
	if v.u.links == nil {
		return term.Link{}, false
	}
	return term.FindWord(snap, col, row)
}

func (v *termPane) refreshHover(st *termTag, t Terminal, cmd bool, inset int) {
	v.u.linksPending = false
	v.findHover(st, t, cmd, inset)
	if v.u.linksPending {
		st.hoverLooked, st.hoverText, st.hoverMiss = false, "", ""
		v.u.wakeAt(time.Now().Add(linkTargetsRetry))
	}
}

func (v *termPane) findHover(st *termTag, t Terminal, cmd bool, inset int) {
	st.hoverCmd = cmd
	if !st.lastPosOK || st.pressed || st.reporting {
		st.hoverOn, st.hoverLooked = false, false
		return
	}
	col, row := v.cellAt(st, st.lastPos, inset)
	cell := image.Pt(col, row)
	if st.hoverLooked && cell == st.hoverCell && !st.hoverOn {
		return
	}
	same := st.hoverOn && st.hover.Contains(col, row)
	st.hoverCell, st.hoverLooked = cell, true
	st.hoverOn = false
	miss := st.hoverMiss
	st.hoverMiss = ""
	if l, ok := term.FindHyperlink(t.LinkAt, st.cols, st.rows, col, row); ok {
		st.hover, st.hoverText, st.hoverTarget, st.hoverOn = l, "", l.Text, true
		return
	}
	snap := t.Snapshot()
	l, ok, cut, cutOK := term.FindLinks(snap, col, row)
	if cutOK {
		if same && st.hoverText == cut.Text {
			st.hoverOn = true
			return
		}
		if l, found, ok := v.cutPathLink(st, cut); ok && l.Contains(col, row) {
			st.hover, st.hoverOn = l, true
			st.hoverText, st.hoverTarget = cut.Text, v.u.linkPreview(found)
			return
		}
	}
	if !ok {
		if l, ok = v.word(snap, col, row); !ok {
			return
		}
	}
	if l.Kind == term.LinkPath {
		if same && st.hoverText == l.Text {
			st.hoverOn = true
			return
		}
		whole := l.Text
		unrooted := term.Unrooted(whole)
		l, target, found, ok := v.textPathLink(st, snap, l, !unrooted || miss != whole)
		if !ok && unrooted {
			st.hoverMiss = whole
		}
		if !ok || !l.Contains(col, row) {
			return
		}
		st.hover, st.hoverOn = l, true
		st.hoverText, st.hoverTarget = whole, target
		if len(found.Targets) > 0 {
			st.hoverTarget = v.u.linkPreview(found)
		}
		return
	}
	st.hover, st.hoverOn = l, true
	switch l.Kind {
	case term.LinkHost:
		st.hoverText, st.hoverTarget = "", term.HostURL(l.Text)
	default:
		st.hoverText, st.hoverTarget = "", l.Text
	}
}

func hoverHolds(st *termTag, t Terminal, snap term.Snapshot) bool {
	if st.hover.Kind == term.LinkHyperlink {
		return t.LinkAt(st.hoverCell.X, st.hoverCell.Y) == st.hoverTarget
	}
	return st.hover.Shows(snap)
}

func (v *termPane) cellAt(st *termTag, pos f32.Point, inset int) (col, row int) {
	col = max(int(pos.X-float32(inset))/v.cellW, 0)
	row = max((int(pos.Y-float32(inset))+st.subPx())/v.cellH, 0)
	if st.cols > 0 {
		col = min(col, st.cols-1)
	}
	if st.rows > 0 {
		row = min(row, st.rows-1)
	}
	return col, row
}

func (v *termPane) underlineLink(gtx layout.Context, snap term.Snapshot, l term.Link) {
	for _, span := range l.Spans {
		if span.Row < 0 || span.Row >= snap.Rows {
			continue
		}
		y := span.Row * v.cellH
		for c := max(span.StartCol, 0); c <= min(span.EndCol, snap.Cols-1); c++ {
			fg, _ := cellColours(snap.At(c, span.Row), v.sc)
			fillRectAt(gtx, image.Rect(c*v.cellW, y+v.cellH-1, (c+1)*v.cellW, y+v.cellH), fg)
		}
	}
}

const linkHoverHint = "⌘-click to open"

func (v *termPane) drawLinkPreview(u *UI, gtx layout.Context, st *termTag, size image.Point) {
	pad := gtx.Dp(theme.PadSmall)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-2*pad, 0), size.Y)}
	macro := op.Record(gtx.Ops)
	dims := layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			fillRoundRectAt(gtx, r, theme.Popup, gtx.Dp(theme.Radius))
			u.strokes.rrect(gtx, r, gtx.Dp(theme.Radius), 1, theme.Border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				text := st.hoverTarget
				if wt, ok := u.pullNewWorktree(v.paneOf(st), st.hoverTarget); ok {
					text = "Create Pull Request for " + wt.Branch + " in bento · ⌥⌘-click opens GitHub"
				}
				lbl := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
				lbl.MaxLines = 1
				lbl.Truncator = "…"
				if st.hoverCmd {
					return lbl.Layout(gtx)
				}
				hint := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, linkHoverHint)
				hint.MaxLines = 1
				m := op.Record(gtx.Ops)
				hd := labelledBox("term:link-hint", hint.Layout)(gtx)
				hintCall := m.Stop()
				gap := gtx.Dp(10)
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-hd.Size.X-gap, 0)
				ld := lbl.Layout(gtx)
				off := op.Offset(image.Pt(ld.Size.X+gap, 0)).Push(gtx.Ops)
				hintCall.Add(gtx.Ops)
				off.Pop()
				return layout.Dimensions{Size: image.Pt(ld.Size.X+gap+hd.Size.X, max(ld.Size.Y, hd.Size.Y)), Baseline: ld.Baseline}
			})
		},
	)
	call := macro.Stop()
	r := image.Rect(pad, size.Y-pad-dims.Size.Y, pad+dims.Size.X, size.Y-pad)
	if st.lastPosOK && image.Pt(int(st.lastPos.X), int(st.lastPos.Y)).In(r) {
		r = image.Rect(size.X-pad-dims.Size.X, r.Min.Y, size.X-pad, r.Max.Y)
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	labelled("term:link:"+st.hoverTarget, func(gtx layout.Context) layout.Dimensions {
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func reportsMouse(t Terminal, e pointer.Event) bool {
	return t.Modes().MouseReport && !e.Modifiers.Contain(key.ModShift)
}

func (v *termPane) mouseReport(kind term.MouseKind, button term.MouseButton, e pointer.Event, inset int) term.MouseReport {
	return term.MouseReport{
		Kind:   kind,
		Button: button,
		X:      float64(e.Position.X) - float64(inset),
		Y:      float64(e.Position.Y) - float64(inset),
		Ctrl:   e.Modifiers.Contain(key.ModCtrl),
		Alt:    e.Modifiers.Contain(key.ModAlt),
	}
}

func (v *termPane) mouseEvent(kind term.MouseKind, e pointer.Event, inset int) term.MouseEvent {
	st := v.stateOfEvent(e)
	x := float64(e.Position.X) - float64(inset)
	y := float64(e.Position.Y) - float64(inset)
	if st != nil {
		y += float64(st.subPx())
	}
	col, row := max(int(x)/v.cellW, 0), max(int(y)/v.cellH, 0)
	if st != nil {
		if st.cols > 0 {
			col = min(col, st.cols-1)
		}
		if st.rows > 0 {
			row = min(row, st.rows-1)
		}
	}
	return term.MouseEvent{
		Kind:      kind,
		Col:       col,
		Row:       row,
		X:         max(x, 0),
		Y:         max(y, 0),
		Time:      e.Time,
		Rectangle: e.Modifiers.Contain(key.ModAlt),
	}
}

func (v *termPane) stateOfEvent(e pointer.Event) *termTag {
	for _, st := range v.tags {
		if st.pressed {
			return st
		}
	}
	for _, st := range v.tags {
		if st.last != nil {
			return st
		}
	}
	return nil
}

func isInterrupt(e key.Event) bool {
	if e.State != key.Press {
		return false
	}
	return (e.Name == key.NameEscape && e.Modifiers == 0) || (e.Modifiers == key.ModCtrl && (e.Name == "C" || e.Name == "c"))
}

func editingChord(e key.Event) []byte {
	if e.State != key.Press {
		return nil
	}
	cmd, alt := e.Modifiers == key.ModCommand, e.Modifiers == key.ModAlt
	switch {
	case cmd && e.Name == key.NameDeleteBackward:
		return []byte("\x15")
	case alt && e.Name == key.NameDeleteBackward:
		return []byte("\x1b\x7f")
	case cmd && e.Name == key.NameLeftArrow:
		return []byte("\x01")
	case cmd && e.Name == key.NameRightArrow:
		return []byte("\x05")
	case alt && e.Name == key.NameLeftArrow:
		return []byte("\x1bb")
	case alt && e.Name == key.NameRightArrow:
		return []byte("\x1bf")
	case alt && e.Name == "B":
		return []byte("\x1bb")
	case alt && e.Name == "F":
		return []byte("\x1bf")
	case alt && e.Name == "D":
		return []byte("\x1bd")
	case alt && e.Name == ".":
		return []byte("\x1b.")
	}
	return nil
}

const heldWait = 100 * time.Millisecond

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func skipKey(e key.Event) bool {
	if e.State != key.Press {
		return true
	}
	if e.Modifiers.Contain(key.ModCommand) {
		return true
	}
	if e.Modifiers.Contain(key.ModCtrl) || e.Modifiers.Contain(key.ModAlt) {
		return false
	}
	if e.Name == key.NameSpace {
		return true
	}
	return len(e.Name) == 1
}

func (v *termPane) drawGrid(u *UI, gtx layout.Context, snap term.Snapshot, st *termTag, focused bool, blinkFrom time.Time, hover *term.Link) {
	var find *finder
	if st.find.open {
		find = st.find.finder
	}
	v.drawRows(u, gtx, snap, &st.drawn, find, &st.found, st.subPx() > 0)
	v.drawOverRows(u, gtx, snap, focused, blinkFrom, hover)
}

func (v *termPane) drawRow(u *UI, gtx layout.Context, cells []term.Cell, y int, marks []termMark) {
	col := 0
	for col < len(cells) {
		c := cells[col]
		start := col
		v.run.Reset()
		v.runCols = v.runCols[:0]
		v.blocks = v.blocks[:0]
		v.boxes = v.boxes[:0]
		v.braille = v.braille[:0]
		mark := markAt(marks, col)
		for col < len(cells) && sameStyle(cells[col], c) && markAt(marks, col) == mark {
			cell := cells[col]
			if !cell.Continuation {
				if b, ok := blockElement(cell.Text); ok {
					v.blocks = append(v.blocks, blockCell{col: col, block: b})
					v.run.WriteByte(' ')
					v.runCols = append(v.runCols, col)
				} else if b, ok := boxLine(cell.Text); ok {
					v.boxes = append(v.boxes, boxCell{col: col, box: b})
					v.run.WriteByte(' ')
					v.runCols = append(v.runCols, col)
				} else if dots, ok := brailleDots(cell.Text); ok {
					v.braille = append(v.braille, brailleCell{col: col, dots: dots})
					v.run.WriteByte(' ')
					v.runCols = append(v.runCols, col)
				} else if cell.Text == "" {
					v.run.WriteByte(' ')
					v.runCols = append(v.runCols, col)
				} else {
					v.run.WriteString(cell.Text)
					for range cell.Text {
						v.runCols = append(v.runCols, col)
					}
				}
			}
			col++
		}
		text := v.run.String()
		fg, bg := cellColours(c, v.sc)
		if c.Selected {
			bg = v.sc.Selection
		}
		switch mark {
		case 1:
			if bg = v.sc.Match; c.Inverse {
				fg = v.sc.FG
			}
		case 2:
			fg, bg = v.sc.CurrentText, v.sc.Current
		}
		if bg.A != 0 {
			fillRectAt(gtx, image.Rect(start*v.cellW, y, col*v.cellW, y+v.cellH), bg)
		}
		for _, b := range v.blocks {
			v.drawBlock(gtx, b, y, fg)
		}
		for _, b := range v.boxes {
			v.drawBox(gtx, b, y, fg)
		}
		for _, b := range v.braille {
			v.drawBraille(gtx, b, y, fg)
		}
		if isBlank(text) {
			continue
		}
		v.drawRun(u, gtx, u.terminalFont(gtx, c.Bold), fg, text, y)
		if c.Underline {
			fillRectAt(gtx, image.Rect(start*v.cellW, y+v.cellH-1, col*v.cellW, y+v.cellH), fg)
		}
	}
	for _, m := range marks {
		if m.current {
			frameRect(gtx, image.Rect(m.c0*v.cellW, y, m.c1*v.cellW, y+v.cellH), v.sc.FG)
		}
	}
}

func (v *termPane) drawOverRows(u *UI, gtx layout.Context, snap term.Snapshot, focused bool, blinkFrom time.Time, hover *term.Link) {
	if hover != nil {
		v.underlineLink(gtx, snap, *hover)
	}
	if snap.CursorVisible {
		r := image.Rect(snap.CursorCol*v.cellW, snap.CursorRow*v.cellH, (snap.CursorCol+1)*v.cellW, (snap.CursorRow+1)*v.cellH)
		if focused && !u.reduceMotion && !blink(gtx, blinkFrom) {
		} else if focused {
			fillRectAt(gtx, r, v.sc.Cursor)
			c := snap.At(snap.CursorCol, snap.CursorRow)
			if dots, ok := brailleDots(c.Text); ok {
				v.drawBraille(gtx, brailleCell{col: snap.CursorCol, dots: dots}, r.Min.Y, v.sc.BG)
			} else if b, ok := boxLine(c.Text); ok {
				v.drawBox(gtx, boxCell{col: snap.CursorCol, box: b}, r.Min.Y, v.sc.BG)
			} else if c.Text != "" {
				v.runCols = v.runCols[:0]
				for range c.Text {
					v.runCols = append(v.runCols, snap.CursorCol)
				}
				v.drawRun(u, gtx, u.terminalFont(gtx, c.Bold), v.sc.BG, c.Text, r.Min.Y)
			}
		} else {
			u.strokes.rrect(gtx, r, gtx.Dp(0), 1, v.sc.Cursor)
		}
	}
}

func (v *termPane) drawRun(u *UI, gtx layout.Context, f font.Font, fg color.NRGBA, s string, y int) {
	v.glyphRun.draw(gtx, u.th.Shaper, f, v.size, fg, s, v.runCols, v.cellW, 0, u.stemTable(gtx, f, v.size), image.Pt(0, y+v.ascent))
}

func asciiOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func sameStyle(a, b term.Cell) bool {
	return a.FG == b.FG && a.BG == b.BG && a.Bold == b.Bold && a.Faint == b.Faint && a.Italic == b.Italic && a.Underline == b.Underline && a.Inverse == b.Inverse && a.Selected == b.Selected
}

const faintInk = 0.5

func cellColours(c term.Cell, sc theme.TerminalScheme) (fg, bg color.NRGBA) {
	fg, bg = c.FG, c.BG
	if fg.A == 0 {
		fg = sc.FG
	}
	if c.Inverse {
		if bg.A == 0 {
			bg = sc.BG
		}
		fg, bg = bg, fg
	}
	if c.Faint {
		ground := bg
		if ground.A == 0 {
			ground = sc.BG
		}
		fg = theme.Mix(ground, fg, faintInk)
	}
	return fg, bg
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' {
			return false
		}
	}
	return true
}

func semanticArea(gtx layout.Context, id string) {
	labelled(id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}

var _ = material.Label

func (v *termPane) pasteInSandbox(st *termTag, e key.Event) bool {
	if e.State != key.Press || e.Modifiers != key.ModCtrl || (e.Name != "V" && e.Name != "v") || v.u.sandbox == nil {
		return false
	}
	_, _, pane, ok := v.u.state.Pane(v.paneOf(st))
	if !ok || pane.Sandbox.Phase != core.PhaseRunning || pane.Sandbox.Unsandboxed {
		return false
	}
	v.u.sandbox.PasteImage(pane.ID)
	return true
}
