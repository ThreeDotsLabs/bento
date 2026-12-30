package codeview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"
	"unicode"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/vim"
)

const vimHintDelay = 400 * time.Millisecond

type vimState struct {
	engine       *vim.Engine
	pendingSince time.Time
	dead         []time.Time
	nudgedAt     time.Time
	clip         string
	pendingKey   *vim.Key
	typed        string
	typedAt      time.Time
	escAt        time.Time
	escJK        int
	searchRx     string
}

func (u *CodeView) VimOn() bool { return u.State().Settings.Editor.Vim }

func (v *EditorPane) vimOn(u *CodeView) bool { return !v.hosted && u.VimOn() }

func (v *EditorPane) vimEngine(u *CodeView, st *EditorState) *vim.Engine {
	if st.vim.engine == nil {
		t := &vimTarget{v: v, st: st,
			edit:    func(edits []buffer.Edit) { v.applyEdits(u, st, edits, buffer.KindOther, time.Now()) },
			copied:  u.SetPendingCopy,
			command: func(name string) error { return u.vimCommand(v, st, name) },
			notify:  u.vimNotify,
		}
		st.vim.engine = vim.New(t, vim.Options{SystemClipboard: !u.State().Settings.Editor.VimYanksOnly})
	}
	return st.vim.engine
}

type vimTarget struct {
	v       *EditorPane
	st      *EditorState
	edit    func(edits []buffer.Edit)
	copied  func(s string)
	command func(name string) error
	notify  func(msg string)
}

func (t *vimTarget) LineCount() int { return t.st.Buf.LineCount() }

func (t *vimTarget) Line(i int) string { return t.st.Buf.Line(i) }

func (t *vimTarget) Selections() []buffer.Selection { return t.st.Sels }

func (t *vimTarget) SetSelections(s []buffer.Selection) {
	t.st.Sels = normalizeSelections(clampSelections(s, t.st.Buf))
	if t.st.Primary >= len(t.st.Sels) {
		t.st.Primary = len(t.st.Sels) - 1
	}
	t.st.extendStack = nil
}

func (t *vimTarget) Edit(edits []buffer.Edit) {
	if len(edits) == 0 {
		return
	}
	t.edit(mergeEdits(edits))
	t.st.Sels = clampSelections(t.st.Sels, t.st.Buf)
	t.st.Buf.SetSelectionsAfter(t.st.Sels)
}

func (t *vimTarget) Undo() bool {
	if !t.st.Buf.CanUndo() {
		return false
	}
	t.v.undo(t.st)
	return true
}

func (t *vimTarget) Redo() bool {
	if !t.st.Buf.CanRedo() {
		return false
	}
	t.v.redo(t.st)
	return true
}

func (t *vimTarget) BreakUndo() { t.st.Buf.BreakUndo() }

func (t *vimTarget) RowStep(p buffer.Pos, dir, goal int) (buffer.Pos, int, bool) {
	if t.st.wrap.width == 0 {
		return p, goal, false
	}
	if goal < 0 {
		goal = t.st.RowX(p)
	}
	next, _ := t.st.RowStep(p, dir, goal)
	return next, goal, true
}

func (t *vimTarget) Viewport() (top, height int) {
	if t.v.CellH == 0 {
		return 0, 1
	}
	return t.v.lineAt(t.st, t.st.ScrollY), max(t.st.viewH/t.v.CellH, 1)
}

func (t *vimTarget) ScrollTo(top int) {
	t.st.ScrollY = t.v.LineTop(t.st, max(top, 0))
	t.v.clampScroll(t.st)
}

func (t *vimTarget) Clipboard() string { return t.st.vim.clip }

func (t *vimTarget) SetClipboard(s string) {
	t.st.vim.clip = s
	t.copied(s)
}

func (t *vimTarget) Find(pattern string, from buffer.Pos, forward, wrap bool) (buffer.Range, bool) {
	fd, err := findview.CompileFind(pattern, findview.FindOptions{Regex: true, MatchCase: !smartcase(pattern)})
	if err != nil {
		return buffer.Range{}, false
	}
	return findWith(t.st.Buf, fd, from, forward, wrap)
}

