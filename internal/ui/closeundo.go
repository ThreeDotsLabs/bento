package ui

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type closeUndoKey struct {
	notice core.ID
	target any
	mark   uint64
	typed  bool
	inText bool
	menu   bool
}

func (u *UI) closeUndoNotice(now time.Time) (core.Notice, bool) {
	if u.Quiet || u.OverviewOpen() || u.Modal() != "" {
		return core.Notice{}, false
	}
	for i := len(u.state.Notices) - 1; i >= 0; i-- {
		n := u.state.Notices[i]
		if !hasUndo(n) || n.Hidden {
			continue
		}
		if n.Held || n.Until.IsZero() || now.Before(n.Until) {
			return n, true
		}
	}
	return u.cardUndoNotice(now)
}

const cardUndoPrefix = "card-undo:"

func (u *UI) cardUndoNotice(now time.Time) (core.Notice, bool) {
	if n, ok := u.startMovedUndoNotice(now); ok {
		return n, true
	}
	var best *core.ApprovalCard
	for i := range u.state.Approvals {
		c := &u.state.Approvals[i]
		undoable := c.State == core.CardRejected && c.RejectUndoable(now) || c.ProposalUndoable(now) && u.ProposalDone(*c)
		if undoable && (best == nil || c.Decided.After(best.Decided)) {
			best = c
		}
	}
	if best == nil {
		return core.Notice{}, false
	}
	if best.State == core.CardDone {
		return core.Notice{ID: core.ID(cardUndoPrefix) + best.ID, Title: "Settings Change",
			Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.UndoProposal{CardID: best.ID, At: now}}}}, true
	}
	return core.Notice{ID: core.ID(cardUndoPrefix) + best.ID, Title: "Discard",
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.UndoReject{CardID: best.ID, At: now}}}}, true
}

func (u *UI) textTarget(field event.Tag) any {
	if field != nil {
		return field
	}
	if st, _, ok := u.ActiveEditor(); ok && u.EditorFocused() {
		return st
	}
	if st := u.diff.Edit.St; st != nil && u.DiffEditFocused() {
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
	k.inText = target != nil
	return !k.typed && !k.inText
}

func (u *UI) closeUndoArmed(n core.Notice) bool {
	k := u.closeUndo
	return k.notice == n.ID && !k.typed && !k.inText && !u.keyIsThePrograms(keymap.UndoClose)
}

func (u *UI) isUndoCloseFilter(f key.Filter) bool {
	for _, c := range u.Km().Chord(keymap.UndoClose).Filters() {
		if c == f {
			return true
		}
	}
	return false
}

func (u *UI) undoCloseKey(now time.Time) {
	if _, ok := u.spacesUndoFirst(now); ok {
		u.UndoSpacesMove()
		return
	}
	n, ok := u.closeUndoNotice(now)
	if !ok || !u.closeUndoArmed(n) {
		return
	}
	if strings.HasPrefix(string(n.ID), cardUndoPrefix) {
		u.sink.Push(n.Actions[0].Cmd)
	} else {
		u.noticeUndo(n)
	}
	u.closeUndo = closeUndoKey{}
}

func pasteUndoMenuTitle(u core.UndoPaste) string {
	verb := map[core.PasteOp]string{core.PasteOpMove: "Move", core.PasteOpCopy: "Copy"}[u.Op]
	switch {
	case u.Op == core.PasteOpDuplicate:
		return "Undo Duplicate"
	case u.Op == core.PasteOpRename:
		return "Undo Rename"
	case len(u.Files) > 1:
		return fmt.Sprintf("Undo %s of %d Items", verb, len(u.Files))
	case len(u.Files) == 1:
		return fmt.Sprintf(`Undo %s of "%s"`, verb, path.Base(u.Files[0].To))
	}
	return "Undo " + verb
}

func closeUndoMenuTitle(n core.Notice) string {
	if n.Kind == core.DeleteNoticeKind {
		if r, ok := n.Actions[0].Cmd.(core.RestoreDeleted); ok && len(r.Files) > 1 {
			return fmt.Sprintf("Undo Delete %d Items", len(r.Files))
		}
		return `Undo Delete "` + strings.TrimPrefix(n.Title, "Deleted ") + `"`
	}
	if n.Kind == core.PasteNoticeKind {
		if u, ok := n.Actions[0].Cmd.(core.UndoPaste); ok {
			return pasteUndoMenuTitle(u)
		}
	}
	if strings.HasPrefix(string(n.ID), cardUndoPrefix) {
		return "Undo " + n.Title
	}
	if n.Kind != core.CloseNoticeKind {
		title := []rune(n.Title)
		if len(title) > undoMenuTitle {
			title = append(title[:undoMenuTitle-1], '…')
		}
		return `Undo "` + string(title) + `"`
	}
	if len(n.TabIDs) > 1 {
		return fmt.Sprintf("Undo Close %d Tabs", len(n.TabIDs))
	}
	return `Undo Close "` + strings.TrimPrefix(n.Title, "Closed ") + `"`
}

const undoMenuTitle = 48

func hasUndo(n core.Notice) bool {
	return undoOf(n) >= 0 || n.Open != nil && n.OpenLabel == "Undo"
}

func (u *UI) EditUndoMenu() (title string, shown, enabled bool) {
	if u.OverviewOpen() {
		return u.OverviewUndoMenu()
	}
	if name, ok := u.spacesUndoFirst(u.now); ok {
		return "Undo " + name, true, true
	}
	if n, ok := u.closeUndoNotice(u.now); ok && u.closeUndoArmed(n) {
		return closeUndoMenuTitle(n), true, true
	}
	return "Undo", false, false
}

func (u *UI) EditUndo() {
	if u.OverviewOpen() {
		u.UndoOverview()
		return
	}
	u.closeUndo.menu = true
}

func (u *UI) spacesUndoArmed() bool {
	name, _ := u.SpacesUndoNext()
	return name != "" && u.focusArea == uiview.AreaSpaces && !u.OverviewOpen()
}

func (u *UI) spacesUndoFirst(now time.Time) (string, bool) {
	if u.focusArea != uiview.AreaSpaces || u.OverviewOpen() || u.Modal() != "" {
		return "", false
	}
	name, notices := u.SpacesUndoNext()
	if name == "" {
		return "", false
	}
	if n, ok := u.closeUndoNotice(now); ok && u.closeUndoArmed(n) {
		if i := slices.IndexFunc(u.state.Notices, func(x core.Notice) bool { return x.ID == n.ID }); i >= notices {
			return "", false
		}
	}
	return name, true
}

func (u *UI) followMenuUndoClose(now time.Time) {
	if u.closeUndo.menu {
		u.closeUndo.menu = false
		u.undoCloseKey(now)
	}
}

func (u *UI) PaneMatch(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool) {
	a, ok := u.Km().Match(e, scopes...)
	if ok && a == keymap.UndoClose {
		return "", false
	}
	return a, ok
}
