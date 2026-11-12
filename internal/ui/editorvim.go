package ui

import (
	"fmt"
	"image"
	"strings"
	"time"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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

func (u *UI) vimOn() bool { return u.state.Settings.Editor.Vim }

func (v *editorPane) vimOn(u *UI) bool { return !v.hosted && u.vimOn() }

func (v *editorPane) vimEngine(u *UI, st *editorState) *vim.Engine {
	if st.vim.engine == nil {
		st.vim.engine = vim.New(&vimTarget{u: u, v: v, st: st}, vim.Options{SystemClipboard: !u.state.Settings.Editor.VimYanksOnly})
	}
	return st.vim.engine
}

type vimTarget struct {
	u  *UI
	v  *editorPane
	st *editorState
}

func (t *vimTarget) LineCount() int                 { return t.st.buf.LineCount() }
func (t *vimTarget) Line(i int) string              { return t.st.buf.Line(i) }
func (t *vimTarget) Selections() []buffer.Selection { return t.st.sels }
func (t *vimTarget) SetSelections(s []buffer.Selection) {
	t.st.sels = normalizeSelections(clampSelections(s, t.st.buf))
	if t.st.primary >= len(t.st.sels) {
		t.st.primary = len(t.st.sels) - 1
	}
	t.st.extendStack = nil
}
func (t *vimTarget) Edit(edits []buffer.Edit) {
	if len(edits) == 0 {
		return
	}
	t.v.applyEdits(t.u, t.st, mergeEdits(edits), buffer.KindOther, time.Now())
	t.st.sels = clampSelections(t.st.sels, t.st.buf)
	t.st.buf.SetSelectionsAfter(t.st.sels)
}
func (t *vimTarget) Undo() bool {
	if !t.st.buf.CanUndo() {
		return false
	}
	t.v.undo(t.st)
	return true
}
func (t *vimTarget) Redo() bool {
	if !t.st.buf.CanRedo() {
		return false
	}
	t.v.redo(t.st)
	return true
}
func (t *vimTarget) BreakUndo() { t.st.buf.BreakUndo() }

func (t *vimTarget) RowStep(p buffer.Pos, dir, goal int) (buffer.Pos, int, bool) {
	if t.st.wrap.width == 0 {
		return p, goal, false
	}
	if goal < 0 {
		goal = t.st.rowX(p)
	}
	next, _ := t.st.rowStep(p, dir, goal)
	return next, goal, true
}
func (t *vimTarget) Viewport() (top, height int) {
	if t.v.cellH == 0 {
		return 0, 1
	}
	return t.v.lineAt(t.st, t.st.scrollY), max(t.st.viewH/t.v.cellH, 1)
}
func (t *vimTarget) ScrollTo(top int) {
	t.st.scrollY = t.v.lineTop(t.st, max(top, 0))
	t.v.clampScroll(t.st)
}
func (t *vimTarget) Clipboard() string { return t.st.vim.clip }
func (t *vimTarget) SetClipboard(s string) {
	t.st.vim.clip = s
	t.u.pendingCopy = s
}
func (t *vimTarget) Find(pattern string, from buffer.Pos, forward, wrap bool) (buffer.Range, bool) {
	fd, err := compileFind(pattern, findOptions{regex: true, matchCase: !smartcase(pattern)})
	if err != nil {
		return buffer.Range{}, false
	}
	return findWith(t.st.buf, fd, from, forward, wrap)
}
func (t *vimTarget) SetSearchHighlight(pattern string) {
	t.st.vim.searchRx = pattern
	t.st.matches = nil
	if pattern == "" {
		return
	}
	fd, err := compileFind(pattern, findOptions{regex: true, matchCase: !smartcase(pattern)})
	if err != nil {
		return
	}
	for i := range t.st.buf.LineCount() {
		for _, m := range fd.line(t.st.buf.Line(i)) {
			t.st.matches = append(t.st.matches, editorMatch{r: buffer.Range{Start: buffer.Pos{Line: i, Col: m.start}, End: buffer.Pos{Line: i, Col: m.end}}})
		}
	}
}
func (t *vimTarget) Command(name, arg string) error {
	switch name {
	case "save":
		t.v.save(t.u, t.st)
	case "close":
		if tab := t.u.tabOfPane(t.st.paneID); tab != "" {
			t.u.closeTabID(tab)
		}
	case "help":
		t.u.openVimHelp(t.st)
	default:
		return fmt.Errorf("unknown command %q", name)
	}
	return nil
}

func (t *vimTarget) Notify(msg string) {
	for _, n := range t.u.state.Notices {
		if n.Kind == vimNoticeKind {
			t.u.sink.Push(core.DismissNotice{ID: n.ID})
		}
	}
	t.u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Vim", Body: msg, Info: true, Kind: vimNoticeKind, Until: time.Now().Add(vimNoticeFor)}})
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

func findWith(buf *buffer.Buffer, fd *finder, from buffer.Pos, forward, wrap bool) (buffer.Range, bool) {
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
			for _, m := range fd.line(buf.Line(line)) {
				if step == 0 && m.start <= from.Col && !(step == n) {
					continue
				}
				return buffer.Range{Start: buffer.Pos{Line: line, Col: m.start}, End: buffer.Pos{Line: line, Col: m.end}}, true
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
		ms := fd.line(buf.Line(line))
		for i := len(ms) - 1; i >= 0; i-- {
			m := ms[i]
			if step == 0 && m.start >= from.Col {
				continue
			}
			return buffer.Range{Start: buffer.Pos{Line: line, Col: m.start}, End: buffer.Pos{Line: line, Col: m.end}}, true
		}
	}
	return buffer.Range{}, false
}

func (u *UI) closeTabID(id core.ID) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == id {
					u.closeTab(t)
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

func (v *editorPane) vimHandleKey(u *UI, gtx layout.Context, st *editorState, e key.Event) bool {
	eng := v.vimEngine(u, st)
	k, ok := vimKey(e)
	if !ok {
		return false
	}
	if eng.Mode() == vim.Insert && k.Name == "Backspace" {
		eng.NoteBackspace()
		return false
	}
	took := eng.HandleKey(k)
	v.vimAfterKey(u, gtx, st, took, k)
	return took
}

func (v *editorPane) vimHandleText(u *UI, gtx layout.Context, st *editorState, text string) bool {
	eng := v.vimEngine(u, st)
	if eng.Mode() == vim.Insert {
		eng.NoteInsert(text)
		return false
	}
	for _, r := range text {
		k := vim.Key{Rune: r}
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

func (v *editorPane) vimAfterKey(u *UI, gtx layout.Context, st *editorState, took bool, k vim.Key) {
	eng := st.vim.engine
	st.lastInput = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
	if eng.Pending() != "" {
		if st.vim.pendingSince.IsZero() {
			st.vim.pendingSince = gtx.Now
			u.wakeAt(gtx.Now.Add(vimHintDelay))
		}
	} else {
		st.vim.pendingSince = time.Time{}
	}
	st.revealCaret(v, gtx, false)
	if took || u.state.Settings.Editor.VimNudgesOff {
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
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "You're in Normal mode", Body: "Keys are commands here. Press i to type, Esc to come back; ⌘Z undoes. Click the Vim chip to turn it off.", Info: true, Until: gtx.Now.Add(8 * time.Second), Actions: []core.NoticeAction{{Label: "Don't show again", Cmd: u.vimSetting(func(s *core.EditorSettings) { s.VimNudgesOff = true })}}}})
	}
}

func (u *UI) vimSetting(change func(*core.EditorSettings)) core.Command {
	s := u.state.Settings.Editor
	change(&s)
	return core.SetEditorSettings{Editor: s}
}

func (v *editorPane) vimPasted(u *UI, gtx layout.Context, st *editorState, text string) bool {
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

func (v *editorPane) vimCommandKey(u *UI, st *editorState, a keymapAction) {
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

func (u *UI) vimToggle() {
	on := !u.state.Settings.Editor.Vim
	u.sink.Push(u.vimSetting(func(s *core.EditorSettings) { s.Vim = on; s.VimBannerOff = true }))
	if on && !u.vimIntroShown {
		u.vimIntroShown = true
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Vim motions are on", Body: "Press i to type, Esc to stop typing, :help for every key. Click the chip in the status bar to turn it off.", Info: true, Until: time.Now().Add(12 * time.Second)}})
	}
	for _, st := range u.code.states {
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

func (u *UI) vimChip(gtx layout.Context, st *editorState) layout.Dimensions {
	on := u.vimOn()
	st.vimMenu.area.Activation = pointer.ButtonPrimary
	if !on && st.vimChipBtn.Clicked(gtx) {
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
	chip := func(gtx layout.Context) layout.Dimensions {
		body := labelledBox("vim:chip:"+strings.ToLower(text), func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					r := buttonRadius(gtx)
					fill := fillC
					if !on {
						fill = stateFill(fillC, theme.Hover, theme.Pressed, u.held(&st.vimChipBtn, "vim:chip"), st.vimChipBtn.Hovered())
					}
					fillRoundRect(gtx, gtx.Constraints.Min, fill, r)
					if !on {
						u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, r, 1, theme.Border)
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 7, Right: 7, Top: 1, Bottom: 1}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, textC, text).Layout)
				},
			)
		})
		if on {
			return body(gtx)
		}
		return st.vimChipBtn.Layout(gtx, body)
	}
	children := []layout.FlexChild{}
	if on {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return st.vimMenu.layoutLazy(u, gtx, chip, func() []menuItem { return u.vimMenuItems(st) })
		}))
	} else {
		children = append(children, layout.Rigid(u.tippedWidget("tip:vim-chip", "Vim motions are off. Click to turn on.", chip)))
	}
	if pending != "" {
		for _, k := range strings.Split(pending, "") {
			k := k
			children = append(children, hspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, k) }))
		}
	}
	if active, prompt, text := st.cmdLine(); active {
		children = append(children, hspace(theme.PadSmall), layout.Rigid(labelledBox("vim:cmdline", u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, prompt+text+"▏").Layout)))
	}
	children = append(children, hspace(theme.PadSmall))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) tippedWidget(id, text string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return u.tipped(gtx, id, text, w) }
}

