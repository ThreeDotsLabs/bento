package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const moveIntoRows = 6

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
	u.moveIntoKeys(gtx, f, targets)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.LabelledBox("move:into-label", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Into").Layout)),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(targets) == 0 {
				return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No other worktree in this space").Layout(gtx)
			}
			rows := min(len(targets), moveIntoRows)
			h := gtx.Dp(theme.RowHeight) * rows
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			return u.moveFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.MaterialList(gtx, &f.targets, len(targets), func(gtx layout.Context, i int) layout.Dimensions {
					return u.moveTargetRow(gtx, f, targets[i])
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			text, ink := u.moveIntoNote(f, src, files)
			if text == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return layout.Inset{Top: 6}.Layout(gtx, kit.LabelledBox("move:into-note", l.Layout))
		}),
	)
}

func (u *UI) moveIntoKeys(gtx layout.Context, f *moveForm, targets []core.Worktree) {
	at := slices.IndexFunc(targets, func(wt core.Worktree) bool { return wt.ID == f.target })
	if at < 0 {
		return
	}
	tag := f.picks[f.target]
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		to := at + 1
		if e.Name == key.NameUpArrow {
			to = at - 1
		}
		if to < 0 || to >= len(targets) {
			continue
		}
		f.target = targets[to].ID
		gtx.Execute(key.FocusCmd{Tag: f.picks[f.target]})
		return
	}
}

func (u *UI) moveIntoNote(f *moveForm, src core.Worktree, files []gitdiff.File) (string, kit.Colour) {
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
	return u.TreeRowQuiet(gtx, f.picks[wt.ID], "move-into:"+wt.DisplayName(), picked, false, u.focusArea, kit.Colour{}, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ic, c := u.icons.Todo, theme.TextFaint
			if picked {
				ic, c = u.icons.RadioOn, theme.Accent
			}
			status := u.state.WorktreeStatus(wt.ID)
			words := u.moveAgentWords(wt)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, ic, 16, c) }),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, wt.DisplayName())
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.DotWidget(status, words == "no agent")),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(kit.LabelledBox("move-into-agent:"+wt.DisplayName(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)),
			)
		})
	})
}

func (u *UI) MoveIntoFilesItem(id string, wt core.Worktree, paths []string) menus.MenuItem {
	item := menus.MenuItem{Id: id, Label: "Move to Another Worktree…", Action: func() { u.openMoveInto(wt, paths) }}
	if len(paths) == 0 {
		item = item.Unless("no files")
	}
	u.moveIntoOff(&item, wt)
	return item
}

func (u *UI) moveIntoMenuItem(wt core.Worktree) menus.MenuItem {
	item := menus.MenuItem{Id: "move-changes-into", Label: "Move Changes to Another Worktree…", Action: func() { u.openMoveInto(wt, nil) }}
	if d, ok := u.DirtyOf(wt.ID); ok && d.Known && d.Err == "" {
		if d.Files == 0 {
			item.Disabled, item.Hint = true, "no uncommitted changes"
		} else {
			item.Hint = kit.Plural(d.Files, "file", "files")
		}
	}
	u.moveIntoOff(&item, wt)
	return item
}

func (u *UI) moveIntoOff(item *menus.MenuItem, wt core.Worktree) {
	if _, running := u.state.RunningMove(wt.ID); running {
		item.Disabled, item.Hint = true, "moving"
		return
	}
	for _, sp := range u.state.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == wt.ID && len(sp.Worktrees) < 2 {
				item.Disabled, item.Hint = true, "no other worktree"
			}
		}
	}
}
