package settingsview

import (
	"encoding/json"
	"image"

	"reflect"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type settingsWin struct {
	bandH              int
	closedBack         widget.Clickable
	crumbParent        widget.Clickable
	ignoredOpen        map[string]*widget.Clickable
	Team               bool
	chip               string
	funnel, chipClear  widget.Clickable
	spaceBtns          map[core.ID]*widget.Clickable
	spaceTips          map[core.ID]*kit.Tooltip
	pageBtns           [len(uiview.SpacePageOrder)]widget.Clickable
	newSpace           widget.Clickable
	navList            widget.List
	navSel             int
	navPad             int
	navItems           []navItem
	navLabels          map[navLabelKey]string
	Close              widget.Clickable
	commit             widget.Clickable
	Ap                 uiview.ApplyState
	Steps              []settingsStep
	undoBtn            widget.Clickable
	Balloon            uiview.SettingsBalloon
	undoLine           asksheet.ResultLine
	HandsAt            time.Time
	Hands              int
	ShownAt            image.Rectangle
	FootH              int
	nextWhat           string
	permSaid           *permSaid
	reads              map[core.ID]spaceRead
	Base               map[core.ID]*spacesettings.Space
	teamWrote          map[core.ID]time.Time
	accountsTeam       core.ID
	Jump               uiview.SpaceJump
	landed             spaceLanding
	grip               settingsGrip
	Sp                 spaceWidgets
	Held               string
	CloseAnyway        bool
	Leaving            bool
	Proposal           uiview.ProposalWin
	helpOpen           map[string]bool
	LandOn             string
	propKeys, propFire string
}

func (u *SettingsView) SettingsWrong() string {
	d := u.ShownDialog()
	switch d.Kind() {
	case uiview.DialogSettings:
		u.Settings.noteProblems(u.settingsProblems())
		return u.Settings.problemCount()
	case uiview.DialogSpaceSettings:
		sp, _ := u.State().Space(d.Target())
		if h, ok := u.spaceHeld(d); ok {
			return h.place(sp.Name) + ": " + strings.TrimSuffix(h.why, ".")
		}
	}
	return ""
}

func (u *SettingsView) SettingsLeftOut() string {
	d := u.ShownDialog()
	why := u.SettingsWrong()
	if why == "" {
		return ""
	}
	out := why + ". Nothing of it was applied."
	if d.Kind() == uiview.DialogSpaceSettings {
		sp, _ := u.State().Space(d.Target())
		if h, ok := u.spaceHeld(d); ok {
			out = h.place(sp.Name) + ": " + h.what + " wasn't saved. " + strings.TrimSuffix(uiview.Capitalise(h.why), ".") + "."
		}
	}
	if len(u.Settings.Win.Steps) > 0 {
		out += " Your other changes were saved."
	}
	return out
}

type heldValue struct {
	tab       uiview.SpaceTab
	what, why string
}

func (h heldValue) place(space string) string {
	return space + " › " + uiview.SpaceTabName(h.tab)
}

func (u *SettingsView) spaceHeld(d SettingsDialog) (heldValue, bool) {
	if f := d.Agent(); f.DirHeld() {
		return heldValue{tab: uiview.SpaceTabAgent, what: "Starts in " + f.Values().Dir, why: f.dirErr}, true
	}
	if title, typed, why := u.toolHeld(d.Target()); why != "" {
		what := title + "'s version"
		if typed != "" {
			what = title + " " + typed
		}
		return heldValue{tab: uiview.SpaceTabImage, what: what, why: title + ": " + why}, true
	}
	return heldValue{}, false
}

type SettingsWhere struct {
	space core.ID
	tab   uiview.SpaceTab
	size  [2]int
	off   f32.Point
}

type spaceLanding struct {
	space core.ID
	key   string
	mark  uiview.LiveRow
	fit   bool
}

type spaceRead struct {
	at time.Time
	s  *spacesettings.Space
}

type settingsStep struct {
	what           string
	space          core.ID
	tab            uiview.SpaceTab
	page           uiview.SettingsPage
	team           bool
	kinds          []string
	at             time.Time
	app            *core.State
	forms          *spaceFormVals
	writes         []core.WriteSpaceSetting
	undo           []core.Command
	changed        core.ID
	then           func()
	undone         string
	before         map[string]string
	spBefore       *spacesettings.Space
	said, saidLine string
	told           bool
}

const settleFor = 700 * time.Millisecond

const stepJoin = 3 * time.Second

const balloonFor = 10 * time.Second

func (u *SettingsView) landOnNewSpace() {
	w := &u.Settings.Win
	if w.LandOn == "" {
		return
	}
	if d := u.ShownDialog(); d.Kind() != uiview.DialogSettings || u.Settings.Page != uiview.PageSpaces {
		w.LandOn = ""
		return
	}
	for _, sp := range u.State().Spaces {
		if sp.Name == w.LandOn && !uiview.IsProposedSpace(sp.ID) {
			w.LandOn = ""
			u.ShowSpacePage(sp, uiview.SpaceTabOverview)
			return
		}
	}
}

func (u *SettingsView) SettingsOpen() bool {
	return u.ShownDialog().Kind() == uiview.DialogSettings || u.ShownDialog().Kind() == uiview.DialogSpaceSettings
}

func SettingsWindow(k uiview.DialogKind) bool {
	return k == uiview.DialogSettings || k == uiview.DialogSpaceSettings
}

func (u *SettingsView) OpenSettingsWhereItWas() {
	if u.SettingsOpen() {
		return
	}
	u.SeedSettings()
	if w := u.SettingsWas; w.space != "" {
		if sp, ok := u.State().Space(w.space); ok {
			u.ShowSpacePage(sp, w.tab)
			return
		}
	}
	u.countPage(u.Settings.Page)
}

func (u *SettingsView) OpenSettings() { u.OpenSettingsWhereItWas() }

func (u *SettingsView) OpenSettingsPage(key string) {
	for _, p := range uiview.SettingsPages {
		if p.ID == key && u.PageOffered(p.Page) {
			u.OpenSettingsAt(p.Page)
			return
		}
	}
	u.OpenSettings()
}

func (u *SettingsView) OpenSettingsAt(p uiview.SettingsPage) {
	if !u.SettingsOpen() {
		u.SeedSettings()
	}
	u.GoToAppPage(p)
	if p == uiview.PageRemEnvs {
		u.RemEnvsToList()
	}
}

func (u *SettingsView) OpenSettingsOn(p uiview.SettingsPage, section string) {
	p, section = uiview.Landing(p, section)
	u.OpenSettingsAt(p)
	u.Settings.jump = settingsJump{pending: true, page: p, section: section}
}

func (u *SettingsView) OpenSettingsOnRow(p uiview.SettingsPage, section, row string) {
	u.OpenSettingsOn(p, section)
	u.Settings.jump.entry = row
}

func (u *SettingsView) OpenSpaceSettingsOn(sp core.Space, tab uiview.SpaceTab) {
	if !u.SettingsOpen() {
		u.SeedSettings()
	}
	u.ShowSpacePage(sp, tab)
}

func (u *SettingsView) OpenSpaceSettingsAt(sp core.Space, tab uiview.SpaceTab, key string) {
	u.OpenSpaceSettingsOn(sp, tab)
	u.ShowPaneOf(sp, key)
	u.Settings.Win.Jump = uiview.SpaceJump{Pending: true, Space: sp.ID, Tab: tab, Key: key}
}

func (u *SettingsView) OpenSpaceSettingsRow(sp core.Space, key string) {
	u.OpenSpaceSettingsAt(sp, uiview.TabOfKey(key), key)
}

func (u *SettingsView) OpenSpaceSettings(sp core.Space) {
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
}

func (u *SettingsView) GoToAppPage(p uiview.SettingsPage) {
	if u.settingsHeld() {
		return
	}
	u.Settings.Win.Proposal.Commit = ""
	u.FlushSettings()
	if u.ShownDialog().Kind() != uiview.DialogSettings {
		u.SetDialog(u.NewDialog(uiview.DialogSettings, ""))
	}
	u.Settings.Page = p
	u.countPage(p)
}

func (u *SettingsView) ShowSpacePage(sp core.Space, tab uiview.SpaceTab) {
	if d := u.ShownDialog(); !(d.Kind() == uiview.DialogSpaceSettings && d.Target() == sp.ID) && u.settingsHeld() {
		return
	}
	u.Settings.Win.Proposal.Commit = ""
	u.FlushSettings()
	u.Settings.pageCounted = false
	w := &u.Settings.Win
	if d := u.ShownDialog(); d.Kind() == uiview.DialogSpaceSettings && d.Target() == sp.ID {
		d.SetSpaceTab(tab)
		return
	}
	if !uiview.IsProposedSpace(sp.ID) {
		u.CountUse(func(c *reportpb.Usage) { c.Spaces.SettingsOpened++ })
	}
	d := u.NewDialog(uiview.DialogSpaceSettings, sp.ID)
	d.SetSpaceTab(tab)
	u.LoadSpaceForms(d, sp)
	d.SaveFor().Project = w.Team && !sp.NoGit
	FollowSaveForOf(d)
	d.SetFocused(true)
	u.SetDialog(d)
}

func (u *SettingsView) SeedSettings() {
	if d := u.ShownDialog(); d != nil && d.Kind() == uiview.DialogNewSpace && d.IsDraft() {
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.SettingsOpenedOver++ })
		u.StackDialog(u.seedSettings)
		return
	}
	u.seedSettings()
}

