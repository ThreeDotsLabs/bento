package codeview

import (
	"path"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (v *EditorPane) sayBlocked(u *CodeView, st *EditorState, a keymap.Action) {
	switch a {
	case keymap.EditorReformat, keymap.EditorReformatFile:
		if why := u.formatWhy(st); why != "" && st.Buf != nil {
			u.saidAtCaret(st, st.Caret(), why, "")
		}
	}
}

func (v *EditorPane) blameWhy(u *CodeView, st *EditorState) string {
	switch {
	case u.blameSrc() == nil || v.hosted || st.rev != "":
		return ""
	case st.theirs:
		return "The disk's side of a conflict has no history"
	}
	if _, _, pane, ok := u.State().Pane(st.paneID); ok && pane.Scratch {
		return path.Base(st.Path) + " is outside the worktree: git has no history of it"
	}
	if u.EditorSrc().Untracked(st.Wt, st.Path) {
		return notTracked(st.Path)
	}
	return ""
}

func notTracked(p string) string {
	return "git doesn't track " + path.Base(p) + " yet: it has no history"
}
