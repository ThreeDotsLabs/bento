package windowview

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type TermPane struct {
	sc        theme.TerminalScheme
	scheme    *theme.TerminalScheme
	run       strings.Builder
	runCols   []int
	glyphRun  uiview.CellRun
	blocks    []blockCell
	boxes     []boxCell
	braille   []brailleCell
	Tags      map[core.ID]*TermTag
	Refocus   core.ID
	WindowOut bool
	size      unit.Sp
	family    string
	weight    string
	CellW     int
	metric    unit.Metric
	CellH     int
	Ascent    int
}

type TermTag struct {
	Tag                  int
	grantSince           time.Time
	Slot                 uiview.PaneSlot
	wake                 widget.Clickable
	asleepTip            kit.Tooltip
	Drawn                TermRows
	found                TermMarks
	findLines            int
	held                 string
	heldAt               time.Time
	LineTyped            bool
	cols, rows           int
	scrollAcc            float32
	sub                  float32
	Scroll               termScroll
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
	Hover                term.Link
	HoverOn              bool
	hoverTarget          string
	hoverFound           core.LinkTargets
	hoverAlt             bool
	hintKey              string
	hintSince            time.Time
	hintX                int
	hintGone             bool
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
	Rerun                rerunState
	PastBento            pastBentoState
	Find                 findview.FindBar
	menu                 menus.Menu
	pictures             *pictureAsk
	picturesMenu         menus.Menu
	resizedAt            time.Time
	last                 uiview.Terminal
	dragEv               pointer.Event
	auto                 int
	autoLast             time.Time
	cursorCol, cursorRow int
	scrollback, scrolled int
	altScreen            bool
	blinkFrom            time.Time
}

func (v *TermPane) paneOf(st *TermTag) core.ID {
	for id, t := range v.Tags {
		if t == st {
			return id
		}
	}
	return ""
}

func (v *TermPane) State(id core.ID) *TermTag {
	t, ok := v.Tags[id]
	if !ok {
		t = &TermTag{}
		v.Tags[id] = t
	}
	return t
}

func (u *WindowView) TerminalFontSize() unit.Sp {
	if s := u.State().Settings.TerminalFontSize; s > 0 {
		return unit.Sp(s)
	}
	return theme.TextSizeMono
}

func (u *WindowView) DiffFontSize() unit.Sp {
	if s := u.State().Settings.DiffFontSize; s > 0 {
		return unit.Sp(s)
	}
	return u.TerminalFontSize()
}

func (u *WindowView) TerminalFont(gtx layout.Context, bold bool) font.Font {
	st := u.State().Settings
	return uiview.Blended(gtx, theme.MonoFont(st.TerminalFont, st.TerminalWeight, bold), u.TerminalFontSize(), u.TerminalModeNow() == theme.Dark, st.TerminalThickness)
}

func (v *TermPane) Measure(u *WindowView, gtx layout.Context) {
	size, family, weight := u.TerminalFontSize(), u.State().Settings.TerminalFont, u.State().Settings.TerminalWeight
	if v.CellW != 0 && v.size == size && v.family == family && v.weight == weight && v.metric == gtx.Metric {
		return
	}
	v.size, v.family, v.weight, v.metric = size, family, weight, gtx.Metric
	f := u.TerminalFont(gtx, false)
	v.CellW = u.CellWidth(gtx, f, size)
	v.CellH, v.Ascent = u.CellHeight(gtx, f, size)
	for _, st := range v.Tags {
		st.metricsSet = false
	}
}

func (v *TermPane) Layout(u *WindowView, gtx layout.Context, pane core.Pane, t uiview.Terminal) layout.Dimensions {
	v.sc = theme.TerminalOf(u.TerminalModeNow())
	if v.scheme != nil {
		v.sc = *v.scheme
	}
	kit.Fill(gtx, v.sc.BG)
	st := v.State(pane.ID)
	tag := &st.Tag
	size := gtx.Constraints.Max
	waking := wakeShown(t, pane)
	starting := !waking && startShown(t, pane, gtx.Now)
	if quiet := pane.Starting.Began.Add(uiview.StartQuietFor); !starting && uiview.StartActive(pane) && gtx.Now.Before(quiet) {
		u.WakeAt(quiet)
	}
	var typing uiview.Terminal
	if t != nil && !waking && (starting || stillGivesWay(t, pane)) {
		if starting {
			typing = t
		}
		t = nil
	}
	if t == nil {
		if typing != nil {
			if v.Refocus == pane.ID {
				v.Refocus = ""
				gtx.Execute(key.FocusCmd{Tag: tag})
			}
			for {
				if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press}); !ok {
					break
				}
				gtx.Execute(key.FocusCmd{Tag: tag})
			}
			v.handleInput(u, gtx, st, typing, 0, true)
		} else {
			for {
				if _, ok := gtx.Event(key.FocusFilter{Target: tag}); !ok {
					break
				}
			}
			v.grantKeys(u, gtx, st, pane)
		}
		if pane.StartError != "" {
			v.startErrorInput(u, gtx, st, pane)
		}
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
		kit.SemanticArea(gtx, "term:"+string(pane.ID))
		gtx.Constraints = layout.Exact(size)
		if pane.StartError != "" {
			return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.startErrorBar(u, gtx, st, pane)
			})
		}
		if pane.HeldCommand != "" {
			return v.heldCommand(u, gtx, st, pane)
		}
		if uiview.SandboxStateShown(pane) || starting {
			return u.SandboxState(gtx, pane)
		}
		return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No process running for this tab.").Layout)
	}
	full := size
	exitCode, exited := t.ExitCode()
	size.Y = max(size.Y-ExitBarHeight(gtx, t), 0)
	v.Measure(u, gtx)
	inset := gtx.Dp(theme.Pad)
	cols := max((size.X-2*inset)/v.CellW, 2)
	rows := max((size.Y-2*inset)/v.CellH, 1)
	if st.last != t {
		st.last, st.cols, st.rows, st.metricsSet = t, 0, 0, false
	}
	if cols != st.cols || rows != st.rows {
		if next := st.resizedAt.Add(resizeEvery); u.SplitDragging() && st.cols > 0 && gtx.Now.Before(next) {
			u.WakeAt(next)
		} else {
			st.cols, st.rows, st.resizedAt = cols, rows, gtx.Now
			_ = t.Resize(cols, rows)
		}
	}
	if !st.metricsSet {
		st.metricsSet = true
		t.SetMetrics(v.CellW, v.CellH, inset)
	}

	if v.Refocus == pane.ID {
		v.Refocus = ""
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
	u.TermWatch.Drew(t)
	if waking {
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: tag}); !ok {
				break
			}
		}
	} else {
		v.handleInput(u, gtx, st, t, inset, false)
	}
	v.scrollInput(gtx, st, t, size, inset)
	v.takeCopy(gtx, st, t)
	v.autoscroll(gtx, st, t, inset)
	v.findInput(u, gtx, st, t)
	if exited {
		v.exitInput(u, gtx, st, pane)
	}

	dims := st.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
		pointerShape(st, t).Add(gtx.Ops)
		kit.SemanticArea(gtx, "term:"+string(pane.ID))
		focused := gtx.Source.Focused(tag) && !v.WindowOut

		snap := t.Snapshot()
		if snap.CursorRow >= 0 && snap.ScrollOffset == 0 {
			y := inset + snap.CursorRow*v.CellH
			r := image.Rect(0, y-2*v.CellH, size.X, y+3*v.CellH).Intersect(image.Rectangle{Max: size})
			if !r.Empty() {
				cs := clip.Rect(r).Push(gtx.Ops)
				kit.SemanticArea(gtx, "term-input:"+string(pane.ID))
				cs.Pop()
			}
			g := image.Rect(0, inset+max(snap.CursorRow-askCursorRows, 0)*v.CellH, size.X, y+v.CellH).Intersect(image.Rectangle{Max: size})
			if !g.Empty() {
				cs := clip.Rect(g).Push(gtx.Ops)
				kit.SemanticArea(gtx, "term-cursor:"+string(pane.ID))
				cs.Pop()
			}
		}
		if snap.ScrollOffset == 0 || snap.Below == nil {
			st.sub = 0
		}
		st.scrollback, st.scrolled = snap.ScrollbackLines, snap.ScrollOffset
		st.altScreen = t.Modes().AltScreen
		if snap.CursorCol != st.cursorCol || snap.CursorRow != st.cursorRow || st.blinkFrom.IsZero() {
			st.cursorCol, st.cursorRow, st.blinkFrom = snap.CursorCol, snap.CursorRow, gtx.Now
		}
		if st.HoverOn && !hoverHolds(st, t, snap) {
			st.HoverOn, st.hoverLooked = false, false
		}
		if !st.hoverLooked && st.lastPosOK {
			v.refreshHover(u, st, t, st.hoverCmd, inset)
		}
		var hover *term.Link
		if st.HoverOn {
			hover = &st.Hover
		}
		func() {
			defer op.Offset(image.Pt(inset, inset)).Push(gtx.Ops).Pop()
			if sub := st.SubPx(); sub > 0 {
				defer clip.Rect{Min: image.Pt(-inset, 0), Max: image.Pt(size.X-inset, snap.Rows*v.CellH)}.Push(gtx.Ops).Pop()
				defer op.Offset(image.Pt(0, -sub)).Push(gtx.Ops).Pop()
			}
			v.drawGrid(u, gtx, snap, st, focused, st.blinkFrom, hover)
		}()
		if st.Find.Open {
			v.findTicks(gtx, st, size)
		}
		v.drawScroll(u, gtx, st, pane, snap, size, inset)
		if st.HoverOn {
			v.drawLinkPreview(u, gtx, st, size)
			v.drawLinkHint(u, gtx, st, size, inset)
		} else if !st.pressed {
			st.hintKey = ""
		}
		if at, ok := u.LinkPickPane(); ok && at == v.paneOf(st) {
			u.LayoutLinkPick(gtx, at, size, func(link term.Link, panel image.Point) image.Point {
				return v.linkAnchor(gtx, link, panel, size, inset, st.SubPx())
			})
		}
		if !st.Find.Open {
			switch ag, _ := u.State().AgentForPane(pane.ID); {
			case startToastShown(t, pane, gtx.Now):
				u.startToast(gtx, size, pane)
			case asleepToastShown(ag, pane):
				u.asleepToast(gtx, size, st, ag)
			}
		}
		var found image.Rectangle
		defer func() { st.Scroll.find = found }()
		if st.Find.Open {
			gtx := gtx
			gtx.Constraints = layout.Exact(size)
			layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				dims := v.layoutFind(u, gtx, st, pane)
				found = image.Rect(size.X-dims.Size.X, 0, size.X, dims.Size.Y)
				if pane.ID == u.CornerPane() {
					u.PingsTop = u.TermTop + dims.Size.Y
				}
				return dims
			})
		}
		return layout.Dimensions{Size: size}
	}, func() []menus.MenuItem { return u.TermMenu(gtx, st, t, pane) })
	v.layoutPictureAsk(u, gtx, st, tag, inset)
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