func (u *SettingsView) seedSettings() {
	was := u.SettingsWas
	u.SetDialog(u.NewDialog(uiview.DialogSettings, ""))
	u.Settings = SettingsState{Page: u.Settings.Page, preset: u.Km().Preset, pending: map[keymap.Action]*string{}, rows: map[keymap.Action]*settingsRow{}}
	u.SeedSettingsForm(u.State())
	if was.size != [2]int{} {
		u.Settings.Win.grip.size = was.size
	}
	u.Settings.Win.grip.off = was.off
	if u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
	if u.Startup() != nil {
		u.Settings.flame = NewFlameChart(u.Startup().Snapshot())
	}
}

func (u *SettingsView) CloseSettings() {
	u.Settings.Win.propKeys = ""
	u.FlushSettings()
	u.KeepProposalWhere()
	w := SettingsWhere{size: u.Settings.Win.grip.size, off: u.Settings.Win.grip.off}
	if d := u.ShownDialog(); d.Kind() == uiview.DialogSpaceSettings && !uiview.IsProposedSpace(d.Target()) {
		w.space, w.tab = d.Target(), d.SpaceTab()
	}
	u.SettingsWas = w
}

func (u *SettingsView) ClearSettingsSearch() bool {
	w := &u.Settings.Win
	chip := w.chip != ""
	w.chip = ""
	return u.Settings.Find.clear() || chip
}

