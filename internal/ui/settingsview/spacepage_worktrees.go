package settingsview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (u *SettingsView) spaceWorktreesPage(gtx layout.Context, p *SpacePage) {
	f := p.D.Worktrees()
	w := &u.Settings.Win.Sp
	var line layout.Widget
	if pr := f.problem(); pr != "" {
		line = kit.LabelledBox("worktree-path-example", u.NoteColour(pr, theme.Danger))
	} else if place, err := worktree.Place(u.Home(), uiview.ExpandHomeUI(u.Home(), f.root), f.value(), "feat/login"); err == nil {
		line = kit.LabelledBox("worktree-path-example", u.NoteColour("feat/login goes to "+place+". Worktrees you have stay where they are.", theme.TextDim))
	}
	p.NewGroup()
	p.Row(uiview.SetRow{Key: "worktree.path", Label: "A new worktree goes to", LineW: line, KeepLine: true,
		Control: fieldAs(420, func(gtx layout.Context) layout.Dimensions {
			return u.lookEditor(gtx, "field:worktree-path", &f.Path, worktree.DefaultPath, kit.FieldCode)
		})})
	p.HeadingWith("scripts", "Scripts on your Mac", u.scriptsAnswered(gtx, p))
	for _, sc := range []struct{ key, id, name, when, value string }{
		{"worktree.on-create", "worktree-on-create", "When a worktree is made", "In the new checkout, before its first agent starts. Written in the space's file as worktree.on-create.", f.W.OnCreate},
		{"worktree.on-remove", "worktree-on-remove", "When a worktree is removed", "In the checkout, while its files are still there. Written in the space's file as worktree.on-remove.", f.W.OnRemove},
	} {
		edit := w.Click("btn:" + sc.id + "-edit")
		if edit.Clicked(gtx) && f.file.Path != "" {
			path := f.file.Path
			if !f.file.Shared {
				path = localFileOf(path)
			}
			u.OpenInBento(path, 0)
		}
		what := "None"
		if sc.value != "" {
			what = worktree.ScriptName(sc.value)
		}
		p.Row(uiview.SetRow{Key: sc.key, Label: sc.name, Help: sc.when, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.LabelledBox(sc.id, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, what)
					if sc.value == "" {
						l = u.Label(theme.FontUI, theme.TextSize, theme.TextDim, what)
					}
					l.MaxLines = 2
					return l.Layout(gtx)
				})),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.rowButton(gtx, edit, "btn:"+sc.id+"-edit", "Open in Editor")
				}),
			)
		}})
	}
}

func (u *SettingsView) scriptsAnswered(gtx layout.Context, p *SpacePage) layout.Widget {
	sp, ok := u.State().Space(p.D.Target())
	if !ok || p.D.Sandbox().spaceID == "" {
		return nil
	}
	c := u.Settings.Win.Sp.Click("btn:runs-on-mac")
	if c.Clicked(gtx) {
		u.ShowSpacePage(sp, uiview.SpaceTabScripts)
	}
	said := "Each asks first, with its text."
	if n := AllowedScripts(u.State().Sandboxing, sp.Repo()); n > 0 {
		said = kit.Plural(n, "script", "scripts") + " allowed, each for its text."
	}
	return u.Area("space-scripts", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, said).Layout),
			kit.Hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.moreLink(gtx, c, "btn:runs-on-mac", uiview.SpaceTabName(uiview.SpaceTabScripts))
			}),
		)
	})
}
