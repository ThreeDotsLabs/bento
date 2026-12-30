package ui

import (
	"cmp"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const taskModelsSwitched = 6

func (f *taskField) taskModelSegIDs() []core.Model {
	m, ok := f.taskModels()
	if !ok {
		return nil
	}
	if models := m.Models(); len(models) > 0 {
		return append(slices.Clone(models), f.gatewayMore...)
	}
	if len(f.gatewayMore) > 0 {
		return append([]core.Model{{ID: "default", Name: "Default"}}, f.gatewayMore...)
	}
	return []core.Model{{ID: "default", Name: "Default"}}
}

func (u *UI) taskModelSwitched(f *taskField) bool {
	u.syncTaskGateway(f)
	_, ok := f.taskModels()
	return ok && u.modelKind(f) != core.AgentOpencode && len(f.taskModelSegIDs()) <= taskModelsSwitched
}

func (u *UI) taskUsualModel(f *taskField) string {
	segs := f.taskModelSegIDs()
	if len(segs) == 1 && segs[0].ID == "default" {
		return "default"
	}
	def, _ := u.taskDefaultModel(f)
	def = strings.ToLower(strings.TrimSpace(def))
	if def == "" {
		return ""
	}
	for _, m := range segs {
		if def == m.ID || def == strings.ToLower(m.Name) {
			return m.ID
		}
	}
	for _, m := range segs {
		if strings.Contains(def, m.ID) {
			return m.ID
		}
	}
	return ""
}

func (u *UI) taskModelLit(f *taskField) string {
	switch m := f.taskModel(); {
	case f.modelOther:
		return "other"
	case m == "":
		return u.taskUsualModel(f)
	default:
		for _, s := range f.taskModelSegIDs() {
			if s.ID == m {
				return m
			}
		}
		return "other"
	}
}

func (u *UI) taskModelMarked(f *taskField) bool {
	return f.taskModel() != "" && u.taskModelLit(f) != u.taskUsualModel(f)
}

func taskOwnWords(word string) string { return word + "'s own" }

func (u *UI) taskUsualModelName(f *taskField, word string) string {
	usual := u.taskUsualModel(f)
	for _, s := range f.taskModelSegIDs() {
		if s.ID == usual {
			return s.Name
		}
	}
	if def, _ := u.taskDefaultModel(f); def != "" {
		return def
	}
	return taskOwnWords(word)
}

func (u *UI) pickModelSeg(f *taskField, id string) {
	if id == u.taskUsualModel(f) || id == "default" {
		f.setModel("")
		return
	}
	f.setModel(id)
}

func (u *UI) taskModelSwitch(gtx layout.Context, f *taskField, word, name string) layout.Dimensions {
	if u.taskModelWhy(f, name) != "" {
		segs := []taskSeg{{id: "task-model:off", label: taskOwnWords(word)}}
		return u.taskSwitch(gtx, f, taskFocusModel, nil, "Model", segs, false, nil)
	}
	if !u.taskModelSwitched(f) {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(taskSwitchLabel)
				return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Model").Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if f.modelOther {
					return u.taskModelField(gtx, f)
				}
				id := "task-model:" + cmp.Or(f.model, "default")
				return f.modelChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.taskChipView(gtx, &f.modelChip, id, false, false, "", u.taskModelLabel(f, word))
				}, func() []menus.MenuItem { return u.taskModelItems(f, word) })
			}),
		)
	}
	lit, usual := u.taskModelLit(f), u.taskUsualModel(f)
	var segs []taskSeg
	if usual == "" {
		segs = append(segs, taskSeg{id: "task-model:default", label: "Default", lit: lit == "", usual: true, pick: func() { f.setModel("") }})
	}
	for _, m := range f.taskModelSegIDs() {
		id := m.ID
		segs = append(segs, taskSeg{id: "task-model:" + id, label: m.Name, lit: lit == id, usual: usual == id,
			pick: func() { u.pickModelSeg(f, id) }})
	}
	other := taskSeg{id: "task-model:other", label: "Other…", lit: lit == "other", pick: func() { f.typeModel() }}
	switch {
	case f.modelOther:
		other.field = func(gtx layout.Context) layout.Dimensions { return u.taskModelField(gtx, f) }
	case lit == "other":
		other.label, other.id = f.taskModel(), "task-model:"+f.taskModel()
	}
	segs = append(segs, other)
	marked := u.taskModelMarked(f)
	for f.resetModel.Clicked(gtx) {
		f.setModel("")
	}
	var after layout.Widget
	switch {
	case marked:
		after = u.taskUsually(&f.resetModel, "model", u.taskUsualModelName(f, word))
	case lit == "":
		words := taskOwnWords(word)
		if def, _ := u.taskDefaultModel(f); def != "" {
			words = def + ", " + words
		}
		after = u.taskAfterWords("task-model-own", words)
	}
	return u.taskSwitch(gtx, f, taskFocusModel, &f.modelChip.tag, "Model", segs, marked, after)
}

