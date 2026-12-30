package core

import (
	"maps"
	"slices"
	"strings"
	"time"
)

type ChangeRules struct {
	InBento GrantAnswer                  `json:"inBento,omitempty"`
	Tools   map[ApprovalKind]GrantAnswer `json:"tools,omitempty"`
}

func (c ChangeRules) Answer(k ApprovalKind) GrantAnswer {
	if a, ok := c.Tools[k]; ok {
		return a
	}
	return c.InBento
}

type ChangeGrant struct {
	Class StepClass  `json:"class"`
	Area  GitHubArea `json:"area,omitempty"`
	Repo  string     `json:"repo,omitempty"`
}

func (g ChangeGrant) covers(rule StepRule, f StepFacts) bool {
	switch {
	case g.Class != rule.Class:
		return false
	case g.Class == ClassInBento:
		return true
	case g.Class == ClassGitHubWrite:
		return g.Area == f.area(rule) && strings.EqualFold(g.Repo, f.Repo)
	}
	return false
}

func (g ChangeGrant) What() string {
	if g.Class == ClassInBento {
		return InBentoWhat + " without asking"
	}
	return writeWhat(g.Area, RepoWords(g.Repo)) + " without asking"
}

func writeWhat(area GitHubArea, repo string) string {
	switch area {
	case AreaCode:
		return "pushes its branch to " + repo + " as you"
	case AreaPullRequests:
		return "opens draft pull requests in " + repo + " and comments on them as you"
	case AreaIssues:
		return "opens, edits and comments on issues in " + repo + " as you"
	case AreaCI:
		return "runs and cancels CI in " + repo + " as you"
	case AreaMerges:
		return "merges pull requests in " + repo + " that the base's rules let through"
	}
	return "changes " + area.Label() + " in " + repo
}

type StepFacts struct {
	Kind           ApprovalKind
	Area           GitHubArea
	Repo           string
	Visibility     Visibility
	OwnSpace       bool
	OwnRepo        bool
	OwnTab         bool
	SameSandbox    bool
	OwnPullRequest bool
	LoosensNothing bool
	Forced         bool
	ToBase         bool
	Bypasses       bool
	PRAction       PRActionKind
	IssueAction    IssueActionKind
	CIAction       CIActionKind
	OwnRun         bool
}

func onPullRequest(f StepFacts) bool {
	switch f.Kind {
	case KindUpdatePR, KindRequestReview, KindMergePR, KindMergeOn, KindReply, KindReview, KindShipReply:
		return true
	case KindComment:
		return f.Area != AreaIssues
	}
	return false
}

func (f StepFacts) rule() StepRule {
	switch {
	case !actionKind(f.Kind):
		return StepPolicy(f.Kind)
	case f.Kind == KindUpdateIssue:
		return IssueActionPolicy(f.IssueAction)
	case f.Kind == KindRunCI:
		return CIActionPolicy(f.CIAction)
	}
	return PRActionPolicy(f.PRAction)
}

func (f StepFacts) area(rule StepRule) GitHubArea {
	if f.Area != "" {
		return f.Area
	}
	return rule.Area
}

func (f StepFacts) alwaysCard(rule StepRule) CardWhy {
	switch {
	case !f.OwnSpace:
		return WhyOutsideOwnSpace
	case rule.Class == ClassInBento:
		switch f.Kind {
		case KindCloseTab, KindInterrupt, KindRename:
			if !f.OwnTab {
				return WhyWidensOwnReach
			}
		case KindOpenTab, KindSendPrompt, KindCreateWorktree:
			if !f.SameSandbox {
				return WhyWidensOwnReach
			}
		case KindSetSetting, KindChangeSetting:
			if !f.LoosensNothing {
				return WhyWidensOwnReach
			}
		}
	case rule.Class == ClassGitHubWrite:
		switch {
		case f.Repo == "" || !f.OwnRepo || f.ToBase:
			return WhyOutsideOwnSpace
		case f.Forced || f.Bypasses:
			return WhyCantPutBack
		case onPullRequest(f) && !f.OwnPullRequest:
			return WhyOutsideOwnSpace
		case f.Kind == KindRunCI && !f.OwnRun:
			return WhyOutsideOwnSpace
		}
	}
	return ""
}

