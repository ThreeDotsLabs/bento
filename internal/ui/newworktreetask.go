package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const (
	newWorktreeRow                = "new-worktree"
	newWorktreeLetter    key.Name = "N"
	taskFieldWidth                = 760
	taskFieldMinHeight            = 64
	taskFieldMaxHeight            = 180
	taskFieldBranchWidth          = 240
	taskFieldBaseWidth            = 150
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
	taskFocusPlace
	taskFocusModel
	taskFocusBudget
	taskFocusSandbox
	taskFocusPlaceWay
	taskFocusSignIn
	taskFocusCloseHere
	taskFocusGoTo
	taskFocusStarter1
	taskFocusStarter2
	taskFocusStarter3
	taskFocusChangeRuns
	taskFocusClear
	taskFocusInstall
)

func (u *UI) taskFoci(f *taskField) []taskFocus {
	if f.cont == nil {
		foci := []taskFocus{taskFocusText}
		needsAgent := u.taskNeedsAgent(f)
		if needsAgent {
			f.installTags = u.agentInstallTags(&f.first.installs)
			for i := range f.installTags {
				foci = append(foci, taskFocusInstall+taskFocus(i))
			}
		}
		if u.startersShown(f) {
			foci = append(foci, taskFocusStarter1, taskFocusStarter2, taskFocusStarter3)
		}
		inFolder := u.taskInFolder(f)
		if !inFolder {
			foci = append(foci, taskFocusBranch)
		}
		if state, _ := u.taskBranch(f); !inFolder && state != branchExists {
			foci = append(foci, taskFocusBase)
		}
		if !needsAgent {
			if _, ok := f.taskModels(); ok {
				foci = append(foci, taskFocusModel)
			}
			foci = append(foci, taskFocusEffort)
		}
		if !f.taskSpaceFixed() {
			foci = append(foci, taskFocusSpace)
		}
		if u.taskPlaceShown(f) {
			foci = append(foci, taskFocusPlace)
		}
		foci = append(foci, taskFocusSandbox, taskFocusAgent)
		if u.taskBudgetWhy(f) == "" {
			foci = append(foci, taskFocusBudget)
		}
		return u.taskLineFoci(f, foci)
	}
	foci := []taskFocus{taskFocusText, taskFocusBranch, taskFocusEffort}
	if u.taskPlaceShown(f) {
		foci = append(foci, taskFocusPlace)
	}
	if files, _ := u.continueFileList(f.cont); len(files) > 0 {
		foci = append(foci, taskFocusFiles)
	}
	return u.taskLineFoci(f, foci)
}

func (u *UI) taskLineFoci(f *taskField, foci []taskFocus) []taskFocus {
	if sp, ok := u.state.Space(f.space); ok {
		if _, way, _ := u.taskPlaceFellBack(f, sp); way != "" {
			foci = append(foci, taskFocusPlaceWay)
		}
	}
	if _, need, ok := u.taskSignInNeed(f); ok && need.SignIn != nil {
		foci = append(foci, taskFocusSignIn)
	}
	if f.cont != nil && u.continueMoves(f) {
		foci = append(foci, taskFocusCloseHere)
	}
	if _, _, goTo := u.taskBranchNote(f); goTo {
		foci = append(foci, taskFocusGoTo)
	}
	if u.firstBarOf(f).added != "" {
		foci = append(foci, taskFocusChangeRuns)
	}
	if strings.TrimSpace(f.text.Text()) != "" {
		foci = append(foci, taskFocusClear)
	}
	return foci
}