func (st *editorState) cmdLine() (bool, string, string) {
	if st.vim.engine == nil {
		return false, "", ""
	}
	return st.vim.engine.CmdLine()
}

func (u *UI) vimMenuItems(st *editorState) []menuItem {
	s := u.state.Settings.Editor
	return []menuItem{
		{id: "vim-toggle", label: "Vim Motions", ticked: s.Vim, tickSlot: true, action: func() { u.vimToggle() }},
		{id: "vim-hints", label: "Key Hints", ticked: !s.VimHintsOff, tickSlot: true, action: func() {
			u.sink.Push(u.vimSetting(func(s *core.EditorSettings) { s.VimHintsOff = !s.VimHintsOff }))
		}},
		{id: "vim-help", label: "Vim Cheat Sheet", hint: ":help", tickSlot: true, action: func() { u.openVimHelp(st) }},
		{id: "vim-settings", label: "Editor Settings…", tickSlot: true, action: func() { u.openSettingsOn(pageEditor, "vim") }},
	}
}

func (v *editorPane) layoutVimHints(u *UI, gtx layout.Context, st *editorState, size image.Point) {
	if !u.vimOn() || st.vim.engine == nil || u.state.Settings.Editor.VimHintsOff || st.vim.pendingSince.IsZero() {
		return
	}
	if gtx.Now.Before(st.vim.pendingSince.Add(vimHintDelay)) {
		u.wakeAt(st.vim.pendingSince.Add(vimHintDelay))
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
	dims := u.area("vim:hints", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(6))
				u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6), 1, theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					cols := []layout.FlexChild{}
					for _, g := range h.Groups {
						g := g
						cols = append(cols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							rows := []layout.FlexChild{layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, g.Title).Layout), vspace(2)}
							for _, r := range g.Rows {
								r := r
								rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min.X = gtx.Dp(30)
											return u.keycap(gtx, r.Keys)
										}),
										hspace(theme.PadSmall),
										layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, r.Desc).Layout),
									)
								}), vspace(2))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
						}), hspace(theme.Pad))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, h.Title).Layout),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "any key closes").Layout),
							)
						}),
						vspace(6),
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

