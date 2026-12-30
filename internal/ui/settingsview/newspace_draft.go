package settingsview

import (
	"image"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type NewSpaceDraft struct {
	makeFolder                                                         bool
	base                                                               core.Sandbox
	team                                                               bool
	teamBy                                                             string
	picked                                                             bool
	link, dest                                                         string
	held                                                               []core.Command
	like                                                               *startLike
	more                                                               bool
	moreBtn                                                            widget.Clickable
	allPages                                                           widget.Clickable
	pagesOnRead                                                        bool
	agentRoom, accountRoom                                             lateRoom
	pagesOf                                                            string
	likeMenu                                                           menus.Menu
	likeBtn                                                            widget.Clickable
	likeChangeMenu                                                     menus.Menu
	likeChangeBtn                                                      widget.Clickable
	likeFileAsk                                                        bool
	likeFileWhy                                                        string
	likeFile                                                           widget.Editor
	likeFileUse, likeFileCancel                                        widget.Clickable
	create, cancel                                                     widget.Clickable
	teamFile                                                           bool
	agentPicked                                                        bool
	agentStart                                                         string
	agentMenu                                                          menus.Menu
	installGo, installCopy, installCopyOutput, installCheck, useDocker widget.Clickable
	repo                                                               draftRepo
	inside                                                             draftInside
	agentRan                                                           string
	suggested                                                          string
	guarded                                                            bool
	look                                                               *draftLook
	unread                                                             bool
	line                                                               DraftLine
	choosing                                                           string
	lineH                                                              int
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
	return strings.TrimRight(uiview.ExpandHomeUI(u.Home(), DraftFolder(d)), "/")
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
	if !core.NamesDraft(cmd, root, DraftFolder(d), d.Draft().dest) {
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
	ns := core.NewSpace{Name: u.NewSpaceName(d), Path: root, Sandbox: dr.base, FirstSheet: core.FirstSheetAdded}
	if dr.link == "" {
		ns.Branch, ns.NoGit = d.Repo().Branch, d.Repo().Root != "" && !d.Repo().Git
		if !u.ReposKnown() {
			ns.Path = strings.TrimRight(DraftFolder(d), "/")
		}
	} else {
		ns.Path = dr.dest
	}
	c := core.CreateSpace{Space: ns, Clone: dr.link, MakeFolder: dr.link == "" && dr.makeFolder, Trusted: u.draftTrusted(d),
		InPlace: u.ShownDialog() != d}
	if sp, wt, held := u.draftHeld(d); held {
		c.Second = draftSecond(d, sp, wt)
	}
	if dr.like != nil {
		c.Files = dr.like.files()
	}
	dr.leaveAgentToApp(d.Agent())
	held := slices.Clone(dr.held)
	if d.Kind() == uiview.DialogSpaceSettings || dr.agentIsPicked() || d.Agent().edited() || d.Sandbox().edited() || d.Agent().AccountChanged() {
		held = append(held, u.draftPending(d, ns.Path)...)
	}
	c.Then = held
	first := u.firstSpaceAgent(d)
	u.countInsideAdded(d)
	if u.ShownDialog() == d || u.ShownDialog().IsDraft() {
		u.SetDialog(u.NewDialog(uiview.DialogNone, ""))
	}
	if first != nil {
		u.Sink().Push(first)
	}
	u.Sink().Push(c)
}

func (u *SettingsView) draftPending(d SettingsDialog, path string) []core.Command {
	var out []core.Command
	f := d.Agent()
	if f.changed() || d.Draft().agentIsPicked() && f.Cfg.CommandFrom == spaceconfig.LayerDefault {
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
	if at := root + "\x00" + d.Draft().link; d.Draft().pagesOf != at {
		d.Draft().pagesOf = at
		d.Review().load(u, root)
		repo, _ := u.RepoFile(root)
		if d.Draft().link != "" {
			repo = sandbox.RepoFile{}
		}
		d.Worktrees().load(u, root, repo)
		d.GitHub().load(u.draftSpace(d))
		d.AgentTools().Value = true
		d.SetAgentToolsWas(true)
	}
	d.Sandbox().command = func() string { return d.Agent().Values().Command }
	d.Sandbox().staged = func() bool { return u.spaceFormsChanged(d) }
	d.Agent().sandbox = &d.Sandbox().Sb
	d.SaveFor().Project = false
	u.Settings.Win.Team = false
	d.Sandbox().forProject, d.Agent().Shared.Value, d.Worktrees().ForProject = false, false, false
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
	_, link := forge.PlaceTyped(s)
	return link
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
			return layout.Inset{Left: navLabelLeft, Right: 12, Bottom: 3}.Layout(gtx, u.Area("settings-group:new-space", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, "New space in "+where)
				l.MaxLines = 2
				return l.Layout(gtx)
			}))
		}))
		name := kit.CmpOr(sp.Name, "new space")
		children = append(children, layout.Rigid(u.Area("settings-space:"+name, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(navRowH))
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: navLabelLeft, Right: 12}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout)
			})
		})))
		for _, r := range rows[1:] {
			on := d.SpaceTab() == r.tab
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.draftNavRow(gtx, &w.pageBtns[r.idx], r.tab, on)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *SettingsView) draftNavRow(gtx layout.Context, c *widget.Clickable, tab uiview.SpaceTab, on bool) layout.Dimensions {
	id := uiview.SpaceTabID(tab)
	return u.ClickRowFillIn(gtx, c, "space-tab:"+id, on, navRowFill(gtx, c), navRowH, navFillIn, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: navLeft, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return navPageIcon(gtx, "space-"+id, on) }),
				layout.Rigid(u.Label(navFont(on), theme.TextSize, theme.Text, uiview.SpaceTabName(tab)).Layout),
			)
		})
	})
}

func (u *SettingsView) draftFoot(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	dr := d.Draft()
	if dr.cancel.Clicked(gtx) {
		u.dropDraft()
		return layout.Dimensions{}
	}
	why := u.NewSpaceWhy(d)
	if why == "" && DraftReading(d) {
		why = draftReadingLine(d)
	}
	if dr.create.Clicked(gtx) && why == "" {
		u.FlushSettings()
		u.CreateDraft(d)
		return layout.Dimensions{}
	}
	text, ink := "Nothing is made until Create. Cancel leaves nothing on disk or in bento.", theme.TextDim
	if why != "" {
		text, ink = why, theme.Danger
		if why == newSpaceAgentLooking {
			ink = theme.TextDim
		}
	}
	side := "Changes go to " + spacefile.LocalName + ", for only you."
	if d.SaveFor().Project {
		side = "Changes go to " + spacefile.SharedName + ", for the team, not committed."
	}
	label := u.DraftCreateLabel(d)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("settings:foot", u.Label(theme.FontUI, theme.TextSizeNote, ink, text).Layout)),
				layout.Rigid(u.Area("settings:foot-side", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, side).Layout)),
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
