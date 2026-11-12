package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type newSpaceDraft struct {
	base                        core.Sandbox
	team                        bool
	teamBy                      string
	picked                      bool
	link, dest                  string
	held                        []core.Command
	like                        *startLike
	customize, startLike        widget.Clickable
	likeMenu                    menu
	likeChangeMenu              menu
	likeFileAsk                 bool
	likeFileWhy                 string
	likeFile                    widget.Editor
	likeFileUse, likeFileCancel widget.Clickable
	create, cancel              widget.Clickable
}

func (u *UI) draftRoot(d *dialogState) string {
	if d.draft == nil {
		return ""
	}
	if d.draft.link != "" {
		return expandHomeUI(u.home(), d.draft.dest)
	}
	if d.repo.Root != "" {
		return d.repo.Root
	}
	return strings.TrimRight(expandHomeUI(u.home(), strings.TrimSpace(d.path.Text())), "/")
}

func (u *UI) draftSpace(d *dialogState) core.Space {
	return core.Space{ID: core.DraftSpaceID, Name: u.newSpaceName(d), Path: u.draftRoot(d), Sandbox: d.sandbox.sb,
		NoGit: d.draft != nil && d.draft.link == "" && d.repo.Root != "" && !d.repo.Git}
}

func (u *UI) holdForDraft(cmd core.Command) bool {
	d := u.dialog
	if d == nil || d.draft == nil {
		return false
	}
	root := u.draftRoot(d)
	if !core.NamesDraft(cmd, root, d.path.Text(), d.draft.dest) {
		return false
	}
	d.draft.held = append(d.draft.held, cmd)
	return true
}

func (u *UI) withDraft(fn func()) {
	d := u.dialog
	if d == nil || d.draft == nil {
		fn()
		return
	}
	real := u.state
	over := *real
	over.Spaces = append(slices.Clone(real.Spaces), u.draftSpace(d))
	u.state = &over
	defer func() { u.state = real }()
	fn()
}

func (d *dialogState) isDraft() bool { return d != nil && d.draft != nil }

func (u *UI) dropDraft() {
	u.dialog = &dialogState{}
}

type draftConfigSource interface {
	DraftConfig(team, mine []byte) (spaceconfig.Config, error)
}

type spaceTextsSource interface {
	SpaceTexts(root string) (team, mine []byte, err error)
}

type spaceFileSource interface {
	SpaceYMLFile(path string) ([]byte, error)
}

func (u *UI) draftSettings(d *dialogState, sp core.Space) *spacesettings.Space {
	if d.draft.like == nil {
		return nil
	}
	team, mine := d.draft.like.texts()
	return spacesettings.FromTexts(sp.Path, team, mine, nil)
}

func (u *UI) createDraft(d *dialogState) {
	if u.newSpaceWhy(d) != "" {
		return
	}
	dr := d.draft
	root := u.draftRoot(d)
	ns := core.NewSpace{Name: u.newSpaceName(d), Path: root, Sandbox: dr.base}
	if dr.link == "" {
		ns.Branch, ns.NoGit = d.repo.Branch, d.repo.Root != "" && !d.repo.Git
		if u.repos == nil {
			ns.Path = strings.TrimRight(strings.TrimSpace(d.path.Text()), "/")
		}
	} else {
		ns.Path = dr.dest
	}
	c := core.CreateSpace{Space: ns, Clone: dr.link}
	if dr.like != nil {
		c.Files = dr.like.files()
	}
	then := slices.Clone(dr.held)
	if d.kind == dialogSpaceSettings || d.agent.edited() || d.sandbox.edited() || d.agent.accountChanged() {
		then = append(then, u.draftPending(d, ns.Path)...)
	}
	c.Then = then
	u.dialog = &dialogState{}
	u.sink.Push(c)
}

func (u *UI) draftPending(d *dialogState, path string) []core.Command {
	var out []core.Command
	f := &d.agent
	if f.changed() {
		out = append(out, f.save(path))
	}
	if f.accountChanged() {
		out = append(out, f.accountCommand(u))
	}
	if d.kind != dialogSpaceSettings {
		return append(out, d.sandbox.commands(core.DraftSpaceID)...)
	}
	sp := u.draftSpace(d)
	sp.Path = path
	if f.runChanged() {
		out = append(out, f.runCommand())
	}
	out = append(out, d.review.commands(sp.ID)...)
	out = append(out, d.sandbox.commands(sp.ID)...)
	out = append(out, d.worktrees.commands(sp.Path)...)
	over := *u.state
	over.Spaces = append(slices.Clone(u.state.Spaces), sp)
	out = append(out, d.mcp.commands(&over, sp, d.saveFor.project)...)
	out = append(out, d.github.commands(sp.ID)...)
	if d.agentTools.Value != d.agentToolsWas {
		out = append(out, core.SetSpaceAgentTools{SpaceID: sp.ID, Off: !d.agentTools.Value})
	}
	return out
}