func ExitBarHeight(gtx layout.Context, t uiview.Terminal) int {
	if t == nil {
		return 0
	}
	if _, exited := t.ExitCode(); !exited {
		return 0
	}
	return gtx.Dp(theme.TabHeight)
}

func ExitSays(pane core.Pane, code int) (what string, failed bool) {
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
	}
	switch {
	case pane.Kind == core.PaneLogs:
		return "The logs ended: nothing of it is running", false
	case code == -1 && pane.Kind == core.PaneRun:
		return prog + " stopped", false
	case code == -1:
		return prog + " killed", false
	case code != 0:
		return fmt.Sprintf("%s exited with code %d", prog, code), true
	}
	return prog + " exited", false
}

func (v *TermPane) exitInput(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) {
	restart, second := st.restart.Clicked(gtx), st.closeTab.Clicked(gtx)
	switch {
	case pane.Kind == core.PaneConcierge && (restart || second):
		u.Sink().Push(core.RestartConcierge{Fresh: second && !restart})
		v.Refocus = pane.ID
	case restart:
		u.Sink().Push(core.RestartPane{PaneID: pane.ID})
	case second:
		u.Sink().Push(u.ClosePaneCmd(pane.ID))
	}
}

func (v *TermPane) exitBar(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, code int) layout.Dimensions {
	id, restartID, secondID, second := "exit:"+string(pane.ID), "btn:restart:"+string(pane.ID), "btn:close-pane:"+string(pane.ID), "Close"
	if pane.Kind == core.PaneConcierge {
		id, restartID, secondID, second = "concierge:exited", "btn:concierge-restart", "btn:concierge-fresh", "New Chat"
	}
	bar := func(content layout.Widget) layout.Dimensions {
		dims := kit.Hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, content)
		})
		kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, 1), theme.Border)
		return dims
	}
	if taskDone(pane, code) {
		return bar(func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, u.Area(id, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Done · finishing up…").Layout))
		})
	}
	what, failed := ExitSays(pane, code)
	ink := theme.TextDim
	if failed {
		ink = theme.Danger
	}
	return bar(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				lbl := u.Label(theme.FontUI, theme.TextSize, ink, what)
				lbl.MaxLines, lbl.Truncator = 1, "…"
				return u.Area(id, lbl.Layout)(gtx)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &st.restart, restartID, "Restart  ↩", true)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &st.closeTab, secondID, second, false)
			}),
		)
	})
}

func (v *TermPane) startErrorInput(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) {
	retry := st.restart.Clicked(gtx)
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &st.Tag, Name: key.NameReturn})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			retry = true
		}
	}
	if retry {
		u.Sink().Push(core.RestartPane{PaneID: pane.ID})
	}
	if st.closeTab.Clicked(gtx) {
		u.Sink().Push(u.ClosePaneCmd(pane.ID))
	}
	if st.fix.Clicked(gtx) {
		sp, _, _, ok := u.State().Pane(pane.ID)
		switch {
		case !ok:
		case pane.StartErrorConversation:
			u.Sink().Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Fresh: true})
		case pane.StartErrorFile != "":
			u.OpenInBento(filepath.Join(sp.Path, pane.StartErrorFile), 0)
		default:
			u.OpenSpaceSettings(sp)
		}
	}
}

func (v *TermPane) startErrorBar(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) layout.Dimensions {
	fixLabel := "Space Settings…"
	switch {
	case pane.StartErrorConversation:
		fixLabel = "New Conversation"
	case pane.StartErrorFile != "":
		fixLabel = "Open in Editor"
	}
	return kit.Hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.WarningTriangle(gtx, gtx.Dp(14))
				}),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, u.Area("start-error:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Agent not started: "+pane.StartError).Layout)),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &st.fix, "btn:start-fix:"+string(pane.ID), fixLabel, false)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &st.restart, "btn:retry:"+string(pane.ID), "Retry  ↩", true)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &st.closeTab, "btn:close-pane:"+string(pane.ID), "Close", false)
				}),
			)
		})
	})
}

