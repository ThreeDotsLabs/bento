package settingsview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type permSaid struct {
	sp   core.ID
	what string
}

const permMixed = "mixed"

func levelWord(on int) string {
	if on < 0 || on >= len(LevelWords) {
		return permMixed
	}
	return LevelWords[on]
}

func (u *SettingsView) saysPerm(sp core.Space, project bool, became string, row ...string) {
	u.Settings.Win.permSaid = &permSaid{sp: sp.ID, what: sp.Name + " › " + uiview.SpaceTabName(uiview.SpaceTabMCP) + " › " + strings.Join(row, " › ") + became + ", for " + whoOf(project) + "."}
}

func (u *SettingsView) saysLevel(sp core.Space, project bool, was, now string, row ...string) {
	u.saysPerm(sp, project, ": "+was+" → "+now, row...)
}

func (u *SettingsView) takePermSaid(sp core.Space, st *settingsStep) {
	w := &u.Settings.Win
	said := w.permSaid
	w.permSaid = nil
	if said == nil || said.sp != sp.ID {
		return
	}
	line, _ := u.EffectWords(sp, spacesettings.NextCall, nil)
	st.what, st.told = strings.TrimSuffix(said.what, "."), true
	st.said, st.saidLine = said.what, line+"."
}

func permPlace(p *uiview.PermsPage, e *uiview.PermElem) []string {
	server := p.Chosen
	if s, ok := p.View.Server(p.Chosen); ok {
		server = s.Name
	}
	some := ""
	if p.Filtering() {
		some = ", the tools that match"
	}
	switch e.Kind {
	case ElemTool:
		return []string{server, e.Text}
	case ElemAll:
		return []string{server, "All tools" + some}
	case ElemDefault:
		return []string{"A server without its own rule", core.MCPGroups[e.Group].Label()}
	}
	return []string{server, core.MCPGroups[e.Group].Label() + some}
}

func (u *SettingsView) ruleOff(f *SpaceMCPForm, sp core.Space, project bool, e *uiview.PermElem, place core.MCPToolRule) {
	call := core.PermissionCall{SpaceID: sp.ID, Server: place.Server, Mark: groupMark(e.Group)}
	if s, ok := f.Perms.View.Server(place.Server); ok {
		call.Yours = s.Use.Yours()
		for _, t := range s.Tools {
			if place.Tool != "" && t.Row.Tool.Name == place.Tool {
				call = t.Row.Call
			}
		}
	}
	f.edit(place)
	now := segOf(u.State().Staged(sp.ID, f.edits, project).Permission(call).Rule)
	u.saysLevel(sp, project, levelWord(e.State.On), levelWord(now), permPlace(&f.Perms, e)...)
}

func githubRowWords(repo string) string {
	switch {
	case repo == core.EveryOtherPublic:
		return "Every other public repo"
	case repo == core.EveryOtherPrivate:
		return "Every other private repo"
	case repo == core.SearchesRow:
		return "Searches across GitHub"
	case strings.HasSuffix(repo, "/*"):
		return strings.TrimSuffix(repo, "*") + "…"
	}
	return repo
}