func (u *SettingsView) settingsHeld() bool {
	d := u.ShownDialog()
	if !SettingsWindow(d.Kind()) || d.Kind() == uiview.DialogSpaceSettings && InSheetOf(d) {
		return false
	}
	if d.Kind() == uiview.DialogSpaceSettings {
		if _, held := u.spaceHeld(d); !held {
			return false
		}
		d.SetUnsaved(true)
		return true
	}
	_, ok := u.settingsPending()
	return !ok
}

func (u *SettingsView) settingsPending() ([]core.Command, bool) {
	d := u.ShownDialog()
	switch d.Kind() {
	case uiview.DialogSettings:
		s := &u.Settings
		s.noteProblems(u.settingsProblems())
		if len(s.badPages) > 0 {
			return nil, false
		}
		var out []core.Command
		for _, c := range u.stagedChanges() {
			if !hasCommand(s.Win.Ap.Back, c.cmd) {
				out = append(out, c.cmd)
			}
		}
		return out, true
	case uiview.DialogSpaceSettings:
		if InSheetOf(d) {
			return nil, false
		}
		return u.spaceFormCommands(d), true
	}
	return nil, false
}

func (u *SettingsView) settleSettings(gtx layout.Context) {
	ap := &u.Settings.Win.Ap
	u.followOutsideChanges()
	cmds, ok := u.settingsPending()
	if !sameCommands(cmds, ap.Cmds) {
		ap.Cmds, ap.Since = cmds, gtx.Now
	}
	if len(cmds) == 0 {
		ap.Sent = nil
		return
	}
	if !ok || sameCommands(cmds, ap.Sent) {
		return
	}
	if u.TypingInSettings(gtx) && gtx.Now.Sub(ap.Since) < settleFor {
		u.WakeAt(ap.Since.Add(settleFor))
		return
	}
	u.FlushSettings()
}