func (u *WindowView) TermMenu(gtx layout.Context, st *TermTag, t uiview.Terminal, pane core.Pane) []menus.MenuItem {
	_, hasSel := t.SelectionText()
	items := []menus.MenuItem{
		{Id: "term-paste", Label: "Paste", Hint: u.Hint(keymap.TerminalPaste), Of: keymap.TerminalPaste, Action: func() { u.Term.requestPaste(gtx, st) }},
		{Id: "term-copy", Label: "Copy", Hint: u.Hint(keymap.TerminalCopy), Of: keymap.TerminalCopy, Disabled: !hasSel && !t.Modes().MouseReport, Action: func() { u.Term.copyOrAsk(gtx, st, t) }},
		{Id: "term-select-all", Label: "Select All", Hint: u.Hint(keymap.TerminalSelAll), Of: keymap.TerminalSelAll, Action: t.SelectAll},
		menus.Separator(),
		u.Term.scrollMenu(u, st, t),
		{Id: "term-clear", Label: "Clear Buffer", Hint: u.Hint(keymap.TerminalClear), Of: keymap.TerminalClear, Action: func() { t.ClearScreen() }},
		{Id: "term-reset", Label: "Reset Terminal", Action: t.Reset},
		menus.Separator(),
		{Id: "term-zoom-in", Label: "Increase Font Size", Hint: u.Hint(keymap.TerminalZoomIn), Of: keymap.TerminalZoomIn, Action: func() { u.ZoomTerminal(1) }},
		{Id: "term-zoom-out", Label: "Decrease Font Size", Hint: u.Hint(keymap.TerminalZoomOut), Of: keymap.TerminalZoomOut, Action: func() { u.ZoomTerminal(-1) }},
		{Id: "term-zoom-reset", Label: "Reset Font Size", Hint: u.Hint(keymap.TerminalZoomReset), Of: keymap.TerminalZoomReset, Disabled: u.State().Settings.TerminalFontSize == 0, Action: func() { u.ZoomTerminal(0) }},
		menus.Separator(),
	}
	items = append(u.Term.linkMenu(u, gtx, st, pane), items...)
	if ag, ok := u.State().AgentForPane(pane.ID); ok && pane.Kind == core.PaneAgent {
		items = append(items, u.AgentGroup(ag, AgentAt{info: func() { u.OpenAgentInfo(pane.ID) }})...)
	} else if pane.Kind != core.PaneConcierge {
		items = append(items, menus.MenuItem{Id: "rename-tab", Label: "Rename", Hint: u.Hint(keymap.RenameTab), Of: keymap.RenameTab, Action: func() {
			if tab, ok := u.State().TabOfPane(pane.ID); ok {
				u.StartRename(uiview.RenameTab, tab.ID, tab.Title)
			}
		}})
	}
	return append(items, u.PaneMenu(pane)...)
}

func (v *TermPane) linkMenu(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) []menus.MenuItem {
	link, kind := st.menuLink, st.menuKind
	if link == "" {
		return nil
	}
	open, copyLabel, copied := "Open Link", "Copy Link Address", link
	run := func() { u.Sink().Push(core.OpenLink{PaneID: pane.ID, Target: link, Kind: kind}) }
	var extra []menus.MenuItem
	switch kind {
	case core.LinkPath:
		open, copyLabel = "Open File", "Copy Path"
		cells := st.menuCells
		run = func() { v.openPathLink(u, st, pane.ID, link, cells, false) }
		found := st.menuFound
		switch n := len(found.Targets); {
		case n > 1:
			open = "Open File…"
			if found.Targets[0].Dir {
				open = "Show in Files…"
				break
			}
			extra = []menus.MenuItem{{Id: "term-link-system", Label: "Open in Default App…", Hint: keymap.Spell("⌥⌘Click"), Action: func() {
				v.openPathLink(u, st, pane.ID, link, cells, true)
			}}}
		case n == 1:
			t := found.Targets[0]
			if copied = t.Path; t.WorktreeID == "" || copied == "" {
				copied = t.Full
			}
			system := func() {
				u.Sink().Push(core.OpenLink{PaneID: pane.ID, Target: t.Full, Kind: core.LinkPath, System: true})
			}
			if !t.Dir {
				extra = []menus.MenuItem{{Id: "term-link-system", Label: "Open in Default App", Hint: keymap.Spell("⌥⌘Click"), Action: system}}
				break
			}
			open = "Open in Finder"
			finder := menus.MenuItem{Id: "term-link-finder", Label: "Open in Finder", Hint: keymap.Spell("⌥⌘Click"), Action: system}
			if wt, ok := u.WorktreeByID(t.WorktreeID); ok {
				open = "Show in Files"
				if t.Path == "" && wt.ID != u.State().ActiveWorktreeID {
					open = "Go to Worktree"
				}
				extra = []menus.MenuItem{u.ShellHereItem(wt, t.Path), finder}
			}
		}
	case core.LinkHost:
		copyLabel = "Copy Address"
	}
	items := []menus.MenuItem{{Id: "term-link-open", Label: open, Hint: keymap.Spell("⌘Click"), Action: run}}
	if ref, ok := core.IssueRefOf(link); ok && kind != core.LinkPath {
		items = append([]menus.MenuItem{
			{Id: "term-link-start", Label: "Start Work on This…", Hint: ref, Action: func() { u.StartWorkFrom(link) }},
			{Id: "term-link-bento", Label: "Open in bento", Hint: u.Hint(keymap.OpenLink), Of: keymap.OpenLink, Action: func() { u.Sink().Push(core.OpenGitHubLink{Link: link}) }},
			menus.Separator(),
		}, items...)
	}
	items = append(items, extra...)
	return append(items,
		menus.MenuItem{Id: "term-link-copy", Label: copyLabel, Action: func() { uiview.CopyText(gtx, copied) }},
		menus.Separator(),
	)
}

func (v *TermPane) copySelection(gtx layout.Context, t uiview.Terminal) bool {
	text, ok := t.SelectionText()
	if !ok || text == "" {
		return false
	}
	uiview.CopyText(gtx, text)
	return true
}

func (v *TermPane) copyOrAsk(gtx layout.Context, st *TermTag, t uiview.Terminal) {
	if v.copySelection(gtx, t) || !t.Modes().MouseReport {
		return
	}
	st.touched = gtx.Now
	_, _ = t.SendKey(key.Event{Name: "C", Modifiers: key.ModCommand, State: key.Press}, "")
}

func (v *TermPane) requestPaste(gtx layout.Context, st *TermTag) {
	st.pasteWait = true
	gtx.Execute(clipboard.ReadCmd{Tag: &st.Tag})
}

func (v *TermPane) runAction(u *WindowView, gtx layout.Context, st *TermTag, t uiview.Terminal, a keymap.Action) bool {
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
		if v.rerun(u, gtx, st, t) {
			break
		}
		if v.pastBentoPress(u, v.paneOf(st)) {
			break
		}
		if st.LineTyped && u.PromptInFront(v.paneOf(st)) {
			return false
		}
		if !u.BarPrimary(v.paneOf(st)) && v.paneOf(st) == u.State().InFront() {
			u.Overview.Deck.done(u, &u.Overview)
		}
	case keymap.PromptKeys:
		if u.OverviewInside() {
			u.RunAction(gtx, keymap.OverviewOpenTab, analytics.Shortcut)
			break
		}
		u.askTakeKeys(gtx, v.paneOf(st))
	case keymap.TerminalPageUp, keymap.TerminalPageDown, keymap.TerminalToTop, keymap.TerminalToBottom:
		v.scrollAction(st, t, a)
	case keymap.TerminalZoomIn:
		u.ZoomTerminal(1)
	case keymap.TerminalZoomOut:
		u.ZoomTerminal(-1)
	case keymap.TerminalZoomReset:
		u.ZoomTerminal(0)
	case keymap.SendPrefix:
		uiview.SendPrefixTo(u.Km(), t)
	case keymap.Prefix:
		return false
	default:
		u.RunAction(gtx, a, analytics.Shortcut)
	}
	return true
}

