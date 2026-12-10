package ui

import (
	"cmp"
	"image"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const (
	continueRow                 = "continue-worktree"
	continueFieldWidth          = 760
	continueFilesListed         = 5
	continueTreeHeight  unit.Dp = 240
)

type continueField struct {
	pane       core.ID
	agent, tab string
	from       core.Worktree
	sub        bool
	files      moveForm
	seen       map[string]bool
	open       bool
	clicks     map[string]*widget.Clickable
	choose     widget.Clickable
	tag        int
	sel        int
	adds       widget.Clickable
	addsOpen   bool
	closeHere  widget.Bool
}

func (u *UI) continueWhy(pane core.ID) string {
	sp, wt, p, ok := u.state.Pane(pane)
	ag, _ := u.state.AgentForPane(pane)
	why := u.state.ContinueRefused(pane, u.now)
	if why == "" && ok && (wt.Branch == "" || wt.Branch == "HEAD") {
		why = core.NoBranchWords(wt.DisplayName())
	}
	if why == "" && ok {
		why = u.continueLaunchWhy(sp, p, cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name)))
	}
	return whySentence(why, ag.Name, wt.DisplayName(), sp.Name)
}

func whySentence(why string, names ...string) string {
	for _, name := range names {
		if name != "" && (strings.HasPrefix(why, name+" ") || strings.HasPrefix(why, name+"'s ")) {
			return why
		}
	}
	return uiview.UpperFirst(why)
}

func (u *UI) continueLaunchWhy(sp core.Space, p core.Pane, kind core.AgentKind) string {
	if !agent.Forks(kind) {
		return core.NoForkerWhy(kind)
	}
	command := u.SpaceConfigOf(sp, u.now).Agent.Command
	if p.AgentPick != "" {
		command = p.AgentPick
	}
	if strings.TrimSpace(command) == "" || p.AgentPick == "" && u.state.AgentTypeOf(command) != kind {
		return ""
	}
	if agent.CanFork(kind, command, sp.Sandbox.On() && sp.Sandbox.Type != core.SandboxMac) {
		return ""
	}
	return core.LaunchCantForkWhy(kind, sp.Name, command)
}

func (u *UI) ContinueMenuItem(pane core.ID) menus.MenuItem {
	item := menus.MenuItem{Id: "agent-continue", Label: "Continue in a New Worktree…", Action: func() { u.openContinueField(pane) }}
	switch why := u.continueWhy(pane); {
	case u.paneNoGit(pane):
		item.Disabled, item.Hint, item.Action = true, core.NeedsGit, nil
	case why != "":
		item.Disabled, item.Line, item.Action = true, why, nil
	}
	return item
}

func (u *UI) paneNoGit(pane core.ID) bool {
	sp, _, _, ok := u.state.Pane(pane)
	return ok && sp.NoGit
}

func (u *UI) continueEntries(pane core.ID) []uiview.SwitcherEntry {
	ag, ok := u.state.AgentForPane(pane)
	if !ok {
		return nil
	}
	row := uiview.SwitcherEntry{Id: continueRow, Label: "Continue in a New Worktree", Detail: "a copy, with this conversation", InFront: true}
	switch why := u.continueWhy(pane); {
	case u.paneNoGit(pane):
		row.Detail, row.Off, row.Dim = core.NeedsGit, true, true
	case why != "":
		row.Detail, row.Line, row.Off, row.Dim = "", why, true, true
	}
	return []uiview.SwitcherEntry{{Id: "head:continue", Label: u.AgentTitle(&ag), Head: true}, row}
}

func (u *UI) frontAgentPane(wt core.Worktree) (core.ID, bool) {
	p := u.activeTabIn(wt).Active()
	return p.ID, p.Kind == core.PaneAgent
}

func (u *UI) openContinueField(pane core.ID) {
	sp, wt, _, ok := u.state.Pane(pane)
	if !ok {
		return
	}
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNewTab}})
	at := windowview.NewTabPlace{Sp: sp, Wt: wt}
	if wt.ID != u.state.ActiveWorktreeID {
		u.popup.at = &at
	}
	u.enterContinueField(at, pane)
}