type taskField struct {
	work                                                                *search.Work
	noCommits                                                           bool
	noGit                                                               bool
	ofFolder                                                            bool
	installTags                                                         []event.Tag
	first                                                               firstTaskField
	gateway                                                             *core.Account
	gatewayMore                                                         []core.Model
	branchRest                                                          widget.Clickable
	space                                                               core.ID
	from                                                                core.Worktree
	fromDefault                                                         string
	base                                                                kit.Combo
	baseDefault                                                         string
	noteOf                                                              *taskNoteOf
	noteUnder                                                           bool
	repoDir                                                             string
	text                                                                widget.Editor
	saving                                                              taskSaving
	branch                                                              widget.Editor
	images                                                              taskImages
	named, namedFrom                                                    string
	edited                                                              bool
	nameDue                                                             time.Time
	nameDueFor                                                          string
	emptiedFor                                                          *string
	taken, local                                                        map[string]bool
	goTo                                                                widget.Clickable
	signIn                                                              widget.Clickable
	signInSlot                                                          signInSlot
	effort, spaceEffort                                                 string
	effortTag                                                           int
	segs                                                                map[string]*widget.Clickable
	resetModel, resetEffort                                             widget.Clickable
	agent, model                                                        string
	modelOther                                                          bool
	modelCombo                                                          kit.Combo
	account                                                             core.ID
	budget                                                              string
	remEnv                                                              core.ID
	hostName, gone                                                      string
	placePicked                                                         bool
	fellBack                                                            core.ID
	placeWay                                                            widget.Clickable
	usualPlace                                                          core.ID
	fellBackLast                                                        bool
	sandbox                                                             core.SandboxType
	spaceChip, agentChip, placeChip, modelChip, budgetChip, sandboxChip taskChip
	close                                                               widget.Clickable
	start, open, clear                                                  widget.Clickable
	fromRows                                                            bool
	back                                                                widget.Clickable
	focus                                                               taskFocus
	focusNow                                                            bool
	draft                                                               string
	started                                                             bool
	again                                                               bool
	kind                                                                core.AgentKind
	cont                                                                *continueField
	handOver                                                            *core.HandOverRow
	cancelled                                                           *startCancelled
	proposal                                                            *taskProposal
	given                                                               taskBack
}

type taskNoteOf struct {
	space  core.ID
	base   string
	branch branchName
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
	f.modelCombo.Ed.SingleLine, f.modelCombo.Ed.Submit = true, true
	f.spaceChip.init(260)
	f.agentChip.init(440)
	f.placeChip.init(420)
	f.modelChip.init(300)
	f.budgetChip.init(220)
	f.sandboxChip.init(taskSandboxMenuWidth)
	if from != nil {
		f.from = *from
		f.remEnv = from.RemEnv
	}
	f.base.Ed.SingleLine, f.base.Ed.Submit = true, true
	f.base.ListWidth = 240
	u.loadTaskSpace(f, sp)
	f.text.SetText(sp.TaskDraft)
	f.images.reset(sp.TaskDraftImages)
	f.text.SetCaret(f.text.Len(), f.text.Len())
	u.followName(nil, f)
	f.focusNow = true
	u.popup.task = f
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
	branchLeaving
	branchCreating
	branchExists
)

