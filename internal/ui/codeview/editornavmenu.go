package codeview

import (
	"image"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (v *EditorPane) navItems(u *CodeView, st *EditorState) []menus.MenuItem {
	why := u.navWhy(st)
	item := func(id, label string, a keymap.Action, kind lang.Kind) menus.MenuItem {
		return menus.MenuItem{Id: id, Label: label, Hint: u.Hint(a), Of: a, Disabled: why != "", Line: why,
			Action: func() { v.navigateFromMenu(u, st, kind) }}
	}
	return []menus.MenuItem{
		item("editor-goto-declaration", "Go to Declaration", keymap.EditorDeclaration, lang.Definition),
		item("editor-goto-implementation", "Go to Implementation", keymap.EditorImplementation, lang.Implementation),
		item("editor-find-usages", "Find Usages", keymap.EditorUsages, lang.References),
	}
}

func (u *CodeView) navWhy(st *EditorState) string {
	s := u.LangStatus(st)
	switch s.State {
	case "none":
		return "No language server for " + s.Language + " files"
	case "off":
		return s.Server + " is turned off in Settings › Editor"
	case "missing", "outdated":
		return "Install " + s.Server + " to look up " + s.Language + " names"
	case "needs":
		return s.Server + " needs " + needsWhat(s)
	}
	return ""
}

func (v *EditorPane) navigateFromMenu(u *CodeView, st *EditorState, kind lang.Kind) {
	if st.Buf == nil {
		return
	}
	at := st.Caret()
	if st.menuOnWord && st.menuWord.Line < st.Buf.LineCount() {
		at = st.menuWord
		st.SetCaret(at)
	}
	v.navigate(u, st, kind, at, false)
}

func (v *EditorPane) wordStartAt(st *EditorState, pt image.Point) (buffer.Pos, bool) {
	if st.Buf == nil || pt.X < st.GutterW {
		return buffer.Pos{}, false
	}
	p := v.posAt(st, pt.Sub(image.Pt(v.CellW/2, 0)))
	line := []rune(st.Buf.Line(p.Line))
	if p.Col >= len(line) || !isNameRune(line[p.Col]) {
		return buffer.Pos{}, false
	}
	return st.Buf.WordAt(p).Start, true
}
