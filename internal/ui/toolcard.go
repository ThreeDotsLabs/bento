package ui

import (
	"path"
	"strings"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const openToolLabel = "Open in Settings"

func cardToolRow(card core.ApprovalCard) (core.ApprovalItem, bool) {
	for _, it := range card.Items {
		if it.Kind != core.KindTool || it.Off || it.Result != "" || it.Param(core.ToolParamAction) == "remove" || it.Param(core.ToolParamPackage) == "true" {
			continue
		}
		if _, ok := core.ToolFrozen(it); ok {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func (u *UI) toolCardOpens(card core.ApprovalCard) bool {
	if !card.Open() || !u.beta(core.BetaTools) || u.toolsSrc == nil {
		return false
	}
	it, ok := cardToolRow(card)
	if !ok {
		return false
	}
	_, ok = u.state.Space(core.ID(it.Param(core.ToolParamSpace)))
	return ok
}

func (u *UI) openToolInSettings(card core.ApprovalCard) {
	it, ok := cardToolRow(card)
	if !ok {
		return
	}
	sp, ok := u.state.Space(core.ID(it.Param(core.ToolParamSpace)))
	if !ok {
		return
	}
	ft, _ := core.ToolFrozen(it)
	name := it.Param(core.ToolParamName)
	u.openSpaceSettingsOn(sp, spaceTabImage)
	d := u.dialog
	if d.kind != dialogSpaceSettings || d.target != sp.ID {
		return
	}
	if !sp.NoGit && !d.saveFor.project {
		u.flushSettings()
		u.settings.win.team = true
		d.saveFor.project = true
		d.followSaveFor()
	}
	st := &u.settings.win.sp.tools
	if ft.Own == nil {
		st.panel = nil
		st.search.SetText(name)
		return
	}
	u.openPanel(&toolsPanel{kind: panelOwn, space: sp.ID, own: ownSheetFrom(sp.ID, name, ft)})
}

func ownSheetFrom(space core.ID, name string, ft core.FrozenTool) *ownSheet {
	o := &ownSheet{pick: map[tools.Platform]string{}}
	for _, e := range []*widget.Editor{&o.repo, &o.addr, &o.name, &o.alsoAt, &o.bin} {
		e.SingleLine = true
	}
	own := *ft.Own
	o.name.SetText(name)
	urls := map[tools.Platform]string{}
	for p, f := range ft.Files {
		urls[tools.Platform(p)] = f.URL
		o.pick[tools.Platform(p)] = path.Base(f.URL)
	}
	if repo, ok := strings.CutPrefix(own.Source, "github:"); ok {
		o.repo.SetText(repo)
		for _, f := range ft.Files {
			if _, rest, ok := strings.Cut(f.URL, "/releases/download/"); ok {
				o.tag, _, _ = strings.Cut(rest, "/")
			}
			break
		}
	} else {
		o.tab = 1
		o.addr.SetText(firstURL(ft))
	}
	o.binPath, o.picked = own.BinPath, true
	if own.Bin != "" && own.Bin != name {
		o.renamed = true
		o.bin.SetText(own.Bin)
	}
	o.alsoAt.SetText(own.AlsoAt)
	o.req = &OwnFilesRequest{Space: space, Name: name, Version: ft.Version, URLs: urls, Own: own}
	o.step = 2
	return o
}

func ownSheetAt(space core.ID, name string, ft core.FrozenTool, version string) *ownSheet {
	at := ft
	at.Files = map[string]core.FrozenFile{}
	for p, f := range ft.Files {
		at.Files[p] = core.FrozenFile{URL: strings.ReplaceAll(f.URL, ft.Version, version)}
	}
	at.Version, at.For = version, version
	o := ownSheetFrom(space, name, at)
	o.tag = strings.ReplaceAll(o.tag, ft.Version, version)
	return o
}
