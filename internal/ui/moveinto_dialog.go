package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const moveIntoRows = 4

func (u *UI) openMoveInto(wt core.Worktree, only []string) {
	u.openMoveChanges(wt, only)
	f := &u.dialog.mc
	f.into = true
	f.targets.Axis = layout.Vertical
	f.picks = map[core.ID]*widget.Clickable{}
	targets := u.moveTargets(f)
	for _, t := range targets {
		if t.ID == wt.Parent {
			f.target = t.ID
		}
	}
	if f.target == "" && len(targets) == 1 {
		f.target = targets[0].ID
	}
}

func (u *UI) moveTargets(f *moveForm) []core.Worktree {
	sp, src, ok := u.moveSource(f)
	if !ok {
		return nil
	}
	var out []core.Worktree
	for _, w := range sp.Worktrees {
		if w.ID != src.ID && !w.Removing {
			out = append(out, w)
		}
	}
	return out
}

func (u *UI) moveClashes(f *moveForm, files []gitdiff.File) (clash []string, loaded bool) {
	if f.target == "" || u.changes == nil {
		return nil, false
	}
	ch, ok := u.changes.Changes(f.target)
	if !ok {
		return nil, false
	}
	for _, file := range f.ticked(files) {
		if slices.ContainsFunc(ch.Files, func(t gitdiff.File) bool { return t.Path == file.Path }) {
			clash = append(clash, file.Path)
		}
	}
	return clash, true
}

func (u *UI) moveIntoReady(d *dialogState) bool {
	f := &d.mc
	files, ok := u.moveFiles(f)
	if !ok || len(f.ticked(files)) == 0 || f.target == "" {
		return false
	}
	if !slices.ContainsFunc(u.moveTargets(f), func(w core.Worktree) bool { return w.ID == f.target }) {
		return false
	}
	_, loaded := u.moveClashes(f, files)
	return loaded
}

func (u *UI) moveIntoConflicts(d *dialogState) bool {
	if !d.mc.into {
		return false
	}
	files, _ := u.moveFiles(&d.mc)
	clash, _ := u.moveClashes(&d.mc, files)
	return len(clash) > 0
}

func (u *UI) moveAgentWords(wt core.Worktree) string {
	var names []string
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID && !slices.Contains(names, ag.Name) {
			names = append(names, ag.Name)
		}
	}
	if len(names) == 0 {
		return "no agent"
	}
	return strings.Join(names, ", ") + " " + u.state.WorktreeStatus(wt.ID).String()
}

func (u *UI) moveIntoForm(gtx layout.Context, d *dialogState, src core.Worktree, files []gitdiff.File) layout.Dimensions {
	f := &d.mc
	targets := u.moveTargets(f)
	for _, t := range targets {
		c := f.picks[t.ID]
		if c == nil {
			c = &widget.Clickable{}
			f.picks[t.ID] = c
		}
		if c.Clicked(gtx) {
			f.target = t.ID
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(labelledBox("move:into-label", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Into").Layout)),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(targets) == 0 {
				return u.label(theme.FontUI, theme.TextSize, theme.TextDim, "No other worktree in this space").Layout(gtx)
			}
			rows := min(len(targets), moveIntoRows)
			h := gtx.Dp(theme.RowHeight) * rows
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			return u.moveFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.materialList(gtx, &f.targets, len(targets), func(gtx layout.Context, i int) layout.Dimensions {
					return u.moveTargetRow(gtx, f, targets[i])
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			text, ink := u.moveIntoNote(f, src, files)
			if text == "" {
				return layout.Dimensions{}
			}
			l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 0
			return layout.Inset{Top: 6}.Layout(gtx, labelledBox("move:into-note", l.Layout))
		}),
	)
}

func (u *UI) moveIntoNote(f *moveForm, src core.Worktree, files []gitdiff.File) (string, colour) {
	if f.target == "" {
		return "Pick the worktree the changes go into.", theme.TextDim
	}
	target, ok := u.state.Worktree(f.target)
	if !ok {
		return "", theme.TextDim
	}
	clash, loaded := u.moveClashes(f, files)
	switch {
	case !loaded:
		return "Reading " + target.DisplayName() + "'s changes…", theme.TextDim
	case len(clash) > 0:
		return fmt.Sprintf("%s has uncommitted changes in %s already. Move with Conflicts merges the two, with git's conflict markers where both changed the same lines; or untick %s.", target.DisplayName(), strings.Join(clash, ", "), map[bool]string{true: "it", false: "them"}[len(clash) == 1]), theme.Danger
	}
	told := "Its agent is told which files arrived."
	if u.moveAgentWords(target) == "no agent" {
		told = "No agent works there to be told."
	}
	return fmt.Sprintf("They arrive in %s uncommitted, beside its own changes. %s", target.DisplayName(), told), theme.TextDim
}

func (u *UI) moveTargetRow(gtx layout.Context, f *moveForm, wt core.Worktree) layout.Dimensions {
	picked := f.target == wt.ID
	return u.treeRowQuiet(gtx, f.picks[wt.ID], "move-into:"+wt.DisplayName(), picked, false, u.focusArea, colour{}, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ic, c := u.icons.todo, theme.TextFaint
			if picked {
				ic, c = u.icons.radioOn, theme.Accent
			}
			status := u.state.WorktreeStatus(wt.ID)
			words := u.moveAgentWords(wt)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, ic, 16, c) }),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSize, theme.Text, wt.DisplayName())
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				hspace(theme.Pad),
				layout.Rigid(u.dotWidget(status, words == "no agent")),
				hspace(theme.PadSmall),
				layout.Rigid(labelledBox("move-into-agent:"+wt.DisplayName(), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout)),
			)
		})
	})
}

func (u *UI) moveIntoFilesItem(id string, wt core.Worktree, paths []string) menuItem {
	item := menuItem{id: id, label: "Move to Another Worktree…", disabled: len(paths) == 0, action: func() { u.openMoveInto(wt, paths) }}
	u.moveIntoOff(&item, wt)
	return item
}

func (u *UI) moveIntoMenuItem(wt core.Worktree) menuItem {
	item := menuItem{id: "move-changes-into", label: "Move Changes to Another Worktree…", action: func() { u.openMoveInto(wt, nil) }}
	if d, ok := u.dirtyOf(wt.ID); ok && d.Known && d.Err == "" {
		if d.Files == 0 {
			item.disabled, item.hint = true, "no uncommitted changes"
		} else {
			item.hint = plural(d.Files, "file", "files")
		}
	}
	u.moveIntoOff(&item, wt)
	return item
}

func (u *UI) moveIntoOff(item *menuItem, wt core.Worktree) {
	if _, running := u.state.RunningMove(wt.ID); running {
		item.disabled, item.hint = true, "moving"
		return
	}
	for _, sp := range u.state.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == wt.ID && len(sp.Worktrees) < 2 {
				item.disabled, item.hint = true, "no other worktree"
			}
		}
	}
}
