package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

type rowSection struct {
	name          string
	lines         func(u *UI, x *uiview.RowView) []uiview.MergeLine
	full          func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions
	shows         func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool
	field         string
	whole, opened bool
}

type lookParts struct {
	kind          string
	prefix, value string
	mono          bool
	sub           string
	aside         string
	opens         bool
	lost          []asksheet.Fact
	caution       bool
}

type kindSpec struct {
	sections []rowSection
	nothing  string
	row      func(u *UI, gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions
	decided  bool
	step     func(u *UI, gtx layout.Context, c *shipview.ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions
	prompt   bool
	look     func(u *UI, x *uiview.RowView) lookParts
	ownLook  bool
}

func (u *UI) lookSections(card core.ApprovalCard, it core.ApprovalItem) []rowSection {
	shown := u.sectionsShown(card, it)
	if kindSpecOf(it.Kind).look == nil {
		return shown
	}
	var drawn []rowSection
	for _, s := range shown {
		if s.whole || s.opened && u.RowOf(card, it, true).Described {
			drawn = append(drawn, s)
		}
	}
	return drawn
}

func (u *UI) AskDiffOpen(card core.ApprovalCard) bool {
	for _, it := range card.Items {
		if kindSpecOf(it.Kind).look == nil || !u.RowOf(card, it, true).Described {
			continue
		}
		for _, s := range u.sectionsShown(card, it) {
			if s.opened {
				return true
			}
		}
	}
	return false
}

var kindSpecs map[core.ApprovalKind]kindSpec

func init() {
	kindSpecs = map[core.ApprovalKind]kindSpec{
		core.KindUseSpace:           {sections: useSections, row: (*UI).useRowByKind, look: useLook},
		core.KindAddRemote:          {sections: remoteSections, look: remoteLook},
		core.KindCreateWorktree:     {sections: append(append([]rowSection(nil), worktreeSections...), askedSections...), row: (*UI).worktreeOnCard, look: worktreeLook},
		core.KindReply:              {sections: replySections, row: (*UI).postOnCard, decided: true, ownLook: true},
		core.KindComment:            {sections: commentSections, row: (*UI).postOnCard, decided: true, ownLook: true},
		core.KindReview:             {sections: reviewSections, row: (*UI).reviewRow, decided: true, ownLook: true},
		core.KindMergePR:            {sections: mergePRSections, look: (*UI).mergeLook},
		core.KindRequestReview:      {sections: requestReviewSections, look: (*UI).requestReviewLook},
		core.KindSendPrompt:         {sections: promptSections, look: (*UI).promptLook},
		core.KindRestartAgent:       {sections: restartSections, look: (*UI).restartLook},
		core.KindMoveAccount:        {sections: moveAccountSections, look: (*UI).moveAccountLook},
		core.KindMoveAgent:          {sections: moveAgentSections, look: (*UI).moveAgentLook},
		core.KindSetBudget:          {sections: budgetSections, look: (*UI).budgetLook},
		core.KindKillAgent:          {sections: killSections, look: (*UI).killLook},
		core.KindCloseTab:           {sections: closeTabSections, look: (*UI).closeTabLook},
		core.KindRename:             {nothing: "the old name and the new one are its title: nothing else changes", look: titleLook},
		core.KindFormatFile:         {nothing: "the file is its title, its formatter and worktree its line: nothing else changes", look: titleLook},
		core.KindRemoveWorktree:     {sections: removeSections, look: (*UI).removeLook},
		core.KindMoveChanges:        {sections: moveChangesSections, look: (*UI).moveChangesLook},
		core.KindRollback:           {sections: filesToolSections, look: (*UI).rollbackLook},
		core.KindTrackFiles:         {sections: filesToolSections, look: (*UI).factsLook},
		core.KindUpdateWorktree:     {sections: placeToolSections, look: (*UI).factsLook},
		core.KindRewriteCommits:     {sections: rewriteToolSections, look: (*UI).factsLook},
		core.KindUpdatePR:           {sections: prToolSections, look: (*UI).factsLook},
		core.KindRunCI:              {sections: placeToolSections, look: (*UI).factsLook},
		core.KindUpdateIssue:        {sections: issueToolSections, look: (*UI).factsLook},
		core.KindOpenIssue:          {sections: issueToolSections, look: (*UI).factsLook},
		core.KindShareFeedback:      {sections: feedbackSections, look: (*UI).factsLook},
		core.KindStarBento:          {sections: starSections, look: (*UI).factsLook},
		core.KindOpenTab:            {sections: openTabSections, look: (*UI).openTabLook},
		core.KindInterrupt:          {sections: handSections, look: (*UI).factsLook},
		core.KindCloseSpace:         {sections: handSections, look: (*UI).factsLook},
		core.KindMark:               {sections: markSections, look: (*UI).markLook},
		core.KindRunOnMac:           {sections: runSections, look: (*UI).runLook},
		core.KindRestore:            {sections: handSections, look: (*UI).factsLook},
		core.KindAddRemEnv:          {sections: handSections, look: (*UI).factsLook},
		core.KindRemoveRemEnv:       {sections: handSections, look: (*UI).factsLook},
		core.KindUpdateRemEnv:       {sections: handSections, look: (*UI).factsLook},
		core.KindSetRemEnvFolder:    {sections: handSections, look: (*UI).factsLook},
		core.KindRemoveRemEnvServer: {sections: handSections, look: (*UI).serverRemovalLook},
		core.KindSpaceFile:          {sections: spaceFileSections, look: (*UI).spaceFileLook},
		core.KindReviewRule:         {sections: reviewRuleSections, look: (*UI).reviewRuleLook},
		core.KindSetSetting:         {sections: settingSections, look: (*UI).setSettingLook},
		core.KindChangeSetting:      {sections: changeSettingSections, row: (*UI).lookSettingRow, ownLook: true},
		core.KindPermission:         {sections: permissionSections, look: (*UI).permissionLook},
		core.KindTool:               {sections: toolSections, look: (*UI).toolLook},
		core.KindTakeBack:           {sections: takeBackSections, look: (*UI).takeBackLook},
		core.KindFolderRead:         {sections: folderReadSections},
		core.KindCommit:             {sections: commitStepSections, step: (*UI).ShipCommitBody},
		core.KindNewBranch:          {sections: newBranchStepSections, step: (*UI).ShipNewBranchBody},
		core.KindPull:               {sections: pullStepSections, step: (*UI).ShipPullBody},
		core.KindPush:               {sections: pushStepSections, step: (*UI).ShipPushBody},
		core.KindOpenPR:             {sections: prStepSections, step: (*UI).ShipPRBody},
		core.KindShipReply:          {sections: replyStepSections, step: (*UI).ShipReplyBody},
		core.KindMergeOn:            {sections: mergeStepSections, step: (*UI).ShipMergeBody},
		core.KindMCPCall:            {sections: mcpSections, prompt: true},
	}
}

func titleLook(u *UI, x *uiview.RowView) lookParts {
	it := x.It
	it.Title = u.state.ItemTitleNow(x.Card, it)
	return lookParts{value: lookTitle(it)}
}

func kindSpecOf(k core.ApprovalKind) kindSpec { return kindSpecs[k] }

func (u *UI) sectionsShown(card core.ApprovalCard, it core.ApprovalItem) []rowSection {
	all := kindSpecOf(it.Kind).sections
	hidden := false
	for _, s := range all {
		if s.shows != nil && !s.shows(u, card, it) {
			hidden = true
		}
	}
	if !hidden {
		return all
	}
	shown := make([]rowSection, 0, len(all))
	for _, s := range all {
		if s.shows == nil || s.shows(u, card, it) {
			shown = append(shown, s)
		}
	}
	return shown
}

func (u *UI) SectionFields(card core.ApprovalCard, it core.ApprovalItem) []string {
	var out []string
	for _, s := range kindSpecOf(it.Kind).sections {
		if s.field != "" && (s.shows == nil || s.shows(u, card, it)) {
			out = append(out, s.field)
		}
	}
	return out
}

func (u *UI) RowSections(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, wide bool) layout.Widget {
	return u.rowSectionsExcept(card, it, r, id, wide)
}

func (u *UI) rowSectionsExcept(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, wide bool, except ...string) layout.Widget {
	return u.sectionsOf(&uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: wide}, except...)
}

func (u *UI) sectionsOf(x *uiview.RowView, except ...string) layout.Widget {
	card, it := x.Card, x.It
	looked := x.KindW > 0 && kindSpecOf(it.Kind).look != nil
	secs := slices.DeleteFunc(slices.Clone(u.sectionsShown(card, it)), func(s rowSection) bool {
		return s.lines == nil && s.full == nil || slices.Contains(except, s.name) || looked && !s.whole && !(s.opened && x.R != nil && x.R.Described)
	})
	if len(secs) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(secs))
		for i := range secs {
			s := secs[i]
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.section(gtx, x, s)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) section(gtx layout.Context, x *uiview.RowView, s rowSection) layout.Dimensions {
	return u.Area(x.SecID(s.name, ""), func(gtx layout.Context) layout.Dimensions {
		if s.full != nil && (x.Wide || s.lines == nil) {
			return s.full(u, gtx, x)
		}
		if s.lines == nil {
			return layout.Dimensions{}
		}
		lines := s.lines(u, x)
		children := make([]layout.FlexChild, 0, len(lines))
		for _, l := range lines {
			l := l
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if x.KindW > 0 {
					f := asksheet.Fact{Kind: l.Name, Value: l.Text, Caution: l.State == forge.StepTodo}
					return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return asksheet.DrawFact(u.MenusOf(), gtx, &f, x.SecID(s.name, l.Id), x.It.Off, x.KindW)
					})
				}
				return u.MergeLineRow(gtx, x.SecID(s.name, l.Id), l)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) rowAgent(it core.ApprovalItem) (core.Agent, core.Pane, bool) {
	ag, ok := u.state.Agent(core.ID(it.Param("agent")))
	if !ok {
		return core.Agent{}, core.Pane{}, false
	}
	_, _, pane, ok := u.state.Pane(ag.PaneID)
	return ag, pane, ok
}

func (u *UI) agentIn(ag core.Agent) string {
	if wt, ok := u.state.Worktree(ag.WorktreeID); ok {
		return ag.Name + " in " + u.placeIn(wt)
	}
	return ag.Name
}

func (u *UI) placeIn(wt core.Worktree) string {
	if sp, ok := u.state.SpaceOfWorktree(wt.ID); ok {
		return sp.Name + " / " + wt.DisplayName()
	}
	return wt.DisplayName()
}

func (u *UI) agentNowLine(ag core.Agent, stops string) uiview.MergeLine {
	words := uiview.UpperFirst(u.agentIn(ag)) + " is " + u.agentDoing(ag)
	if ag.Status == core.Working && stops != "" {
		return uiview.WarnLine("doing", "Now", words+": "+stops)
	}
	return uiview.FactLine("doing", "Now", words)
}

func (u *UI) agentDoing(ag core.Agent) string {
	switch ag.Status {
	case core.Working:
		return "working: " + u.ActivityText(ag, u.now)
	case core.Blocked:
		return "waiting for you at a permission prompt"
	}
	if u.state.WaitKindOf(&ag) == core.WaitCard {
		return "waiting for you on its card"
	}
	return "at its prompt · " + u.ActivityText(ag, u.now)
}

func (u *UI) agentMay(pane core.Pane) (string, bool) {
	r := u.PaneRuns(pane)
	return shipview.RunsInWords(r.Sb, pane.Sandbox.SkipsPermissions || !r.Sb.On() && pane.Sandbox.Unsandboxed)
}

var promptSections = []rowSection{
	{name: "items", whole: true, shows: shipShows(shipview.IsPRSendRow), full: (*UI).PrSendItemsSection},
	{name: "text", field: "text", whole: true, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		if core.IsPRSend(x.It) {
			return u.rowField(gtx, x, uiview.ParamField{Key: "text", Label: "Text", Multi: true})
		}
		return u.rowField(gtx, x, uiview.ParamField{Key: "text", Label: "Prompt", Multi: true})
	}},
	promptNotesSection,
	{name: "target", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, pane, ok := u.rowAgent(x.It)
		if !ok {
			return []uiview.MergeLine{uiview.WarnLine("gone", "Agent", "its agent is gone: nothing would be typed")}
		}
		may, amber := u.agentMay(pane)
		lines := []uiview.MergeLine{u.agentNowLine(ag, "")}
		if amber {
			return append(lines, uiview.WarnLine("may", "Runs", may))
		}
		return append(lines, uiview.FactLine("may", "Runs", may))
	}},
	{name: "lands", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, _, ok := u.rowAgent(x.It)
		if !ok {
			return nil
		}
		return []uiview.MergeLine{uiview.FactLine("when", "Typed", u.PrSendLands(x.It, ag))}
	}},
	{name: "elsewhere", lines: promptElsewhereLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.ParamAskedBy) != ""
	}},
}

