package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (s *State) CardSentence(c ApprovalCard, who, login string) (string, bool) {
	var widening, owns, rest []clause
	ticked := 0
	_, start := c.StartRow()
	var allows []string
	for _, it := range c.Items {
		if it.Off && !c.OnlyAllowsEdits() {
			continue
		}
		ticked++
		if TeamAllows(it) {
			if sp := it.Param(ChangeParamSpaceName); !slices.Contains(allows, sp) {
				allows = append(allows, sp)
				widening = append(widening, teamAllowClause(it))
			}
			continue
		}
		if start && (it.Kind == KindUseSpace || it.Kind == KindAddRemote) && !ProposesSpace(it) {
			continue
		}
		if it.TeamCommit() {
			continue
		}
		cl := s.rowClause(it)
		switch {
		case cl.wide != "":
			widening = append(widening, cl)
			continue
		case cl.own != "":
			owns = append(owns, cl)
			continue
		}
		rest = append(rest, cl)
	}
	if ticked == 0 {
		return unticked(c, who), false
	}
	if len(widening) == 0 && len(owns) == 0 && len(rest) == 0 {
		for _, it := range c.Items {
			if !it.Off {
				rest = append(rest, s.rowClause(it))
			}
		}
	}
	wants := func(s string) string {
		if who == "" {
			return "Wants " + s
		}
		return who + " wants " + s
	}
	say := func(nOwn, nRest int) string {
		var parts []string
		if len(widening) > 0 {
			w := widening[0].wide
			if n := len(widening) - 1; n > 0 {
				w += ", and " + counted(n, "1 more change that widens", "%d more changes that widen")
			}
			parts = append(parts, w)
		}
		for _, o := range owns[:nOwn] {
			parts = append(parts, o.own)
		}
		if len(rest)+len(owns)-nOwn > 0 {
			parts = append(parts, "to "+joinClauses(rest, nRest, len(owns)-nOwn))
		}
		var b strings.Builder
		b.WriteString(strings.Join(parts, ", and "))
		if login != "" && slices.ContainsFunc(append(slices.Clone(widening), rest...), func(cl clause) bool { return cl.asWhom }) {
			b.WriteString(" as " + login)
		}
		if teamOnly(c) {
			b.WriteString(", for the team")
		}
		return wants(b.String())
	}
	nOwn, nRest := len(owns), max(len(rest), 1)
	title := say(nOwn, nRest)
	least := 1
	if len(widening)+len(owns) == 0 {
		least = 2
	}
	for utf8.RuneCountInString(title) > titleRunes && (nRest > least || nOwn > 0) {
		switch {
		case nRest > least:
			nRest--
		case nOwn == 1 && len(widening) == 0:
			return title, slices.ContainsFunc(rest, func(cl clause) bool { return cl.widens })
		default:
			nOwn--
		}
		title = say(nOwn, nRest)
	}
	widens := len(widening) > 0 || slices.ContainsFunc(rest, func(cl clause) bool { return cl.widens })
	return title, widens
}

const titleRunes = 120

type clause struct {
	verb              string
	one, many, single string
	where             string
	n                 int
	asWhom            bool
	wide              string
	own               string
	widens            bool
}

func (cl clause) object() string {
	switch {
	case cl.n <= 1 && cl.single != "":
		return cl.single
	case cl.one == "" && cl.many == "":
		return ""
	}
	return counted(max(cl.n, 1), cl.one, cl.many)
}

func joinClauses(cs []clause, most, more int) string {
	var merged []clause
	for _, c := range cs {
		c.n = 1
		if i := slices.IndexFunc(merged, func(m clause) bool {
			return m.verb == c.verb && m.one == c.one && m.many == c.many && m.where == c.where
		}); i >= 0 {
			merged[i].n++
			continue
		}
		merged = append(merged, c)
	}
	if len(merged) > most || more > 0 {
		keep := min(len(merged), most-1)
		for _, m := range merged[keep:] {
			more += m.n
		}
		merged = merged[:keep]
		if len(merged) == 0 {
			return "make " + counted(more, "1 more change", "%d more changes")
		}
		merged = append(merged, clause{verb: "make", one: "1 more change", many: "%d more changes", n: more})
	}
	same := true
	for _, m := range merged {
		same = same && m.where == merged[0].where
	}
	parts := make([]string, 0, len(merged))
	for i, m := range merged {
		p := m.object()
		if i == 0 || merged[i-1].verb != m.verb {
			p = strings.TrimSpace(m.verb + " " + p)
		}
		if !same && m.where != "" && !(i+1 < len(merged) && merged[i+1].verb == m.verb && merged[i+1].where == m.where) {
			p += " " + m.where
		}
		parts = append(parts, p)
	}
	out := andList(parts)
	if same && merged[0].where != "" {
		out += " " + merged[0].where
	}
	return out
}