func (u *UI) enterContinueField(at windowview.NewTabPlace, pane core.ID) {
	sp, wt, p, ok := u.state.Pane(pane)
	ag, found := u.state.AgentForPane(pane)
	if !ok || !found {
		return
	}
	u.enterTaskField(at, &wt)
	f := u.popup.task
	f.remEnv, f.usualPlace = "", ""
	c := &continueField{pane: pane, agent: cmp.Or(ag.Name, string(core.AgentClaude)), tab: u.AgentTitle(&ag), from: wt,
		seen: map[string]bool{}, clicks: map[string]*widget.Clickable{}}
	c.sub = len(sp.Worktrees) == 0 || sp.Worktrees[0].ID != wt.ID
	c.files = moveForm{wt: wt.ID, only: []string{}, unticked: map[string]bool{}, folded: map[string]bool{}, rows: map[string]*mcRowState{}, choose: true}
	c.files.list.Axis = layout.Vertical
	c.files.filter.SingleLine = true
	f.cont = c
	f.kind = cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name))
	f.spaceEffort = cmp.Or(p.Effort, f.kind.EffortFor(u.SpaceConfigOf(sp, u.now).Agent.Effort))
	f.effort = f.spaceEffort
	draft, kept := u.continueDrafts[pane]
	if back := u.state.ContinueWordsBack(pane); !kept && back != "" {
		draft = back
		u.sink.Push(core.TakeContinueWords{PaneID: pane})
	}
	f.draft = draft
	f.text.SetText(f.draft)
	if kept {
		f.images.reset(u.continueDraftImages[pane])
	}
	f.text.SetCaret(f.text.Len(), f.text.Len())
	f.named, f.edited = "", false
	f.branch.SetText("")
	u.renameTask(f)
}

func (c *continueField) fromWords() string {
	if c.sub {
		return "a sub-worktree of " + c.from.DisplayName() + ", from its last commit"
	}
	return "from " + c.from.DisplayName() + ", at its last commit"
}

func (u *UI) continueProblem(f *taskField) (string, bool) {
	if why := u.continueWhy(f.cont.pane); why != "" {
		return why + ".", true
	}
	if strings.TrimSpace(f.text.Text()) == "" {
		return "Write its part of the work: the copy starts on it.", false
	}
	if p := f.branchProblem(); p != "" {
		return p, true
	}
	return "", false
}

func (u *UI) startContinue(f *taskField, open bool) {
	c := f.cont
	if p, _ := u.continueProblem(f); p != "" {
		return
	}
	files, _ := u.continueFileList(c)
	cmd := core.ContinueByHand{PaneID: c.pane, Branch: strings.TrimSpace(f.branch.Text()), Part: strings.TrimSpace(f.text.Text()), Images: f.images.images, Open: open}
	if h, ok := u.taskPickedRemEnv(f); ok {
		cmd.RemEnv = h.ID
	}
	cmd.Move = u.continueMoves(f) && c.closeHere.Value
	for _, file := range c.files.ticked(files) {
		cmd.Files = append(cmd.Files, file.Path)
	}
	if f.effort != f.spaceEffort {
		cmd.Effort = f.effort
	}
	f.started = true
	delete(u.continueDrafts, c.pane)
	delete(u.continueDraftImages, c.pane)
	u.ClosePopup()
	if open && !u.OverviewOpen() {
		u.focusArea = uiview.AreaPane
	}
	u.sink.Push(cmd)
}

func (u *UI) keepContinueDraft(f *taskField) {
	if f.started {
		return
	}
	if u.continueDrafts == nil {
		u.continueDrafts = map[core.ID]string{}
	}
	text := f.text.Text()
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	u.continueDrafts[f.cont.pane] = text
	if u.continueDraftImages == nil {
		u.continueDraftImages = map[core.ID][]core.PromptImage{}
	}
	u.continueDraftImages[f.cont.pane] = core.ImagesIn(text, f.images.images)
}