func (u *UI) taskBranch(f *taskField) (branchName, core.Worktree) {
	b := strings.TrimSpace(f.branch.Text())
	if b == "" {
		return branchEmpty, core.Worktree{}
	}
	if sp, ok := u.state.Space(f.space); ok {
		place := u.taskPlace(f)
		for _, wt := range sp.Worktrees {
			leaving := wt.StartLeft != nil || wt.Removing && f.cancelled != nil
			switch {
			case wt.Branch != b:
			case leaving && wt.RemEnv != place:
			case leaving:
				return branchLeaving, wt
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
	case branchLeaving:
		return "", false, false
	case branchCreating:
		if n, ok := u.state.RunningCreate(f.space, b); ok && n.Progress.Cancel == nil {
			return "The creation of " + b + " is being cancelled.", true, false
		}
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
	shown := f.base.Open && len(f.base.Shown) > 0 || f.modelCombo.Open && len(f.modelCombo.Shown) > 0
	f.base.Open, f.modelCombo.Open = false, false
	return shown
}

func (u *UI) taskProblem(f *taskField) string {
	if u.taskNeedsAgent(f) {
		return startWhyNoProgram
	}
	inFolder := u.taskInFolder(f)
	if p := f.branchProblem(); p != "" && !inFolder {
		return p
	}
	if note, block, _ := u.taskBranchNote(f); block && !inFolder && !u.proposalInPlace(f) {
		return note
	}
	if p := f.taskModelProblem(); p != "" {
		return p
	}
	if _, need, ok := u.taskSignInNeed(f); ok && need.Missing {
		return SignInRefusedWhy
	}
	if stop, ok := u.taskKnownStop(f); ok {
		return stop.Words
	}
	if p := u.taskPlaceProblem(f); p != "" {
		return p
	}
	if state, _ := u.taskBranch(f); inFolder || state == branchExists {
		return ""
	}
	return f.baseProblem()
}

func (u *UI) taskInFolder(f *taskField) bool {
	return (f.noCommits || f.noGit) && f.cont == nil && f.proposal == nil && u.taskPlace(f) == ""
}

func inFolderWhy(sp core.Space) string {
	if sp.NoGit {
		return core.NoGitHere(sp.Name)
	}
	return core.NoCommitsYet(sp.Name)
}

func (u *UI) keepTaskDraft(f *taskField) {
	if f.proposal != nil {
		u.closeProposal(f)
		return
	}
	if f.cont != nil {
		u.keepContinueDraft(f)
		return
	}
	u.forgetCancelledStart(f)
	u.taskWordsSaved(f)
	if f.started {
		return
	}
	u.keepStartBack(f)
	text, images := f.text.Text(), f.images.images
	if sp, ok := u.state.Space(f.space); ok {
		text, images = draftBeside(f, sp, text, images)
	}
	if strings.TrimSpace(text) != strings.TrimSpace(f.draft) || len(images) > 0 {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space, Text: text, Images: images})
	}
}

type taskSaving struct {
	sent *string
	was  *core.SetTaskDraft
}

func (u *UI) taskWordsSaved(f *taskField) {
	if sp, ok := u.state.Space(f.space); ok && f.saving.sent != nil && sp.TaskDraft == *f.saving.sent {
		f.draft, f.saving.sent = sp.TaskDraft, nil
	}
}

func (u *UI) saveTaskWords(f *taskField) {
	u.taskWordsSaved(f)
	sp, ok := u.state.Space(f.space)
	if !ok || f.started || f.cont != nil || f.proposal != nil || f.again || f.given.on || f.cancelled != nil {
		return
	}
	s, text := &f.saving, f.text.Text()
	if strings.TrimSpace(text) == strings.TrimSpace(f.draft) || sp.TaskDraft != f.draft || s.sent != nil {
		return
	}
	if s.was == nil {
		s.was = &core.SetTaskDraft{SpaceID: f.space, Text: sp.TaskDraft, Images: sp.TaskDraftImages}
	}
	s.sent = &text
	u.sink.Push(core.SetTaskDraft{SpaceID: f.space, Text: text, Images: f.images.images})
}

func (u *UI) startTask(f *taskField, open bool) {
	if u.sheetGuarded(f) {
		return
	}
	if f.proposal != nil {
		if signIn := u.taskSignInFirst(f); signIn != nil && !f.proposal.gone {
			u.sink.Push(signIn)
			return
		}
		if f.proposal.gone || u.taskProblem(f) != "" {
			return
		}
		u.startProposal(f, open)
		return
	}
	if f.cont != nil {
		u.startContinue(f, open)
		return
	}
	if signIn := u.taskSignInFirst(f); signIn != nil {
		u.sink.Push(signIn)
		return
	}
	if u.taskProblem(f) != "" {
		return
	}
	front := open || u.taskOpensInFront(f)
	u.taskWordsSaved(f)
	cmd := u.taskRequest(f)
	text, branch := cmd.Prompt, cmd.Branch
	cmd.Background = !open && text != ""
	if next, ok := u.taskStillOn(f); ok {
		branch, cmd.Branch = next, next
	}
	if f.noGit && branch == "" {
		branch, cmd.Branch = "task", "task"
	}
	f.started = true
	cmd.Sheet, cmd.InFolder = true, f.noGit
	u.forgetCancelledStart(f)
	u.forgetStartBack(f)
	u.CountUse(func(c *reportpb.Usage) { c.Worktrees.CreatedFrom.NewWorktreeSheet++ })
	u.countFirstTask(f, text)
	if f.agent != "" && u.firstAgentUnpicked(f) {
		u.sink.Push(core.KeepSpaceAgent{SpaceID: f.space, Word: f.agent})
	}
	if f.saving.sent != nil {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space})
	} else if sp, ok := u.state.Space(f.space); ok && f.draft != "" && strings.TrimSpace(sp.TaskDraft) == strings.TrimSpace(f.draft) {
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space})
	}
	u.keepStartedSheet(f, branch)
	u.ClosePopup()
	if f.handOver != nil {
		u.sink.Push(*f.handOver)
	}
	switch {
	case cmd.Background && !front:
	case u.OverviewOpen():
		u.Overview.ExpectWorktree(&u.WindowView, f.space, branch)
	default:
		u.focusArea = uiview.AreaPane
	}
	u.sink.Push(cmd)
	u.keepTaskModel(f)
	u.keepTaskPlace(f)
}

