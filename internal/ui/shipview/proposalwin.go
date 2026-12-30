package shipview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"go.yaml.in/yaml/v3"
)

type ProposalWhere struct {
	card          core.ID
	page          string
	seen          map[string]bool
	compare, only bool
}

func (u *ShipView) KeepProposalWhere() {
	pv := u.ShipProposalWin()
	if pv.Card == "" {
		return
	}
	u.ProposalWas = ProposalWhere{card: pv.Card, page: u.ShownPageKey(), seen: pv.Seen, compare: pv.Compare, only: pv.Only}
}

func proposalKey(card core.ApprovalCard) string {
	var b strings.Builder
	b.WriteString(string(card.ID))
	for _, ch := range card.SettingChanges() {
		b.WriteString("\x00" + string(ch.SpaceID) + "\x01" + string(ch.Side) + "\x01" + ch.Key + "\x01" + ch.Value)
	}
	for _, it := range proposedSpaces(card) {
		b.WriteString("\x00" + string(it.ID))
		for _, k := range []string{core.UseParamName, core.UseParamRuns, core.UseParamAccount, core.UseParamSettings, core.UseParamNewSpace} {
			b.WriteString("\x01" + it.Param(k))
		}
	}
	return b.String()
}

func (u *ShipView) ShownProposal() (core.ApprovalCard, bool) {
	pv := u.ShipProposalWin()
	if pv.Card == "" || !u.SettingsOpen() || u.ShipSettingsDraft() {
		return core.ApprovalCard{}, false
	}
	card, ok := u.Live().Card(pv.Card)
	if !ok || !card.Open() || !u.ConfigureCard(card) {
		return core.ApprovalCard{}, false
	}
	return card, true
}

func (u *ShipView) NoteProposalDrawn(card core.ApprovalCard, now time.Time) {
	pv := u.ShipProposalWin()
	if pv.Number != 0 && card.Proposal != pv.Number {
		pv.Landed = now
	}
	pv.Number = card.Proposal
}

func (u *ShipView) proposalDeaf(card core.ApprovalCard, now time.Time) bool {
	if u.CardDeaf(card, now) {
		return true
	}
	pv := u.ShipProposalWin()
	if pv.Landed.IsZero() {
		return false
	}
	left := uiview.ProposalGuard - now.Sub(pv.Landed)
	if left <= 0 {
		return false
	}
	u.WakeAt(now.Add(left))
	return true
}

func (u *ShipView) cardHoldsOlder(card core.ApprovalCard) bool {
	w := u.Cards()[card.ID]
	if w == nil {
		return false
	}
	for k := range w.Homes {
		h := &w.Homes[k]
		if h.Frame != 0 && h.Frame+1 >= u.FrameN() && h.Held.ID != "" {
			return true
		}
	}
	return false
}

func (u *ShipView) showHeldProposal(gtx layout.Context, card core.ApprovalCard) {
	w := u.Cards()[card.ID]
	if w == nil {
		return
	}
	for k := range w.Homes {
		h := &w.Homes[k]
		if h.Held.ID == "" {
			continue
		}
		from := h.Held
		h.Held, h.Shown, h.Landed = core.ApprovalCard{}, card.Proposal, gtx.Now
		h.Morph.Land(u.MorphHost(), gtx, from, card)
	}
	u.WakeAt(gtx.Now)
}

func (u *ShipView) WaitingProposal() (core.ApprovalCard, bool) {
	card, ok := u.State().CardOf(core.CallerConcierge)
	if !ok || !card.Open() || !u.ConfigureCard(card) || len(card.SettingChanges()) == 0 && len(proposedSpaces(card)) == 0 {
		return core.ApprovalCard{}, false
	}
	if c, shown := u.ShownProposal(); shown && c.ID == card.ID {
		return core.ApprovalCard{}, false
	}
	return card, true
}

func (u *ShipView) Live() *core.State {
	if u.LiveState() != nil {
		return u.LiveState()
	}
	return u.State()
}

