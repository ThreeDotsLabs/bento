package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type RemoteSource interface {
	SpaceRemotes(path string) ([]core.SpaceRemote, bool)
}

func (u *UI) SetRemoteSource(s RemoteSource) { u.remotes = s }

func (u *UI) addRemoteItem(sp core.Space) menus.MenuItem {
	item := menus.MenuItem{Id: "add-remote", Label: "Add Remote…", Of: keymap.AddRemote, Local: true, Action: func() { u.openAddRemote(sp) }}
	if sp.ID == u.state.ActiveSpaceID {
		item.Hint = u.Hint(keymap.AddRemote)
	}
	return shipview.NeedsGit(sp, item)
}

func (u *UI) openAddRemote(sp core.Space) {
	if sp.NoGit {
		u.sayNoGit(sp)
		return
	}
	d := &dialogState{kind: uiview.DialogAddRemote, target: sp.ID}
	d.name.SingleLine, d.name.Submit = true, true
	d.path.SingleLine, d.path.Submit = true, true
	d.name.SetText("upstream")
	u.dialog = d
}

func (u *UI) addRemoteSpace(d *dialogState) (core.Space, bool) {
	return u.state.Space(d.target)
}

func (u *UI) addRemoteRead(sp core.Space) ([]core.SpaceRemote, bool) {
	if u.remotes == nil {
		return nil, true
	}
	return u.remotes.SpaceRemotes(sp.Path)
}

func parseAddRemoteRepo(raw string) (forge.Repo, bool) {
	raw = strings.TrimSpace(raw)
	if r, err := forge.ParseRemoteRaw(raw); err == nil {
		return r, true
	}
	if strings.ContainsAny(raw, " \t\n\r:") {
		return forge.Repo{}, false
	}
	p := strings.TrimSuffix(strings.Trim(raw, "/"), ".git")
	at := strings.LastIndexByte(p, '/')
	if at <= 0 || at == len(p)-1 || strings.Contains(p, "//") {
		return forge.Repo{}, false
	}
	return forge.Repo{Owner: p[:at], Name: p[at+1:]}, true
}

func (u *UI) addRemoteWhy(d *dialogState) (why, field string) {
	sp, ok := u.addRemoteSpace(d)
	if !ok {
		return "the space is gone", ""
	}
	name, text := strings.TrimSpace(d.name.Text()), strings.TrimSpace(d.path.Text())
	if w := core.RemoteNameWhy(name); w != "" {
		return w, "name"
	}
	if text == "" {
		return "type the repository: owner/name or its URL", ""
	}
	repo, ok := parseAddRemoteRepo(text)
	if !ok {
		return "Not a repository: type owner/name or its URL", "repo"
	}
	have, read := u.addRemoteRead(sp)
	if !read {
		return "reading " + sp.Name + "'s remotes", ""
	}
	for _, r := range have {
		if r.Repo != "" && strings.EqualFold(r.Repo, repo.String()) {
			return r.Name + " already points at " + repo.String() + ": no remote needed", "repo"
		}
	}
	for _, r := range have {
		if r.Name != name {
			continue
		}
		if r.Repo != "" {
			return sp.Name + " has a remote " + name + " already, for " + r.Repo + ": pick another name", "name"
		}
		return sp.Name + " has a remote " + name + " already, at " + r.URL + ": pick another name", "name"
	}
	return "", ""
}

func (u *UI) submitAddRemote() bool {
	d := u.dialog
	if why, _ := u.addRemoteWhy(d); why != "" {
		return false
	}
	u.sink.Push(core.AddRemote{SpaceID: d.target, Name: strings.TrimSpace(d.name.Text()), Remote: strings.TrimSpace(d.path.Text())})
	return true
}

func (u *UI) addRemoteBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	sp, ok := u.addRemoteSpace(d)
	if !ok {
		return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "The space is gone.").Layout(gtx)
	}
	why, field := u.addRemoteWhy(d)
	have, read := u.addRemoteRead(sp)
	remoteNames := []string{sp.Name}
	for _, r := range have {
		remoteNames = append(remoteNames, r.Name)
	}
	under := func(id, of string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if field != of {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4}.Layout(gtx, u.Area(id, u.NoteColour(sentences(why, remoteNames), theme.Danger)))
		})
	}
	now := "Reading " + sp.Name + "'s remotes…"
	if read {
		var list []string
		for _, r := range have {
			where := r.Repo
			if where == "" {
				where = r.URL
			}
			list = append(list, r.Name+" → "+where)
		}
		now = "Its remotes now: " + strings.Join(list, ", ") + "."
		if len(list) == 0 {
			now = sp.Name + " has no remote yet."
		}
	}
	dim := func(id, text string) layout.FlexChild {
		return layout.Rigid(u.Area(id, u.NoteColour(text, theme.TextDim)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Field("field:remote-name", "Name", &d.name, "upstream", false)),
		under("add-remote:name-error", "name"),
		kit.Vspace(8),
		layout.Rigid(u.FieldFor("field:remote-repo", "Repository", &d.path, "owner/name or repository URL", kit.FieldCodeAsked)),
		under("add-remote:repo-error", "repo"),
		kit.Vspace(12),
		dim("add-remote:note", "bento writes it to "+sp.Name+"'s git config, as git remote add does, and fetches nothing yet."),
		kit.Vspace(4),
		dim("add-remote:remotes", now),
	)
}
