package settingsview

import (
	"strconv"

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
		line = kit.LabelledBox("worktree-path-example", u.NoteColour("feat/login goes to "+place+"; worktrees you have stay where they are.", theme.TextDim))
	}
	p.NewGroup()
	p.Row(uiview.SetRow{Key: "worktree.path", Label: "Where a worktree goes", More: line,
		Control: fieldAs(420, func(gtx layout.Context) layout.Dimensions {
			return u.lookEditor(gtx, "field:worktree-path", &f.Path, worktree.DefaultPath, true)
		})})
	p.Heading("scripts", "Scripts on your Mac", "")
	for _, sc := range []struct{ key, id, name, when, value string }{
		{"worktree.on-create", "worktree-on-create", "When a worktree is made", "In the new checkout, before its first agent starts.", f.W.OnCreate},
		{"worktree.on-remove", "worktree-on-remove", "When a worktree is removed", "In the checkout, while its files are still there.", f.W.OnRemove},
	} {
		edit := w.Click("btn:" + sc.id + "-edit")
		if edit.Clicked(gtx) && f.file.Path != "" {
			path := f.file.Path
			if !f.file.Shared {
				path = localFileOf(path)
			}
			u.OpenInBento(path, 0)
		}
		what := "Nothing"
		if sc.value != "" {
			what = worktree.ScriptName(sc.value)
		}
		p.Row(uiview.SetRow{Key: sc.key, Label: sc.name, Help: sc.when, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.LabelledBox(sc.id, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, what)
					if sc.value == "" {
						l.Color = theme.TextDim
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
	if sp, ok := u.State().Space(p.D.Target()); ok && p.D.Sandbox().spaceID != "" {
		c := w.Click("btn:runs-on-mac")
		if c.Clicked(gtx) {
			u.ShowSpacePage(sp, uiview.SpaceTabScripts)
		}
		said := "Each asks first, with its text"
		if n := AllowedScripts(u.State().Sandboxing, sp.Repo()); n > 0 {
			said = strconv.Itoa(n) + " allowed, each for its text"
		}
		p.InGroup(func(gtx layout.Context) layout.Dimensions {
			return u.Area("space-scripts", func(gtx layout.Context) layout.Dimensions {
				return u.LookRowView(gtx, LookRow{ID: "space-scripts-row", Label: "What you answered", Control: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.PlainValue(said, true)),
						kit.Hspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.moreLink(gtx, c, "btn:runs-on-mac", "Runs on Your Mac")
						}),
					)
				}})
			})(gtx)
		}, "mac.script-consent")
	}
}