func (t *vimTarget) SetSearchHighlight(pattern string) {
	t.st.vim.searchRx = pattern
	t.st.Matches = nil
	if pattern == "" {
		return
	}
	fd, err := findview.CompileFind(pattern, findview.FindOptions{Regex: true, MatchCase: !smartcase(pattern)})
	if err != nil {
		return
	}
	for i := range t.st.Buf.LineCount() {
		for _, m := range fd.Line(t.st.Buf.Line(i)) {
			t.st.Matches = append(t.st.Matches, editorMatch{r: buffer.Range{Start: buffer.Pos{Line: i, Col: m.Start}, End: buffer.Pos{Line: i, Col: m.End}}})
		}
	}
}

func (t *vimTarget) Command(name, arg string) error { return t.command(name) }

func (u *CodeView) vimCommand(v *EditorPane, st *EditorState, name string) error {
	switch name {
	case "save":
		v.save(u, st)
	case "close":
		if tab := u.tabOfPane(st.paneID); tab != "" {
			u.closeTabID(tab)
		}
	case "help":
		u.openVimHelp(st)
	default:
		return fmt.Errorf("unknown command %q", name)
	}
	return nil
}

func (t *vimTarget) Notify(msg string) { t.notify(msg) }

func (u *CodeView) vimNotify(msg string) {
	for _, n := range u.State().Notices {
		if n.Kind == vimNoticeKind {
			u.Sink().Push(core.DismissNotice{ID: n.ID})
		}
	}
	u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "Vim", Body: msg, Info: true, Kind: vimNoticeKind, Until: time.Now().Add(vimNoticeFor)}})
}

const (
	vimNoticeKind = "vim"
	vimNoticeFor  = 3 * time.Second
)

func smartcase(pattern string) bool {
	for _, r := range pattern {
		if unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

func findWith(buf *buffer.Buffer, fd *findview.Finder, from buffer.Pos, forward, wrap bool) (buffer.Range, bool) {
	n := buf.LineCount()
	if forward {
		for step := 0; step <= n; step++ {
			line := from.Line + step
			if line >= n {
				if !wrap {
					break
				}
				line -= n
			}
			for _, m := range fd.Line(buf.Line(line)) {
				if step == 0 && m.Start <= from.Col && !(step == n) {
					continue
				}
				return buffer.Range{Start: buffer.Pos{Line: line, Col: m.Start}, End: buffer.Pos{Line: line, Col: m.End}}, true
			}
		}
		return buffer.Range{}, false
	}
	for step := 0; step <= n; step++ {
		line := from.Line - step
		if line < 0 {
			if !wrap {
				break
			}
			line += n
		}
		ms := fd.Line(buf.Line(line))
		for i := len(ms) - 1; i >= 0; i-- {
			m := ms[i]
			if step == 0 && m.Start >= from.Col {
				continue
			}
			return buffer.Range{Start: buffer.Pos{Line: line, Col: m.Start}, End: buffer.Pos{Line: line, Col: m.End}}, true
		}
	}
	return buffer.Range{}, false
}

func (u *CodeView) closeTabID(id core.ID) {
	for _, sp := range u.State().Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == id {
					u.CloseTab(t)
					return
				}
			}
		}
	}
}

