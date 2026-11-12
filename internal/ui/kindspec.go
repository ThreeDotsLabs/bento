package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type rowView struct {
	card  core.ApprovalCard
	it    core.ApprovalItem
	r     *approvalRow
	id    string
	wide  bool
	words *continueRowWords
}

func (x *rowView) secID(name, line string) string {
	label := func() string {
		if line == "" {
			return x.id + ":sec:" + name
		}
		return x.id + ":sec:" + name + ":" + line
	}
	if x.r == nil {
		return label()
	}
	if x.r.secFor != x.id {
		x.r.secFor, x.r.secIDs = x.id, map[[2]string]string{}
	}
	k := [2]string{name, line}
	id, ok := x.r.secIDs[k]
	if !ok {
		id = label()
		x.r.secIDs[k] = id
	}
	return id
}

type rowSection struct {
	name  string
	lines func(u *UI, x *rowView) []mergeLine
	full  func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions
	shows func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool
	field string
}

type kindSpec struct {
	sections []rowSection
	nothing  string
	row      func(u *UI, gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions
	decided  bool
	step     func(u *UI, gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions
	prompt   bool
}

var kindSpecs map[core.ApprovalKind]kindSpec

func init() {
	kindSpecs = map[core.ApprovalKind]kindSpec{
		core.KindUseSpace:       {sections: useSections, row: (*UI).useOnCard},
		core.KindAddRemote:      {sections: remoteSections},
		core.KindCreateWorktree: {sections: worktreeSections, row: (*UI).worktreeOnCard},
		core.KindReply:          {sections: replySections, row: (*UI).postOnCard, decided: true},
		core.KindComment:        {sections: commentSections, row: (*UI).postOnCard, decided: true},
		core.KindReview:         {sections: reviewSections, row: (*UI).reviewOnCard, decided: true},
		core.KindMergePR:        {sections: mergePRSections},
		core.KindRequestReview:  {sections: requestReviewSections},
		core.KindSendPrompt:     {sections: promptSections},
		core.KindRestartAgent:   {sections: restartSections},
		core.KindMoveAccount:    {sections: moveAccountSections},
		core.KindKillAgent:      {sections: killSections},
		core.KindCloseTab:       {sections: closeTabSections},
		core.KindRename:         {nothing: "the old name and the new one are its title: nothing else changes"},
		core.KindRemoveWorktree: {sections: removeSections},
		core.KindMoveChanges:    {sections: moveChangesSections},
		core.KindSpaceFile:      {sections: spaceFileSections},
		core.KindReviewRule:     {sections: reviewRuleSections},
		core.KindSetSetting:     {sections: settingSections},
		core.KindChangeSetting:  {sections: changeSettingSections, row: (*UI).settingChangeOnCard},
		core.KindPermission:     {sections: permissionSections, row: (*UI).permissionOnCard},
		core.KindTool:           {sections: toolSections},
		core.KindTakeBack:       {sections: takeBackSections},
		core.KindCommit:         {sections: commitStepSections, step: (*UI).shipCommitBody},
		core.KindPull:           {sections: pullStepSections, step: (*UI).shipPullBody},
		core.KindPush:           {sections: pushStepSections, step: (*UI).shipPushBody},
		core.KindOpenPR:         {sections: prStepSections, step: (*UI).shipPRBody},
		core.KindShipReply:      {sections: replyStepSections, step: (*UI).shipReplyBody},
		core.KindMergeOn:        {sections: mergeStepSections, step: (*UI).shipMergeBody},
		core.KindMCPCall:        {sections: mcpSections, prompt: true},
	}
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

func (u *UI) sectionFields(card core.ApprovalCard, it core.ApprovalItem) []string {
	var out []string
	for _, s := range kindSpecOf(it.Kind).sections {
		if s.field != "" && (s.shows == nil || s.shows(u, card, it)) {
			out = append(out, s.field)
		}
	}
	return out
}

func (u *UI) rowSections(card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string, wide bool) layout.Widget {
	return u.rowSectionsExcept(card, it, r, id, wide)
}

func (u *UI) rowSectionsExcept(card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string, wide bool, except ...string) layout.Widget {
	secs := slices.DeleteFunc(slices.Clone(u.sectionsShown(card, it)), func(s rowSection) bool {
		return s.lines == nil && s.full == nil || slices.Contains(except, s.name)
	})
	if len(secs) == 0 {
		return nil
	}
	x := &rowView{card: card, it: it, r: r, id: id, wide: wide}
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

func (u *UI) section(gtx layout.Context, x *rowView, s rowSection) layout.Dimensions {
	return u.area(x.secID(s.name, ""), func(gtx layout.Context) layout.Dimensions {
		if s.full != nil && (x.wide || s.lines == nil) {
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
				return u.mergeLineRow(gtx, x.secID(s.name, l.id), l)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func factLine(id, name, text string) mergeLine {
	return mergeLine{id: id, name: name, text: text, state: github.StepInfo, max: 3}
}

func warnLine(id, name, text string) mergeLine {
	return mergeLine{id: id, name: name, text: text, state: github.StepTodo, ink: theme.Batch, max: 3}
}

func okLine(id, name, text string) mergeLine {
	return mergeLine{id: id, name: name, text: text, state: github.StepOK, max: 3}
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
		return ag.Name + " in " + wt.DisplayName()
	}
	return ag.Name
}

func (u *UI) agentNowLine(ag core.Agent, stops string) mergeLine {
	words := upperFirst(u.agentIn(ag)) + " is " + u.agentDoing(ag)
	if ag.Status == core.Working && stops != "" {
		return warnLine("doing", "Now", words+": "+stops)
	}
	return factLine("doing", "Now", words)
}

func (u *UI) agentDoing(ag core.Agent) string {
	switch ag.Status {
	case core.Working:
		return "working: " + u.activityText(ag, u.now)
	case core.Blocked:
		return "waiting for you at a permission prompt"
	}
	if u.state.WaitKindOf(&ag) == core.WaitCard {
		return "waiting for you on its card"
	}
	return "at its prompt · " + u.activityText(ag, u.now)
}

func (u *UI) agentMay(pane core.Pane) (string, bool) {
	r := u.paneRuns(pane)
	return runsInWords(r.sb, pane.Sandbox.SkipsPermissions || !r.sb.On() && pane.Sandbox.Unsandboxed)
}

var promptSections = []rowSection{
	{name: "text", field: "text", full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		return u.rowField(gtx, x, paramField{"text", "Prompt", true})
	}},
	{name: "target", lines: func(u *UI, x *rowView) []mergeLine {
		ag, pane, ok := u.rowAgent(x.it)
		if !ok {
			return []mergeLine{warnLine("gone", "Agent", "its agent is gone: nothing would be typed")}
		}
		may, amber := u.agentMay(pane)
		lines := []mergeLine{u.agentNowLine(ag, "")}
		if amber {
			return append(lines, warnLine("may", "Runs", may))
		}
		return append(lines, factLine("may", "Runs", may))
	}},
	{name: "lands", lines: func(u *UI, x *rowView) []mergeLine {
		ag, _, ok := u.rowAgent(x.it)
		if !ok {
			return nil
		}
		return []mergeLine{factLine("when", "Typed", u.landsWords(ag))}
	}},
}

func (u *UI) landsWords(ag core.Agent) string {
	behind := ""
	if n := len(ag.Outbox); n > 0 {
		behind = " · after the " + plural(n, "message", "messages") + " in its outbox"
	}
	switch {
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

var restartSections = []rowSection{
	{name: "changes", lines: func(u *UI, x *rowView) []mergeLine {
		ag, pane, ok := u.rowAgent(x.it)
		if !ok {
			return []mergeLine{warnLine("gone", "Agent", "its agent is gone")}
		}
		sp, _ := u.state.Space(ag.SpaceID)
		var lines []mergeLine
		switch x.it.Param("sandbox") {
		case "without":
			lines = append(lines, warnLine("sandbox", "Sandbox", "none: it runs as you on this Mac, with every file you can reach, your network and your credentials, until it is restarted in its sandbox"))
		case "in_its_sandbox":
			lines = append(lines, okLine("sandbox", "Sandbox", "back in "+sp.Name+"'s sandbox"))
		}
		if parts := u.restartChanges(sp, pane, ag); len(parts) > 0 {
			return append(lines, factLine("command", "Command", "a new agent would get "+strings.Join(parts, ", ")))
		}
		return append(lines, factLine("command", "Command", "the same command as now: it runs what a new agent of "+sp.Name+" gets"))
	}},
	{name: "conversation", lines: func(u *UI, x *rowView) []mergeLine {
		when := "after its turn ends"
		if x.it.Param("when") == "now" {
			when = "now: a turn under way stops"
		}
		if x.it.Param("new_conversation") == "true" {
			return []mergeLine{factLine("conversation", "Restarts", when+" · in a new conversation; the old one is kept and can be resumed")}
		}
		return []mergeLine{factLine("conversation", "Restarts", when+" · its conversation resumes where it was")}
	}},
}

var moveAccountSections = []rowSection{
	{name: "usage", lines: func(u *UI, x *rowView) []mergeLine {
		ag, _, ok := u.rowAgent(x.it)
		if !ok {
			return nil
		}
		from, _ := u.state.PaneAccount(ag.PaneID)
		to, _ := u.state.Account(core.ID(x.it.Param("account")))
		return []mergeLine{
			factLine("from", "From", from.Name+" · "+u.usageWords(from)),
			factLine("to", "To", to.Name+" · "+u.usageWords(to)),
		}
	}, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		ag, _, ok := u.rowAgent(x.it)
		if !ok {
			return layout.Dimensions{}
		}
		from, _ := u.state.PaneAccount(ag.PaneID)
		to, _ := u.state.Account(core.ID(x.it.Param("account")))
		account := func(word string, a core.Account) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, word+" "+a.Name).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.usageMeters(gtx, a, u.state.AccountMeter(a.ID))
						})
					}),
				)
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, account("From", from), account("To", to))
	}},
	{name: "pays", lines: func(u *UI, x *rowView) []mergeLine {
		to, _ := u.state.Account(core.ID(x.it.Param("account")))
		return []mergeLine{factLine("pays", "Pays", to.Name+" pays for its requests from then on; its conversation stays")}
	}},
}

