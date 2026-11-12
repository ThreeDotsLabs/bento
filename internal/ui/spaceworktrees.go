package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type worktreesForm struct {
	root       string
	file       sandbox.RepoFile
	w          spacefile.Worktree
	path       widget.Editor
	loaded     string
	home       string
	forProject bool
	edits      [2]widget.Clickable
}

func (f *worktreesForm) load(u *UI, root string, file sandbox.RepoFile) {
	*f = worktreesForm{root: root, home: u.home(), file: file, forProject: file.Shared}
	f.path.SingleLine, f.path.Submit = true, true
	if u.sandbox != nil && root != "" {
		w, mine, _ := u.sandbox.SpaceWorktree(root)
		f.w = w
		if mine {
			f.forProject = false
		}
	}
	f.path.SetText(f.w.Path)
	f.loaded = f.w.Path
}

func (f *worktreesForm) value() string { return strings.TrimSpace(f.path.Text()) }

func (f *worktreesForm) problem() string {
	if _, err := worktree.Place(f.home, expandHomeUI(f.home, f.root), f.value(), "feat/login"); err != nil {
		return err.Error()
	}
	return ""
}

func (f *worktreesForm) commands(spacePath string) []core.Command {
	if f.value() == f.loaded || f.problem() != "" {
		return nil
	}
	return []core.Command{core.SaveSpaceWorktree{Path: spacePath, WorktreePath: f.value(), Project: f.forProject}}
}

func (u *UI) spaceWorktreesBody(gtx layout.Context, d *dialogState) layout.Dimensions {
	f := &d.worktrees
	for i := range f.edits {
		if f.edits[i].Clicked(gtx) && f.file.Path != "" {
			path := f.file.Path
			if !f.file.Shared {
				path = localFileOf(path)
			}
			u.openInBento(path, 0)
		}
	}
	example, colour := "", theme.TextDim
	if p := f.problem(); p != "" {
		example, colour = p, theme.Danger
	} else if place, err := worktree.Place(f.home, expandHomeUI(f.home, f.root), f.value(), "feat/login"); err == nil {
		example = "feat/login goes to " + place + ". Worktrees you already have stay where they are."
	}
	script := func(i int, id, name, when, value string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			what := "nothing"
			if value != "" {
				what = worktree.ScriptName(value) + " · on your Mac: asks the first time, for its text"
			}
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, name).Layout),
							layout.Rigid(labelledBox(id, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, what).Layout)),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when).Layout),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &f.edits[i], "btn:"+id+"-edit", "Edit in file")
					}),
				)
			})
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(u.fieldWithHint("field:worktree-path", "Where a worktree goes", &f.path, worktree.DefaultPath,
			labelledBox("worktree-path-example", func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, colour, example)
				l.MaxLines = 0
				return l.Layout(gtx)
			}))),
		vspace(4),
		layout.Rigid(u.note("Relative to the main checkout. {{ branch }} is the branch as a folder name, {{ repo }} the repository's.")),
		vspace(10),
		layout.Rigid(hline(theme.BorderLight)),
		vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.scriptsLine(gtx, d) }),
		vspace(4),
		layout.Rigid(script(0, "worktree-on-create", "When a worktree is created", "worktree.on-create · runs in the new checkout, before its first agent starts", f.w.OnCreate)),
		layout.Rigid(script(1, "worktree-on-remove", "Before a worktree is removed", "worktree.on-remove · runs in the checkout, while its files are still there", f.w.OnRemove)),
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