func vimKey(e key.Event) (vim.Key, bool) {
	if e.Modifiers.Contain(key.ModCommand) || e.Modifiers.Contain(key.ModSuper) {
		return vim.Key{}, false
	}
	k := vim.Key{Ctrl: e.Modifiers.Contain(key.ModCtrl), Alt: e.Modifiers.Contain(key.ModAlt), Shift: e.Modifiers.Contain(key.ModShift)}
	switch e.Name {
	case key.NameEscape:
		k.Name = "Escape"
	case key.NameReturn, key.NameEnter:
		k.Name = "Return"
	case key.NameDeleteBackward:
		k.Name = "Backspace"
	case key.NameDeleteForward:
		k.Name = "Delete"
	case key.NameTab:
		k.Name = "Tab"
	case key.NameUpArrow:
		k.Name = "Up"
	case key.NameDownArrow:
		k.Name = "Down"
	case key.NameLeftArrow:
		k.Name = "Left"
	case key.NameRightArrow:
		k.Name = "Right"
	case key.NameHome:
		k.Name = "Home"
	case key.NameEnd:
		k.Name = "End"
	case key.NameSpace:
		k.Name = "Space"
	case key.NameShift, key.NameCtrl, key.NameAlt, key.NameCommand, key.NameSuper:
		return vim.Key{}, false
	default:
		if !k.Ctrl {
			return vim.Key{}, false
		}
		r := []rune(strings.ToLower(string(e.Name)))
		if len(r) != 1 {
			return vim.Key{}, false
		}
		k.Rune = r[0]
	}
	return k, true
}

func (v *EditorPane) vimHandleKey(u *CodeView, gtx layout.Context, st *EditorState, e key.Event) bool {
	eng := v.vimEngine(u, st)
	k, ok := vimKey(e)
	if !ok {
		return false
	}
	if eng.Mode() == vim.Insert && k.Name == "Backspace" {
		eng.NoteBackspace()
		return false
	}
	idle := k.Name == "Escape" && !v.vimTakesEsc(u, st)
	took := eng.HandleKey(k)
	v.vimAfterKey(u, gtx, st, took, k)
	return took && !idle
}

func (v *EditorPane) vimTakesEsc(u *CodeView, st *EditorState) bool {
	if !v.vimOn(u) || st.Buf == nil || st.locked() || st.vim.engine == nil {
		return false
	}
	eng := st.vim.engine
	return eng.Mode() != vim.Normal || eng.Pending() != ""
}

func (v *EditorPane) vimHandleText(u *CodeView, gtx layout.Context, st *EditorState, text string) bool {
	eng := v.vimEngine(u, st)
	if eng.Mode() == vim.Insert {
		eng.NoteInsert(text)
		return false
	}
	for _, r := range text {
		k := vim.Key{Rune: r}
		if r == 'K' && eng.Mode() == vim.Normal && eng.Pending() == "" {
			v.showDocs(u, st)
			continue
		}
		if (r == 'p' || r == 'P') && eng.Mode() != vim.CmdLine && eng.Pending() == "" {
			st.vim.pendingKey = &k
			st.wantPaste = true
			continue
		}
		took := eng.HandleKey(k)
		v.vimAfterKey(u, gtx, st, took, k)
	}
	return true
}

func (v *EditorPane) vimAfterKey(u *CodeView, gtx layout.Context, st *EditorState, took bool, k vim.Key) {
	eng := st.vim.engine
	st.lastInput = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
	if eng.Pending() != "" {
		if st.vim.pendingSince.IsZero() {
			st.vim.pendingSince = gtx.Now
			u.WakeAt(gtx.Now.Add(vimHintDelay))
		}
	} else {
		st.vim.pendingSince = time.Time{}
	}
	st.revealCaret(v, gtx, false)
	if took || u.State().Settings.Editor.VimNudgesOff {
		return
	}
	if eng.Mode() != vim.Normal || k.Name == "Escape" {
		return
	}
	st.vim.dead = append(st.vim.dead, gtx.Now)
	for len(st.vim.dead) > 0 && gtx.Now.Sub(st.vim.dead[0]) > 3*time.Second {
		st.vim.dead = st.vim.dead[1:]
	}
	if len(st.vim.dead) >= 2 && gtx.Now.Sub(st.vim.nudgedAt) > 10*time.Minute {
		st.vim.nudgedAt = gtx.Now
		st.vim.dead = nil
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "You're in Normal mode", Body: "Keys are commands here. Press i to type, Esc to come back; " + vimUndoKey() + " undoes. Click the Vim chip to turn it off.", Info: true, Until: gtx.Now.Add(8 * time.Second), Actions: []core.NoticeAction{{Label: vimHintsOff, Cmd: u.vimSetting(func(s *core.EditorSettings) { s.VimNudgesOff = true })}}}})
	}
}

