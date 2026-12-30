package settingsview

import (
	"path/filepath"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type draftInside struct {
	useRoot                widget.Clickable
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
