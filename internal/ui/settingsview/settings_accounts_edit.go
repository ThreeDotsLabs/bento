package settingsview

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

const (
	editKindMenu = "account-edit-kind"
	editWayMenu  = "account-edit-way"
)

func (u *SettingsView) openEditAccount(a core.Account, onKind bool) {
	u.startAddAccount()
	p := &u.Settings.acc
	p.editing, p.editOn, p.opened, p.testID = a, true, u.Now(), "draft"
	p.draft = a
	p.draft.Sources = append([]core.SecretSource(nil), a.Sources...)
	p.addName.SetText(a.Name)
	if len(a.Sources) > 0 && a.Value == "" {
		first := a.Sources[0]
		a.Way, a.Value = sourceWayOf(first.Kind), first.Value
		p.draft.Way = a.Way
	}
	switch a.Way {
	case core.WayEnv, core.WayFile:
		p.value.SetText(a.Value)
	case core.WayScript:
		p.script.SetText(a.Value)
	}
	if a.Kind == core.AccountGateway {
		p.url.SetText(a.Gateway.URL)
		u.setModelRows(a.Gateway)
	}
	p.step = addStepForm
	if a.Kind == core.AccountGateway {
		p.step = addStepGateway
	}
	p.team = a.Project() && !a.Mine
	if sp, ok := u.State().Space(a.SpaceID); ok {
		p.sheetSpace = sp.Name
	}
	p.sheet = "add"
	if onKind {
		u.Settings.Win.Sp.Menu(editKindMenu).Area.Open()
	}
}

func editWays(was core.Account) []core.AccountWay {
	ways := []core.AccountWay{core.WayPaste, core.WayEnv, core.WayScript, core.WayFile}
	if was.Project() {
		ways = ways[1:]
	}
	if was.Way == core.WayBrowser {
		ways = append([]core.AccountWay{core.WayBrowser}, ways...)
	}
	return ways
}

func (u *SettingsView) editKinds() []core.AccountKind {
	p := &u.Settings.acc
	var out []core.AccountKind
	for _, k := range core.AccountKinds {
		if k == core.AccountPlan && !core.HasTerminalSignIn(p.draft.Agent) {
			continue
		}
		if k == core.AccountPlan && p.draft.Agent.Name() == string(core.AgentCodex) && p.editing.Kind != core.AccountPlan {
			continue
		}
		out = append(out, k)
	}
	return out
}

func (u *SettingsView) setDraftKind(k core.AccountKind) {
	p := &u.Settings.acc
	p.draft.Kind, p.err = k, ""
	if k == core.AccountGateway {
		p.step = addStepGateway
		if strings.TrimSpace(p.url.Text()) == "" {
			u.fillOpenRouter()
		}
	} else {
		p.step = addStepForm
	}
	if p.draft.SignsInItself() {
		p.draft.Way = core.WayBrowser
		return
	}
	if p.draft.Way == core.WayBrowser && (k != core.AccountPlan || p.editing.Way != core.WayBrowser) {
		p.draft.Way = core.WayScript
		if !p.editing.Project() && k != core.AccountGateway {
			p.draft.Way = core.WayPaste
		}
	}
}

