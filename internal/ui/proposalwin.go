package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type proposalWin struct {
	card                                        core.ID
	seen                                        map[string]bool
	compare, only                               bool
	compareBtn, onlyBtn                         widget.Clickable
	readAgain, revise, discard, approve, review widget.Clickable
	pins                                        map[core.ID]*widget.Clickable
	more                                        widget.Clickable
	pageBtns                                    []widget.Clickable
	links                                       map[string]*widget.Clickable
	loaded                                      string
	refused, refusedAsk                         string
	askRefused                                  widget.Clickable
	ov                                          *proposalOverlay
	landApp                                     string
	gets                                        map[core.ID]spacesettings.Tldr
	names                                       map[core.ID]*widget.Editor
	commit                                      core.ID
	commitMsg                                   *widget.Editor
	commitOf                                    core.ID
	commitSeen, commitSent                      string
	commitYours, commitUseIt                    widget.Clickable
	number                                      int
	landed                                      time.Time
	showNewer                                   widget.Clickable
}

const proposalGroup = "In the proposal"

type proposalWhere struct {
	card          core.ID
	page          string
	seen          map[string]bool
	compare, only bool
}

func (u *UI) keepProposalWhere() {
	pv := &u.settings.win.proposal
	if pv.card == "" {
		return
	}
	u.proposalWas = proposalWhere{card: pv.card, page: u.shownPageKey(), seen: pv.seen, compare: pv.compare, only: pv.only}
}

func (p *proposalWin) link(id string) *widget.Clickable {
	if p.links == nil {
		p.links = map[string]*widget.Clickable{}
	}
	c := p.links[id]
	if c == nil {
		c = &widget.Clickable{}
		p.links[id] = c
	}
	return c
}