func (u *UI) taskRequest(f *taskField) core.NewWorktree {
	text := strings.TrimSpace(f.text.Text())
	branch := strings.TrimSpace(f.branch.Text())
	cmd := core.NewWorktree{SpaceID: f.space, Branch: branch, Prompt: text, Images: f.images.images}
	cmd.Unnamed = text == "" && branch == f.named
	if f.effort != f.spaceEffort || f.agent != "" {
		cmd.Effort = f.effort
	}
	cmd.Agent, cmd.Model = f.agent, f.taskModel()
	if u.taskPlaceShown(f) {
		cmd.RemEnv = f.remEnv
	}
	cmd.Account = u.taskAccountPick(f)
	cmd.Budget, cmd.Unlimited = core.StartBudgetOf(u.taskBudget(f))
	if sp, ok := u.state.Space(f.space); ok {
		cmd.Sandbox = u.taskSandboxPick(f, sp)
	}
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
	if f.work != nil {
		f.work.On(&cmd)
	}
	return cmd
}

func (f *taskField) contPane() core.ID {
	if f.cont == nil {
		return ""
	}
	return f.cont.pane
}

func (f *taskField) taskTarget(at taskFocus) event.Tag {
	if i := int(at - taskFocusInstall); i >= 0 && i < len(f.installTags) {
		return f.installTags[i]
	}
	switch at {
	case taskFocusBranch:
		return &f.branch
	case taskFocusBase:
		return &f.base.Ed
	case taskFocusEffort:
		return &f.effortTag
	case taskFocusModel:
		if f.modelOther {
			return &f.modelCombo.Ed
		}
		return &f.modelChip.tag
	case taskFocusSpace, taskFocusAgent, taskFocusPlace, taskFocusBudget, taskFocusSandbox:
		return &f.taskChipOf(at).tag
	case taskFocusFiles:
		if f.cont != nil {
			return &f.cont.tag
		}
	case taskFocusPlaceWay:
		return &f.placeWay
	case taskFocusSignIn:
		return &f.signIn
	case taskFocusCloseHere:
		if f.cont != nil {
			return &f.cont.closeHere
		}
	case taskFocusGoTo:
		return &f.goTo
	case taskFocusStarter1, taskFocusStarter2, taskFocusStarter3:
		return &f.first.starters[at-taskFocusStarter1]
	case taskFocusChangeRuns:
		return &f.first.changeRuns
	case taskFocusClear:
		return &f.clear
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
	if f.modelOther && f.modelCombo.Update(gtx) {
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
		chip := at == taskFocusEffort || at == taskFocusSpace || at == taskFocusAgent || at == taskFocusPlace || at == taskFocusBudget || at == taskFocusSandbox || at == taskFocusModel && !f.modelOther
		if chip || at == taskFocusFiles {
			filters = append(filters,
				key.FocusFilter{Target: tag},
				key.Filter{Focus: tag, Name: key.NameReturn},
				key.Filter{Focus: tag, Name: key.NameUpArrow},
				key.Filter{Focus: tag, Name: key.NameDownArrow},
				key.Filter{Focus: tag, Name: key.NameSpace},
			)
		}
		if at == taskFocusEffort || at == taskFocusModel && !f.modelOther {
			filters = append(filters,
				key.Filter{Focus: tag, Name: key.NameLeftArrow},
				key.Filter{Focus: tag, Name: key.NameRightArrow},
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
	case f.close.Clicked(gtx):
		u.dismissPopup()
		return true
	case f.back.Clicked(gtx):
		return u.leaveTaskField()
	case f.signIn.Clicked(gtx):
		if _, need, ok := u.taskSignInNeed(f); ok && need.SignIn != nil {
			u.sink.Push(need.SignIn)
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
		u.forgetStartBack(f)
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
	u.takeTaskRepoLanded(f)
	u.taskAgentLanded(f)
	u.saveTaskWords(f)
	u.agentInstallsInput(gtx, &f.first.installs)
	needsAgent := u.taskNeedsAgent(f)
	u.startLocally(f)
	f.first.short = windowDp(gtx) < taskSheetTall+12
	if f.focusNow {
		f.focusNow = false
		gtx.Execute(key.FocusCmd{Tag: f.taskTarget(f.focus)})
		if f.focus == taskFocusBranch {
			f.branch.SetCaret(f.branch.Len(), f.branch.Len())
		}
	} else if f.modelOther && strings.TrimSpace(f.modelCombo.Ed.Text()) == "" && !gtx.Focused(&f.modelCombo.Ed) {
		f.setModel("")
	}
	u.followName(&gtx, f)
	word, name := u.taskPickedAgent(f, sp)
	empty := strings.TrimSpace(f.text.Text()) == ""
	problem, problemRed := u.taskProblem(f), true
	goTo := false
	if note, block, link := u.taskBranchNote(f); note != "" && (problem == "" || problem == note) {
		problem, problemRed, goTo = note, block, link
	}
	hint, width := "What should "+word+" do?", taskFieldWidth
	if u.taskNeedsAgent(f) {
		hint = "What should the agent do?"
	}

	title, place := name+" in a new worktree", ""
	switch {
	case needsAgent && u.taskInFolder(f):
		title = "New Task"
	case needsAgent:
		title = "New Worktree"
	case u.taskInFolder(f):
		title = name + " in " + sp.Name
	}
	if f.cont != nil {
		word, title, place = f.cont.agent, "Continue in a new worktree", f.cont.tab
		hint, width = "What should the copy do there?", continueFieldWidth
		problem, problemRed = u.continueProblem(f)
	}
	stops := problem
	if f.cont == nil {
		stops = u.taskProblem(f)
	}
	if f.proposal != nil {
		title, place = u.proposalTitle(f, name), proposalPlace(f)
		if _, _, _, ok := u.proposalRow(f); !ok {
			f.proposal.gone = true
			problem, problemRed = f.proposal.who+" withdrew this start", false
		} else if u.proposalInPlace(f) && goTo {
			problem, problemRed, goTo = "Opens in "+strings.TrimSpace(f.branch.Text())+"'s worktree, which is there already", false, false
		}
	}
	crumb, back := "", p.taskHasRows() && f.proposal == nil
	switch {
	case back && at.Card:
		crumb = sp.Name + " / " + at.Wt.DisplayName()
	case back:
		crumb = "‹ New tab"
	}
	esc, notWords := "Close", f.focus != taskFocusText
	if back {
		esc = "Back"
	}
	escKey := kit.FootKey{ID: "esc", Keys: keymap.KeyWord(key.NameEscape), Word: esc, Press: true}
	keys := u.taskChipFoot(f, name, escKey)
	if keys == nil {
		keys = []kit.FootKey{
			{ID: "new-line", Keys: keymap.Spell("⇧Return"), Word: "New Line", Dim: notWords},
			{ID: "images", Keys: keymap.Spell("⌘V"), Word: "Images", Dim: notWords},
			escKey,
		}
	}
	u.OverlayRounded(gtx, layout.N, taskSheetTop(gtx), width, asksheet.Radius, "popup:newtab", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		defer u.pushed(gtx, &p.level)()
		return asksheet.Pad(&u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskHead(gtx, f, crumb, title, place)
				}),
				kit.Vspace(asksheet.Gap),
				layout.Rigid(u.layoutFirstBar(f)),
				layout.Rigid(u.taskCancelledDraftLine(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					focused := gtx.Source.Focused(&f.text) && !u.look.Focus
					gtx.Constraints.Min.Y = gtx.Dp(taskFieldMinHeight)
					gtx.Constraints.Max.Y = gtx.Dp(taskFieldMaxHeight)
					return kit.LabelledBox("field:task-box", func(gtx layout.Context) layout.Dimensions {
						return u.taskPromptBox(gtx, focused, func(gtx layout.Context) layout.Dimensions {
							es := u.Editor(&f.text, hint)
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = u.promptFont(gtx), u.TerminalFontSize()+1, theme.Text, theme.TextFaint, theme.TextSelection
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Right: theme.Pad}.Layout(gtx, u.Label(es.Font, es.TextSize, theme.TextFaint, "❯").Layout)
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
				layout.Rigid(u.taskInstalls(f)),
				layout.Rigid(u.layoutStarters(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.images.problem == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.images.problem)
					l.MaxLines = 2
					return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, kit.LabelledBox("task-image-problem", l.Layout))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.taskInFolder(f) {
						l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, inFolderWhy(sp))
						l.MaxLines = 0
						return layout.Inset{Top: asksheet.Gap}.Layout(gtx, u.Area("task-no-commits", l.Layout))
					}
					return layout.Inset{Top: asksheet.Gap}.Layout(gtx, u.taskBranchLine(f))
				}),
				layout.Rigid(u.taskNoteLine(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.cont != nil || needsAgent {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: asksheet.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.taskModelSwitch(gtx, f, word, name)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskModelWhyLine(f, name)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if needsAgent {
						return layout.Dimensions{}
					}
					top := asksheet.Gap / 2
					if f.cont != nil {
						top = asksheet.Gap
					}
					return layout.Inset{Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.taskEffortSwitch(gtx, f)
					})
				}),
				layout.Rigid(u.taskFailedBox(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: asksheet.Gap, Bottom: asksheet.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						size := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
						asksheet.FootLine(gtx, size.X)
						return layout.Dimensions{Size: size}
					})
				}),
				layout.Rigid(u.taskQuietLine(f, sp)),
				layout.Rigid(u.taskSandboxWiderLine(f, sp)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskContinueNote(f, word)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskPlaceFellBackLine(f, sp)(gtx)
				}),
				layout.Rigid(u.sheetWaitsLine),
				layout.Rigid(u.taskCancelledFootLine(f)),
				layout.Rigid(u.taskStillOnLine(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskBudgetWhyLine(f)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskAccountLine(f)(gtx)
				}),
				layout.Rigid(u.proposalSteps(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.cont == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: asksheet.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueFieldFiles(gtx, f) }),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !u.continueMoves(f) {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(u.continueGoesRows(f, word)),
										kit.Vspace(10),
										layout.Rigid(u.CheckboxSmall("checkbox:continue-close-here", &f.cont.closeHere, "Close "+word+" here once the copy runs")),
									)
								})
							}),
							kit.Vspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueAdds(gtx, f) }),
						)
					})
				}),
				layout.Rigid(u.taskKnownStopLine(f)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if stop, ok := u.taskKnownStop(f); problem == "" || needsAgent || problem == SignInRefusedWhy || ok && problem == stop.Words {
						return layout.Dimensions{}
					}
					ink, id := theme.Danger, "task-problem:red"
					if !problemRed || problem == branchNeedsName && gtx.Source.Focused(&f.branch) {
						ink, id = theme.TextDim, "task-problem:dim"
					}
					l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, problem)
					l.MaxLines = 2
					return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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