func (u *ShipView) ProposalOverlayOf(card core.ApprovalCard) *uiview.ProposalOverlay {
	pv := u.ShipProposalWin()
	key := proposalKey(card)
	if pv.Ov != nil && pv.Ov.Key == key {
		return pv.Ov
	}
	real := u.Live()
	st := uiview.SettingsSnapshot(real)
	st.Spaces = slices.Clone(real.Spaces)
	ov := &uiview.ProposalOverlay{Key: key, State: st, Spaces: map[core.ID]*spacesettings.Space{}, Live: map[core.ID]*spacesettings.Space{}, Texts: map[core.ID][2][]byte{},
		Fresh: map[core.ID]bool{}, Base: map[core.ID]map[string]string{}}
	bySpace := map[core.ID][]core.SettingChange{}
	var order []core.ID
	for _, ch := range card.SettingChanges() {
		if ch.ThisMac() {
			r, ok := appsettings.Find(ch.Key)
			if !ok {
				continue
			}
			if cmd, err := r.Set(st, ch.Key, ch.Value); err == nil {
				_, _ = core.Apply(st, cmd)
			}
			continue
		}
		if _, ok := bySpace[ch.SpaceID]; !ok {
			order = append(order, ch.SpaceID)
		}
		bySpace[ch.SpaceID] = append(bySpace[ch.SpaceID], ch)
	}
	for _, id := range order {
		i := slices.IndexFunc(st.Spaces, func(sp core.Space) bool { return sp.ID == id })
		if i < 0 {
			continue
		}
		sp := st.Spaces[i]
		var team, you []byte
		if src, ok := u.SpaceSettings().(uiview.SpaceTextsSource); ok {
			team, you, _ = src.SpaceTexts(sp.Path)
		}
		for _, ch := range bySpace[id] {
			if ch.Secret || ch.Side == core.SideMac {
				continue
			}
			l, text := spacefile.Mine, &you
			if ch.Side == core.SideTeam {
				l, text = spacefile.Project, &team
			}
			if out, err := spacefile.SetValueText(l.Rel(), *text, ch.Key, ch.Value); err == nil {
				*text = out
			}
		}
		if f, err := spacefile.FromText(team, you); err == nil {
			if f.Found && f.HasSandbox {
				st.Spaces[i].Sandbox = f.Sandbox
			}
			proposalOverlayMCP(st, id, f)
			for _, ch := range bySpace[id] {
				if ch.Side != core.SideMac {
					continue
				}
				now, _ := st.Space(id)
				if cmd, err := spacesettings.MacCommand(st, now, f.Scripts(), ch.Key, ch.Value); err == nil {
					_, _ = core.Apply(st, cmd)
				}
			}
		}
		ov.Texts[id] = [2][]byte{team, you}
		sp, _ = st.Space(id)
		ov.Spaces[id] = u.WithMacValues(sp, spacesettings.FromTexts(sp.Path, team, you, nil))
		live := uiview.DefaultSpaceSettings()
		if u.SpaceSettings() != nil && sp.Path != "" {
			if s := u.SpaceSettings().SpaceSettings(sp.Path); s != nil {
				live = s
			}
		}
		ov.Live[id] = u.WithMacValues(sp, live)
	}
	for _, it := range proposedSpaces(card) {
		u.overlayNewSpace(ov, real, it)
	}
	pv.Ov = ov
	return ov
}

func (u *ShipView) ProposalSettingsOf(sp core.Space) *spacesettings.Space {
	pv := u.ShipProposalWin()
	if !u.InProposal() || pv.Ov == nil {
		return nil
	}
	return pv.Ov.Spaces[sp.ID]
}

func (u *ShipView) LiveSettingsOf(sp core.Space) *spacesettings.Space {
	if pv := u.ShipProposalWin(); u.InProposal() && pv.Ov != nil {
		if s, ok := pv.Ov.Live[sp.ID]; ok {
			return s
		}
	}
	return nil
}

func (u *ShipView) ReviewInSettings(card core.ApprovalCard) {
	u.CountUse(func(c *reportpb.Usage) { c.Approvals.Cards.ReviewedInSettings++ })
	pages := u.ProposalPages(card)
	if !u.ConfigureCard(card) || len(pages) == 0 {
		for _, it := range card.Items {
			if ch, ok := core.SettingChangeOf(it); ok && !it.Off {
				u.ShowSettingRow(ch)
				return
			}
		}
		u.OpenSettingsAt(uiview.PageSpaces)
		return
	}
	if u.ShipSettingsDraft() {
		return
	}
	if !u.SettingsOpen() {
		u.SeedSettings()
	}
	u.FlushSettings()
	pv := u.ShipProposalWin()
	*pv = uiview.ProposalWin{Card: card.ID}
	u.ShipClearSettingsUndo()
	first := pages[0]
	if was := u.ProposalWas; was.card == card.ID {
		pv.Seen, pv.Compare, pv.Only = was.seen, was.compare, was.only
		for _, p := range pages {
			if p.Key() == was.page {
				first = p
			}
		}
	}
	u.ProposalWas = ProposalWhere{}
	u.WithProposal(func() { u.showProposalPage(first) })
}