type StepVerdict int

const (
	StepCard StepVerdict = iota
	StepRunAtOnce
	StepRefused
)

type StepAnswer struct {
	Verdict StepVerdict
	Class   StepClass
	Why     CardWhy
	Refusal string
	Works   string
	ByTab   bool
}

func (a StepAnswer) RunsAtOnce() bool { return a.Verdict == StepRunAtOnce }

func (s *State) ChangeAnswer(caller ID, f StepFacts) StepAnswer {
	rule := f.rule()
	card := StepAnswer{Verdict: StepCard, Class: rule.Class, Why: rule.Why}
	if caller == CallerConcierge {
		if f.Kind.Skippable() && (s.Settings.Concierge.Allow[f.Kind] || s.SessionAllow[f.Kind]) {
			return StepAnswer{Verdict: StepRunAtOnce, Class: rule.Class}
		}
		return card
	}
	if rule.Class != ClassInBento && rule.Class != ClassGitHubWrite {
		return card
	}
	sp, _, p, ok := s.Pane(caller)
	if !ok {
		return card
	}
	if why := f.alwaysCard(rule); why != "" {
		return StepAnswer{Verdict: StepCard, Class: ClassAlwaysCard, Why: why}
	}
	var answer GrantAnswer
	pinned := true
	if rule.Class == ClassInBento {
		answer = sp.Changes.Answer(f.Kind)
	} else {
		answer, pinned, _ = GitHubWriteOf(sp, f.Repo, f.area(rule), f.Visibility)
	}
	switch {
	case answer == GrantNo:
		return s.refused(sp, rule, f)
	case answer == GrantYes && pinned:
		return StepAnswer{Verdict: StepRunAtOnce, Class: rule.Class}
	case slices.ContainsFunc(p.Grants, func(g PaneGrant) bool { return g.Change != nil && g.Change.covers(rule, f) }):
		return StepAnswer{Verdict: StepRunAtOnce, Class: rule.Class, ByTab: true}
	}
	return card
}

func (s *State) refused(sp Space, rule StepRule, f StepFacts) StepAnswer {
	return refusedIn(sp, rule, f)
}

func (s *State) ShipsAtOnce(pane ID, remote bool) bool {
	sp, _, p, ok := s.Pane(pane)
	if !ok {
		return false
	}
	if !remote {
		return p.StartedIn != nil && p.StartedIn.NoAsking && sp.Sandbox.Git == GitCommit
	}
	return sp.WritesAtOnce() || slices.ContainsFunc(p.Grants, func(g PaneGrant) bool { return g.Change != nil && g.Change.Class == ClassGitHubWrite })
}

func (sp Space) WritesAtOnce() bool {
	return slices.ContainsFunc(sp.GitHub, func(r GitHubGrantRow) bool {
		return r.Own && slices.Contains(slices.Collect(maps.Values(r.Writes)), GrantYes)
	})
}

func PushOff(sp Space, repo string) string {
	if a, _, set := GitHubWriteOf(sp, repo, AreaCode, VisibilityUnknown); !set || a != GrantNo {
		return ""
	}
	ans := refusedIn(sp, StepPolicy(KindPush), StepFacts{Kind: KindPush, Repo: repo})
	return ans.Refusal + " " + ans.Works
}

