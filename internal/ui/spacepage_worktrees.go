package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (u *UI) spaceWorktreesPage(gtx layout.Context, p *spacePage) {
	f := &p.d.worktrees
	w := &u.settings.win.sp
	example, ink := "", theme.TextDim
	if pr := f.problem(); pr != "" {
		example, ink = pr, theme.Danger
	} else if place, err := worktree.Place(u.home(), expandHomeUI(u.home(), f.root), f.value(), "feat/login"); err == nil {
		example = "feat/login goes to " + place + ". Worktrees you already have stay where they are."
	}
	p.row(setRow{key: "worktree.path", label: "Where a worktree goes",
		help: "Relative to the main checkout. {{ branch }} is the branch as a folder name, {{ repo }} the repository's.",
		control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.field("field:worktree-path", "", &f.path, worktree.DefaultPath, false)),
				vspace(4),
				layout.Rigid(labelledBox("worktree-path-example", u.noteColour(example, ink))),
			)
		}})
	p.heading("scripts", "Scripts on your Mac", "the repository's, run as you, outside any sandbox")
	for _, sc := range []struct{ key, id, name, when, value string }{
		{"worktree.on-create", "worktree-on-create", "When a worktree is made", "In the new checkout, before its first agent starts.", f.w.OnCreate},
		{"worktree.on-remove", "worktree-on-remove", "When a worktree is removed", "In the checkout, while its files are still there.", f.w.OnRemove},
	} {
		edit := w.click("btn:" + sc.id + "-edit")
		if edit.Clicked(gtx) && f.file.Path != "" {
			path := f.file.Path
			if !f.file.Shared {
				path = localFileOf(path)
			}
			u.openInBento(path, 0)
		}
		what := "Nothing"
		if sc.value != "" {
			what = worktree.ScriptName(sc.value)
		}
		p.row(setRow{key: sc.key, label: sc.name, help: sc.when, control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, labelledBox(sc.id, u.dimMono(what))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, edit, "btn:"+sc.id+"-edit", "Open in Editor")
				}),
			)
		}})
	}
	if p.d.sandbox.spaceID != "" {
		p.add(14, func(gtx layout.Context) layout.Dimensions { return u.scriptsLine(gtx, p.d) }, "mac.script-consent")
	}
}