func (u *SettingsView) editHead() []layout.FlexChild {
	p := &u.Settings.acc
	kindLabel, _ := kindName(p.draft.Kind, p.draft.Agent)
	rows := []layout.FlexChild{
		u.formRow("Name", func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Constraints.Max.X, gtx.Dp(220))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return u.uiField(gtx, "field:account-add-name", &p.addName, "Job", false)
		}),
		u.formRow("What you have", func(gtx layout.Context) layout.Dimensions {
			return u.PopUp(gtx, editKindMenu, kindLabel, string(p.draft.Kind), func() []menus.MenuItem {
				var items []menus.MenuItem
				for _, k := range u.editKinds() {
					name, _ := kindName(k, p.draft.Agent)
					items = append(items, menus.MenuItem{Id: editKindMenu + ":" + string(k), Label: name, Radio: true, Ticked: p.draft.Kind == k, Action: func() { u.setDraftKind(k) }})
				}
				return items
			})
		}),
	}
	if p.draft.Kind != core.AccountGateway && !p.draft.SignsInItself() {
		rows = append(rows, u.formRow("Key comes from", func(gtx layout.Context) layout.Dimensions {
			return u.PopUp(gtx, editWayMenu, wayName(p.draft.Way), string(p.draft.Way), func() []menus.MenuItem {
				var items []menus.MenuItem
				for _, w := range editWays(p.editing) {
					if w == core.WayBrowser && p.draft.Kind != core.AccountPlan {
						continue
					}
					items = append(items, menus.MenuItem{Id: editWayMenu + ":" + string(w), Label: wayName(w), Radio: true, Ticked: p.draft.Way == w, Action: func() {
						p.draft.Way, p.err = w, ""
					}})
				}
				return items
			})
		}))
	}
	return append(rows, kit.Vspace(4))
}

func (u *SettingsView) editSheet(gtx layout.Context, cancel layout.FlexChild) layout.Dimensions {
	p := &u.Settings.acc
	body := u.editHead()
	if u.diskChanged() {
		file := ".bento/space.yml"
		if p.editing.Mine {
			file = ".bento/space.local.yml"
		}
		body = append(body, layout.Rigid(u.Area("account-disk-changed", u.detailNoteInk(p.editing.Name+" changed in "+file+" since you opened this: Save puts yours over it.", uiview.SbAmber()))), kit.Vspace(6))
	}
	switch {
	case p.draft.Kind == core.AccountGateway:
		body = append(body, u.addGatewayBody()...)
	case p.draft.SignsInItself():
		body = append(body, layout.Rigid(u.detailNote("A Claude plan signs in with claude where it runs: where it is signed in, and Sign In… for each place, are on the account's page.")), kit.Vspace(10), u.addTestRow(), u.addError())
	case p.draft.Way == core.WayBrowser:
		body = append(body, layout.Rigid(u.detailNote("Signed in with the browser. Sign In Again, on the account's page, signs it in once more.")), kit.Vspace(10), u.addTestRow(), u.addError())
	default:
		body = append(body, u.wayRows()...)
		body = append(body, u.placeRows()...)
		body = append(body, kit.Vspace(10), u.addTestRow(), u.addError())
	}
	save := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &p.save, "btn:account-edit-save", "Save", true)
		})
	})
	return u.sheetCardFoot(gtx, "sheet:account-add", "Edit Account · "+p.editing.Name, &p.addScroll, body, u.spaceSaveFoot(), []layout.FlexChild{cancel, save})
}

func (u *SettingsView) sheetCardFoot(gtx layout.Context, id, title string, scroll *widget.List, body []layout.FlexChild, foot layout.Widget, buttons []layout.FlexChild) layout.Dimensions {
	if foot == nil {
		return u.sheetCard(gtx, id, title, scroll, body, buttons)
	}
	row := layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Bottom: 10}.Layout(gtx, foot)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
				})
			}),
		)
	})
	return u.sheetCard(gtx, id, title, scroll, body, []layout.FlexChild{row})
}

func (u *SettingsView) editedAccount() (core.Account, string) {
	p := &u.Settings.acc
	was := p.editing
	a, tok := u.addDraft()
	a.ID, a.SpaceID = was.ID, was.SpaceID
	a.Handover, a.KeyVar, a.Gets = was.Handover, was.KeyVar, was.Gets
	a.Mine, a.OverTeam, a.FromSecret = was.Mine, was.OverTeam, was.FromSecret
	a.Sources = nil
	if a.SignsInItself() {
		a.Way, a.Value, a.FromSecret = core.WayBrowser, "", ""
		return a, ""
	}
	if kind, ok := sourceKindOf(a.Way); ok && len(p.draft.Sources) > 1 {
		a.Sources = append([]core.SecretSource{{Kind: kind, Value: a.Value}}, p.draft.Sources[1:]...)
		a.Value = ""
	}
	return a, tok
}