func (u *ShipView) ReviewWaitingProposal() {
	if u.ReviewProposalWhy() != "" {
		return
	}
	card, _ := u.WaitingProposal()
	u.ReviewInSettings(card)
}

func (u *ShipView) ReviewProposalWhy() string {
	card, ok := u.WaitingProposal()
	switch {
	case !ok:
		return "No settings proposal is waiting on a Concierge card"
	case u.cardHoldsOlder(card):
		return "The Concierge's card shows an older proposal: show the newest there first"
	}
	return ""
}

func (u *ShipView) SyncProposal(gtx layout.Context) {
	pv := u.ShipProposalWin()
	if !u.InProposal() || pv.Ov == nil || pv.Loaded == pv.Ov.Key {
		return
	}
	if pv.Loaded != "" && u.TypingInSettings(gtx) {
		return
	}
	pv.Loaded = pv.Ov.Key
	u.ReloadSettingsControls()
}

func PageOfChange(ch core.SettingChange) uiview.ProposalPage {
	if ch.ThisMac() {
		r, _ := appsettings.Find(ch.Key)
		for _, p := range uiview.SettingsPages {
			if p.Name == r.Page {
				return uiview.ProposalPage{Page: p.Page, Name: p.Name}
			}
		}
		return uiview.ProposalPage{Page: uiview.PageGeneral, Name: "General"}
	}
	tab := uiview.SpaceTabSandbox
	if r, ok := spacesettings.Find(ch.Key); ok {
		for _, p := range uiview.SpacePageOrder {
			if p.Name == r.Page() {
				tab = p.Tab
			}
		}
	}
	return uiview.ProposalPage{Space: ch.SpaceID, Tab: tab, Name: ch.SpaceName + " › " + uiview.SpaceTabName(tab), SpaceName: ch.SpaceName, Short: uiview.SpaceTabName(tab)}
}

func groupBySpace(pages []uiview.ProposalPage) []uiview.ProposalPage {
	out := make([]uiview.ProposalPage, 0, len(pages))
	done := make([]bool, len(pages))
	for i, p := range pages {
		if done[i] {
			continue
		}
		out, done[i] = append(out, p), true
		if !p.Under() {
			continue
		}
		for j := i + 1; j < len(pages); j++ {
			if !done[j] && pages[j].Under() && pages[j].Space == p.Space {
				out, done[j] = append(out, pages[j]), true
			}
		}
	}
	return out
}

func (u *ShipView) ProposalPages(card core.ApprovalCard) []uiview.ProposalPage {
	var out []uiview.ProposalPage
	for _, it := range card.Items {
		if core.ProposesSpace(it) && !it.Off {
			out = append(out, u.proposalPageOfSpace(it))
			continue
		}
		if it.TeamCommit() && !it.Off {
			out = append(out, uiview.ProposalPage{Commit: it.ID, Space: it.Step.Team.Space, Name: "Commit in " + it.Step.Team.SpaceName, SpaceName: it.Step.Team.SpaceName, Short: "Commit", N: 1})
			continue
		}
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off {
			continue
		}
		p := PageOfChange(ch)
		if i := slices.IndexFunc(out, func(o uiview.ProposalPage) bool { return o.Key() == p.Key() }); i >= 0 {
			out[i].N++
			continue
		}
		p.N = 1
		out = append(out, p)
	}
	return groupBySpace(out)
}

func (u *ShipView) ShownPageKey() string {
	if c := u.ShipProposalWin().Commit; c != "" {
		return "commit:" + string(c)
	}
	if u.ShipDialogKind() == uiview.DialogSpaceSettings {
		return string(u.ShipDialogTarget()) + ":" + uiview.SpaceTabID(u.ShipSpaceTab())
	}
	return "mac:" + uiview.PageName(u.ShipSettingsPage())
}

