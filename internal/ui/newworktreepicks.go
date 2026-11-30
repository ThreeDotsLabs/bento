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
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

var taskPicks = []string{"space", "agent", "model", "effort", "budget"}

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

func taskSpaceWhy(sp core.Space) string {
	switch {
	case sp.NoGit:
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
		if why := taskSpaceWhy(sp); why != "" {
			it.Disabled, it.Line, it.Hint = true, why, ""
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
			row.why = core.NotInSandboxWords(sp.Sandbox.Type.Name())
		}
		rows = append(rows, row)
	}
	return rows
}

func (u *UI) taskAgentItems(f *taskField, sp core.Space) []menus.MenuItem {
	picked, _ := u.taskPickedAgent(f, sp)
	var items []menus.MenuItem
	for i, row := range u.taskAgentRows(sp) {
		it := menus.MenuItem{Id: "task-agent:" + row.word, Label: row.name, Radio: true, TickSlot: true, Ticked: row.word == picked}
		if i == 0 {
			it.Hint = "the space's agent"
		}
		if row.why != "" {
			it.Disabled, it.Line = true, row.why
		} else {
			it.Action = func() {
				u.taskPickAgent(f, sp, row.word)
				f.focus, f.focusNow = taskFocusAgent, true
			}
		}
		items = append(items, it)
	}
	return items
}

