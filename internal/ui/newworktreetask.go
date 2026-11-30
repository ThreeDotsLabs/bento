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

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const (
	newWorktreeRow                   = "new-worktree"
	newWorktreeLetter       key.Name = "N"
	taskFieldWidth                   = 760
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
	taskFocusSpace
	taskFocusAgent
	taskFocusModel
	taskFocusBudget
)

func (u *UI) taskFoci(f *taskField) []taskFocus {
	if f.cont == nil {
		foci := []taskFocus{taskFocusText, taskFocusBranch}
		if state, _ := u.taskBranch(f); state != branchExists {
			foci = append(foci, taskFocusBase)
		}
		if !f.taskSpaceFixed() {
			foci = append(foci, taskFocusSpace)
		}
		foci = append(foci, taskFocusAgent)
		if _, ok := f.taskModels(); ok {
			foci = append(foci, taskFocusModel)
		}
		foci = append(foci, taskFocusEffort)
		if u.taskBudgetWhy(f) == "" {
			foci = append(foci, taskFocusBudget)
		}
		return foci
	}
	foci := []taskFocus{taskFocusText, taskFocusBranch, taskFocusEffort}
	if files, _ := u.continueFileList(f.cont); len(files) > 0 {
		foci = append(foci, taskFocusFiles)
	}
	return foci
}

type taskField struct {
	space                                       core.ID
	from                                        core.Worktree
	fromDefault                                 string
	base                                        kit.Combo
	baseDefault                                 string
	text                                        widget.Editor
	branch                                      widget.Editor
	images                                      taskImages
	named                                       string
	edited                                      bool
	taken, local                                map[string]bool
	goTo                                        widget.Clickable
	signIn                                      widget.Clickable
	effort, spaceEffort                         string
	effortMenu                                  menus.Menu
	effortTag                                   int
	agent, model                                string
	modelOther                                  bool
	modelEd                                     widget.Editor
	budget                                      string
	spaceChip, agentChip, modelChip, budgetChip taskChip
	close                                       widget.Clickable
	start, open, clear                          widget.Clickable
	fromRows                                    bool
	back                                        widget.Clickable
	focus                                       taskFocus
	focusNow                                    bool
	draft                                       string
	started                                     bool
	kind                                        core.AgentKind
	cont                                        *continueField
	handOver                                    *core.HandOverRow
}

func (u *UI) newWorktreeEntry(sp core.Space, name string) uiview.SwitcherEntry {
	from := "main"
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].Branch != "" {
		from = sp.Worktrees[0].Branch
	}
	e := uiview.SwitcherEntry{Id: newWorktreeRow, Label: name + " in a New Worktree", Detail: "from " + from + " · say what to do", Letter: string(newWorktreeLetter)}
	if sp.NoGit {
		e.Detail, e.Off, e.Dim = core.NeedsGit, true, true
	}
	return e
}

func (p *popupState) selectLetter(e key.Event) bool {
	if p.Kind != uiview.PopupNewTab || p.top != nil || p.task != nil || e.State != key.Press || e.Modifiers != 0 {
		return false
	}
	for i, en := range p.Entries {
		if en.Letter != "" && en.Letter == string(e.Name) && en.Pickable() {
			p.Selected = i
			return true
		}
	}
	return false
}

func (u *UI) openTaskField(at windowview.NewTabPlace, from *core.Worktree) {
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNewTab}})
	if at.Wt.ID != u.state.ActiveWorktreeID || at.Card {
		u.popup.at = &at
	}
	u.enterTaskField(at, from)
}