func (v *TermPane) prefixScopes(u *WindowView, st *TermTag) []keymap.Scope {
	if v.paneOf(st) == u.State().InFront() && u.State().InFront() != "" {
		return []keymap.Scope{keymap.Terminal, keymap.Overview}
	}
	return v.keyScopes(u, st)
}

func (v *TermPane) keyScopes(u *WindowView, st *TermTag) []keymap.Scope {
	if v.paneOf(st) == core.CallerConcierge || u.OverviewInside() {
		return []keymap.Scope{keymap.Terminal}
	}
	if view, _, card, ok := u.ShipTabView(); ok && view == core.ShipViewTerminal && card.Caller == v.paneOf(st) {
		return []keymap.Scope{keymap.Terminal, keymap.Pane, keymap.Ship}
	}
	return []keymap.Scope{keymap.Terminal, keymap.Pane}
}

func (v *TermPane) handleInput(u *WindowView, gtx layout.Context, st *TermTag, t uiview.Terminal, inset int, keysOnly bool) {
	tag := &st.Tag
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper | key.ModCommand
	flush := func() {
		if st.held != "" {
			t.ClearSelection()
			_ = t.Write([]byte(st.held))
			st.held = ""
			v.typedAtPrompt(u, st)
			v.inputLine(u, st, true)
		}
	}
	defer func() {
		if st.held == "" {
			return
		}
		if gtx.Now.Sub(st.heldAt) >= kit.HeldWait {
			flush()
			return
		}
		gtx.Execute(op.InvalidateCmd{At: st.heldAt.Add(kit.HeldWait)})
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
				u.PaneTookFocus(v.paneOf(st))
			}
		case transfer.DataEvent:
			if !st.pasteWait {
				continue
			}
			st.pasteWait = false
			if u.ContinueHolds(v.paneOf(st)) {
				continue
			}
			r := e.Open()
			b, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				continue
			}
			text := string(b)
			typeText := func() {
				_ = t.Paste(text)
				v.typedAtPrompt(u, st)
				v.inputLine(u, st, true)
				u.Overview.sentToPane(u, v.paneOf(st), key.Event{}, text)
			}
			switch {
			case !u.HasSandboxSource():
				if text != "" {
					typeText()
				}
			case text == "" || core.NamesPictures(text):
				u.SandboxPaste(v.paneOf(st), text, false, v.askPictures(st), typeText)
			default:
				typeText()
			}
		case key.EditEvent:
			st.touched = gtx.Now
			st.hintGone = true
			if u.EatPrefixText() {
				continue
			}
			if u.ContinueHolds(v.paneOf(st)) {
				continue
			}
			if !u.Overview.textPasses(u, v.paneOf(st), e.Text) {
				continue
			}
			st.blinkFrom = gtx.Now
			u.SetHandsAt(gtx.Now)
			st.held, st.heldAt = e.Text, gtx.Now
			if isASCII(e.Text) {
				flush()
			}
			u.Overview.sentToPane(u, v.paneOf(st), key.Event{}, e.Text)
		case key.Event:
			u.SetHandsAt(gtx.Now)
			u.SetKeyRepeat(e.Repeat)
			if e.State == key.Press && !e.Repeat {
				u.SetKeyAnswered("")
			}
			if e.Repeat && u.KeyAnswered() != "" && e.Name == u.KeyAnswered() {
				continue
			}
			if e.Name == key.NameCommand {
				v.refreshHover(u, st, t, e.State == key.Press, inset)
			}
			if e.Name == key.NameAlt {
				st.hoverAlt = e.State == key.Press
			}
			if e.State == key.Press && !modifierKey(e.Name) {
				st.hintGone = true
			}
			if e.State == key.Press {
				st.blinkFrom, st.touched = gtx.Now, gtx.Now
			}
			if !u.Overview.keyPasses(u, v.paneOf(st), e) {
				continue
			}
			if u.PrefixRelease(e) {
				continue
			}
			if u.Modal() == "" && u.PrefixKey(gtx, e, v.prefixScopes(u, st), func(a keymap.Action) {
				v.runAction(u, gtx, st, t, a)
			}) {
				continue
			}
			if u.ArmPrefix(gtx, e) {
				continue
			}
			if code, exited := t.ExitCode(); exited && e.State == key.Press && e.Name == key.NameReturn && e.Modifiers == 0 {
				if v.paneOf(st) == core.CallerConcierge {
					u.Sink().Push(core.RestartConcierge{})
					continue
				}
				if _, _, pane, ok := u.State().Pane(v.paneOf(st)); ok && !taskDone(pane, code) {
					u.Sink().Push(core.RestartPane{PaneID: pane.ID})
				}
				continue
			}
			if e.State == key.Press && e.Name == key.NameEscape && e.Modifiers == 0 {
				if u.Modal() != "" || len(u.OpenMenus()) > 0 && u.AnyMenuOpen() || u.RowPanelOpen() {
					u.Escape()
					continue
				}
			}
			if e.Name == key.NameEscape && e.Modifiers == 0 && u.State().Settings.BlockAgentEscape {
				id := v.paneOf(st)
				_, _, pane, ok := u.State().Pane(id)
				if id == core.CallerConcierge || ok && pane.Kind == core.PaneAgent {
					if e.State == key.Press {
						t.ClearSelection()
					}
					continue
				}
			}
			if e.State == key.Press && u.OverviewInside() && v.paneOf(st) == u.State().InFront() && u.Km().Chord(keymap.ShipSendBack).Matches(e) {
				if f := u.Overview.Cur; u.askIsItsTerminal(f) && f.Card.Open() {
					u.Overview.Decide(u, gtx, true)
					continue
				}
			}
			held := u.ContinueHolds(v.paneOf(st))
			if a, ok := u.PaneMatch(e, v.keyScopes(u, st)...); ok && !u.Km().LeftToTerminal(a) {
				if !v.runAction(u, gtx, st, t, a) && !held {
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
				v.typedAtPrompt(u, st)
				continue
			}
			if skipKey(e) {
				continue
			}
			if v.pasteInSandbox(u, st, e) {
				continue
			}
			_, typed := keymap.FromEvent(e)
			if typed {
				t.ClearSelection()
			}
			if sent, _ := t.SendKey(e, ""); sent && typed {
				v.typedAtPrompt(u, st)
				if e.State == key.Press && (e.Name == key.NameReturn && e.Modifiers == 0 || isInterrupt(e)) {
					if e.Name == key.NameReturn && st.LineTyped {
						v.wroteToCaller(u, gtx, st)
					}
					v.inputLine(u, st, false)
				}
			}
			u.Overview.sentToPane(u, v.paneOf(st), e, "")
			if isInterrupt(e) {
				id := v.paneOf(st)
				if _, _, pane, ok := u.State().Pane(id); ok && pane.AgentID != "" {
					u.Sink().Push(core.AgentInterrupted{AgentID: pane.AgentID})
				}
				if card, ok := u.State().CardOf(id); ok && card.Open() && id == core.CallerConcierge {
					u.Sink().Push(core.InterruptCaller{Caller: id, At: gtx.Now})
				}
			}
		case pointer.Event:
			if u.Modal() != "" {
				continue
			}
			onBar := e.Kind != pointer.Scroll && !st.pressed && !st.reporting && st.Scroll.holds(e.Position)
			if e.Kind == pointer.Scroll || e.Kind == pointer.Press {
				st.hintGone = true
			}
			if e.Kind != pointer.Scroll {
				st.shiftHeld = e.Modifiers.Contain(key.ModShift)
				st.hoverAlt = e.Modifiers.Contain(key.ModAlt)
				st.onBar = onBar && e.Kind != pointer.Leave
				st.lastPos, st.lastPosOK = e.Position, e.Kind != pointer.Leave && !onBar
				v.refreshHover(u, st, t, e.Modifiers.Contain(keymap.Shortcut()), inset)
			}
			if onBar && e.Kind == pointer.Press {
				continue
			}
			switch e.Kind {
			case pointer.Press:
				st.touched = gtx.Now
				gtx.Execute(key.FocusCmd{Tag: tag})
				if !u.OverviewInside() {
					u.SetFocusArea(uiview.AreaPane)
				}
				u.PaneTookFocus(v.paneOf(st))
				if v.paneOf(st) == core.CallerConcierge {
					u.SetFocusArea(uiview.AreaConcierge)
					u.SetLastToolWindow(uiview.TwConcierge)
				}
				if !e.Buttons.Contain(pointer.ButtonPrimary) {
					m := v.mouseEvent(term.MousePress, e, inset)
					st.menuLink, st.menuKind, st.menuCells, _ = v.linkAt(u, st, t, m.Col, m.Row)
					st.menuFound = core.LinkTargets{}
					if st.menuKind == core.LinkPath {
						st.menuFound, _ = u.PathTargets(v.paneOf(st), st.menuLink)
					}
					break
				}
				if e.Modifiers.Contain(keymap.Shortcut()) {
					m := v.mouseEvent(term.MousePress, e, inset)
					if target, kind, cells, ok := v.linkAt(u, st, t, m.Col, m.Row); ok {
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
					case int(y) >= st.rows*v.CellH:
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
						wt, pull := u.PullNewWorktree(pane, st.link)
						switch {
						case pull && !st.linkAlt:
							u.Sink().Push(core.OpenWorktree{ID: wt.ID})
							u.OpenCreatePR(wt)
						case st.linkKind == core.LinkPath:
							v.openPathLink(u, st, pane, st.link, st.linkCells, st.linkAlt)
						default:
							u.Sink().Push(core.OpenLink{PaneID: pane, Target: st.link, Kind: st.linkKind, System: st.linkAlt && !pull})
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
					if !u.State().Settings.NoCopyOnSelect {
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
				lines := int(st.scrollAcc) / v.CellH
				if lines != 0 {
					st.hoverLooked = false
					st.scrollAcc -= float32(lines * v.CellH)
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

func (v *TermPane) onPressedLink(st *TermTag, e pointer.Event, inset int) bool {
	x, y := e.Position.X-float32(inset), e.Position.Y-float32(inset)
	if x < 0 || y < 0 || int(x) >= st.cols*v.CellW || int(y) >= st.rows*v.CellH {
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

func (v *TermPane) takeCopy(gtx layout.Context, st *TermTag, t uiview.Terminal) {
	text, ok := t.TakeCopied()
	if !ok || text == "" || st.touched.IsZero() || gtx.Now.Sub(st.touched) > copyGrace {
		return
	}
	uiview.CopyText(gtx, text)
}

func (v *TermPane) autoscroll(gtx layout.Context, st *TermTag, t uiview.Terminal, inset int) {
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
			dist = y - float64(st.rows*v.CellH)
		}
		step := 1 + min(int(dist)/max(v.CellH, 1), 7)
		st.sub = 0
		t.Scroll(st.auto * step)
		t.Mouse(v.mouseEvent(term.MouseDrag, st.dragEv, inset))
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(tick)})
}

func pointerShape(st *TermTag, t uiview.Terminal) pointer.Cursor {
	switch {
	case st.onBar:
		return pointer.CursorDefault
	case st.HoverOn && st.hoverCmd:
		return pointer.CursorPointer
	case t.Modes().MouseReport && !st.shiftHeld:
		return pointer.CursorDefault
	}
	return pointer.CursorText
}

func (v *TermPane) linkAt(u *WindowView, st *TermTag, t uiview.Terminal, col, row int) (target string, kind core.LinkKind, cells term.Link, ok bool) {
	if uri := t.LinkAt(col, row); uri != "" {
		cells, _ = term.FindHyperlink(t.LinkAt, st.cols, st.rows, col, row)
		return uri, core.LinkOSC8, cells, true
	}
	snap := t.Snapshot()
	l, ok, cut, cutOK := term.FindLinks(snap, col, row)
	if cutOK {
		if l, _, ok := v.cutPathLink(u, st, cut); ok && l.Contains(col, row) {
			return l.Text, core.LinkPath, l, true
		}
	}
	if !ok {
		if l, ok = v.word(u, snap, col, row); !ok {
			return "", 0, term.Link{}, false
		}
	}
	kind = core.LinkURL
	switch l.Kind {
	case term.LinkPath:
		if l, target, _, ok = v.textPathLink(u, st, snap, l, true); !ok {
			return "", 0, term.Link{}, false
		}
		return target, core.LinkPath, l, true
	case term.LinkHost:
		kind = core.LinkHost
	}
	return l.Text, kind, l, true
}

func (v *TermPane) cutPathLink(u *WindowView, st *TermTag, cut term.Link) (term.Link, core.LinkTargets, bool) {
	if !u.HasLinkSource() {
		return cut, core.LinkTargets{}, false
	}
	l, found, ok := v.pathLink(u, st, cut)
	return l, found, ok && found.Whole
}

func (v *TermPane) word(u *WindowView, snap term.Snapshot, col, row int) (term.Link, bool) {
	if !u.HasLinkSource() {
		return term.Link{}, false
	}
	return term.FindWord(snap, col, row)
}

func (v *TermPane) refreshHover(u *WindowView, st *TermTag, t uiview.Terminal, cmd bool, inset int) {
	u.SetLinksPending(false)
	v.findHover(u, st, t, cmd, inset)
	if u.LinksPending() {
		st.hoverLooked, st.hoverText, st.hoverMiss = false, "", ""
		u.WakeAt(time.Now().Add(linkTargetsRetry))
	}
}

func (v *TermPane) findHover(u *WindowView, st *TermTag, t uiview.Terminal, cmd bool, inset int) {
	st.hoverCmd = cmd
	if !st.lastPosOK || st.pressed || st.reporting {
		st.HoverOn, st.hoverLooked = false, false
		return
	}
	col, row := v.cellAt(st, st.lastPos, inset)
	cell := image.Pt(col, row)
	if st.hoverLooked && cell == st.hoverCell && !st.HoverOn {
		return
	}
	same := st.HoverOn && st.Hover.Contains(col, row)
	st.hoverCell, st.hoverLooked = cell, true
	st.HoverOn = false
	miss := st.hoverMiss
	st.hoverMiss = ""
	if l, ok := term.FindHyperlink(t.LinkAt, st.cols, st.rows, col, row); ok {
		st.Hover, st.hoverText, st.hoverTarget, st.HoverOn = l, "", l.Text, true
		st.hoverFound = core.LinkTargets{}
		return
	}
	snap := t.Snapshot()
	l, ok, cut, cutOK := term.FindLinks(snap, col, row)
	if cutOK {
		if same && st.hoverText == cut.Text {
			st.HoverOn = true
			return
		}
		if l, found, ok := v.cutPathLink(u, st, cut); ok && l.Contains(col, row) {
			st.Hover, st.HoverOn = l, true
			st.hoverText, st.hoverTarget = cut.Text, u.LinkPreview(found)
			st.hoverFound = found
			return
		}
	}
	if !ok {
		if l, ok = v.word(u, snap, col, row); !ok {
			return
		}
	}
	if l.Kind == term.LinkPath {
		if same && st.hoverText == l.Text {
			st.HoverOn = true
			return
		}
		whole := l.Text
		unrooted := term.Unrooted(whole)
		l, target, found, ok := v.textPathLink(u, st, snap, l, !unrooted || miss != whole)
		if !ok && unrooted {
			st.hoverMiss = whole
		}
		if !ok || !l.Contains(col, row) {
			return
		}
		st.Hover, st.HoverOn = l, true
		st.hoverText, st.hoverTarget = whole, target
		st.hoverFound = found
		if len(found.Targets) > 0 {
			st.hoverTarget = u.LinkPreview(found)
		}
		return
	}
	st.Hover, st.HoverOn = l, true
	st.hoverFound = core.LinkTargets{}
	switch l.Kind {
	case term.LinkHost:
		st.hoverText, st.hoverTarget = "", term.HostURL(l.Text)
	default:
		st.hoverText, st.hoverTarget = "", l.Text
	}
}

func hoverHolds(st *TermTag, t uiview.Terminal, snap term.Snapshot) bool {
	if st.Hover.Kind == term.LinkHyperlink {
		return t.LinkAt(st.hoverCell.X, st.hoverCell.Y) == st.hoverTarget
	}
	return st.Hover.Shows(snap)
}

func (v *TermPane) cellAt(st *TermTag, pos f32.Point, inset int) (col, row int) {
	col = max(int(pos.X-float32(inset))/v.CellW, 0)
	row = max((int(pos.Y-float32(inset))+st.SubPx())/v.CellH, 0)
	if st.cols > 0 {
		col = min(col, st.cols-1)
	}
	if st.rows > 0 {
		row = min(row, st.rows-1)
	}
	return col, row
}

func (v *TermPane) underlineLink(gtx layout.Context, snap term.Snapshot, l term.Link) {
	for _, span := range l.Spans {
		if span.Row < 0 || span.Row >= snap.Rows {
			continue
		}
		y := span.Row * v.CellH
		for c := max(span.StartCol, 0); c <= min(span.EndCol, snap.Cols-1); c++ {
			fg, _ := uiview.CellColours(snap.At(c, span.Row), v.sc)
			kit.FillRectAt(gtx, image.Rect(c*v.CellW, y+v.CellH-1, (c+1)*v.CellW, y+v.CellH), fg)
		}
	}
}

func (v *TermPane) drawLinkPreview(u *WindowView, gtx layout.Context, st *TermTag, size image.Point) {
	pad := gtx.Dp(theme.PadSmall)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-2*pad, 0), size.Y)}
	macro := op.Record(gtx.Ops)
	dims := layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			kit.FillRoundRectAt(gtx, r, theme.Popup, gtx.Dp(theme.Radius))
			u.Strokes.Rrect(gtx, r, gtx.Dp(theme.Radius), 1, theme.Border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				text := st.hoverTarget
				if wt, ok := u.PullNewWorktree(v.paneOf(st), st.hoverTarget); ok {
					text = "Create Pull Request for " + wt.Branch + " in bento"
				}
				lbl := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
				lbl.MaxLines = 1
				lbl.Truncator = "…"
				return lbl.Layout(gtx)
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
	kit.Labelled("term:link:"+st.hoverTarget, func(gtx layout.Context) layout.Dimensions {
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func reportsMouse(t uiview.Terminal, e pointer.Event) bool {
	return t.Modes().MouseReport && !e.Modifiers.Contain(key.ModShift)
}

func (v *TermPane) mouseReport(kind term.MouseKind, button term.MouseButton, e pointer.Event, inset int) term.MouseReport {
	return term.MouseReport{
		Kind:   kind,
		Button: button,
		X:      float64(e.Position.X) - float64(inset),
		Y:      float64(e.Position.Y) - float64(inset),
		Ctrl:   e.Modifiers.Contain(key.ModCtrl),
		Alt:    e.Modifiers.Contain(key.ModAlt),
	}
}

func (v *TermPane) mouseEvent(kind term.MouseKind, e pointer.Event, inset int) term.MouseEvent {
	st := v.stateOfEvent(e)
	x := float64(e.Position.X) - float64(inset)
	y := float64(e.Position.Y) - float64(inset)
	if st != nil {
		y += float64(st.SubPx())
	}
	col, row := max(int(x)/v.CellW, 0), max(int(y)/v.CellH, 0)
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

func (v *TermPane) stateOfEvent(e pointer.Event) *TermTag {
	for _, st := range v.Tags {
		if st.pressed {
			return st
		}
	}
	for _, st := range v.Tags {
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

func (v *TermPane) drawGrid(u *WindowView, gtx layout.Context, snap term.Snapshot, st *TermTag, focused bool, blinkFrom time.Time, hover *term.Link) {
	var find *findview.Finder
	if st.Find.Open {
		find = st.Find.Finder
	}
	v.drawRows(u, gtx, snap, &st.Drawn, find, &st.found, st.SubPx() > 0)
	v.drawOverRows(u, gtx, snap, focused, blinkFrom, hover)
}

func (v *TermPane) drawRow(u *WindowView, gtx layout.Context, cells []term.Cell, y int, marks []TermMark) {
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
		for col < len(cells) && SameStyle(cells[col], c) && markAt(marks, col) == mark {
			cell := cells[col]
			if !cell.Continuation {
				if b, ok := BlockElement(cell.Text); ok {
					v.blocks = append(v.blocks, blockCell{col: col, block: b})
					v.run.WriteByte(' ')
					v.runCols = append(v.runCols, col)
				} else if b, ok := BoxLine(cell.Text); ok {
					v.boxes = append(v.boxes, boxCell{col: col, box: b})
					v.run.WriteByte(' ')
					v.runCols = append(v.runCols, col)
				} else if dots, ok := BrailleDots(cell.Text); ok {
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
		fg, bg := uiview.CellColours(c, v.sc)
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
			kit.FillRectAt(gtx, image.Rect(start*v.CellW, y, col*v.CellW, y+v.CellH), bg)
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
		v.drawRun(u, gtx, u.TerminalFont(gtx, c.Bold), fg, text, y)
		if c.Underline {
			kit.FillRectAt(gtx, image.Rect(start*v.CellW, y+v.CellH-1, col*v.CellW, y+v.CellH), fg)
		}
	}
	for _, m := range marks {
		if m.Current {
			findview.FrameRect(gtx, image.Rect(m.C0*v.CellW, y, m.C1*v.CellW, y+v.CellH), v.sc.FG)
		}
	}
}

func (v *TermPane) drawOverRows(u *WindowView, gtx layout.Context, snap term.Snapshot, focused bool, blinkFrom time.Time, hover *term.Link) {
	if hover != nil {
		v.underlineLink(gtx, snap, *hover)
	}
	if snap.CursorVisible {
		r := image.Rect(snap.CursorCol*v.CellW, snap.CursorRow*v.CellH, (snap.CursorCol+1)*v.CellW, (snap.CursorRow+1)*v.CellH)
		if focused && !u.ReduceMotion() && !uiview.Blink(gtx, blinkFrom) {
		} else if focused {
			kit.FillRectAt(gtx, r, v.sc.Cursor)
			c := snap.At(snap.CursorCol, snap.CursorRow)
			if dots, ok := BrailleDots(c.Text); ok {
				v.drawBraille(gtx, brailleCell{col: snap.CursorCol, dots: dots}, r.Min.Y, v.sc.BG)
			} else if b, ok := BoxLine(c.Text); ok {
				v.drawBox(gtx, boxCell{col: snap.CursorCol, box: b}, r.Min.Y, v.sc.BG)
			} else if c.Text != "" {
				v.runCols = v.runCols[:0]
				for range c.Text {
					v.runCols = append(v.runCols, snap.CursorCol)
				}
				v.drawRun(u, gtx, u.TerminalFont(gtx, c.Bold), v.sc.BG, c.Text, r.Min.Y)
			}
		} else {
			u.Strokes.Rrect(gtx, r, gtx.Dp(0), 1, v.sc.Cursor)
		}
	}
}

func (v *TermPane) drawRun(u *WindowView, gtx layout.Context, f font.Font, fg color.NRGBA, s string, y int) {
	v.glyphRun.Draw(gtx, u.Th.Shaper, f, v.size, fg, s, v.runCols, v.CellW, 0, u.StemTable(gtx, f, v.size), image.Pt(0, y+v.Ascent))
}

func SameStyle(a, b term.Cell) bool {
	return a.FG == b.FG && a.BG == b.BG && a.Bold == b.Bold && a.Faint == b.Faint && a.Italic == b.Italic && a.Underline == b.Underline && a.Inverse == b.Inverse && a.Selected == b.Selected
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' {
			return false
		}
	}
	return true
}

func (v *TermPane) pasteInSandbox(u *WindowView, st *TermTag, e key.Event) bool {
	if e.State != key.Press || e.Modifiers != key.ModCtrl || (e.Name != "V" && e.Name != "v") || !u.HasSandboxSource() {
		return false
	}
	_, _, pane, ok := u.State().Pane(v.paneOf(st))
	if !ok || pane.Sandbox.Phase != core.PhaseRunning || pane.Sandbox.Unsandboxed {
		return false
	}
	u.SandboxPaste(pane.ID, "", true, v.askPictures(st), func() {})
	return true
}

type pictureAsk struct {
	ask    core.PictureAsk
	choose func(int)
	opened bool
}

func (v *TermPane) askPictures(st *TermTag) func(core.PictureAsk, func(int)) {
	return func(ask core.PictureAsk, choose func(int)) {
		st.pictures = &pictureAsk{ask: ask, choose: choose}
	}
}

const pictureMenuWidth unit.Dp = 380

func (v *TermPane) layoutPictureAsk(u *WindowView, gtx layout.Context, st *TermTag, tag event.Tag, inset int) {
	p := st.pictures
	if p == nil {
		return
	}
	m := &st.picturesMenu
	m.Numbered, m.Area.AbsolutePosition, m.Width = true, true, pictureMenuWidth
	defer op.Offset(image.Pt(inset+st.cursorCol*v.CellW, inset+st.cursorRow*v.CellH)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(max(v.CellW, 1), max(v.CellH, 1)))
	if !p.opened {
		p.opened = true
		m.OpenByKey(gtx, u.MenusOf(), tag)
	}
	m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}, func() []menus.MenuItem { return menus.PictureRows(p.ask, p.choose) })
	if !m.Area.Active() {
		gtx.Execute(key.FocusCmd{Tag: tag})
		st.pictures = nil
	}
}

func (u *WindowView) LayoutTerminalIn(gtx layout.Context, id core.ID, t uiview.Terminal, sc theme.TerminalScheme) layout.Dimensions {
	u.Term.scheme = &sc
	defer func() { u.Term.scheme = nil }()
	return u.Term.Layout(u, gtx, core.Pane{ID: id, Kind: core.PaneShell}, t)
}

func (u *WindowView) SetTerminalWords(words []string) { u.TermWords = words }

func (u *WindowView) TerminalCell(gtx layout.Context) (cell image.Point, inset int) {
	u.Term.Measure(u, gtx)
	return image.Pt(u.Term.CellW, u.Term.CellH), gtx.Dp(theme.Pad)
}

const linkTargetsRetry = 40 * time.Millisecond

func (v *TermPane) pathLink(u *WindowView, st *TermTag, l term.Link) (term.Link, core.LinkTargets, bool) {
	found, have := u.PathTargets(v.paneOf(st), l.Text)
	if !have {
		return l, found, true
	}
	if len(found.Targets) == 0 {
		return l, found, false
	}
	return withoutSentenceEnd(l, l.Text, found), found, true
}

func withoutSentenceEnd(l term.Link, asked string, found core.LinkTargets) term.Link {
	cut, n := len(asked)-len(found.Text), len(l.Spans)
	if cut <= 0 || n == 0 || !strings.HasPrefix(asked, found.Text) || l.Spans[n-1].EndCol-cut < l.Spans[n-1].StartCol {
		return l
	}
	l.Text, l.Spans = l.Text[:len(l.Text)-cut], slices.Clone(l.Spans)
	l.Spans[n-1].EndCol -= cut
	return l
}

func (v *TermPane) placedLink(u *WindowView, st *TermTag, snap term.Snapshot, l term.Link) (link term.Link, target string, found core.LinkTargets, ok bool) {
	if !u.HasLinkSource() {
		return l, "", core.LinkTargets{}, false
	}
	pane := v.paneOf(st)
	_, elided := term.ElidedSuffix(l.Text)
	name := !elided && !strings.Contains(l.Text, "/")
	for _, full := range term.Completions(snap, l) {
		found := u.LinkTargets(pane, full)
		if len(found.Targets) == 0 || !found.Whole || (name && found.Targets[0].Dir) {
			continue
		}
		return withoutSentenceEnd(l, full, found), found.Text, found, true
	}
	return l, "", core.LinkTargets{}, false
}

func (v *TermPane) textPathLink(u *WindowView, st *TermTag, snap term.Snapshot, l term.Link, onScreen bool) (link term.Link, target string, found core.LinkTargets, ok bool) {
	if _, elided := term.ElidedSuffix(l.Text); !elided {
		link, found, ok = v.pathLink(u, st, l)
		target = link.Text
		if !u.HasLinkSource() || (ok && found.Whole) {
			return link, target, found, ok
		}
	}
	if onScreen {
		if placed, full, there, ok := v.placedLink(u, st, snap, l); ok {
			return placed, full, there, true
		}
	}
	return link, target, found, ok
}

func (v *TermPane) openPathLink(u *WindowView, st *TermTag, pane core.ID, text string, link term.Link, system bool) {
	found, ok := u.PathTargets(pane, text)
	if !ok {
		u.Sink().Push(core.OpenLink{PaneID: pane, Target: text, Kind: core.LinkPath, System: system})
		return
	}
	switch len(found.Targets) {
	case 0:
	case 1:
		u.OpenLinkTarget(pane, found, found.Targets[0], system)
	default:
		u.OpenLinkPick(pane, link, found, system)
	}
}

func (v *TermPane) linkAnchor(gtx layout.Context, link term.Link, panel, size image.Point, inset, sub int) image.Point {
	pad := gtx.Dp(theme.PadSmall)
	if len(link.Spans) == 0 {
		return image.Pt(pad, pad)
	}
	first, last := link.Spans[0], link.Spans[len(link.Spans)-1]
	x := inset + first.StartCol*v.CellW
	if last.Row > first.Row {
		x = inset
	}
	x = max(min(x, size.X-pad-panel.X), pad)
	y := inset - sub + (last.Row+1)*v.CellH + gtx.Dp(2)
	if y+panel.Y > size.Y-pad {
		if above := inset - sub + first.Row*v.CellH - gtx.Dp(2) - panel.Y; above >= pad {
			y = above
		}
	}
	return image.Pt(x, y)
}

func (v *TermPane) grantKeys(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) {
	if pane.Sandbox.Phase != core.PhaseNeedsGrant {
		st.grantSince = time.Time{}
		return
	}
	if st.grantSince.IsZero() {
		st.grantSince = gtx.Now
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &st.Tag, Name: key.NameReturn, Required: keymap.Shortcut()})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || e.Repeat || gtx.Now.Sub(st.grantSince) < uiview.PromptGuard || len(pane.Sandbox.Pending) == 0 {
			continue
		}
		u.Sink().Push(core.AnswerPaneScripts{PaneID: pane.ID, Answer: core.RunOnce})
	}
}

func (v *TermPane) heldCommand(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) layout.Dimensions {
	sp, wt, _, _ := u.State().Pane(pane.ID)
	h := &st.heldBar
	id := string(pane.ID)
	answer := func(a core.ScriptAnswer) { u.Sink().Push(core.StartHeldAgent{PaneID: pane.ID, Answer: a}) }
	if h.once.Clicked(gtx) {
		answer(core.RunOnce)
	}
	if h.plain.Clicked(gtx) {
		answer(core.DontRun)
	}
	if h.hasPicked {
		h.hasPicked = false
		answer(h.picked)
	}
	if h.hasFile {
		h.hasFile = false
		u.Sink().Push(core.OpenFile{WorktreeID: wt.ID, Path: h.file, Pin: true})
	}
	files := core.CommandFiles(pane.HeldCommand)
	a := heldAsk(sp.Name, pane.HeldCommand, sp.UnseenWhy)
	foot := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(files) == 0 {
					return layout.Dimensions{}
				}
				h.dotsMenu.Area.Activation = pointer.ButtonPrimary
				return h.dotsMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
					return u.IconButton(gtx, &h.dots, "held-command:dots", u.Icons().More, h.dotsMenu.Area.Active(), 26)
				}, heldFileItems(h, files))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.plainSplit(gtx, &h.plain, &h.plainMore, &h.plainMenu, "btn:held-plain:"+id, "Start Plain claude", heldPlainItems(h, sp.Name))
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.plainSplit(gtx, &h.once, &h.onceMore, &h.onceMenu, "btn:held-once:"+id, "Run Once", heldOnceItems(h, sp.Name))
			}),
		)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(asksheet.MaxWidth)+2*gtx.Dp(24))
		return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return asksheet.Frame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d, _ := h.sheet.Layout(u.MenusOf(), gtx, &a)
						return d
					}),
					layout.Rigid(foot),
				)
			})
		})
	})
}

