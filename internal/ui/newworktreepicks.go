package ui

import (
	"cmp"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

var taskPicks = []string{"model", "effort", "agent", "account", "budget", "space", "place", "sandbox"}

type taskChip struct {
	menu  menus.Menu
	tag   int
	hover bool
	held  bool
}

func (c *taskChip) init(width unit.Dp) {
	c.menu.Area.Activation = pointer.ButtonPrimary
	c.menu.Area.AbsolutePosition = true
	c.menu.Width = width
}

func (u *UI) taskPickedAgent(f *taskField, sp core.Space) (word, name string) {
	if f.agent != "" {
		return f.agent, u.state.AgentNameOf(f.agent)
	}
	return u.SpaceAgent(sp)
}

func (f *taskField) taskSpaceFixed() bool {
	return f.from.ID != "" || f.handOver != nil || f.cont != nil
}

func (f *taskField) taskSpaceWhy(sp core.Space) string {
	switch {
	case sp.NoGit && !f.ofFolder:
		return core.NeedsGit
	case len(sp.Worktrees) == 0:
		return "its worktrees aren't listed yet"
	}
	return ""
}

func (u *UI) taskSpaceItems(f *taskField) []menus.MenuItem {
	menu := &f.spaceChip.menu
	menu.FilterHint = ""
	if n := len(u.state.Spaces); n > windowview.SpacesFieldOver {
		menu.FilterHint = "Filter " + kit.Plural(n, "space", "spaces")
	}
	query := strings.ToLower(menu.FilterText())
	var items []menus.MenuItem
	for _, sp := range u.state.Spaces {
		if query != "" && !strings.Contains(strings.ToLower(sp.Name), query) {
			continue
		}
		it := menus.MenuItem{Id: "task-space:" + sp.Name, Label: sp.Name, Hint: sandboxWords(sp), Radio: true, TickSlot: true, Ticked: sp.ID == f.space}
		it.Lead = kit.LabelledBox("menu-space-tile:"+sp.Name, func(gtx layout.Context) layout.Dimensions { return u.SpaceTileAt(gtx, sp.Name, theme.IconInline) })
		if why := f.taskSpaceWhy(sp); why != "" {
			it.Disabled, it.Line, it.Hint = true, why, ""
			it.Lead = kit.LabelledBox("menu-space-tile:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
				defer paint.PushOpacity(gtx.Ops, 0.4).Pop()
				return u.SpaceTileAt(gtx, sp.Name, theme.IconInline)
			})
		} else {
			it.Action = func() {
				u.taskSwitchSpace(f, sp.ID)
				f.focus, f.focusNow = taskFocusSpace, true
			}
		}
		items = append(items, it)
	}
	if query != "" && len(items) == 0 {
		items = append(items, menus.MenuItem{Id: "task-space-none", Label: "No space matches “" + menu.FilterText() + "”", Disabled: true})
	}
	return items
}

func sandboxWords(sp core.Space) string {
	if sp.Sandbox.On() {
		return sp.Sandbox.Type.Name()
	}
	return "no sandbox"
}

type taskAgentRow struct {
	word, name, why string
}

func (u *UI) taskAgentRows(sp core.Space) []taskAgentRow {
	own, ownName := u.SpaceAgent(sp)
	rows := []taskAgentRow{{word: own, name: ownName}}
	if u.agentSrc == nil {
		return rows
	}
	found, _ := u.agentSrc.InstalledAgents()
	for _, a := range found {
		if a.Word == own || !u.state.AgentOffered(a.Word) {
			continue
		}
		row := taskAgentRow{word: a.Word, name: a.Name}
		switch {
		case !a.Installed():
			row.why = core.AgentNotInstalled
		case sp.Sandbox.On() && !core.AgentRunsIn(a.Word, sp.Sandbox.Type):
			row.why = u.state.NotInSandboxWords(a.Word, sp.Sandbox.Type)
		}
		rows = append(rows, row)
	}
	return rows
}