func (u *UI) usageWords(a core.Account) string {
	m := u.state.AccountMeter(a.ID)
	if len(m.Limits) == 0 {
		return u.accountNoMeter(a, m, u.now)
	}
	most := liveLimit(m.Limits[0], u.now)
	for _, l := range m.Limits[1:] {
		if l := liveLimit(l, u.now); l.Percent > most.Percent {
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
	{name: "doing", lines: func(u *UI, x *rowView) []mergeLine {
		ag, _, ok := u.rowAgent(x.it)
		if !ok {
			return []mergeLine{factLine("gone", "Now", "its agent is gone already")}
		}
		return []mergeLine{u.agentNowLine(ag, "killing stops it mid-way")}
	}},
	{name: "goes", lines: func(u *UI, x *rowView) []mergeLine {
		ag, _, ok := u.rowAgent(x.it)
		if !ok {
			return nil
		}
		return []mergeLine{u.agentGoes(ag, "its tab closes and its process stops")}
	}},
}

func (u *UI) agentGoes(ag core.Agent, what string) mergeLine {
	var parts []string
	if c, ok := u.state.CardOf(ag.PaneID); ok && c.Open() {
		parts = append(parts, "its card ("+lowerFirst(u.cardTitle(c))+") is withdrawn")
	}
	if n := len(ag.Outbox); n > 0 {
		one, many := core.OutboxNoun(ag.Outbox)
		parts = append(parts, "the "+plural(n, one, many)+" in its outbox "+map[bool]string{true: "is", false: "are"}[n == 1]+" never typed")
	}
	if len(parts) == 0 {
		return factLine("goes", "Goes", what+": no card of its waits, its outbox is empty")
	}
	return warnLine("goes", "Goes", what+"; "+andWords(parts))
}

var closeTabSections = []rowSection{
	{name: "turn", lines: func(u *UI, x *rowView) []mergeLine {
		_, tab, ok := u.tabByID(core.ID(x.it.Param("tab")))
		if !ok {
			return []mergeLine{factLine("gone", "Now", "the tab is gone already")}
		}
		ag, has := u.state.AgentForPane(tab.Active().ID)
		if !has {
			return []mergeLine{factLine("turn", "Now", "no agent runs in it")}
		}
		return []mergeLine{u.agentNowLine(ag, "closing stops its turn")}
	}},
	{name: "back", lines: func(u *UI, x *rowView) []mergeLine {
		_, tab, ok := u.tabByID(core.ID(x.it.Param("tab")))
		if !ok {
			return nil
		}
		back := "Undo on its balloon for 10 s, then ⇧⌘T reopens it"
		if ag, has := u.state.AgentForPane(tab.Active().ID); has {
			back += ", its conversation resumed"
			return []mergeLine{factLine("back", "Back", back), u.agentGoes(ag, "its process lives on for the grace period")}
		}
		return []mergeLine{factLine("back", "Back", back+" in its folder")}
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
		return andWords(names)
	}
	return strings.Join(names[:listed], ", ") + " and " + plural(len(names)-listed, "more "+noun, "more "+nouns)
}

var removeSections = []rowSection{
	{name: "files", lines: func(u *UI, x *rowView) []mergeLine {
		wt, ok := u.rowWorktree(x.it)
		if !ok {
			return []mergeLine{factLine("gone", "Files", "the worktree is gone already")}
		}
		files, read := u.uncommittedFiles(wt.ID)
		if !read {
			return []mergeLine{factLine("files", "Files", "reading its status…")}
		}
		left, after := x.card.UncommittedAfter(x.it.ID, files)
		switch {
		case len(left) == 0 && after > 0:
			return []mergeLine{okLine("files", "Files", core.UncommittedWords(nil, after))}
		case len(left) == 0:
			return []mergeLine{okLine("files", "Files", "nothing uncommitted")}
		}
		return []mergeLine{{id: "files", name: "Files", state: github.StepFailed, ink: theme.Danger, max: 3,
			text: core.UncommittedWords(left, after) + " · bento asks again before it discards them"}}
	}},
	{name: "commits", lines: func(u *UI, x *rowView) []mergeLine {
		wt, ok := u.rowWorktree(x.it)
		if !ok {
			return nil
		}
		f, read := u.freshnessOf(wt.ID)
		if !read || !f.Known {
			return []mergeLine{factLine("commits", "Commits", "not read yet")}
		}
		unpushed := f.Ahead
		if f.Pushed {
			unpushed = f.PushedAhead
		}
		keeps := "they stay on its branch " + wt.Branch
		if x.it.Param("delete_branch") == "true" {
			keeps = "the branch is deleted with them"
		}
		if unpushed == 0 {
			return []mergeLine{okLine("commits", "Commits", "every commit is on its remote")}
		}
		line := warnLine("commits", "Commits", plural(unpushed, "commit", "commits")+" not pushed: "+keeps)
		if x.it.Param("delete_branch") == "true" {
			line.state, line.ink = github.StepFailed, theme.Danger
		}
		return []mergeLine{line}
	}},
	{name: "agents", lines: func(u *UI, x *rowView) []mergeLine {
		wt, ok := u.rowWorktree(x.it)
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
		tabs := "its " + plural(len(wt.Tabs), "tab", "tabs") + " close"
		if len(wt.Tabs) == 1 {
			tabs = "its tab closes"
		}
		all := append(working, others...)
		switch {
		case len(all) == 0:
			return []mergeLine{factLine("agents", "Tabs", tabs+"; no agent runs there")}
		case len(working) > 0:
			return []mergeLine{warnLine("agents", "Tabs", tabs+" and "+agentsStop(all)+": a turn under way stops")}
		}
		return []mergeLine{factLine("agents", "Tabs", tabs+" and "+agentsStop(all))}
	}},
	{name: "pr", lines: func(u *UI, x *rowView) []mergeLine {
		wt, ok := u.rowWorktree(x.it)
		if !ok || u.pulls == nil {
			return []mergeLine{factLine("pr", "PR", "none known")}
		}
		pr, has := u.pulls.PRForBranch(wt.ID)
		if !has {
			return []mergeLine{factLine("pr", "PR", "no pull request for "+wt.Branch)}
		}
		if pr.Open() {
			return []mergeLine{factLine("pr", "PR", fmt.Sprintf("#%d %s stays open on GitHub", pr.Number, pr.Title))}
		}
		return []mergeLine{okLine("pr", "PR", fmt.Sprintf("#%d %s is %s", pr.Number, pr.Title, strings.ToLower(pr.State)))}
	}},
}

func agentsStop(names []string) string {
	if len(names) == 1 {
		return names[0] + " stops"
	}
	return plural(len(names), "agent", "agents") + " stop: " + strings.Join(names, ", ")
}

var moveChangesSections = []rowSection{
	{name: "files", lines: func(u *UI, x *rowView) []mergeLine {
		return u.movedFileLines(x)
	}, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		return u.movedFiles(gtx, x)
	}},
	{name: "base", lines: func(u *UI, x *rowView) []mergeLine {
		wt, ok := u.rowWorktree(x.it)
		if !ok {
			return []mergeLine{factLine("gone", "Base", "the worktree is gone")}
		}
		if into, ok := u.state.Worktree(core.ID(x.it.Param("into"))); ok {
			return []mergeLine{factLine("base", "Into", "the files leave "+wt.DisplayName()+" and arrive uncommitted in "+into.DisplayName()+"; its agent is told. A file changed there already moves nothing")}
		}
		base := x.it.Param("base")
		if base == "" {
			base = wt.Branch + "'s commit now"
		}
		return []mergeLine{factLine("base", "Base", x.it.Param("branch")+" starts from "+base+"; the files leave "+wt.DisplayName()+" and keep their changes there")}
	}},
	{name: "agent", shows: func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.MoveParamAgent) != ""
	}, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		on := x.it.Param(core.MoveParamAgent) == "true"
		return u.rowTickLine(gtx, x, "agent", on, moveAgentWords, moveAgentWhy(u.spaceOfWorktree(core.ID(x.it.Param("worktree"))).Name, x.it.Param("branch"), on))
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
	{name: "effect"},
	{name: "why", shows: func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.ChangeParamWhy) != ""
	}},
}