func (u *UI) customizeDraft(d *dialogState, tab spaceTab) {
	if d.draft == nil {
		return
	}
	root := u.draftRoot(d)
	u.seedSettings()
	u.dialog = d
	d.kind, d.target, d.spaceTab = dialogSpaceSettings, core.DraftSpaceID, tab
	d.review.load(u, root)
	repo, err := u.repoFile(root)
	if d.draft.link != "" {
		repo, err = sandbox.RepoFile{}, nil
	}
	d.worktrees.load(u, root, repo)
	d.github.load(u.draftSpace(d))
	d.agentTools.Value, d.agentToolsWas = true, true
	d.sandbox.command = func() string { return d.agent.values().Command }
	d.sandbox.staged = func() bool { return u.spaceFormsChanged(d) }
	d.agent.sandbox = &d.sandbox.sb
	d.saveFor.project = false
	u.settings.win.team = false
	d.sandbox.forProject, d.agent.shared.Value, d.worktrees.forProject = false, false, false
	_ = err
	d.followSaveFor()
	d.focused = true
	w := &u.settings.win
	w.ap.undoing = true
	u.flushSettings()
	w.ap.undoing = false
}

func (u *UI) cloneDest(link string) (string, github.Repo, bool) {
	r, err := github.ParseRemote(link)
	if err != nil {
		return "", github.Repo{}, false
	}
	st := u.state.Settings.Clone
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
	if r, err := github.ParseRemote(link); err == nil {
		return r.Name
	}
	return strings.TrimSuffix(filepath.Base(strings.TrimRight(link, "/")), ".git")
}

func (u *UI) draftLayout(gtx layout.Context) {
	u.withDraft(func() { u.layoutDialog(gtx) })
}

func (u *UI) draftNav(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	w := &u.settings.win
	sp := u.draftSpace(d)
	where := tildeUI(u.home(), sp.Path)
	if d.draft.link != "" {
		where = d.draft.dest
	}
	type row struct {
		tab  spaceTab
		idx  int
		head bool
	}
	rows := []row{{head: true}}
	for i, p := range spacePageOrder {
		rows = append(rows, row{tab: p.tab, idx: i})
	}
	return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(rows)+2)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 12, Bottom: 3}.Layout(gtx, u.area("settings-group:new-space", func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextFaint, "New space · "+where)
				l.MaxLines = 2
				return l.Layout(gtx)
			}))
		}))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.clickRow(gtx, &widget.Clickable{}, "settings-space:"+cmpOr(sp.Name, "new space"), false, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(16)
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "▾").Layout(gtx)
						}),
						hspace(4),
						layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSize, theme.Text, cmpOr(sp.Name, "new space")).Layout),
					)
				})
			})
		}))
		for _, r := range rows[1:] {
			on := d.spaceTab == r.tab
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.clickRow(gtx, &w.pageBtns[r.idx], "space-tab:"+spaceTabID(r.tab), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 38, Right: 12}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.Text, spaceTabName(r.tab)).Layout)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) draftFoot(gtx layout.Context, d *dialogState) layout.Dimensions {
	dr := d.draft
	if dr.cancel.Clicked(gtx) {
		u.dropDraft()
		return layout.Dimensions{}
	}
	why := u.newSpaceWhy(d)
	if dr.create.Clicked(gtx) && why == "" {
		u.flushSettings()
		u.createDraft(d)
		return layout.Dimensions{}
	}
	text, ink := "Nothing is made until Create · Cancel leaves nothing on disk or in bento", theme.TextDim
	if why != "" {
		text, ink = why, theme.Danger
	}
	side := "Changes go to " + spacefile.LocalName + ", only you"
	if d.saveFor.project {
		side = "Changes go to " + spacefile.SharedName + ", for the team, not committed"
	}
	label := "Create"
	if name := u.newSpaceName(d); name != "" {
		label = "Create " + name
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.area("settings:foot", u.label(theme.FontUI, theme.TextSizeNote, ink, text).Layout)),
				layout.Rigid(u.area("settings:foot-side", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, side).Layout)),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &dr.cancel, "btn:cancel", "Cancel", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.disabledButton(gtx, "btn:ok", label, upperFirst(why))
			}
			return u.button(gtx, &dr.create, "btn:ok", label, true)
		}),
	)
}