func (v *TermPane) rerun(u *WindowView, gtx layout.Context, st *TermTag, t uiview.Terminal) bool {
	_, _, pane, ok := u.State().Pane(v.paneOf(st))
	if !ok || !rerunShown(pane, t) || st.Rerun.line != pane.Rerun.Line {
		return false
	}
	line := st.Rerun.Box.Text()
	if strings.TrimSpace(line) == "" {
		return false
	}
	t.ClearSelection()
	_ = t.Write([]byte(line + "\r"))
	u.Sink().Push(core.DismissRerun{PaneID: pane.ID})
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	return true
}

func (v *TermPane) typedAtPrompt(u *WindowView, st *TermTag) {
	if _, _, pane, ok := u.State().Pane(v.paneOf(st)); ok && !pane.Rerun.None() {
		u.Sink().Push(core.DismissRerun{PaneID: pane.ID})
	}
}

func (v *TermPane) inputLine(u *WindowView, st *TermTag, unsent bool) {
	st.LineTyped = unsent
	if v.paneOf(st) == core.CallerConcierge {
		if u.State().Concierge.Unsent != unsent {
			u.Sink().Push(core.SetConciergeUnsent{Unsent: unsent})
		}
		return
	}
	_, _, pane, ok := u.State().Pane(v.paneOf(st))
	if !ok || pane.AgentID == "" {
		return
	}
	if ag, ok := u.State().Agent(pane.AgentID); ok && ag.Unsent != unsent {
		u.Sink().Push(core.SetAgentUnsent{AgentID: ag.ID, Unsent: unsent})
	}
}