var settingSections = []rowSection{
	{name: "setting", lines: func(u *UI, x *rowView) []mergeLine {
		what := x.it.Param(core.SettingParamWhat)
		if what == "" {
			what = "bento's setting " + x.it.Param("key")
		}
		lines := []mergeLine{factLine("what", "Setting", what)}
		if old := x.it.Param(core.SettingParamOld); old != "" || x.it.Param("value") != "" {
			lines = append(lines, factLine("change", "Change", cmpOr(old, "(default)")+" → "+cmpOr(x.it.Param("value"), "(default)")))
		}
		return lines
	}},
}

var mcpSections = []rowSection{
	{name: "call"}, {name: "why"}, {name: "limit"},
}

func mcpLimit(it core.ApprovalItem) string {
	return "What " + it.Param(core.MCPParamTool) + " does with these arguments is " + cmpOr(it.Param(core.MCPParamServer), "its server") +
		"'s to say: bento knows only the description above and what is sent"
}

type drawnText struct {
	card, item core.ID
	key, text  string
}

func (u *UI) noteDrawn(card, item core.ID, key, text string) {
	if u.drawnAt != u.frameN {
		u.drawnAt, u.drawnTexts = u.frameN, u.drawnTexts[:0]
	}
	u.drawnTexts = append(u.drawnTexts, drawnText{card: card, item: item, key: key, text: text})
}