func (u *SettingsView) saveEdit(now time.Time) {
	p := &u.Settings.acc
	was := p.editing
	a, tok := u.editedAccount()
	if was.Project() {
		u.saveSpaceEdit(now, was, a)
		return
	}
	switch {
	case a.Way == core.WayPaste && tok == "" && was.Way != core.WayPaste:
		p.err = u.secretsKept("Paste the token: it is kept in your Keychain.")
		return
	case a.Way == core.WayBrowser && was.Way != core.WayBrowser && !a.SignsInItself():
		p.err = "A browser sign-in is added with Add Account…, or signed in again on the account's page."
		return
	}
	if err := u.State().ValidateAccount(a); err != nil {
		p.err = err.Error()
		return
	}
	u.Sink().Push(core.UpdateAccount{Account: a})
	if tok != "" && u.AccountsSrc() != nil {
		if err := u.AccountsSrc().SetAccountToken(a.ID, tok); err != nil {
			p.err = err.Error()
			return
		}
	}
	if u.AccountsSrc() != nil {
		u.AccountsSrc().AccountChanged(a.ID)
	}
	u.carryTest(a.ID)
	u.keepAccountStep(u.savedWords(was, a), []core.Command{core.UpdateAccount{Account: was}}, a.ID)
	u.closeEditSheet(a.ID)
}

func (u *SettingsView) carryTest(id core.ID) {
	p := &u.Settings.acc
	if p.savedAt == nil {
		p.savedAt, p.carried = map[core.ID]time.Time{}, map[core.ID]core.AccountTest{}
	}
	p.savedAt[id] = u.Now()
	delete(p.carried, id)
	if u.AccountsSrc() == nil {
		return
	}
	if t, ok := u.AccountsSrc().AccountTestOf(p.testID); ok && !t.Running && u.draftTestShown(t) {
		p.carried[id] = t
	}
}

func (u *SettingsView) testOf(id core.ID) (core.AccountTest, bool) {
	p := &u.Settings.acc
	if u.AccountsSrc() == nil {
		return core.AccountTest{}, false
	}
	t, ok := u.AccountsSrc().AccountTestOf(id)
	saved, was := p.savedAt[id]
	if !was || ok && (t.Running || !t.At.Before(saved)) {
		return t, ok
	}
	c, ok := p.carried[id]
	return c, ok
}

func (u *SettingsView) closeEditSheet(sel core.ID) {
	p := &u.Settings.acc
	p.err, p.sheet, p.editOn, p.editing = "", "", false, core.Account{}
	if sel != "" {
		p.sel, p.testAllShown = sel, false
	}
}

func (u *SettingsView) keepAccountStep(what string, undo []core.Command, changed core.ID) {
	w := &u.Settings.Win
	name := ""
	if a, ok := u.State().Account(changed); ok {
		name = a.Name
	}
	st := settingsStep{what: what, told: true, undone: "Undone: the change of " + name + ".", page: uiview.PageAccounts, at: u.Now(), kinds: []string{"account-edit"}, undo: undo, changed: changed}
	w.Steps = append(w.Steps, st)
	w.Balloon = uiview.SettingsBalloon{Text: what, Until: u.Now().Add(balloonFor)}
}

func (u *SettingsView) savedWords(was, a core.Account) string {
	text := "Saved: " + a.Name
	if a.Kind != was.Kind {
		kind, _ := kindName(a.Kind, a.Agent)
		text += " is " + lowerFirst(kind) + " now"
	}
	text += "."
	if n := len(u.State().AgentsOn(was.ID)); n > 0 {
		text += " Its " + usage.AgentsWord(n) + " get it at their next request."
	}
	return text
}