func (u *UI) continueFileList(c *continueField) ([]gitdiff.File, bool) {
	files, ok := u.moveFiles(&c.files)
	for _, file := range files {
		if !c.seen[file.Path] {
			c.seen[file.Path] = true
			c.files.unticked[file.Path] = true
		}
	}
	return files, ok
}

func (u *UI) continueKeyRows(c *continueField) []string {
	files, _ := u.continueFileList(c)
	if len(files) <= continueFilesListed {
		var ids []string
		for _, file := range files {
			ids = append(ids, "file:"+file.Path)
		}
		return ids
	}
	ids := []string{"choose"}
	if c.open {
		for _, r := range c.files.buildRows(files) {
			ids = append(ids, r.id)
		}
	}
	return ids
}

func (u *UI) continueKey(c *continueField, e key.Event) {
	ids := u.continueKeyRows(c)
	if len(ids) == 0 {
		return
	}
	c.sel = min(max(c.sel, 0), len(ids)-1)
	switch e.Name {
	case key.NameUpArrow:
		c.sel = max(c.sel-1, 0)
	case key.NameDownArrow:
		c.sel = min(c.sel+1, len(ids)-1)
	case key.NameSpace:
		files, _ := u.continueFileList(c)
		id := ids[c.sel]
		if id == "choose" {
			c.open = !c.open
			return
		}
		for _, r := range c.files.buildRows(files) {
			if r.id == id {
				all, _ := c.files.tickOf(r.files)
				c.files.setTicked(r.files, !all)
				return
			}
		}
		if path, ok := strings.CutPrefix(id, "file:"); ok {
			c.files.unticked[path] = !c.files.unticked[path]
		}
	}
}

func (u *UI) continueFieldFiles(gtx layout.Context, f *taskField) layout.Dimensions {
	c := f.cont
	files, loaded := u.continueFileList(c)
	wt := c.from.DisplayName()
	switch {
	case !loaded:
		return u.continueNote(gtx, "continue-files:loading", "Reading the uncommitted files of "+wt+"…")
	case len(files) == 0:
		return u.continueNote(gtx, "continue-files:none", wt+" has no uncommitted files: none come along")
	}
	focused := gtx.Source.Focused(&c.tag)
	ids := u.continueKeyRows(c)
	c.sel = min(max(c.sel, 0), len(ids)-1)
	hot := ""
	if focused {
		hot = ids[c.sel]
	}
	return kit.AreaWith(gtx, &c.tag, "continue-files", func(gtx layout.Context) layout.Dimensions {
		return u.continueFileRows(gtx, c, files, hot)
	})
}

func (u *UI) continueNote(gtx layout.Context, id, text string) layout.Dimensions {
	return kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)(gtx)
}

func (u *UI) continueFileRows(gtx layout.Context, c *continueField, files []gitdiff.File, hot string) layout.Dimensions {
	wt := c.from.DisplayName()
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.continueNote(gtx, "continue-files:head", "Uncommitted files of "+wt+": tick the ones that come along")
		}),
		kit.Vspace(theme.PadSmall),
	}
	if len(files) <= continueFilesListed {
		for _, file := range files {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.continueFileRow(gtx, c, file, hot == "file:"+file.Path)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	if c.choose.Clicked(gtx) {
		c.open = !c.open
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.continueChooseRow(gtx, c, files, hot == "choose")
	}))
	if c.open {
		c.files.hot = hot
		children = append(children, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.continueTree(gtx, c, files)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) continueFileRow(gtx layout.Context, c *continueField, file gitdiff.File, hot bool) layout.Dimensions {
	click, ok := c.clicks[file.Path]
	if !ok {
		click = &widget.Clickable{}
		c.clicks[file.Path] = click
	}
	if click.Clicked(gtx) {
		c.files.unticked[file.Path] = !c.files.unticked[file.Path]
	}
	on := !c.files.unticked[file.Path]
	return u.ClickRow(gtx, click, "continue-file:"+file.Path, hot, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic, ink, state := u.icons.Unchecked, theme.TextDim, "off"
					if on {
						ic, ink, state = u.icons.Checked, theme.Accent, "on"
					}
					return kit.LabelledBox("continue-tick:"+file.Path+":"+state, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, ic, theme.IconInline, ink)
					})(gtx)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, file.Path)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Stats(max(file.Added, 0), max(file.Deleted, 0))),
			)
		})
	})
}