func (u *SettingsView) followOutsideChanges() {
	ap := &u.Settings.Win.Ap
	if u.ShownDialog().Kind() != uiview.DialogSettings || u.Settings.Win.Proposal.Card != "" {
		ap.Seen, ap.Back = nil, nil
		return
	}
	snap := uiview.SettingsSnapshot(u.State())
	panel := func(s *core.State) [2]any { return [2]any{s.Sidebar.AgentsSort, s.Sidebar.AgentsGrouped} }
	moved := ap.Seen != nil && (!reflect.DeepEqual(ap.Seen.Settings, snap.Settings) || !reflect.DeepEqual(ap.Seen.Sandboxing, snap.Sandboxing) || panel(ap.Seen) != panel(snap))
	ap.Seen = snap
	if moved && ap.Awaiting {
		ap.Awaiting, moved = false, false
	}
	if moved {
		for _, c := range u.stagedChanges() {
			if !hasCommand(ap.Cmds, c.cmd) && !hasCommand(ap.Sent, c.cmd) && !hasCommand(ap.Back, c.cmd) {
				ap.Back = append(ap.Back, c.cmd)
			}
		}
	}
	if len(ap.Back) == 0 {
		return
	}
	for _, c := range u.stagedChanges() {
		if !hasCommand(ap.Back, c.cmd) && !hasCommand(ap.Sent, c.cmd) {
			return
		}
	}
	u.reseedSettingsForm()
	ap.Back = nil
}

func (u *SettingsView) reseedSettingsForm() {
	s := &u.Settings
	u.SeedSettingsForm(u.State())
	s.preset, s.pending = u.Km().Preset, map[keymap.Action]*string{}
	s.perms.edits = nil
	s.github.seeded, s.mcp.seeded = false, false
	s.github.seed(u.State())
	s.mcp.seed(u.State())
}

func hasCommand(list []core.Command, c core.Command) bool {
	return slices.ContainsFunc(list, func(o core.Command) bool { return sameCommand(o, c) })
}

func sameCommands(a, b []core.Command) bool {
	return slices.EqualFunc(a, b, sameCommand)
}

func sameCommand(a, b core.Command) bool {
	return reflect.DeepEqual(withoutAt(a), withoutAt(b))
}

func withoutAt(c core.Command) any {
	v := reflect.ValueOf(c)
	if v.Kind() != reflect.Struct {
		return c
	}
	f := v.FieldByName("At")
	if !f.IsValid() || f.Type() != reflect.TypeOf(time.Time{}) {
		return c
	}
	cp := reflect.New(v.Type()).Elem()
	cp.Set(v)
	cp.FieldByName("At").Set(reflect.Zero(f.Type()))
	return cp.Interface()
}

func (u *SettingsView) TypingInSettings(gtx layout.Context) bool {
	if at, _, _ := gtx.Source.Focus(); at != nil {
		if ed, ok := at.(*widget.Editor); ok && ed != &u.Settings.Find.Ed {
			return true
		}
	}
	for ed := range u.Editors() {
		if ed != &u.Settings.Find.Ed && gtx.Source.Focused(ed) {
			return true
		}
	}
	return false
}

