package codeview

import (
	"fmt"
	"gioui.org/io/input"
	"image"
	"path"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/op/clip"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type readCaret struct {
	on       bool
	path     string
	side     core.ThreadSide
	old, new int
	kind     gitdiff.LineKind
	text     string
	col      int
}

var diffCaretActions = map[keymap.Action]lang.Kind{
	keymap.EditorDeclaration:  lang.Definition,
	keymap.EditorUsagesInFile: lang.References,
	keymap.EditorShowDocs:     lang.Definition,
}

func DiffCaretActions() []keymap.Action {
	return []keymap.Action{keymap.EditorDeclaration, keymap.EditorUsagesInFile, keymap.EditorShowDocs}
}

func (v *DiffPane) placeCaret(sel string, side core.ThreadSide, l *gitdiff.Line, col int) {
	v.caret = readCaret{on: true, path: sel, side: side, old: l.OldNo, new: l.NewNo, kind: l.Kind, text: l.Text, col: col}
}

func (v *DiffPane) caretOn(side core.ThreadSide, l *gitdiff.Line) bool {
	c := v.caret
	if !c.on || l == nil || l.OldNo != c.old || l.NewNo != c.new || l.Kind != c.kind {
		return false
	}
	return v.Unified || side == c.side
}

func (v *DiffPane) drawReadCaret(gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height, end int) {
	if v.ed().takes(side, l) || !v.caretOn(side, l) {
		return
	}
	w := max(gtx.Dp(unit.Dp(1.5)), 1)
	x := v.ColX(cellsOfRunes(l.Text, v.caret.col))
	if end > 0 {
		x = min(x, end-w)
	}
	kit.FillRectAt(gtx, image.Rect(x, 1, x+w, height-1), theme.Accent)
	st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	kit.SemanticArea(gtx, "diff-caret")
	st.Pop()
}

func (v *DiffPane) CaretAction(u *CodeView, a keymap.Action) {
	kind, ok := diffCaretActions[a]
	if !ok {
		return
	}
	if st := v.ed().St; st != nil && st.Focused {
		v.navKey(st, a)
		return
	}
	c := v.caret
	if !c.on || c.path != v.Path {
		u.editorSaid("Click a name first", keymap.Spell("Go to Declaration and Usages in File look up the name at the caret: click it in the diff, or ⌘click it."))
		return
	}
	l := gitdiff.Line{Kind: c.kind, OldNo: c.old, NewNo: c.new, Text: c.text}
	v.navAt(u, v.Wt, c.path, &l, c.col, kind, a == keymap.EditorUsagesInFile)
	if a == keymap.EditorShowDocs && v.nav.want != nil {
		v.nav.want.docs = true
	}
}

func (v *DiffPane) lookupMenuItems(u *CodeView, wt core.ID, sel string, side core.ThreadSide, l gitdiff.Line) []menus.MenuItem {
	if u.LangSrc == nil || u.EditorSrc() == nil || v.doc != nil || v.menuCol < 0 {
		return nil
	}
	col := v.menuCol
	gone := l.Kind == gitdiff.Removed || l.NewNo == 0
	item := func(id, label, hint string, kind lang.Kind) menus.MenuItem {
		return menus.MenuItem{Id: id, Label: label, Hint: hint, Disabled: gone, Action: func() {
			v.placeCaret(sel, side, &l, col)
			v.navAt(u, wt, sel, &l, col, kind, false)
		}}
	}
	decl := item("diff-goto-declaration", "Go to Declaration", u.Hint(keymap.EditorDeclaration), lang.Definition)
	short := ""
	if gone {
		decl.Line = "A removed line: the file no longer has it"
		short = "a removed line"
	}
	return []menus.MenuItem{
		decl,
		item("diff-goto-implementation", "Go to Implementation(s)", "", lang.Implementation).Unless(short),
		item("diff-find-usages", "Find Usages", "", lang.References).Unless(short),
		menus.Separator(),
	}
}

func (v *DiffPane) caretInput(u *CodeView, gtx layout.Context, sel string) {
	tag := &v.caretKeys
	filters := v.caretF.with(tag, v.ReadingTyping(), key.FocusFilter{Target: tag}, key.Filter{Focus: tag, Name: key.NameEscape},
		key.Filter{Focus: tag, Name: key.NameF1}, key.Filter{Focus: tag, Name: "Q", Required: key.ModCtrl})
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok {
			u.SeenKey(e)
			if e.Name == key.NameEscape {
				if e.State == key.Press && e.Modifiers == 0 {
					if _, st := v.docsHost(); st != nil && st.docs != nil {
						st.closeDocs()
						continue
					}
					u.Escape()
				}
				continue
			}
			if e.State == key.Press {
				if a, ok := u.MatchInText(e, keymap.Editor); ok && a == keymap.EditorShowDocs {
					v.CaretAction(u, a)
					continue
				}
			}
			v.ReadKey(e)
			continue
		}
		if fe, ok := ev.(key.FocusEvent); ok {
			if fe.Focus && u.FocusArea() != uiview.AreaOverview {
				u.SetFocusArea(uiview.AreaPane)
			}
			continue
		}
		if _, ok := ev.(key.EditEvent); !ok || v.caretSaid == sel {
			continue
		}
		v.caretSaid = sel
		if s := v.src.Ship; s != nil && s.Newer {
			u.editorSaid(path.Base(sel)+" is newer on disk", "The commit takes the text you reviewed, not this one. Take Newer in the file's menu in the tree to type here.")
			continue
		}
		if v.goneFromDisk() {
			u.editorSaid(path.Base(sel)+" is deleted on disk", "The diff shows what it held: there is no file to type in.")
			continue
		}
		u.editorSaid("This diff is read-only", "It shows "+v.shownAs(u, sel)+". Jump to Source edits the file in the worktree.")
	}
	area := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
}

func (v *DiffPane) shownAs(u *CodeView, sel string) string {
	switch {
	case v.src.Ship != nil && v.src.Ship.F.Label != "":
		return sel + " " + v.src.Ship.F.Label
	case v.Commit != "":
		return fmt.Sprintf("%s in commit %s", sel, uiview.ShortOID(v.Commit))
	case v.Pr > 0:
		return fmt.Sprintf("%s in pull request #%d", sel, v.Pr)
	case v.Branch:
		if v.scope.All() {
			return sel + " as the last commit has it"
		}
		return sel + " in the commits picked in the Branch window"
	case u.State().Settings.ChangesStaged:
		return sel + " as staged"
	case !v.scope.All():
		return sel + " in the commits picked in the toolbar"
	}
	return sel
}

func (v *DiffPane) CaretHasKeys(s input.Source) bool { return s.Focused(&v.caretKeys) }
