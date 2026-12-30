package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const proposalStill = 600 * time.Millisecond

type taskProposal struct {
	card                      core.ID
	rows                      []core.ID
	at                        int
	kept                      int
	who, from                 string
	open                      string
	gone                      bool
	discard, review, startAll widget.Clickable
	keepDraft                 widget.Clickable
}

type proposalGo struct {
	space  core.ID
	branch string
	until  time.Time
}

func (u *UI) proposalRows(card core.ApprovalCard) []core.ApprovalItem {
	var rows []core.ApprovalItem
	for _, it := range card.Items {
		if it.Off || !proposesStart(it) {
			continue
		}
		if _, ok := u.rowSpace(card, it); !ok {
			continue
		}
		rows = append(rows, it)
	}
	return rows
}

func proposesStart(it core.ApprovalItem) bool {
	switch it.Kind {
	case core.KindCreateWorktree:
		return !core.Continues(it) && !core.NoAgent(it) && !core.ByHand(it)
	case core.KindOpenTab:
		return it.Param(core.TabParamWhat) == core.TabAgent && it.Param(core.TabParamFork) == ""
	}
	return false
}

func inPlace(it core.ApprovalItem) bool {
	return it.Kind == core.KindOpenTab || core.InWorktree(it) || it.Param(core.ParamStart) == core.StartBeside
}

func (u *UI) rowSpace(card core.ApprovalCard, it core.ApprovalItem) (core.Space, bool) {
	if it.Kind == core.KindOpenTab {
		return u.state.SpaceOfWorktree(core.ID(it.Param(core.TabParamWorktree)))
	}
	if id := it.Param("space"); id != "" {
		return u.state.Space(core.ID(id))
	}
	if use, ok := card.UseRow(); ok {
		if id, ok := strings.CutPrefix(use.Param(core.UseParamPick), "space:"); ok {
			return u.state.Space(core.ID(id))
		}
	}
	return core.Space{}, false
}

func (u *UI) pollProposals() {
	u.ProposalCard = ""
	if f := u.popup.task; f != nil && f.proposal != nil {
		u.ProposalCard = f.proposal.card
	} else if f != nil && f.handOver != nil {
		u.ProposalCard = f.handOver.CardID
	}
	u.pollProposalGo()
	if u.Modal() != "" {
		return
	}
	for _, w := range u.Asks {
		if w == nil || w.Frame+1 < u.FrameN() || len(w.Items) == 0 {
			continue
		}
		card, ok := u.AskFrontCard(w)
		if !ok || !u.ProposalComes(card) {
			continue
		}
		if still := u.handsAt.Add(proposalStill); u.now.Before(still) {
			u.WakeAt(still)
			return
		}
		if w.Deaf(&u.WindowView, u.now) {
			continue
		}
		u.OpenProposal(card)
		u.ProposalCard = card.ID
		return
	}
}

func (u *UI) ProposalComes(card core.ApprovalCard) bool {
	return card.Open() && card.Waiting && !u.proposalSeen[card.ID] && len(u.proposalRows(card)) > 0
}

func (u *UI) FieldShows(card core.ID) bool {
	f := u.popup.task
	switch {
	case card == "" || f == nil:
		return false
	case f.proposal != nil:
		return f.proposal.card == card
	case f.handOver != nil:
		return f.handOver.CardID == card
	}
	return false
}

func (u *UI) markProposalSeen(id core.ID) {
	if u.proposalSeen == nil {
		u.proposalSeen = map[core.ID]bool{}
	}
	u.proposalSeen[id] = true
}

func (u *UI) OpenProposal(card core.ApprovalCard) bool {
	rows := u.proposalRows(card)
	if len(rows) == 0 {
		return false
	}
	p := &taskProposal{card: card.ID, who: cmp.Or(card.CallerName, "The Concierge")}
	for _, it := range rows {
		p.rows = append(p.rows, it.ID)
	}
	if ag, ok := u.state.AgentForPane(card.Caller); ok {
		if sp, _, _, ok := u.state.Pane(card.Caller); ok {
			p.from = u.state.RowTitle(&ag) + " in " + sp.Name
		}
	}
	u.markProposalSeen(card.ID)
	return u.openProposalRow(p, rows[0])
}