func (u *UI) taskPickAgent(f *taskField, sp core.Space, word string) {
	if own, _ := u.SpaceAgent(sp); word == own {
		word = ""
	}
	f.agent = word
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
	f.modelEd.SetText("")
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
		return strings.TrimSpace(f.modelEd.Text())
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

func (u *UI) taskModelLabel(f *taskField) string {
	if m := f.taskModel(); m != "" {
		return core.ModelLabel(f.kind, m)
	}
	if def, _ := u.taskDefaultModel(f); def != "" {
		return "Default (" + def + ")"
	}
	return "Default"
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
	items := []menus.MenuItem{{Id: "task-model:default", Label: "Default", Hint: def, Line: line, Radio: true, TickSlot: true, Ticked: now == "",
		Action: pickModel("")}}
	known := false
	if m, ok := f.taskModels(); ok {
		for _, model := range m.Models() {
			known = known || model.ID == now
			items = append(items, menus.MenuItem{Id: "task-model:" + model.ID, Label: model.Name, Radio: true, TickSlot: true, Ticked: model.ID == now,
				Action: pickModel(model.ID)})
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
		return []menus.MenuItem{{Id: "task-model:opencode-none", Label: "OpenCode lists no models", Line: "Add Account… in Settings › Accounts, or /connect in OpenCode's screen", Disabled: true}}, false
	}
	sp, _ := u.state.Space(f.space)
	sandboxed := sp.Sandbox.On()
	var order []string
	byProvider := map[string][]core.ListedModel{}
	names := map[string]string{}
	for _, m := range models {
		if sandboxed && len(u.state.ProviderAccounts(core.Provider(m.Provider))) == 0 {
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
			sub = append(sub, menus.MenuItem{Id: "task-model:" + m.Ref, Label: m.Name, Hint: m.Ref, Radio: true, TickSlot: true, Ticked: on, Action: pick(m.Ref)})
		}
		has = has || ticked
		rows = append(rows, menus.MenuItem{Id: "task-model-provider:" + prov, Label: names[prov], Line: u.opencodePayer(prov, sandboxed), TickSlot: true, Ticked: ticked, Sub: sub})
	}
	if len(rows) == 0 {
		return []menus.MenuItem{{Id: "task-model:opencode-none", Label: "No models in the sandbox", Line: "In a sandbox OpenCode runs on bento's accounts: Add Account… in Settings › Accounts", Disabled: true}}, false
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
		f.modelEd.SetText(f.model)
		f.modelEd.SetCaret(f.modelEd.Len(), f.modelEd.Len())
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
	if !ok || id == f.space || f.taskSpaceFixed() || taskSpaceWhy(sp) != "" {
		return
	}
	u.loadTaskSpace(f, sp)
	f.draft = sp.TaskDraft
	wt := sp.Worktrees[0]
	if active, ok := u.state.ActiveWorktree(); ok && u.state.ActiveSpaceID == sp.ID {
		wt = active
	}
	card := false
	if at := u.popup.at; at != nil {
		card = at.Card
	}
	u.popup.at = &windowview.NewTabPlace{Sp: sp, Wt: wt, Card: card}
	f.named = f.branch.Text()
	if !f.edited {
		f.named = ""
		f.branch.SetText("")
	}
	f.followRule()
}

func (u *UI) loadTaskSpace(f *taskField, sp core.Space) {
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
	if u.repos != nil && sp.Path != "" {
		dir := uiview.ExpandHomeUI(u.Home(), sp.Path)
		if def := u.repos.DefaultBranch(dir); def != "" {
			f.fromDefault = def
		}
		for _, b := range u.repos.LocalBranches(dir) {
			f.taken[b], f.local[b] = true, true
		}
		f.base.Options = u.repos.Branches(dir)
	}
	f.baseDefault = "origin/" + f.fromDefault
	if f.from.ID != "" {
		f.base.SetText(f.from.Branch)
	} else {
		f.base.SetText(f.baseDefault)
	}
	cfg := u.SpaceConfigOf(sp, u.now).Agent
	f.agent = ""
	f.kind = u.state.AgentTypeOf(cfg.Command)
	f.setModel(f.keptModel(sp))
	f.spaceEffort = f.kind.EffortFor(cfg.Effort)
	f.effort = f.spaceEffort
	f.budget = ""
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
			if taskSpaceWhy(s) == "" {
				ids = append(ids, s.ID)
			}
		}
		if next, ok := stepIn(ids, f.space, delta); ok {
			u.taskSwitchSpace(f, next)
		}
	case taskFocusAgent:
		picked, _ := u.taskPickedAgent(f, sp)
		var words []string
		for _, row := range u.taskAgentRows(sp) {
			if row.why == "" {
				words = append(words, row.word)
			}
		}
		if next, ok := stepIn(words, picked, delta); ok {
			u.taskPickAgent(f, sp, next)
		}
	case taskFocusModel:
		ids := []string{""}
		if m, ok := f.taskModels(); ok {
			for _, model := range m.Models() {
				ids = append(ids, model.ID)
			}
		}
		if next, ok := stepIn(ids, f.taskModel(), delta); ok {
			f.setModel(next)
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
	case taskFocusModel:
		return &f.modelChip
	case taskFocusBudget:
		return &f.budgetChip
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
	border, fill := theme.BorderLight, theme.Bg
	switch {
	case off:
	case c.held && c.hover:
		fill = theme.Pressed
		u.PressedIDs = append(u.PressedIDs, id)
	case c.hover || c.menu.Area.Active():
		fill = theme.Hover
	}
	if gtx.Source.Focused(&c.tag) && !off {
		border = theme.Accent
	}
	keyInk, valueInk, chevron := theme.TextDim, theme.Text, theme.TextDim
	if off {
		keyInk, valueInk, chevron = theme.TextFaint, theme.TextFaint, theme.TextFaint
	}
	rec := op.Record(gtx.Ops)
	dims := u.BoxPadded(gtx, border, fill, 3, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Inset{Left: 4, Right: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if prefix == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, keyInk, prefix).Layout)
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
					l := u.Label(theme.FontUI, theme.TextSizeSmall, valueInk, value)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Dropdown, theme.IconChevron, chevron)
				}),
			)
		})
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

