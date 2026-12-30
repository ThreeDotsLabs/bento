package settingsview

import (
	"path/filepath"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) moreLink(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.LinkWith(gtx, c, id, text+" ›", theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
}

func (u *SettingsView) lookSmallButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.rowButton(gtx, c, id, label)
}

func fieldAs(w int, c layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		max := min(gtx.Constraints.Max.X, gtx.Dp(UnitDp(w)))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = max, max
		return c(gtx)
	}
}

func fieldAtLeast(least, w int, c layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(gtx.Constraints.Max.X, gtx.Dp(UnitDp(least)))
		return fieldAs(w, c)(gtx)
	}
}

func inGroupRow(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Top: lookRowPadY, Bottom: lookRowPadY, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, w)
	}
}

func labelColumn(name, rest layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				col := min(gtx.Dp(LookLabelColumn), gtx.Constraints.Max.X*2/5)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
				return name(gtx)
			}),
			kit.Hspace(lookRowGap),
			layout.Flexed(1, rest),
		)
	}
}

func (u *SettingsView) agentAccountControl(f *AgentForm, team bool) (control, line layout.Widget) {
	kind := u.State().AgentTypeOf(f.Values().Command)
	name := f.AccountName()
	a, known := u.State().AccountNamed(f.SpaceID, kind, name)
	def, _ := u.State().DefaultAccount(kind)
	if known && a.Project() {
		return fieldAs(520, u.SpaceAccountWidget(f, false)), nil
	}
	chosen := a
	if name == "" {
		chosen, known = def, true
	}
	text := name
	if name == "" {
		text = uiview.DefaultAccount + " · " + def.Name
	}
	control = func(gtx layout.Context) layout.Dimensions {
		if f.accountTest.Clicked(gtx) && u.AccountsSrc() != nil && known {
			u.AccountsSrc().TestAccount(chosen, "")
		}
		f.accountMenu.Area.Activation = pointer.ButtonPrimary
		f.accountMenu.Area.AbsolutePosition = true
		f.accountMenu.Width = 320
		return flowOnLine(gtx, 8, 6,
			func(gtx layout.Context) layout.Dimensions {
				return f.accountMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Area("space-account", func(gtx layout.Context) layout.Dimensions {
						return u.lookField(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
							ink := theme.Text
							if !known {
								ink = theme.Danger
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUI, theme.TextSize, ink, text).Layout),
								kit.Hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.SmallIconColour(gtx, u.Icons().Dropdown, 14, theme.TextDim)
								}),
							)
						})
					})(gtx)
				}, func() []menus.MenuItem { return u.agentAccountItems(f, kind, name, def) })
			},
			func(gtx layout.Context) layout.Dimensions {
				if !known {
					return layout.Dimensions{}
				}
				return u.lookSmallButton(gtx, &f.accountTest, "btn:space-account-test", "Test")
			},
		)
	}
	signIn := u.accountSignInLine(f, chosen)
	switch {
	case !known:
		line = u.Area("setting-line:account", u.NoteColour("No "+u.State().AgentTypeName(kind)+" account is named "+name+": pick one, or add it in Settings › Accounts.", theme.Danger))
	case name != "" && team:
		line = u.Area("setting-line:account", u.NoteColour(a.Name+" is an account of this Mac, so the choice can only be yours: "+filepath.Join(spacefile.Dir, spacefile.LocalName)+", which git ignores.", theme.TextDim))
	case signIn != nil:
		line = signIn
	default:
		line = func(gtx layout.Context) layout.Dimensions {
			if u.AccountsSrc() == nil {
				return layout.Dimensions{}
			}
			if _, ok := u.AccountsSrc().AccountTestOf(chosen.ID); !ok {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.testedState(chosen)),
				layout.Rigid(u.testedOutputBox(chosen)),
			)
		}
	}
	return control, line
}

