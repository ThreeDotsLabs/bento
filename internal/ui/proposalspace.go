package ui

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const proposedSpacePrefix = "proposed:"

func proposedSpaceID(item core.ID) core.ID { return core.ID(proposedSpacePrefix + string(item)) }

func isProposedSpace(id core.ID) bool { return strings.HasPrefix(string(id), proposedSpacePrefix) }

const proposalAddedParam = "proposal_added"

func proposedSpaces(card core.ApprovalCard) []core.ApprovalItem {
	var out []core.ApprovalItem
	for _, it := range card.Items {
		if core.ProposesSpace(it) && !it.Off {
			out = append(out, it)
		}
	}
	return out
}

func proposedSpaceRow(card core.ApprovalCard, id core.ID) (core.ApprovalItem, bool) {
	if !isProposedSpace(id) {
		return core.ApprovalItem{}, false
	}
	it, ok := card.Item(core.ID(strings.TrimPrefix(string(id), proposedSpacePrefix)))
	if !ok || it.Off || !core.ProposesSpace(it) {
		return core.ApprovalItem{}, false
	}
	return it, true
}

func (u *UI) proposedRoot(it core.ApprovalItem) string {
	if f, ok := it.NewSpaceFactsIn(); ok && f.Root != "" {
		return f.Root
	}
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	return filepath.Clean(expandHomeUI(u.home(), cmpOr(it.Param(core.UseParamPath), pick.Folder)))
}

func (u *UI) proposedName(it core.ApprovalItem) string {
	return cmpOr(strings.TrimSpace(it.Param(core.UseParamName)), filepath.Base(u.proposedRoot(it)))
}

func proposedSettings(it core.ApprovalItem) (list []core.SettingChange, edited bool) {
	was, ok := it.Proposed[core.UseParamSettings]
	if !ok {
		return core.NewSpaceSettings(it), false
	}
	_ = json.Unmarshal([]byte(was), &list)
	return list, true
}

func settingIn(list []core.SettingChange, key string) (core.SettingChange, int) {
	i := slices.IndexFunc(list, func(c core.SettingChange) bool { return c.Key == key })
	if i < 0 {
		return core.SettingChange{}, -1
	}
	return list[i], i
}

func (u *UI) proposalPageOfSpace(it core.ApprovalItem) proposalPage {
	n := len(core.NewSpaceSettings(it))
	if it.Param(core.UseParamAccount) != "" {
		n++
	}
	return proposalPage{space: proposedSpaceID(it.ID), tab: spaceTabOverview, name: u.proposedName(it), n: n, fresh: true}
}

func (u *UI) overlayNewSpace(ov *proposalOverlay, real *core.State, it core.ApprovalItem) {
	id := proposedSpaceID(it.ID)
	root := u.proposedRoot(it)
	f, hasFacts := it.NewSpaceFactsIn()
	runs, _ := core.SandboxOfRuns(it.Param(core.UseParamRuns))
	base := f.Sandbox
	if !hasFacts || base.Type != runs {
		st := real.Sandboxing
		st.DefaultType = runs
		base = sandbox.NewSpaceSandbox(st, func(core.SandboxType) bool { return true })
	}
	var team, you []byte
	if src, ok := u.spaceSettings.(spaceTextsSource); ok {
		team, you, _ = src.SpaceTexts(root)
	}
	set := func(key, text string) {
		if out, err := spacefile.SetValueText(spacefile.Mine.Rel(), you, key, text); err == nil {
			you = out
		}
	}
	folder := spacesettings.FromTexts(root, team, you, nil)
	baseVals := map[string]string{}
	if base.On() {
		baseVals = spacesettings.TeamValues(spacefile.Render("", spacefile.Config{Sandbox: base}))
	} else if folder.File.HasSandbox {
		baseVals["sandbox.runs-in"] = "none"
	}
	keys := make([]string, 0, len(baseVals))
	for k := range baseVals {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if v, ok := folder.Value(k); !ok || !spacefile.SameValue(v.Text, baseVals[k]) {
			set(k, baseVals[k])
		}
	}
	before := spacesettings.FromTexts(root, team, you, nil)
	vals := map[string]string{}
	for _, v := range before.Values {
		vals[v.Key] = v.Text
	}
	for _, ch := range core.NewSpaceSettings(it) {
		set(ch.Key, ch.Value)
	}
	sp := core.Space{ID: id, Name: u.proposedName(it), Path: root, Sandbox: base, Account: it.Param(core.UseParamAccount)}
	if hasFacts && it.Param(core.UseParamPick) != "clone" {
		sp.NoGit = !f.Git
	}
	if file, err := spacefile.FromText(team, you); err == nil && file.HasSandbox {
		sp.Sandbox = file.Sandbox
	}
	ov.state.Spaces = append(ov.state.Spaces, sp)
	ov.texts[id] = [2][]byte{team, you}
	ov.spaces[id] = u.withMacValues(sp, spacesettings.FromTexts(root, team, you, nil))
	ov.live[id] = u.withMacValues(sp, before)
	ov.fresh[id], ov.base[id] = true, vals
}