func (u *UI) continueChooseRow(gtx layout.Context, c *continueField, files []gitdiff.File, hot bool) layout.Dimensions {
	ticked := c.files.ticked(files)
	words := "none come along"
	if n := len(ticked); n > 0 {
		var names []string
		for _, file := range ticked {
			names = append(names, file.Path)
		}
		words = kit.Plural(n, "file comes", "files come") + " along: " + fileNames(names)
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if hot {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.Selected)
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &c.choose, "continue-choose", "Choose files… ("+strconv.Itoa(len(files))+")")
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
						l.MaxLines = 1
						return kit.LabelledBox("continue-chosen", l.Layout)(gtx)
					}),
				)
			})
		}),
	)
}

func (u *UI) continueTree(gtx layout.Context, c *continueField, files []gitdiff.File) layout.Dimensions {
	f := &c.files
	if f.all.Clicked(gtx) {
		f.setTicked(files, true)
	}
	if f.none.Clicked(gtx) {
		f.setTicked(files, false)
	}
	for {
		if _, ok := f.filter.Update(gtx); !ok {
			break
		}
	}
	rows := f.buildRows(files)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Field("field:continue-filter", "", &f.filter, "Filter files", false)),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &f.all, "continue:all", "All") }),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &f.none, "continue:none", "None") }),
			)
		}),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := min(gtx.Dp(continueTreeHeight), len(rows)*gtx.Dp(theme.RowHeight)+2)
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			return u.moveFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.MaterialList(gtx, &f.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					return u.moveRowLayout(gtx, f, rows[i], true)
				})
			})
		}),
	)
}

func (c *continueField) addsLine() string {
	return "bento adds where it is: the folder, the branch, where it started from, what came along and that " + c.agent + " in " + c.from.DisplayName() + " stays."
}

func (u *UI) continueAddsText(f *taskField) string {
	c := f.cont
	branch := strings.TrimSpace(f.branch.Text())
	w := core.ContinueWords{Agent: c.agent, Worktree: branch, Branch: branch,
		From: c.from.DisplayName(), FromFolder: uiview.ExpandHomeUI(u.Home(), c.from.Path), FromBranch: c.from.Branch}
	if sp, ok := u.state.Space(f.space); ok {
		if place, err := worktree.Place(u.Home(), filepath.Clean(uiview.ExpandHomeUI(u.Home(), sp.Path)), u.SpaceConfigOf(sp, u.now).WorktreePath, branch); err == nil {
			w.Folder = place
		}
	}
	files, _ := u.continueFileList(c)
	for _, file := range files {
		if c.files.unticked[file.Path] {
			w.Stayed = append(w.Stayed, file.Path)
		} else {
			w.Brought = append(w.Brought, file.Path)
		}
	}
	if u.changes != nil {
		if ch, ok := u.changes.Changes(c.from.ID); ok && ch.Head != "" {
			w.At = codeview.ShortHash(ch.Head)
		}
	}
	return core.ContinueMessage(w)
}

func (u *UI) continueAdds(gtx layout.Context, f *taskField) layout.Dimensions {
	c := f.cont
	if c.adds.Clicked(gtx) {
		c.addsOpen = !c.addsOpen
	}
	ic := u.icons.Collapsed
	if c.addsOpen {
		ic = u.icons.Expanded
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &c.adds, "continue-adds-fold", ic, false, 20)
			}),
			kit.Hspace(4),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.addsLine())
				l.MaxLines = 2
				return kit.LabelledBox("continue-adds", l.Layout)(gtx)
			}),
		)
	}
	if !c.addsOpen {
		return head(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			m := op.Record(gtx.Ops)
			dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, u.continueAddsText(f))
				l.MaxLines = 0
				return kit.LabelledBox("continue-adds-text", l.Layout)(gtx)
			})
			call := m.Stop()
			kit.FillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
			call.Add(gtx.Ops)
			return dims
		}),
	)
}