func promptElsewhereLines(u *UI, x *uiview.RowView) []uiview.MergeLine {
	from := "An agent of another space"
	if by := core.ID(x.It.Param(core.ParamAskedBy)); by != "" {
		name := "the agent"
		if ag, ok := u.state.AgentForPane(by); ok && ag.Name != "" {
			name = ag.Name
		}
		if sp, wt, _, ok := u.state.Pane(by); ok {
			from = name + " in " + sp.Name + " / " + uiview.AgentBranch(wt)
		}
	}
	lines := []uiview.MergeLine{uiview.FactLine("asked-by", "From", from+" asks; it hears only that the prompt was sent, nothing of the reply")}
	ag, _, ok := u.rowAgent(x.It)
	if !ok {
		return lines
	}
	to, wt, _, _ := u.state.Pane(ag.PaneID)
	return append([]uiview.MergeLine{uiview.FactLine("lands-in", "Gets it", ag.Name+" in "+to.Name+" / "+uiview.AgentBranch(wt)+" gets it in its own conversation, "+core.RunsWords(to.Sandbox)+": it works as "+uiview.PossessiveOf(to.Name)+" agent, on "+uiview.PossessiveOf(to.Name)+" sign-ins")}, lines...)
}

func (u *UI) LandsWords(ag core.Agent) string {
	behind := ""
	if n := u.OutboxSays(ag, u.Now()).Waits; n > 0 {
		behind = " · after the " + kit.Plural(n, "message", "messages") + " in its outbox"
	}
	switch {
	case !uiview.TakesPrompts(u.Pulls(), ag.PaneID):
		return "never: " + core.TakesNoPromptWords(ag.Name)
	case ag.Refused != nil:
		return "once you send it: its last turn was refused, so it is kept in its outbox"
	case !ag.Ready:
		return "once " + ag.Name + " has started and reported in" + behind
	case ag.Held():
		return "after you answer its prompt" + behind
	case ag.Unsent:
		return "once you send what you are typing in its input" + behind
	case ag.OutboxHeld:
		return "after your next prompt's turn: you stopped its turn" + behind
	case ag.Status == core.Working:
		return "when its turn ends" + behind
	}
	return "at once: it is at its prompt" + behind
}