const agentSignedOut = "not signed in"

func (u *UI) taskAgentItems(f *taskField, sp core.Space) []menus.MenuItem {
	picked, _ := u.taskPickedAgent(f, sp)
	var items []menus.MenuItem
	for i, row := range u.taskAgentRowsFor(f, sp) {
		it := menus.MenuItem{Id: "task-agent:" + row.word, Label: row.name, Radio: true, TickSlot: true, Ticked: row.word == picked}
		if i == 0 {
			it.Hint = "the space's agent"
			if row.why == "" && u.taskNeedsAgent(f) {
				row.why = core.AgentNotInstalled
			}
			if f.agent != "" {
				it.Hint = "usual · the space's agent"
			}
		}
		if row.why == "" && u.taskPlace(f) == "" && u.pickSignedOut(row.word) {
			it.Line = agentSignedOut
		}
		switch {
		case row.why != "":
			it.Disabled, it.Line = true, row.why
		default:
			it.Action = func() {
				u.taskPickAgent(f, sp, row.word)
				f.focus, f.focusNow = taskFocusAgent, true
			}
		}
		items = append(items, it)
	}
	return append(items, u.taskAccountItems(f)...)
}

func (u *UI) taskPickAgent(f *taskField, sp core.Space, word string) {
	if own, _ := u.SpaceAgent(sp); word == own {
		word = ""
	}
	f.agent = word
	f.account = ""
	f.kind = u.SpaceConfigKind(sp)
	if word != "" {
		f.kind = u.agentKindOfWord(word)
	}
	f.setModel(f.keptModel(sp))
	f.effort = f.kind.EffortFor(f.effort)
	if !slices.Contains(f.effortLevels(), f.effort) {
		f.effort = f.spaceEffort
	}
}

func (u *UI) agentKindOfWord(word string) core.AgentKind {
	if k := u.state.AgentTypeOf(word); k != core.AgentClaude || word == string(core.AgentClaude) {
		return k
	}
	return core.AgentKind(word)
}

func (u *UI) SpaceConfigKind(sp core.Space) core.AgentKind {
	return u.state.AgentTypeOf(u.SpaceConfigOf(sp, u.now).Agent.Command)
}

func (f *taskField) setModel(id string) {
	f.model = id
	f.modelOther = false
	f.modelCombo.SetText("")
	f.modelCombo.Open = false
}

func (f *taskField) keptModel(sp core.Space) string {
	if _, ok := f.taskModels(); !ok {
		return ""
	}
	return sp.TaskModels[f.modelKindIn(sp)]
}

func (f *taskField) modelKindIn(sp core.Space) core.AgentKind {
	return cmp.Or(f.kind, sp.AgentRuns, core.AgentClaude)
}

func (u *UI) modelKind(f *taskField) core.AgentKind {
	sp, _ := u.state.Space(f.space)
	if f.kind == "" && sp.AgentRuns == "" && sp.ID != "" {
		return u.state.AgentTypeOf(u.SpaceConfigOf(sp, u.Now()).Agent.Command)
	}
	return f.modelKindIn(sp)
}

func (u *UI) keepTaskModel(f *taskField) {
	sp, ok := u.state.Space(f.space)
	if !ok || f.taskModel() == f.keptModel(sp) {
		return
	}
	if _, ok := f.taskModels(); !ok {
		return
	}
	u.sink.Push(core.SetTaskModel{SpaceID: f.space, Kind: u.modelKind(f), Model: f.taskModel()})
}

func (f *taskField) taskModel() string {
	if f.modelOther {
		return strings.TrimSpace(f.modelCombo.Ed.Text())
	}
	return f.model
}

func (f *taskField) taskModels() (core.AgentModels, bool) {
	return core.ModelsOf(f.kind)
}

func (u *UI) taskModelWhy(f *taskField, name string) string {
	if _, ok := f.taskModels(); ok {
		return ""
	}
	return "bento passes no model to " + name + ": its own settings pick it"
}

