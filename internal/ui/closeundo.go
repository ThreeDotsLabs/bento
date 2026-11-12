package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type closeUndoKey struct {
	notice core.ID
	target any
	mark   uint64
	typed  bool
	menu   bool
}

func (u *UI) closeUndoNotice(now time.Time) (core.Notice, bool) {
	if u.quiet || u.overviewOpen() || u.modal() != "" {
		return core.Notice{}, false
	}
	for i := len(u.state.Notices) - 1; i >= 0; i-- {
		n := u.state.Notices[i]
		if n.Kind != core.CloseNoticeKind || n.Hidden || len(n.Actions) == 0 {
			continue
		}
		if n.Held || n.Until.IsZero() || now.Before(n.Until) {
			return n, true
		}
	}
	return core.Notice{}, false
}

func (u *UI) textTarget(field event.Tag) any {
	if field != nil {
		return field
	}
	if st, _, ok := u.activeEditor(); ok && u.editorFocused() {
		return st
	}
	if st := u.diff.edit.st; st != nil && u.diffEditFocused() {
		return st
	}
	return nil
}

func (u *UI) trackCloseUndo(gtx layout.Context, field event.Tag) bool {
	k := &u.closeUndo
	n, ok := u.closeUndoNotice(gtx.Now)
	if !ok {
		*k = closeUndoKey{}
		return false
	}
	target, mark := u.textTarget(field), u.typedMark(field)
	switch {
	case k.notice != n.ID:
		*k = closeUndoKey{notice: n.ID, target: target, mark: mark}
	case target != k.target:
		k.target, k.mark = target, mark
	case target != nil && mark != k.mark:
		k.typed = true
	}
	return !k.typed
}

func (u *UI) closeUndoArmed(n core.Notice) bool {
	k := u.closeUndo
	return k.notice == n.ID && !k.typed
}

func (u *UI) isUndoCloseFilter(f key.Filter) bool {
	for _, c := range u.km().Chord(keymap.UndoClose).Filters() {
		if c == f {
			return true
		}
	}
	return false
}

func (u *UI) undoCloseKey(now time.Time) {
	n, ok := u.closeUndoNotice(now)
	if !ok || !u.closeUndoArmed(n) {
		return
	}
	u.sink.Push(core.DismissNotice{ID: n.ID})
	u.runCommand(n.Actions[0].Cmd)
	u.closeUndo = closeUndoKey{}
}

func closeUndoMenuTitle(n core.Notice) string {
	if len(n.TabIDs) > 1 {
		return fmt.Sprintf("Undo Close %d Tabs", len(n.TabIDs))
	}
	return `Undo Close "` + strings.TrimPrefix(n.Title, "Closed ") + `"`
}

func (u *UI) EditUndoMenu() (title string, shown, enabled bool) {
	if u.overviewOpen() {
		return u.OverviewUndoMenu()
	}
	if n, ok := u.closeUndoNotice(u.now); ok && u.closeUndoArmed(n) {
		return closeUndoMenuTitle(n), true, true
	}
	return "Undo", false, false
}

func (u *UI) EditUndo() {
	if u.overviewOpen() {
		u.UndoOverview()
		return
	}
	u.closeUndo.menu = true
}

func (u *UI) followMenuUndoClose(now time.Time) {
	if u.closeUndo.menu {
		u.closeUndo.menu = false
		u.undoCloseKey(now)
	}
}

func (u *UI) closeNoticeAction(gtx layout.Context, n core.Notice, i int, a core.NoticeAction, c *widget.Clickable, id string) layout.Dimensions {
	if a.Quiet {
		tip := "Ends its process now. " + u.hint(keymap.CloseTabNow) + " closes a tab without the wait."
		return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.tipped(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, c, id, a.Label)
			})
		})
	}
	armed := i == 0 && u.closeUndoArmed(n)
	hint := ""
	if armed {
		hint = u.hint(keymap.UndoClose)
	}
	return u.tipped(gtx, id, closeUndoTip(n, armed, u.hint(keymap.UndoClose), u.hint(keymap.ReopenClosedTab)), func(gtx layout.Context) layout.Dimensions {
		return u.chordButton(gtx, c, id, a.Label, hint, !a.Plain)
	})
}

func closeUndoTip(n core.Notice, armed bool, undoKey, reopenKey string) string {
	what, keys := "Brings it back, still running", []string{}
	if len(n.TabIDs) > 1 {
		what = "Brings them back, still running"
	}
	if armed && undoKey != "" {
		keys = append(keys, undoKey)
	}
	if len(n.TabIDs) <= 1 && reopenKey != "" {
		keys = append(keys, reopenKey)
	}
	if len(keys) == 0 {
		return what
	}
	return what + " · " + strings.Join(keys, " or ")
}

func (u *UI) paneMatch(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool) {
	a, ok := u.km().Match(e, scopes...)
	if ok && a == keymap.UndoClose {
		return "", false
	}
	return a, ok
}