func refusedIn(sp Space, rule StepRule, f StepFacts) StepAnswer {
	out := StepAnswer{Verdict: StepRefused, Class: rule.Class}
	page := PermissionsPage(sp.Name)
	if rule.Class == ClassInBento {
		what := "Changes in bento (worktrees, agents, tabs)"
		if _, ok := sp.Changes.Tools[f.Kind]; ok {
			what = capitalise(f.Kind.Label())
		}
		out.Refusal = what + " are off in " + sp.Name + "."
		out.Works = "Don't propose them: ask the user, who can turn them on in " + page + " › bento."
		return out
	}
	area := f.area(rule)
	out.Refusal = capitalise(writeNoun(area)) + " to " + RepoWords(f.Repo) + " are off in " + sp.Name + "."
	out.Works = "Don't propose them: ask the user, who can turn them on in " + page + " › github."
	if area == AreaCode {
		out.Works += " Commits and landing on main are Git's, set in Sandbox."
	}
	return out
}

func writeNoun(area GitHubArea) string {
	switch area {
	case AreaCode:
		return "pushes"
	case AreaPullRequests:
		return "pull requests and their comments"
	case AreaIssues:
		return "issues and their comments"
	case AreaCI:
		return "CI runs"
	case AreaMerges:
		return "merges"
	}
	return area.Label() + " changes"
}

type SetSpaceChanges struct {
	SpaceID ID
	Changes ChangeRules
}

type GrantTabChange struct {
	PaneID ID
	Grant  ChangeGrant
	Where  string
	At     time.Time
}

type MarkOpenedBy struct {
	TabID, WorktreeID ID
	By                ID
}

func CanonRepo(host, path string) string {
	host, path = strings.ToLower(strings.TrimSpace(host)), strings.ToLower(strings.Trim(strings.TrimSpace(path), "/"))
	if host == "" || path == "" {
		return ""
	}
	return host + "/" + path
}

const DefaultCodeHost = "github.com"

func canonOfRecord(r string) string {
	r = strings.ToLower(strings.TrimSpace(r))
	if first, _, ok := strings.Cut(r, "/"); ok && strings.Contains(first, ".") && strings.Count(r, "/") >= 2 {
		return r
	}
	return CanonRepo(DefaultCodeHost, r)
}

func (sp Space) KnowsCanon(canon string) bool {
	if canon == "" {
		return false
	}
	return slices.ContainsFunc(sp.KnownRepos, func(r string) bool { return canonOfRecord(r) == canon }) ||
		slices.ContainsFunc(sp.GitHub, func(r GitHubGrantRow) bool { return r.Own && CanonRepo(DefaultCodeHost, r.Repo) == canon })
}

type PushRecord struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Sha    string `json:"sha"`
}

type PRRecord struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

type RecordPush struct {
	WorktreeID ID
	Push       PushRecord
}

type RecordOpenedPR struct {
	WorktreeID ID
	PR         PRRecord
}

func (wt Worktree) PushedHere(repo, branch, sha string) bool {
	p := wt.Pushed
	return p != nil && sha != "" && repo != "" && canonOfRecord(p.Repo) == canonOfRecord(repo) && p.Branch == branch && p.Sha == sha
}

func (wt Worktree) OpenedHere(repo string, number int) bool {
	return number > 0 && repo != "" && slices.ContainsFunc(wt.OpenedPRs, func(r PRRecord) bool { return r.Number == number && canonOfRecord(r.Repo) == canonOfRecord(repo) })
}

type RecordSpaceRepos struct {
	SpaceID ID
	Repos   []string
}

type StartHooks struct {
	Rel string `json:"rel,omitempty"`
	Abs string `json:"abs,omitempty"`
}

type RecordStartHooks struct {
	SpaceID ID
	Common  string
	Hooks   StartHooks
}

func (sp Space) KnowsRepo(repo string) bool { return sp.KnowsCanon(canonOfRecord(repo)) }

type SetGitHubWritesAll struct {
	SpaceID ID
	Rows    []GitHubWritesRow
	Own     []string
}

type GitHubWritesRow struct {
	Repo   string
	Writes map[GitHubArea]GrantAnswer
}