func (u *UI) proposedSpaceChanges(it core.ApprovalItem) []core.ApprovalItem {
	id, name := proposedSpaceID(it.ID), u.proposedName(it)
	var out []core.ApprovalItem
	add := func(ch core.SettingChange, yours bool, proposed string, added bool) {
		ch.SpaceID, ch.SpaceName, ch.Side = id, name, core.SideYou
		x := core.ApprovalItem{ID: it.ID, Kind: core.KindChangeSetting, Params: ch.Params(), Editable: []string{core.ChangeParamValue}}
		if yours {
			x.Proposed = map[string]string{core.ChangeParamValue: proposed}
		}
		if added {
			x.Params[proposalAddedParam] = "true"
		}
		out = append(out, x)
	}
	acc := it.Param(core.UseParamAccount)
	was, accEdited := it.Proposed[core.UseParamAccount]
	if acc != "" || accEdited {
		ch := core.SettingChange{Key: "account", Label: "Account", Value: yamlText(acc), ValueLabel: cmpOr(acc, defaultAccount),
			OldLabel: defaultAccount, Direction: core.DirectionNeutral}
		add(ch, accEdited, yamlText(was), false)
	}
	prop, edited := proposedSettings(it)
	for _, ch := range core.NewSpaceSettings(it) {
		p, i := settingIn(prop, ch.Key)
		yours := edited && (i < 0 || !spacefile.SameValue(p.Value, ch.Value))
		add(ch, yours, p.Value, yours && i < 0)
	}
	return out
}

func (u *UI) editProposalValue(card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, value string) {
	if row, ok := proposedSpaceRow(card, ch.SpaceID); ok {
		u.editProposedSpace(card, row, map[string]string{ch.Key: value})
		return
	}
	u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: value})
}

func (u *UI) flushProposedSpace(card core.ApprovalCard, row core.ApprovalItem, edits map[string]string, others bool) {
	pv := &u.settings.win.proposal
	u.editProposedSpace(card, row, edits)
	if !others {
		pv.refused, pv.refusedAsk = "", ""
		return
	}
	pv.refused = spaceTabName(u.dialog.spaceTab) + " can't join the proposal from here: nothing changed · ask the Concierge to add it, or change it once " + u.proposedName(row) + " is made"
	pv.refusedAsk = "Add to your proposal: " + spaceTabName(u.dialog.spaceTab) + " of " + u.proposedName(row)
	pv.loaded = ""
}

func (u *UI) editProposedSpace(card core.ApprovalCard, row core.ApprovalItem, edits map[string]string) {
	list := core.NewSpaceSettings(row)
	prop, _ := proposedSettings(row)
	var base map[string]string
	if ov := u.settings.win.proposal.ov; ov != nil {
		base = ov.base[proposedSpaceID(row.ID)]
	}
	keys := make([]string, 0, len(edits))
	for k := range edits {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	changed := false
	for _, k := range keys {
		v := edits[k]
		switch k {
		case "":
			continue
		case "account":
			var name string
			if yaml.Unmarshal([]byte(v), &name) != nil {
				name = v
			}
			if name != row.Param(core.UseParamAccount) {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamAccount, Value: name})
			}
			continue
		case "sandbox.runs-in":
			if t, ok := runsOfWord(v); ok && core.RunsWord(t) != row.Param(core.UseParamRuns) {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: core.RunsWord(t)})
			}
			continue
		}
		cur, i := settingIn(list, k)
		p, inProp := settingIn(prop, k)
		if r, ok := spacesettings.Find(k); ok && v == "" && inProp >= 0 {
			v = r.Default
		}
		if v == "" || inProp < 0 && spacefile.SameValue(v, base[k]) {
			if i >= 0 {
				list = slices.Delete(list, i, i+1)
				changed = true
			}
			continue
		}
		if i >= 0 && spacefile.SameValue(cur.Value, v) {
			continue
		}
		ch := p
		if inProp < 0 || !spacefile.SameValue(p.Value, v) {
			ch = spacesettings.NewSpaceChange(k, v)
			ch.SpaceID, ch.SpaceName, ch.Why = core.DraftSpaceID, u.proposedName(row), p.Why
		}
		if i >= 0 {
			list[i] = ch
		} else {
			list = append(list, ch)
		}
		changed = true
	}
	if !changed {
		return
	}
	text := ""
	if len(list) > 0 {
		b, err := json.Marshal(list)
		if err != nil {
			return
		}
		text = string(b)
	}
	if text != row.Param(core.UseParamSettings) {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamSettings, Value: text})
	}
}

