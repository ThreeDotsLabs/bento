package ui

import (
	"cmp"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	newWorktreeRow                   = "new-worktree"
	newWorktreeLetter       key.Name = "N"
	taskFieldWidth                   = 600
	taskFieldMinHeight               = 64
	taskFieldMaxHeight               = 180
	taskFieldBranchWidth             = 240
	taskFieldBaseWidth               = 150
	taskFieldBranchMinWidth          = 120
)

type taskFocus int

const (
	taskFocusText taskFocus = iota
	taskFocusBranch
	taskFocusBase
	taskFocusEffort
	taskFocusFiles
)

func (u *UI) taskFoci(f *taskField) []taskFocus {
	if f.cont == nil {
		if state, _ := u.taskBranch(f); state == branchExists {
			return []taskFocus{taskFocusText, taskFocusBranch, taskFocusEffort}
		}
		return []taskFocus{taskFocusText, taskFocusBranch, taskFocusBase, taskFocusEffort}
	}
	foci := []taskFocus{taskFocusText, taskFocusBranch, taskFocusEffort}
	if files, _ := u.continueFileList(f.cont); len(files) > 0 {
		foci = append(foci, taskFocusFiles)
	}
	return foci
}

type taskField struct {
	space               core.ID
	from                core.Worktree
	fromDefault         string
	base                combo
	baseDefault         string
	text                widget.Editor
	branch              widget.Editor
	named               string
	edited              bool
	taken, local        map[string]bool
	goTo                widget.Clickable
	effort, spaceEffort string
	effortMenu          menu
	effortTag           int
	start, open, clear  widget.Clickable
	fromRows            bool
	back                widget.Clickable
	focus               taskFocus
	focusNow            bool
	draft               string
	started             bool
	kind                core.AgentKind
	cont                *continueField
}

func (u *UI) newWorktreeEntry(sp core.Space, name string) switcherEntry {
	from := "main"
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].Branch != "" {
		from = sp.Worktrees[0].Branch
	}
	e := switcherEntry{id: newWorktreeRow, label: name + " in a New Worktree", detail: "from " + from + " · say what to do", letter: string(newWorktreeLetter)}
	if sp.NoGit {
		e.detail, e.off, e.dim = core.NeedsGit, true, true
	}
	return e
}

func (p *popupState) selectLetter(e key.Event) bool {
	if p.kind != popupNewTab || p.top != nil || p.task != nil || e.State != key.Press || e.Modifiers != 0 {
		return false
	}
	for i, en := range p.entries {
		if en.letter != "" && en.letter == string(e.Name) && en.pickable() {
			p.selected = i
			return true
		}
	}
	return false
}

func (u *UI) openTaskField(at newTabPlace, from *core.Worktree) {
	u.openPopup(popupState{kind: popupNewTab})
	if at.wt.ID != u.state.ActiveWorktreeID || at.card {
		u.popup.at = &at
	}
	u.enterTaskField(at, from)
}

func (u *UI) enterTaskField(at newTabPlace, from *core.Worktree) {
	sp := at.sp
	f := &taskField{space: sp.ID, draft: sp.TaskDraft}
	f.text.Submit = true
	f.branch.SingleLine, f.branch.Submit = true, true
	f.effortMenu.area.Activation = pointer.ButtonPrimary
	f.effortMenu.area.AbsolutePosition = true
	f.effortMenu.width = 260
	if from != nil {
		f.from = *from
	}
	f.taken, f.local = map[string]bool{}, map[string]bool{}
	for _, wt := range sp.Worktrees {
		f.taken[wt.Branch] = true
	}
	f.fromDefault = "main"
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].Branch != "" {
		f.fromDefault = sp.Worktrees[0].Branch
	}
	if u.repos != nil && sp.Path != "" {
		dir := expandHomeUI(u.home(), sp.Path)
		if def := u.repos.DefaultBranch(dir); def != "" {
			f.fromDefault = def
		}
		for _, b := range u.repos.LocalBranches(dir) {
			f.taken[b], f.local[b] = true, true
		}
	}
	f.base.ed.SingleLine, f.base.ed.Submit = true, true
	f.base.listWidth = 240
	if u.repos != nil && sp.Path != "" {
		f.base.options = u.repos.Branches(expandHomeUI(u.home(), sp.Path))
	}
	f.baseDefault = "origin/" + f.fromDefault
	if f.from.ID != "" {
		f.base.setText(f.from.Branch)
	} else {
		f.base.setText(f.baseDefault)
	}
	cfg := u.spaceConfigOf(sp, u.now).Agent
	f.kind = u.state.AgentTypeOf(cfg.Command)
	f.spaceEffort = f.kind.EffortFor(cfg.Effort)
	f.effort = f.spaceEffort
	f.text.SetText(sp.TaskDraft)
	f.text.SetCaret(f.text.Len(), f.text.Len())
	f.followRule()
	f.focusNow = true
	u.popup.task = f
}

