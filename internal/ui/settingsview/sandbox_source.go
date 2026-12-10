package settingsview

import (
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) settingsFrom(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	project, ink := "not there yet: saving for the project writes it, to commit", theme.TextDim
	switch {
	case f.repoErr != nil:
		project, ink = spacefile.ProblemOf(f.repoErr).String(), theme.Danger
	case f.repo.Shared && f.repo.By != "":
		project = "committed by " + f.repo.By + " " + f.repo.When + " · agents can't change it: .bento is read-only in every sandbox"
	case f.repo.Shared:
		project = "not committed yet · agents can't change it: .bento is read-only in every sandbox"
	}
	mine := "yours alone: git ignores it, and its keys win over the project's"
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Save changes for").Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.spaceID == "" || !f.repo.Found {
						return layout.Dimensions{}
					}
					return u.Link(gtx, &f.openFile, "btn:sandbox-open-file", "Open the file")
				}),
			)
		}),
		kit.Vspace(4),
		layout.Rigid(u.fromRow(&f.fromRows[0], "sandbox-save:project", "The project: .bento/space.yml", project, ink, f.forProject, false)),
		layout.Rigid(u.fromRow(&f.fromRows[1], "sandbox-save:mine", "Only me: .bento/space.local.yml", mine, theme.TextDim, !f.forProject, false)),
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) fromRow(c *widget.Clickable, label, name, detail string, ink color.NRGBA, on, disabled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		colour := theme.Text
		if disabled {
			colour = theme.TextFaint
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.sbRadio(gtx, on, disabled) })
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, colour, name).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, detail)
								l.MaxLines = 0
								return l.Layout(gtx)
							}),
						)
					}),
				)
			})
		}
		if disabled {
			return kit.LabelledBox(label, row)(gtx)
		}
		return c.Layout(gtx, kit.LabelledBox(label, row))
	}
}

func (u *SettingsView) updateSettingsFrom(gtx layout.Context, f *SandboxForm) {
	if f.fromRows[0].Clicked(gtx) {
		f.forProject = true
	}
	if f.fromRows[1].Clicked(gtx) {
		f.forProject = false
	}
	if f.openFile.Clicked(gtx) && f.repo.Path != "" {
		path := f.repo.Path
		if !f.repo.Shared {
			path = localFileOf(path)
		}
		u.OpenInBento(path, 0)
	}
}

func localFileOf(project string) string {
	const ext = ".yml"
	if len(project) > len(ext) && project[len(project)-len(ext):] == ext {
		return project[:len(project)-len(ext)] + ".local" + ext
	}
	return project
}

func (u *SettingsView) originTag(f *SandboxForm, o sandbox.Option) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !f.following() {
			return layout.Dimensions{}
		}
		text, colour, which := "from the project", theme.TextDim, "repository"
		if slices.Contains(sandbox.ChangedParts(f.repo.Project, f.Sb), o) {
			text, colour, which = "only me", theme.Accent, "mine"
		}
		return layout.Inset{Top: 2}.Layout(gtx, kit.LabelledBox("sandbox-origin:"+string(o)+":"+which, u.Label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout))
	}
}

func (u *SettingsView) RepoFile(root string) (sandbox.RepoFile, error) {
	if u.Sandbox() == nil || root == "" {
		return sandbox.RepoFile{}, nil
	}
	return u.Sandbox().RepoSandbox(root)
}