func (u *UI) enterTaskField(at windowview.NewTabPlace, from *core.Worktree) {
	sp := at.Sp
	f := &taskField{space: sp.ID, draft: sp.TaskDraft}
	f.text.Submit = true
	f.branch.SingleLine, f.branch.Submit = true, true
	f.modelEd.SingleLine, f.modelEd.Submit = true, true
	f.effortMenu.Area.Activation = pointer.ButtonPrimary
	f.effortMenu.Area.AbsolutePosition = true
	f.effortMenu.Width = 260
	f.spaceChip.init(260)
	f.agentChip.init(440)
	f.modelChip.init(300)
	f.budgetChip.init(220)
	if from != nil {
		f.from = *from
	}
	f.base.Ed.SingleLine, f.base.Ed.Submit = true, true
	f.base.ListWidth = 240
	u.loadTaskSpace(f, sp)
	f.text.SetText(sp.TaskDraft)
	f.images.reset(sp.TaskDraftImages)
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
	b := strings.TrimSpace(f.base.Ed.Text())
	switch {
	case b == "":
		return "Say where it starts from."
	case b == f.baseDefault, f.from.ID != "" && b == f.from.Branch:
		return ""
	case len(f.base.Options) > 0 && !slices.Contains(f.base.Options, b):
		return "There is no branch " + b + " to start from."
	}
	return ""
}

func (f *taskField) closeBaseList() bool {
	shown := f.base.Open && len(f.base.Shown) > 0
	f.base.Open = false
	return shown
}

func (u *UI) taskProblem(f *taskField) string {
	if p := f.branchProblem(); p != "" {
		return p
	}
	if note, block, _ := u.taskBranchNote(f); block {
		return note
	}
	if p := f.taskModelProblem(); p != "" {
		return p
	}
	if _, why := u.taskSignInProblem(f); why != "" {
		return SignInRefusedWhy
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
	if text := f.text.Text(); strings.TrimSpace(text) != strings.TrimSpace(f.draft) || len(f.images.images) > 0 {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space, Text: text, Images: f.images.images})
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
	cmd := core.NewWorktree{SpaceID: f.space, Branch: branch, Prompt: text, Images: f.images.images, Background: !open && text != ""}
	cmd.Unnamed = text == "" && branch == f.named
	if f.effort != f.spaceEffort || f.agent != "" {
		cmd.Effort = f.effort
	}
	cmd.Agent, cmd.Model = f.agent, f.taskModel()
	cmd.Budget, cmd.Unlimited = core.StartBudgetOf(u.taskBudget(f))
	state, _ := u.taskBranch(f)
	switch base := strings.TrimSpace(f.base.Ed.Text()); {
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
	u.CountUse(func(c *reportpb.Usage) { c.Worktrees.CreatedFrom.NewWorktreeSheet++ })
	if f.draft != "" {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space})
	}
	u.ClosePopup()
	if f.handOver != nil {
		u.sink.Push(*f.handOver)
	}
	switch {
	case cmd.Background:
	case u.OverviewOpen():
		u.Overview.ExpectWorktree(&u.WindowView, f.space, branch)
	default:
		u.focusArea = uiview.AreaPane
	}
	u.sink.Push(cmd)
	u.keepTaskModel(f)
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
		return &f.base.Ed
	case taskFocusEffort:
		return &f.effortTag
	case taskFocusModel:
		if f.modelOther {
			return &f.modelEd
		}
		return &f.modelChip.tag
	case taskFocusSpace, taskFocusAgent, taskFocusBudget:
		return &f.taskChipOf(at).tag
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
	if f.spaceEffort != "" && f.agent == "" {
		return levels
	}
	return append([]string{""}, levels...)
}