func runsOfWord(text string) (core.SandboxType, bool) {
	var w string
	if yaml.Unmarshal([]byte(text), &w) != nil {
		w = text
	}
	switch w {
	case "none":
		return core.SandboxNone, true
	case "mac":
		return core.SandboxMac, true
	case "docker":
		return core.SandboxDocker, true
	case "vm":
		return core.SandboxVM, true
	}
	return "", false
}

func (p *proposalWin) nameEditor(id core.ID) *widget.Editor {
	if p.names == nil {
		p.names = map[core.ID]*widget.Editor{}
	}
	ed := p.names[id]
	if ed == nil {
		ed = &widget.Editor{SingleLine: true, Submit: true}
		p.names[id] = ed
	}
	return ed
}

func (u *UI) newSpaceProposalItems(gtx layout.Context, p *spacePage) {
	card, ok := u.shownProposal()
	if !ok {
		return
	}
	row, ok := proposedSpaceRow(card, p.sp.ID)
	if !ok {
		return
	}
	pv := &u.settings.win.proposal
	d := p.d
	name := p.sp.Name
	pick, _ := core.ParseUsePick(row.Param(core.UseParamPick))
	clone := pick.Clone
	if row.Problem != "" {
		p.add(4, u.area("new-space-proposal:problem", u.noteColour(upperFirst(row.Problem), theme.Danger)))
	}

	status := core.FolderLine
	if f, ok := row.NewSpaceFactsIn(); ok && f.Git {
		status = "Git repository"
		if f.Branch != "" {
			status += " · branch " + f.Branch
		}
	}
	if clone {
		status = "A git link: " + row.Param(core.UseParamURL) + ", cloned into " + row.Param(core.UseParamPath) + " on Approve, not before · Settings › GitHub says where clones go"
	}
	proposedSheetRow(p, false, setRow{id: "new-space-folder", label: "Folder", control: u.dimMono(tildeUI(u.home(), p.sp.Path)), help: status,
		tag: func(gtx layout.Context) layout.Dimensions { return u.proposalTag(gtx, "proposal-tag:folder", false) }})

	ed := pv.nameEditor(p.sp.ID)
	want := strings.TrimSpace(row.Param(core.UseParamName))
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			break
		}
		if _, changed := ev.(widget.ChangeEvent); changed {
			if typed := strings.TrimSpace(ed.Text()); typed != want {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamName, Value: typed})
				want = typed
			}
		}
	}
	if !gtx.Source.Focused(ed) && strings.TrimSpace(ed.Text()) != want {
		ed.SetText(want)
	}
	wasName, nameYours := row.Proposed[core.UseParamName]
	useName := pv.link("use-it:name")
	if useName.Clicked(gtx) && nameYours {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamName, Value: wasName})
		ed.SetText(wasName)
	}
	var nameMore layout.Widget
	if nameYours {
		nameMore = u.yoursLine("name", "yours · the Concierge proposed "+cmpOr(wasName, filepath.Base(p.sp.Path)), useName)
	}
	proposedSheetRow(p, nameYours, setRow{id: "new-space-name", label: "Name", control: u.field("field:name", "", ed, filepath.Base(p.sp.Path), false), more: nameMore,
		tag: func(gtx layout.Context) layout.Dimensions { return u.proposalTag(gtx, "proposal-tag:name", nameYours) }})

	p.heading("new-space-cards", "How agents run here", "each card says what it blocks")
	p.add(10, func(gtx layout.Context) layout.Dimensions {
		return u.presetCardsRow(gtx, &d.sandbox, func(t core.SandboxType) {
			if w := core.RunsWord(t); w != row.Param(core.UseParamRuns) {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: w})
			}
		})
	}, "sandbox.runs-in")
	p.add(8, func(gtx layout.Context) layout.Dimensions { return u.proposedRunsLines(gtx, card, row, name) })

	switch {
	case clone:
		p.heading("repo-check", "For "+name+", from its files", "read once it is cloned")
		p.text("new-space:check-after-clone", "Approve clones it first; then Sandbox › For "+name+" says what "+presetName(d.sandbox.sb.Type)+" does with its compose file, .env addresses, lockfiles and tools.")
	default:
		u.repoCheckSection(gtx, p)
	}

	p.add(14, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
	p.row(setRow{key: "account", keys: []string{"accounts.*"}, label: "Account", control: u.spaceAccountWidget(&d.agent, false)})

	var rest []string
	for _, ch := range core.NewSpaceSettings(row) {
		rest = append(rest, ch.Key)
	}
	if len(rest) > 0 {
		p.heading("new-space-rest", "And what else "+name+" gets", "each setting as its page has it")
		p.items = append(p.items, u.rowsOfKeys(gtx, p, rest)...)
	}
}