func (f *taskField) taskUsualEffort() string {
	if f.kind == "" {
		return f.spaceEffort
	}
	return f.kind.EffortFor(f.spaceEffort)
}

func (u *UI) taskEffortSwitch(gtx layout.Context, f *taskField) layout.Dimensions {
	usual := f.taskUsualEffort()
	marked := f.effort != usual
	var segs []taskSeg
	for _, level := range u.opencodeEffortLevels(f, f.effortLevels()) {
		label := core.EffortName(level)
		if level == "" {
			label = "Auto"
		}
		segs = append(segs, taskSeg{id: "task-effort:" + cmp.Or(level, "default"), label: label, lit: f.effort == level, usual: level == usual,
			pick: func() { f.effort = level }})
	}
	for f.resetEffort.Clicked(gtx) {
		f.effort = usual
	}
	var after layout.Widget
	if marked {
		name := core.EffortName(usual)
		if usual == "" {
			name = "Auto"
		}
		after = u.taskUsually(&f.resetEffort, "effort", name)
	}
	return u.taskSwitch(gtx, f, taskFocusEffort, &f.effortTag, "Effort", segs, marked, after)
}

func (u *UI) stepSwitch(f *taskField, at taskFocus, delta int) {
	switch at {
	case taskFocusEffort:
		levels := u.opencodeEffortLevels(f, f.effortLevels())
		if next, ok := stepIn(levels, f.effort, delta); ok {
			f.effort = next
		}
	case taskFocusModel:
		if !u.taskModelSwitched(f) || f.modelOther {
			return
		}
		var ids []string
		for _, m := range f.taskModelSegIDs() {
			ids = append(ids, m.ID)
		}
		if next, ok := stepIn(ids, u.taskModelLit(f), delta); ok {
			u.pickModelSeg(f, next)
		}
	}
}

func (u *UI) taskBudgetWords(f *taskField) (words string, percent int) {
	switch f.budget {
	case "":
		l := u.budgetLimitsOf(f.space)
		if !l.hasAbove {
			return "No limit", 0
		}
		fig, unit := budgetFigure(l.above)
		if unit == "/wk" {
			unit = " a week"
		}
		return fig + unit, l.above.Percent
	case core.BudgetParamUnlimited:
		return "Unlimited", 0
	}
	n, _ := strconv.Atoi(f.budget)
	return f.budget + "% a week", n
}

func (u *UI) taskSandboxShown(f *taskField) core.SandboxType {
	if _, ok := u.taskPickedRemEnv(f); ok {
		return core.SandboxDocker
	}
	return f.sandbox
}

func (u *UI) taskSandboxWider(f *taskField, sp core.Space) bool {
	if _, ok := u.taskPickedRemEnv(f); ok {
		return false
	}
	return sandbox.LooserPick(sp.Sandbox, f.sandbox)
}

func (u *UI) taskSandboxPick(f *taskField, sp core.Space) *core.SandboxType {
	if _, ok := u.taskPickedRemEnv(f); ok || f.sandbox == sp.Sandbox.Type {
		return nil
	}
	t := f.sandbox
	return &t
}

func (u *UI) taskSandboxWhy(f *taskField, sp core.Space, t core.SandboxType) string {
	if h, ok := u.taskPickedRemEnv(f); ok {
		if t != core.SandboxDocker {
			return core.RemEnvSandboxWhy(h)
		}
		return ""
	}
	if can, why, _ := u.TypeState(t); !can {
		return why
	}
	word, name := u.taskPickedAgent(f, sp)
	if t != core.SandboxNone && !uiview.SandboxAgentSupported(word, t) {
		return "not for " + name + " yet (planned)"
	}
	return ""
}

const taskSandboxMenuWidth = 420