func (v *TermPane) wroteToCaller(u *WindowView, gtx layout.Context, st *TermTag) {
	id := v.paneOf(st)
	card, ok := u.State().ProposalOf(id)
	if !ok || !(card.Open() && card.Waiting || card.State == core.CardRevising) {
		return
	}
	u.Sink().Push(core.UserWroteToCaller{Caller: id, At: gtx.Now})
}

func (v *TermPane) rerunInput(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, t uiview.Terminal) {
	r := &st.Rerun
	r.Box.WrapPolicy = text.WrapGraphemes
	if r.line != pane.Rerun.Line {
		r.line = pane.Rerun.Line
		r.Box.SetText(r.line)
	}
	if text := r.Box.Text(); strings.ContainsAny(text, "\r\n") {
		r.Box.SetText(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(text))
	}
	if r.reset.Clicked(gtx) {
		r.Box.SetText(r.line)
	}
	if r.dismiss.Clicked(gtx) {
		u.Sink().Push(core.DismissRerun{PaneID: pane.ID})
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	}
	run := r.run.Clicked(gtx)
	chord := u.Km().Chord(keymap.TerminalRerun)
	filters := chord.AppendFilters([]key.Filter{
		{Focus: &r.Box, Name: key.NameReturn},
		{Focus: &r.Box, Name: key.NameEnter},
		{Focus: &r.Box, Name: key.NameEscape},
	})
	for i := range filters {
		filters[i].Focus = &r.Box
	}
	for {
		ev, ok := gtx.Event(filtersOf(filters)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			gtx.Execute(key.FocusCmd{Tag: &st.Tag})
			continue
		}
		run = true
	}
	if run {
		v.rerun(u, gtx, st, t)
	}
}