func (u *UI) openProposalAtQuit(s *core.SheetAtQuit, sp core.Space) bool {
	if s.ProposalCard == "" {
		return false
	}
	card, ok := u.state.Card(s.ProposalCard)
	if !ok || !card.Open() {
		return false
	}
	it, ok := card.Item(s.ProposalRow)
	if !ok || !proposesStart(it) || !u.openProposalAt(card, it) {
		return false
	}
	if f := u.popup.task; f != nil && f.proposal != nil {
		u.fillFromStart(f, sp, s.Request)
		f.draft, f.edited = "", s.Edited
	}
	return true
}

func (u *UI) proposalOpenClick(id core.ID) *widget.Clickable {
	if u.proposalOpen == nil {
		u.proposalOpen = map[core.ID]*widget.Clickable{}
	}
	c, ok := u.proposalOpen[id]
	if !ok {
		c = &widget.Clickable{}
		u.proposalOpen[id] = c
	}
	return c
}

func (u *UI) openProposalAt(card core.ApprovalCard, it core.ApprovalItem) bool {
	if !u.OpenProposal(card) || u.popup.task == nil {
		return false
	}
	p := u.popup.task.proposal
	if i := slices.Index(p.rows, it.ID); i > 0 {
		p.at = i
		return u.openProposalRow(p, it)
	}
	return true
}

func (u *UI) openProposalRow(p *taskProposal, it core.ApprovalItem) bool {
	card, _ := u.state.Card(p.card)
	sp, ok := u.rowSpace(card, it)
	if !ok {
		return false
	}
	u.ClosePopup()
	if sheet, ok := u.LargeCard(); ok {
		u.sink.Push(core.SetCardLarge{CardID: sheet.ID, Large: false})
	}
	u.openSheetOf(sp.ID, "")
	f := u.popup.task
	if f == nil {
		return false
	}
	f.proposal = p
	u.fillFromStart(f, sp, u.rowStart(sp, it))
	f.draft = ""
	f.focus, f.focusNow = taskFocusText, true
	return true
}

func (u *UI) rowStart(sp core.Space, it core.ApprovalItem) core.NewWorktree {
	r := core.NewWorktree{SpaceID: sp.ID, Prompt: it.Param("prompt"), Branch: it.Param("branch"), Base: it.Param("base"),
		Model: it.Param("model"), Effort: it.Param("effort"), Agent: it.Param("agent")}
	if it.Kind == core.KindOpenTab {
		if wt, ok := u.state.Worktree(core.ID(it.Param(core.TabParamWorktree))); ok {
			r.Branch, r.RemEnv = wt.Branch, wt.RemEnv
		}
	}
	r.FromDefault = r.Base == ""
	r.Budget, r.Unlimited = core.StartBudgetOf(it.Param("budget"))
	if place := strings.TrimSpace(it.Param("place")); place != "" && !core.NamesThisMac(place) {
		if h, ok := u.state.RemEnvByName(place); ok {
			r.RemEnv = h.ID
		}
	}
	if t, ok := core.SandboxTypeByKey(it.Param("sandbox")); ok && it.Param("sandbox") != "" {
		r.Sandbox = &t
	}
	if name := it.Param("account"); name != "" {
		kind := u.SpaceConfigKind(sp)
		if r.Agent != "" {
			kind = u.agentKindOfWord(r.Agent)
		}
		if acc, ok := u.state.AccountNamed(sp.ID, kind, name); ok {
			r.Account = acc.ID
		}
	}
	return r
}