func (u *CodeView) vimSetting(change func(*core.EditorSettings)) core.Command {
	s := u.State().Settings.Editor
	change(&s)
	return core.SetEditorSettings{Editor: s}
}

func (v *EditorPane) vimPasted(u *CodeView, gtx layout.Context, st *EditorState, text string) bool {
	if st.vim.pendingKey == nil {
		return false
	}
	st.vim.clip = text
	k := *st.vim.pendingKey
	st.vim.pendingKey = nil
	took := v.vimEngine(u, st).HandleKey(k)
	v.vimAfterKey(u, gtx, st, took, k)
	return true
}

func (v *EditorPane) vimCommandKey(u *CodeView, st *EditorState, a keymapAction) {
	eng := st.vim.engine
	if eng == nil {
		return
	}
	switch a {
	case keymapCopy, keymapCut:
		if eng.Visual() {
			eng.SetMode(vim.Normal)
		}
	case keymapSelectAll:
		eng.SetMode(vim.Visual)
	}
}

type keymapAction int

const (
	keymapCopy keymapAction = iota
	keymapCut
	keymapSelectAll
)

func (u *CodeView) vimToggle() {
	on := !u.State().Settings.Editor.Vim
	u.Sink().Push(u.vimSetting(func(s *core.EditorSettings) { s.Vim = on; s.VimBannerOff = true }))
	if on && !u.VimIntroShown {
		u.VimIntroShown = true
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "Vim motions are on", Body: "Press i to type, Esc to stop typing, :help for every key. Click the chip in the status bar to turn it off.", Info: true, Until: time.Now().Add(12 * time.Second)}})
	}
	for _, st := range u.Code.States {
		if st.vim.engine != nil {
			st.vim.engine.Reset()
			if on {
				st.vim.engine.SetMode(vim.Normal)
			}
		}
	}
}

func vimModeText(m vim.Mode) string {
	switch m {
	case vim.Insert:
		return "INSERT"
	case vim.Visual:
		return "VISUAL"
	case vim.VisualLine:
		return "V-LINE"
	case vim.VisualBlock:
		return "V-BLOCK"
	case vim.OperatorPending, vim.CharPending:
		return "PENDING"
	case vim.CmdLine:
		return "COMMAND"
	}
	return "NORMAL"
}