func (u *SettingsView) FlushSettings() {
	if !u.SettingsOpen() {
		return
	}
	ap := &u.Settings.Win.Ap
	d := u.ShownDialog()
	if d.Kind() == uiview.DialogSpaceSettings && uiview.IsProposedSpace(d.Target()) && (u.Settings.Win.Proposal.Card == "" || !u.InProposal()) {
		u.Settings.Win.permSaid = nil
		return
	}
	if u.Settings.Win.Proposal.Card != "" {
		card, ok := u.ShownProposal()
		pv := &u.Settings.Win.Proposal
		u.Settings.Win.permSaid = nil
		if !ok || !u.InProposal() || pv.Ov == nil || pv.Loaded != pv.Ov.Key {
			return
		}
		cmds, ready := u.settingsPending()
		if !ready || len(cmds) == 0 || sameCommands(cmds, ap.Sent) {
			return
		}
		u.FlushProposal(card, cmds)
		ap.Sent = cmds
		return
	}
	cmds, ok := u.settingsPending()
	if ok && len(cmds) == 0 {
		u.Settings.Win.permSaid = nil
	}
	if !ok || len(cmds) == 0 || sameCommands(cmds, ap.Sent) {
		return
	}
	step := u.stepBefore(cmds)
	switch d.Kind() {
	case uiview.DialogSettings:
		for _, c := range cmds {
			if !slices.ContainsFunc(ap.Sent, func(s core.Command) bool { return sameCommand(s, c) }) {
				u.Sink().Push(c)
				ap.Awaiting = true
				if !ap.Undoing {
					u.countShortcut(c)
				}
			}
		}
	case uiview.DialogSpaceSettings:
		if !u.saveSpaceForms(d, true) {
			ap.Sent = cmds
			return
		}
		if d.SaveFor().Project {
			u.Settings.Win.noteTeamWrite(d.Target())
		}
		u.ForgetSpaceRead(d.Target())
	}
	ap.Sent = cmds
	u.Settings.Win.HandsAt = u.Now()
	if ap.Undoing {
		ap.Undoing = false
		return
	}
	u.keepStep(step)
}

func (w *settingsWin) noteTeamWrite(id core.ID) {
	if w.teamWrote == nil {
		w.teamWrote = map[core.ID]time.Time{}
	}
	w.teamWrote[id] = time.Now()
}

func (u *SettingsView) stepBefore(cmds []core.Command) settingsStep {
	d := u.ShownDialog()
	st := settingsStep{at: u.Now(), team: u.Settings.Win.Team}
	for _, c := range cmds {
		st.kinds = append(st.kinds, reflect.TypeOf(c).String())
	}
	slices.Sort(st.kinds)
	if d.Kind() == uiview.DialogSpaceSettings {
		sp, _ := u.State().Space(d.Target())
		st.space, st.tab, st.forms = d.Target(), d.SpaceTab(), u.spaceFormsSaved(d)
		st.team = d.SaveFor().Project
		if !d.IsDraft() {
			st.spBefore = u.SpaceSettingsOf(sp)
		}
		who := "only you"
		if st.team {
			who = "the team"
		}
		st.what = sp.Name + " › " + uiview.SpaceTabName(d.SpaceTab()) + " changed, for " + who
		if w := &u.Settings.Win; w.nextWhat != "" {
			st.what, w.nextWhat, st.told = w.nextWhat, "", true
		}
		u.takePermSaid(sp, &st)
		if d.IsDraft() {
			st.what = sp.Name + " › " + uiview.SpaceTabName(d.SpaceTab()) + ", for " + who + ": written at Create"
		}
		return st
	}
	st.page, st.app = u.Settings.Page, uiview.SettingsSnapshot(u.State())
	st.before = appsettings.Values(st.app)
	st.what = uiview.PageName(u.Settings.Page) + " changed"
	return st
}

func (u *SettingsView) keepStep(st settingsStep) {
	w := &u.Settings.Win
	if n := len(w.Steps); n > 0 {
		last := &w.Steps[n-1]
		if !last.told && !st.told && last.space == st.space && last.tab == st.tab && last.page == st.page && slices.Equal(last.kinds, st.kinds) && st.at.Sub(last.at) < stepJoin {
			last.at = st.at
			last.said, last.saidLine = "", ""
			w.Balloon = uiview.SettingsBalloon{Text: st.what, Until: u.Now().Add(balloonFor)}
			return
		}
	}
	w.Steps = append(w.Steps, st)
	w.Balloon = uiview.SettingsBalloon{Text: st.what, Until: u.Now().Add(balloonFor)}
	if st.space == "" {
		u.CountUse(func(c *reportpb.Usage) { c.Settings.Changed++ })
	}
}