func (u *UI) landsShort(ag core.Agent) string {
	if len(ag.Outbox) == 0 && ag.Ready && !ag.Held() && !ag.Unsent && !ag.OutboxHeld {
		if ag.Status == core.Working {
			return "works: typed when its turn ends"
		}
		return "at its prompt"
	}
	return "typed " + u.LandsWords(ag)
}

var restartSections = []rowSection{
	{name: "changes", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, pane, ok := u.rowAgent(x.It)
		if !ok {
			return []uiview.MergeLine{uiview.WarnLine("gone", "Agent", "its agent is gone")}
		}
		sp, _ := u.state.Space(ag.SpaceID)
		var lines []uiview.MergeLine
		switch x.It.Param("sandbox") {
		case "without":
			lines = append(lines, uiview.WarnLine("sandbox", "Sandbox", "none: it runs as you on this Mac, with every file you can reach, your network and your credentials, until it is restarted in its sandbox"))
		case "in_its_sandbox":
			lines = append(lines, uiview.OkLine("sandbox", "Sandbox", "back in "+sp.Name+"'s sandbox"))
		}
		if parts := u.RestartChanges(sp, pane, ag); len(parts) > 0 {
			return append(lines, uiview.FactLine("command", "Command", "a new agent would get "+strings.Join(parts, ", ")))
		}
		return append(lines, uiview.FactLine("command", "Command", "the same command as now: it runs what a new agent of "+sp.Name+" gets"))
	}},
	{name: "conversation", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		when := "after its turn ends"
		if x.It.Param("when") == "now" {
			when = "now: a turn under way stops"
		}
		if x.It.Param("new_conversation") == "true" {
			return []uiview.MergeLine{uiview.FactLine("conversation", "Restarts", when+" · in a new conversation; the old one is kept and can be resumed")}
		}
		return []uiview.MergeLine{uiview.FactLine("conversation", "Restarts", when+" · its conversation resumes where it was")}
	}},
}

