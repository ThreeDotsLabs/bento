package ui

import (
	"path/filepath"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type startLike struct {
	from             string
	root             string
	file             bool
	team, mine       []byte
	own              []byte
	useTeam, useMine widget.Bool
	sandbox          core.Sandbox
	dockerfile       string
	problem          string
	was              [2]bool
	change           widget.Clickable
	remove           widget.Clickable
	image            widget.Clickable
}

func (l *startLike) copied() (team, mine []byte) {
	if l.useTeam.Value && l.team != nil && l.own == nil {
		team = l.team
	}
	if l.useMine.Value && l.mine != nil {
		mine = l.mine
	}
	return team, mine
}

func (l *startLike) texts() (team, mine []byte) {
	team, mine = l.copied()
	if l.own != nil {
		team = l.own
	}
	return team, mine
}

func (l *startLike) files() core.SpaceTexts {
	team, mine := l.copied()
	return core.SpaceTexts{Team: team, Mine: mine, From: l.from}
}

func (u *UI) startDraftLike(d *dialogState, sp core.Space) {
	var team, mine []byte
	var err error
	if src, ok := u.spaceSettings.(spaceTextsSource); ok {
		team, mine, err = src.SpaceTexts(sp.Path)
	}
	u.startDraftLikeTexts(d, sp.Name, sp.Path, team, mine, err)
}

func (u *UI) startDraftLikeFile(d *dialogState, path string) {
	dr := d.draft
	src, ok := u.spaceSettings.(spaceFileSource)
	if !ok {
		return
	}
	team, err := src.SpaceYMLFile(path)
	if err != nil {
		dr.likeFileWhy = err.Error()
		return
	}
	dr.likeFileAsk, dr.likeFileWhy = false, ""
	root := filepath.Dir(path)
	if filepath.Base(root) == spacefile.Dir {
		root = filepath.Dir(root)
	}
	u.startDraftLikeTexts(d, tildeUI(u.home(), path), root, team, nil, nil)
	d.draft.like.file = true
}

func (u *UI) startDraftLikeTexts(d *dialogState, from, root string, team, mine []byte, err error) {
	l := &startLike{from: from, root: root}
	if err != nil {
		l.problem = from + "'s files don't read: " + err.Error()
	}
	l.team, l.mine = team, mine
	if src, ok := u.spaceSettings.(spaceTextsSource); ok {
		if root := u.draftRoot(d); root != "" && d.draft.link == "" {
			if own, _, err := src.SpaceTexts(root); err == nil && own != nil {
				l.own = own
			}
		}
	}
	l.dockerfile = likeDockerfile(root, l.team, l.mine)
	l.team = withoutKeys(spacefile.Project.Rel(), l.team, l.dockerfile != "", false)
	l.mine = withoutKeys(spacefile.Mine.Rel(), l.mine, l.dockerfile != "", true)
	l.useTeam.Value = l.team != nil && l.own == nil
	l.useMine.Value = l.mine != nil
	d.draft.like = l
	d.draft.picked = false
	u.followLike(d)
}

func (u *UI) likeFileRow(gtx layout.Context, d *dialogState) layout.Dimensions {
	dr := d.draft
	dr.likeFile.SingleLine, dr.likeFile.Submit = true, true
	submitted := false
	for {
		ev, ok := dr.likeFile.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	if (dr.likeFileUse.Clicked(gtx) || submitted) && strings.TrimSpace(dr.likeFile.Text()) != "" {
		u.startDraftLikeFile(d, strings.TrimSpace(dr.likeFile.Text()))
	}
	if dr.likeFileCancel.Clicked(gtx) {
		dr.likeFileAsk, dr.likeFileWhy = false, ""
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Start like the space.yml at").Layout),
				hspace(8),
				layout.Flexed(1, u.field("field:new-space-like-file", "", &dr.likeFile, "~/src/shop/.bento/space.yml", false)),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.smallButton(gtx, &dr.likeFileUse, "btn:new-space-like-file-use", "Use", false)
				}),
				hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, &dr.likeFileCancel, "btn:new-space-like-file-cancel", "Cancel")
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if dr.likeFileWhy == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4}.Layout(gtx, u.area("new-space-like-file-why", u.noteColour(dr.likeFileWhy, theme.Danger)))
		}),
	)
}