func (u *UI) taskKeys(gtx layout.Context, f *taskField) bool {
	u.taskPasteKeys(gtx, f)
	if f.cont == nil && f.base.Update(gtx) {
		u.startTask(f, false)
		return u.popup.task != f
	}
	sp, _ := u.state.Space(f.space)
	foci := u.taskFoci(f)
	for i, at := range foci {
		tag := f.taskTarget(at)
		filters := []event.Filter{
			key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameReturn, Required: keymap.Shortcut()},
			key.Filter{Focus: tag, Name: key.NameEscape},
		}
		chip := at == taskFocusEffort || at == taskFocusSpace || at == taskFocusAgent || at == taskFocusBudget || at == taskFocusModel && !f.modelOther
		if chip || at == taskFocusFiles {
			filters = append(filters,
				key.FocusFilter{Target: tag},
				key.Filter{Focus: tag, Name: key.NameReturn},
				key.Filter{Focus: tag, Name: key.NameUpArrow},
				key.Filter{Focus: tag, Name: key.NameDownArrow},
				key.Filter{Focus: tag, Name: key.NameSpace},
			)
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
			case e.Name == key.NameReturn && e.Modifiers.Contain(keymap.Shortcut()):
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
			case chip:
				u.taskChipKey(gtx, f, sp, at, e)
			}
		}
	}
	for _, ed := range []*widget.Editor{&f.text, &f.branch, &f.modelEd} {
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
	case f.close.Clicked(gtx):
		u.dismissPopup()
		return true
	case f.back.Clicked(gtx):
		return u.leaveTaskField()
	case f.signIn.Clicked(gtx):
		if acc, ok := u.taskAccount(f); ok {
			u.sink.Push(core.SignInAgain{AccountID: acc.ID})
		}
	case f.goTo.Clicked(gtx):
		if state, wt := u.taskBranch(f); state == branchOpen {
			u.ClosePopup()
			u.sink.Push(core.OpenWorktree{ID: wt.ID})
			u.SpacesSelWorktree, u.SpacesSelFile = true, ""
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
		f.images.reset(nil)
		f.focus, f.focusNow = taskFocusText, true
		if f.draft != "" {
			u.sink.Push(core.SetTaskDraft{SpaceID: f.space})
			f.draft = ""
		}
	}
	return false
}

func (p *popupState) taskHasRows() bool {
	return p.Kind == uiview.PopupNewTab && p.task != nil && p.task.fromRows
}