var moveAgentSections = []rowSection{
	{name: "place", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, _, ok := u.rowAgent(x.It)
		if !ok {
			return nil
		}
		_, own, _, _ := u.state.Pane(ag.PaneID)
		from, to := u.state.PlaceName(own.RemEnv), u.state.PlaceName(core.ID(x.It.Param("place")))
		left := core.MoveLeavesWords(x.It.Param("remove_there"), from, "once "+agentName(ag)+" runs on "+to)
		return []uiview.MergeLine{
			uiview.FactLine("from", "From", from),
			uiview.FactLine("to", "To", to+" · on "+x.It.Param("branch")+", with its conversation, its uncommitted files and the files git ignores"),
			uiview.FactLine("left", "Leaves", left),
		}
	}},
}

var moveAccountSections = []rowSection{
	{name: "usage", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, _, ok := u.rowAgent(x.It)
		if !ok {
			return nil
		}
		from, _ := u.state.PaneAccount(ag.PaneID)
		to, _ := u.state.Account(core.ID(x.It.Param("account")))
		return []uiview.MergeLine{
			uiview.FactLine("from", "From", from.Name+" · "+u.usageWords(from)),
			uiview.FactLine("to", "To", to.Name+" · "+u.usageWords(to)),
		}
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		ag, _, ok := u.rowAgent(x.It)
		if !ok {
			return layout.Dimensions{}
		}
		from, _ := u.state.PaneAccount(ag.PaneID)
		to, _ := u.state.Account(core.ID(x.It.Param("account")))
		account := func(word string, a core.Account) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, word+" "+a.Name).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.UsageMeters(gtx, a, u.state.AccountMeter(a.ID))
						})
					}),
				)
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, account("From", from), account("To", to))
	}},
	{name: "pays", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		to, _ := u.state.Account(core.ID(x.It.Param("account")))
		return []uiview.MergeLine{uiview.FactLine("pays", "Pays", to.Name+" pays for its requests from then on; its conversation stays")}
	}},
}