func (u *CodeView) VimChip(gtx layout.Context, st *EditorState) layout.Dimensions {
	on := u.VimOn()
	if on && st.Live && st.past == nil {
		return u.vimChipGreyed(gtx)
	}
	st.vimMenu.Area.Activation = pointer.ButtonPrimary
	if !on && st.vimChipBtn.Clicked(gtx) {
		u.ShareClick(keymap.EditorToggleVim)
		u.vimToggle()
	}
	text := "Vim"
	fillC, textC := theme.Surface, theme.TextFaint
	var mode vim.Mode
	pending := ""
	if on && st.vim.engine != nil {
		mode = st.vim.engine.Mode()
		text = vimModeText(mode)
		pending = st.vim.engine.Pending()
		switch mode {
		case vim.Insert:
			fillC, textC = theme.PROpen, theme.TextOnAccent
		case vim.Visual, vim.VisualLine, vim.VisualBlock:
			fillC, textC = theme.Accent, theme.TextOnAccent
		case vim.OperatorPending, vim.CharPending, vim.CmdLine:
			fillC, textC = theme.StatusColor(core.Working), theme.TextOnAccent
		default:
			fillC, textC = theme.SurfaceRaised, theme.Text
		}
	} else if on {
		text, fillC, textC = "NORMAL", theme.SurfaceRaised, theme.Text
	}
	switch {
	case !on && st.vimChipBtn.Hovered():
		fillC, textC = theme.TextDim, theme.TextDim
	case !on:
		fillC = theme.TextFaint
	case textC == theme.TextOnAccent:
		textC = fillC
	default:
		fillC = theme.Text
	}
	chip := func(gtx layout.Context) layout.Dimensions {
		body := u.vimChipFace(text, fillC, textC)
		if on {
			return body(gtx)
		}
		return u.For(&st.vimChipBtn, keymap.EditorToggleVim).Layout(gtx, body)
	}
	children := []layout.FlexChild{}
	if on {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return st.vimMenu.LayoutLazy(u.MenusOf(), gtx, chip, func() []menus.MenuItem { return u.vimMenuItems(st) })
		}))
	} else {
		children = append(children, layout.Rigid(u.tippedWidget("tip:vim-chip", "Turn on Vim motions", chip)))
	}
	if pending != "" {
		for _, k := range strings.Split(pending, "") {
			k := k
			children = append(children, kit.Hspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, k) }))
		}
	}
	if active, prompt, text := st.cmdLine(); active {
		children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(kit.LabelledBox("vim:cmdline", u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, prompt+st.imeCmdLine(text)+"▏").Layout)))
	}
	children = append(children, kit.Hspace(theme.PadSmall))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *CodeView) vimChipFace(text string, tone, ink color.NRGBA) layout.Widget {
	return kit.LabelledBox("vim:chip:"+strings.ToLower(text), func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.TagFace(gtx, gtx.Constraints.Min, tone)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 7, Right: 7, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, text).Layout)
			},
		)
	})
}

func (u *CodeView) vimChipGreyed(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.tippedWidget("tip:vim-chip", "Vim keys work in Source", func(gtx layout.Context) layout.Dimensions {
			return u.GreyedStop(gtx, "vim-chip", u.vimChipFace("Vim", theme.TextFaint, theme.TextFaint))
		})),
		kit.Hspace(theme.PadSmall),
	)
}

func (u *CodeView) tippedWidget(id, text string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return u.Tipped(gtx, id, text, w) }
}

func (st *EditorState) cmdLine() (bool, string, string) {
	if st.vim.engine == nil {
		return false, "", ""
	}
	return st.vim.engine.CmdLine()
}

func (u *CodeView) vimMenuItems(st *EditorState) []menus.MenuItem {
	s := u.State().Settings.Editor
	return []menus.MenuItem{
		{Id: "vim-toggle", Label: "Vim Motions", Ticked: s.Vim, TickSlot: true, Of: keymap.EditorToggleVim, Action: func() { u.vimToggle() }},
		{Id: "vim-hints", Label: "Key Hints", Ticked: !s.VimHintsOff, TickSlot: true, Action: func() {
			u.Sink().Push(u.vimSetting(func(s *core.EditorSettings) { s.VimHintsOff = !s.VimHintsOff }))
		}},
		{Id: "vim-help", Label: "Vim Cheat Sheet", Hint: ":help", TickSlot: true, Action: func() { u.openVimHelp(st) }},
		{Id: "vim-settings", Label: "Editor Settings…", TickSlot: true, Action: func() { u.OpenSettingsOn(uiview.PageEditor, "vim") }},
	}
}

