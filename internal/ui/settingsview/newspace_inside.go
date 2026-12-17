package settingsview

import (
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type draftInside struct {
	useRoot, keep          widget.Clickable
	kept                   string
	from, root, pendingDir string
	subFile                bool
	shown                  bool
}

func (u *SettingsView) insideRoot(d SettingsDialog) string {
	dr := d.Draft()
	if dr == nil || dr.link != "" || d.Repo().Git || d.Repo().Root == "" {
		return ""
	}
	return d.Repo().Inside
}

func (u *SettingsView) usedRoot(d SettingsDialog) bool {
	dr := d.Draft()
	return dr != nil && dr.inside.root != "" && d.Repo().Git && d.Repo().Root == dr.inside.root
}

func (u *SettingsView) usedRootName(d SettingsDialog) string {
	return filepath.Base(d.Draft().inside.from)
}

func (u *SettingsView) insideStatus(d SettingsDialog) layout.Widget {
	dr, in := d.Draft(), &d.Draft().inside
	root, folder := u.insideRoot(d), d.Repo().Root
	shown := uiview.TildeUI(u.Home(), root)
	text := core.InsideRepoLine(shown)
	sp, isSpace := u.State().SpaceAtFolder(root, func(p string) string { return uiview.ExpandHomeUI(u.Home(), p) })
	if isSpace {
		text = core.InsideSpaceLine(shown, sp.Name)
	}
	if dr.makeFolder {
		text += " " + uiview.UpperFirst(core.FolderToCreate(strings.TrimRight(strings.TrimSpace(d.PathField().Text()), "/"))) + "."
	}
	if isSpace || in.kept == folder {
		return u.Area("repo:inside", u.NoteColour(text, theme.TextDim))
	}
	return func(gtx layout.Context) layout.Dimensions {
		if in.useRoot.Clicked(gtx) {
			u.useInsideRoot(d, root, folder)
			return layout.Dimensions{}
		}
		if in.keep.Clicked(gtx) {
			in.kept = folder
			u.CountUse(func(c *reportpb.Usage) { c.NewSpace.InsideRepository.KeptFolder++ })
		}
		if !in.shown {
			in.shown = true
			u.CountUse(func(c *reportpb.Usage) { c.NewSpace.InsideRepository.SheetsShown++ })
		}
		gtx.Constraints.Min.X = 0
		return u.Box(gtx, theme.Batch, theme.WarnTint, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
					l.MaxLines = 0
					return u.Area("repo:inside", l.Layout)(gtx)
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &in.useRoot, "btn:new-space-use-root", core.UseRootLabel(shown), false)
						}),
						kit.Hspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &in.keep, "btn:new-space-keep-folder", core.KeepFolderLabel(filepath.Base(folder)), false)
						}),
					)
				}),
			)
		})
	}
}

func (u *SettingsView) useInsideRoot(d SettingsDialog, root, folder string) {
	in := &d.Draft().inside
	rel, err := filepath.Rel(root, folder)
	if err != nil {
		rel = ""
	}
	file, ferr := u.RepoFile(folder)
	in.from, in.root, in.pendingDir = folder, root, rel
	in.subFile = ferr == nil && file.Shared
	setFieldText(d.PathField(), uiview.TildeUI(u.Home(), root))
	u.CountUse(func(c *reportpb.Usage) { c.NewSpace.InsideRepository.UsedRoot++ })
}

func (u *SettingsView) applyUseRoot(d SettingsDialog) {
	in := &d.Draft().inside
	if in.pendingDir == "" || !u.usedRoot(d) {
		return
	}
	d.Agent().Dir.SetText(in.pendingDir)
	d.Agent().Shared.Value = false
	in.pendingDir = ""
}

func (u *SettingsView) usedRootStatus(d SettingsDialog, status string) layout.Widget {
	in := &d.Draft().inside
	ok := u.Area("repo:ok", u.NoteColour(status, theme.TextDim))
	if !in.subFile {
		return ok
	}
	rel, _ := filepath.Rel(in.root, in.from)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(ok),
			layout.Rigid(u.Area("repo:sub-file-unread",
				u.NoteColour(core.UnreadSubFileLine(rel, uiview.TildeUI(u.Home(), in.root)), theme.TextDim))),
		)
	}
}

func (u *SettingsView) countInsideAdded(d SettingsDialog) {
	if u.insideRoot(d) != "" {
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.InsideRepository.AddedAsFolderSpace++ })
	}
}

func setFieldText(ed *widget.Editor, text string) {
	ed.SetText(text)
	n := ed.Len()
	ed.SetCaret(n, n)
}
