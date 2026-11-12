package ui

import (
	"encoding/json"
	"image"
	"reflect"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type settingsWin struct {
	closedBack  widget.Clickable
	ignoredOpen map[string]*widget.Clickable
	team        bool
	chip        string
	chips       [4]widget.Clickable
	spaceBtns   map[core.ID]*widget.Clickable
	spaceTips   map[core.ID]*tooltip
	pageBtns    [len(spacePageOrder)]widget.Clickable
	navSel      int
	navPad      int
	navItems    []navItem
	navLabels   map[navLabelKey]string
	close       widget.Clickable
	commit      widget.Clickable
	ap          applyState
	steps       []settingsStep
	undoBtn     widget.Clickable
	balloon     settingsBalloon
	shownAt     image.Rectangle
	footH       int
	nextWhat    string
	reads       map[core.ID]spaceRead
	base        map[core.ID]*spacesettings.Space
	teamWrote   map[core.ID]time.Time
	jump        spaceJump
	landed      spaceLanding
	grip        settingsGrip
	sp          spaceWidgets
	held        string
	closeAnyway bool
	leaving     bool
	proposal    proposalWin
}

func (u *UI) settingsWrong() string {
	d := u.dialog
	switch d.kind {
	case dialogSettings:
		u.settings.noteProblems(u.settingsProblems())
		return u.settings.problemCount()
	case dialogSpaceSettings:
		sp, _ := u.state.Space(d.target)
		switch {
		case !d.agent.valid():
			return sp.Name + " › Agent: " + d.agent.dirErr
		case !d.sandbox.ready():
			return sp.Name + " › Sandbox: " + d.sandbox.sb.Type.Name() + " needs a network"
		case u.toolsWrong() != "":
			return sp.Name + " › Image and tools: " + u.toolsWrong()
		}
	}
	return ""
}

type settingsWhere struct {
	space core.ID
	tab   spaceTab
	size  [2]int
}

type spaceJump struct {
	pending bool
	space   core.ID
	tab     spaceTab
	key     string
}

type spaceLanding struct {
	space core.ID
	key   string
	mark  liveRow
}

type spaceRead struct {
	at time.Time
	s  *spacesettings.Space
}

type settingsBalloon struct {
	text  string
	until time.Time
}

type applyState struct {
	cmds     []core.Command
	since    time.Time
	sent     []core.Command
	undoing  bool
	seen     *core.State
	back     []core.Command
	awaiting bool
}

type settingsStep struct {
	what   string
	space  core.ID
	tab    spaceTab
	page   settingsPage
	team   bool
	kinds  []string
	at     time.Time
	app    *core.State
	forms  *spaceFormVals
	writes []core.WriteSpaceSetting
}

const settleFor = 700 * time.Millisecond

const stepJoin = 3 * time.Second

const balloonFor = 8 * time.Second

type SpaceSettingsSource interface {
	SpaceSettings(root string) *spacesettings.Space
}

func (u *UI) SetSpaceSettings(s SpaceSettingsSource) { u.spaceSettings = s }

func (u *UI) settingsOpen() bool {
	return u.dialog.kind == dialogSettings || u.dialog.kind == dialogSpaceSettings
}

func settingsWindow(k dialogKind) bool { return k == dialogSettings || k == dialogSpaceSettings }

func (u *UI) openSettings() {
	if u.settingsOpen() {
		return
	}
	u.seedSettings()
	if w := u.settingsWas; w.space != "" {
		if sp, ok := u.state.Space(w.space); ok {
			u.showSpacePage(sp, w.tab)
		}
	}
}

func (u *UI) OpenSettings() { u.openSettings() }

func (u *UI) openSettingsAt(p settingsPage) {
	if !u.settingsOpen() {
		u.seedSettings()
	}
	u.goToAppPage(p)
}

func (u *UI) openSettingsOn(p settingsPage, section string) {
	u.openSettingsAt(p)
	u.settings.jump = settingsJump{pending: true, page: p, section: section}
}

func (u *UI) openSpaceSettingsOn(sp core.Space, tab spaceTab) {
	if !u.settingsOpen() {
		u.seedSettings()
	}
	u.showSpacePage(sp, tab)
}

func (u *UI) openSpaceSettings(sp core.Space) { u.openSpaceSettingsOn(sp, spaceTabOverview) }

func (u *UI) goToAppPage(p settingsPage) {
	if u.settingsHeld() {
		return
	}
	u.settings.win.proposal.commit = ""
	u.flushSettings()
	if u.dialog.kind != dialogSettings {
		u.dialog = &dialogState{kind: dialogSettings}
	}
	u.settings.page = p
}

func (u *UI) showSpacePage(sp core.Space, tab spaceTab) {
	if d := u.dialog; !(d.kind == dialogSpaceSettings && d.target == sp.ID) && u.settingsHeld() {
		return
	}
	u.settings.win.proposal.commit = ""
	u.flushSettings()
	w := &u.settings.win
	if d := u.dialog; d.kind == dialogSpaceSettings && d.target == sp.ID {
		d.spaceTab = tab
		return
	}
	d := &dialogState{kind: dialogSpaceSettings, target: sp.ID, spaceTab: tab}
	u.loadSpaceForms(d, sp)
	d.saveFor.project = w.team && !sp.NoGit
	d.followSaveFor()
	d.focused = true
	u.dialog = d
}

func (u *UI) seedSettings() {
	was := u.settingsWas
	u.dialog = &dialogState{kind: dialogSettings}
	u.settings = settingsState{page: u.settings.page, preset: u.km().Preset, pending: map[keymap.Action]*string{}, rows: map[keymap.Action]*settingsRow{}}
	u.seedSettingsForm(u.state)
	if was.size != [2]int{} {
		u.settings.win.grip.size = was.size
	}
	if u.sandbox != nil {
		u.sandbox.RefreshSandboxDetection()
	}
	if u.startup != nil {
		u.settings.flame = newFlameChart(u.startup.Snapshot())
	}
}

func (u *UI) closeSettings() {
	u.flushSettings()
	u.keepProposalWhere()
	w := settingsWhere{size: u.settings.win.grip.size}
	if d := u.dialog; d.kind == dialogSpaceSettings && !isProposedSpace(d.target) {
		w.space, w.tab = d.target, d.spaceTab
	}
	u.settingsWas = w
}

func (u *UI) clearSettingsSearch() bool {
	w := &u.settings.win
	chip := w.chip != ""
	w.chip = ""
	return u.settings.find.clear() || chip
}

func (u *UI) settingsHeld() bool {
	d := u.dialog
	if !settingsWindow(d.kind) || d.kind == dialogSpaceSettings && d.inSheet() {
		return false
	}
	if _, ok := u.settingsPending(); ok {
		return false
	}
	if d.kind == dialogSpaceSettings {
		if !u.spaceFormsChanged(d) {
			return false
		}
		d.unsaved = true
	}
	return true
}

func (u *UI) settingsPending() ([]core.Command, bool) {
	d := u.dialog
	switch d.kind {
	case dialogSettings:
		s := &u.settings
		s.noteProblems(u.settingsProblems())
		if len(s.badPages) > 0 {
			return nil, false
		}
		var out []core.Command
		for _, c := range u.stagedChanges() {
			if !hasCommand(s.win.ap.back, c.cmd) {
				out = append(out, c.cmd)
			}
		}
		return out, true
	case dialogSpaceSettings:
		if d.inSheet() || !d.sandbox.ready() || !d.agent.valid() {
			return nil, false
		}
		return u.spaceFormCommands(d), true
	}
	return nil, false
}

func (u *UI) settleSettings(gtx layout.Context) {
	ap := &u.settings.win.ap
	u.followOutsideChanges()
	cmds, ok := u.settingsPending()
	if !sameCommands(cmds, ap.cmds) {
		ap.cmds, ap.since = cmds, gtx.Now
	}
	if len(cmds) == 0 {
		ap.sent = nil
		return
	}
	if !ok || sameCommands(cmds, ap.sent) {
		return
	}
	if u.typingInSettings(gtx) && gtx.Now.Sub(ap.since) < settleFor {
		u.wakeAt(ap.since.Add(settleFor))
		return
	}
	u.flushSettings()
}

func (u *UI) followOutsideChanges() {
	ap := &u.settings.win.ap
	if u.dialog.kind != dialogSettings || u.settings.win.proposal.card != "" {
		ap.seen, ap.back = nil, nil
		return
	}
	snap := settingsSnapshot(u.state)
	moved := ap.seen != nil && (!reflect.DeepEqual(ap.seen.Settings, snap.Settings) || !reflect.DeepEqual(ap.seen.Sandboxing, snap.Sandboxing))
	ap.seen = snap
	if moved && ap.awaiting {
		ap.awaiting, moved = false, false
	}
	if moved {
		for _, c := range u.stagedChanges() {
			if !hasCommand(ap.cmds, c.cmd) && !hasCommand(ap.sent, c.cmd) && !hasCommand(ap.back, c.cmd) {
				ap.back = append(ap.back, c.cmd)
			}
		}
	}
	if len(ap.back) == 0 {
		return
	}
	for _, c := range u.stagedChanges() {
		if !hasCommand(ap.back, c.cmd) && !hasCommand(ap.sent, c.cmd) {
			return
		}
	}
	u.reseedSettingsForm()
	ap.back = nil
}

func (u *UI) reseedSettingsForm() {
	s := &u.settings
	u.seedSettingsForm(u.state)
	s.preset, s.pending = u.km().Preset, map[keymap.Action]*string{}
	s.perms.edits = nil
	s.github.seeded, s.mcp.seeded = false, false
	s.github.seed(u.state)
	s.mcp.seed(u.state)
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

func (u *UI) typingInSettings(gtx layout.Context) bool {
	for ed := range u.editors {
		if ed != &u.settings.find.ed && gtx.Source.Focused(ed) {
			return true
		}
	}
	return false
}

func (u *UI) flushSettings() {
	if !u.settingsOpen() {
		return
	}
	ap := &u.settings.win.ap
	d := u.dialog
	if d.kind == dialogSpaceSettings && isProposedSpace(d.target) && (u.settings.win.proposal.card == "" || !u.inProposal) {
		return
	}
	if u.settings.win.proposal.card != "" {
		card, ok := u.shownProposal()
		pv := &u.settings.win.proposal
		if !ok || !u.inProposal || pv.ov == nil || pv.loaded != pv.ov.key {
			return
		}
		cmds, ready := u.settingsPending()
		if !ready || len(cmds) == 0 || sameCommands(cmds, ap.sent) {
			return
		}
		u.flushProposal(card, cmds)
		ap.sent = cmds
		return
	}
	cmds, ok := u.settingsPending()
	if !ok || len(cmds) == 0 || sameCommands(cmds, ap.sent) {
		return
	}
	step := u.stepBefore(cmds)
	switch d.kind {
	case dialogSettings:
		for _, c := range cmds {
			if !slices.ContainsFunc(ap.sent, func(s core.Command) bool { return sameCommand(s, c) }) {
				u.sink.Push(c)
				ap.awaiting = true
			}
		}
	case dialogSpaceSettings:
		if !u.saveSpaceForms(d, true) {
			ap.sent = cmds
			return
		}
		if d.saveFor.project {
			u.settings.win.noteTeamWrite(d.target)
		}
		u.forgetSpaceRead(d.target)
	}
	ap.sent = cmds
	if ap.undoing {
		ap.undoing = false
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

func (u *UI) stepBefore(cmds []core.Command) settingsStep {
	d := u.dialog
	st := settingsStep{at: u.now, team: u.settings.win.team}
	for _, c := range cmds {
		st.kinds = append(st.kinds, reflect.TypeOf(c).String())
	}
	slices.Sort(st.kinds)
	if d.kind == dialogSpaceSettings {
		sp, _ := u.state.Space(d.target)
		st.space, st.tab, st.forms = d.target, d.spaceTab, u.spaceFormsSaved(d)
		st.team = d.saveFor.project
		who := "only you"
		if st.team {
			who = "the team"
		}
		st.what = sp.Name + " › " + spaceTabName(d.spaceTab) + " changed, for " + who
		if w := &u.settings.win; w.nextWhat != "" {
			st.what, w.nextWhat = w.nextWhat, ""
		}
		if d.isDraft() {
			st.what = sp.Name + " › " + spaceTabName(d.spaceTab) + ", for " + who + ": written at Create"
		}
		return st
	}
	st.page, st.app = u.settings.page, settingsSnapshot(u.state)
	st.what = pageName(u.settings.page) + " changed"
	return st
}

func (u *UI) keepStep(st settingsStep) {
	w := &u.settings.win
	if n := len(w.steps); n > 0 {
		last := &w.steps[n-1]
		if last.space == st.space && last.tab == st.tab && last.page == st.page && slices.Equal(last.kinds, st.kinds) && st.at.Sub(last.at) < stepJoin {
			last.at = st.at
			w.balloon = settingsBalloon{text: st.what, until: u.now.Add(balloonFor)}
			return
		}
	}
	w.steps = append(w.steps, st)
	w.balloon = settingsBalloon{text: st.what, until: u.now.Add(balloonFor)}
}

func (u *UI) undoSettings() {
	w := &u.settings.win
	u.flushSettings()
	n := len(w.steps)
	if n == 0 {
		return
	}
	st := w.steps[n-1]
	w.steps = w.steps[:n-1]
	if len(st.writes) > 0 {
		for _, c := range st.writes {
			u.sink.Push(c)
		}
		if sp, ok := u.state.Space(st.space); ok {
			u.showSpacePage(sp, st.tab)
		}
		u.forgetSpaceRead(st.space)
		w.balloon = settingsBalloon{text: "Undone: " + st.what, until: u.now.Add(balloonFor)}
		return
	}
	if st.space != "" {
		sp, ok := u.state.Space(st.space)
		if !ok {
			return
		}
		w.team = st.team
		u.showSpacePage(sp, st.tab)
		d := u.dialog
		d.saveFor.project = st.team && !sp.NoGit
		d.followSaveFor()
		u.restoreSpaceForms(d, st.forms)
	} else {
		u.goToAppPage(st.page)
		u.restoreSettingsForm(st.app)
	}
	w.ap.undoing = true
	w.ap.sent = nil
	u.flushSettings()
	w.ap.undoing = false
	w.balloon = settingsBalloon{text: "Undone: " + st.what, until: u.now.Add(balloonFor)}
}

func settingsSnapshot(s *core.State) *core.State {
	snap := &core.State{}
	*snap = *s
	snap.Settings, snap.Sandboxing = core.Settings{}, core.SandboxSettings{}
	if b, err := json.Marshal(s.Settings); err == nil {
		_ = json.Unmarshal(b, &snap.Settings)
	}
	if b, err := json.Marshal(s.Sandboxing); err == nil {
		_ = json.Unmarshal(b, &snap.Sandboxing)
	}
	return snap
}

func (u *UI) restoreSettingsForm(snap *core.State) {
	s := &u.settings
	u.seedSettingsForm(snap)
	s.preset = snap.Settings.KeymapPreset
	if s.preset == "" {
		s.preset = keymap.DefaultPreset
	}
	s.pending = map[keymap.Action]*string{}
	for a, c := range u.state.Settings.Keybindings {
		if was, ok := snap.Settings.Keybindings[a]; !ok {
			s.pending[keymap.Action(a)] = nil
		} else if was != c {
			s.pending[keymap.Action(a)] = &was
		}
	}
	for a, c := range snap.Settings.Keybindings {
		if _, ok := u.state.Settings.Keybindings[a]; !ok {
			s.pending[keymap.Action(a)] = &c
		}
	}
	s.perms.restore(snap.Settings.Permissions.Tools, u.state.Settings.Permissions.Tools)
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
}

func (u *UI) spaceFormsSaved(d *dialogState) *spaceFormVals {
	v := &spaceFormVals{
		cfg:        d.agent.cfg,
		accountWas: d.agent.accountWas,
		worktree:   d.worktrees.loaded,
		github:     cloneGrantRows(d.github.loaded),
		agentTools: d.agentToolsWas,
	}
	deepCopy(d.sandbox.loaded, &v.sandbox)
	deepCopy(d.review.loaded, &v.review)
	if sp, ok := u.state.Space(d.target); ok {
		v.mcp = cloneMCP(sp.MCP)
		for _, e := range d.mcp.edits {
			was := u.state.RuleAt(sp.ID, e)
			e.Rule = was.Rule
			if was.Rule == "" {
				e.Rule = core.MCPRuleMark
			}
			v.rules = append(v.rules, e)
		}
	}
	return v
}

func (u *UI) restoreSpaceForms(d *dialogState, v *spaceFormVals) {
	if v == nil {
		return
	}
	f := &d.agent
	agent, run := v.cfg.Agent, v.cfg.Run
	if f.shared.Value {
		agent, run = v.cfg.Project, v.cfg.RunProject
	}
	f.cmd.SetText(agent.Command)
	f.dir.setText(agent.Dir)
	f.run.SetText(run)
	f.accountPick = v.accountWas
	deepCopy(v.sandbox, &d.sandbox.sb)
	d.worktrees.path.SetText(v.worktree)
	d.review.restore(v.review)
	if d.github.cells != nil {
		d.github.rows = cloneGrantRows(v.github)
	}
	d.agentTools.Value = v.agentTools
	if d.mcp.loaded == d.target {
		d.mcp.staged = cloneMCP(v.mcp)
		d.mcp.edits = slices.Clone(v.rules)
		d.mcp.edited++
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

func (u *UI) spaceSettingsOf(sp core.Space) *spacesettings.Space {
	if s := u.proposalSettingsOf(sp); s != nil {
		return s
	}
	w := &u.settings.win
	if w.reads == nil {
		w.reads = map[core.ID]spaceRead{}
	}
	r, ok := w.reads[sp.ID]
	if ok && u.now.Sub(r.at) < 2*time.Second {
		return r.s
	}
	var s *spacesettings.Space
	if sp.ID == core.DraftSpaceID && u.dialog.isDraft() {
		s = u.draftSettings(u.dialog, sp)
	}
	if s == nil && u.spaceSettings != nil && sp.Path != "" {
		s = u.spaceSettings.SpaceSettings(sp.Path)
	}
	if s == nil {
		s = defaultSpaceSettings()
	}
	s = u.withMacValues(sp, s)
	w.reads[sp.ID] = spaceRead{at: u.now, s: s}
	w.noteSpaceBase(sp.ID, s)
	return s
}

func (u *UI) withMacValues(sp core.Space, s *spacesettings.Space) *spacesettings.Space {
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

func (u *UI) macValue(sp core.Space, key string) (string, bool) {
	switch key {
	case "mac.agent-tools":
		if sp.AgentToolsOff {
			return "false", true
		}
	case "mac.github-reads":
		var repos []string
		for _, r := range sp.GitHub {
			repos = append(repos, r.Repo)
		}
		if len(repos) > 0 {
			return "[" + strings.Join(repos, ", ") + "]", true
		}
	case "mac.server-reviews":
		var names []string
		for _, c := range u.state.MCP.Consents {
			if c.SpaceID == sp.ID && !slices.Contains(names, c.Name) {
				names = append(names, c.Name)
			}
		}
		if len(names) > 0 {
			return "[" + strings.Join(names, ", ") + "]", true
		}
	case "mac.script-consent":
		if allowedScripts(u.state.Sandboxing, sp.Repo()) > 0 {
			return "true", true
		}
	}
	return "", false
}

func (u *UI) forgetSpaceRead(id core.ID) {
	delete(u.settings.win.reads, id)
}

func defaultSpaceSettings() *spacesettings.Space {
	s := &spacesettings.Space{}
	for _, r := range spacesettings.Rows {
		s.Values = append(s.Values, spacesettings.Value{Key: r.Key, Row: r, Text: r.Default})
	}
	return s
}

func (u *UI) openInBento(path string, line int) {
	if settingsWindow(u.dialog.kind) {
		u.closeDialog()
		if settingsWindow(u.dialog.kind) {
			return
		}
	}
	if u.dialog.kind != dialogNone {
		u.sink.Push(core.OpenInSystemEditor{Path: path})
		return
	}
	u.sink.Push(core.OpenInBento{Path: path, Line: line})
}
