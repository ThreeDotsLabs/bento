package settingsview

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type WorktreesForm struct {
	root       string
	file       sandbox.RepoFile
	W          spacefile.Worktree
	Path       widget.Editor
	Loaded     string
	home       string
	ForProject bool
	edits      [2]widget.Clickable
}

func (f *WorktreesForm) load(u *SettingsView, root string, file sandbox.RepoFile) {
	*f = WorktreesForm{root: root, home: u.Home(), file: file, ForProject: file.Shared}
	f.Path.SingleLine, f.Path.Submit = true, true
	if u.Sandbox() != nil && root != "" {
		w, mine, _ := u.Sandbox().SpaceWorktree(root)
		f.W = w
		if mine {
			f.ForProject = false
		}
	}
	f.Path.SetText(f.W.Path)
	f.Loaded = f.W.Path
}

func (f *WorktreesForm) value() string { return strings.TrimSpace(f.Path.Text()) }

func (f *WorktreesForm) problem() string {
	if _, err := worktree.Place(f.home, uiview.ExpandHomeUI(f.home, f.root), f.value(), "feat/login"); err != nil {
		return err.Error()
	}
	return ""
}

func (f *WorktreesForm) commands(spacePath string) []core.Command {
	if f.value() == f.Loaded || f.problem() != "" {
		return nil
	}
	return []core.Command{core.SaveSpaceWorktree{Path: spacePath, WorktreePath: f.value(), Project: f.ForProject}}
}

func (u *SettingsView) spaceWorktreesBody(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	f := d.Worktrees()
	for i := range f.edits {
		if f.edits[i].Clicked(gtx) && f.file.Path != "" {
			path := f.file.Path
			if !f.file.Shared {
				path = localFileOf(path)
			}
			u.OpenInBento(path, 0)
		}
	}
	example, colour := "", theme.TextDim
	if p := f.problem(); p != "" {
		example, colour = p, theme.Danger
	} else if place, err := worktree.Place(f.home, uiview.ExpandHomeUI(f.home, f.root), f.value(), "feat/login"); err == nil {
		example = "feat/login goes to " + place + ". Worktrees you already have stay where they are."
	}
	script := func(i int, id, name, when, value string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			what := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "nothing").Layout
			if value != "" {
				what = kit.OneLine(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, worktree.ScriptName(value)),
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · on your Mac: asks the first time, for its text"))
			}
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout),
							layout.Rigid(kit.LabelledBox(id, what)),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when).Layout),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.edits[i], "btn:"+id+"-edit", "Edit in file")
					}),
				)
			})
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(u.fieldWithHint("field:worktree-path", "Where a worktree goes", &f.Path, worktree.DefaultPath,
			kit.LabelledBox("worktree-path-example", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, colour, example)
				l.MaxLines = 0
				return l.Layout(gtx)
			}))),
		kit.Vspace(4),
		layout.Rigid(u.note("Relative to the main checkout. {{ branch }} is the branch as a folder name, {{ repo }} the repository's.")),
		kit.Vspace(10),
		layout.Rigid(kit.Hline(theme.BorderLight)),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.scriptsLine(gtx, d) }),
		kit.Vspace(4),
		layout.Rigid(script(0, "worktree-on-create", "When a worktree is created", "worktree.on-create · runs in the new checkout, before its first agent starts", f.W.OnCreate)),
		layout.Rigid(script(1, "worktree-on-remove", "Before a worktree is removed", "worktree.on-remove · runs in the checkout, while its files are still there", f.W.OnRemove)),
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