func (u *ShipView) showProposalPage(p uiview.ProposalPage) {
	if p.Commit != "" {
		u.FlushSettings()
		u.ShipProposalWin().Commit = p.Commit
		return
	}
	if p.Space == "" {
		u.GoToAppPage(p.Page)
		if card, ok := u.ShownProposal(); ok {
			for _, ch := range card.SettingChanges() {
				if ch.ThisMac() && PageOfChange(ch).Key() == p.Key() {
					u.ShipProposalWin().LandApp = ch.Key
					break
				}
			}
		}
		return
	}
	sp, ok := u.State().Space(p.Space)
	if !ok {
		return
	}
	other := u.ShipDialogKind() != uiview.DialogSpaceSettings || u.ShipDialogTarget() != sp.ID
	u.ShowSpacePage(sp, p.Tab)
	if other && u.ShipDialogTarget() == sp.ID {
		u.ShipProposalWin().Loaded = ""
		u.ShipSpacePageToTop(p.Tab)
	}
	if p.Fresh {
		if u.ShipSaveForTeam() {
			u.ShipSetSaveForTeam(false)
		}
		return
	}
	card, ok := u.ShownProposal()
	if !ok {
		return
	}
	for _, ch := range card.SettingChanges() {
		if ch.SpaceID == p.Space && PageOfChange(ch).Key() == p.Key() {
			u.ShowPaneOf(sp, ch.Key)
			team := ch.Side == core.SideTeam && !sp.NoGit
			if team != u.ShipSaveForTeam() {
				u.ShipSetSaveForTeam(team)
			}
			break
		}
	}
	u.landOnFirstChange(card, p)
}

func (u *ShipView) ProposalChangeAt(card core.ApprovalCard, space core.ID, keys []string) (core.ApprovalItem, core.SettingChange, bool) {
	items := u.ProposalChangesAt(card, space, keys)
	if len(items) == 0 {
		return core.ApprovalItem{}, core.SettingChange{}, false
	}
	ch, _ := core.SettingChangeOf(items[0])
	return items[0], ch, true
}

func (u *ShipView) ProposalChangesAt(card core.ApprovalCard, space core.ID, keys []string) []core.ApprovalItem {
	items := card.Items
	if row, ok := uiview.ProposedSpaceRow(card, space); ok {
		items = u.proposedSpaceChanges(row)
	}
	var out []core.ApprovalItem
	for _, it := range items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || ch.SpaceID != space || space == "" && !ch.ThisMac() {
			continue
		}
		for _, k := range keys {
			if k != "" && (k == ch.Key || spacefile.MatchPath(k, ch.Key)) {
				out = append(out, it)
				break
			}
		}
	}
	return out
}