func (u *SettingsView) undoSettings() {
	w := &u.Settings.Win
	u.FlushSettings()
	n := len(w.Steps)
	if n == 0 {
		u.UndoAnsweredProposal(u.Now())
		return
	}
	st := w.Steps[n-1]
	w.Steps = w.Steps[:n-1]
	if len(st.undo) > 0 || st.then != nil {
		for _, c := range st.undo {
			u.Sink().Push(c)
		}
		if st.then != nil {
			st.then()
		}
		if st.changed != "" && u.AccountsSrc() != nil {
			u.AccountsSrc().AccountChanged(st.changed)
		}
		u.GoToAppPage(st.page)
		text := st.undone
		if text == "" {
			text = undoneWords(st)
		}
		w.Balloon = uiview.SettingsBalloon{Text: text, Until: u.Now().Add(balloonFor), Undone: true}
		return
	}
	if len(st.writes) > 0 {
		for _, c := range st.writes {
			u.Sink().Push(c)
		}
		if sp, ok := u.State().Space(st.space); ok {
			u.ShowSpacePage(sp, st.tab)
		}
		u.ForgetSpaceRead(st.space)
		w.Balloon = uiview.SettingsBalloon{Text: undoneWords(st), Until: u.Now().Add(balloonFor), Undone: true}
		return
	}
	if st.space != "" {
		sp, ok := u.State().Space(st.space)
		if !ok {
			return
		}
		w.Team = st.team
		u.ShowSpacePage(sp, st.tab)
		d := u.ShownDialog()
		d.SaveFor().Project = st.team && !sp.NoGit
		FollowSaveForOf(d)
		u.restoreSpaceForms(d, st.forms)
	} else {
		u.GoToAppPage(st.page)
		u.RestoreSettingsForm(st.app)
	}
	w.Ap.Undoing = true
	w.Ap.Sent = nil
	u.FlushSettings()
	w.Ap.Undoing = false
	w.Balloon = uiview.SettingsBalloon{Text: undoneWords(st), Until: u.Now().Add(balloonFor), Undone: true}
}

func undoneWords(st settingsStep) string {
	what := st.what
	if st.said != "" {
		what = strings.TrimSuffix(st.said, ".")
	}
	return "Undone: " + what + "."
}

func (u *SettingsView) RestoreSettingsForm(snap *core.State) {
	s := &u.Settings
	u.SeedSettingsForm(snap)
	s.preset = snap.Settings.KeymapPreset
	if s.preset == "" {
		s.preset = keymap.DefaultPreset
	}
	s.pending = map[keymap.Action]*string{}
	for a, c := range u.State().Settings.Keybindings {
		if was, ok := snap.Settings.Keybindings[a]; !ok {
			s.pending[keymap.Action(a)] = nil
		} else if was != c {
			s.pending[keymap.Action(a)] = &was
		}
	}
	for a, c := range snap.Settings.Keybindings {
		if _, ok := u.State().Settings.Keybindings[a]; !ok {
			s.pending[keymap.Action(a)] = &c
		}
	}
	s.perms.restore(snap.Settings.Permissions.Tools, u.State().Settings.Permissions.Tools)
	s.github.seeded, s.mcp.seeded = false, false
	s.github.seed(snap)
	s.mcp.seed(snap)
}

type spaceFormVals struct {
	cfg        spaceconfig.Config
	accountWas string
	sandbox    core.Sandbox
	worktree   string
	review     spaceconfig.Review
	github     []core.GitHubGrantRow
	agentTools bool
	mcp        core.MCPSettings
	rules      []core.MCPToolRule
	changes    core.ChangeRules
}

func (u *SettingsView) spaceFormsSaved(d SettingsDialog) *spaceFormVals {
	v := &spaceFormVals{
		cfg:        d.Agent().Cfg,
		accountWas: d.Agent().accountWas,
		worktree:   d.Worktrees().Loaded,
		github:     cloneGrantRows(d.GitHub().loaded),
		agentTools: d.AgentToolsWas(),
	}
	deepCopy(d.Sandbox().Loaded, &v.sandbox)
	deepCopy(d.Review().loaded, &v.review)
	if sp, ok := u.State().Space(d.Target()); ok {
		v.mcp = cloneMCP(sp.MCP)
		v.changes = cloneChanges(sp.Changes)
		for _, e := range d.MCP().edits {
			was := u.State().RuleAt(sp.ID, e)
			e.Rule = was.Rule
			if was.Rule == "" {
				e.Rule = core.MCPRuleMark
			}
			v.rules = append(v.rules, e)
		}
	}
	return v
}

