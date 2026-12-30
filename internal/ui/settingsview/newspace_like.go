package settingsview

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

func (u *SettingsView) startDraftLike(d SettingsDialog, sp core.Space) {
	var team, mine []byte
	var err error
	if src, ok := u.SpaceSettings().(uiview.SpaceTextsSource); ok {
		team, mine, err = src.SpaceTexts(sp.Path)
	}
	u.startDraftLikeTexts(d, sp.Name, sp.Path, team, mine, err)
}

func (u *SettingsView) startDraftLikeFile(d SettingsDialog, path string) {
	dr := d.Draft()
	src, ok := u.SpaceSettings().(spaceFileSource)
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
	u.startDraftLikeTexts(d, uiview.TildeUI(u.Home(), path), root, team, nil, nil)
	d.Draft().like.file = true
}

func (u *SettingsView) startDraftLikeTexts(d SettingsDialog, from, root string, team, mine []byte, err error) {
	l := &startLike{from: from, root: root}
	if err != nil {
		l.problem = from + "'s files don't read: " + err.Error()
	}
	l.team, l.mine = team, mine
	if src, ok := u.SpaceSettings().(uiview.SpaceTextsSource); ok {
		if root := u.draftRoot(d); root != "" && d.Draft().link == "" {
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
	d.Draft().like = l
	d.Draft().picked = false
	u.followLike(d)
}

func (u *SettingsView) likeFileRow(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	dr := d.Draft()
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
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Start like the space.yml at").Layout),
				kit.Hspace(8),
				layout.Flexed(1, u.PathFieldLabelled("field:new-space-like-file", "", &dr.likeFile, "~/src/shop/.bento/space.yml", uiview.PathOpts{Kind: filepick.File, Hidden: true, Title: "A space.yml to start like", Button: "Start Like This"})),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &dr.likeFileUse, "btn:new-space-like-file-use", "Use", false)
				}),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.QuietLink(gtx, &dr.likeFileCancel, "btn:new-space-like-file-cancel", "Cancel")
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if dr.likeFileWhy == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4}.Layout(gtx, u.Area("new-space-like-file-why", u.NoteColour(dr.likeFileWhy, theme.Danger)))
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

func withoutKeys(rel string, b []byte, image, mine bool) []byte {
	if b == nil {
		return nil
	}
	if image {
		if out, err := spacefile.SetValueText(rel, b, "sandbox.image", ""); err == nil {
			b = out
		}
	}
	if mine {
		for _, key := range []string{"account", core.EditsAndCommandsKey} {
			if out, err := spacefile.SetValueText(rel, b, key, ""); err == nil {
				b = out
			}
		}
	}
	return b
}

func (u *SettingsView) followLike(d SettingsDialog) {
	l := d.Draft().like
	l.was = [2]bool{l.useTeam.Value, l.useMine.Value}
	u.ForgetSpaceRead(core.DraftSpaceID)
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
	if src, ok := u.SpaceConfig().(uiview.DraftConfigSource); ok {
		if cfg, err := src.DraftConfig(team, mine); err == nil {
			a := d.Agent()
			account := a.accountPick
			a.load(u, u.draftRoot(d))
			a.Cfg = cfg
			a.Cmd.SetText(cfg.Agent.Command)
			a.Dir.SetText(cfg.Agent.Dir)
			a.Run.SetText(cfg.Run)
			a.Shared.Value = false
			a.SpaceID, a.accountPick, a.accountWas = core.DraftSpaceID, account, ""
		}
	}
}