func (u *UI) taskPicksLine(f *taskField, sp core.Space) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		word, name := u.taskPickedAgent(f, sp)
		children := make([]layout.FlexChild, 0, 2*len(taskPicks)+2)
		gap := func() {
			children = append(children, kit.Hspace(theme.PadSmall))
		}
		for _, pick := range taskPicks {
			switch pick {
			case "space":
				if f.taskSpaceFixed() {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.LabelledBox("task-space-fixed", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "In "+sp.Name).Layout)(gtx)
					}))
					gap()
					continue
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.spaceChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.taskChipView(gtx, &f.spaceChip, "task-space:"+sp.Name, false, false, "In", sp.Name)
					}, func() []menus.MenuItem { return u.taskSpaceItems(f) })
				}))
			case "agent":
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.agentChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.taskChipView(gtx, &f.agentChip, "task-agent:"+word, false, false, "", name)
					}, func() []menus.MenuItem { return u.taskAgentItems(f, sp) })
				}))
			case "model":
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskModelPick(gtx, f, word, name)
				}))
			case "effort":
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.effortMenu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.taskEffortChip(gtx, f)
					}, u.taskEffortItems(f))
				}))
				if f.agent == "" && f.effort == f.spaceEffort && f.spaceEffort != "" {
					children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(kit.LabelledBox("task-agent-note", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "the space's default").Layout)))
				}
			case "budget":
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskBudgetPick(gtx, f)
				}))
			}
			gap()
		}
		children = append(children, layout.Rigid(kit.LabelledBox("task-where", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+sandboxWords(sp)).Layout)))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (u *UI) taskModelPick(gtx layout.Context, f *taskField, word, name string) layout.Dimensions {
	if why := u.taskModelWhy(f, name); why != "" {
		return u.Tipped(gtx, "tooltip:task-model", why, func(gtx layout.Context) layout.Dimensions {
			return u.taskChipView(gtx, &f.modelChip, "task-model:off", true, false, "Model:", "Default")
		})
	}
	if f.modelOther {
		return u.taskModelField(gtx, f)
	}
	id := "task-model:" + cmp.Or(f.model, "default")
	return f.modelChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.taskChipView(gtx, &f.modelChip, id, false, false, "Model:", u.taskModelLabel(f))
	}, func() []menus.MenuItem { return u.taskModelItems(f, word) })
}

func (u *UI) taskModelField(gtx layout.Context, f *taskField) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Model:").Layout),
		kit.Hspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldModelWidth))
			return u.Area("field:task-model", func(gtx layout.Context) layout.Dimensions {
				border := theme.BorderLight
				if gtx.Source.Focused(&f.modelEd) {
					border = theme.Accent
				}
				gtx.Constraints.Min.X = min(gtx.Dp(taskFieldModelMinWidth), gtx.Constraints.Max.X)
				return u.BoxPadded(gtx, border, theme.Bg, 2, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 3, Right: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						es := u.Editor(&f.modelEd, "a model's name")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
						return es.Layout(gtx)
					})
				})
			})(gtx)
		}),
	)
}

func (u *UI) taskModelWhyLine(f *taskField, name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		why := u.taskModelWhy(f, name)
		if why == "" || f.cont != nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox("task-model-why", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.UpperFirst(why)+".").Layout))
	}
}

func (u *UI) taskChipKey(gtx layout.Context, f *taskField, sp core.Space, at taskFocus, e key.Event) {
	switch e.Name {
	case key.NameUpArrow:
		u.taskStep(f, sp, at, -1)
	case key.NameDownArrow:
		u.taskStep(f, sp, at, +1)
	case key.NameSpace:
		if at == taskFocusEffort {
			f.effortMenu.OpenByKey(gtx, &u.Menus, &f.effortTag)
			return
		}
		if c := f.taskChipOf(at); c != nil && (at != taskFocusModel || u.taskModelWhy(f, "") == "") && (at != taskFocusBudget || u.taskBudgetWhy(f) == "") {
			c.menu.OpenByKey(gtx, &u.Menus, &c.tag)
		}
	}
}

const (
	taskFieldModelWidth    = 220
	taskFieldModelMinWidth = 110
)