func (u *UI) ContinueBar(pane core.Pane) uiview.SlotView {
	pc := pane.ContinueNext
	if pane.MoveBegun != nil {
		pc = pane.MoveBegun
	}
	agent := string(core.AgentClaude)
	if ag, ok := u.state.AgentForPane(pane.ID); ok && ag.Name != "" {
		agent = ag.Name
	}
	working := theme.StatusColor(core.Working)
	v := uiview.SlotView{Strip: "continue:" + string(pane.ID), Accent: working, Icon: u.icons.History, IconInk: working, TextID: "continue-bar", Ink: theme.Text}
	if pc.Fork {
		return u.forkBar(pane.ID, agent, pc.Starting, v)
	}
	if to, from, ok := u.state.MoveLeft(pane.ID); ok && pane.MoveBegun == nil {
		v.Text = core.MoveLeftWords(agent, to)
		v.Note = core.MoveLeftNote(agent, to, from)
		v.Actions = []uiview.StripAction{{Id: "continue-bar-finish", Label: "Finish the Move", Tip: "Closes this tab: " + agent + " goes on on " + to, Do: func() {
			u.sink.Push(core.FinishLeftMove{PaneID: pane.ID})
		}}}
		return v
	}
	if pc.Goes {
		return u.moveBar(pane, pc, agent, v)
	}
	v.Text = continueBarWords(agent, pc.Name)
	v.Note = "the copy starts with this conversation; " + agent + " here stays as it is"
	if pc.Going != "" && !goingOnStep(pc) {
		to := strings.TrimPrefix(u.continuePlaceWords(pane, pc), "on ")
		if to == "" {
			to = pc.Name
		}
		v.Note += " · meanwhile bento prepares " + to + ": " + pc.Going
	}
	v.Note = makingNote(pc, agent) + v.Note
	v.Actions = nil
	if u.state.MoveCancels(pane.ID) {
		v.Actions = []uiview.StripAction{
			{Id: "continue-bar-cancel", Label: "Cancel", Tip: "Nothing moves and nothing starts; " + pc.Name + " stays as it is", Do: func() {
				u.sink.Push(core.CancelContinue{PaneID: pane.ID})
			}},
		}
	}
	return v
}

func makingNote(pc *core.PendingContinue, agent string) string {
	for _, st := range pc.Steps {
		if st.State == core.StepNow && !core.IsMoveStopStep(st.Name) {
			return uiview.JoinNonEmpty(" · ", barStepName(st.Name, agent), st.Detail) + " · "
		}
	}
	return ""
}

func barStepName(name, agent string) string {
	return strings.TrimSuffix(name, " while "+agent+" finishes its turn")
}

func goingOnStep(pc *core.PendingContinue) bool {
	for _, st := range pc.Steps {
		if st.State == core.StepNow && !core.IsMoveStopStep(st.Name) {
			return st.Detail == pc.Going
		}
	}
	return false
}