func (u *UI) taskDefaultModel(f *taskField) (model, from string) {
	if u.modelSrc == nil {
		return "", ""
	}
	if _, ok := f.taskModels(); !ok {
		return "", ""
	}
	return u.modelSrc.DefaultModel(u.modelKind(f))
}

func (u *UI) taskModelLabel(f *taskField, word string) string {
	if m := f.taskModel(); m != "" {
		return core.ModelLabel(f.kind, m)
	}
	if def, _ := u.taskDefaultModel(f); def != "" {
		return def
	}
	return taskOwnWords(word)
}

func (u *UI) taskModelItems(f *taskField, word string) []menus.MenuItem {
	def, from := u.taskDefaultModel(f)
	line := "the agent's own"
	if def != "" {
		line = "from " + from
	}
	now := f.taskModel()
	pickModel := func(id string) func() {
		return func() {
			f.setModel(id)
			f.focus, f.focusNow = taskFocusModel, true
		}
	}
	items := []menus.MenuItem{{Id: "task-model:default", Label: cmp.Or(def, taskOwnWords(word)), Hint: "usual", Line: line, Radio: true, TickSlot: true, Ticked: now == "",
		Action: pickModel("")}}
	known := false
	if m, ok := f.taskModels(); ok {
		for _, model := range m.Models() {
			known = known || model.ID == now
			item := menus.MenuItem{Id: "task-model:" + model.ID, Label: model.Name, Radio: true, TickSlot: true, Ticked: model.ID == now,
				Lead: u.modelLead(model.Name), Action: pickModel(model.ID)}
			if f.gateway != nil {
				if named := f.gateway.Gateway.Named(model.ID); named != model.ID {
					item.Line = named
				}
			}
			items = append(items, item)
		}
		for i, model := range f.gatewayMore {
			known = known || model.ID == now
			item := menus.MenuItem{Id: "task-model:" + model.ID, Label: model.Name, Radio: true, TickSlot: true, Ticked: model.ID == now, Action: pickModel(model.ID)}
			if i == 0 {
				item.Line = "more of " + f.gateway.Name
			}
			items = append(items, item)
		}
	}
	if u.modelKind(f) == core.AgentOpencode {
		rows, has := u.opencodeModelRows(f, now, pickModel)
		items = append(items, rows...)
		known = known || has
	}
	items = append(items, menus.MenuItem{Id: "task-model:other", Label: "Other…", Line: "any name " + word + " --model takes", Radio: true, TickSlot: true,
		Ticked: now != "" && !known, Action: func() { f.typeModel() }})
	return items
}

const opencodeModelsShown = 12

func (u *UI) opencodeModels(f *taskField) ([]core.ListedModel, bool) {
	src, ok := u.modelSrc.(windowview.OpencodeModelSource)
	if !ok {
		return nil, false
	}
	sp, _ := u.state.Space(f.space)
	return src.OpencodeModels(sp.Path)
}