func (f *taskField) followRule() {
	if f.branch.Text() != f.named {
		f.edited = true
	}
	if f.edited {
		return
	}
	prefix := ""
	if f.cont != nil && f.cont.sub && f.cont.from.Branch != "" {
		prefix = f.cont.from.Branch + "-"
	}
	name := prefix + core.BranchFromTask(f.text.Text(), func(b string) bool { return f.taken[prefix+b] })
	f.named = name
	if f.branch.Text() != name {
		f.branch.SetText(name)
		f.branch.SetCaret(f.branch.Len(), f.branch.Len())
	}
}

const branchNeedsName = "The branch needs a name."

func (f *taskField) branchProblem() string {
	b := strings.TrimSpace(f.branch.Text())
	switch {
	case b == "":
		return branchNeedsName
	case strings.ContainsAny(b, " ~^:?*[\\") || strings.Contains(b, ".."):
		return "A branch name can't have spaces or any of ~ ^ : ? * [ \\ .."
	case f.cont != nil && f.taken[b]:
		return "A branch " + b + " is there already: give the new one another name."
	}
	return ""
}

type branchName int

const (
	branchNew branchName = iota
	branchEmpty
	branchOpen
	branchRemoving
	branchCreating
	branchExists
)

func (u *UI) taskBranch(f *taskField) (branchName, core.Worktree) {
	b := strings.TrimSpace(f.branch.Text())
	if b == "" {
		return branchEmpty, core.Worktree{}
	}
	if sp, ok := u.state.Space(f.space); ok {
		for _, wt := range sp.Worktrees {
			switch {
			case wt.Branch != b:
			case wt.Removing:
				return branchRemoving, wt
			default:
				return branchOpen, wt
			}
		}
	}
	if _, running := u.state.RunningCreate(f.space, b); running {
		return branchCreating, core.Worktree{}
	}
	if f.local[b] {
		return branchExists, core.Worktree{}
	}
	return branchNew, core.Worktree{}
}

func (u *UI) taskBranchNote(f *taskField) (note string, block, goTo bool) {
	if f.cont != nil {
		return "", false, false
	}
	state, _ := u.taskBranch(f)
	b := strings.TrimSpace(f.branch.Text())
	switch state {
	case branchOpen:
		return "A worktree for " + b + " is open already.", true, true
	case branchRemoving:
		return "The worktree for " + b + " is being removed.", true, false
	case branchCreating:
		return "A worktree for " + b + " is being created.", true, false
	case branchExists:
		return "This branch exists. Its worktree checks it out as it is.", false, false
	}
	return "", false, false
}

func (f *taskField) baseProblem() string {
	if f.cont != nil {
		return ""
	}
	b := strings.TrimSpace(f.base.ed.Text())
	switch {
	case b == "":
		return "Say where it starts from."
	case b == f.baseDefault, f.from.ID != "" && b == f.from.Branch:
		return ""
	case len(f.base.options) > 0 && !slices.Contains(f.base.options, b):
		return "There is no branch " + b + " to start from."
	}
	return ""
}