func likeDockerfile(root string, team, mine []byte) string {
	f, err := spacefile.FromText(team, mine)
	if err != nil || f.Sandbox.Image.Dockerfile == "" {
		return ""
	}
	return filepath.Join(root, f.Sandbox.Image.Dockerfile)
}

func withoutKeys(rel string, b []byte, image, account bool) []byte {
	if b == nil {
		return nil
	}
	if image {
		if out, err := spacefile.SetValueText(rel, b, "sandbox.image", ""); err == nil {
			b = out
		}
	}
	if account {
		if out, err := spacefile.SetValueText(rel, b, "account", ""); err == nil {
			b = out
		}
	}
	return b
}

func (u *UI) followLike(d *dialogState) {
	l := d.draft.like
	l.was = [2]bool{l.useTeam.Value, l.useMine.Value}
	u.forgetSpaceRead(core.DraftSpaceID)
	team, mine := l.texts()
	f, err := spacefile.FromText(team, mine)
	if err != nil {
		l.problem = spacefile.ProblemOf(err).Head()
		return
	}
	l.problem = ""
	l.sandbox = f.Sandbox
	if !f.HasSandbox {
		l.sandbox = u.usualSandbox()
	}
	u.setDraftBase(d, l.sandbox, false, "")
	if src, ok := u.spaceConfig.(draftConfigSource); ok {
		if cfg, err := src.DraftConfig(team, mine); err == nil {
			a := &d.agent
			account := a.accountPick
			a.load(u, u.draftRoot(d))
			a.cfg = cfg
			a.cmd.SetText(cfg.Agent.Command)
			a.dir.setText(cfg.Agent.Dir)
			a.run.SetText(cfg.Run)
			a.shared.Value = false
			a.spaceID, a.accountPick, a.accountWas = core.DraftSpaceID, account, ""
		}
	}
}

func (u *UI) likeNote(gtx layout.Context, d *dialogState) layout.Dimensions {
	l := d.draft.like
	if l.useTeam.Update(gtx) || l.useMine.Update(gtx) || l.was != [2]bool{l.useTeam.Value, l.useMine.Value} {
		u.followLike(d)
	}
	if l.remove.Clicked(gtx) {
		d.draft.like = nil
		d.draft.picked = false
		d.checkedPath = "\x00"
		u.forgetSpaceRead(core.DraftSpaceID)
		if u.spaceConfig != nil {
			d.agent.load(u, u.draftRoot(d))
			d.agent.spaceID, d.agent.shared.Value = core.DraftSpaceID, false
		}
		u.checkPath(d)
		return layout.Dimensions{}
	}
	if l.image.Clicked(gtx) {
		u.customizeDraft(d, spaceTabSandbox)
		u.settings.win.jump = spaceJump{pending: true, space: core.DraftSpaceID, tab: spaceTabSandbox, key: "sandbox.image.dockerfile"}
	}
	name := cmpOr(u.newSpaceName(d), "the new space")
	halves := func(gtx layout.Context) layout.Dimensions {
		teamBox := func(gtx layout.Context) layout.Dimensions {
			switch {
			case l.own != nil:
				return u.checkboxGreyed("new-space-like:team", false, "The team's: "+name+" has its own "+spacefile.SharedName)(gtx)
			case l.team == nil:
				return u.checkboxGreyed("new-space-like:team", false, "The team's: "+l.from+" has no "+spacefile.SharedName)(gtx)
			}
			return u.checkbox("new-space-like:team", &l.useTeam, "The team's · "+spacefile.SharedName)(gtx)
		}
		mineBox := func(gtx layout.Context) layout.Dimensions {
			if l.mine == nil {
				return u.checkboxGreyed("new-space-like:mine", false, "Yours: "+l.from+" has no "+spacefile.LocalName)(gtx)
			}
			return u.checkbox("new-space-like:mine", &l.useMine, "Yours · "+spacefile.LocalName)(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(teamBox), hspace(18), layout.Rigid(mineBox))
	}
	what := u.likeWhat(d)
	notCopied := "Not copied: " + l.from + "'s sign-ins and account, its standing permissions and the scripts you allowed for it: " + name + " asks for its own."
	if l.file {
		notCopied = "A file has no sign-ins, permissions or allowed scripts to copy: " + name + " asks for its own."
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area("new-space-like:from", u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Start like "+l.from).Layout)),
				hspace(10),
				layout.Flexed(1, u.area("new-space-like:what", func(gtx layout.Context) layout.Dimensions {
					lb := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what)
					lb.MaxLines = 2
					return lb.Layout(gtx)
				})),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.likeMenuLink(gtx, d, "Change…")
				}),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, &l.remove, "btn:new-space-like-remove", "Remove")
				}),
			)
		}),
		vspace(6),
		layout.Rigid(halves),
		vspace(6),
		layout.Rigid(u.area("new-space-like:not-copied", u.noteColour(notCopied, theme.TextDim))),
	}
	if l.dockerfile != "" {
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.area("new-space-like:dockerfile", u.noteColour("Dockerfile: "+l.from+"'s own ("+tildeUI(u.home(), l.dockerfile)+") isn't in this repository, so it wasn't copied: "+name+" starts on bento's image.", sbAmber()))),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &l.image, "btn:new-space-like-image", "Change")
				}),
			)
		}))
	}
	if l.problem != "" {
		children = append(children, vspace(6), layout.Rigid(u.area("new-space-like:problem", u.noteColour(l.problem, theme.Danger))))
	}
	return u.area("new-space-like", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.Radius)
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	})(gtx)
}