func (v *TermPane) RerunBar(u *WindowView, gtx layout.Context, pane core.Pane, t uiview.Terminal) layout.Dimensions {
	if !rerunShown(pane, t) {
		return layout.Dimensions{}
	}
	st := v.State(pane.ID)
	r := &st.Rerun
	v.rerunInput(u, gtx, st, pane, t)
	id := string(pane.ID)
	edited := r.Box.Text() != r.line
	head := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Restart, theme.IconInline, theme.Accent)
			}),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "This was running here before bento restarted").Layout),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "· started "+ClockTime(pane.Rerun.At, gtx.Now)+" · runs in").Layout),
			kit.Hspace(6),
			layout.Flexed(1, u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, rerunDir(u, pane)).Layout),
		}
		if edited {
			children = append(children,
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.StatusColor(core.Working), "edited").Layout),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &r.reset, "btn:rerun-reset:"+id, "Reset")
				}),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	box := func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		if gtx.Source.Focused(&r.Box) {
			border = theme.Accent
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Bg, gtx.Dp(theme.Radius))
				u.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(theme.Radius), 1, border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontMono, theme.TextSize, theme.TextFaint, "❯").Layout),
						kit.Hspace(8),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							gtx.Constraints.Min.Y = 0
							gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, rerunBoxLines*gtx.Sp(theme.TextSize)*3/2)
							u.TextField(&r.Box, uiview.AreaPane)
							es := u.Editor(&r.Box, "")
							es.Font, es.TextSize, es.Color = theme.FontMono, theme.TextSize, theme.Text
							es.SelectionColor = theme.TextSelection
							return u.Area("rerun:box:"+id, es.Layout)(gtx)
						}),
					)
				})
			},
		)
	}
	return u.Area("rerun:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
				kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Min.X, 1), theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 8, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(head),
						kit.Vspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
								layout.Flexed(1, box),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Button(gtx, &r.dismiss, "btn:rerun-dismiss:"+id, "Not Now", false)
								}),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Button(gtx, &r.run, "btn:rerun:"+id, "Run  "+u.Km().Hint(keymap.TerminalRerun), true)
								}),
							)
						}),
					)
				})
			},
		)
	})(gtx)
}