func (u *UI) proposalEdits(f *taskField, sp core.Space, it core.ApprovalItem) [][2]string {
	req := u.taskRequest(f)
	want := map[string]string{
		"prompt": req.Prompt,
		"branch": req.Branch,
		"model":  req.Model,
		"agent":  req.Agent,
	}
	if e := req.Effort; e != it.Param("effort") && !(e == "" && it.Param("effort") == f.spaceEffort) {
		want["effort"] = cmp.Or(e, f.spaceEffort)
	}
	if !req.FromDefault && !req.Existing && req.Base != "" {
		want["base"] = req.Base
	}
	switch {
	case req.Unlimited:
		want["budget"] = core.BudgetParamUnlimited
	case req.Budget > 0:
		want["budget"] = strconv.Itoa(req.Budget)
	default:
		want["budget"] = ""
	}
	want["place"] = ""
	if h, ok := u.state.RemEnv(req.RemEnv); ok {
		want["place"] = h.Name
	}
	want["sandbox"] = ""
	if req.Sandbox != nil && *req.Sandbox != sp.Sandbox.Type {
		want["sandbox"] = req.Sandbox.Key()
	}
	want["account"] = it.Param("account")
	if was := u.rowStart(sp, it).Account; req.Account != was {
		want["account"] = string(req.Account)
	}
	var edits [][2]string
	for _, k := range []string{"prompt", "branch", "base", "model", "effort", "agent", "account", "budget", "place", "sandbox"} {
		v, ok := want[k]
		if !ok || !slices.Contains(it.Editable, k) {
			continue
		}
		have := it.Param(k)
		if k == "place" && core.NamesThisMac(have) {
			have = ""
		}
		if strings.TrimSpace(v) != strings.TrimSpace(have) {
			edits = append(edits, [2]string{k, v})
		}
	}
	return edits
}

func (u *UI) proposalRow(f *taskField) (core.ApprovalCard, core.ApprovalItem, core.Space, bool) {
	p := f.proposal
	card, ok := u.state.Card(p.card)
	if !ok || !card.Open() || p.at >= len(p.rows) {
		return card, core.ApprovalItem{}, core.Space{}, false
	}
	it, ok := card.Item(p.rows[p.at])
	if !ok {
		return card, core.ApprovalItem{}, core.Space{}, false
	}
	sp, ok := u.rowSpace(card, it)
	return card, it, sp, ok
}

func (u *UI) writeProposalPicks(f *taskField) {
	card, it, sp, ok := u.proposalRow(f)
	if !ok {
		return
	}
	for _, e := range u.proposalEdits(f, sp, it) {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: e[0], Value: e[1]})
	}
}

func (u *UI) startProposal(f *taskField, open bool) {
	p := f.proposal
	if _, _, _, ok := u.proposalRow(f); !ok {
		p.gone = true
		return
	}
	u.writeProposalPicks(f)
	p.kept++
	if open {
		p.open = strings.TrimSpace(f.branch.Text())
		if u.goProposal == nil || p.open != "" {
			_, _, sp, _ := u.proposalRow(f)
			u.goProposal = &proposalGo{space: sp.ID, branch: p.open, until: u.now.Add(2 * time.Minute)}
		}
	}
	u.nextProposal(f)
}

func (u *UI) discardProposal(f *taskField) {
	p := f.proposal
	card, it, _, ok := u.proposalRow(f)
	if !ok {
		u.ClosePopup()
		return
	}
	if len(p.rows) == 1 {
		f.started = true
		u.ClosePopup()
		u.sink.Push(core.RejectCard{CardID: card.ID, At: u.now})
		return
	}
	u.sink.Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID, Off: true})
	u.nextProposal(f)
}

func (u *UI) nextProposal(f *taskField) {
	p := f.proposal
	p.at++
	if p.at < len(p.rows) {
		if card, ok := u.state.Card(p.card); ok {
			if it, ok := card.Item(p.rows[p.at]); ok {
				f.started = true
				u.openProposalRow(p, it)
				return
			}
		}
	}
	f.started = true
	u.ClosePopup()
	if p.kept == 0 {
		u.sink.Push(core.RejectCard{CardID: p.card, At: u.now})
		return
	}
	u.ApproveCard(core.ApproveCard{CardID: p.card, At: u.now})
}

func (u *UI) startAllProposal(f *taskField) {
	u.writeProposalPicks(f)
	f.started = true
	u.ClosePopup()
	u.ApproveCard(core.ApproveCard{CardID: f.proposal.card, At: u.now})
}

func (u *UI) closeProposal(f *taskField) {
	if f.started {
		return
	}
	u.writeProposalPicks(f)
}

