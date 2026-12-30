package shipview

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"go.yaml.in/yaml/v3"
)

func proposedSpaceID(item core.ID) core.ID { return core.ID(uiview.ProposedSpacePrefix + string(item)) }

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

func (u *ShipView) proposedRoot(it core.ApprovalItem) string {
	if f, ok := it.NewSpaceFactsIn(); ok && f.Root != "" {
		return f.Root
	}
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	return filepath.Clean(uiview.ExpandHomeUI(u.Home(), kit.CmpOr(it.Param(core.UseParamPath), pick.Folder)))
}

func (u *ShipView) proposedName(it core.ApprovalItem) string {
	return kit.CmpOr(strings.TrimSpace(it.Param(core.UseParamName)), filepath.Base(u.proposedRoot(it)))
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

func (u *ShipView) proposalPageOfSpace(it core.ApprovalItem) uiview.ProposalPage {
	n := len(core.NewSpaceSettings(it))
	if it.Param(core.UseParamAccount) != "" {
		n++
	}
	return uiview.ProposalPage{Space: proposedSpaceID(it.ID), Tab: uiview.SpaceTabOverview, Name: u.proposedName(it), N: n, Fresh: true}
}

func (u *ShipView) overlayNewSpace(ov *uiview.ProposalOverlay, real *core.State, it core.ApprovalItem) {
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
	if src, ok := u.SpaceSettings().(uiview.SpaceTextsSource); ok {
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
	ov.State.Spaces = append(ov.State.Spaces, sp)
	ov.Texts[id] = [2][]byte{team, you}
	ov.Spaces[id] = u.WithMacValues(sp, spacesettings.FromTexts(root, team, you, nil))
	ov.Live[id] = u.WithMacValues(sp, before)
	ov.Fresh[id], ov.Base[id] = true, vals
}

func (u *ShipView) proposedSpaceChanges(it core.ApprovalItem) []core.ApprovalItem {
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
		ch := core.SettingChange{Key: "account", Label: "Account", Value: YamlText(acc), ValueLabel: kit.CmpOr(acc, uiview.DefaultAccount),
			OldLabel: uiview.DefaultAccount, Direction: core.DirectionNeutral}
		add(ch, accEdited, YamlText(was), false)
	}
	prop, edited := proposedSettings(it)
	for _, ch := range core.NewSpaceSettings(it) {
		p, i := settingIn(prop, ch.Key)
		yours := edited && (i < 0 || !spacefile.SameValue(p.Value, ch.Value))
		add(ch, yours, p.Value, yours && i < 0)
	}
	return out
}

func (u *ShipView) editProposalValue(card core.ApprovalCard, it core.ApprovalItem, ch core.SettingChange, value string) {
	if row, ok := uiview.ProposedSpaceRow(card, ch.SpaceID); ok {
		u.editProposedSpace(card, row, map[string]string{ch.Key: value})
		return
	}
	u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: value})
}

func (u *ShipView) flushProposedSpace(card core.ApprovalCard, row core.ApprovalItem, edits map[string]string, others bool) {
	pv := u.ShipProposalWin()
	u.editProposedSpace(card, row, edits)
	if !others {
		pv.Refused, pv.RefusedAsk = "", ""
		return
	}
	pv.Refused = uiview.SpaceTabName(u.ShipSpaceTab()) + " can't join the proposal from here: nothing changed · ask the Concierge to add it, or change it once " + u.proposedName(row) + " is made"
	pv.RefusedAsk = "Add to your proposal: " + uiview.SpaceTabName(u.ShipSpaceTab()) + " of " + u.proposedName(row)
	pv.Loaded = ""
}

func (u *ShipView) editProposedSpace(card core.ApprovalCard, row core.ApprovalItem, edits map[string]string) {
	list := core.NewSpaceSettings(row)
	prop, _ := proposedSettings(row)
	var base map[string]string
	if ov := u.ShipProposalWin().Ov; ov != nil {
		base = ov.Base[proposedSpaceID(row.ID)]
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
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamAccount, Value: name})
			}
			continue
		case "sandbox.runs-in":
			if t, ok := runsOfWord(v); ok && core.RunsWord(t) != row.Param(core.UseParamRuns) {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: core.RunsWord(t)})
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
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamSettings, Value: text})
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

func (u *ShipView) ProposedRunsLines(gtx layout.Context, card core.ApprovalCard, row core.ApprovalItem, name string) layout.Dimensions {
	pv := u.ShipProposalWin()
	runs, _ := core.SandboxOfRuns(row.Param(core.UseParamRuns))
	was, yours := row.Proposed[core.UseParamRuns]
	useIt := pv.Link("use-it:runs")
	if useIt.Clicked(gtx) && yours {
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: was})
	}
	usual := u.Live().Sandboxing.DefaultType
	var lines []layout.FlexChild
	if yours {
		wasType, _ := core.SandboxOfRuns(was)
		lines = append(lines, layout.Rigid(u.YoursLine("runs", "yours · the Concierge proposed "+uiview.PresetName(wasType), useIt)))
	} else {
		text := uiview.PresetName(runs) + ": proposed by the Concierge · your usual for new spaces is " + uiview.PresetName(usual) + ", from Settings › Sandboxing"
		if runs == usual {
			text = uiview.PresetName(runs) + ": proposed by the Concierge, as Settings › Sandboxing has it for new spaces"
		}
		lines = append(lines, layout.Rigid(u.Area("new-space-proposal:runs", u.NoteColour(text, theme.TextDim))))
	}
	if runs == core.SandboxNone {
		lines = append(lines, kit.Vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CautionBefore(gtx, "new-space-proposal:runs-loosens", u.Area("new-space-proposal:runs-loosens", u.NoteColour(uiview.LoosensWord+"agents in "+name+" run as you: they can read your whole home folder, your keys included", theme.Batch)))
		}))
	}
	if why := row.Param(core.UseParamWhy); why != "" && !yours {
		lines = append(lines, kit.Vspace(3), layout.Rigid(u.Area("new-space-proposal:why", u.NoteColour("why: "+why, theme.TextDim))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *ShipView) YoursLine(id, text string, useIt *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.Area("proposal-yours:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SourceInk(spacesettings.You), text)
				l.MaxLines = 2
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.QuietLink(gtx, useIt, "btn:use-it:"+id, "Use It")
				})
			}),
		)
	}
}

func (u *ShipView) ProposedSpaceHead(gtx layout.Context, sp core.Space) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Area("settings-space-title:new:"+sp.Name, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "New space · "+sp.Name).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.CardTag(gtx, "new", theme.Accent) }),
			)
		}),
		kit.Vspace(4),
		layout.Rigid(u.Area("settings-space-path:proposed", u.NoteColour("Made when you approve, at "+uiview.TildeUI(u.Home(), sp.Path)+". Nothing is cloned, written or kept before.", theme.TextDim))),
	)
}
