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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const (
	continueRow                 = "continue-worktree"
	continueFieldWidth          = 680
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
	for _, name := range []string{ag.Name, wt.DisplayName(), sp.Name} {
		if name != "" && (strings.HasPrefix(why, name+" ") || strings.HasPrefix(why, name+"'s ")) {
			return why
		}
	}
	return upperFirst(why)
}

func (u *UI) continueLaunchWhy(sp core.Space, p core.Pane, kind core.AgentKind) string {
	command := u.spaceConfigOf(sp, u.now).Agent.Command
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

func (u *UI) continueMenuItem(pane core.ID) menuItem {
	item := menuItem{id: "agent-continue", label: "Continue in a New Worktree…", action: func() { u.openContinueField(pane) }}
	switch why := u.continueWhy(pane); {
	case u.paneNoGit(pane):
		item.disabled, item.hint, item.action = true, core.NeedsGit, nil
	case why != "":
		item.disabled, item.line, item.action = true, why, nil
	}
	return item
}

func (u *UI) paneNoGit(pane core.ID) bool {
	sp, _, _, ok := u.state.Pane(pane)
	return ok && sp.NoGit
}

func (u *UI) continueEntries(pane core.ID) []switcherEntry {
	ag, ok := u.state.AgentForPane(pane)
	if !ok {
		return nil
	}
	row := switcherEntry{id: continueRow, label: "Continue in a New Worktree", detail: "a copy, with this conversation", inFront: true}
	switch why := u.continueWhy(pane); {
	case u.paneNoGit(pane):
		row.detail, row.off, row.dim = core.NeedsGit, true, true
	case why != "":
		row.detail, row.line, row.off, row.dim = "", why, true, true
	}
	return []switcherEntry{{id: "head:continue", label: u.agentTitle(&ag), head: true}, row}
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
	u.openPopup(popupState{kind: popupNewTab})
	at := newTabPlace{sp: sp, wt: wt}
	if wt.ID != u.state.ActiveWorktreeID {
		u.popup.at = &at
	}
	u.enterContinueField(at, pane)
}

func (u *UI) enterContinueField(at newTabPlace, pane core.ID) {
	sp, wt, p, ok := u.state.Pane(pane)
	ag, found := u.state.AgentForPane(pane)
	if !ok || !found {
		return
	}
	u.enterTaskField(at, &wt)
	f := u.popup.task
	c := &continueField{pane: pane, agent: cmp.Or(ag.Name, string(core.AgentClaude)), tab: u.agentTitle(&ag), from: wt,
		seen: map[string]bool{}, clicks: map[string]*widget.Clickable{}}
	c.sub = len(sp.Worktrees) == 0 || sp.Worktrees[0].ID != wt.ID
	c.files = moveForm{wt: wt.ID, only: []string{}, unticked: map[string]bool{}, folded: map[string]bool{}, rows: map[string]*mcRowState{}, choose: true}
	c.files.list.Axis = layout.Vertical
	c.files.filter.SingleLine = true
	f.cont = c
	f.kind = cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name))
	f.spaceEffort = cmp.Or(p.Effort, f.kind.EffortFor(u.spaceConfigOf(sp, u.now).Agent.Effort))
	f.effort = f.spaceEffort
	draft, kept := u.continueDrafts[pane]
	if back := u.state.ContinueWordsBack(pane); !kept && back != "" {
		draft = back
		u.sink.Push(core.TakeContinueWords{PaneID: pane})
	}
	f.draft = draft
	f.text.SetText(f.draft)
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
	cmd := core.ContinueByHand{PaneID: c.pane, Branch: strings.TrimSpace(f.branch.Text()), Part: strings.TrimSpace(f.text.Text()), Open: open}
	for _, file := range c.files.ticked(files) {
		cmd.Files = append(cmd.Files, file.Path)
	}
	if f.effort != f.spaceEffort {
		cmd.Effort = f.effort
	}
	f.started = true
	delete(u.continueDrafts, c.pane)
	u.closePopup()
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
	return areaWith(gtx, &c.tag, "continue-files", func(gtx layout.Context) layout.Dimensions {
		return u.continueFileRows(gtx, c, files, hot)
	})
}

func (u *UI) continueNote(gtx layout.Context, id, text string) layout.Dimensions {
	return labelledBox(id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)(gtx)
}