func runsWords(runs string) string {
	switch runs {
	case "on_your_mac":
		return "on your Mac, as you"
	case "mac_sandbox":
		return "in the Mac sandbox"
	case "docker":
		return "in Docker"
	case "private_vm":
		return "in a Private VM"
	}
	return ""
}

func counted(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

func unticked(c ApprovalCard, who string) string {
	noun := "changes"
	switch {
	case c.IsShip():
		noun = "steps"
	case c.Posts():
		noun = "comments"
	case !slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return it.Kind != KindChangeSetting }):
		noun = "settings"
	}
	all := "all"
	if len(c.Items) == 2 {
		all = "both"
	}
	owner := "The card's"
	if who != "" {
		owner = who + "'s"
	}
	return fmt.Sprintf("%s %d %s are %s unticked", owner, len(c.Items), noun, all)
}

func (c ApprovalCard) Reason() string {
	if s := strings.TrimSpace(c.CallerSaid); s != "" {
		return s
	}
	why := ""
	for _, it := range c.Items {
		w := strings.TrimSpace(it.Param("why"))
		switch {
		case it.Off || w == "" || w == why:
		case why != "":
			return ""
		default:
			why = w
		}
	}
	return why
}

func teamOnly(c ApprovalCard) bool {
	team := false
	for _, it := range c.Items {
		if it.Off || it.TeamCommit() {
			continue
		}
		if TeamAllows(it) {
			return false
		}
		ch, ok := SettingChangeOf(it)
		if !ok || ch.ThisMac() || ch.Side != SideTeam {
			return false
		}
		team = true
	}
	return team
}

var entryNouns = []struct{ prefix, one, many string }{
	{"tools.", "a tool", "%d tools"},
	{"sandbox.env.", "an environment variable", "%d environment variables"},
	{"sandbox.folders.", "a folder", "%d folders"},
	{"sandbox.secrets.", "a secret", "%d secrets"},
	{"sandbox.services.", "a service", "%d services"},
	{"sandbox.caches.", "a cache", "%d caches"},
	{"sandbox.image.args.", "a build argument", "%d build arguments"},
	{"review.rules.", "a review rule", "%d review rules"},
	{"accounts.", "an account", "%d accounts"},
	{"mac.scripts.", "a script", "%d scripts"},
}