func (u *UI) moveBar(pane core.Pane, pc *core.PendingContinue, agent string, v uiview.SlotView) uiview.SlotView {
	to := strings.TrimPrefix(u.continuePlaceWords(pane, pc), "on ")
	if to == "" {
		to = pc.Name
	}
	cancel := uiview.StripAction{Id: "continue-bar-cancel", Label: "Cancel", Tip: "Nothing moves and nothing starts; " + pc.Name + " stays as it is", Do: func() {
		u.sink.Push(core.CancelContinue{PaneID: pane.ID})
	}}
	cancels := func(rest ...uiview.StripAction) []uiview.StripAction {
		if !u.state.MoveCancels(pane.ID) {
			return rest
		}
		return append([]uiview.StripAction{cancel}, rest...)
	}
	if pane.RemEnvLinkDown {
		_, wt, _, _ := u.state.Pane(pane.ID)
		host := u.state.PlaceName(wt.RemEnv)
		v.Text = MoveLinkRowWords(host, agent)
		v.Note = "nothing moved yet; bento tries again"
		if pane.ContinueNext == nil {
			v.Actions = cancels()
			return v
		}
		v.Actions = cancels(
			uiview.StripAction{Id: "continue-bar-try", Label: "Try Now", Tip: "Asks " + host + " again now", Do: func() {
				u.sink.Push(core.TryMoveLink{PaneID: pane.ID})
			}})
		return v
	}
	ag, _ := u.state.AgentForPane(pane.ID)
	now := uiview.StripAction{Id: "continue-bar-now", Label: "Move Now", Tip: "Stops the turn and moves it to " + to, Do: func() {
		u.sink.Push(core.MoveNow{PaneID: pane.ID})
	}}
	if pc.AsksAgain {
		v.Text = core.MoveAsksAgainTitle(agent, to)
		v.Note = "you " + core.MoveAskedAtWords(pc.Since, u.now) + " · after so long it doesn't move by itself"
		now.Tip = "Moves " + agent + " to " + to + " now"
		v.Actions = cancels(now)
		return v
	}
	_, _, p, _ := u.state.Pane(pane.ID)
	background := ""
	if ag.Subagents > 0 {
		background = core.MoveBackgroundEndWords(ag.Subagents)
	}
	v.Note = moveBarNote(pc, agent, to, p.HasConversation(), background)
	v.Text = MoveBarWords(agent, to)
	v.Actions = cancels()
	if !pc.Now && u.state.LooksStopped(pane.ID) {
		v.Text = MoveLooksStoppedWords(agent)
		v.Actions = append([]uiview.StripAction{now}, cancels()...)
		return v
	}
	switch w := u.state.MoveWaitOf(&ag); w.Row {
	case core.MoveWaitsOnYou:
		v.Text = agent + " waits for you (" + w.What + "): it moves to " + to + " after"
		if w.Where != "" {
			v.Text = agent + " waits for you (" + w.What + ", " + w.Where + "): it moves to " + to + " after"
			break
		}
		v.Actions = append([]uiview.StripAction{{Id: "continue-bar-show", Label: "Show It", Tip: "Opens " + agent + "'s card", Do: func() {
			if c, ok := u.state.CardOf(pane.ID); ok {
				u.GoToCard(c)
				return
			}
			u.goToNeed(core.Need{AgentID: ag.ID})
		}}}, cancels()...)
	case core.MoveWaitsAnswerAndBackground:
		v.Text = agent + " waits for your answer; it moves to " + to + " when its " + kit.Plural(w.Background, "background agent ends", "background agents end")
	case core.MoveWaitsCall:
		v.Text = agent + " moves to " + to + " " + core.MoveCallWaitWords(w.Tool)
	case core.MoveWaitsBackground:
		v.Text = agent + " moves to " + to + " when its " + kit.Plural(w.Background, "background agent ends", "background agents end")
	}
	if !pc.Now {
		v.Actions = append(v.Actions, now)
	}
	return v
}

func moveBarNote(pc *core.PendingContinue, agent, to string, conversation bool, background string) string {
	goes := "goes with this conversation"
	if !conversation {
		goes = agent + " starts a new conversation on " + to
	}
	prepares := func(what string) string { return "meanwhile bento prepares " + to + ": " + what }
	var doing []string
	st := stepUnderway(pc)
	switch {
	case st != nil && pc.Going != "" && st.Detail == pc.Going:
		doing = append(doing, prepares(pc.Going))
	case st != nil:
		step := uiview.JoinNonEmpty(" · ", barStepName(st.Name, agent), st.Detail)
		doing = append(doing, "meanwhile: "+step)
		if pc.Going != "" && pc.Going != st.Name && pc.Going != step {
			doing = append(doing, prepares(pc.Going))
		}
	case pc.Going != "":
		doing = append(doing, prepares(pc.Going))
	}
	return uiview.JoinNonEmpty(" · ", append([]string{goes, background}, doing...)...)
}

func stepUnderway(pc *core.PendingContinue) *core.StartStep {
	for i, st := range pc.Steps {
		if st.State == core.StepNow && !core.IsMoveStopStep(st.Name) {
			return &pc.Steps[i]
		}
	}
	return nil
}