func proposalItemOf(card core.ApprovalCard, space core.ID, key string) (core.ApprovalItem, bool) {
	for _, it := range card.Items {
		if ch, ok := core.SettingChangeOf(it); ok && !it.Off && ch.SpaceID == space && ch.Key == key {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func (u *ShipView) FlushProposal(card core.ApprovalCard, cmds []core.Command) {
	pv := u.ShipProposalWin()
	var edits map[string]string
	var written []SideEdit
	var space core.ID
	var alone []string
	switch u.ShipDialogKind() {
	case uiview.DialogSettings:
		edits = appEdits(u.State(), cmds)
		if slices.ContainsFunc(cmds, func(c core.Command) bool { return !appsettings.Writes(c) }) {
			alone = append(alone, uiview.PageName(u.ShipSettingsPage()))
		}
	case uiview.DialogSpaceSettings:
		space = u.ShipDialogTarget()
		edits = u.SpaceEdits()
		sp, _ := u.State().Space(space)
		texts, _ := u.ProposalTextsOf(sp)
		var rest []core.Command
		var err error
		written, rest, err = ReplayOnTexts(texts, cmds)
		written = append(written, BentosOwnEdits(rest)...)
		others := err != nil || slices.ContainsFunc(rest, writesBentosOwn)
		if row, ok := uiview.ProposedSpaceRow(card, space); ok {
			u.flushProposedSpace(card, row, edits, others || len(written) > 0)
			return
		}
		if others {
			edits[""] = ""
		}
	}
	var refused []string
	for _, e := range written {
		if !u.ProposeOnSide(card, space, e) {
			refused = append(refused, SettingName(space, e.Key))
		}
	}
	keys := make([]string, 0, len(edits))
	for k := range edits {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v := edits[k]
		if k == "" {
			refused = append(refused, uiview.SpaceTabName(u.ShipSpaceTab()))
			continue
		}
		it, ok := proposalItemOf(card, space, k)
		if !ok {
			if !u.AddToProposal(card, space, k, v) {
				refused = append(refused, SettingName(space, k))
			}
			continue
		}
		if !slices.Contains(it.Editable, core.ChangeParamValue) {
			refused = append(refused, SettingName(space, k))
			continue
		}
		if same(it.Param(core.ChangeParamValue), v, space) {
			continue
		}
		if it.ByUser && same(it.Param(core.ChangeParamOld), v, space) {
			v = it.Param(core.ChangeParamOld)
		}
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: v})
	}
	switch {
	case len(refused) == 0 && len(alone) == 0:
		pv.Refused, pv.RefusedAsk = "", ""
		return
	case len(refused) == 0:
		pv.Refused = strings.Join(alone, ", ") + " is yours alone, never in a proposal: nothing changed · change it by hand once the proposal is decided"
		pv.RefusedAsk = ""
	default:
		pv.Refused = strings.Join(refused, ", ") + " can't join the proposal from here: nothing changed · ask the Concierge to add it, or change it by hand once the proposal is decided"
		pv.RefusedAsk = "Add to your proposal: " + strings.Join(refused, ", ")
	}
	pv.Loaded = ""
}

const addedByYouLine = core.AddedByYou + " · not in the Concierge's proposal"

func same(a, b string, space core.ID) bool {
	if space == "" {
		return a == b
	}
	return spacefile.SameValue(a, b)
}

func (u *ShipView) AddToProposal(card core.ApprovalCard, space core.ID, key, value string) bool {
	side := core.ChangeSide("")
	if space != "" {
		side = core.SideYou
		if sp, ok := u.Live().Space(space); ok && u.ShipSaveForTeam() && !sp.NoGit {
			side = core.SideTeam
		}
	}
	return u.addToProposalOn(card, space, side, key, value)
}

func (u *ShipView) ProposeOnSide(card core.ApprovalCard, space core.ID, e SideEdit) bool {
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || ch.SpaceID != space || ch.Side != e.Side || ch.Key != e.Key {
			continue
		}
		if !slices.Contains(it.Editable, core.ChangeParamValue) {
			return false
		}
		v := e.Value
		if same(it.Param(core.ChangeParamValue), v, space) {
			return true
		}
		if it.ByUser && same(it.Param(core.ChangeParamOld), v, space) {
			v = it.Param(core.ChangeParamOld)
		}
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: v})
		return true
	}
	return u.addToProposalOn(card, space, e.Side, e.Key, e.Value)
}

func (u *ShipView) addToProposalOn(card core.ApprovalCard, space core.ID, side core.ChangeSide, key, value string) bool {
	if space != "" && strings.HasPrefix(key, "sandbox.secrets.") {
		return false
	}
	name := ""
	if space != "" {
		sp, ok := u.Live().Space(space)
		if !ok {
			return true
		}
		name = sp.Name
	}
	for _, it := range card.Items {
		if ch, ok := core.SettingChangeOf(it); ok && it.Off && ch.SpaceID == space && ch.Side == side && ch.Key == key {
			u.Sink().Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID})
			u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: value})
			return true
		}
	}
	ch := core.SettingChange{Key: key, SpaceID: space, SpaceName: name, Side: side, Value: value, Old: u.valueNow(space, side, key), Label: SettingName(space, key)}
	if same(ch.Old, value, space) {
		return true
	}
	ch.ValueLabel, ch.OldLabel = uiview.ChangeValueLabel(ch, ch.Value), uiview.ChangeValueLabel(ch, ch.Old)
	u.Sink().Push(core.AddSettingToProposal{CardID: card.ID, Change: ch})
	return true
}

func (u *ShipView) valueNow(space core.ID, side core.ChangeSide, key string) string {
	if space == "" {
		return appsettings.Values(u.Live())[key]
	}
	sp, ok := u.Live().Space(space)
	if !ok || u.SpaceSettings() == nil {
		return ""
	}
	set := u.SpaceSettings().SpaceSettings(sp.Path)
	if set == nil {
		return ""
	}
	if side == core.SideMac {
		text, _ := spacesettings.MacText(u.Live(), sp, set.File.Scripts(), key)
		return text
	}
	team, you := set.Sides()
	if v, ok := you[key]; ok && side != core.SideTeam {
		return v
	}
	return team[key]
}