func taskSheetTop(gtx layout.Context) int {
	return min(max(windowDp(gtx)-taskSheetTall, 12), 120)
}

const taskSheetTall = 640

func windowDp(gtx layout.Context) int {
	return int(float32(gtx.Constraints.Max.Y) / gtx.Metric.PxPerDp)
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
				defer op.Offset(image.Pt(gtx.Dp(taskCloseOut), 0)).Push(gtx.Ops).Pop()
				return u.IconButton(gtx, &f.close, "task-close", u.icons.Close, false, 22)
			})
		}),
	)
}

const taskCloseOut unit.Dp = 6

func (u *UI) taskFoot(gtx layout.Context, f *taskField, keys []kit.FootKey, word string, empty bool, stops string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			room := gtx.Constraints.Max.X
			gtx.Constraints.Min.X = 0
			dims := kit.LabelBox(gtx, "task-keys", func(gtx layout.Context) layout.Dimensions {
				return u.FootKeysOf(gtx, "new-tab", keys)
			})
			return layout.Dimensions{Size: image.Pt(room, dims.Size.Y)}
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if f.proposal != nil {
				return u.proposalButtons(gtx, f, stops)
			}
			if u.taskNeedsAgent(f) {
				word = "Agent"
			}
			if empty && f.cont == nil {
				return u.taskButton(gtx, &f.start, "btn:task-open-claude", "Open "+word, keymap.Spell("↩"), true, stops)
			}
			start := func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &f.start, "btn:task-start", u.startLabel(f, word), keymap.Spell("↩"), true, stops)
			}
			if u.taskOpensInFront(f) {
				return start(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.taskButton(gtx, &f.open, "btn:task-open", "Start and Open", uiview.SubmitHint(), false, stops)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(start),
			)
		}),
	)
}

