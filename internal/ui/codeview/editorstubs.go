package codeview

import (
	"gioui.org/font"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
)

type fontFont = font.Font

func (u *CodeView) openEditorComposer(st *EditorState, wt core.Worktree) {
	u.openEditorThreadComposer(st, wt)
}

func LanguageName(p string) string { return highlight.Language(p) }