func (u *UI) likeWhat(d *dialogState) string {
	l := d.draft.like
	var halves []string
	team, mine := l.copied()
	if team != nil {
		halves = append(halves, "the team's")
	}
	if mine != nil {
		halves = append(halves, "yours")
	}
	if len(halves) == 0 {
		return "nothing copied: tick a half"
	}
	s := strings.Join(halves, " and ") + " · " + presetName(l.sandbox.Type)
	if n := len(sandbox.PresetChanges(l.sandbox)); n > 0 {
		s += " · " + plural(n, "change", "changes")
	}
	return s
}

func tildeUI(home, p string) string {
	if home != "" && strings.HasPrefix(p, home+"/") {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func (u *UI) likeMenuLink(gtx layout.Context, d *dialogState, text string) layout.Dimensions {
	m := &d.draft.likeMenu
	id := "btn:new-space-like"
	if text != "Start like…" {
		m, id = &d.draft.likeChangeMenu, "btn:new-space-like-change"
	}
	m.area.Activation = pointer.ButtonPrimary
	m.area.AbsolutePosition = true
	return m.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return labelledBox(id, u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, text).Layout)(gtx)
	}, func() []menuItem { return u.likeItems(d) })
}

func (u *UI) likeItems(d *dialogState) []menuItem {
	var items []menuItem
	for _, sp := range u.state.Spaces {
		if sp.ID == core.DraftSpaceID {
			continue
		}
		items = append(items, menuItem{id: "like:" + sp.Name, label: sp.Name, hint: presetName(sp.Sandbox.Type), action: func() { u.startDraftLike(d, sp) }})
	}
	if len(items) == 0 {
		items = append(items, menuItem{id: "like:none", label: "No space to start like yet", disabled: true})
	}
	if _, ok := u.spaceSettings.(spaceFileSource); ok {
		items = append(items, menuItem{id: "like:file", label: "A space.yml File…", action: func() { d.draft.likeFileAsk = true }})
	}
	return items
}

func (u *UI) newSpaceLinks(gtx layout.Context, d *dialogState) bool {
	if d.draft.customize.Clicked(gtx) {
		u.customizeDraft(d, spaceTabOverview)
		return true
	}
	return false
}

func (u *UI) newSpaceFootLinks(gtx layout.Context, d *dialogState) layout.Dimensions {
	return layout.Inset{Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &d.draft.customize, "btn:new-space-customize", "Customize…")
			}),
			hspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.likeMenuLink(gtx, d, "Start like…")
			}),
		)
	})
}