func (u *SettingsView) OpenAccountEdit(id core.ID) {
	u.OpenSettingsAt(uiview.PageAccounts)
	a, ok := u.State().Account(id)
	if !ok || a.Way == core.WayTerminal {
		return
	}
	u.Settings.acc.sel, u.Settings.acc.testAllShown = id, false
	u.openEditAccount(a, false)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (u *SettingsView) editKindButton(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		if u.AccountsSrc() == nil {
			return layout.Dimensions{}
		}
		t, ok := u.testOf(a.ID)
		if !ok || t.Running || t.OK || t.Kind == "" || t.Kind == a.Kind {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &p.editKind, "btn:account-edit-kind", "Edit…", false)
		})
	}
}

func (u *SettingsView) draftTestShown(t core.AccountTest) bool {
	p := &u.Settings.acc
	return t.Running || !t.At.Before(p.opened)
}

func (u *SettingsView) spaceSaveFoot() layout.Widget {
	p := &u.Settings.acc
	spaceID := p.editing.SpaceID
	if !p.editOn {
		spaceID = p.forSpace
	}
	sp, ok := u.State().Space(spaceID)
	if !ok {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		if p.saveFor[0].Clicked(gtx) && !sp.NoGit {
			p.team = true
		}
		if p.saveFor[1].Clicked(gtx) {
			p.team = false
		}
		if sp.NoGit {
			p.team = false
		}
		file := filepath.Join(spacefile.Dir, spacefile.LocalName)
		if p.team {
			file = filepath.Join(spacefile.Dir, spacefile.SharedName)
		}
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return flowMiddle(gtx, 10, 4,
					u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Change for").Layout,
					func(gtx layout.Context) layout.Dimensions {
						look := uiview.SegLookOf(kit.ButtonSmall)
						segH := u.SegHeight(gtx, look)
						gtx.Constraints.Min = image.Point{}
						return u.SegTrackOf(gtx, look, "account-save-for", func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.levelSegment(gtx, look, segH, &p.saveFor[1], "account-save-for:mine", "Only me", !p.team)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if sp.NoGit {
										return u.levelSegmentGreyed(gtx, look, segH, &p.saveFor[0], "account-save-for:team", "The team", noGitWhy(sp.Name), p.team)
									}
									return u.levelSegment(gtx, look, segH, &p.saveFor[0], "account-save-for:team", "The team", p.team)
								}),
							)
						})
					},
					u.Area("account-save-file", u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, file).Layout),
				)
			}),
		}
		if sp.NoGit {
			rows = append(rows, kit.Vspace(4), layout.Rigid(u.Area("account-save-for:why", u.detailNote(noGitWhy(sp.Name)))))
		}
		rows = append(rows, kit.Vspace(4), layout.Rigid(u.Area("account-reach", u.detailNote(u.spaceReach(sp)))))
		return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
}

func (u *SettingsView) spaceReach(sp core.Space) string {
	p := &u.Settings.acc
	was := p.editing
	name := strings.TrimSpace(p.addName.Text())
	var text string
	switch {
	case !p.editOn && p.team:
		text = "The team: written in .bento/space.yml as " + sp.Name + "'s account; teammates get it when you commit and push."
	case !p.editOn:
		text = "Only me: written in .bento/space.local.yml as " + sp.Name + "'s account, for you alone."
	case p.team:
		text = "The team: .bento/space.yml changes here; teammates get it when you commit and push."
	case was.OverTeam || !was.Mine:
		text = "Only me: your own version in .bento/space.local.yml, over the team's; the team's stays as it is."
	default:
		text = "Only me: .bento/space.local.yml, for you alone."
	}
	if !p.editOn || was.FromSecret == "" {
		return text
	}
	inItsForm := was.Mine == !p.team && core.SameAccountName(was.Name, name) && p.draft.Kind == core.AccountPlan
	switch {
	case !inItsForm && len(p.draft.Sources) > 1:
		text += " Written as an entry of accounts:, which holds one place to try: the first."
	case !inItsForm && p.draft.Kind != core.AccountPlan:
		text += " Written as an entry of accounts:, which stands in place of the older sign-in secret " + was.FromSecret + "."
	}
	return text
}