func (u *UI) opencodeModelRows(f *taskField, now string, pick func(string) func()) (rows []menus.MenuItem, has bool) {
	models, ok := u.opencodeModels(f)
	if !ok {
		return []menus.MenuItem{{Id: "task-model:opencode-asking", Label: "Asking OpenCode for its models…", Disabled: true}}, false
	}
	if len(models) == 0 {
		return []menus.MenuItem{{Id: "task-model:opencode-none", Label: "OpenCode lists no models", Line: "Add Account… in Settings › Accounts, or /connect in OpenCode's screen", Disabled: true, Info: true}}, false
	}
	sp, _ := u.state.Space(f.space)
	sandboxed := sp.Sandbox.On()
	remEnv, onRemEnv := u.state.RemEnv(f.remEnv)
	if onRemEnv {
		sandboxed = true
	}
	var order []string
	byProvider := map[string][]core.ListedModel{}
	names := map[string]string{}
	keyed := u.ownKeyed(u.modelKind(f))
	for _, m := range models {
		if sandboxed && !u.state.OpencodeReachAt(m.Provider, f.remEnv, sp.Sandbox.On(), keyed).Runs {
			continue
		}
		if _, seen := byProvider[m.Provider]; !seen {
			order = append(order, m.Provider)
		}
		byProvider[m.Provider] = append(byProvider[m.Provider], m)
		names[m.Provider] = m.ProviderName
	}
	for _, prov := range order {
		var sub []menus.MenuItem
		ticked := false
		for i, m := range byProvider[prov] {
			if i == opencodeModelsShown {
				break
			}
			on := m.Ref == now
			ticked = ticked || on
			sub = append(sub, menus.MenuItem{Id: "task-model:" + m.Ref, Label: m.Name, Hint: m.Ref, Radio: true, TickSlot: true, Ticked: on,
				Lead: u.modelLead(m.Ref), Action: pick(m.Ref)})
		}
		has = has || ticked
		if onRemEnv && core.Provider(prov).Agent() == "" {
			rows = append(rows, menus.MenuItem{Id: "task-model-provider:" + prov, Label: names[prov], Line: "OpenCode signed in on " + remEnv.Name, TickSlot: true, Ticked: ticked, Sub: sub})
			continue
		}
		if onRemEnv {
			p := core.Provider(prov)
			acc, ok := u.state.ProviderAccountOnRemEnv(sp.ID, p)
			if why := core.RemEnvProviderWhy(remEnv, acc, ok); why != "" {
				rows = append(rows, menus.MenuItem{Id: "task-model-provider:" + prov, Label: names[prov], Line: why, TickSlot: true, Disabled: true})
				continue
			}
			rows = append(rows, menus.MenuItem{Id: "task-model-provider:" + prov, Label: names[prov], Line: acc.Name + ", through bento on " + remEnv.Name, TickSlot: true, Ticked: ticked, Sub: sub})
			continue
		}
		rows = append(rows, menus.MenuItem{Id: "task-model-provider:" + prov, Label: names[prov], Line: u.opencodePayer(prov, sandboxed), TickSlot: true, Ticked: ticked, Sub: sub})
	}
	if len(rows) == 0 {
		return []menus.MenuItem{{Id: "task-model:opencode-none", Label: "No models in the sandbox", Line: "In a sandbox OpenCode runs on bento's accounts: Add Account… in Settings › Accounts", Disabled: true, Info: true}}, false
	}
	return rows, has
}

func (u *UI) opencodePayer(prov string, sandboxed bool) string {
	if prov == "ollama" {
		return "on this Mac: nobody pays"
	}
	p := core.Provider(prov)
	if p.Agent() != "" {
		if a, ok := u.state.DefaultProviderAccount(p); ok {
			return a.Name + ", through bento"
		}
		if accts := u.state.ProviderAccounts(p); sandboxed && len(accts) > 0 {
			return accts[0].Name + ", through bento"
		}
		return core.OpencodeOwnSignInName
	}
	if sandboxed {
		return core.OpencodeOwnSignInName + ", copied to the sandbox · bento doesn't count it"
	}
	return core.OpencodeOwnSignInName + " · bento doesn't count it"
}

func (u *UI) opencodeEffortLevels(f *taskField, levels []string) []string {
	if u.modelKind(f) != core.AgentOpencode || f.taskModel() == "" {
		return levels
	}
	models, _ := u.opencodeModels(f)
	for _, m := range models {
		if m.Ref != f.taskModel() {
			continue
		}
		var out []string
		for _, l := range levels {
			if l == "" || slices.Contains(m.Variants, l) {
				out = append(out, l)
			}
		}
		return out
	}
	return levels
}

func (f *taskField) typeModel() {
	if !f.modelOther {
		f.modelCombo.SetText(f.model)
	}
	f.modelOther, f.model = true, ""
	f.focus, f.focusNow = taskFocusModel, true
}