func taskSandboxLine(sp core.Space, t core.SandboxType, looser bool) string {
	switch t {
	case core.SandboxNone:
		if looser {
			return "Runs on your Mac as you. Later tabs here run in " + sp.Sandbox.Type.Name()
		}
		return "Runs on your Mac as you"
	case core.SandboxMac:
		return "Runs on your Mac, held to this worktree by macOS"
	case core.SandboxDocker:
		return "A container: only this worktree and what " + sp.Name + " lets in"
	case core.SandboxVM:
		return "A virtual machine: only this worktree and what " + sp.Name + " lets in"
	}
	return ""
}

func (u *UI) taskSandboxItems(f *taskField, sp core.Space) []menus.MenuItem {
	shown := u.taskSandboxShown(f)
	_, remote := u.taskPickedRemEnv(f)
	var near, looser []menus.MenuItem
	for _, t := range taskSandboxOrder(sp) {
		if !u.SandboxTypeOffered(t, sp.Sandbox.Type) {
			continue
		}
		wider := !remote && sandbox.LooserPick(sp.Sandbox, t)
		it := menus.MenuItem{Id: "task-sandbox:" + t.Key(), Label: t.Name(), TickSlot: true, Ticked: t == shown,
			Line: taskSandboxLine(sp, t, wider), Lead: u.taskSandboxLead(sp, t, wider, theme.TextDim)}
		if t == sp.Sandbox.Type {
			it.Hint = sp.Name + "'s own"
		}
		if why := u.taskSandboxWhy(f, sp, t); why != "" {
			it.Disabled, it.Line = true, uiview.UpperFirst(why)
		} else {
			pick := t
			it.Action = func() {
				f.sandbox = pick
				f.focus, f.focusNow = taskFocusSandbox, true
			}
		}
		if wider && !it.Disabled {
			looser = append(looser, it)
			continue
		}
		near = append(near, it)
	}
	if len(looser) == 0 {
		return near
	}
	caption := menus.MenuItem{Id: "task-sandbox-looser", Label: "Looser than " + sp.Name + "'s " + sp.Sandbox.Type.Name() + " · this agent's tab only",
		Disabled: true, Lead: func(gtx layout.Context) layout.Dimensions {
			return u.Caution(gtx, "task-sandbox-looser", kit.CautionSizeSmall)
		}}
	return append(append(near, menus.Separator(), caption), looser...)
}

func taskSandboxOrder(sp core.Space) []core.SandboxType {
	order := []core.SandboxType{sp.Sandbox.Type}
	for _, t := range core.SandboxTypes {
		if t != sp.Sandbox.Type {
			order = append(order, t)
		}
	}
	return order
}

func (u *UI) taskSandboxGlyph(t core.SandboxType, wider bool) func(layout.Context, color.NRGBA) layout.Dimensions {
	draw := inkOf(u.taskInk().shield)
	switch t {
	case core.SandboxNone:
		draw = shieldGlyph(true)
	case core.SandboxMac:
		draw = shieldGlyph(false)
	case core.SandboxVM:
		draw = inkOf(u.taskInk().vm)
	}
	if !wider {
		return draw
	}
	return func(gtx layout.Context, _ color.NRGBA) layout.Dimensions { return draw(gtx, theme.Caution) }
}

func (u *UI) taskSandboxLead(sp core.Space, t core.SandboxType, wider bool, ink color.NRGBA) layout.Widget {
	glyph := u.taskSandboxGlyph(t, wider)
	return func(gtx layout.Context) layout.Dimensions { return glyph(gtx, ink) }
}

func (u *UI) taskSandboxWiderLine(f *taskField, sp core.Space) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if f.cont != nil || !u.taskSandboxWider(f, sp) {
			return layout.Dimensions{}
		}
		word, _ := u.taskPickedAgent(f, sp)
		who, rest := uiview.SandboxPickSentence(word, sp.Name, sp.Sandbox.Type, f.sandbox)
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, kit.LabelledBox("task-sandbox-wider", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.onFirstLineCaps(gtx, theme.TextSizeNote, func(gtx layout.Context) layout.Dimensions {
						return u.Caution(gtx, "task-sandbox-wider", kit.CautionSizeSmall)
					})
				}),
				kit.Hspace(taskQuietInner),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					var words []layout.Widget
					whoWords := strings.Fields(who)
					restWords := strings.Fields(rest)
					if len(restWords) > 0 && strings.HasPrefix(restWords[0], ",") && len(whoWords) > 0 {
						whoWords[len(whoWords)-1] += ","
						restWords[0] = strings.TrimPrefix(restWords[0], ",")
					}
					for _, w := range whoWords {
						words = append(words, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, w).Layout)
					}
					for _, w := range restWords {
						if w != "" {
							words = append(words, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w).Layout)
						}
					}
					space := u.TextWidth(gtx, theme.FontUI, theme.TextSizeNote, " ")
					dims := uiview.FlowRow(gtx, unit.Dp(float32(space)/gtx.Metric.PxPerDp), 0, words...)
					defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
					semantic.LabelOp(who + rest).Add(gtx.Ops)
					return dims
				}),
			)
		}))
	}
}