func SettingName(space core.ID, key string) string {
	if space == "" {
		return appsettings.Name(key)
	}
	return spacesettings.Name(key)
}

func appEdits(over *core.State, cmds []core.Command) map[string]string {
	if len(cmds) == 0 {
		return nil
	}
	after := uiview.SettingsSnapshot(over)
	for _, c := range cmds {
		_, _ = core.Apply(after, c)
	}
	was, now := appsettings.Values(over), appsettings.Values(after)
	out := map[string]string{}
	for k, v := range now {
		if was[k] != v {
			out[k] = v
		}
	}
	return out
}

func writesBentosOwn(cmd core.Command) bool {
	_, ok := cmd.(core.DecideMCPServer)
	return ok
}

func BentosOwnEdits(cmds []core.Command) []SideEdit {
	var out []SideEdit
	for _, c := range cmds {
		switch c := c.(type) {
		case core.SetSpaceAgentTools:
			out = append(out, SideEdit{Side: core.SideMac, Key: core.AgentToolsKey, Value: strconv.FormatBool(!c.Off)})
		case core.SetGitHubGrants:
			out = append(out, SideEdit{Side: core.SideMac, Key: "mac.github-reads", Value: spacesettings.GitHubReadsText(c.Rows)})
		case core.SetSpaceChanges:
			out = append(out, SideEdit{Side: core.SideMac, Key: "mac.changes", Value: spacesettings.ChangesText(c.Changes)})
		case core.SetGitHubWritesAll:
			rows := make([]core.GitHubGrantRow, len(c.Rows))
			for i, r := range c.Rows {
				rows[i] = core.GitHubGrantRow{Repo: r.Repo, Writes: r.Writes}
			}
			out = append(out, SideEdit{Side: core.SideMac, Key: "mac.github-writes", Value: spacesettings.GitHubWritesText(rows)})
		}
	}
	return out
}

func PackagesText(names []string) string {
	if len(names) == 0 {
		return ""
	}
	words := make([]string, len(names))
	for i, n := range names {
		words[i] = YamlText(n)
	}
	return "[" + strings.Join(words, ", ") + "]"
}

func YamlText(s string) string {
	if s == "" {
		return ""
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return s
	}
	return strings.TrimSpace(string(b))
}

func (u *ShipView) HoldForProposal(cmd core.Command) bool {
	if !u.InProposal() || !WritesSettings(cmd) {
		return false
	}
	u.SaidHeld("Approve or discard the open proposal before changing this setting.")
	return true
}

func (u *ShipView) HeldInProposal() bool {
	if !u.InProposal() {
		return false
	}
	u.SaidHeld("Approve or discard the open proposal before running this action.")
	return true
}

func (u *ShipView) SaidHeld(words string) {
	pv := u.ShipProposalWin()
	pv.Refused, pv.RefusedAsk, pv.Loaded = words, "", ""
}

func WritesSettings(cmd core.Command) bool {
	if appsettings.Writes(cmd) {
		return true
	}
	switch cmd.(type) {
	case core.WriteSpaceSetting, core.RemoveSpaceSetting, core.SetSpaceSandbox, core.SaveSpaceConfig, core.SetSpaceAccount, core.SetSpaceRun,
		core.EditSpaceReview, core.EditSpaceReviews, core.GrantSandbox, core.SaveSpaceWorktree, core.SaveSpaceMCP, core.SaveSpaceRules,
		core.SetGitHubGrants, core.SetSpaceAgentTools, core.RenameSpace,
		core.SetSpaceChanges, core.SetGitHubWritesAll,
		core.DecideMCPServer,
		core.CreateSpace, core.NewSpace,
		core.AddAccount, core.RemoveAccount, core.RestoreAccount, core.SetAgentTypes,
		core.RevokeGrant, core.RevokeGrants, core.RevokeGitHubGrant, core.RevokeSandboxGrant, core.GitHubLogout, core.SetEverywhereRules,
		core.SetConciergeSettings, core.SetMCPKeyCommand,
		core.AllowTeamChanges, core.KeepMineTeamChanges, core.UndoTeamAnswer, core.RevokeTeamValues, core.SetTeamSettings, core.SetRepoTrust,
		core.AllowScripts, core.StopAllowingScript, core.AskScriptAgain,
		core.UndoSettingsChange, core.ClearPRSuggestOff:
		return true
	}
	return false
}