func (v *EditorPane) layoutVimHints(u *CodeView, gtx layout.Context, st *EditorState, size image.Point) {
	if !u.VimOn() || st.vim.engine == nil || u.State().Settings.Editor.VimHintsOff || st.vim.pendingSince.IsZero() {
		return
	}
	if gtx.Now.Before(st.vim.pendingSince.Add(vimHintDelay)) {
		u.WakeAt(st.vim.pendingSince.Add(vimHintDelay))
		return
	}
	h := st.vim.engine.Hints()
	if h == nil {
		return
	}
	width := gtx.Dp(460)
	macro := op.Record(gtx.Ops)
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y-gtx.Dp(40))}
	dims := u.Area("vim:hints", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.RadiusTip)
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Popup, r)
				u.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, r, 1, kit.SurfaceEdge())
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					cols := []layout.FlexChild{}
					for _, g := range h.Groups {
						g := g
						cols = append(cols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							rows := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, g.Title).Layout), kit.Vspace(2)}
							for _, r := range g.Rows {
								r := r
								rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min.X = gtx.Dp(30)
											return u.Keycap(gtx, keymap.Spell(r.Keys))
										}),
										kit.Hspace(theme.PadSmall),
										layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, r.Desc).Layout),
									)
								}), kit.Vspace(2))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
						}), kit.Hspace(theme.Pad))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, h.Title).Layout),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "any key closes").Layout),
							)
						}),
						kit.Vspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, cols...)
						}),
					)
				})
			},
		)
	})(pgtx)
	call := macro.Stop()
	at := image.Pt(size.X-dims.Size.X-gtx.Dp(16), size.Y-dims.Size.Y-gtx.Dp(12))
	stack := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
}

func (v *EditorPane) layoutVimBanner(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	s := u.State().Settings.Editor
	if s.Vim || s.VimBannerOff {
		return layout.Dimensions{}
	}
	return u.stripBar(gtx, "editor:vim-banner", theme.Accent, "Use Vim motions in the editor? Normal, insert and visual modes; "+vimLeavesBento()+".", []uiview.StripAction{
		{Id: "editor:vim-on", Label: "Turn On", Primary: true, Of: keymap.EditorToggleVim, Do: func() {
			u.ShareClick(keymap.EditorToggleVim)
			u.vimToggle()
		}},
		{Id: "editor:vim-not-now", Label: "Not Now", Do: func() {
			u.Sink().Push(u.vimSetting(func(s *core.EditorSettings) { s.VimBannerOff = true }))
		}},
	})
}

func (v *EditorPane) noteTypedLikeVim(u *CodeView, gtx layout.Context, st *EditorState, text string, e *key.Event) {
	s := u.State().Settings.Editor
	if s.Vim || s.VimNudgesOff || v.hosted {
		return
	}
	vs := &st.vim
	if gtx.Now.Sub(vs.typedAt) > 4*time.Second {
		vs.typed = ""
	}
	vs.typedAt = gtx.Now
	if e != nil {
		switch e.Name {
		case key.NameEscape:
			vs.escAt, vs.escJK = gtx.Now, 0
		case key.NameReturn:
			t := strings.TrimSpace(vs.typed)
			if t == ":w" || t == ":q" || t == ":wq" || t == ":x" {
				v.offerVim(u, gtx, st, len([]rune(vs.typed))+1)
			}
			vs.typed = ""
		}
		return
	}
	vs.typed += text
	if len(vs.typed) > 8 {
		vs.typed = vs.typed[len(vs.typed)-8:]
	}
	if (text == "j" || text == "k") && gtx.Now.Sub(vs.escAt) < 3*time.Second {
		vs.escJK++
		if vs.escJK >= 2 {
			vs.escJK = 0
			v.offerVim(u, gtx, st, 2)
		}
	}
}

const vimHintsOff = "Turn Off Vim Hints"

func (v *EditorPane) offerVim(u *CodeView, gtx layout.Context, st *EditorState, typed int) {
	if gtx.Now.Sub(st.vim.nudgedAt) < 10*time.Minute {
		return
	}
	st.vim.nudgedAt = gtx.Now
	st.vimUndoOnTurnOn = typed
	u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "Typed like Vim?", Body: "You typed a Vim command with Vim motions off.", Info: true, Asks: true, Until: gtx.Now.Add(15 * time.Second),
		Actions: []core.NoticeAction{
			{Label: "Undo and turn on Vim motions", Cmd: u.vimSetting(func(s *core.EditorSettings) { s.Vim = true; s.VimBannerOff = true })},
			{Label: vimHintsOff, Cmd: u.vimSetting(func(s *core.EditorSettings) { s.VimNudgesOff = true }), InDots: true},
		}}})
}