func (u *UI) usageWords(a core.Account) string {
	m := u.state.AccountMeter(a.ID)
	if len(m.Limits) == 0 {
		return u.AccountNoMeter(a, m, u.now)
	}
	most := usage.LiveLimit(m.Limits[0], u.now)
	for _, l := range m.Limits[1:] {
		if l := usage.LiveLimit(l, u.now); l.Percent > most.Percent {
			most = l
		}
	}
	s := fmt.Sprintf("%d%% of %s", int(most.Percent), most.Name())
	if !most.ResetsAt.IsZero() {
		s += " · resets " + core.FormatReset(most.ResetsAt, u.now)
	}
	return s
}

var killSections = []rowSection{
	{name: "doing", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, _, ok := u.rowAgent(x.It)
		if !ok {
			return []uiview.MergeLine{uiview.FactLine("gone", "Now", "its agent is gone already")}
		}
		return []uiview.MergeLine{u.agentNowLine(ag, "killing stops it mid-way")}
	}},
	{name: "goes", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		ag, _, ok := u.rowAgent(x.It)
		if !ok {
			return nil
		}
		return []uiview.MergeLine{u.agentGoes(ag, u.paneWaiting(ag.PaneID), u.killCloses(ag), "its "+u.killCloses(ag)+" closes and its process stops")}
	}},
}