func (f *taskField) taskModelProblem() string {
	if err := core.CheckModel(f.taskModel()); err != nil {
		return uiview.UpperFirst(err.Error()) + "."
	}
	return ""
}

func (u *UI) taskSwitchSpace(f *taskField, id core.ID) {
	sp, ok := u.state.Space(id)
	if !ok || id == f.space || f.taskSpaceFixed() || f.taskSpaceWhy(sp) != "" {
		return
	}
	if f.saving.was != nil {
		u.sink.Push(*f.saving.was)
	}
	f.saving = taskSaving{}
	f.work = nil
	u.loadTaskSpace(f, sp)
	f.draft, f.given.on = sp.TaskDraft, false
	wt := sp.Worktrees[0]
	if active, ok := u.state.ActiveWorktree(); ok && u.state.ActiveSpaceID == sp.ID {
		wt = active
	}
	card := false
	if at := u.popup.at; at != nil {
		card = at.Card
	}
	u.popup.at = &windowview.NewTabPlace{Sp: sp, Wt: wt, Card: card}
	if !f.edited {
		f.named = ""
		f.branch.SetText("")
	}
	u.renameTask(f)
}

func (u *UI) loadTaskSpace(f *taskField, sp core.Space) {
	u.taskSpaceDefaults(f, sp)
	u.askTaskRepo(f, sp)
}

func (u *UI) taskSpaceDefaults(f *taskField, sp core.Space) {
	f.space = sp.ID
	f.taken, f.local = map[string]bool{}, map[string]bool{}
	for _, wt := range sp.Worktrees {
		f.taken[wt.Branch] = true
	}
	f.fromDefault = "main"
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].Branch != "" {
		f.fromDefault = sp.Worktrees[0].Branch
	}
	f.base.Options = nil
	f.noCommits, f.noGit, f.ofFolder = false, sp.NoGit, f.ofFolder || sp.NoGit
	f.baseDefault = "origin/" + f.fromDefault
	if f.from.ID != "" {
		f.base.SetText(f.from.Branch)
	} else {
		f.base.SetText(f.baseDefault)
	}
	cfg := u.SpaceConfigOf(sp, u.now).Agent
	f.agent, f.account = "", ""
	f.kind = u.state.AgentTypeOf(cfg.Command)
	f.setModel(f.keptModel(sp))
	f.spaceEffort = f.kind.EffortFor(cfg.Effort)
	f.effort = f.spaceEffort
	f.budget = ""
	f.sandbox = sp.Sandbox.Type
	u.taskDefaultPlace(f, sp)
	if !f.placePicked {
		f.usualPlace = f.remEnv
	}
}

func (u *UI) askTaskRepo(f *taskField, sp core.Space) {
	f.repoDir = ""
	if u.repos == nil || sp.Path == "" || sp.NoGit {
		return
	}
	dir := uiview.ExpandHomeUI(u.Home(), sp.Path)
	facts, known, landed := u.askRepo(dir)
	if known {
		u.takeTaskRepo(f, facts)
	}
	if !landed {
		f.repoDir = dir
	}
}

func (u *UI) takeTaskRepoLanded(f *taskField) {
	if f.repoDir == "" {
		return
	}
	facts, landed := u.repoLanded(f.repoDir)
	if !landed {
		return
	}
	f.repoDir = ""
	u.takeTaskRepo(f, facts)
	u.renameTask(f)
}

func (u *UI) takeTaskRepo(f *taskField, facts repoFacts) {
	for _, b := range facts.local {
		f.taken[b], f.local[b] = true, true
	}
	f.noCommits = facts.noCommits
	f.base.Options = facts.all
	if facts.def == "" {
		return
	}
	was := f.baseDefault
	f.fromDefault, f.baseDefault = facts.def, "origin/"+facts.def
	if f.from.ID == "" && f.base.Ed.Text() == was {
		f.base.SetText(f.baseDefault)
	}
}