type proposalOverlay struct {
	key    string
	state  *core.State
	spaces map[core.ID]*spacesettings.Space
	live   map[core.ID]*spacesettings.Space
	texts  map[core.ID][2][]byte
	fresh  map[core.ID]bool
	base   map[core.ID]map[string]string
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

func (u *UI) shownProposal() (core.ApprovalCard, bool) {
	pv := &u.settings.win.proposal
	if pv.card == "" || !u.settingsOpen() || u.dialog.isDraft() {
		return core.ApprovalCard{}, false
	}
	card, ok := u.live().Card(pv.card)
	if !ok || !card.Open() || !u.configureCard(card) {
		return core.ApprovalCard{}, false
	}
	return card, true
}

func (u *UI) noteProposalDrawn(card core.ApprovalCard, now time.Time) {
	pv := &u.settings.win.proposal
	if pv.number != 0 && card.Proposal != pv.number {
		pv.landed = now
	}
	pv.number = card.Proposal
}

func (u *UI) proposalDeaf(card core.ApprovalCard, now time.Time) bool {
	if u.cardDeaf(card, now) {
		return true
	}
	pv := &u.settings.win.proposal
	if pv.landed.IsZero() {
		return false
	}
	left := proposalGuard - now.Sub(pv.landed)
	if left <= 0 {
		return false
	}
	u.wakeAt(now.Add(left))
	return true
}

func (u *UI) cardHoldsOlder(card core.ApprovalCard) bool {
	w := u.cards[card.ID]
	if w == nil {
		return false
	}
	for k := range w.homes {
		h := &w.homes[k]
		if h.frame != 0 && h.frame+1 >= u.frameN && h.held.ID != "" {
			return true
		}
	}
	return false
}

func (u *UI) showHeldProposal(gtx layout.Context, card core.ApprovalCard) {
	w := u.cards[card.ID]
	if w == nil {
		return
	}
	for k := range w.homes {
		h := &w.homes[k]
		if h.held.ID == "" {
			continue
		}
		from := h.held
		h.held, h.shown, h.landed = core.ApprovalCard{}, card.Proposal, gtx.Now
		h.morph.land(u, gtx, from, card)
	}
	u.wakeAt(gtx.Now)
}

func (u *UI) waitingProposal() (core.ApprovalCard, bool) {
	card, ok := u.state.CardOf(core.CallerConcierge)
	if !ok || !card.Open() || !u.configureCard(card) || len(card.SettingChanges()) == 0 && len(proposedSpaces(card)) == 0 {
		return core.ApprovalCard{}, false
	}
	if c, shown := u.shownProposal(); shown && c.ID == card.ID {
		return core.ApprovalCard{}, false
	}
	return card, true
}

func (u *UI) withProposal(fn func()) {
	card, ok := u.shownProposal()
	if !ok {
		if u.settings.win.proposal.card != "" {
			u.leaveProposal()
		}
		fn()
		return
	}
	ov := u.proposalOverlayOf(card)
	real := u.state
	u.state, u.liveState, u.inProposal = ov.state, real, true
	defer func() { u.state, u.liveState, u.inProposal = real, nil, false }()
	fn()
}

func (u *UI) live() *core.State {
	if u.liveState != nil {
		return u.liveState
	}
	return u.state
}

func (u *UI) proposalOverlayOf(card core.ApprovalCard) *proposalOverlay {
	pv := &u.settings.win.proposal
	key := proposalKey(card)
	if pv.ov != nil && pv.ov.key == key {
		return pv.ov
	}
	real := u.live()
	st := settingsSnapshot(real)
	st.Spaces = slices.Clone(real.Spaces)
	ov := &proposalOverlay{key: key, state: st, spaces: map[core.ID]*spacesettings.Space{}, live: map[core.ID]*spacesettings.Space{}, texts: map[core.ID][2][]byte{},
		fresh: map[core.ID]bool{}, base: map[core.ID]map[string]string{}}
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
		if src, ok := u.spaceSettings.(spaceTextsSource); ok {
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
		ov.texts[id] = [2][]byte{team, you}
		sp, _ = st.Space(id)
		ov.spaces[id] = u.withMacValues(sp, spacesettings.FromTexts(sp.Path, team, you, nil))
		live := defaultSpaceSettings()
		if u.spaceSettings != nil && sp.Path != "" {
			if s := u.spaceSettings.SpaceSettings(sp.Path); s != nil {
				live = s
			}
		}
		ov.live[id] = u.withMacValues(sp, live)
	}
	for _, it := range proposedSpaces(card) {
		u.overlayNewSpace(ov, real, it)
	}
	pv.ov = ov
	return ov
}

func (u *UI) proposalSettingsOf(sp core.Space) *spacesettings.Space {
	pv := &u.settings.win.proposal
	if !u.inProposal || pv.ov == nil {
		return nil
	}
	return pv.ov.spaces[sp.ID]
}

func (u *UI) liveSettingsOf(sp core.Space) *spacesettings.Space {
	if pv := &u.settings.win.proposal; u.inProposal && pv.ov != nil {
		if s, ok := pv.ov.live[sp.ID]; ok {
			return s
		}
	}
	return nil
}

func (u *UI) reviewInSettings(card core.ApprovalCard) {
	pages := u.proposalPages(card)
	if !u.configureCard(card) || len(pages) == 0 {
		for _, it := range card.Items {
			if ch, ok := core.SettingChangeOf(it); ok && !it.Off {
				u.showSettingRow(ch)
				return
			}
		}
		u.openSettingsAt(pageSpaces)
		return
	}
	if u.dialog.isDraft() {
		return
	}
	if !u.settingsOpen() {
		u.seedSettings()
	}
	u.flushSettings()
	w := &u.settings.win
	w.proposal = proposalWin{card: card.ID}
	w.steps, w.balloon = nil, settingsBalloon{}
	first := pages[0]
	if was := u.proposalWas; was.card == card.ID {
		w.proposal.seen, w.proposal.compare, w.proposal.only = was.seen, was.compare, was.only
		for _, p := range pages {
			if p.key() == was.page {
				first = p
			}
		}
	}
	u.proposalWas = proposalWhere{}
	u.withProposal(func() { u.showProposalPage(first) })
}

func (u *UI) reviewWaitingProposal() {
	card, ok := u.waitingProposal()
	if !ok || u.cardHoldsOlder(card) {
		return
	}
	u.reviewInSettings(card)
}

func (u *UI) leaveProposal() {
	w := &u.settings.win
	w.proposal = proposalWin{}
	w.ap = applyState{}
	if !u.settingsOpen() {
		return
	}
	if d := u.dialog; d.kind == dialogSpaceSettings && isProposedSpace(d.target) {
		u.dialog = &dialogState{kind: dialogSettings}
		u.settings.page = pageSpaces
		u.restoreSettingsForm(u.state)
		return
	}
	u.reloadSettingsControls()
}

func (u *UI) reloadSettingsControls() {
	d := u.dialog
	w := &u.settings.win
	w.ap = applyState{}
	switch d.kind {
	case dialogSettings:
		u.restoreSettingsForm(u.state)
	case dialogSpaceSettings:
		sp, ok := u.state.Space(d.target)
		if !ok {
			return
		}
		tab, team := d.spaceTab, d.saveFor.project
		u.loadSpaceForms(d, sp)
		d.spaceTab, d.saveFor.project = tab, team
		d.followSaveFor()
		u.loadProposalAgent(d, sp)
		u.loadProposalForms(d, sp)
		if w.sp.hash == nil {
			w.sp.hash = map[core.ID]string{}
		}
		w.sp.hash[sp.ID] = u.spaceSettingsOf(sp).File.Hash
		w.sp.seeded = nil
	}
}

func (u *UI) loadProposalAgent(d *dialogState, sp core.Space) {
	pv := &u.settings.win.proposal
	if !u.inProposal || pv.ov == nil {
		return
	}
	texts, ok := pv.ov.texts[sp.ID]
	src, has := u.spaceConfig.(draftConfigSource)
	if !ok || !has {
		return
	}
	cfg, err := src.DraftConfig(texts[0], texts[1])
	if err != nil {
		return
	}
	a := &d.agent
	shared := a.shared.Value
	a.cfg = cfg
	agent, run := cfg.Agent, cfg.Run
	if shared {
		agent, run = cfg.Project, cfg.RunProject
	}
	a.cmd.SetText(agent.Command)
	a.dir.setText(agent.Dir)
	a.run.SetText(run)
	a.effort = agent.Effort
}

func (u *UI) syncProposal(gtx layout.Context) {
	pv := &u.settings.win.proposal
	if !u.inProposal || pv.ov == nil || pv.loaded == pv.ov.key {
		return
	}
	if pv.loaded != "" && u.typingInSettings(gtx) {
		return
	}
	pv.loaded = pv.ov.key
	u.reloadSettingsControls()
}

type proposalPage struct {
	space            core.ID
	name             string
	spaceName, short string
	tab              spaceTab
	page             settingsPage
	n                int
	fresh            bool
	commit           core.ID
}

func (p proposalPage) key() string {
	if p.commit != "" {
		return "commit:" + string(p.commit)
	}
	if p.space == "" {
		return "mac:" + pageName(p.page)
	}
	return string(p.space) + ":" + spaceTabID(p.tab)
}

func pageOfChange(ch core.SettingChange) proposalPage {
	if ch.ThisMac() {
		r, _ := appsettings.Find(ch.Key)
		for _, p := range settingsPages {
			if p.name == r.Page {
				return proposalPage{page: p.page, name: p.name}
			}
		}
		return proposalPage{page: pageGeneral, name: "General"}
	}
	tab := spaceTabSandbox
	if r, ok := spacesettings.Find(ch.Key); ok {
		for _, p := range spacePageOrder {
			if p.name == r.Page() {
				tab = p.tab
			}
		}
	}
	return proposalPage{space: ch.SpaceID, tab: tab, name: ch.SpaceName + " › " + spaceTabName(tab), spaceName: ch.SpaceName, short: spaceTabName(tab)}
}

func (p proposalPage) under() bool { return p.spaceName != "" }

func groupBySpace(pages []proposalPage) []proposalPage {
	out := make([]proposalPage, 0, len(pages))
	done := make([]bool, len(pages))
	for i, p := range pages {
		if done[i] {
			continue
		}
		out, done[i] = append(out, p), true
		if !p.under() {
			continue
		}
		for j := i + 1; j < len(pages); j++ {
			if !done[j] && pages[j].under() && pages[j].space == p.space {
				out, done[j] = append(out, pages[j]), true
			}
		}
	}
	return out
}

func (u *UI) proposalPages(card core.ApprovalCard) []proposalPage {
	var out []proposalPage
	for _, it := range card.Items {
		if core.ProposesSpace(it) && !it.Off {
			out = append(out, u.proposalPageOfSpace(it))
			continue
		}
		if it.TeamCommit() && !it.Off {
			out = append(out, proposalPage{commit: it.ID, space: it.Step.Team.Space, name: "Commit in " + it.Step.Team.SpaceName, spaceName: it.Step.Team.SpaceName, short: "Commit", n: 1})
			continue
		}
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off {
			continue
		}
		p := pageOfChange(ch)
		if i := slices.IndexFunc(out, func(o proposalPage) bool { return o.key() == p.key() }); i >= 0 {
			out[i].n++
			continue
		}
		p.n = 1
		out = append(out, p)
	}
	return groupBySpace(out)
}

func (u *UI) shownPageKey() string {
	if c := u.settings.win.proposal.commit; c != "" {
		return "commit:" + string(c)
	}
	d := u.dialog
	if d.kind == dialogSpaceSettings {
		return string(d.target) + ":" + spaceTabID(d.spaceTab)
	}
	return "mac:" + pageName(u.settings.page)
}

func (u *UI) showProposalPage(p proposalPage) {
	if p.commit != "" {
		u.flushSettings()
		u.settings.win.proposal.commit = p.commit
		return
	}
	if p.space == "" {
		u.goToAppPage(p.page)
		if card, ok := u.shownProposal(); ok {
			for _, ch := range card.SettingChanges() {
				if ch.ThisMac() && pageOfChange(ch).key() == p.key() {
					u.settings.win.proposal.landApp = ch.Key
					break
				}
			}
		}
		return
	}
	sp, ok := u.state.Space(p.space)
	if !ok {
		return
	}
	other := u.dialog.kind != dialogSpaceSettings || u.dialog.target != sp.ID
	u.showSpacePage(sp, p.tab)
	if other && u.dialog.target == sp.ID {
		u.settings.win.proposal.loaded = ""
		u.settings.win.sp.list(p.tab).Position = layout.Position{}
	}
	if p.fresh {
		if d := u.dialog; d.saveFor.project {
			u.settings.win.team, d.saveFor.project = false, false
			d.followSaveFor()
		}
		return
	}
	card, ok := u.shownProposal()
	if !ok {
		return
	}
	for _, ch := range card.SettingChanges() {
		if ch.SpaceID == p.space && pageOfChange(ch).key() == p.key() {
			u.showPaneOf(sp, ch.Key)
			team := ch.Side == core.SideTeam && !sp.NoGit
			w := &u.settings.win
			if d := u.dialog; team != d.saveFor.project {
				w.team = team
				d.saveFor.project = team
				d.followSaveFor()
			}
			break
		}
	}
}

func (u *UI) proposalChangeAt(card core.ApprovalCard, space core.ID, keys []string) (core.ApprovalItem, core.SettingChange, bool) {
	items := u.proposalChangesAt(card, space, keys)
	if len(items) == 0 {
		return core.ApprovalItem{}, core.SettingChange{}, false
	}
	ch, _ := core.SettingChangeOf(items[0])
	return items[0], ch, true
}

func (u *UI) proposalChangesAt(card core.ApprovalCard, space core.ID, keys []string) []core.ApprovalItem {
	items := card.Items
	if row, ok := proposedSpaceRow(card, space); ok {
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

func (u *UI) flushProposal(card core.ApprovalCard, cmds []core.Command) {
	pv := &u.settings.win.proposal
	var edits map[string]string
	var written []sideEdit
	var space core.ID
	var alone []string
	switch d := u.dialog; d.kind {
	case dialogSettings:
		edits = appEdits(u.state, cmds)
		if slices.ContainsFunc(cmds, func(c core.Command) bool { return !appsettings.Writes(c) }) {
			alone = append(alone, pageName(u.settings.page))
		}
	case dialogSpaceSettings:
		space = d.target
		edits = u.spaceEdits(d)
		sp, _ := u.state.Space(space)
		texts, _ := u.proposalTextsOf(sp)
		var rest []core.Command
		var err error
		written, rest, err = replayOnTexts(texts, cmds)
		written = append(written, bentosOwnEdits(rest)...)
		others := err != nil || slices.ContainsFunc(rest, writesBentosOwn)
		if row, ok := proposedSpaceRow(card, space); ok {
			u.flushProposedSpace(card, row, edits, others || len(written) > 0)
			return
		}
		if others {
			edits[""] = ""
		}
	}
	var refused []string
	for _, e := range written {
		if !u.proposeOnSide(card, space, e) {
			refused = append(refused, settingName(space, e.key))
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
			refused = append(refused, spaceTabName(u.dialog.spaceTab))
			continue
		}
		it, ok := proposalItemOf(card, space, k)
		if !ok {
			if !u.addToProposal(card, space, k, v) {
				refused = append(refused, settingName(space, k))
			}
			continue
		}
		if !slices.Contains(it.Editable, core.ChangeParamValue) {
			refused = append(refused, settingName(space, k))
			continue
		}
		if same(it.Param(core.ChangeParamValue), v, space) {
			continue
		}
		if it.ByUser && same(it.Param(core.ChangeParamOld), v, space) {
			v = it.Param(core.ChangeParamOld)
		}
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: v})
	}
	switch {
	case len(refused) == 0 && len(alone) == 0:
		pv.refused, pv.refusedAsk = "", ""
		return
	case len(refused) == 0:
		pv.refused = strings.Join(alone, ", ") + " is yours alone, never in a proposal: nothing changed · change it by hand once the proposal is decided"
		pv.refusedAsk = ""
	default:
		pv.refused = strings.Join(refused, ", ") + " can't join the proposal from here: nothing changed · ask the Concierge to add it, or change it by hand once the proposal is decided"
		pv.refusedAsk = "Add to your proposal: " + strings.Join(refused, ", ")
	}
	pv.loaded = ""
}

const addedByYouLine = core.AddedByYou + " · not in the Concierge's proposal"

func valueYours(it core.ApprovalItem) (proposed string, yours bool) {
	if it.ByUser {
		return it.Param(core.ChangeParamOld), true
	}
	proposed, yours = it.Proposed[core.ChangeParamValue]
	return proposed, yours
}

func same(a, b string, space core.ID) bool {
	if space == "" {
		return a == b
	}
	return spacefile.SameValue(a, b)
}

func (u *UI) addToProposal(card core.ApprovalCard, space core.ID, key, value string) bool {
	side := core.ChangeSide("")
	if space != "" {
		side = core.SideYou
		if sp, ok := u.live().Space(space); ok && u.dialog.saveFor.project && !sp.NoGit {
			side = core.SideTeam
		}
	}
	return u.addToProposalOn(card, space, side, key, value)
}

func (u *UI) proposeOnSide(card core.ApprovalCard, space core.ID, e sideEdit) bool {
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || ch.SpaceID != space || ch.Side != e.side || ch.Key != e.key {
			continue
		}
		if !slices.Contains(it.Editable, core.ChangeParamValue) {
			return false
		}
		v := e.value
		if same(it.Param(core.ChangeParamValue), v, space) {
			return true
		}
		if it.ByUser && same(it.Param(core.ChangeParamOld), v, space) {
			v = it.Param(core.ChangeParamOld)
		}
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: v})
		return true
	}
	return u.addToProposalOn(card, space, e.side, e.key, e.value)
}