func (u *UI) pollProposalGo() {
	g := u.goProposal
	if g == nil {
		return
	}
	if u.now.After(g.until) {
		u.goProposal = nil
		return
	}
	sp, ok := u.state.Space(g.space)
	if !ok {
		u.goProposal = nil
		return
	}
	for i := range sp.Worktrees {
		if wt := &sp.Worktrees[i]; wt.Branch == g.branch && len(wt.Tabs) > 0 {
			u.goProposal = nil
			u.sink.Push(core.SelectTab{ID: wt.Tabs[0].ID})
			return
		}
	}
}

func (u *UI) proposalTitle(f *taskField, name string) string {
	if _, it, _, ok := u.proposalRow(f); ok && inPlace(it) {
		return f.proposal.who + " wants to open " + name + " in " + strings.TrimSpace(f.branch.Text())
	}
	return f.proposal.who + " wants to start " + name + " in a new worktree"
}

func (u *UI) proposalInPlace(f *taskField) bool {
	if f.proposal == nil {
		return false
	}
	_, it, _, ok := u.proposalRow(f)
	return ok && inPlace(it)
}

func proposalPlace(f *taskField) string {
	p := f.proposal
	var parts []string
	if len(p.rows) > 1 {
		parts = append(parts, strconv.Itoa(p.at+1)+" of "+strconv.Itoa(len(p.rows)))
	}
	if p.from != "" {
		parts = append(parts, "from "+p.from)
	}
	return strings.Join(parts, " · ")
}

func (f *taskField) proposalLast() bool {
	return f.proposal == nil || f.proposal.at >= len(f.proposal.rows)-1
}

func (u *UI) proposalSteps(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if f.proposal == nil {
			return layout.Dimensions{}
		}
		card, ok := u.state.Card(f.proposal.card)
		if !ok {
			return layout.Dimensions{}
		}
		var steps []string
		for _, it := range card.Items {
			if proposesStart(it) {
				continue
			}
			steps = append(steps, it.Title)
		}
		if len(steps) == 0 {
			return layout.Dimensions{}
		}
		if f.proposal.review.Clicked(gtx) {
			u.closeProposal(f)
			f.started = true
			u.ClosePopup()
			u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: true})
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, "Before it starts").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.proposal.review, "task-review-steps", "Review Steps…")
					}),
				)
			}),
		}
		for i, s := range steps {
			line := strconv.Itoa(i+1) + ". " + s
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, line)
				l.MaxLines = 1
				return layout.Inset{Top: 2}.Layout(gtx, l.Layout)
			}))
		}
		return layout.Inset{Top: asksheet.Gap}.Layout(gtx, kit.LabelledBox("task-steps", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}))
	}
}

func (u *UI) proposalButtons(gtx layout.Context, f *taskField, stops string) layout.Dimensions {
	p := f.proposal
	if _, _, _, ok := u.proposalRow(f); !ok {
		p.gone = true
	}
	if p.discard.Clicked(gtx) && !p.gone {
		u.discardProposal(f)
		return layout.Dimensions{}
	}
	if p.startAll.Clicked(gtx) && !p.gone {
		u.startAllProposal(f)
		return layout.Dimensions{}
	}
	if p.keepDraft.Clicked(gtx) {
		f.started = true
		u.sink.Push(core.SetTaskDraft{SpaceID: f.space, Text: f.text.Text(), Images: f.images.images})
		u.ClosePopup()
		return layout.Dimensions{}
	}
	if p.gone {
		stops = p.who + " withdrew this start"
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &p.keepDraft, "btn:task-keep-draft", "Keep as My Draft", "", false, "")
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &f.start, "btn:task-start", "Start in Background", "", true, stops)
			}),
		)
	}
	children := []layout.FlexChild{}
	if !f.proposalLast() {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &p.startAll, "btn:task-start-all", "Start All "+strconv.Itoa(len(p.rows))+" as Proposed", "", false, stops)
			}),
			kit.Hspace(theme.Pad))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.taskButton(gtx, &p.discard, "btn:task-discard", "Discard", "", false, "")
		}),
		kit.Hspace(theme.Pad))
	if f.proposalLast() {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &f.open, "btn:task-open", "Start and Open", uiview.SubmitHint(), false, stops)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &f.start, "btn:task-start", "Start in Background", keymap.Spell("↩"), true, stops)
			}))
	} else {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.taskButton(gtx, &f.start, "btn:task-start", "Next", keymap.Spell("↩"), true, stops)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