func (u *UI) leaveTaskField() bool {
	p := &u.popup
	if !p.taskHasRows() {
		return false
	}
	u.keepTaskDraft(p.task)
	p.task, p.Focused = nil, false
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
		u.ClosePopup()
		return
	}
	if f.focusNow {
		f.focusNow = false
		gtx.Execute(key.FocusCmd{Tag: f.taskTarget(f.focus)})
		if f.focus == taskFocusBranch {
			f.branch.SetCaret(f.branch.Len(), f.branch.Len())
		}
	} else if f.modelOther && strings.TrimSpace(f.modelEd.Text()) == "" && !gtx.Focused(&f.modelEd) {
		f.setModel("")
	}
	f.followRule()
	word, name := u.taskPickedAgent(f, sp)
	empty := strings.TrimSpace(f.text.Text()) == ""
	problem, problemRed := u.taskProblem(f), true
	goTo := false
	if note, block, link := u.taskBranchNote(f); note != "" && (problem == "" || problem == note) {
		problem, problemRed, goTo = note, block, link
	}
	hint, width := "What should "+word+" do?", taskFieldWidth

	title, place := name+" in a new worktree", ""
	if f.cont != nil {
		word, title, place = f.cont.agent, "Continue in a new worktree", f.cont.tab
		hint, width = "What should the copy do there?", continueFieldWidth
		problem, problemRed = u.continueProblem(f)
	}
	stops := problem
	if f.cont == nil {
		stops = u.taskProblem(f)
	}
	crumb, back := "", p.taskHasRows()
	switch {
	case back && at.Card:
		crumb = sp.Name + " / " + at.Wt.DisplayName()
	case back:
		crumb = "‹ New tab"
	}
	keys := keymap.Spell("Esc keeps your words · ⇧Return new line · ⌘V images")
	if back {
		keys = keymap.Spell("Esc goes back, keeps your words · ⇧Return new line · ⌘V images")
	}
	u.OverlayRounded(gtx, layout.N, 120, width, asksheet.Radius, "popup:newtab", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		defer u.pushed(gtx, &p.level)()
		return asksheet.Pad(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskHead(gtx, f, crumb, title, place)
				}),
				kit.Vspace(asksheet.Gap),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if gtx.Source.Focused(&f.text) && !u.look.Focus {
						border = theme.Accent
					}
					gtx.Constraints.Min.Y = gtx.Dp(taskFieldMinHeight)
					gtx.Constraints.Max.Y = gtx.Dp(taskFieldMaxHeight)
					return kit.LabelledBox("field:task-box", func(gtx layout.Context) layout.Dimensions {
						return u.Box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							es := u.Editor(&f.text, hint)
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = u.promptFont(gtx), u.TerminalFontSize(), theme.Text, theme.TextFaint, theme.TextSelection
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Label(es.Font, es.TextSize, theme.TextFaint, "❯").Layout)
								}),
								layout.Flexed(1, u.Area("field:task", func(gtx layout.Context) layout.Dimensions { return u.taskWords(gtx, f, es.Layout) })),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if strings.TrimSpace(f.text.Text()) == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, &f.clear, "task-clear", "Clear")
									})
								}),
							)
						})
					})(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.images.problem == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.images.problem)
					l.MaxLines = 2
					return layout.Inset{Left: 2, Top: 4}.Layout(gtx, kit.LabelledBox("task-image-problem", l.Layout))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 2, Top: 10}.Layout(gtx, u.taskBranchLine(f))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					line := u.taskAgentLine(f, sp, word)
					if f.cont == nil {
						line = u.taskPicksLine(f, sp)
					}
					return layout.Inset{Left: 2, Top: 6}.Layout(gtx, line)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 2}.Layout(gtx, u.taskModelWhyLine(f, name))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 2}.Layout(gtx, u.taskBudgetWhyLine(f))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 2}.Layout(gtx, u.taskAccountLine(f))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.cont == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 2, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueFieldFiles(gtx, f) }),
							kit.Vspace(10),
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
					l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, problem)
					l.MaxLines = 2
					return layout.Inset{Left: 2, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(kit.LabelledBox(id, l.Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !goTo {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &f.goTo, "task-go-to", "Go to It")
								})
							}),
						)
					})
				}),
				kit.Vspace(asksheet.Gap),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskFoot(gtx, f, keys, word, empty, stops)
				}),
			)
		})
	})
}

func (u *UI) taskHead(gtx layout.Context, f *taskField, crumb, title, place string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if crumb == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, &f.back, "task-back", crumb)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title)
					l.MaxLines = 1
					return kit.LabelledBox("task-title", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if place == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, place)
					l.MaxLines = 1
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("task-place", l.Layout))
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &f.close, "task-close", u.icons.Close, false, 22)
			})
		}),
	)
}

func (u *UI) taskFoot(gtx layout.Context, f *taskField, keys, word string, empty bool, stops string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys)
			l.MaxLines = 1
			return kit.LabelledBox("task-keys", l.Layout)(gtx)
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if empty && f.cont == nil {
				return u.taskButton(gtx, &f.start, "btn:task-open-claude", "Open "+word, "↩", true, stops)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskButton(gtx, &f.open, "btn:task-open", "Start and Open", uiview.SubmitHint(), false, stops)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskButton(gtx, &f.start, "btn:task-start", "Start in Background", "↩", true, stops)
				}),
			)
		}),
	)
}