func proposedSheetRow(p *spacePage, yours bool, r setRow) {
	u := p.u
	p.add(0, func(gtx layout.Context) layout.Dimensions {
		return u.changedRowBar(gtx, yours, func(gtx layout.Context) layout.Dimensions { return u.setRowView(gtx, p, r) })
	})
}

func (u *UI) rowsOfKeys(gtx layout.Context, p *spacePage, keys []string) []spaceItem {
	pages := map[spaceTab]*spacePage{}
	shown := map[spaceTab]map[int]bool{}
	var out []spaceItem
	for _, k := range keys {
		tab := tabOfKey(k)
		q := pages[tab]
		if q == nil {
			q = u.newSpacePage(p.d, p.sp)
			switch tab {
			case spaceTabSandbox:
				u.sandboxPage(gtx, q)
			case spaceTabAgent:
				u.agentPage(gtx, q)
			case spaceTabImage:
				u.imagePage(gtx, q)
			}
			pages[tab], shown[tab] = q, map[int]bool{}
		}
		i := itemOf(q.items, k)
		if i < 0 {
			v, _ := p.s.Value(k)
			p := p
			out = append(out, spaceItem{keys: []string{k}, w: func(gtx layout.Context) layout.Dimensions {
				return u.setRowView(gtx, p, setRow{key: k, label: spacesettings.Name(k), control: u.plainValue(listWords(v.Row.ValueLabel(v.Text)), false)})
			}})
			continue
		}
		if shown[tab][i] {
			continue
		}
		shown[tab][i] = true
		it := q.items[i]
		it.top = 0
		out = append(out, it)
	}
	return out
}

func (u *UI) proposedRunsLines(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, name string) layout.Dimensions {
	pv := &u.settings.win.proposal
	runs, _ := core.SandboxOfRuns(row.Param(core.UseParamRuns))
	was, yours := row.Proposed[core.UseParamRuns]
	useIt := pv.link("use-it:runs")
	if useIt.Clicked(gtx) && yours {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: was})
	}
	usual := u.live().Sandboxing.DefaultType
	var lines []layout.FlexChild
	if yours {
		wasType, _ := core.SandboxOfRuns(was)
		lines = append(lines, layout.Rigid(u.yoursLine("runs", "yours · the Concierge proposed "+presetName(wasType), useIt)))
	} else {
		text := presetName(runs) + ": proposed by the Concierge · your usual for new spaces is " + presetName(usual) + ", from Settings › Sandboxing"
		if runs == usual {
			text = presetName(runs) + ": proposed by the Concierge, as Settings › Sandboxing has it for new spaces"
		}
		lines = append(lines, layout.Rigid(u.area("new-space-proposal:runs", u.noteColour(text, theme.TextDim))))
	}
	if runs == core.SandboxNone {
		lines = append(lines, vspace(3), layout.Rigid(u.area("new-space-proposal:runs-loosens", u.noteColour("⚠ loosens · agents in "+name+" run as you: they can read your whole home folder, your keys included", theme.Batch))))
	}
	if why := row.Param(core.UseParamWhy); why != "" && !yours {
		lines = append(lines, vspace(3), layout.Rigid(u.area("new-space-proposal:why", u.noteColour("why: "+why, theme.TextDim))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) yoursLine(id, text string, useIt *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("proposal-yours:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, sourceInk(spacesettings.You), text)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, useIt, "btn:use-it:"+id, "Use It")
				})
			}),
		)
	}
}

func (u *UI) proposedSpaceHead(gtx layout.Context, sp core.Space) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.area("settings-space-title:new:"+sp.Name, u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "New space · "+sp.Name).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.cardTag(gtx, "new", theme.Accent) }),
			)
		}),
		vspace(4),
		layout.Rigid(u.area("settings-space-path:proposed", u.noteColour("Made when you approve, at "+tildeUI(u.home(), sp.Path)+". Nothing is cloned, written or kept before.", theme.TextDim))),
	)
}
