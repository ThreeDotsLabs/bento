package ui

import (
	"gioui.org/font"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
)

type fontFont = font.Font

func (u *UI) openEditorComposer(st *editorState, wt core.Worktree) {
	u.openEditorThreadComposer(st, wt)
}

func languageName(p string) string { return highlight.Language(p) }