func (u *UI) taskStep(f *taskField, sp core.Space, at taskFocus, delta int) {
	switch at {
	case taskFocusEffort:
		f.stepEffort(-delta)
	case taskFocusBudget:
		f.stepBudget(delta)
	case taskFocusSpace:
		var ids []core.ID
		for _, s := range u.state.Spaces {
			if f.taskSpaceWhy(s) == "" {
				ids = append(ids, s.ID)
			}
		}
		if next, ok := stepIn(ids, f.space, delta); ok {
			u.taskSwitchSpace(f, next)
		}
	case taskFocusAgent:
		picked, _ := u.taskPickedAgent(f, sp)
		var words []string
		for _, row := range u.taskAgentRowsFor(f, sp) {
			if row.why == "" {
				words = append(words, row.word)
			}
		}
		if next, ok := stepIn(words, picked, delta); ok {
			u.taskPickAgent(f, sp, next)
		}
	case taskFocusPlace:
		if next, ok := stepIn(u.taskPlaces(sp), f.remEnv, delta); ok {
			u.taskPickPlace(f, sp, next)
		}
	case taskFocusModel:
		u.stepSwitch(f, at, delta)
	case taskFocusSandbox:
		var types []core.SandboxType
		for _, t := range core.SandboxTypes {
			if u.SandboxTypeOffered(t, sp.Sandbox.Type) && u.taskSandboxWhy(f, sp, t) == "" {
				types = append(types, t)
			}
		}
		if next, ok := stepIn(types, f.sandbox, delta); ok {
			f.sandbox = next
		}
	}
}

func stepIn[T comparable](values []T, now T, delta int) (T, bool) {
	var zero T
	if len(values) == 0 {
		return zero, false
	}
	i := slices.Index(values, now)
	next := min(max(i+delta, 0), len(values)-1)
	if i < 0 {
		next = 0
	}
	if next == i {
		return zero, false
	}
	return values[next], true
}

func (f *taskField) taskChipOf(at taskFocus) *taskChip {
	switch at {
	case taskFocusSpace:
		return &f.spaceChip
	case taskFocusAgent:
		return &f.agentChip
	case taskFocusPlace:
		return &f.placeChip
	case taskFocusModel:
		return &f.modelChip
	case taskFocusBudget:
		return &f.budgetChip
	case taskFocusSandbox:
		return &f.sandboxChip
	}
	return nil
}

func (u *UI) taskChipView(gtx layout.Context, c *taskChip, id string, off, caution bool, prefix, value string) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			c.hover = true
		case pointer.Leave:
			c.hover = false
		case pointer.Press:
			c.held = true
		case pointer.Release, pointer.Cancel:
			c.held = false
		}
	}
	border := theme.BorderLight
	if c.held && c.hover && !off {
		u.PressedIDs = append(u.PressedIDs, id)
	}
	if gtx.Source.Focused(&c.tag) && !off {
		border = theme.Accent
	}
	keyInk, valueInk, chevron := theme.TextDim, theme.Text, theme.TextDim
	if off {
		keyInk, valueInk, chevron = theme.TextFaint, theme.TextFaint, theme.TextFaint
	} else if c.hover || c.menu.Area.Active() {
		chevron = theme.Text
	}
	words := kit.ControlRegular.Words()
	rec := op.Record(gtx.Ops)
	dims := u.taskFieldFrame(gtx, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if prefix == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 4}.Layout(gtx, u.Label(theme.FontUI, words, keyInk, prefix).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !caution {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Caution(gtx, id, kit.CautionSizeSmall)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, words, valueInk, value)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Dropdown, theme.IconChevron, chevron)
			}),
		)
	})
	call := rec.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &c.tag)
	semantic.LabelOp(id).Add(gtx.Ops)
	if off {
		semantic.EnabledOp(false).Add(gtx.Ops)
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) taskModelField(gtx layout.Context, f *taskField) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldModelWidth))
	gtx.Constraints.Min.X = min(gtx.Dp(taskFieldModelMinWidth), gtx.Constraints.Max.X)
	f.modelCombo.Options = u.taskModelOptions(f)
	f.modelCombo.ListWidth, f.modelCombo.HintWords = taskModelListWidth, true
	return u.Area("task-model-other", u.comboSmall("task-model", &f.modelCombo, "a model's name"))(gtx)
}

