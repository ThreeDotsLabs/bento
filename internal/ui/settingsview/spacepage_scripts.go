package settingsview

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) scriptsPage(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	scripts := p.S.File.Scripts()
	if sp.Sandbox.On() {
		scripts = slices.DeleteFunc(scripts, func(sc core.Script) bool {
			return sc.Kind == core.ScriptAgent || sc.Kind == core.ScriptGenerator
		})
	}
	p.Add(4, p.u.Area("scripts:about", p.u.NoteColour("From "+sp.Name+"'s files: bento runs them on your Mac, as you, outside any sandbox. Each asks first, with its text.", theme.TextDim)), "mac.script-consent")
	if card, ok := u.ShownProposal(); ok {
		for _, it := range card.Items {
			if ch, ok := core.SettingChangeOf(it); ok && !it.Off && ch.SpaceID == sp.ID && strings.HasPrefix(ch.Key, spacesettings.ScriptKeyPrefix) {
				p.Row(uiview.SetRow{Key: ch.Key, Label: ch.Label, NoTag: true})
			}
		}
	}
	p.Heading("scripts", "Scripts", "")
	for _, k := range core.ScriptKinds {
		var of []core.Script
		for _, sc := range scripts {
			if sc.Kind == k {
				of = append(of, sc)
			}
		}
		if len(of) == 0 {
			if k == core.ScriptAgent || k == core.ScriptAccountKey || k == core.ScriptGenerator {
				continue
			}
			p.InGroup(u.ScriptNoneRow(k), "scripts."+string(k), core.ScriptKey(k, ""), core.ScriptKey(k, "*"))
			continue
		}
		for _, sc := range of {
			p.InGroup(u.ScriptRow(gtx, p, sc), sc.Key, core.ScriptKey(sc.Kind, sc.Name))
		}
	}
	u.folderRows(gtx, p)
	p.Heading("built", "Built elsewhere", "")
	image := "None: bento's image"
	if df := p.D.Sandbox().Sb.Image.Dockerfile; df != "" {
		image = df
	}
	p.InGroup(u.ScriptInfoRow("scripts.image", "A custom image's build", image, "Built by the engine, in its own containers, not on your Mac."), "sandbox.image.dockerfile")
	p.Text("scripts:not", "Allowing a script allows its text only: never what it runs next, and never a sandbox row. Kept for the repository, it stays if "+sp.Name+" is added again.")
}

func (u *SettingsView) SourceWord(gtx layout.Context, menuID, label, word string, items func() []menus.MenuItem) layout.Dimensions {
	return u.sourceWord(gtx, menuID, label, word, items)
}

func (u *SettingsView) folderRows(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	if !sp.Sandbox.On() || len(sp.Sandbox.Mounts) == 0 {
		return
	}
	w := &u.Settings.Win.Sp
	granted := map[string]sandbox.RunGrant{}
	for _, g := range sandbox.RunGrants(sp, u.State().Sandboxing) {
		if g.Kind == core.GrantMount {
			granted[g.Value] = g
		}
	}
	p.Heading("folders", "Folders of your Mac", "")
	for _, m := range sp.Sandbox.Mounts {
		id := m.Source
		value := sandbox.MountValue(m)
		g, ok := granted[value]
		revoke := w.Click("btn:run-grant-revoke:" + id)
		if ok && revoke.Clicked(gtx) {
			u.Sink().Push(core.RevokeSandboxGrant{Kind: core.GrantMount, SpaceID: sp.ID, Value: value})
		}
		target, mode := m.Target, "writable"
		if target == "" {
			target = m.Source
		}
		if m.ReadOnly {
			mode = "read-only"
		}
		state := "Not allowed yet · Sandbox › Setup asks with Allow on This Mac…"
		if ok {
			state = "Allowed" + sinceWords(g.At, gtx.Now) + " · asks again if it changes"
		}
		if why := sandbox.VMTooWide(uiview.ExpandHomeUI(u.Home(), m.Source)); sp.Sandbox.Type == core.SandboxVM && why != "" {
			state += " · " + why
		}
		if sp.Sandbox.Type == core.SandboxMac && m.Target != "" && target != m.Source {
			state += " · at its path on your Mac: " + sandbox.MacNoMountPoints
			target = m.Source
		}
		word, head, file := spacesettings.You.Pill(), "Yours, in "+spacefile.LocalName, spacefile.Mine
		if slices.Contains(p.S.File.Project.Sandbox.Mounts, m) {
			word, head, file = spacesettings.Team.Pill(), "The team's, in "+spacefile.SharedName, spacefile.Project
		}
		path := filepath.Join(sp.Path, file.Rel())
		row := LookRow{ID: "run-grant:" + id, Label: "A folder agents reach", Sub: "sandbox.folders." + id,
			Control: u.Area("run-grant-text:"+id, u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, m.Source+" → "+target+", "+mode).Layout),
			Word: func(gtx layout.Context) layout.Dimensions {
				return u.sourceWord(gtx, "run-grant-word:"+string(sp.ID)+":"+id, "run-grant-tag:"+id+":"+filepath.Base(file.Rel()), word, func() []menus.MenuItem {
					return []menus.MenuItem{
						{Id: "run-grant-word-head:" + id, Label: head, Disabled: true},
						{Id: "btn:run-grant-open:" + id, Label: "Open " + filepath.Base(path), Action: func() { u.OpenInBento(path, 0) }},
					}
				})
			},
			LineW: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Area("run-grant-state:"+id, u.NoteColour(state, theme.TextDim))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !ok {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.RevokeButton(gtx, revoke, "btn:run-grant-revoke:"+id)
						})
					}),
				)
			},
		}
		p.InGroup(u.Area("run-grant-row:"+id, func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) }), "sandbox.folders."+id)
	}
}

func sinceWords(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	at = at.Local()
	if at.Year() != now.Local().Year() {
		return " since " + at.Format("2 Jan 2006")
	}
	return " since " + at.Format("2 Jan")
}
