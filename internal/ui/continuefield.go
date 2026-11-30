package ui

import (
	"cmp"
	"image"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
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
}

func (u *UI) continueWhy(pane core.ID) string {
	sp, wt, p, ok := u.state.Pane(pane)
	ag, _ := u.state.AgentForPane(pane)
	why := u.state.ContinueRefused(pane)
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
	f.followRule()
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
					return u.moveRowLayout(gtx, f, rows[i])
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
	agent := string(core.AgentClaude)
	if ag, ok := u.state.AgentForPane(pane.ID); ok && ag.Name != "" {
		agent = ag.Name
	}
	working := theme.StatusColor(core.Working)
	v := uiview.SlotView{Strip: "continue:" + string(pane.ID), Accent: working, Icon: u.icons.History, IconInk: working, TextID: "continue-bar", Ink: theme.Text}
	if pc.Fork {
		return u.forkBar(pane.ID, agent, pc.Starting, v)
	}
	if pc.Starting {
		v.Loading = true
		v.Text, v.Note = "A copy of "+agent+" is starting in "+pc.Name+"…", agent+" takes keys again once the copy runs"
		if pc.Goes {
			v.Text, v.Note = agent+" goes on in "+pc.Name+"…", "this tab takes no keys: it closes once "+agent+" runs there"
		}
		if n := len(pc.Files); n > 0 {
			v.Note = "moving " + kit.Plural(n, "file", "files") + " · " + v.Note
		}
		return v
	}
	v.Text = continueBarWords(agent, pc.Name)
	v.Note = "with this conversation · " + agent + " here stays"
	v.Actions = []uiview.StripAction{
		{Id: "continue-bar-cancel", Label: "Cancel", Tip: "Nothing moves and nothing starts; " + pc.Name + " stays as it is", Do: func() {
			u.sink.Push(core.CancelContinue{PaneID: pane.ID})
		}},
	}
	return v
}

func (u *UI) forkBar(pane core.ID, agent string, starting bool, v uiview.SlotView) uiview.SlotView {
	if starting {
		v.Loading = true
		v.Text, v.Note = "A fork of "+agent+" is starting…", agent+" takes keys again once the fork runs"
		return v
	}
	v.Text, v.Note = ForkBarWords(agent), "with this conversation · "+agent+" here stays"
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