func SettingKindWord(ch SettingChange) string {
	for _, e := range entryNouns {
		if strings.HasPrefix(ch.Key, e.prefix) {
			w := strings.TrimPrefix(strings.TrimPrefix(e.one, "an "), "a ")
			if e.prefix == "sandbox.env." {
				w = "variable"
			}
			return strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return ch.Label
}

func SettingAdds(ch SettingChange) bool { return ch.Old == "" && ch.Value != "" }

func settingClause(ch SettingChange) clause {
	cl := clause{verb: "change", one: "a setting", many: "%d settings", single: ch.Label, n: 1}
	entry := false
	for _, e := range entryNouns {
		if strings.HasPrefix(ch.Key, e.prefix) {
			cl.one, cl.many, cl.single, entry = e.one, e.many, "", true
		}
	}
	if noun, _, ok := SettingNoun(ch.Key); ok && !entry && !ch.ThisMac() {
		cl.single = noun
	}
	switch {
	case SettingAdds(ch) && !entry && !ch.ThisMac():
		cl.verb = "set"
	case SettingAdds(ch) && (entry || strings.HasPrefix(ch.Key, MacAccountKeyPrefix)):
		cl.verb = "add"
	case ch.Value == "" && ch.Old != "" && cl.single == "":
		cl.verb = "remove"
	}
	switch {
	case ch.ThisMac():
		cl.where = "on this Mac"
	case cl.verb == "add":
		cl.where = "to " + ch.SpaceName
	case cl.verb == "remove":
		cl.where = "from " + ch.SpaceName
	default:
		cl.where = "in " + ch.SpaceName
	}
	if how, _, ok := runsInWords(ch); ok {
		cl.own = "agents in " + ch.SpaceName + " to run " + how
	}
	switch {
	case ch.Key == RepoTrustKey:
		state := "Restricted"
		if ch.Value == RepoTrustTrusted {
			state = "Trusted"
		}
		cl.single, cl.where = ch.SpaceName+"'s repository "+state, ""
		if ch.Looser() {
			cl.wide = cl.single
		} else {
			cl.own = cl.single
		}
	case ch.ThisMac() && strings.HasPrefix(ch.Key, DefaultAccountKeyPrefix):
		_, agents, _ := strings.Cut(ch.Label, " › ")
		cl.own = startsOn(cmpOr(agents, ch.Label), cmpOr(ch.ValueLabel, ch.Value))
	case ch.ThisMac() && strings.HasPrefix(ch.Key, BetaKeyPrefix):
		cl = betaClause(strings.TrimPrefix(ch.Key, BetaKeyPrefix), ch.Value, ch.Looser())
	case ch.ThisMac() && strings.HasPrefix(ch.Key, AccountNameKeyPrefix):
		cl.verb, cl.single, cl.where = "rename", "the account "+cmpOr(ch.OldLabel, ch.Old)+" to "+cmpOr(ch.ValueLabel, ch.Value), ""
		if ch.Looser() {
			cl.wide = renames(cmpOr(ch.OldLabel, ch.Old), cmpOr(ch.ValueLabel, ch.Value))
		}
	case ch.ThisMac() && strings.HasPrefix(ch.Key, MacAccountKeyPrefix):
		cl.single, cl.one, cl.many = "the account "+strings.TrimPrefix(ch.Key, MacAccountKeyPrefix), "an account", "%d accounts"
		if ch.Looser() {
			cl.wide = "to " + cl.verb + " " + cl.single + " " + cl.where + ", whose key bento gets on your Mac, as you"
		}
	case ch.Reach == ReachOutside && cl.own != "":
		cl.wide = cl.own + ", outside its space"
	case ch.Reach == ReachOutside:
		cl.wide = "to " + cl.verb + " " + cl.object() + " " + cl.where + ", outside its space"
	case ch.Reach == ReachEvery:
		cl.wide = "to " + cl.verb + " " + cl.object() + " for every space"
	case ch.Looser() && ch.LetsShort != "" && !ch.ThisMac():
		cl.wide = "agents in " + ch.SpaceName + " to " + ch.LetsShort
	case ch.Looser():
		cl.wide = "to " + cl.verb + " " + cl.object() + " " + cl.where + ", which lets its agents do more"
	}
	return cl
}

func startsOn(agents, account string) string {
	return lowerFirst(agents) + " to start on " + account + " (agents running now keep theirs)"
}

func betaClause(feature, value string, widens bool) clause {
	verb := "turn off"
	if on, err := strconv.ParseBool(strings.TrimSpace(value)); err == nil && on {
		verb = "turn on"
	}
	cl := clause{verb: verb, one: "a Beta feature", many: "%d Beta features", single: BetaFeature(feature).InSentence(), n: 1}
	if widens {
		cl.wide = "to " + verb + " " + cl.single
	}
	return cl
}

func renames(old, new string) string { return "to rename the account " + old + " to " + new }

func (s *State) rowClause(it ApprovalItem) clause {
	n := func(verb, one, many string) clause { return clause{verb: verb, one: one, many: many, n: 1} }
	w := it.PRWords()
	var cl clause
	switch {
	case it.Kind == KindChangeSetting:
		ch, _ := SettingChangeOf(it)
		return settingClause(ch)
	case ProposesSpace(it):
		cl = n("add", "a space", "%d spaces")
		if name := cmpOr(it.Param(UseParamName), it.Param(UseParamPath)); name != "" {
			cl.single = name + " as a space"
			if how := runsWords(it.Param(UseParamRuns)); how != "" {
				cl.single += ", " + how
			}
		}
		cl.widens = s.itemLoosens(it)
		return cl
	}
	switch it.Kind {
	case KindCreateWorktree:
		cl = n("create", "a worktree", "%d worktrees")
		if b := it.Param("branch"); b != "" {
			cl.single = "worktree " + b
		}
		if ref := it.Param("issue"); ref != "" {
			cl = clause{verb: "start", one: "work on an issue", many: "work on %d issues", single: "work on " + ref, n: 1}
		}
	case KindSendPrompt:
		cl = n("send", "a prompt", "%d prompts")
		if ag, ok := s.Agent(ID(it.Param("agent"))); ok {
			cl.single = "a prompt to " + ag.Name
			if wt, ok := s.Worktree(ag.WorktreeID); ok {
				cl.single += " in " + wt.DisplayName()
			}
		}
	case KindReply, KindComment:
		cl = n("post", "a comment", "%d comments")
		cl.where, cl.asWhom = "on "+w.SiteName(), true
	case KindReview:
		cl = n("post", "a review", "%d reviews")
		cl.where, cl.asWhom = "on "+w.SiteName(), true
	case KindNewBranch:
		cl = clause{verb: "make", one: "a new branch", many: "%d new branches"}
	case KindCommit:
		cl = clause{verb: "commit"}
	case KindPull:
		cl = clause{verb: "pull"}
	case KindPush:
		cl = clause{verb: "push", asWhom: true}
		if it.Step != nil && it.Step.Force {
			cl.verb = "force push"
		}
	case KindOpenPR:
		cl = clause{verb: "open", one: "a " + w.PR(), many: "%d " + w.PRs(), asWhom: true}
	case KindShipReply:
		cl = clause{verb: "reply", asWhom: true}
	case KindMergeOn:
		if it.LeavesOpen() {
			cl = clause{verb: "leave", one: "the " + w.PR() + " open", many: "the " + w.PRs() + " open"}
		} else {
			cl = clause{verb: "merge", asWhom: true}
		}
	case KindRename:
		cl = n("rename", "a tab", "%d tabs")
		if id := it.Param("worktree"); id != "" {
			cl = n("rename", "a worktree", "%d worktrees")
			if wt, ok := s.Worktree(ID(id)); ok {
				cl.single = "worktree " + wt.DisplayName()
			}
		}
	case KindFormatFile:
		cl = n("format", "a file", "%d files")
	case KindCloseTab:
		cl = n("close", "a tab", "%d tabs")
	case KindRemoveWorktree:
		cl = n("remove", "a worktree", "%d worktrees")
	case KindKillAgent:
		cl = n("kill", "an agent", "%d agents")
	case KindRestartAgent:
		cl = n("restart", "an agent", "%d agents")
	case KindMoveAccount:
		cl = n("move", "an agent to another account", "%d agents to other accounts")
	case KindMoveAgent:
		cl = n("move", "an agent to another place", "%d agents to other places")
	case KindSetBudget:
		cl = n("change", "a budget", "%d budgets")
	case KindMergePR:
		cl = n("merge", "a "+w.PR(), "%d "+w.PRs())
		cl.asWhom = true
	case KindRequestReview:
		cl = n("re-request", "a review", "%d reviews")
		cl.asWhom = true
	case KindMoveChanges:
		cl = n("move", "changes to another worktree", "changes to %d worktrees")
	case KindAddRemote:
		cl = n("add", "a remote", "%d remotes")
	case KindReviewRule:
		cl = n("change", "a review rule", "%d review rules")
	case KindSetSetting:
		cl = n("change", "a setting", "%d settings")
		cl.where = "on this Mac"
		if label, _, ok := strings.Cut(it.Title, ":"); ok {
			cl.single = strings.TrimSpace(label)
		}
	case KindSpaceFile:
		cl = n("rewrite", "a space file", "%d space files")
	case KindPermission:
		cl = n("set", "a rule", "%d rules")
	case KindTool:
		cl = n("approve", "a tool", "%d tools")
	case KindTakeBack:
		cl = n("revoke", "a grant", "%d grants")
	case KindRollback:
		cl = n("roll back", "changes", "changes in %d places")
	case KindTrackFiles:
		cl = n("change", "what git tracks", "what git tracks in %d places")
	case KindUpdateWorktree:
		cl = n("update", "a worktree", "%d worktrees")
	case KindRewriteCommits:
		cl = n("rewrite", "commits", "commits in %d places")
	case KindUpdatePR:
		switch it.Param(GitParamAction) {
		case PRWordClose:
			cl = n("close", "a "+w.PR(), "%d "+w.PRs())
		case PRWordReopen:
			cl = n("reopen", "a "+w.PR(), "%d "+w.PRs())
		case PRWordEdit:
			cl = n("edit", "a "+w.PR(), "%d "+w.PRs())
		default:
			cl = n("update", "a "+w.PR(), "%d "+w.PRs())
		}
		cl.asWhom = true
	case KindUpdateIssue:
		switch it.Param(GitParamAction) {
		case IssueWordClose:
			cl = n("close", "an issue", "%d issues")
		case IssueWordReopen:
			cl = n("reopen", "an issue", "%d issues")
		case IssueWordEdit:
			cl = n("edit", "an issue", "%d issues")
		default:
			cl = n("change", "an issue", "%d issues")
		}
		cl.asWhom = true
	case KindOpenIssue:
		cl = n("open", "an issue", "%d issues")
		cl.asWhom = true
	case KindShareFeedback:
		cl = n("share", "feedback with bento's makers on GitHub", "%d reports with bento's makers on GitHub")
		cl.asWhom = true
	case KindStarBento:
		cl = n("star", StarRepo, "%d repositories")
		cl.asWhom = true
	case KindRunCI:
		switch it.Param(GitParamAction) {
		case CIWordCancel:
			cl = n("cancel", "a "+w.CIRun(), "%d "+w.CIRun()+"s")
		case CIWordRunWorkflow:
			cl = n("run", "a "+w.CIWorkflow(), "%d "+w.CIWorkflow()+"s")
		default:
			cl = n("re-run", "CI", "%d "+w.CIRun()+"s")
		}
		cl.asWhom = true
	case KindOpenTab:
		cl = n("open", "a tab", "%d tabs")
	case KindInterrupt:
		cl = n("interrupt", "an agent", "%d agents")
	case KindCloseSpace:
		cl = n("close", "a space", "%d spaces")
	case KindMark:
		cl = n("mark", "something as read", "%d things as read")
	case KindRunOnMac:
		cl = n("run", "a command on your Mac", "%d commands on your Mac")
	case KindRestore:
		cl = n("restore", "what was closed", "%d things that were closed")
	case KindAddRemEnv:
		cl = n("add", "a remote environment to bento", "%d remote environments to bento")
	case KindRemoveRemEnv:
		cl = n("remove", "a remote environment from bento", "%d remote environments from bento")
	case KindUpdateRemEnv:
		cl = n("update", "bento's server in a remote environment", "bento's server in %d remote environments")
	case KindSetRemEnvFolder:
		cl = n("change", "a remote environment's folder for source code", "%d remote environments' folders for source code")
	case KindRemoveRemEnvServer:
		cl = n("remove", "bento's server from a remote environment", "bento's server from %d remote environments")
		if name := it.Param(RemEnvParamName); name != "" {
			cl.single = "bento's server from " + name
		}
	case KindUseSpace:
		cl = n("work in", "a space", "%d spaces")
	case KindMCPCall:
		cl = n("call", "a tool", "%d tools")
	default:
		cl = clause{verb: strings.ToLower(it.Kind.Verb(1))}
	}
	if (s.itemLoosens(it) || it.Param(ParamAskedBy) != "") && !framed(it) {
		where := ReachWords(it.Param(ParamReach))
		if name := it.Param(ParamReachName); name != "" {
			where = "in " + name + ", " + where
		}
		w := "to " + strings.TrimSpace(cl.verb+" "+cl.object())
		if where != "" {
			w += " " + where
		}
		cl.wide = w
		if it.Kind == KindPermission && it.Param(ParamReach) == "" {
			cl.wide = s.ruleWidening(it, cl.wide)
		}
	}
	return cl
}

func (s *State) ruleWidening(it ApprovalItem, wide string) string {
	who := "agents in this space"
	if it.Param("where") == "everywhere" {
		who = "every agent in every space"
	} else if sp, ok := s.Space(ID(it.Param("space"))); ok {
		who = "agents in " + sp.Name
	}
	server := MCPServerWords(it.Param("server"))
	switch it.Param("use") {
	case "this_space":
		return who + " to use " + server
	case "only_for_a_task":
		return "an agent to use " + server + " for one task"
	}
	if rule, _ := ParseMCPRule(it.Param("rule")); rule != MCPRuleRuns {
		return wide
	}
	object := MCPToolRule{Server: it.Param("server"), Tool: it.Param("tool"), Group: MCPGroup(it.Param("group"))}.Place()
	return who + " to call " + object + " without asking"
}

func (k ApprovalKind) Word() string {
	switch k {
	case KindCreateWorktree:
		return "Create worktree"
	case KindSendPrompt:
		return "Send prompt"
	case KindSetSetting, KindChangeSetting:
		return "Setting"
	case KindReviewRule:
		return "Review rule"
	case KindSpaceFile:
		return "Space file"
	case KindRename:
		return "Rename"
	case KindFormatFile:
		return "Format file"
	case KindCloseTab:
		return "Close tab"
	case KindReply, KindShipReply:
		return "Reply"
	case KindComment:
		return "Comment"
	case KindReview:
		return "Review"
	case KindRemoveWorktree:
		return "Remove worktree"
	case KindKillAgent:
		return "Kill agent"
	case KindRestartAgent:
		return "Restart agent"
	case KindMoveAccount:
		return "Move agent"
	case KindMoveAgent:
		return "Move agent"
	case KindSetBudget:
		return "Budget"
	case KindMergePR, KindMergeOn:
		return "Merge"
	case KindRequestReview:
		return "Review again"
	case KindMoveChanges:
		return "Move changes"
	case KindNewBranch:
		return "New Branch"
	case KindCommit:
		return "Commit"
	case KindPush:
		return "Push"
	case KindPull:
		return "Pull"
	case KindOpenPR:
		return "Open PR"
	case KindMCPCall:
		return "Call"
	case KindAddRemote:
		return "Add remote"
	case KindPermission:
		return "Set rule"
	case KindTool:
		return "Tool"
	case KindTakeBack:
		return "Revoke"
	case KindRollback:
		return "Roll back"
	case KindTrackFiles:
		return "Track files"
	case KindUpdateWorktree:
		return "Update"
	case KindRewriteCommits:
		return "Rewrite"
	case KindUpdatePR:
		return "Update PR"
	case KindRunCI:
		return "CI"
	case KindUpdateIssue:
		return "Issue"
	case KindOpenIssue:
		return "New issue"
	case KindShareFeedback:
		return "Feedback"
	case KindStarBento:
		return "Star"
	case KindOpenTab:
		return "Open tab"
	case KindInterrupt:
		return "Interrupt"
	case KindCloseSpace:
		return "Close space"
	case KindMark:
		return "Mark"
	case KindRunOnMac:
		return "Run"
	case KindRestore:
		return "Restore"
	case KindAddRemEnv:
		return "Add remote environment"
	case KindRemoveRemEnv:
		return "Remove remote environment"
	case KindUpdateRemEnv:
		return "Update remote environment"
	case KindSetRemEnvFolder:
		return "Change folder"
	case KindRemoveRemEnvServer:
		return "Remove"
	case KindUseSpace:
		return "Work in"
	}
	w := strings.ReplaceAll(string(k), "_", " ")
	if w == "" {
		return ""
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

func ItemWord(it ApprovalItem) string {
	if ch, ok := SettingChangeOf(it); ok {
		return SettingKindWord(ch)
	}
	if it.Kind == KindPush && it.Step != nil && it.Step.Force {
		return "Force push"
	}
	switch it.Kind {
	case KindOpenPR:
		return "Open " + it.PRWords().Short()
	case KindUpdatePR:
		return "Update " + it.PRWords().Short()
	}
	return it.Kind.Word()
}