func (u *SettingsView) restoreSpaceForms(d SettingsDialog, v *spaceFormVals) {
	if v == nil {
		return
	}
	f := d.Agent()
	agent, run, name := v.cfg.Agent, v.cfg.Run, v.cfg.RunName
	if f.Shared.Value {
		agent, run, name = v.cfg.Project, v.cfg.RunProject, v.cfg.RunNameProject
	}
	f.Cmd.SetText(agent.Command)
	f.Dir.SetText(agent.Dir)
	f.Run.SetText(run)
	f.RunName.SetText(name)
	f.accountPick = v.accountWas
	deepCopy(v.sandbox, &d.Sandbox().Sb)
	d.Worktrees().Path.SetText(v.worktree)
	d.Review().restore(v.review)
	if d.GitHub().cells != nil {
		d.GitHub().rows = cloneGrantRows(v.github)
	}
	d.AgentTools().Value = v.agentTools
	if d.MCP().Loaded == d.Target() {
		d.MCP().staged = cloneMCP(v.mcp)
		d.MCP().edits = slices.Clone(v.rules)
		d.MCP().changes = cloneChanges(v.changes)
		d.MCP().edited++
	}
}

func deepCopy[T any](from T, to *T) {
	b, err := json.Marshal(from)
	if err != nil {
		*to = from
		return
	}
	var out T
	if json.Unmarshal(b, &out) != nil {
		*to = from
		return
	}
	*to = out
}

func (u *SettingsView) SpaceSettingsOf(sp core.Space) *spacesettings.Space {
	if s := u.ProposalSettingsOf(sp); s != nil {
		return s
	}
	w := &u.Settings.Win
	if w.reads == nil {
		w.reads = map[core.ID]spaceRead{}
	}
	r, ok := w.reads[sp.ID]
	if ok && u.Now().Sub(r.at) < 2*time.Second {
		return r.s
	}
	if _, adding := u.State().FolderAdding(uiview.ExpandHomeUI(u.Home(), sp.Path)); ok && adding {
		return r.s
	}
	var s *spacesettings.Space
	if sp.ID == core.DraftSpaceID && u.ShownDialog().IsDraft() {
		s = u.draftSettings(u.ShownDialog(), sp)
	}
	if s == nil && u.SpaceSettings() != nil && sp.Path != "" {
		s = u.SpaceSettings().SpaceSettings(sp.Path)
	}
	if s == nil {
		s = uiview.DefaultSpaceSettings()
	}
	s = u.WithMacValues(sp, s)
	w.reads[sp.ID] = spaceRead{at: u.Now(), s: s}
	w.noteSpaceBase(sp.ID, s)
	return s
}

func (u *SettingsView) WithMacValues(sp core.Space, s *spacesettings.Space) *spacesettings.Space {
	out := *s
	out.Values = slices.Clone(s.Values)
	for i, v := range out.Values {
		if v.Row.Files != spacesettings.InMac {
			continue
		}
		if text, ok := u.macValue(sp, v.Key); ok {
			out.Values[i].Text, out.Values[i].Source = text, spacesettings.ThisMac
		}
	}
	return &out
}

func (u *SettingsView) macValue(sp core.Space, key string) (string, bool) {
	switch key {
	case "mac.agent-tools":
		if sp.AgentToolsOff {
			return "false", true
		}
	case "mac.github-reads":
		reads := slices.DeleteFunc(slices.Clone(sp.GitHub), func(r core.GitHubGrantRow) bool { return len(r.Areas) == 0 })
		text := spacesettings.GitHubReadsText(reads)
		return text, text != ""
	case spacesettings.GitHubWritesKey:
		text := spacesettings.GitHubWritesText(sp.GitHub)
		return text, text != ""
	case spacesettings.ChangesKey:
		if !sameChanges(sp.Changes, core.ChangeRules{}) {
			return spacesettings.ChangesText(sp.Changes), true
		}
	case core.NewWorktreesOnKey:
		if h, ok := u.State().RemEnv(sp.NewWorktreesOn); ok {
			return h.Name, true
		}
	case "mac.server-reviews":
		var names []string
		for _, c := range u.State().MCP.Consents {
			if c.SpaceID == sp.ID && !slices.Contains(names, c.Name) {
				names = append(names, c.Name)
			}
		}
		if len(names) > 0 {
			return "[" + strings.Join(names, ", ") + "]", true
		}
	case "mac.script-consent":
		if AllowedScripts(u.State().Sandboxing, sp.Repo()) > 0 {
			return "true", true
		}
	}
	return "", false
}