func (u *SettingsView) saveSpaceEdit(now time.Time, was, a core.Account) {
	p := &u.Settings.acc
	if u.AccountsSrc() == nil {
		return
	}
	undo, err := u.AccountsSrc().WriteSpaceAccount(now, was, a, p.team)
	if err != nil {
		p.err = err.Error()
		return
	}
	sp, _ := u.State().Space(a.SpaceID)
	if p.team {
		u.Settings.Win.noteTeamWrite(sp.ID)
		u.Settings.Win.accountsTeam = sp.ID
	}
	u.keepAccountStep(u.spaceSavedWords(sp, was, a, p.team), undo, was.ID)
	id := spaceAccountID(sp, a)
	u.carryTest(id)
	u.closeEditSheet(id)
}

func spaceAccountID(sp core.Space, a core.Account) core.ID {
	for _, x := range sp.Accounts {
		if x.Agent.Name() == a.Agent.Name() && core.SameAccountName(x.Name, a.Name) {
			return x.ID
		}
	}
	return a.ID
}

func (u *SettingsView) spaceSavedWords(sp core.Space, was, a core.Account, team bool) string {
	n := len(u.State().AgentsOn(was.ID))
	agents := ""
	if n > 0 {
		agents = " Your " + usage.AgentsWord(n) + " get it at their next request"
	}
	switch {
	case team && agents != "":
		return "Saved in .bento/space.yml." + agents + "; teammates when you commit and push."
	case team:
		return "Saved in .bento/space.yml. Teammates get it when you commit and push."
	case was.OverTeam || was.ID != "" && !was.Mine:
		if agents != "" {
			return "Saved for you in .bento/space.local.yml, over the team's." + agents + "; the team's stays as it is."
		}
		return "Saved for you in .bento/space.local.yml, over the team's; the team's stays as it is."
	}
	if agents != "" {
		return "Saved for you in .bento/space.local.yml." + agents + "."
	}
	return "Saved for you in .bento/space.local.yml."
}

func (u *SettingsView) useTeamAgain(now time.Time, a core.Account) {
	p := &u.Settings.acc
	if u.AccountsSrc() == nil {
		return
	}
	undo, err := u.AccountsSrc().UseTeamAccount(now, a)
	if err != nil {
		p.err = err.Error()
		return
	}
	u.keepAccountStep("Using the team's "+a.Name+" again, from .bento/space.yml. Yours is gone from .bento/space.local.yml.", undo, a.ID)
}

func (u *SettingsView) spaceAccountLines(a core.Account) []layout.FlexChild {
	var rows []layout.FlexChild
	for _, src := range laterPlaces(a) {
		rows = append(rows, kit.Vspace(3), layout.Rigid(u.detailNote("Then, if it prints nothing: "+placeWords(src)+".")))
	}
	return append(rows, u.spaceAccountFile(a)...)
}

func (u *SettingsView) spaceAccountFile(a core.Account) []layout.FlexChild {
	p := &u.Settings.acc
	var rows []layout.FlexChild
	where := "The team's, in .bento/space.yml."
	if a.Mine {
		where = "In .bento/space.local.yml, for you alone."
		if a.OverTeam {
			where = "In .bento/space.local.yml, for you alone, over the team's in .bento/space.yml."
		}
	}
	rows = append(rows, kit.Vspace(3), layout.Rigid(u.Area("account-file", u.detailNote(where))))
	if a.TeamChanged {
		rows = append(rows, kit.Vspace(3), layout.Rigid(u.Area("account-team-changed", u.detailNoteInk("The team changed theirs in .bento/space.yml since you saved yours; yours stays over it.", uiview.SbAmber()))))
	}
	if a.Mine && a.OverTeam {
		rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &p.useTeam, "btn:account-use-team", "Use the Team's Again", false)
		}))
	}
	return rows
}