func (v *EditorPane) vimTurnedOn(u *CodeView, st *EditorState) {
	if st.vimUndoOnTurnOn > 0 && st.Buf != nil {
		st.vimUndoOnTurnOn = 0
		v.undo(st)
	}
	if st.vim.engine != nil {
		st.vim.engine.SetMode(vim.Normal)
	}
}

func (u *CodeView) openVimHelp(st *EditorState) {
	u.OpenNavPopup(NavPopup{Nav: &navChooser{pane: st.paneID}}, uiview.PopupList{Kind: uiview.PopupVimHelp})
	u.PopupList().Query.SingleLine = true
}

func (u *CodeView) LayoutVimHelp(gtx layout.Context) {
	p := u.NavPopupRef()
	st, ok := u.Code.States[p.Nav.pane]
	if !ok {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.Query, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.Escape()
			return
		}
	}
	eng := u.Code.vimEngine(u, st)
	filter := strings.ToLower(strings.TrimSpace(p.Query.Text()))
	groups := eng.CheatSheet()
	var cols []layout.FlexChild
	for _, g := range groups {
		var rows []layout.FlexChild
		for _, r := range g.Rows {
			if filter != "" && !strings.Contains(strings.ToLower(r.Keys+" "+r.Desc), filter) {
				continue
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.vimHelpRow(gtx, r.Keys, r.Desc) }), kit.Vspace(theme.PadSmall))
		}
		if len(rows) == 0 {
			continue
		}
		cols = append(cols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			head := layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, g.Title).Layout)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{head, kit.Vspace(theme.Pad)}, rows...)...)
		}), kit.Hspace(theme.Pad*2))
	}
	u.ListPopup(gtx, kit.ListPopup{
		ID:  "popup:vim-help",
		Tag: &p.Tag,
		Top: vimHelpTop, Width: vimHelpWidth,
		Head: func(gtx layout.Context) layout.Dimensions {
			return u.ListField(gtx, u.Icons().Search, u.Area("vim-help-filter", kit.ListEditor(u.Editor(&p.Query, "Filter the Vim keys bento has"))),
				u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, vimBentosChords()+" always go to bento").Layout)
		},
		Rows: func(gtx layout.Context) layout.Dimensions {
			if len(cols) == 0 {
				return u.ListEmpty(gtx, "vim-help:empty", "No Vim key matches “"+strings.TrimSpace(p.Query.Text())+"”.", "")
			}
			return layout.Inset{Left: kit.ListSide, Right: kit.ListSide, Top: 14, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, cols...)
			})
		},
		Foot: func(gtx layout.Context) layout.Dimensions {
			return u.ListFoot(gtx, "vim-help", []kit.FootKey{kit.FootSays("Not in this version: macros, marks, folds, :s, named registers. Yank and delete use the macOS clipboard (Settings › Editor).")})
		},
	})
}

const (
	vimHelpTop           = 60
	vimHelpWidth         = 960
	vimHelpKeys  unit.Dp = 72
)

func (u *CodeView) vimHelpRow(gtx layout.Context, keys, does string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			column := gtx.Dp(vimHelpKeys)
			gtx.Constraints.Min.X = 0
			dims := u.Keycap(gtx, keymap.Spell(keys))
			dims.Size.X = max(dims.Size.X+gtx.Dp(theme.PadSmall), column)
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, does)
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return l.Layout(gtx)
		}),
	)
}

func vimUndoKey() string {
	if keymap.Current() == keymap.PC {
		return "u"
	}
	return keymap.Spell("⌘Z")
}

func vimLeavesBento() string {
	if keymap.Current() == keymap.PC {
		return "bento's shortcuts with Shift or Alt keep working"
	}
	return keymap.Spell("⌘ shortcuts keep working")
}

func vimBentosChords() string {
	if keymap.Current() == keymap.PC {
		return "chords with Shift or Alt"
	}
	return keymap.Spell("⌘ chords")
}