func (u *UI) killCloses(ag core.Agent) string {
	if _, _, tab, _ := u.state.PanePlace(ag.PaneID); tab != nil && len(tab.Panes) > 1 {
		return "pane"
	}
	return "tab"
}

func (u *UI) agentGoes(ag core.Agent, waiting []core.OutboxItem, closes, what string) uiview.MergeLine {
	var parts []string
	if c, ok := u.state.CardOf(ag.PaneID); ok && c.Open() {
		parts = append(parts, "its card ("+kit.LowerFirst(u.CardTitle(c))+") is withdrawn")
	}
	parts = append(parts, core.TabCloseSays(waiting, "the "+closes)...)
	if len(parts) == 0 {
		return uiview.FactLine("goes", "Goes", what+": no card of its waits, its outbox is empty")
	}
	return uiview.WarnLine("goes", "Goes", what+"; "+uiview.AndWords(parts))
}

func (u *UI) paneWaiting(id core.ID) []core.OutboxItem {
	_, _, p, ok := u.state.Pane(id)
	if !ok {
		return nil
	}
	return u.state.WaitingAt([]core.Pane{p})
}

var closeTabSections = []rowSection{
	{name: "turn", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		_, tab, ok := u.TabByID(core.ID(x.It.Param("tab")))
		if !ok {
			return []uiview.MergeLine{uiview.FactLine("gone", "Now", "the tab is gone already")}
		}
		ag, has := u.state.AgentForPane(tab.Active().ID)
		if !has {
			return []uiview.MergeLine{uiview.FactLine("turn", "Now", "no agent runs in it")}
		}
		return []uiview.MergeLine{u.agentNowLine(ag, "closing stops its turn")}
	}},
	{name: "back", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		_, tab, ok := u.TabByID(core.ID(x.It.Param("tab")))
		if !ok {
			return nil
		}
		back := "Undo on its balloon for 10 s"
		if k := u.Hint(keymap.ReopenClosedTab); k != "" {
			back += ", then " + k + " reopens it"
		}
		if ag, has := u.state.AgentForPane(tab.Active().ID); has {
			back += ", its conversation resumed"
			return []uiview.MergeLine{uiview.FactLine("back", "Back", back), u.agentGoes(ag, u.state.WaitingAt(tab.Panes), "tab", "its process lives on for the grace period")}
		}
		return []uiview.MergeLine{uiview.FactLine("back", "Back", back+" in its folder")}
	}},
}

func (u *UI) rowWorktree(it core.ApprovalItem) (core.Worktree, bool) {
	return u.state.Worktree(core.ID(it.Param("worktree")))
}