func (f *taskField) closeBaseList() bool {
	shown := f.base.open && len(f.base.shown) > 0
	f.base.open = false
	return shown
}

func (u *UI) taskProblem(f *taskField) string {
	if p := f.branchProblem(); p != "" {
		return p
	}
	if note, block, _ := u.taskBranchNote(f); block {
		return note
	}
	if state, _ := u.taskBranch(f); state == branchExists {
		return ""
	}
	return f.baseProblem()
}

func (u *UI) keepTaskDraft(f *taskField) {
	if f.cont != nil {
		u.keepContinueDraft(f)
		return
	}
	if f.started {
		return
	}
	if text := f.text.Text(); strings.TrimSpace(text) != strings.TrimSpace(f.draft) {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space, Text: text})
	}
}

func (u *UI) startTask(f *taskField, open bool) {
	if f.cont != nil {
		u.startContinue(f, open)
		return
	}
	if u.taskProblem(f) != "" {
		return
	}
	text := strings.TrimSpace(f.text.Text())
	branch := strings.TrimSpace(f.branch.Text())
	cmd := core.NewWorktree{SpaceID: f.space, Branch: branch, Prompt: text, Background: !open && text != ""}
	cmd.Unnamed = text == "" && branch == f.named
	if f.effort != f.spaceEffort {
		cmd.Effort = f.effort
	}
	state, _ := u.taskBranch(f)
	switch base := strings.TrimSpace(f.base.ed.Text()); {
	case state == branchExists:
		cmd.Existing = true
	case f.from.ID != "" && base == f.from.Branch:
		cmd.Base, cmd.Parent = base, f.from.ID
	case base == f.baseDefault:
		cmd.FromDefault = true
	default:
		cmd.Base = base
	}
	f.started = true
	if f.draft != "" {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space})
	}
	u.closePopup()
	if !cmd.Background && u.overviewOpen() {
		u.overview.expectWorktree(u, f.space, branch)
	}
	u.sink.Push(cmd)
}

func (f *taskField) contPane() core.ID {
	if f.cont == nil {
		return ""
	}
	return f.cont.pane
}

func (f *taskField) taskTarget(at taskFocus) event.Tag {
	switch at {
	case taskFocusBranch:
		return &f.branch
	case taskFocusBase:
		return &f.base.ed
	case taskFocusEffort:
		return &f.effortTag
	case taskFocusFiles:
		if f.cont != nil {
			return &f.cont.tag
		}
	}
	return &f.text
}

func (f *taskField) stepEffort(delta int) {
	levels := f.effortLevels()
	i := slices.Index(levels, f.effort)
	f.effort = levels[min(max(i+delta, 0), len(levels)-1)]
}

func (f *taskField) effortLevels() []string {
	levels := f.kind.EffortLevels()
	if f.spaceEffort != "" {
		return levels
	}
	return append([]string{""}, levels...)
}