func (u *UI) taskButton(gtx layout.Context, c *widget.Clickable, id, label, chord string, primary bool, why string) layout.Dimensions {
	kind := kit.ButtonPlain
	if primary {
		kind = kit.ButtonPrimary
	}
	if why == SignInRefusedWhy {
		measured := op.Record(gtx.Ops)
		wide := chordContent(u, label, chord, kind)(theme.Text)(gtx)
		measured.Stop()
		gtx.Constraints.Min.X = min(wide.Size.X, gtx.Constraints.Max.X)
		return u.disabledButtonWide(gtx, id, label, why)
	}
	if why != "" {
		return u.DisabledButton(gtx, id, label, why)
	}
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, chordContent(u, label, chord, kind))
}

func (u *UI) taskBranchLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		state, _ := u.taskBranch(f)
		picks := f.cont == nil && state != branchExists && !u.proposalInPlace(f)
		name := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldBranchWidth))
			focused := gtx.Source.Focused(&f.branch)
			inUse := focused || f.focus == taskFocusBranch
			atRest(&f.branch, inUse)
			if f.branchRest.Clicked(gtx) {
				f.focus, f.focusNow = taskFocusBranch, true
			}
			return u.Area("field:task-branch", func(gtx layout.Context) layout.Dimensions {
				face := monoMedium()
				draw := func(gtx layout.Context) layout.Dimensions {
					name := f.branch.Text()
					if !inUse && u.TextWidth(gtx, face, theme.TextSizeMono, name) > gtx.Constraints.Max.X {
						return f.branchRest.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(face, theme.TextSizeMono, theme.Text, name)
							l.MaxLines = 1
							return kit.LabelledBox("field:task-branch:rest", l.Layout)(gtx)
						})
					}
					es := u.Editor(&f.branch, "branch")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = face, theme.TextSizeMono, theme.Text, theme.TextFaint, theme.TextSelection
					if f.branch.Len() == 0 {
						return u.FieldEditor(es, kit.FieldCodeAsked)(gtx)
					}
					return es.Layout(gtx)
				}
				border := theme.BorderLight
				if focused {
					border = theme.Accent
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.taskFieldFrame(gtx, border, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return draw(gtx)
				})
			})(gtx)
		}
		fields := []layout.FlexChild{layout.Rigid(name)}
		if picks {
			fields = append(fields,
				kit.Hspace(theme.Pad),
				layout.Rigid(kit.LabelledBox("task-from-word", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "from").Layout)),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(taskFieldBaseWidth))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.comboSmall("task-base", &f.base, f.baseDefault)(gtx)
				}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("task-branch-glyph", func(gtx layout.Context) layout.Dimensions {
				return u.taskInk().branch.Layout(gtx, taskQuietInk, theme.TextDim)
			})),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, fields...)
			}),
			layout.Flexed(1, u.taskLateNote(f)),
		)
	}
}

