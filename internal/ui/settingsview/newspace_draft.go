package settingsview

import (
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type NewSpaceDraft struct {
	makeFolder                                      bool
	base                                            core.Sandbox
	team                                            bool
	teamBy                                          string
	picked                                          bool
	link, dest                                      string
	held                                            []core.Command
	like                                            *startLike
	customize, startLike                            widget.Clickable
	likeMenu                                        menus.Menu
	likeBtn                                         widget.Clickable
	likeChangeMenu                                  menus.Menu
	likeFileAsk                                     bool
	likeFileWhy                                     string
	likeFile                                        widget.Editor
	likeFileUse, likeFileCancel                     widget.Clickable
	create, cancel                                  widget.Clickable
	teamFile                                        bool
	agentPicked                                     bool
	agentStart                                      string
	agentMenu                                       menus.Menu
	installGo, installCopy, installCheck, useDocker widget.Clickable
	repo                                            draftRepo
	inside                                          draftInside
}

func (u *SettingsView) draftRoot(d SettingsDialog) string {
	if d.Draft() == nil {
		return ""
	}
	if d.Draft().link != "" {
		return uiview.ExpandHomeUI(u.Home(), d.Draft().dest)
	}
	if d.Repo().Root != "" {
		return d.Repo().Root
	}
	return strings.TrimRight(uiview.ExpandHomeUI(u.Home(), strings.TrimSpace(d.PathField().Text())), "/")
}

func (u *SettingsView) draftSpace(d SettingsDialog) core.Space {
	return core.Space{ID: core.DraftSpaceID, Name: u.NewSpaceName(d), Path: u.draftRoot(d), Sandbox: d.Sandbox().Sb,
		NoGit: d.Draft() != nil && d.Draft().link == "" && d.Repo().Root != "" && !d.Repo().Git}
}

func (u *SettingsView) HoldForDraft(cmd core.Command) bool {
	d := u.ShownDialog()
	if d == nil || d.Draft() == nil {
		return false
	}
	root := u.draftRoot(d)
	if !core.NamesDraft(cmd, root, d.PathField().Text(), d.Draft().dest) {
		return false
	}
	d.Draft().held = append(d.Draft().held, cmd)
	return true
}

func (u *SettingsView) withDraft(fn func()) {
	d := u.ShownDialog()
	if d == nil || d.Draft() == nil {
		fn()
		return
	}
	real := u.State()
	over := *real
	over.Spaces = append(slices.Clone(real.Spaces), u.draftSpace(d))
	u.WithStateOver(&over, fn)
}

func (u *SettingsView) dropDraft() {
	u.NewSpaceCancelled(u.ShownDialog())
	u.SetDialog(u.NewDialog(uiview.DialogNone, ""))
}

func (u *SettingsView) handDraftToConcierge() {
	u.CountUse(func(c *reportpb.Usage) { c.NewSpace.HandedToConcierge++ })
	u.SetDialog(u.NewDialog(uiview.DialogNone, ""))
}

type spaceFileSource interface {
	SpaceYMLFile(path string) ([]byte, error)
}

func (u *SettingsView) draftSettings(d SettingsDialog, sp core.Space) *spacesettings.Space {
	if d.Draft().like == nil {
		return nil
	}
	team, mine := d.Draft().like.texts()
	return spacesettings.FromTexts(sp.Path, team, mine, nil)
}

func (u *SettingsView) CreateDraft(d SettingsDialog) {
	if u.NewSpaceWhy(d) != "" {
		return
	}
	dr := d.Draft()
	root := u.draftRoot(d)
	ns := core.NewSpace{Name: u.NewSpaceName(d), Path: root, Sandbox: dr.base}
	if dr.link == "" {
		ns.Branch, ns.NoGit = d.Repo().Branch, d.Repo().Root != "" && !d.Repo().Git
		if !u.ReposKnown() {
			ns.Path = strings.TrimRight(strings.TrimSpace(d.PathField().Text()), "/")
		}
	} else {
		ns.Path = dr.dest
	}
	c := core.CreateSpace{Space: ns, Clone: dr.link, MakeFolder: dr.link == "" && dr.makeFolder, Trusted: u.draftTrusted(d)}
	if dr.like != nil {
		c.Files = dr.like.files()
	}
	then := slices.Clone(dr.held)
	if d.Kind() == uiview.DialogSpaceSettings || d.Agent().edited() || d.Sandbox().edited() || d.Agent().AccountChanged() {
		then = append(then, u.draftPending(d, ns.Path)...)
	}
	c.Then = then
	first := u.firstSpaceAgent(d)
	u.countInsideAdded(d)
	u.SetDialog(u.NewDialog(uiview.DialogNone, ""))
	if first != nil {
		u.Sink().Push(first)
	}
	u.Sink().Push(c)
}

func (u *SettingsView) draftPending(d SettingsDialog, path string) []core.Command {
	var out []core.Command
	f := d.Agent()
	if f.changed() {
		out = append(out, f.save(path))
	}
	if f.AccountChanged() {
		out = append(out, f.accountCommand(u))
	}
	if d.Kind() != uiview.DialogSpaceSettings {
		return append(out, d.Sandbox().commands(core.DraftSpaceID)...)
	}
	sp := u.draftSpace(d)
	sp.Path = path
	if f.RunChanged() {
		out = append(out, f.runCommand())
	}
	if f.RunNameChanged() {
		out = append(out, f.runNameCommand())
	}
	out = append(out, d.Review().commands(sp.ID)...)
	out = append(out, d.Sandbox().commands(sp.ID)...)
	out = append(out, d.Worktrees().commands(sp.Path)...)
	over := *u.State()
	over.Spaces = append(slices.Clone(u.State().Spaces), sp)
	out = append(out, d.MCP().commands(&over, sp, d.SaveFor().Project)...)
	out = append(out, d.GitHub().commands(sp.ID)...)
	if d.AgentTools().Value != d.AgentToolsWas() {
		out = append(out, core.SetSpaceAgentTools{SpaceID: sp.ID, Off: !d.AgentTools().Value})
	}
	return out
}

func (u *SettingsView) customizeDraft(d SettingsDialog, tab uiview.SpaceTab) {
	if d.Draft() == nil {
		return
	}
	root := u.draftRoot(d)
	u.SeedSettings()
	u.SetDialog(d)
	d.SetKind(uiview.DialogSpaceSettings)
	d.SetTarget(core.DraftSpaceID)
	d.SetSpaceTab(tab)
	d.Review().load(u, root)
	repo, err := u.RepoFile(root)
	if d.Draft().link != "" {
		repo, err = sandbox.RepoFile{}, nil
	}
	d.Worktrees().load(u, root, repo)
	d.GitHub().load(u.draftSpace(d))
	d.AgentTools().Value = true
	d.SetAgentToolsWas(true)
	d.Sandbox().command = func() string { return d.Agent().Values().Command }
	d.Sandbox().staged = func() bool { return u.spaceFormsChanged(d) }
	d.Agent().sandbox = &d.Sandbox().Sb
	d.SaveFor().Project = false
	u.Settings.Win.Team = false
	d.Sandbox().forProject, d.Agent().Shared.Value, d.Worktrees().ForProject = false, false, false
	_ = err
	FollowSaveForOf(d)
	d.SetFocused(true)
	w := &u.Settings.Win
	w.Ap.Undoing = true
	u.FlushSettings()
	w.Ap.Undoing = false
}

func (u *SettingsView) cloneDest(link string) (string, forge.Repo, bool) {
	r, err := forge.ParseRemoteRaw(link)
	if err != nil {
		return "", forge.Repo{}, false
	}
	st := u.State().Settings.Clone
	return st.PathFor(st.Name, r.Owner, r.Name), r, true
}

func isGitLink(s string) bool {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") {
		return true
	}
	at, colon := strings.Index(s, "@"), strings.Index(s, ":")
	slash := strings.Index(s, "/")
	return at > 0 && colon > at && (slash < 0 || slash > colon)
}