func (u *UI) uncommittedFiles(wt core.ID) ([]string, bool) {
	if u.changes == nil {
		return nil, false
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(ch.Files))
	for _, f := range ch.Files {
		out = append(out, f.Path)
	}
	return out, true
}

func someOf(names []string, noun, nouns string) string {
	const listed = 3
	if len(names) <= listed {
		return uiview.AndWords(names)
	}
	return strings.Join(names[:listed], ", ") + " and " + kit.Plural(len(names)-listed, "more "+noun, "more "+nouns)
}

var removeSections = []rowSection{
	{name: "files", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		wt, ok := u.rowWorktree(x.It)
		if !ok {
			return []uiview.MergeLine{uiview.FactLine("gone", "Files", "the worktree is gone already")}
		}
		files, read := u.uncommittedFiles(wt.ID)
		if !read {
			return []uiview.MergeLine{uiview.FactLine("files", "Files", "reading its status…")}
		}
		left, after := x.Card.UncommittedAfter(x.It.ID, files)
		switch {
		case len(left) == 0 && after > 0:
			return []uiview.MergeLine{uiview.OkLine("files", "Files", core.UncommittedWords(nil, after))}
		case len(left) == 0:
			return []uiview.MergeLine{uiview.OkLine("files", "Files", "nothing uncommitted")}
		}
		return []uiview.MergeLine{{Id: "files", Name: "Files", State: forge.StepFailed, Ink: theme.Danger, Max: 3,
			Text: core.UncommittedWords(left, after) + " · bento asks again before it discards them"}}
	}},
	{name: "commits", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		wt, ok := u.rowWorktree(x.It)
		if !ok {
			return nil
		}
		f, read := u.FreshnessOf(wt.ID)
		if !read || !f.Known {
			return []uiview.MergeLine{uiview.FactLine("commits", "Commits", "not read yet")}
		}
		unpushed := f.Unpushed()
		keeps := "they stay on its branch " + wt.Branch
		if x.It.Param("delete_branch") == "true" {
			keeps = "the branch is deleted with them"
		}
		if unpushed == 0 {
			return []uiview.MergeLine{uiview.OkLine("commits", "Commits", "every commit is on its remote")}
		}
		line := uiview.WarnLine("commits", "Commits", kit.Plural(unpushed, "commit", "commits")+" not pushed: "+keeps)
		if x.It.Param("delete_branch") == "true" {
			line.State, line.Ink = forge.StepFailed, theme.Danger
		}
		return []uiview.MergeLine{line}
	}},
	{name: "agents", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		wt, ok := u.rowWorktree(x.It)
		if !ok {
			return nil
		}
		var working, others []string
		for _, ag := range u.state.Agents {
			if ag.WorktreeID != wt.ID {
				continue
			}
			if ag.Status == core.Working {
				working = append(working, ag.Name+" (working)")
			} else {
				others = append(others, ag.Name)
			}
		}
		tabs := "its " + kit.Plural(len(wt.Tabs), "tab", "tabs") + " close"
		if len(wt.Tabs) == 1 {
			tabs = "its tab closes"
		}
		all := append(working, others...)
		switch {
		case len(all) == 0:
			return []uiview.MergeLine{uiview.FactLine("agents", "Tabs", tabs+"; no agent runs there")}
		case len(working) > 0:
			return []uiview.MergeLine{uiview.WarnLine("agents", "Tabs", tabs+" and "+agentsStop(all)+": a turn under way stops")}
		}
		return []uiview.MergeLine{uiview.FactLine("agents", "Tabs", tabs+" and "+agentsStop(all))}
	}},
	{name: "waiting", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		wt, ok := u.rowWorktree(x.It)
		if !ok {
			return nil
		}
		says := core.WaitingGoesSays(u.state.WaitingIn(wt), "the worktree")
		if says == "" {
			return nil
		}
		return []uiview.MergeLine{uiview.WarnLine("waiting", "Waiting", says)}
	}},
	{name: "pr", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		wt, ok := u.rowWorktree(x.It)
		if !ok || u.pulls == nil {
			return []uiview.MergeLine{uiview.FactLine("pr", "PR", "none known")}
		}
		w := u.WordsOf(wt.ID)
		pr, has := u.pulls.PRForBranch(wt.ID)
		if !has {
			return []uiview.MergeLine{uiview.FactLine("pr", w.Short, "no "+w.PR+" for "+wt.Branch)}
		}
		if pr.Open() {
			return []uiview.MergeLine{uiview.FactLine("pr", w.Short, w.Ref(pr.Number)+" "+pr.Title+" stays open on "+w.Site)}
		}
		return []uiview.MergeLine{uiview.OkLine("pr", w.Short, w.Ref(pr.Number)+" "+pr.Title+" is "+strings.ToLower(pr.State))}
	}},
}