func (v *editorPane) layoutVimBanner(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	s := u.state.Settings.Editor
	if s.Vim || s.VimBannerOff {
		return layout.Dimensions{}
	}
	return u.stripBar(gtx, "editor:vim-banner", theme.Accent, "Use Vim motions in the editor? Normal, insert and visual modes; ⌘ shortcuts keep working.", []stripAction{
		{id: "editor:vim-on", label: "Turn On", primary: true, do: func() { u.vimToggle() }},
		{id: "editor:vim-not-now", label: "Not Now", do: func() {
			u.sink.Push(u.vimSetting(func(s *core.EditorSettings) { s.VimBannerOff = true }))
		}},
	})
}

func (v *editorPane) noteTypedLikeVim(u *UI, gtx layout.Context, st *editorState, text string, e *key.Event) {
	s := u.state.Settings.Editor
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

func (v *editorPane) offerVim(u *UI, gtx layout.Context, st *editorState, typed int) {
	if gtx.Now.Sub(st.vim.nudgedAt) < 10*time.Minute {
		return
	}
	st.vim.nudgedAt = gtx.Now
	st.vimUndoOnTurnOn = typed
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Typed like Vim?", Body: "You typed a Vim command with Vim motions off.", Info: true, Until: gtx.Now.Add(15 * time.Second),
		Actions: []core.NoticeAction{
			{Label: "Undo and turn on Vim motions", Cmd: u.vimSetting(func(s *core.EditorSettings) { s.Vim = true; s.VimBannerOff = true })},
			{Label: "Don't show again", Cmd: u.vimSetting(func(s *core.EditorSettings) { s.VimNudgesOff = true })},
		}}})
}