func laterPlaces(a core.Account) []core.SecretSource {
	if len(a.Sources) < 2 {
		return nil
	}
	return a.Sources[1:]
}

func placeWords(src core.SecretSource) string {
	switch src.Kind {
	case core.SourceEnv:
		return "$" + src.Value + " from your terminal"
	case core.SourceFile:
		return "the file " + src.Value
	case core.SourceKeychain:
		return "the Keychain item " + src.Value
	}
	return "the command " + firstScriptLine(src.Value)
}

func (u *SettingsView) diskChanged() bool {
	p := &u.Settings.acc
	if !p.editOn || !p.editing.Project() {
		return false
	}
	now, ok := u.State().Account(p.editing.ID)
	if !ok {
		return false
	}
	return now.Kind != p.editing.Kind || now.Way != p.editing.Way || now.Value != p.editing.Value || !slices.Equal(now.Sources, p.editing.Sources) || now.Keep != p.editing.Keep || now.Mine != p.editing.Mine
}

func (u *SettingsView) placeRows() []layout.FlexChild {
	p := &u.Settings.acc
	if _, ok := sourceKindOf(p.draft.Way); p.editing.FromSecret == "" || !ok {
		return nil
	}
	later := laterPlaces(p.draft)
	if len(p.placeX) < len(later) {
		p.placeX = make([]widget.Clickable, len(later)+1)
	}
	var rows []layout.FlexChild
	for i, src := range later {
		rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.placeX[i].Clicked(gtx) {
				p.draft.Sources = slices.Delete(slices.Clone(p.draft.Sources), i+1, i+2)
				if len(p.draft.Sources) < 2 {
					p.draft.Sources = nil
				}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("account-place:"+uiview.Itoa(i+1), u.detailNote("Then, if it prints nothing: "+placeWords(src)+"."))),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &p.placeX[i], "btn:account-place-remove:"+uiview.Itoa(i+1), "Remove")
				}),
			)
		}))
	}
	rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if p.placeAdd.Clicked(gtx) {
			p.placeOpen = !p.placeOpen
		}
		if p.placeOK.Clicked(gtx) {
			name := strings.TrimPrefix(strings.TrimSpace(p.placeVar.Text()), "$")
			if name != "" {
				if len(p.draft.Sources) == 0 {
					kind, _ := sourceKindOf(p.draft.Way)
					p.draft.Sources = []core.SecretSource{{Kind: kind}}
				}
				p.draft.Sources = append(slices.Clone(p.draft.Sources), core.SecretSource{Kind: core.SourceEnv, Value: name})
				p.placeVar.SetText("")
				p.placeOpen = false
			}
		}
		if !p.placeOpen {
			return u.Link(gtx, &p.placeAdd, "btn:account-place-add", "+ Another Place to Try")
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Then a variable from your terminal").Layout),
			kit.Hspace(8),
			layout.Flexed(1, u.Field("field:account-place-var", "", &p.placeVar, "CLAUDE_CODE_OAUTH_TOKEN", false)),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &p.placeOK, "btn:account-place-ok", "Add", false)
			}),
		)
	}))
	return rows
}

func sourceWayOf(k core.SecretSourceKind) core.AccountWay {
	switch k {
	case core.SourceEnv:
		return core.WayEnv
	case core.SourceFile:
		return core.WayFile
	}
	return core.WayScript
}

func sourceKindOf(w core.AccountWay) (core.SecretSourceKind, bool) {
	switch w {
	case core.WayScript:
		return core.SourceCommand, true
	case core.WayEnv:
		return core.SourceEnv, true
	case core.WayFile:
		return core.SourceFile, true
	}
	return "", false
}

func spaceWayWhy(w core.AccountWay) string {
	switch w {
	case core.WayBrowser:
		return "A space's files say how to get a key, never the key: a sign-in stays in This Mac's Keychain."
	case core.WayPaste:
		return "A token stays in This Mac's Keychain too."
	}
	return ""
}