func (u *UI) taskNoteWords(f *taskField) string {
	switch state, _ := u.taskBranch(f); {
	case f.cont != nil:
		return uiview.UpperFirst(f.cont.fromWords())
	case state == branchExists:
		return ""
	}
	if note := u.baseNote(f); note != "fetched as it starts" && note != "at its last commit" {
		return note
	}
	return ""
}

func (u *UI) taskNoteUnder(f *taskField) bool {
	state, _ := u.taskBranch(f)
	of := taskNoteOf{space: f.space, base: strings.TrimSpace(f.base.Ed.Text()), branch: state}
	if of.base == f.baseDefault {
		of.base = ""
	}
	if f.noteOf == nil || *f.noteOf != of {
		f.noteOf, f.noteUnder = &of, u.taskNoteWords(f) != ""
	}
	return f.noteUnder
}

func (u *UI) taskNoteLine(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !u.taskNoteUnder(f) {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, kit.LabelledBox("task-from", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, u.taskNoteWords(f)).Layout))
	}
}

func (u *UI) taskLateNote(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		words := u.taskNoteWords(f)
		if words == "" || u.taskNoteUnder(f) {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
		}
		return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox("task-from", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, words).Layout))
	}
}

func (u *UI) baseNote(f *taskField) string {
	switch base := strings.TrimSpace(f.base.Ed.Text()); {
	case base == f.baseDefault:
		if u.noRemote(f.space) {
			return "at its last commit"
		}
		if local := u.originLocal(f.space); local != "" {
			return local + ": from local " + f.fromDefault
		}
		if lead := u.localLead(f.space, f.fromDefault); lead != "" {
			return lead + ": from local " + f.fromDefault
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

func (u *UI) noRemote(space core.ID) bool { return u.originLocal(space) == core.NoRemote }

func (u *UI) startLocally(f *taskField) {
	if f.baseDefault == f.fromDefault || !u.noRemote(f.space) {
		return
	}
	was := f.baseDefault
	f.baseDefault = f.fromDefault
	if f.from.ID == "" && f.base.Ed.Text() == was {
		f.base.SetText(f.baseDefault)
	}
}

func (u *UI) localLead(space core.ID, branch string) string {
	sp, ok := u.state.Space(space)
	if !ok || len(sp.Worktrees) == 0 || branch == "" {
		return ""
	}
	fr, _ := u.FreshnessOf(sp.Worktrees[0].ID)
	if !fr.Known || fr.Err != "" || !fr.IsBase || fr.Ahead == 0 {
		return ""
	}
	if fr.Behind > 0 {
		return branch + " has " + kit.Plural(fr.Ahead, "commit", "commits") + " not on origin/" + branch
	}
	return branch + " is " + kit.Plural(fr.Ahead, "commit", "commits") + " ahead of origin/" + branch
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

func (u *UI) taskContinueNote(f *taskField, word string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if f.cont == nil {
			return layout.Dimensions{}
		}
		note := "A copy, with this conversation · " + word + " here stays"
		if u.continueMoves(f) && f.cont.closeHere.Value {
			note = "With this conversation · " + word + " here closes once the copy runs"
		}
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, note)
		l.MaxLines = 2
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, kit.LabelledBox("task-agent-note", l.Layout))
	}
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

func atRest(ed *widget.Editor, focused bool) {
	if focused {
		return
	}
	if start, end := ed.Selection(); start != 0 || end != 0 {
		ed.SetCaret(0, 0)
	}
}