func (v *editorPane) vimTurnedOn(u *UI, st *editorState) {
	if st.vimUndoOnTurnOn > 0 && st.buf != nil {
		st.vimUndoOnTurnOn = 0
		v.undo(st)
	}
	if st.vim.engine != nil {
		st.vim.engine.SetMode(vim.Normal)
	}
}

func (u *UI) openVimHelp(st *editorState) {
	u.popup = popupState{kind: popupVimHelp, nav: &navChooser{pane: st.paneID}}
	u.popup.query.SingleLine = true
}

func (u *UI) layoutVimHelp(gtx layout.Context) {
	p := &u.popup
	st, ok := u.code.states[p.nav.pane]
	if !ok {
		u.escape()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.query, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.escape()
			return
		}
	}
	eng := u.code.vimEngine(u, st)
	filter := strings.ToLower(strings.TrimSpace(p.query.Text()))
	groups := eng.CheatSheet()
	u.overlay(gtx, layout.N, 60, 960, "popup:vim-help", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		cols := []layout.FlexChild{}
		for _, g := range groups {
			g := g
			var rows []layout.FlexChild
			for _, r := range g.Rows {
				if filter != "" && !strings.Contains(strings.ToLower(r.Keys+" "+r.Desc), filter) {
					continue
				}
				r := r
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(64)
							return u.keycap(gtx, r.Keys)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, r.Desc).Layout),
					)
				}), vspace(3))
			}
			if len(rows) == 0 {
				continue
			}
			cols = append(cols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, g.Title).Layout), vspace(6)}, rows...)...)
			}), hspace(theme.Pad*2))
		}
		return layout.Inset{Left: 18, Right: 18, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Vim keys in bento").Layout),
						hspace(theme.Pad*2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.X = gtx.Dp(200)
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return u.fieldBox(gtx, &p.query, "vim-help-filter", "filter")
						}),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "every row comes from the table the engine runs · ⌘ chords are bento's in every mode · Esc").Layout),
					)
				}),
				vspace(14),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, cols...)
				}),
				vspace(12),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Not in this version: macros, marks, folds, :s, named registers. Yank and delete use the macOS clipboard (Settings › Editor).").Layout),
			)
		})
	})
}

var _ widget.Clickable