func (u *UI) taskKeys(gtx layout.Context, f *taskField) bool {
	if f.cont == nil && f.base.update(gtx) {
		u.startTask(f, false)
		return u.popup.task != f
	}
	foci := u.taskFoci(f)
	for i, at := range foci {
		tag := f.taskTarget(at)
		filters := []event.Filter{
			key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameReturn, Required: key.ModShortcut},
			key.Filter{Focus: tag, Name: key.NameEscape},
		}
		if at == taskFocusEffort || at == taskFocusFiles {
			filters = append(filters,
				key.FocusFilter{Target: tag},
				key.Filter{Focus: tag, Name: key.NameReturn},
				key.Filter{Focus: tag, Name: key.NameUpArrow},
				key.Filter{Focus: tag, Name: key.NameDownArrow},
			)
		}
		if at == taskFocusFiles {
			filters = append(filters, key.Filter{Focus: tag, Name: key.NameSpace})
		}
		for {
			ev, ok := gtx.Event(filters...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			switch {
			case e.Name == key.NameEscape:
				if f.closeBaseList() {
					continue
				}
				if !u.leaveTaskField() {
					u.dismissPopup()
				}
				return true
			case e.Name == key.NameReturn && e.Modifiers.Contain(key.ModShortcut):
				u.startTask(f, true)
				return u.popup.task != f
			case e.Name == key.NameReturn:
				u.startTask(f, false)
				return u.popup.task != f
			case e.Name == key.NameTab:
				step := 1
				if e.Modifiers.Contain(key.ModShift) {
					step = len(foci) - 1
				}
				f.focus, f.focusNow = foci[(i+step)%len(foci)], true
			case at == taskFocusFiles:
				u.continueKey(f.cont, e)
			case e.Name == key.NameUpArrow:
				f.stepEffort(+1)
			case e.Name == key.NameDownArrow:
				f.stepEffort(-1)
			}
		}
	}
	for _, ed := range []*widget.Editor{&f.text, &f.branch} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				u.startTask(f, false)
				return u.popup.task != f
			}
		}
	}
	switch {
	case f.back.Clicked(gtx):
		return u.leaveTaskField()
	case f.goTo.Clicked(gtx):
		if state, wt := u.taskBranch(f); state == branchOpen {
			u.closePopup()
			u.sink.Push(core.OpenWorktree{ID: wt.ID})
			u.spacesSelWorktree, u.spacesSelFile = true, ""
			return true
		}
	case f.start.Clicked(gtx):
		u.startTask(f, false)
		return u.popup.task != f
	case f.open.Clicked(gtx):
		u.startTask(f, true)
		return u.popup.task != f
	case f.clear.Clicked(gtx):
		f.text.SetText("")
		f.focus, f.focusNow = taskFocusText, true
		if f.draft != "" {
			u.sink.Push(core.SetTaskDraft{SpaceID: f.space})
			f.draft = ""
		}
	}
	return false
}

func (p *popupState) taskHasRows() bool {
	return p.kind == popupNewTab && p.task != nil && p.task.fromRows
}

func (u *UI) leaveTaskField() bool {
	p := &u.popup
	if !p.taskHasRows() {
		return false
	}
	u.keepTaskDraft(p.task)
	p.task, p.focused = nil, false
	p.level.start(-1)
	return true
}