func MoveLooksStoppedWords(agent string) string {
	return agent + " looks done with its turn but hasn't confirmed it: Move Now offers " + MoveStopLabel(agent)
}

func MoveStopLabel(agent string) string { return "Stop " + agent + " and Move" }

func MoveBarWords(agent, to string) string {
	return agent + " moves to " + to + " when its turn ends"
}

func MoveNotStoppedWords(agent string, d time.Duration) string {
	return agent + " didn't stop at Esc · " + settingsview.Clock(d)
}

func MoveLinkRowWords(host, agent string) string {
	return host + " stopped answering: " + agent + " moves once it answers"
}

func MoveLinkWords(host, agent string) string {
	return host + " stopped answering. bento tries again, and " + agent + " moves once it answers."
}

func (u *UI) forkBar(pane core.ID, agent string, starting bool, v uiview.SlotView) uiview.SlotView {
	if starting {
		v.Loading = true
		v.Text, v.Note = "A fork of "+agent+" is starting…", agent+" takes keys again once the fork runs"
		return v
	}
	v.Text, v.Note = ForkBarWords(agent), "the fork starts with this conversation; "+agent+" here stays as it is"
	v.Actions = []uiview.StripAction{
		{Id: "continue-bar-cancel", Label: "Cancel", Tip: "No fork starts; " + agent + " goes on as it is", Do: func() {
			u.sink.Push(core.CancelContinue{PaneID: pane})
		}},
	}
	return v
}

func ForkBarWords(agent string) string {
	return "A fork opens in a new tab when " + agent + "'s turn ends"
}

func continueBarWords(agent, worktree string) string {
	return "A copy continues in " + worktree + " when " + agent + "'s turn ends"
}

func (u *UI) ContinueHolds(pane core.ID) bool {
	_, ok := u.state.ContinueHolds(pane)
	return ok
}

func (u *UI) continueMoves(f *taskField) bool {
	if f.cont == nil || !u.taskPlaceShown(f) {
		return false
	}
	to := core.ID("")
	if h, ok := u.taskPickedRemEnv(f); ok {
		to = h.ID
	}
	return to != f.cont.from.RemEnv
}

func (u *UI) continuePlaceWords(pane core.Pane, pc *core.PendingContinue) string {
	_, from, _, ok := u.state.Pane(pane.ID)
	if !ok {
		return ""
	}
	place := pc.To
	if to, ok := u.state.Worktree(pc.WorktreeID); ok {
		place = to.RemEnv
	} else if pc.WorktreeID != "" {
		return ""
	}
	if place == from.RemEnv {
		return ""
	}
	if h, ok := u.state.RemEnv(place); ok {
		return "on " + h.Name
	}
	return "on This Mac"
}