func (u *SettingsView) likeNote(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	l := d.Draft().like
	if l.useTeam.Update(gtx) || l.useMine.Update(gtx) || l.was != [2]bool{l.useTeam.Value, l.useMine.Value} {
		u.followLike(d)
	}
	if l.remove.Clicked(gtx) {
		d.Draft().like = nil
		d.Draft().picked = false
		d.SetCheckedPath("\x00")
		u.ForgetSpaceRead(core.DraftSpaceID)
		if u.SpaceConfig() != nil {
			d.Agent().load(u, u.draftRoot(d))
			d.Agent().SpaceID, d.Agent().Shared.Value = core.DraftSpaceID, false
		}
		u.checkPath(d)
		return layout.Dimensions{}
	}
	if l.image.Clicked(gtx) {
		u.customizeDraft(d, uiview.SpaceTabSandbox)
		u.Settings.Win.Jump = uiview.SpaceJump{Pending: true, Space: core.DraftSpaceID, Tab: uiview.SpaceTabSandbox, Key: "sandbox.image.dockerfile"}
	}
	name := kit.CmpOr(u.NewSpaceName(d), "the new space")
	halves := func(gtx layout.Context) layout.Dimensions {
		teamBox := func(gtx layout.Context) layout.Dimensions {
			switch {
			case l.own != nil:
				return u.CheckboxGreyed("new-space-like:team", false, "The team's: "+name+" has its own "+spacefile.SharedName)(gtx)
			case l.team == nil:
				return u.CheckboxGreyed("new-space-like:team", false, "The team's: "+l.from+" has no "+spacefile.SharedName)(gtx)
			}
			return u.Checkbox("new-space-like:team", &l.useTeam, "The team's, "+spacefile.SharedName)(gtx)
		}
		mineBox := func(gtx layout.Context) layout.Dimensions {
			if l.mine == nil {
				return u.CheckboxGreyed("new-space-like:mine", false, "In "+spacefile.LocalName+": "+l.from+" has none")(gtx)
			}
			return u.Checkbox("new-space-like:mine", &l.useMine, spacefile.LocalName)(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(teamBox), kit.Hspace(18), layout.Rigid(mineBox))
	}
	what := u.likeWhat(d)
	notCopied := "Not copied: " + l.from + "'s sign-ins and account, its standing permissions and the scripts you allowed for it: " + name + " asks for its own."
	if l.file {
		notCopied = "A file has no sign-ins, permissions or allowed scripts to copy: " + name + " asks for its own."
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.file {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(thingTile), gtx.Dp(thingTile)))
					return u.IconMark("folder")(gtx)
				}
				return u.SpaceTileAt(gtx, l.from, thingTile)
			}),
			kit.Hspace(thingGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Area("new-space-like:from", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "Start like "+l.from).Layout)),
					kit.Vspace(1),
					layout.Rigid(u.Area("new-space-like:what", u.NoteColour(what, theme.TextDim))),
				)
			}),
			kit.Hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.likeMenuLink(gtx, d, "Change…") }),
			kit.Hspace(8),
			layout.Rigid(u.smallButton(&l.remove, "btn:new-space-like-remove", "Remove")),
		)
	}
	under := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: thingTile + thingGap}.Layout(gtx, w)
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(head),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: thingTile + thingGap}.Layout(gtx, halves)
		}),
		kit.Vspace(2),
		layout.Rigid(under(u.Area("new-space-like:not-copied", u.NoteColour(notCopied, theme.TextDim)))),
	}
	if l.dockerfile != "" {
		children = append(children, kit.Vspace(6), layout.Rigid(under(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("new-space-like:dockerfile", u.NoteColour("Dockerfile: "+l.from+"'s own ("+uiview.TildeUI(u.Home(), l.dockerfile)+") isn't in this repository, so it wasn't copied: "+name+" starts on bento's image.", theme.Text))),
				kit.Hspace(12),
				layout.Rigid(u.smallButton(&l.image, "btn:new-space-like-image", "Change Image…")),
			)
		})))
	}
	if l.problem != "" {
		children = append(children, kit.Vspace(6), layout.Rigid(under(u.Area("new-space-like:problem", u.NoteColour(l.problem, theme.Danger)))))
	}
	return u.Area("new-space-like", func(gtx layout.Context) layout.Dimensions {
		return InWell(gtx, wellAlone, inGroupRow(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}))
	})(gtx)
}