func (u *UI) layoutTaskField(gtx layout.Context) {
	p := &u.popup
	f := p.task
	if u.taskKeys(gtx, f) {
		return
	}
	at := u.newTabAt()
	sp, ok := u.state.Space(f.space)
	if _, _, _, here := u.state.Pane(f.contPane()); !ok || f.cont != nil && !here {
		u.closePopup()
		return
	}
	if f.focusNow {
		f.focusNow = false
		gtx.Execute(key.FocusCmd{Tag: f.taskTarget(f.focus)})
		if f.focus == taskFocusBranch {
			f.branch.SetCaret(f.branch.Len(), f.branch.Len())
		}
	}
	f.followRule()
	word, name := u.spaceAgent(sp)
	empty := strings.TrimSpace(f.text.Text()) == ""
	problem, problemRed := u.taskProblem(f), true
	goTo := false
	if note, block, link := u.taskBranchNote(f); note != "" && (problem == "" || problem == note) {
		problem, problemRed, goTo = note, block, link
	}
	hint, width := "What should "+word+" do?", taskFieldWidth

	what, place := name+" in a new worktree", sp.Name
	switch {
	case f.cont != nil:
		word, what, place = f.cont.agent, "Continue in a new worktree", f.cont.tab
		hint, width = "What should the copy do there?", continueFieldWidth
		problem, problemRed = u.continueProblem(f)
	case f.from.ID != "":
		place = sp.Name + " / " + f.from.DisplayName()
	}
	stops := problem
	if f.cont == nil {
		stops = u.taskProblem(f)
	}
	crumb, back := "", p.taskHasRows()
	title := place + " › " + what
	switch {
	case back && at.card:
		crumb, title = sp.Name+" / "+at.wt.DisplayName(), "› "+what
	case back:
		crumb, title = "‹ New tab", "› "+what+" · "+place
	}
	escWords := "Esc keeps your words"
	if back {
		escWords = "Esc goes back, keeps your words"
	}
	keys := "⇧Return new line · Tab branch, effort"
	if slices.Contains(u.taskFoci(f), taskFocusFiles) {
		keys += ", files"
	}
	u.overlay(gtx, layout.N, 120, width, "popup:newtab", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		defer u.pushed(gtx, &p.level)()
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !back {
								return layout.Dimensions{}
							}
							return u.quietLink(gtx, &f.back, "task-back", crumb)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !back {
								return layout.Dimensions{}
							}
							return layout.Spacer{Width: theme.PadSmall}.Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title)
							l.MaxLines = 1
							return labelledBox("task-title", l.Layout)(gtx)
						}),
						hspace(theme.Pad),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, escWords).Layout),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if gtx.Source.Focused(&f.text) {
						border = theme.Accent
					}
					gtx.Constraints.Min.Y = gtx.Dp(taskFieldMinHeight)
					gtx.Constraints.Max.Y = gtx.Dp(taskFieldMaxHeight)
					return u.box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						es := u.editor(&f.text, hint)
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
							layout.Flexed(1, u.area("field:task", es.Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if strings.TrimSpace(f.text.Text()) == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.link(gtx, &f.clear, "task-clear", "Clear")
								})
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 2}.Layout(gtx, u.taskBranchLine(f))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 4, Bottom: 2}.Layout(gtx, u.taskAgentLine(f, sp, word))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if f.cont == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 14, Right: 14, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueFieldFiles(gtx, f) }),
						vspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueAdds(gtx, f) }),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if problem == "" {
					return layout.Dimensions{}
				}
				ink, id := theme.Danger, "task-problem:red"
				if !problemRed || problem == branchNeedsName && gtx.Source.Focused(&f.branch) {
					ink, id = theme.TextDim, "task-problem:dim"
				}
				l := u.label(theme.FontUI, theme.TextSizeSmall, ink, problem)
				l.MaxLines = 2
				return layout.Inset{Left: 14, Right: 14, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(labelledBox(id, l.Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !goTo {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &f.goTo, "task-go-to", "Go to It")
							})
						}),
					)
				})
			}),
			vspace(8),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys).Layout),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if empty && f.cont == nil {
								return u.taskButton(gtx, &f.start, "btn:task-open-claude", "Open "+word, "↩", true, stops)
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.taskButton(gtx, &f.open, "btn:task-open", "Start and Open", submitHint, false, stops)
								}),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.taskButton(gtx, &f.start, "btn:task-start", "Start in Background", "↩", true, stops)
								}),
							)
						}),
					)
				})
			}),
		)
	})
}

func (u *UI) taskButton(gtx layout.Context, c *widget.Clickable, id, label, chord string, primary bool, why string) layout.Dimensions {
	if why != "" {
		return u.disabledButton(gtx, id, label, why)
	}
	return u.chordButton(gtx, c, id, label, chord, primary)
}

func (u *UI) taskBranchLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		from, picks := "", f.cont == nil
		switch state, _ := u.taskBranch(f); {
		case f.cont != nil:
			from = "· " + f.cont.fromWords()
		case state == branchExists:
			from, picks = "· checks out "+strings.TrimSpace(f.branch.Text())+" as it is", false
		default:
			from = u.baseNote(f)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.branch, theme.IconInline, theme.TextDim)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldBranchWidth))
				focused := gtx.Source.Focused(&f.branch)
				return u.area("field:task-branch", func(gtx layout.Context) layout.Dimensions {
					draw := func(gtx layout.Context) layout.Dimensions {
						es := u.editor(&f.branch, "branch")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
						return es.Layout(gtx)
					}
					border := theme.BorderLight
					if focused {
						border = theme.Accent
					}
					gtx.Constraints.Min.X = min(gtx.Dp(taskFieldBranchMinWidth), gtx.Constraints.Max.X)
					return u.boxPadded(gtx, border, theme.Bg, 2, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 3, Right: 3}.Layout(gtx, draw)
					})
				})(gtx)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !picks {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "from").Layout),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldBaseWidth))
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return u.comboSmall("task-base", &f.base, f.baseDefault)(gtx)
					}),
					hspace(theme.PadSmall),
				)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, from)
				l.MaxLines = 1
				return labelledBox("task-from", l.Layout)(gtx)
			}),
		)
	}
}