func agentsStop(names []string) string {
	if len(names) == 1 {
		return names[0] + " stops"
	}
	return kit.Plural(len(names), "agent", "agents") + " stop: " + strings.Join(capped(names, 5), ", ")
}

var moveChangesSections = []rowSection{
	{name: "files", opened: true, lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		return u.movedFileLines(x)
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.movedFiles(gtx, x)
	}},
	{name: "base", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		wt, ok := u.rowWorktree(x.It)
		if !ok {
			return []uiview.MergeLine{uiview.FactLine("gone", "Base", "the worktree is gone")}
		}
		if into, ok := u.state.Worktree(core.ID(x.It.Param("into"))); ok {
			return []uiview.MergeLine{uiview.FactLine("base", "Into", "the files leave "+wt.DisplayName()+" and arrive uncommitted in "+into.DisplayName()+"; its agent is told. A file changed there already moves nothing")}
		}
		base := x.It.Param("base")
		if base == "" {
			base = wt.Branch + "'s commit now"
		}
		return []uiview.MergeLine{uiview.FactLine("base", "Base", x.It.Param("branch")+" starts from "+base+"; the files leave "+wt.DisplayName()+" and keep their changes there")}
	}},
	{name: "agent", shows: func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.MoveParamAgent) != ""
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		on := x.It.Param(core.MoveParamAgent) == "true"
		return u.rowTickLine(gtx, x, "agent", on, moveAgentWords, moveAgentWhy(u.SpaceOfWorktree(core.ID(x.It.Param("worktree"))).Name, x.It.Param("branch"), on))
	}},
}

const moveAgentWords = "Open an agent tab in the new worktree"

func moveAgentWhy(space, branch string, on bool) string {
	if !on {
		return branch + " gets the files and no tab"
	}
	who := "A new agent"
	if space != "" {
		who += " of " + space
	}
	return who + " starts in " + branch + " and waits at its prompt, nothing typed · your view stays here"
}

var changeSettingSections = []rowSection{
	{name: "change"},
}

var settingSections = []rowSection{
	{name: "setting", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		what := x.It.Param(core.SettingParamWhat)
		if what == "" {
			what = "bento's setting " + x.It.Param("key")
		}
		lines := []uiview.MergeLine{uiview.FactLine("what", "Setting", what)}
		if old := x.It.Param(core.SettingParamOld); old != "" || x.It.Param("value") != "" {
			lines = append(lines, uiview.FactLine("change", "Change", kit.CmpOr(old, "(default)")+" → "+kit.CmpOr(x.It.Param("value"), "(default)")))
		}
		return lines
	}},
}

var mcpSections = []rowSection{
	{name: "call"},
}

type drawnText struct {
	card, item core.ID
	key, text  string
}

func (u *UI) NoteDrawn(card, item core.ID, key, text string) {
	if u.drawnAt != u.frameN {
		u.drawnAt, u.drawnTexts = u.frameN, u.drawnTexts[:0]
	}
	u.drawnTexts = append(u.drawnTexts, drawnText{card: card, item: item, key: key, text: text})
}