func (u *UI) taskButton(gtx layout.Context, c *widget.Clickable, id, label, chord string, primary bool, why string) layout.Dimensions {
	if why != "" {
		return u.DisabledButton(gtx, id, label, why)
	}
	kind := kit.ButtonPlain
	if primary {
		kind = kit.ButtonPrimary
	}
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, chordContent(u, label, chord, kind))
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
				return kit.SmallIconColour(gtx, u.icons.Branch, theme.IconInline, theme.TextDim)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldBranchWidth))
				focused := gtx.Source.Focused(&f.branch)
				return u.Area("field:task-branch", func(gtx layout.Context) layout.Dimensions {
					draw := func(gtx layout.Context) layout.Dimensions {
						es := u.Editor(&f.branch, "branch")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextFaint, theme.TextSelection
						return es.Layout(gtx)
					}
					border := theme.BorderLight
					if focused {
						border = theme.Accent
					}
					gtx.Constraints.Min.X = min(gtx.Dp(taskFieldBranchMinWidth), gtx.Constraints.Max.X)
					return u.BoxPadded(gtx, border, theme.Bg, 2, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 3, Right: 3}.Layout(gtx, draw)
					})
				})(gtx)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !picks {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "from").Layout),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldBaseWidth))
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return u.comboSmall("task-base", &f.base, f.baseDefault)(gtx)
					}),
					kit.Hspace(theme.PadSmall),
				)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, from)
				l.MaxLines = 1
				return kit.LabelledBox("task-from", l.Layout)(gtx)
			}),
		)
	}
}

func (u *UI) baseNote(f *taskField) string {
	switch base := strings.TrimSpace(f.base.Ed.Text()); {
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
	fr, _ := u.FreshnessOf(sp.Worktrees[0].ID)
	return fr.Local
}

func (u *UI) fromHereNote(wt core.Worktree) string {
	words := "at its last commit"
	if fr, ok := u.FreshnessOf(wt.ID); ok && fr.Ahead > 0 {
		words = "on top of its " + kit.Plural(fr.Ahead, "commit", "commits")
	}
	if u.dirty != nil {
		if d, ok := u.dirty.Dirty(wt.ID); ok && d.Known && d.Files > 0 {
			words += " · its " + kit.Plural(d.Files, "uncommitted file stays", "uncommitted files stay") + " there"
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
			layout.Rigid(kit.LabelledBox("task-agent", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, word+" · "+where+" ·").Layout)),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.effortMenu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.taskEffortChip(gtx, f)
				}, u.taskEffortItems(f))
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(kit.LabelledBox("task-agent-note", u.Label(theme.FontUI, theme.TextSizeSmall, ink, note).Layout)),
		)
	}
}

func (u *UI) taskEffortChip(gtx layout.Context, f *taskField) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(&f.effortTag) {
		border = theme.Accent
	}
	return kit.AreaWith(gtx, &f.effortTag, "task-effort:"+f.effort, func(gtx layout.Context) layout.Dimensions {
		return u.BoxPadded(gtx, border, theme.Bg, 3, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Inset{Left: 4, Right: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Effort: "+core.EffortName(f.effort)).Layout),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return uiview.SmallIcon(gtx, u.icons.Dropdown, theme.IconChevron)
					}),
				)
			})
		})
	})
}

func (u *UI) taskEffortItems(f *taskField) []menus.MenuItem {
	var items []menus.MenuItem
	for _, level := range u.opencodeEffortLevels(f, f.effortLevels()) {
		hint := ""
		if level == f.spaceEffort && level != "" {
			hint = "the space's default"
			if f.cont != nil {
				hint = "as " + f.cont.agent + " here"
			}
		}
		items = append(items, menus.MenuItem{Id: "task-effort:" + cmp.Or(level, "default"), Label: core.EffortName(level), Hint: hint, Radio: true, Ticked: f.effort == level, TickSlot: true, Action: func() { f.effort = level }})
	}
	return items
}

func (u *UI) newWorktreeFromHereItem(sp core.Space, wt core.Worktree) menus.MenuItem {
	_, name := u.SpaceAgent(sp)
	item := menus.MenuItem{Id: "new-worktree-task-from", Label: name + " in a New Worktree from Here…", Action: func() {
		u.openTaskField(windowview.NewTabPlace{Sp: sp, Wt: wt}, &wt)
	}}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		item.Disabled, item.Hint, item.Action = true, "no branch checked out", nil
	}
	return item
}