func (u *SettingsView) ForgetSpaceRead(id core.ID) {
	delete(u.Settings.Win.reads, id)
}

func (u *SettingsView) OpenInBento(path string, line int) {
	if SettingsWindow(u.ShownDialog().Kind()) {
		u.CloseDialog()
		if SettingsWindow(u.ShownDialog().Kind()) {
			return
		}
	}
	if u.ShownDialog().Kind() != uiview.DialogNone {
		u.Sink().Push(core.OpenInSystemEditor{Path: path})
		return
	}
	u.Sink().Push(core.OpenInBento{Path: path, Line: line})
}

func (u *SettingsView) spaceFormsChanged(d SettingsDialog) bool {
	sp, ok := u.State().Space(d.Target())
	if !ok {
		return false
	}
	FollowSaveForOf(d)
	if _, held := u.spaceHeld(d); held {
		return true
	}
	return d.Agent().changed() || d.Agent().AccountChanged() || len(d.Review().commands(sp.ID)) > 0 ||
		len(d.Sandbox().commands(sp.ID)) > 0 || len(d.Worktrees().commands(sp.Path)) > 0 ||
		len(d.MCP().commands(u.State(), sp, d.SaveFor().Project)) > 0 || len(d.GitHub().commands(sp.ID)) > 0 ||
		d.AgentTools().Value != d.AgentToolsWas()
}

func (u *SettingsView) saveSpaceForms(d SettingsDialog, stay bool) bool {
	FollowSaveForOf(d)
	sp, ok := u.State().Space(d.Target())
	if !ok {
		return true
	}
	cmds := u.spaceFormCommands(d)
	if m, ask := u.strandedMove(sp, d.Sandbox().Sb, cmds); ask {
		u.askSandboxMove(m, d, stay)
		return false
	}
	for _, c := range cmds {
		u.Sink().Push(c)
	}
	if !d.IsDraft() {
		d.MCP().saved()
	}
	deepCopy(d.Sandbox().Sb, &d.Sandbox().Loaded)
	d.Sandbox().grants = nil
	d.Sandbox().skillLinks, d.Sandbox().takeLinks = nil, false
	d.Agent().settle()
	d.Review().settle()
	d.Worktrees().Loaded = d.Worktrees().value()
	d.GitHub().saved()
	d.SetAgentToolsWas(d.AgentTools().Value)
	if _, held := u.spaceHeld(d); !held {
		d.SetUnsaved(false)
	}
	return true
}

func (u *SettingsView) spaceFormCommands(d SettingsDialog) []core.Command {
	f := d.Agent()
	FollowSaveForOf(d)
	sp, ok := u.State().Space(d.Target())
	if !ok {
		return nil
	}
	var cmds []core.Command
	if f.changed() {
		cmds = append(cmds, f.save(sp.Path))
	}
	if f.AccountChanged() {
		cmds = append(cmds, f.accountCommand(u))
	}
	if f.SpaceID != "" && f.RunChanged() {
		cmds = append(cmds, f.runCommand())
	}
	if f.SpaceID != "" && f.RunNameChanged() {
		cmds = append(cmds, f.runNameCommand())
	}
	cmds = append(cmds, d.Review().commands(sp.ID)...)
	cmds = append(cmds, d.Sandbox().commands(sp.ID)...)
	cmds = append(cmds, d.Worktrees().commands(sp.Path)...)
	cmds = append(cmds, d.MCP().commands(u.State(), sp, d.SaveFor().Project)...)
	cmds = append(cmds, d.GitHub().commands(sp.ID)...)
	if d.AgentTools().Value != d.AgentToolsWas() {
		cmds = append(cmds, core.SetSpaceAgentTools{SpaceID: sp.ID, Off: !d.AgentTools().Value})
	}
	return cmds
}