func (u *UI) taskModelOptions(f *taskField) []string {
	var out []string
	if u.modelKind(f) == core.AgentOpencode {
		sp, _ := u.state.Space(f.space)
		_, onRemEnv := u.state.RemEnv(f.remEnv)
		boxed := sp.Sandbox.On() || onRemEnv
		models, _ := u.opencodeModels(f)
		keyed := u.ownKeyed(u.modelKind(f))
		for _, m := range models {
			if boxed && !u.state.OpencodeReachAt(m.Provider, f.remEnv, sp.Sandbox.On(), keyed).Runs {
				continue
			}
			out = append(out, m.Ref)
		}
		return out
	}
	if models, ok := f.taskModels(); ok {
		for _, m := range models.Models() {
			out = append(out, m.ID)
		}
	}
	return out
}

func (u *UI) taskModelWhyLine(f *taskField, name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		why := u.taskModelWhy(f, name)
		if why == "" || f.cont != nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, kit.LabelledBox("task-model-why", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.UpperFirst(why)+".").Layout))
	}
}

func (u *UI) taskChipKey(gtx layout.Context, f *taskField, sp core.Space, at taskFocus, e key.Event) {
	switch e.Name {
	case key.NameUpArrow:
		u.taskStep(f, sp, at, -1)
	case key.NameDownArrow:
		u.taskStep(f, sp, at, +1)
	case key.NameLeftArrow:
		u.stepSwitch(f, at, -1)
	case key.NameRightArrow:
		u.stepSwitch(f, at, +1)
	case key.NameSpace:
		switch {
		case at == taskFocusEffort:
			return
		case at == taskFocusModel && u.taskModelSwitched(f):
			f.typeModel()
			return
		}
		if c := f.taskChipOf(at); c != nil && (at != taskFocusModel || u.taskModelWhy(f, "") == "") && (at != taskFocusBudget || u.taskBudgetWhy(f) == "") {
			c.menu.OpenByKey(gtx, &u.Menus, &c.tag)
		}
	}
}

func (u *UI) taskChipFoot(f *taskField, name string, esc kit.FootKey) []kit.FootKey {
	updown := kit.FootKeyOf("change", "Change", key.NameUpArrow, key.NameDownArrow)
	sides := kit.FootKeyOf("change", "Change", key.NameLeftArrow, key.NameRightArrow)
	at := f.focus
	switch {
	case at == taskFocusEffort:
		return []kit.FootKey{sides, esc}
	case at == taskFocusModel && f.modelOther:
		return nil
	case at == taskFocusModel && u.taskModelWhy(f, name) != "":
		return []kit.FootKey{kit.FootSays(uiview.UpperFirst(u.taskModelWhy(f, name))), esc}
	case at == taskFocusModel && u.taskModelSwitched(f):
		return []kit.FootKey{sides, kit.FootKeyOf("other", "Other…", key.NameSpace), esc}
	case at == taskFocusBudget && u.taskBudgetWhy(f) != "":
		return []kit.FootKey{kit.FootSays(uiview.UpperFirst(u.taskBudgetWhy(f))), esc}
	case f.taskChipOf(at) != nil:
		return []kit.FootKey{updown, kit.FootKeyOf("open", "Open", key.NameSpace), esc}
	}
	return nil
}

const (
	taskFieldModelWidth    = 220
	taskFieldModelMinWidth = 110
	taskModelListWidth     = 340
)

func (u *UI) ownKeyed(kind core.AgentKind) []string {
	own, ok := core.OwnProviderSignIn(kind)
	if !ok {
		return nil
	}
	return core.KeyedProviders(u.OwnSignIns(own))
}