func (u *UI) continueGoes(f *taskField, word string) (goes []string, stays string) {
	to := u.taskPlaceName(f)
	from := "This Mac"
	if h, ok := u.state.RemEnv(f.cont.from.RemEnv); ok {
		from = h.Name
	}
	var est remenv.MoveEstimate
	if u.remEnvSrc != nil {
		est = u.remEnvSrc.MoveEstimate(f.cont.pane)
	}
	code := "Code: only what " + to + " lacks"
	var counts []string
	if fr, ok := u.FreshnessOf(f.cont.from.ID); ok && fr.Ahead > 0 {
		counts = append(counts, kit.Plural(fr.Ahead, "commit", "commits"))
	}
	files, _ := u.continueFileList(f.cont)
	ticked := len(f.cont.files.ticked(files))
	if ticked > 0 {
		counts = append(counts, kit.Plural(ticked, "file", "files"))
	}
	if len(counts) > 0 {
		code += " · " + strings.Join(counts, ", ")
	}
	switch {
	case est.Ready && est.CodeBytes > 0:
		code += " · " + remenv.MB(est.CodeBytes)
	case !est.Ready:
		code += " · reading its size…"
	}
	conv := "Conversation: "
	switch {
	case est.Ready && est.ConvBytes > 0:
		conv += remenv.MB(est.ConvBytes) + ", sent as " + remenv.MB(est.ConvGz)
	case est.Ready:
		conv += "this Mac has no copy of it to read the size of"
	default:
		conv += "reading its size…"
	}
	goes = []string{code, conv}
	if f.cont.from.RemEnv != "" && to != "This Mac" {
		pass := "From " + from + " to " + to + " through this Mac"
		if est.Ready {
			pass += " · " + remenv.MB(est.CodeBytes) + " of code and " + remenv.MB(est.ConvGz) + " of conversation pass here"
		}
		goes = []string{pass, "Both remote environments must answer for as long as it takes."}
	}
	if f.cont.from.RemEnv != "" {
		origin := strings.TrimPrefix(u.continueOriginWords(f.cont.pane, to), " · ")
		goes = append(goes, strings.ToUpper(origin[:1])+origin[1:])
	}
	stays = "On " + from + ": the worktree as it is"
	if left := len(files) - ticked; left > 0 {
		stays += ", " + kit.Plural(left, "unticked file", "unticked files")
	}
	if ign := u.ignoredTop(f.cont.from.ID); len(ign) > 0 {
		stays += ", " + ignoredWords(ign)
	}
	if run := u.runningIn(f.cont.from.ID); len(run) > 0 {
		where := "here"
		if from != "This Mac" {
			where = "on " + from
		}
		stays += " · " + kit.Plural(len(run), "program", "programs") + " running " + where + " (" + strings.Join(run, ", ") + ")"
	}
	if f.cont.closeHere.Value {
		stays += "; " + word + "'s tab closes once the copy runs"
	} else {
		stays += "; " + word + " and its tab"
	}
	return goes, stays
}

func (u *UI) continueGoesRows(f *taskField, word string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		goes, stays := u.continueGoes(f, word)
		row := func(id, head string, lines []string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var ls []layout.FlexChild
				for i, l := range lines {
					lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, l)
					lb.MaxLines = 0
					ls = append(ls, layout.Rigid(kit.LabelledBox(id+":"+strconv.Itoa(i), lb.Layout)))
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(52)
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, head).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ls...)
					}),
				)
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			row("continue-goes", "Goes", goes), kit.Vspace(4), row("continue-stays", "Stays", []string{stays}))
	}
}

func (u *UI) ignoredTop(wt core.ID) []string {
	src, ok := u.editorSrc.(uiview.IgnoredSource)
	if w, found := u.state.Worktree(wt); !ok || !found || w.RemEnv != "" {
		return nil
	}
	_, _, _ = u.editorSrc.FileList(wt)
	var out []string
	for _, p := range src.IgnoredFiles(wt) {
		if !strings.Contains(strings.TrimSuffix(p, "/"), "/") {
			out = append(out, p)
		}
	}
	return out
}

func ignoredWords(ign []string) string {
	dirs := 0
	var names []string
	for _, p := range ign {
		if strings.HasSuffix(p, "/") {
			dirs++
		}
		if len(names) < 3 {
			names = append(names, strings.TrimSuffix(p, "/"))
		}
	}
	words := kit.Plural(len(ign), "folder or file git ignores", "folders and files git ignores")
	switch {
	case dirs == len(ign):
		words = kit.Plural(len(ign), "folder git ignores", "folders git ignores")
	case dirs == 0:
		words = kit.Plural(len(ign), "file git ignores", "files git ignores")
	}
	list := strings.Join(names, ", ")
	if more := len(ign) - len(names); more > 0 {
		list += " and " + strconv.Itoa(more) + " more"
	}
	return words + " (" + list + ")"
}

func (u *UI) runningIn(wt core.ID) []string {
	w, ok := u.state.Worktree(wt)
	if !ok {
		return nil
	}
	var out []string
	for _, t := range w.Tabs {
		for _, p := range t.Panes {
			if p.Cmd != nil && p.Cmd.Line != "" {
				out = append(out, p.Cmd.Line)
			}
		}
	}
	return out
}
