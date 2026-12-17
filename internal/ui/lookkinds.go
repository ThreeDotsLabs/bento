package ui

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func joinLine(parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func verbWord(v string) string {
	words := strings.Fields(v)
	for i, w := range words {
		if i > 0 && strings.ContainsFunc(w, unicode.IsLower) {
			words[i] = strings.ToLower(w)
		}
	}
	return strings.Join(words, " ")
}

func lost(id, kind, value string) asksheet.Fact {
	return asksheet.Fact{ID: id, Kind: kind, Value: value, Lost: true}
}

func (u *UI) promptLook(x *uiview.RowView) lookParts {
	ag, _, ok := u.rowAgent(x.It)
	if !ok {
		return lookParts{value: lookTitle(x.It), sub: "its agent is gone: nothing would be typed"}
	}
	p := lookParts{prefix: "to ", value: u.agentIn(ag)}
	lands := u.LandsWords(ag)
	if core.IsPRSend(x.It) {
		lands = u.PrSendLands(x.It, ag)
	}
	p.sub = "typed " + lands
	if by := core.ID(x.It.Param(core.ParamAskedBy)); by != "" {
		as := ""
		if sp, wt, _, ok := u.state.Pane(ag.PaneID); ok {
			p.value = ag.Name + " in " + sp.Name + " / " + uiview.AgentBranch(wt)
			as = "in its own conversation, as " + uiview.PossessiveOf(sp.Name) + " agent"
		}
		asker := "the agent that asked"
		if a, ok := u.state.AgentForPane(by); ok && a.Name != "" {
			asker = a.Name
			if sp, _, _, ok := u.state.Pane(by); ok {
				asker += " in " + sp.Name
			}
		}
		p.sub = joinLine(p.sub, as, asker+" hears only that it was sent")
	}
	return p
}

func (u *UI) restartLook(x *uiview.RowView) lookParts {
	ag, pane, ok := u.rowAgent(x.It)
	if !ok {
		return lookParts{value: lookTitle(x.It), sub: "its agent is gone"}
	}
	p := lookParts{value: u.agentIn(ag)}
	when := "after its turn ends"
	now := x.It.Param("when") == "now"
	if now {
		when = "now"
	}
	conv := "its conversation resumes"
	if x.It.Param("new_conversation") == "true" {
		conv = "in a new conversation; the old one is kept"
	}
	var sandbox string
	switch x.It.Param("sandbox") {
	case "without":
		sandbox, p.caution = "with no sandbox: as you on this Mac", x.It.Param(core.ParamLooserThan) == ""
	case "in_its_sandbox":
		sandbox = "back in its sandbox"
	}
	var gets string
	if sp, ok := u.state.Space(ag.SpaceID); ok {
		if parts := u.RestartChanges(sp, pane, ag); len(parts) > 0 {
			gets = "with " + strings.Join(parts, ", ")
		}
	}
	p.sub = joinLine(when, conv, sandbox, gets)
	if now && ag.Status == core.Working {
		p.lost = []asksheet.Fact{lost("turn", "Loses", "its turn under way")}
	}
	return p
}

func (u *UI) moveAccountLook(x *uiview.RowView) lookParts {
	ag, _, ok := u.rowAgent(x.It)
	to, has := u.state.Account(core.ID(x.It.Param("account")))
	if !ok || !has {
		return lookParts{value: lookTitle(x.It)}
	}
	return lookParts{value: u.agentIn(ag) + " → " + to.Name,
		sub: to.Name + " pays from then on · " + kit.LowerFirst(u.usageWords(to)) + " · its conversation stays"}
}

func (u *UI) moveAgentLook(x *uiview.RowView) lookParts {
	ag, _, ok := u.rowAgent(x.It)
	if !ok {
		return lookParts{value: lookTitle(x.It)}
	}
	return lookParts{value: u.agentIn(ag) + " → " + u.state.PlaceName(core.ID(x.It.Param("place"))),
		sub: "on " + x.It.Param("branch") + " · its tab there goes on with this conversation"}
}

func (u *UI) budgetLook(x *uiview.RowView) lookParts {
	value := x.It.Param(core.BudgetParamValue)
	if value == "" {
		return lookParts{value: lookTitle(x.It), sub: x.It.Detail}
	}
	p := lookParts{value: value, sub: x.It.Detail}
	if old := x.It.Param(core.BudgetParamOld); old != "" {
		p.aside = "was " + old
	}
	return p
}

func (u *UI) agentLoses(ag core.Agent, asking core.ID) string {
	var parts []string
	if ag.Status == core.Working {
		parts = append(parts, "its turn under way")
	}
	if c, ok := u.state.CardOf(ag.PaneID); ok && c.Open() && c.ID != asking {
		parts = append(parts, "its card of "+kit.Plural(len(c.Items), "change", "changes"))
	}
	if n := len(ag.Outbox); n > 0 {
		one, many := core.OutboxNoun(ag.Outbox)
		parts = append(parts, "the "+kit.Plural(n, one, many)+" in its outbox")
	}
	return uiview.AndWords(parts)
}

func (u *UI) killLook(x *uiview.RowView) lookParts {
	ag, _, ok := u.rowAgent(x.It)
	if !ok {
		return lookParts{value: lookTitle(x.It), sub: "its agent is gone already"}
	}
	p := lookParts{value: u.agentIn(ag), sub: "its tab closes and its process stops"}
	if l := u.agentLoses(ag, x.Card.ID); l != "" {
		p.lost = []asksheet.Fact{lost("loses", "Loses", l)}
	}
	return p
}

func (u *UI) closeTabLook(x *uiview.RowView) lookParts {
	p := lookParts{value: lookTitle(x.It)}
	_, tab, ok := u.TabByID(core.ID(x.It.Param("tab")))
	if !ok {
		p.sub = "the tab is gone already"
		return p
	}
	p.sub = keymap.Spell("Undo for 10 s, then ⇧⌘T reopens it")
	if ag, has := u.state.AgentForPane(tab.Active().ID); has {
		p.sub += ", its conversation resumed"
		if l := u.agentLoses(ag, x.Card.ID); l != "" {
			p.lost = []asksheet.Fact{lost("loses", "Loses", l)}
		}
	}
	return p
}

func (u *UI) removeLook(x *uiview.RowView) lookParts {
	p := lookParts{value: lookTitle(x.It)}
	wt, ok := u.rowWorktree(x.It)
	if !ok {
		p.sub = "the worktree is gone already"
		return p
	}
	agents := u.sectionLine(removeSections, "agents", x)
	p.sub = agents
	files, read := u.uncommittedFiles(wt.ID)
	switch left, after := x.Card.UncommittedAfter(x.It.ID, files); {
	case !read:
		p.sub = joinLine(p.sub, "reading what is uncommitted…")
	case len(left) > 0:
		p.lost = append(p.lost, lost("uncommitted", "Uncommitted", core.UncommittedWords(left, after)+" · bento asks again before it discards them"))
	}
	if f, read := u.FreshnessOf(wt.ID); read && f.Known {
		unpushed := f.Unpushed()
		switch {
		case unpushed == 0:
		case x.It.Param("delete_branch") == "true":
			p.lost = append(p.lost, lost("commits", "Not pushed", kit.Plural(unpushed, "commit", "commits")+": the branch is deleted with them"))
		default:
			p.sub = joinLine(p.sub, kit.Plural(unpushed, "commit", "commits")+" not pushed stay on "+wt.Branch)
		}
	}
	return p
}

func (u *UI) sectionLine(secs []rowSection, name string, x *uiview.RowView) string {
	for _, s := range secs {
		if s.name != name || s.lines == nil {
			continue
		}
		if lines := s.lines(u, x); len(lines) > 0 {
			return lines[0].Text
		}
	}
	return ""
}

func (u *UI) moveChangesLook(x *uiview.RowView) lookParts {
	paths := movedPaths(x.It)
	files := kit.Plural(len(paths), "file", "files")
	p := lookParts{aside: u.movedStat(x.It, paths), opens: true}
	wt, ok := u.rowWorktree(x.It)
	if !ok {
		return lookParts{value: lookTitle(x.It), sub: "the worktree is gone"}
	}
	if into, ok := u.state.Worktree(core.ID(x.It.Param("into"))); ok {
		p.value = files + " → " + into.DisplayName()
		p.sub = "they leave " + wt.DisplayName() + " and arrive uncommitted; its agent is told"
		if x.It.Param("start_from") == "true" {
			p.sub = into.DisplayName() + " starts from " + wt.DisplayName() + "'s commit first; bento keeps what it has as a ref"
			p.lost = startFromFacts(x.It.Param("own_work"), wt.DisplayName())
		}
		return p
	}
	p.value = files + " → " + x.It.Param("branch")
	base := x.It.Param("base")
	if base == "" {
		base = wt.Branch + "'s commit now"
	}
	tab := "no tab opens there"
	if x.It.Param(core.MoveParamAgent) == "true" {
		tab = "an agent tab opens there"
	}
	p.sub = joinLine("a new worktree from "+base, tab)
	return p
}

func (u *UI) factsLook(x *uiview.RowView) lookParts {
	it := x.It
	p := lookParts{value: stripWord(it.Title, core.ItemWord(it), it.Verb, it.Kind.Verb(1))}
	if it.Verb != "" && p.value == stripWord(it.Title, it.Verb) && p.value != it.Title {
		p.kind = verbWord(it.Verb)
	}
	var warn, first string
	for _, f := range it.Facts {
		switch {
		case f.Warn && warn == "":
			warn = f.Text
		case first == "":
			first = f.Text
		}
	}
	p.sub = cmp.Or(it.Detail, it.Param(core.HandParamWhere), first)
	if warn != "" && warn != p.sub {
		p.sub = joinLine(p.sub, warn)
	}
	return p
}

func (u *UI) serverRemovalLook(x *uiview.RowView) lookParts {
	p := u.factsLook(x)
	it := x.It
	if it.Result != core.ResultPending || it.Detail == "" || u.remEnvSrc == nil {
		return p
	}
	h, ok := u.state.RemEnv(core.ID(it.Param(core.RemEnvParamID)))
	if !ok {
		return p
	}
	p.sub = strings.Replace(p.sub, it.Detail, core.RemoveServerLine(h.Name, u.agentsOnRemEnvNow(h.ID), it.Param(core.RemEnvParamAskerThere) == "true"), 1)
	return p
}

func (u *UI) agentsOnRemEnvNow(id core.ID) int {
	n := u.state.AgentsOnRemEnv(id)
	if u.remEnvSrc != nil {
		if l, ok := u.remEnvSrc.RemEnvLive(id); ok {
			n = max(n, l.Stats.Agents)
		}
	}
	return n
}

func (u *UI) LiveCard(card core.ApprovalCard) core.ApprovalCard {
	cloned := false
	for i, it := range card.Items {
		if it.Kind != core.KindRemoveRemEnvServer || it.Result != core.ResultPending {
			continue
		}
		if !cloned {
			card.Items, cloned = slices.Clone(card.Items), true
		}
		card.Items[i].Verb = core.RemoveServerVerb(u.agentsOnRemEnvNow(core.ID(it.Param(core.RemEnvParamID))), it.Param(core.RemEnvParamAskerThere) == "true")
	}
	return card
}

func (u *UI) rollbackLook(x *uiview.RowView) lookParts {
	p := u.factsLook(x)
	var parts []string
	for _, l := range u.gitFilesLines(x) {
		parts = append(parts, l.Text)
	}
	for _, f := range x.It.Facts {
		if f.Kind == core.FactHeldBack {
			parts = append(parts, f.Text)
		}
	}
	if len(parts) > 0 {
		p.lost = []asksheet.Fact{lost("loses", "Loses", strings.Join(parts, "; "))}
	}
	p.sub = ""
	for _, f := range x.It.Facts {
		if f.Kind == core.FactWaits {
			p.sub = f.Text
		}
	}
	return p
}

func (u *UI) markLook(x *uiview.RowView) lookParts {
	p := u.factsLook(x)
	p.sub = x.It.Param(core.MarkParamHides)
	return p
}

func (u *UI) spaceFileLook(x *uiview.RowView) lookParts {
	f := u.spaceFileOfRow(x.It)
	p := lookParts{value: stripWord(x.It.Title, core.ItemWord(x.It), "Rewrite"), aside: "diff", opens: true}
	if f.diffed {
		p.aside = shipview.TextDiffStat(f.fd)
	}
	p.sub, p.caution = u.spaceFileWords(x.It, f)
	return p
}

func (u *UI) spaceFileWords(it core.ApprovalItem, f *spaceFileRead) (string, bool) {
	if f.err != nil {
		return "the new text doesn't read: " + f.err.Error(), true
	}
	if len(f.asks) > 0 {
		space, sb, _ := u.spaceFilePlace(it, f.asks)
		return oswords.Say(spacesettings.FileAsksWords(space, f.asks, sb)), true
	}
	was, now := f.was, f.now
	var parts []string
	if c := now.Agent.Command; c != was.Agent.Command && c != "" {
		w := "agents start with " + c
		if was.Agent.Command != "" {
			w += " (was " + was.Agent.Command + ")"
		}
		parts = append(parts, w)
	}
	if c := now.Worktree.OnCreate; c != was.Worktree.OnCreate && c != "" {
		parts = append(parts, c+" runs on your Mac in each new worktree")
	}
	if c := now.Worktree.OnRemove; c != was.Worktree.OnRemove && c != "" {
		parts = append(parts, c+" runs on your Mac before a worktree is removed")
	}
	widens := len(parts) > 0
	if keys := spacefile.ChangedKeys(was.Sandbox, now.Sandbox); len(keys) > 0 {
		before, _ := shipview.RunsInWords(was.Sandbox, false)
		after, amber := shipview.RunsInWords(now.Sandbox, false)
		if before == after {
			names := make([]string, len(keys))
			for i, k := range keys {
				names[i] = strings.TrimPrefix(k, "/")
			}
			verb := " changes; still "
			if len(names) > 1 {
				verb = " change; still "
			}
			parts = append(parts, "sandbox: "+uiview.AndWords(names)+verb+after)
		} else {
			parts = append(parts, "sandbox "+before+" → "+after)
		}
		widens = widens || amber || len(sandbox.Loosenings(now.Sandbox, "")) > len(sandbox.Loosenings(was.Sandbox, ""))
	}
	var added []string
	for _, n := range secretNames(now.Sandbox) {
		if !slices.Contains(secretNames(was.Sandbox), n) {
			added = append(added, n)
		}
	}
	if len(added) > 0 {
		parts = append(parts, "gives the sandbox "+uiview.AndWords(added))
		widens = true
	}
	if len(parts) == 0 {
		return "nothing of it runs on your Mac or loosens the sandbox", false
	}
	return strings.Join(parts, "; "), widens
}

func (u *UI) movedStat(it core.ApprovalItem, paths []string) string {
	if u.changes == nil {
		return "diff"
	}
	ch, ok := u.changes.Changes(core.ID(it.Param("worktree")))
	if !ok {
		return "diff"
	}
	added, deleted, found := 0, 0, 0
	for _, f := range ch.Files {
		if slices.Contains(paths, f.Path) && f.Added >= 0 && f.Deleted >= 0 {
			added, deleted, found = added+f.Added, deleted+f.Deleted, found+1
		}
	}
	if found < len(paths) {
		return "diff"
	}
	return "+" + core.Thousands(added) + " −" + core.Thousands(deleted)
}

func (u *UI) reviewRuleLook(x *uiview.RowView) lookParts {
	return lookParts{value: stripWord(x.It.Title, core.ItemWord(x.It), "Review"), sub: u.sectionLine(reviewRuleSections, "files", x)}
}

func (u *UI) setSettingLook(x *uiview.RowView) lookParts {
	label, _, _ := strings.Cut(x.It.Title, ":")
	p := lookParts{value: strings.TrimSpace(label + " " + kit.CmpOr(x.It.Param("value"), "(default)")), sub: x.It.Param(core.SettingParamWhat)}
	if old := x.It.Param(core.SettingParamOld); old != "" {
		p.aside = "was " + old
	}
	return p
}

func (u *UI) toolLook(x *uiview.RowView) lookParts {
	it := x.It
	name := it.Param(core.ToolParamName)
	if name == "" {
		return lookParts{value: lookTitle(it)}
	}
	p := lookParts{value: strings.TrimSpace(name + " " + kit.CmpOr(it.Param(core.ToolParamVersion), it.Param(core.ToolParamSpec))), mono: true}
	switch it.Param(core.ToolParamAction) {
	case "keep":
		p.aside = "only you"
		if before := it.Param(core.ToolParamBefore); before != "" {
			p.sub = "teammates keep " + before
		}
		return p
	case "remove":
		p.prefix, p.aside = "remove ", "for the team"
		p.mono = false
	default:
		p.aside = "for the team"
	}
	var parts []string
	for _, f := range core.ToolFacts(it) {
		parts = append(parts, kit.LowerFirst(f.Name)+" "+f.Text)
		if f.Mark == core.FactWarn {
			p.caution = true
		}
	}
	p.sub = strings.Join(parts, " · ")
	return p
}

func (u *UI) takeBackLook(x *uiview.RowView) lookParts {
	q := x.It.Param
	value := strings.TrimSpace(q(core.TakeBackParamWho) + " " + q(core.TakeBackParamWhat))
	if value == "" {
		value = lookTitle(x.It)
	}
	return lookParts{value: value, sub: joinLine(strings.TrimSpace(q(core.TakeBackParamWhere)+", "+q(core.TakeBackParamUntil)), "from its next call it asks; a call running now finishes")}
}

func (u *UI) permissionLook(x *uiview.RowView) lookParts {
	w, _, _, _ := u.permissionWordsOf(x.It)
	rule, _ := core.ParseMCPRule(x.It.Param("rule"))
	object := core.MCPToolRule{Server: x.It.Param("server"), Tool: x.It.Param("tool"), Group: core.MCPGroup(x.It.Param("group"))}.Place()
	until := "until you change it"
	if rule == core.MCPRuleOff {
		until = "until you turn it on"
	}
	return lookParts{value: object + ": " + levelWord(rule), sub: joinLine(w.Who+", "+until, w.Not)}
}

func levelWord(r core.MCPRule) string {
	switch r {
	case core.MCPRuleOff:
		return "Off"
	case core.MCPRuleAsks:
		return "Ask"
	}
	return "Allow"
}