func linkName(link string) string {
	if r, err := forge.ParseRemoteRaw(link); err == nil {
		return r.Name
	}
	return strings.TrimSuffix(filepath.Base(strings.TrimRight(link, "/")), ".git")
}

func (u *SettingsView) DraftLayout(gtx layout.Context) {
	u.withDraft(func() { u.LayoutDialog(gtx) })
}

func (u *SettingsView) draftNav(gtx layout.Context) layout.Dimensions {
	d := u.ShownDialog()
	w := &u.Settings.Win
	sp := u.draftSpace(d)
	where := uiview.TildeUI(u.Home(), sp.Path)
	if d.Draft().link != "" {
		where = d.Draft().dest
	}
	type row struct {
		tab  uiview.SpaceTab
		idx  int
		head bool
	}
	rows := []row{{head: true}}
	for i, p := range uiview.SpacePageOrder {
		rows = append(rows, row{tab: p.Tab, idx: i})
	}
	return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(rows)+2)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: navLeft, Right: 12, Bottom: 3}.Layout(gtx, u.Area("settings-group:new-space", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, "New space · "+where)
				l.MaxLines = 2
				return l.Layout(gtx)
			}))
		}))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ClickRow(gtx, &widget.Clickable{}, "settings-space:"+kit.CmpOr(sp.Name, "new space"), false, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: navLeft, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(16)
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "▾").Layout(gtx)
						}),
						kit.Hspace(4),
						layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, kit.CmpOr(sp.Name, "new space")).Layout),
					)
				})
			})
		}))
		for _, r := range rows[1:] {
			on := d.SpaceTab() == r.tab
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ClickRow(gtx, &w.pageBtns[r.idx], "space-tab:"+uiview.SpaceTabID(r.tab), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: navSubLeft, Right: 12}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.Text, uiview.SpaceTabName(r.tab)).Layout)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *SettingsView) draftFoot(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	dr := d.Draft()
	if dr.cancel.Clicked(gtx) {
		u.dropDraft()
		return layout.Dimensions{}
	}
	why := u.NewSpaceWhy(d)
	if dr.create.Clicked(gtx) && why == "" {
		u.FlushSettings()
		u.CreateDraft(d)
		return layout.Dimensions{}
	}
	text, ink := "Nothing is made until Create · Cancel leaves nothing on disk or in bento", theme.TextDim
	if why != "" {
		text, ink = why, theme.Danger
		if why == newSpaceAgentLooking {
			ink = theme.TextDim
		}
	}
	side := "Changes go to " + spacefile.LocalName + ", only you"
	if d.SaveFor().Project {
		side = "Changes go to " + spacefile.SharedName + ", for the team, not committed"
	}
	label := "Create"
	if name := u.NewSpaceName(d); name != "" {
		label = "Create " + name
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("settings:foot", u.Label(theme.FontUI, theme.TextSizeNote, ink, text).Layout)),
				layout.Rigid(u.Area("settings:foot-side", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, side).Layout)),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &dr.cancel, "btn:cancel", "Cancel", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledButton(gtx, "btn:ok", label, uiview.UpperFirst(why))
			}
			return u.Button(gtx, &dr.create, "btn:ok", label, true)
		}),
	)
}