func (u *UI) baseNote(f *taskField) string {
	switch base := strings.TrimSpace(f.base.ed.Text()); {
	case base == f.baseDefault:
		if local := u.originLocal(f.space); local != "" {
			return local + ": from local " + f.fromDefault
		}
		return "fetched as it starts"
	case f.from.ID != "" && base == f.from.Branch:
		return u.fromHereNote(f.from)
	}
	return "at its last commit"
}

func (u *UI) originLocal(space core.ID) string {
	sp, ok := u.state.Space(space)
	if !ok || len(sp.Worktrees) == 0 {
		return ""
	}
	fr, _ := u.freshnessOf(sp.Worktrees[0].ID)
	return fr.Local
}

func (u *UI) fromHereNote(wt core.Worktree) string {
	words := "at its last commit"
	if fr, ok := u.freshnessOf(wt.ID); ok && fr.Ahead > 0 {
		words = "on top of its " + plural(fr.Ahead, "commit", "commits")
	}
	if u.dirty != nil {
		if d, ok := u.dirty.Dirty(wt.ID); ok && d.Known && d.Files > 0 {
			words += " · its " + plural(d.Files, "uncommitted file stays", "uncommitted files stay") + " there"
		}
	}
	return words
}

func (u *UI) taskAgentLine(f *taskField, sp core.Space, word string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		where := "no sandbox"
		if sp.Sandbox.On() {
			where = sp.Sandbox.Type.Name()
		}
		note, ink := "", theme.TextFaint
		switch {
		case f.cont != nil:
			note, ink = "· a copy, with this conversation · "+word+" here stays", theme.Text
		case f.effort == f.spaceEffort && f.spaceEffort != "":
			note = "the space's default"
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(labelledBox("task-agent", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, word+" · "+where+" ·").Layout)),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.effortMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.taskEffortChip(gtx, f)
				}, u.taskEffortItems(f))
			}),
			hspace(theme.PadSmall),
			layout.Rigid(labelledBox("task-agent-note", u.label(theme.FontUI, theme.TextSizeSmall, ink, note).Layout)),
		)
	}
}

func (u *UI) taskEffortChip(gtx layout.Context, f *taskField) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(&f.effortTag) {
		border = theme.Accent
	}
	return areaWith(gtx, &f.effortTag, "task-effort:"+f.effort, func(gtx layout.Context) layout.Dimensions {
		return u.boxPadded(gtx, border, theme.Bg, 3, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Inset{Left: 4, Right: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Effort: "+core.EffortName(f.effort)).Layout),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
					}),
				)
			})
		})
	})
}

func (u *UI) taskEffortItems(f *taskField) []menuItem {
	var items []menuItem
	for _, level := range f.effortLevels() {
		hint := ""
		if level == f.spaceEffort && level != "" {
			hint = "the space's default"
			if f.cont != nil {
				hint = "as " + f.cont.agent + " here"
			}
		}
		items = append(items, menuItem{id: "task-effort:" + cmp.Or(level, "default"), label: core.EffortName(level), hint: hint, ticked: f.effort == level, tickSlot: true, action: func() { f.effort = level }})
	}
	return items
}

func (u *UI) newWorktreeFromHereItem(sp core.Space, wt core.Worktree) menuItem {
	_, name := u.spaceAgent(sp)
	item := menuItem{id: "new-worktree-task-from", label: name + " in a New Worktree from Here…", action: func() {
		u.openTaskField(newTabPlace{sp: sp, wt: wt}, &wt)
	}}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		item.disabled, item.hint, item.action = true, "no branch checked out", nil
	}
	return item
}