func (u *UI) addToProposalOn(card core.ApprovalCard, space core.ID, side core.ChangeSide, key, value string) bool {
	if space != "" && strings.HasPrefix(key, "sandbox.secrets.") {
		return false
	}
	name := ""
	if space != "" {
		sp, ok := u.live().Space(space)
		if !ok {
			return true
		}
		name = sp.Name
	}
	for _, it := range card.Items {
		if ch, ok := core.SettingChangeOf(it); ok && it.Off && ch.SpaceID == space && ch.Side == side && ch.Key == key {
			u.sink.Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID})
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ChangeParamValue, Value: value})
			return true
		}
	}
	ch := core.SettingChange{Key: key, SpaceID: space, SpaceName: name, Side: side, Value: value, Old: u.valueNow(space, side, key), Label: settingName(space, key)}
	if same(ch.Old, value, space) {
		return true
	}
	ch.ValueLabel, ch.OldLabel = changeValueLabel(ch, ch.Value), changeValueLabel(ch, ch.Old)
	u.sink.Push(core.AddSettingToProposal{CardID: card.ID, Change: ch})
	return true
}

func (u *UI) valueNow(space core.ID, side core.ChangeSide, key string) string {
	if space == "" {
		return appsettings.Values(u.live())[key]
	}
	sp, ok := u.live().Space(space)
	if !ok || u.spaceSettings == nil {
		return ""
	}
	set := u.spaceSettings.SpaceSettings(sp.Path)
	if set == nil {
		return ""
	}
	if side == core.SideMac {
		text, _ := spacesettings.MacText(u.live(), sp, set.File.Scripts(), key)
		return text
	}
	team, you := set.Sides()
	if v, ok := you[key]; ok && side != core.SideTeam {
		return v
	}
	return team[key]
}

