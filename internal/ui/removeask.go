package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const removeAskListed = 6

func (u *UI) RemoveWorktree(sp core.Space, wt core.Worktree) {
	if len(sp.Worktrees) == 1 || wt.Removing {
		return
	}
	u.CloseWorktrees([]core.Worktree{wt}, core.RemoveWorktree{ID: wt.ID, Undoable: true})
}

func (u *UI) pollRemoveAsk() {
	ask := u.state.RemoveAsk
	if ask == nil || u.dialog.kind != uiview.DialogNone {
		return
	}
	u.sink.Push(core.AnswerRemoveAsk{})
	wt, ok := u.WorktreeByID(ask.WorktreeID)
	if !ok || wt.Removing {
		return
	}
	u.OpenConfirm(removeQuestion(*ask, wt))
	if ask.BranchSet {
		u.dialog.deleteBranch.Value = ask.DeleteBranch
	}
}

func removeQuestion(ask core.RemoveAsk, wt core.Worktree) uiview.ConfirmSpec {
	name := wt.DisplayName()
	spec := uiview.ConfirmSpec{
		Title:      fmt.Sprintf("Remove %s and lose its work?", name),
		Message:    "This can't be undone.",
		Action:     "Remove " + name,
		Cmd:        core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true},
		Branch:     true,
		BranchName: wt.Branch,
	}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		spec.BranchName = name
	}
	onBranch := wt.Branch != "" && wt.Branch != "HEAD" && !ask.NoBranch
	if ask.Unread != "" {
		spec.Message = fmt.Sprintf("Git could not read this checkout (%s), so what would be lost is not known. This can't be undone.", ask.Unread)
		return spec
	}
	if len(ask.Files) == 0 {
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true}
	}
	kept := len(ask.Files) == 0 && (len(ask.Commits) == 0 || onBranch)
	if kept {
		spec.Title = fmt.Sprintf("Remove %s?", name)
		spec.Message = "Its tabs and agents will be closed and the checkout removed from disk."
		if ask.Hook != "" {
			spec.Message += fmt.Sprintf(" The space's on-remove script runs first (%s), so this can't be undone.", ask.Hook)
		} else if ask.NoUndo {
			spec.Message += " It can't be set aside for Undo (it is not on its repository's volume), so this can't be undone."
		}
		if len(ask.Commits) > 0 {
			spec.Message += " The commits below stay on its branch."
		}
		spec.Plain = ask.Hook == ""
		if ask.Hook == "" && !ask.NoUndo {
			spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true, Undoable: true, Confirmed: true}
		}
	}
	if n := len(ask.Files); n > 0 {
		lines, ids := askLines("file", ask.Files, statusPath)
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "files", Kind: "Uncommitted", Lost: true, Lines: lines, LineIds: ids})
	}
	if n := len(ask.Commits); n > 0 {
		kind := "Not in a branch"
		if ask.Base != "" {
			kind = "Not in " + ask.Base
		}
		lines, ids := askLines("commit", ask.Commits, func(s string) string { return s })
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "commits", Kind: kind, Lost: !kept, Lines: lines, LineIds: ids})
	}
	return spec
}

func askLines(kind string, lines []string, show func(string) string) (out, ids []string) {
	for i, l := range lines {
		if i == removeAskListed {
			out = append(out, fmt.Sprintf("and %d more", len(lines)-i))
			ids = append(ids, kind+":more")
			break
		}
		out = append(out, show(l))
		ids = append(ids, fmt.Sprintf("%s:%d", kind, i))
	}
	return out, ids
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