func (SetSpaceChanges) isCommand()    {}
func (GrantTabChange) isCommand()     {}
func (MarkOpenedBy) isCommand()       {}
func (RecordSpaceRepos) isCommand()   {}
func (RecordStartHooks) isCommand()   {}
func (RecordPush) isCommand()         {}
func (RecordOpenedPR) isCommand()     {}
func (SetGitHubWritesAll) isCommand() {}

func (a *applier) applyChangeRules(cmd Command) error {
	switch c := cmd.(type) {
	case TurnChangesOff:
		return a.turnChangesOff(c)
	case SetSpaceChanges:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := checkChangeRules(c.Changes); err != nil {
			return err
		}
		now := ChangeRules{InBento: c.Changes.InBento, Tools: maps.Clone(c.Changes.Tools)}
		if len(now.Tools) == 0 {
			now.Tools = nil
		}
		for _, ch := range spaceChangesChanges(*sp, sp.Changes, now) {
			a.made(ch)
		}
		sp.Changes = now
		a.emit(MCPChanged{})
		return nil
	case RecordPush:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		p := c.Push
		wt.Pushed = &p
		return nil
	case RecordOpenedPR:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if !wt.OpenedHere(c.PR.Repo, c.PR.Number) {
			wt.OpenedPRs = append(wt.OpenedPRs, c.PR)
		}
		return nil
	case RecordSpaceRepos:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if !sp.KnownReposRead {
			if len(sp.KnownRepos) == 0 {
				sp.KnownRepos = slices.Clone(c.Repos)
			}
			sp.KnownReposRead = true
		}
		return nil
	case RecordStartHooks:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Common == "" {
			return ValidationError{"a hooks folder is kept by its repository's git folder"}
		}
		if _, kept := sp.StartHooks[c.Common]; kept {
			return nil
		}
		hooks := maps.Clone(sp.StartHooks)
		if hooks == nil {
			hooks = map[string]StartHooks{}
		}
		hooks[c.Common] = c.Hooks
		sp.StartHooks = hooks
		return nil
	case MarkOpenedBy:
		if c.By == "" {
			return ValidationError{"a tab is opened by an agent's pane"}
		}
		marked := false
		for i := range a.s.Spaces {
			for j := range a.s.Spaces[i].Worktrees {
				wt := &a.s.Spaces[i].Worktrees[j]
				for k := range wt.Tabs {
					t := &wt.Tabs[k]
					if t.ID != c.TabID && (c.WorktreeID == "" || wt.ID != c.WorktreeID) {
						continue
					}
					for m := range t.Panes {
						if p := &t.Panes[m]; p.OpenedBy == "" && p.ID != c.By {
							p.OpenedBy, marked = c.By, true
						}
					}
				}
			}
		}
		if marked {
			a.emit(MCPChanged{})
		}
		return nil
	case SetGitHubWritesAll:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		was := cloneGitHubRows(sp.GitHub)
		listed := map[string]bool{}
		var cmds []SetGitHubWrites
		for _, r := range c.Rows {
			listed[strings.ToLower(r.Repo)] = true
			cmds = append(cmds, SetGitHubWrites{SpaceID: c.SpaceID, Repo: r.Repo, Writes: r.Writes, Own: c.Own})
		}
		for _, r := range sp.GitHub {
			if len(r.Writes) > 0 && !listed[strings.ToLower(r.Repo)] {
				cmds = append(cmds, SetGitHubWrites{SpaceID: c.SpaceID, Repo: r.Repo, Own: c.Own})
			}
		}
		var err error
		for _, cmd := range cmds {
			if err = a.applyGitHubGrants(cmd); err != nil {
				break
			}
		}
		if err != nil {
			if sp := a.s.space(c.SpaceID); sp != nil {
				sp.GitHub = was
			}
			return err
		}
		return nil
	case GrantTabChange:
		if err := checkChangeGrant(c.Grant); err != nil {
			return err
		}
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if slices.ContainsFunc(p.Grants, func(g PaneGrant) bool { return g.Change != nil && sameChangeGrant(*g.Change, c.Grant) }) {
			return nil
		}
		g := c.Grant
		p.Grants = append(p.Grants, PaneGrant{Change: &g, At: c.At, Where: c.Where})
		a.grantMade(GrantRef{Scope: ScopeSession, Caller: c.PaneID, Change: &g}, true, c.Where)
		a.emit(MCPChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func checkChangeRules(c ChangeRules) error {
	if !validAnswer(c.InBento) {
		return ValidationError{"a change is Off, Ask or Allow, not " + string(c.InBento)}
	}
	for k, v := range c.Tools {
		if StepPolicy(k).Class != ClassInBento {
			return ValidationError{k.Label() + " isn't one of bento's own changes: it has no rule in the space"}
		}
		if !validAnswer(v) {
			return ValidationError{"a change is Off, Ask or Allow, not " + string(v)}
		}
	}
	return nil
}

func validAnswer(a GrantAnswer) bool { return a == GrantAsk || a == GrantYes || a == GrantNo }

func checkChangeGrant(g ChangeGrant) error {
	switch g.Class {
	case ClassInBento:
		if g.Area != "" || g.Repo != "" {
			return ValidationError{"a grant of bento's own changes names no repository"}
		}
		return nil
	case ClassGitHubWrite:
		if !slices.Contains(GitHubWriteAreas, g.Area) || !isPlainRepo(g.Repo) {
			return ValidationError{"a grant of writes names one area of one repository (owner/name)"}
		}
		return nil
	}
	return ValidationError{"only bento's own changes and a repository's writes are granted to a tab"}
}

func sameChangeGrant(a, b ChangeGrant) bool {
	return a.Class == b.Class && a.Area == b.Area && strings.EqualFold(a.Repo, b.Repo)
}

func SpaceChangesKey(k ApprovalKind) string {
	if k == "" {
		return "changes.inbento"
	}
	return "changes.tool." + string(k)
}

func spaceChangesChanges(sp Space, was, now ChangeRules) []SettingsChange {
	var out []SettingsChange
	add := func(key, label string, b, n GrantAnswer, bSet, nSet bool) {
		if b == n && bSet == nSet {
			return
		}
		words := func(a GrantAnswer, set bool) (string, string) {
			if !set {
				return "", "as In bento"
			}
			return string(a), writeWords(a)
		}
		before, bw := words(b, bSet)
		after, nw := words(n, nSet)
		ch := macChange(sp, key, label, bw, nw)
		ch.Before, ch.After = before, after
		out = append(out, ch)
	}
	add(SpaceChangesKey(""), "bento › In bento", was.InBento, now.InBento, true, true)
	kinds := slices.Sorted(maps.Keys(was.Tools))
	for k := range now.Tools {
		if _, ok := was.Tools[k]; !ok {
			kinds = append(kinds, k)
		}
	}
	for _, k := range kinds {
		b, bSet := was.Tools[k]
		n, nSet := now.Tools[k]
		add(SpaceChangesKey(k), "bento › "+capitalise(k.Label()), b, n, bSet, nSet)
	}
	slices.SortStableFunc(out, func(x, y SettingsChange) int { return strings.Compare(x.Key, y.Key) })
	return out
}

func (g ChangeGrant) key() string {
	if g.Class == ClassGitHubWrite {
		return string(g.Class) + "." + g.Repo + "." + string(g.Area)
	}
	return string(g.Class)
}

func changeGrantVerb(what string) string {
	for _, v := range [][2]string{
		{InBentoWhat, inBentoVerb},
		{"pushes ", "push "}, {"opens draft", "open draft"}, {"opens, edits", "open, edit"},
		{"runs and cancels", "run and cancel"}, {"merges ", "merge "}, {"changes ", "change "},
	} {
		if strings.HasPrefix(what, v[0]) {
			return v[1] + strings.TrimPrefix(what, v[0])
		}
	}
	return what
}

func (s *State) changeGrantWords(pane ID, g ChangeGrant, menu bool) PermWords {
	who, space, where := "the agent", "", ""
	if ag, ok := s.AgentForPane(pane); ok && ag.Name != "" {
		who = ag.Name
	}
	if t, ok := s.TabOfPane(pane); ok && t.Title != "" {
		who = t.Title
	}
	if sp, wt, _, ok := s.Pane(pane); ok {
		space, where = sp.Name, wt.DisplayName()
	}
	if !menu && where != "" {
		who += " in " + where
	}
	w := PermWords{Who: who, What: g.What(), Until: "until you close its tab"}
	if menu {
		w.Until += " or revoke it in " + PermissionsPage(space)
		return w
	}
	w.Where = "in " + cmpOr(space, "its space")
	return w
}

const (
	InBentoWhat  = "starts worktrees and agents, opens tabs, renames and closes its own tabs, prompts agents in its space, stops the agents it started and changes settings that loosen nothing"
	inBentoVerb  = "start worktrees and agents, open tabs, rename and close its own tabs, prompt agents in its space, stop the agents it started and change settings that loosen nothing"
	inBentoDoing = "starting worktrees and agents, opening tabs, renaming and closing your own tabs, prompting agents in this space, stopping the agents you started and changing settings that loosen nothing"
)

var changeTools = map[ApprovalKind]string{
	KindCreateWorktree: "create_worktrees", KindOpenTab: "open_tabs", KindSendPrompt: "send_prompts",
	KindRename: "rename", KindCloseTab: "close_tabs", KindMark: "mark", KindRestore: "restore",
	KindInterrupt: "interrupt_agents", KindSetSetting: "propose_settings", KindChangeSetting: "propose_settings",
}

func ChangeTool(k ApprovalKind) string { return changeTools[k] }

func ChangeRulesWords(sp Space) string {
	var atOnce, off, card []string
	add := func(a GrantAnswer, what string) {
		switch a {
		case GrantYes:
			atOnce = append(atOnce, what)
		case GrantNo:
			off = append(off, what)
		default:
			card = append(card, what)
		}
	}
	if sp.Changes.InBento != GrantAsk {
		add(sp.Changes.InBento, inBentoDoing)
	}
	for _, k := range slices.Sorted(maps.Keys(sp.Changes.Tools)) {
		if a := sp.Changes.Tools[k]; a != sp.Changes.InBento {
			add(a, cmpOr(changeTools[k], k.Label()))
		}
	}
	for _, r := range sp.GitHub {
		if r.EveryOther() {
			continue
		}
		for _, area := range GitHubWriteAreas {
			a, ok := r.Writes[area]
			if !ok || a == GrantAsk || a == GrantYes && !r.Own {
				continue
			}
			prep := " in "
			if area == AreaCode {
				prep = " to "
			}
			add(a, writeNoun(area)+prep+RepoWords(r.Repo))
		}
	}
	if len(atOnce) == 0 && len(off) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Your changes in " + sp.Name + ", as the user set them in " + PermissionsPage(sp.Name) + ":")
	if len(atOnce) > 0 {
		b.WriteString(" run at once, with no card (bento tells the user after): " + strings.Join(atOnce, "; ") + ".")
	}
	if len(off) > 0 {
		b.WriteString(" Off, so don't propose them: " + strings.Join(off, "; ") + ".")
	}
	if len(atOnce) > 0 && len(card) > 0 {
		b.WriteString(" On your card: " + strings.Join(card, "; ") + ".")
	}
	b.WriteString(" Everything else goes on your card. A step that runs at once answers \"ran at once\"; one that is off is refused with what works instead.")
	return b.String()
}