func settingName(space core.ID, key string) string {
	if space == "" {
		return appsettings.Name(key)
	}
	return spacesettings.Name(key)
}

func appEdits(over *core.State, cmds []core.Command) map[string]string {
	if len(cmds) == 0 {
		return nil
	}
	after := settingsSnapshot(over)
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

func (u *UI) spaceEdits(d *dialogState) map[string]string {
	out := map[string]string{}
	values := func(c spacefile.Config) map[string]string {
		return spacesettings.TeamValues(spacefile.Render("", c))
	}
	if !d.sandbox.ready() {
		return out
	}
	was, now := values(spacefile.Config{Sandbox: d.sandbox.loaded}), values(spacefile.Config{Sandbox: d.sandbox.sb})
	for k, v := range now {
		if !spacefile.SameValue(was[k], v) {
			out[k] = v
		}
	}
	for k := range was {
		if _, ok := now[k]; !ok {
			out[k] = ""
		}
	}
	for name, v := range d.sandbox.sb.Toolchains {
		if d.sandbox.loaded.Toolchains[name] != v {
			out["tools."+name] = yamlText(v)
		}
	}
	for name := range d.sandbox.loaded.Toolchains {
		if _, ok := d.sandbox.sb.Toolchains[name]; !ok {
			out["tools."+name] = ""
		}
	}
	if !slices.Equal(d.sandbox.sb.Packages, d.sandbox.loaded.Packages) {
		out["packages"] = packagesText(d.sandbox.sb.Packages)
	}
	f := &d.agent
	base := f.cfg.Agent
	if f.shared.Value {
		base = f.cfg.Project
	}
	v := f.values()
	if v.Command != base.Command {
		out["agent.command"] = yamlText(v.Command)
	}
	if v.Dir != base.Dir {
		out["agent.dir"] = yamlText(v.Dir)
	}
	if v.Effort != base.Effort {
		out["agent.effort"] = yamlText(v.Effort)
	}
	if f.spaceID != "" && f.runChanged() {
		out["run"] = yamlText(f.runValue())
	}
	if f.accountChanged() {
		out["account"] = yamlText(f.accountName())
	}
	return out
}

func writesBentosOwn(cmd core.Command) bool {
	_, ok := cmd.(core.DecideMCPServer)
	return ok
}

func bentosOwnEdits(cmds []core.Command) []sideEdit {
	var out []sideEdit
	for _, c := range cmds {
		switch c := c.(type) {
		case core.SetSpaceAgentTools:
			out = append(out, sideEdit{side: core.SideMac, key: core.AgentToolsKey, value: strconv.FormatBool(!c.Off)})
		case core.SetGitHubGrants:
			out = append(out, sideEdit{side: core.SideMac, key: "mac.github-reads", value: spacesettings.GitHubReadsText(c.Rows)})
		}
	}
	return out
}

func packagesText(names []string) string {
	if len(names) == 0 {
		return ""
	}
	words := make([]string, len(names))
	for i, n := range names {
		words[i] = yamlText(n)
	}
	return "[" + strings.Join(words, ", ") + "]"
}

func yamlText(s string) string {
	if s == "" {
		return ""
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return s
	}
	return strings.TrimSpace(string(b))
}

func (u *UI) holdForProposal(cmd core.Command) bool {
	if !u.inProposal || !writesSettings(cmd) {
		return false
	}
	u.saidHeld("That writes at once, so it waits: nothing changes while the proposal is open here · Approve or Discard it first")
	return true
}

func (u *UI) heldInProposal() bool {
	if !u.inProposal {
		return false
	}
	u.saidHeld("That acts at once, so it waits: nothing changes while the proposal is open here · Approve or Discard it first")
	return true
}

func (u *UI) saidHeld(words string) {
	pv := &u.settings.win.proposal
	pv.refused, pv.refusedAsk, pv.loaded = words, "", ""
}

func writesSettings(cmd core.Command) bool {
	if appsettings.Writes(cmd) {
		return true
	}
	switch cmd.(type) {
	case core.WriteSpaceSetting, core.RemoveSpaceSetting, core.SetSpaceSandbox, core.SaveSpaceConfig, core.SetSpaceAccount, core.SetSpaceRun,
		core.EditSpaceReview, core.EditSpaceReviews, core.GrantSandbox, core.SaveSpaceWorktree, core.SaveSpaceMCP, core.SaveSpaceRules,
		core.SetGitHubGrants, core.SetSpaceAgentTools, core.RenameSpace,
		core.DecideMCPServer,
		core.CreateSpace, core.NewSpace,
		core.AddAccount, core.UpdateAccount, core.RemoveAccount, core.RestoreAccount, core.SetDefaultAccount, core.SetAgentTypes, core.SetAgentsOffered,
		core.RevokeGrant, core.RevokeGrants, core.RevokeGitHubGrant, core.RevokeSandboxGrant, core.GitHubLogout, core.SetEverywhereRules,
		core.SetBetaFeatures, core.SetConciergeSettings, core.SetMCPKeyCommand,
		core.AllowTeamChanges, core.KeepMineTeamChanges, core.UndoTeamAnswer, core.SetTeamSettings,
		core.AllowScripts, core.StopAllowingScript, core.AskScriptAgain,
		core.UndoSettingsChange, core.ClearPRSuggestOff:
		return true
	}
	return false
}