func (u *SettingsView) addForRow() layout.FlexChild {
	p := &u.Settings.acc
	return u.formRow("For", func(gtx layout.Context) layout.Dimensions {
		value, note := "Every space", "Kept by bento, in no file: any space can pick it."
		if sp, ok := u.State().Space(p.forSpace); ok {
			value, note = sp.Name, "In "+sp.Name+"'s files, for its agents only."
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.PopUp(gtx, "account-add-for", value, string(p.forSpace), func() []menus.MenuItem {
					items := []menus.MenuItem{{Id: "account-add-for:mac", Label: "Every space", Hint: "kept by bento", Radio: true, Ticked: p.forSpace == "", Action: func() { p.forSpace, p.team = "", false }}}
					for _, sp := range u.State().Spaces {
						if sp.Path == "" {
							continue
						}
						items = append(items, menus.MenuItem{Id: "account-add-for:" + string(sp.ID), Label: sp.Name, Hint: "in its files", Radio: true, Ticked: p.forSpace == sp.ID, Action: func() {
							p.forSpace, p.team, p.sheetSpace = sp.ID, false, sp.Name
						}})
					}
					return items
				})
			}),
			kit.Vspace(4),
			layout.Rigid(u.Area("account-add-for:note", u.detailNote(note))),
		)
	})
}

func (u *SettingsView) firstAccountNote() layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		sp, ok := u.State().Space(p.forSpace)
		if !ok {
			return layout.Dimensions{}
		}
		text := sp.Name + " has no " + u.State().AgentTypeName(p.draft.Agent) + " account yet: this one becomes its account."
		switch {
		case sp.Account != "":
			file := spacefile.SharedName
			if sp.AccountMine {
				file = spacefile.LocalName
			}
			text = sp.Name + "'s agents keep " + sp.Account + ", picked in its " + file + ": pick this one in Space Settings › " + sp.Name + " › Agent."
		default:
			for _, x := range sp.Accounts {
				if x.Agent.Name() == p.draft.Agent.Name() {
					text = sp.Name + "'s agents keep " + x.Name + ": pick this one in Space Settings › " + sp.Name + " › Agent."
					break
				}
			}
		}
		return layout.Inset{Top: 8}.Layout(gtx, u.Area("account-add-first", u.detailNote(text)))
	})
}

func (u *SettingsView) addSpaceAccount(now time.Time) {
	p := &u.Settings.acc
	a, _ := u.addDraft()
	a.SpaceID = p.forSpace
	if why := spaceWayWhy(a.Way); why != "" && !a.SignsInItself() {
		p.err = why
		return
	}
	undo, err := u.AccountsSrc().WriteSpaceAccount(now, core.Account{}, a, p.team)
	if err != nil {
		p.err = err.Error()
		return
	}
	sp, _ := u.State().Space(p.forSpace)
	what := "Added to .bento/space.local.yml: for you alone."
	if p.team {
		u.Settings.Win.noteTeamWrite(sp.ID)
		u.Settings.Win.accountsTeam = sp.ID
		what = "Added to .bento/space.yml: teammates get it when you commit and push."
	}
	if got, _, ok := u.State().SpaceAccount(sp.ID, a.Agent); ok && core.SameAccountName(got.Name, a.Name) {
		what = strings.Replace(what, ": ", ": "+sp.Name+"'s new agents use it; ", 1)
		what = strings.Replace(what, "; for you alone", ", for you alone", 1)
	}
	id := spaceAccountID(sp, a)
	u.keepAccountStep(what, undo, id)
	u.closeEditSheet(id)
}

func (u *SettingsView) sheetSpaceGone() string {
	p := &u.Settings.acc
	id, name := p.forSpace, ""
	if p.editOn {
		id = p.editing.SpaceID
	}
	if id == "" {
		return ""
	}
	if _, ok := u.State().Space(id); ok {
		return ""
	}
	name = p.sheetSpace
	if name == "" {
		name = "Its space"
	}
	return name
}