func (u *SettingsView) likeWhat(d SettingsDialog) string {
	l := d.Draft().like
	var halves []string
	team, mine := l.copied()
	if team != nil {
		halves = append(halves, "the team's file")
	}
	if mine != nil {
		halves = append(halves, "your own")
	}
	if len(halves) == 0 {
		if (l.team == nil || l.own != nil) && l.mine == nil {
			return "Nothing is copied: there is no file of it to copy here."
		}
		return "Nothing is copied: tick a file below."
	}
	s := uiview.PresetName(l.sandbox.Type)
	if n := len(sandbox.PresetChanges(l.sandbox)); n > 0 {
		s += " with " + kit.Plural(n, "change", "changes")
	}
	return s + ", from " + strings.Join(halves, " and ") + "."
}

func (u *SettingsView) likeMenuLink(gtx layout.Context, d SettingsDialog, text string) layout.Dimensions {
	m := &d.Draft().likeMenu
	id := "btn:new-space-like"
	if text != "Start like…" {
		m, id = &d.Draft().likeChangeMenu, "btn:new-space-like-change"
	}
	m.Area.Activation = pointer.ButtonPrimary
	m.Area.AbsolutePosition = true
	return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		if text == "Start like…" {
			return u.ButtonWith(gtx, &d.Draft().likeBtn, id, kit.ButtonPlain, kit.ButtonRegular, u.ButtonLabel(kit.ButtonRegular, "Start Like…"))
		}
		return u.Button(gtx, &d.Draft().likeChangeBtn, id, text, false)
	}, func() []menus.MenuItem { return u.likeItems(d) })
}

func (u *SettingsView) likeItems(d SettingsDialog) []menus.MenuItem {
	var items []menus.MenuItem
	for _, sp := range u.State().Spaces {
		if sp.ID == core.DraftSpaceID {
			continue
		}
		items = append(items, menus.MenuItem{Id: "like:" + sp.Name, Label: sp.Name, Hint: uiview.PresetName(sp.Sandbox.Type), Action: func() {
			u.moreOptions(d)
			u.startDraftLike(d, sp)
		}})
	}
	if len(items) == 0 {
		items = append(items, menus.MenuItem{Id: "like:none", Label: "No space to start like yet", Disabled: true})
	}
	if _, ok := u.SpaceSettings().(spaceFileSource); ok {
		items = append(items, menus.MenuItem{Id: "like:file", Label: "A space.yml File…", Action: func() {
			u.moreOptions(d)
			d.Draft().likeFileAsk = true
		}})
	}
	return items
}

func (u *SettingsView) NewSpaceLinks(gtx layout.Context, d SettingsDialog) bool {
	dr := d.Draft()
	if dr.moreBtn.Clicked(gtx) {
		if dr.more {
			dr.more = false
		} else {
			u.moreOptions(d)
		}
		gtx.Execute(key.FocusCmd{Tag: d.PathField()})
	}
	if dr.allPages.Clicked(gtx) {
		dr.pagesOnRead = true
		u.ReadDraft(d)
	}
	if dr.pagesOnRead && !DraftReading(d) {
		dr.pagesOnRead = false
		u.customizeDraft(d, uiview.SpaceTabOverview)
		return true
	}
	return false
}

func (u *SettingsView) moreOptions(d SettingsDialog) {
	d.Draft().more = true
	u.ReadDraft(d)
}

func (u *SettingsView) NewSpaceFootLinks(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	dr := d.Draft()
	return layout.Inset{Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		button := func(c *widget.Clickable, id, label string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, c, id, label, false) })
		}
		label := "More Options"
		if dr.more {
			label = "Fewer Options"
		}
		kids := []layout.FlexChild{button(&dr.moreBtn, "btn:new-space-more", label), kit.Hspace(8)}
		if dr.more {
			kids = append(kids, button(&dr.allPages, "btn:new-space-all-settings", "All Settings…"), kit.Hspace(8))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.likeMenuLink(gtx, d, "Start like…")
		}))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, kids...)
	})
}