func (u *UI) taskQuietLine(f *taskField, sp core.Space) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		word, name := u.taskPickedAgent(f, sp)
		var items []layout.Widget
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			tile := func(gtx layout.Context, _ color.NRGBA) layout.Dimensions {
				return kit.LabelledBox("task-space-tile:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
					return u.SpaceTileAt(gtx, sp.Name, theme.IconInline)
				})(gtx)
			}
			if f.taskSpaceFixed() {
				return u.taskQuietItem(gtx, &f.spaceChip, "task-space-fixed", "Space: "+sp.Name, tile, sp.Name, quietLook{fixed: true})
			}
			return f.spaceChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.taskQuietItem(gtx, &f.spaceChip, "task-space:"+sp.Name, "Space: "+sp.Name, tile, sp.Name, quietLook{})
			}, func() []menus.MenuItem { return u.taskSpaceItems(f) })
		})
		if u.taskPlaceShown(f) {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				place := u.taskPlaceName(f)
				icon := inkOf(u.taskInk().mac)
				if _, ok := u.taskPickedRemEnv(f); ok {
					icon = inkOf(u.taskInk().remote)
				}
				f.placeChip.menu.AtTicked = true
				return f.placeChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.taskQuietItem(gtx, &f.placeChip, "task-place:"+place, "Place: "+place, icon, place, quietLook{marked: f.remEnv != f.usualPlace})
				}, func() []menus.MenuItem { return u.taskPlaceItems(f, sp) })
			})
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			t := u.taskSandboxShown(f)
			id, desc := "task-sandbox:"+t.Key(), "Sandbox: "+t.Name()
			wider := u.taskSandboxWider(f, sp)
			glyph := u.taskSandboxGlyph(t, wider)
			if f.cont != nil {
				return u.taskQuietItem(gtx, &f.sandboxChip, "task-sandbox-fixed", desc, glyph, t.Name(), quietLook{fixed: true})
			}
			look := quietLook{marked: t != sp.Sandbox.Type && !wider}
			f.sandboxChip.menu.AtTicked = true
			return f.sandboxChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.taskQuietItem(gtx, &f.sandboxChip, id, desc, glyph, t.Name(), look)
			}, func() []menus.MenuItem { return u.taskSandboxItems(f, sp) })
		})
		agentLook := quietLook{fixed: f.cont != nil, marked: f.agent != "" || u.taskAccountPick(f) != ""}
		if acc := u.taskAccountChip(f); acc != "" {
			name += " · " + acc
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			if agentLook.fixed {
				return u.taskQuietItem(gtx, &f.agentChip, "task-agent-fixed", "Agent: "+name, inkOf(u.taskInk().agent), name, agentLook)
			}
			return f.agentChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.taskQuietItem(gtx, &f.agentChip, "task-agent:"+word, "Agent: "+name, inkOf(u.taskInk().agent), name, agentLook)
			}, func() []menus.MenuItem { return u.taskAgentItems(f, sp) })
		})
		if f.cont == nil {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				words, percent := u.taskBudgetWords(f)
				if u.taskBudgetWhy(f) != "" {
					return u.taskQuietItem(gtx, &f.budgetChip, "task-budget:off", "Budget: "+words, budgetPie(percent), words, quietLook{off: true})
				}
				id := "task-budget:" + cmp.Or(f.budget, "default")
				look := quietLook{marked: f.budget != "", wider: f.budget == core.BudgetParamUnlimited}
				return f.budgetChip.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.taskQuietItem(gtx, &f.budgetChip, id, "Budget: "+words, budgetPie(percent), words, look)
				}, func() []menus.MenuItem { return u.taskBudgetItems(f) })
			})
		}
		return uiview.FlowRowMiddle(gtx, taskQuietGap, theme.PadSmall, items...)
	}
}