func (u *SettingsView) agentAccountItems(f *AgentForm, kind core.AgentKind, name string, def core.Account) []menus.MenuItem {
	items := []menus.MenuItem{{Id: "space-account:default", Label: uiview.DefaultAccount, Hint: def.Name, Radio: true, Ticked: name == "", Action: func() { f.accountPick = "" }}, menus.Separator()}
	if sp, ok := u.State().Space(f.SpaceID); ok {
		for _, pa := range sp.Accounts {
			if pa.Agent.Name() != kind.Name() {
				continue
			}
			items = append(items, menus.MenuItem{Id: "space-account:" + string(pa.ID), Label: "The repository's · " + pa.Name, Hint: u.AccountMenuHint(pa), Radio: true, Ticked: name == pa.Name, Action: func() { f.accountPick = pa.Name }})
		}
	}
	for _, ma := range u.State().MacAccounts(kind) {
		items = append(items, menus.MenuItem{Id: "space-account:" + string(ma.ID), Label: ma.Name, Hint: u.AccountMenuHint(ma), Radio: true, Ticked: name == ma.Name, Action: func() { f.accountPick = ma.Name }})
	}
	return append(items, menus.Separator(), menus.MenuItem{Id: "space-account:add", Label: "Add Account…", Action: func() {
		u.StackDialog(func() {
			u.OpenSettingsAt(uiview.PageAccounts)
			u.openAddAccount()
			u.Settings.acc.forSpace = f.SpaceID
			if sp, ok := u.State().Space(f.SpaceID); ok {
				u.Settings.acc.sheetSpace = sp.Name
			}
		})
	}})
}

func (u *SettingsView) permWord(gtx layout.Context, f *SpaceMCPForm, sp core.Space, w *uiview.PermRowW, e *uiview.PermElem) layout.Dimensions {
	tag := e.State.Tag
	if w.WordFor != int(tag)+1 {
		w.WordLabel, w.WordFor = "perms-tag:"+e.Id+":"+sourceID(tag), int(tag)+1
	}
	word := permWordText(tag)
	w.Word.Area.Activation = pointer.ButtonPrimary
	w.Word.Area.AbsolutePosition = true
	w.Word.Width = 300
	return w.Word.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox(w.WordLabel, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, word).Layout),
				kit.Hspace(2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Dropdown, 12, theme.TextFaint)
				}),
			)
		})(gtx)
	}, func() []menus.MenuItem { return u.permWordItems(f, sp, e) })
}

func permWordText(s spacesettings.Source) string {
	if s == spacesettings.Default {
		return "default"
	}
	return s.Pill()
}

func (u *SettingsView) permWordItems(f *SpaceMCPForm, sp core.Space, e *uiview.PermElem) []menus.MenuItem {
	tag := e.State.Tag
	team := u.ShownDialog().SaveFor().Project
	head := map[spacesettings.Source]string{
		spacesettings.Team:    "The team's, in " + spacefile.SharedName,
		spacesettings.You:     "Yours, in " + spacefile.LocalName,
		spacesettings.ThisMac: "Kept by bento on this Mac, in no file",
	}[tag]
	items := []menus.MenuItem{menuHead("perms-word-head:"+e.Id, kit.CmpOr(head, "bento's default"))}
	place := core.MCPToolRule{Server: f.Perms.Chosen, Rule: core.MCPRuleMark}
	back := "back to " + f.Perms.Chosen + "'s mark"
	switch e.Kind {
	case ElemTool:
		place.Tool = e.Text
	case ElemGroup:
		place.Group = core.MCPGroups[e.Group]
	case ElemDefault:
		place.Server, place.Group = "", core.MCPGroups[e.Group]
		back = "back to bento's default"
	default:
		place = core.MCPToolRule{}
	}
	mine := tag == spacesettings.You && !team || tag == spacesettings.Team && team
	if place != (core.MCPToolRule{}) && mine {
		label := "Remove Mine"
		if tag == spacesettings.Team {
			label, back = "Reset", back+" · for the team"
		}
		row := *e
		items = append(items, menus.MenuItem{Id: "btn:perms-reset:" + e.Id, Label: label, Line: back, Action: func() { u.ruleOff(f, sp, team, &row, place) }})
	}
	if tag == spacesettings.Team || tag == spacesettings.You {
		kept := core.KeptMine
		if tag == spacesettings.Team {
			kept = core.KeptProject
		}
		path, line := spaceFilePath(sp, kept), ruleLine(sp, f.Perms.Chosen, e.Text, kept)
		items = append(items, menus.Separator(), menus.MenuItem{Id: "btn:perms-open-rule:" + e.Id, Label: "Open " + filepath.Base(path), Action: func() { u.OpenInBento(path, line) }})
	}
	return items
}