func (u *UI) continueFileRows(gtx layout.Context, c *continueField, files []gitdiff.File, hot string) layout.Dimensions {
	wt := c.from.DisplayName()
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.continueNote(gtx, "continue-files:head", "Uncommitted files of "+wt+": tick the ones that come along")
		}),
		vspace(theme.PadSmall),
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
		children = append(children, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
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
	return u.clickRow(gtx, click, "continue-file:"+file.Path, hot, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic, ink, state := u.icons.unchecked, theme.TextDim, "off"
					if on {
						ic, ink, state = u.icons.checked, theme.Accent, "on"
					}
					return labelledBox("continue-tick:"+file.Path+":"+state, func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, ic, theme.IconInline, ink)
					})(gtx)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, file.Path)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(u.stats(max(file.Added, 0), max(file.Deleted, 0))),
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
		words = plural(n, "file comes", "files come") + " along: " + fileNames(names)
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if hot {
				fillRect(gtx, gtx.Constraints.Min, theme.Selected)
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &c.choose, "continue-choose", "Choose files… ("+strconv.Itoa(len(files))+")")
					}),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
						l.MaxLines = 1
						return labelledBox("continue-chosen", l.Layout)(gtx)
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
				layout.Flexed(1, u.field("field:continue-filter", "", &f.filter, "Filter files", false)),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, &f.all, "continue:all", "All") }),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, &f.none, "continue:none", "None") }),
			)
		}),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := min(gtx.Dp(continueTreeHeight), len(rows)*gtx.Dp(theme.RowHeight)+2)
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			return u.moveFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.materialList(gtx, &f.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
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
		From: c.from.DisplayName(), FromFolder: expandHomeUI(u.home(), c.from.Path), FromBranch: c.from.Branch}
	if sp, ok := u.state.Space(f.space); ok {
		if place, err := worktree.Place(u.home(), filepath.Clean(expandHomeUI(u.home(), sp.Path)), u.spaceConfigOf(sp, u.now).WorktreePath, branch); err == nil {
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
			w.At = shortHash(ch.Head)
		}
	}
	return core.ContinueMessage(w)
}

func (u *UI) continueAdds(gtx layout.Context, f *taskField) layout.Dimensions {
	c := f.cont
	if c.adds.Clicked(gtx) {
		c.addsOpen = !c.addsOpen
	}
	ic := u.icons.collapsed
	if c.addsOpen {
		ic = u.icons.expanded
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &c.adds, "continue-adds-fold", ic, false, 20)
			}),
			hspace(4),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.addsLine())
				l.MaxLines = 2
				return labelledBox("continue-adds", l.Layout)(gtx)
			}),
		)
	}
	if !c.addsOpen {
		return head(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			m := op.Record(gtx.Ops)
			dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, u.continueAddsText(f))
				l.MaxLines = 0
				return labelledBox("continue-adds-text", l.Layout)(gtx)
			})
			call := m.Stop()
			fillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
			call.Add(gtx.Ops)
			return dims
		}),
	)
}

func (u *UI) continueBar(pane core.Pane) slotView {
	pc := pane.ContinueNext
	agent := string(core.AgentClaude)
	if ag, ok := u.state.AgentForPane(pane.ID); ok && ag.Name != "" {
		agent = ag.Name
	}
	working := theme.StatusColor(core.Working)
	v := slotView{strip: "continue:" + string(pane.ID), accent: working, icon: u.icons.history, iconInk: working, textID: "continue-bar", ink: theme.Text}
	if pc.Starting {
		v.loading = true
		v.text, v.note = "A copy of "+agent+" is starting in "+pc.Name+"…", agent+" takes keys again once the copy runs"
		if pc.Goes {
			v.text, v.note = agent+" goes on in "+pc.Name+"…", "this tab takes no keys: it closes once "+agent+" runs there"
		}
		if n := len(pc.Files); n > 0 {
			v.note = "moving " + plural(n, "file", "files") + " · " + v.note
		}
		return v
	}
	v.text = continueBarWords(agent, pc.Name)
	v.note = "with this conversation · " + agent + " here stays"
	v.actions = []stripAction{
		{id: "continue-bar-cancel", label: "Cancel", tip: "Nothing moves and nothing starts; " + pc.Name + " stays as it is", do: func() {
			u.sink.Push(core.CancelContinue{PaneID: pane.ID})
		}},
	}
	return v
}

func continueBarWords(agent, worktree string) string {
	return "A copy continues in " + worktree + " when " + agent + "'s turn ends"
}

func continueBarShown(pane core.Pane) bool {
	return pane.ContinueNext != nil && (pane.ContinueNext.ByHand() || pane.ContinueNext.Starting)
}

func (u *UI) continueHolds(pane core.ID) bool {
	_, ok := u.state.ContinueHolds(pane)
	return ok
}
