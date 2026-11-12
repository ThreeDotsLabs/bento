package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const removeAskListed = 6

func (u *UI) removeWorktree(sp core.Space, wt core.Worktree) {
	if len(sp.Worktrees) == 1 || wt.Removing {
		return
	}
	u.closeWorktrees([]core.Worktree{wt}, core.RemoveWorktree{ID: wt.ID, Undoable: true})
}

func (u *UI) pollRemoveAsk() {
	ask := u.state.RemoveAsk
	if ask == nil || u.dialog.kind != dialogNone {
		return
	}
	u.sink.Push(core.AnswerRemoveAsk{})
	wt, ok := u.worktreeByID(ask.WorktreeID)
	if !ok || wt.Removing {
		return
	}
	u.openConfirm(removeQuestion(*ask, wt))
	u.dialog.deleteBranch.Value = u.state.Settings.RemoveWorktree.DeleteBranch
}

func removeQuestion(ask core.RemoveAsk, wt core.Worktree) confirmSpec {
	name := wt.DisplayName()
	spec := confirmSpec{
		title:   fmt.Sprintf("Remove %s and discard its work?", name),
		message: "This cannot be undone.",
		action:  "Remove and Discard",
		cmd:     core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true},
		branch:  true,
	}
	onBranch := wt.Branch != "" && wt.Branch != "HEAD" && !ask.NoBranch
	if ask.Unread != "" {
		spec.message = fmt.Sprintf("Git could not read this checkout (%s), so what would be lost is not known. This cannot be undone.", ask.Unread)
		return spec
	}
	if len(ask.Files) == 0 {
		spec.cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true}
	}
	if len(ask.Files) == 0 && (len(ask.Commits) == 0 || onBranch) {
		spec.title, spec.action = fmt.Sprintf("Remove %s?", name), "Remove"
		spec.message = "Its tabs and agents will be closed and the checkout removed from disk."
		if ask.Hook != "" {
			spec.message += fmt.Sprintf(" The space's on-remove script runs first (%s), so this cannot be undone.", ask.Hook)
		} else if ask.NoUndo {
			spec.message += " It cannot be set aside for Undo (it is not on its repository's volume), so this cannot be undone."
		}
		if len(ask.Commits) > 0 {
			spec.message += " The commits below stay on its branch."
		}
	}
	if n := len(ask.Files); n > 0 {
		spec.list = append(spec.list, confirmRow{head: true, id: "files", name: plural(n, "uncommitted file", "uncommitted files")})
		spec.list = append(spec.list, askRows("file", ask.Files, statusPath)...)
	}
	if n := len(ask.Commits); n > 0 {
		head := plural(n, "commit", "commits")
		if ask.Base != "" {
			head += " not in " + ask.Base
		}
		spec.list = append(spec.list, confirmRow{head: true, id: "commits", name: head})
		spec.list = append(spec.list, askRows("commit", ask.Commits, func(s string) string { return s })...)
	}
	return spec
}

func askRows(kind string, lines []string, show func(string) string) []confirmRow {
	var rows []confirmRow
	for i, l := range lines {
		if i == removeAskListed {
			rows = append(rows, confirmRow{id: kind + ":more", name: fmt.Sprintf("and %d more", len(lines)-i), stays: true})
			break
		}
		rows = append(rows, confirmRow{id: fmt.Sprintf("%s:%d", kind, i), name: show(l)})
	}
	return rows
}

func statusPath(line string) string {
	if len(line) > 3 {
		line = line[3:]
	}
	if _, to, ok := strings.Cut(line, " -> "); ok {
		line = to
	}
	return strings.Trim(line, `"`)
}
