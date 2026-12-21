package core

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

type GitHubArea string

const (
	AreaCode         GitHubArea = "code"
	AreaIssues       GitHubArea = "issues"
	AreaPullRequests GitHubArea = "pull_requests"
	AreaCI           GitHubArea = "actions"
	AreaSecurity     GitHubArea = "security"
	AreaDiscussions  GitHubArea = "discussions"
	AreaMerges       GitHubArea = "merges"
)

var GitHubAreas = []GitHubArea{AreaCode, AreaIssues, AreaPullRequests, AreaCI, AreaSecurity, AreaDiscussions}

var GitHubWriteAreas = []GitHubArea{AreaCode, AreaPullRequests, AreaIssues, AreaCI, AreaMerges}

func (a GitHubArea) Label() string {
	switch a {
	case AreaCode:
		return "Code"
	case AreaIssues:
		return "Issues"
	case AreaPullRequests:
		return "Pull requests"
	case AreaCI:
		return "CI runs and logs"
	case AreaSecurity:
		return "Security alerts"
	case AreaDiscussions:
		return "Discussions"
	case AreaAccount:
		return "Your account and people"
	case AreaMerges:
		return "Merges"
	}
	return string(a)
}

func (a GitHubArea) Reading() string {
	switch a {
	case AreaCode:
		return "the code"
	case AreaIssues:
		return "the issues"
	case AreaPullRequests:
		return "the pull requests"
	case AreaCI:
		return "the CI runs and logs"
	case AreaSecurity:
		return "the security alerts"
	case AreaDiscussions:
		return "the discussions"
	case AreaAccount:
		return "your account and people"
	}
	return string(a)
}

func (a GitHubArea) One() string {
	switch a {
	case AreaPullRequests:
		return "pull request"
	case AreaIssues:
		return "issue"
	case AreaDiscussions:
		return "discussion"
	}
	return string(a)
}

func (a GitHubArea) What() string {
	switch a {
	case AreaCode:
		return "files and their history"
	case AreaIssues:
		return "title, description, comments and labels"
	case AreaPullRequests:
		return "title, description, comments, review threads, commits, changed files and checks"
	case AreaCI:
		return "workflow runs, their jobs and logs"
	case AreaSecurity:
		return "code scanning, Dependabot and secret scanning alerts"
	case AreaDiscussions:
		return "discussions and their comments"
	case AreaAccount:
		return "your account, its teams, and people on GitHub"
	}
	return string(a)
}

type GrantAnswer string

const (
	GrantAsk GrantAnswer = ""
	GrantYes GrantAnswer = "yes"
	GrantNo  GrantAnswer = "no"
)

const EveryOtherRepo = "*"

const (
	EveryOtherPublic  = "*public"
	EveryOtherPrivate = "*private"
)

type Visibility int

const (
	VisibilityUnknown Visibility = iota
	VisibilityPublic
	VisibilityPrivate
)

func VisibilityOf(r GitHubRead) Visibility {
	switch {
	case !r.Seen:
		return VisibilityUnknown
	case r.Private:
		return VisibilityPrivate
	}
	return VisibilityPublic
}

const SearchesRow = "searches"

func rowFor(repo string) string {
	if repo == EveryOtherRepo || repo == "" {
		return SearchesRow
	}
	return repo
}

type GitHubGrantRow struct {
	Repo   string                     `json:"repo"`
	Areas  map[GitHubArea]GrantAnswer `json:"areas,omitempty"`
	Writes map[GitHubArea]GrantAnswer `json:"writes,omitempty"`
	Own    bool                       `json:"own,omitempty"`
}

func (r GitHubGrantRow) EveryOther() bool {
	return r.Repo == EveryOtherRepo || r.Repo == EveryOtherPublic || r.Repo == EveryOtherPrivate
}

func (r GitHubGrantRow) Matches(repo string) bool { return r.MatchesIn(repo, VisibilityUnknown) }

func (r GitHubGrantRow) MatchesIn(repo string, vis Visibility) bool {
	across := repo == EveryOtherRepo || repo == ""
	switch {
	case r.Repo == SearchesRow:
		return across
	case r.Repo == EveryOtherRepo:
		return true
	case r.Repo == EveryOtherPublic:
		return !across && vis == VisibilityPublic
	case r.Repo == EveryOtherPrivate:
		return across || vis != VisibilityPublic
	case strings.HasSuffix(r.Repo, "/*"):
		owner, _, _ := strings.Cut(repo, "/")
		return strings.EqualFold(strings.TrimSuffix(r.Repo, "/*"), owner)
	}
	return strings.EqualFold(r.Repo, repo)
}

type GitHubGrant struct {
	Repo   string     `json:"repo"`
	Area   GitHubArea `json:"area,omitempty"`
	Number int        `json:"number,omitempty"`
	At     time.Time  `json:"at"`
	Where  string     `json:"where,omitempty"`
}

func (g GitHubGrant) covers(repo string, area GitHubArea, number int) bool {
	return strings.EqualFold(g.Repo, repo) && (g.Area == "" || g.Area == area) && (g.Number == 0 || g.Number == number)
}

func (g GitHubGrant) Words() string {
	switch {
	case g.Across():
		return g.acrossWords()
	case g.Area == "":
		return "everything readable in " + RepoWords(g.Repo)
	case g.Number > 0:
		return g.Area.One() + " #" + strconv.Itoa(g.Number) + " of " + RepoWords(g.Repo)
	}
	return g.Area.Reading() + " of " + RepoWords(g.Repo)
}

type GitHubRead struct {
	ID            ID             `json:"id"`
	Caller        ID             `json:"caller"`
	SpaceID       ID             `json:"spaceId,omitempty"`
	WorktreeID    ID             `json:"worktreeId,omitempty"`
	Repo          string         `json:"repo"`
	Area          GitHubArea     `json:"area"`
	What          string         `json:"what"`
	Number        int            `json:"number,omitempty"`
	Tool          string         `json:"tool,omitempty"`
	At            time.Time      `json:"at"`
	Target        string         `json:"target,omitempty"`
	Seen          bool           `json:"seen,omitempty"`
	Private       bool           `json:"private,omitempty"`
	TargetSeen    bool           `json:"targetSeen,omitempty"`
	TargetPublic  bool           `json:"targetPublic,omitempty"`
	CallGone      bool           `json:"callGone,omitempty"`
	Args          string         `json:"args,omitempty"`
	Description   string         `json:"description,omitempty"`
	Asks          string         `json:"asks,omitempty"`
	Reach         string         `json:"reach,omitempty"`
	PrivateOwners map[string]int `json:"privateOwners,omitempty"`
	PrivateKnown  bool           `json:"privateKnown,omitempty"`
}

func (s *State) GitHubAskWhy(r GitHubRead) string {
	if answer, set := s.GitHubGrantIn(r.Caller, r.Repo, r.Area, r.Number, VisibilityOf(r)); set && answer == GrantAsk {
		space := "the space"
		if sp, ok := s.Space(r.SpaceID); ok {
			space = sp.Name
		}
		return space + "'s reads say " + readGrantOf(r, MuchArea, time.Time{}).Words() + " ask"
	}
	switch {
	case r.Leaks():
		return "its private text could reach a public pull request of " + r.Target
	case (r.Repo == EveryOtherRepo || r.Repo == "") && r.SpaceID == "":
		return "it searches across GitHub"
	case r.Repo == EveryOtherRepo || r.Repo == "":
		return "it searches across GitHub, past this space's repositories"
	case strings.HasSuffix(r.Repo, "/*"):
		return "it searches " + RepoWords(r.Repo) + ", private ones included"
	case !r.Seen:
		return "bento hasn't read whether " + r.Repo + " is public"
	case !r.Private:
		return r.Repo + " is public"
	case r.SpaceID == "" || strings.EqualFold(r.Repo, r.Target):
		return r.Repo + " is private"
	}
	return r.Repo + " is private and not one of this space's"
}

func (r GitHubRead) Leaks() bool {
	return r.Seen && r.Private && r.TargetPublic && !strings.EqualFold(r.Repo, r.Target)
}

func (r GitHubRead) Object() string {
	if r.Across() || r.Query() != "" {
		return r.acrossObject()
	}
	if r.Number > 0 {
		return r.Area.One() + " #" + strconv.Itoa(r.Number) + " of " + r.Repo
	}
	out := r.Area.Reading() + " of " + r.Repo
	if _, obj, ok := strings.Cut(r.What, " › "); ok {
		out += " (" + obj + ")"
	}
	return out
}

func (r GitHubRead) SameOwner() bool {
	o1, _, _ := strings.Cut(r.Repo, "/")
	o2, _, _ := strings.Cut(r.Target, "/")
	return o2 != "" && strings.EqualFold(o1, o2)
}

func (s *State) GitHubAnswer(caller ID, repo string, area GitHubArea) GrantAnswer {
	answer, _ := s.GitHubGrantOf(caller, repo, area, 0)
	return answer
}

func (s *State) GitHubGrantOf(caller ID, repo string, area GitHubArea, number int) (answer GrantAnswer, set bool) {
	return s.GitHubGrantIn(caller, repo, area, number, VisibilityUnknown)
}

func (s *State) GitHubGrantIn(caller ID, repo string, area GitHubArea, number int, vis Visibility) (answer GrantAnswer, set bool) {
	everywhere := slices.ContainsFunc(s.Settings.Permissions.GitHub, func(g GitHubGrant) bool { return g.covers(repo, area, number) })
	if caller == CallerConcierge {
		if everywhere || slices.ContainsFunc(s.MCP.Concierge, func(g GitHubGrant) bool { return g.covers(repo, area, number) }) {
			return GrantYes, true
		}
		return GrantAsk, false
	}
	sp, wt, p, ok := s.Pane(caller)
	if !ok {
		return GrantNo, true
	}
	row, said := rowSaying(sp.GitHub, repo, vis, func(r GitHubGrantRow) map[GitHubArea]GrantAnswer { return r.Areas }, area)
	if said && !row.EveryOther() && row.Areas[area] == GrantNo {
		return GrantNo, true
	}
	if slices.ContainsFunc(p.Grants, func(g PaneGrant) bool { return g.Read != nil && g.Read.covers(repo, area, number) }) {
		return GrantYes, true
	}
	if slices.ContainsFunc(wt.GitHubGrants, func(g GitHubGrant) bool { return g.covers(repo, area, number) }) {
		return GrantYes, true
	}
	if said && row.Areas[area] != GrantAsk {
		return row.Areas[area], true
	}
	if everywhere {
		return GrantYes, true
	}
	if said {
		return GrantAsk, true
	}
	return GrantAsk, false
}

func rowSaying(rows []GitHubGrantRow, repo string, vis Visibility, of func(GitHubGrantRow) map[GitHubArea]GrantAnswer, area GitHubArea) (GitHubGrantRow, bool) {
	for _, r := range rows {
		if !r.MatchesIn(repo, vis) {
			continue
		}
		if _, ok := of(r)[area]; ok {
			return r, true
		}
	}
	return GitHubGrantRow{}, false
}

func GitHubReadIn(rows []GitHubGrantRow, repo string, area GitHubArea, vis Visibility) (answer GrantAnswer, set bool) {
	row, said := rowSaying(rows, repo, vis, func(r GitHubGrantRow) map[GitHubArea]GrantAnswer { return r.Areas }, area)
	if !said {
		return GrantAsk, false
	}
	return row.Areas[area], true
}

func GitHubWriteOf(sp Space, repo string, area GitHubArea, vis Visibility) (answer GrantAnswer, own, set bool) {
	row, said := rowSaying(sp.GitHub, repo, vis, func(r GitHubGrantRow) map[GitHubArea]GrantAnswer { return r.Writes }, area)
	if !said {
		return GrantAsk, false, false
	}
	return row.Writes[area], row.Own, true
}

func GitHubDefault(r GitHubRead, own bool) GrantAnswer {
	switch {
	case r.Leaks():
		return GrantAsk
	case own:
		return GrantYes
	case r.Seen && !r.Private && r.Repo != EveryOtherRepo:
		return GrantYes
	}
	return GrantAsk
}

type GitHubAllow string

const (
	DontAllow          GitHubAllow = "no"
	AllowOnce          GitHubAllow = "once"
	AllowObjectForTask GitHubAllow = "object-task"
	AllowForTask       GitHubAllow = "task"
	AllowRepoForTask   GitHubAllow = "repo-task"
	AllowInSpace       GitHubAllow = "space"
)

type AskGitHubRead struct {
	Read GitHubRead
}

type AnswerGitHubRead struct {
	ID    ID
	Allow GitHubAllow
	At    time.Time
	All   bool
}

type SetGitHubGrants struct {
	SpaceID ID
	Rows    []GitHubGrantRow
}

type SetGitHubWrites struct {
	SpaceID ID
	Repo    string
	Writes  map[GitHubArea]GrantAnswer
	Own     []string
}

type RevokeGitHubGrant struct {
	WorktreeID ID
	Caller     ID
	Grant      GitHubGrant
}

type RestoreGitHubGrant struct {
	WorktreeID ID
	Caller     ID
	Grant      GitHubGrant
}

const GitHubGrantUndoFor = 10 * time.Second

type GitHubReadAnswered struct {
	ID      ID
	Caller  ID
	Allowed bool
	Late    string
	Pass    *GitHubPass
}

func (a *applier) applyGitHubGrants(cmd Command) error {
	switch c := cmd.(type) {
	case AskGitHubRead:
		r := c.Read
		for i, x := range a.s.MCP.GitHubReads {
			if x.Caller == r.Caller && strings.EqualFold(x.Repo, r.Repo) && x.Area == r.Area && x.What == r.What {
				if x.CallGone && !r.CallGone {
					a.s.MCP.GitHubReads[i].CallGone = false
					a.emit(MCPChanged{})
				}
				return nil
			}
		}
		if r.ID == "" {
			r.ID = a.s.newID("ghread")
		}
		a.s.MCP.GitHubReads = append(a.s.MCP.GitHubReads, r)
		a.emit(MCPChanged{})
		return nil
	case AnswerGitHubRead:
		i := slices.IndexFunc(a.s.MCP.GitHubReads, func(r GitHubRead) bool { return r.ID == c.ID })
		if i < 0 {
			return NotFoundError{"GitHub read", c.ID}
		}
		r := a.s.MCP.GitHubReads[i]
		if c.All {
			var ids []ID
			for _, x := range a.s.MCP.GitHubReads {
				if x.Caller == r.Caller {
					ids = append(ids, x.ID)
				}
			}
			for _, id := range ids {
				if !slices.ContainsFunc(a.s.MCP.GitHubReads, func(x GitHubRead) bool { return x.ID == id }) {
					continue
				}
				if err := a.applyGitHubGrants(AnswerGitHubRead{ID: id, Allow: c.Allow, At: c.At}); err != nil {
					return err
				}
			}
			return nil
		}
		grant := GitHubGrant{Repo: r.Repo, Area: r.Area, At: c.At}
		if c.Allow != DontAllow && r.Caller != CallerConcierge {
			a.countAllow(r.Caller, readAllowKey(r.Repo, r.Area))
		}
		switch c.Allow {
		case DontAllow, AllowOnce:
		case AllowObjectForTask, AllowForTask, AllowRepoForTask:
			switch c.Allow {
			case AllowRepoForTask:
				grant.Area = ""
			case AllowObjectForTask:
				if r.Number == 0 {
					return ValidationError{"the read is of no one issue or pull request"}
				}
				grant.Number = r.Number
			}
			if r.Caller == CallerConcierge {
				a.s.MCP.Concierge = append(a.s.MCP.Concierge, grant)
				a.grantMade(GrantRef{Scope: ScopeSession, Caller: CallerConcierge, Read: &grant}, true, "")
				break
			}
			_, wt := a.s.worktree(r.WorktreeID)
			if wt == nil {
				return NotFoundError{"worktree", r.WorktreeID}
			}
			wt.GitHubGrants = append(wt.GitHubGrants, grant)
			a.grantMade(GrantRef{Scope: ScopeTask, WorktreeID: wt.ID, Read: &grant}, true, "")
		case AllowInSpace:
			sp := a.s.space(r.SpaceID)
			if sp == nil {
				return NotFoundError{"space", r.SpaceID}
			}
			was := cloneGitHubRows(sp.GitHub)
			allowInSpace(sp, r.Repo, r.Area)
			a.gitHubCellsMade(sp, was, "")
		default:
			return ValidationError{"unknown answer " + string(c.Allow)}
		}
		var answered []GitHubRead
		a.s.MCP.GitHubReads = slices.DeleteFunc(a.s.MCP.GitHubReads, func(x GitHubRead) bool {
			answer, _ := a.s.GitHubGrantOf(x.Caller, x.Repo, x.Area, x.Number)
			done := x.ID == r.ID || c.Allow != DontAllow && c.Allow != AllowOnce && answer == GrantYes && (x.Caller == r.Caller || !a.s.joined(x.Caller))
			if done {
				answered = append(answered, x)
			}
			return done
		})
		a.emit(MCPChanged{})
		for _, x := range answered {
			ev := GitHubReadAnswered{ID: x.ID, Caller: x.Caller, Allowed: c.Allow != DontAllow, Late: a.s.GitHubReadLate(x, c.Allow)}
			if c.Allow == AllowOnce {
				ev.Pass = &GitHubPass{Caller: x.Caller, Repo: x.Repo, Area: x.Area, What: x.What, Tool: x.Tool, Until: c.At.Add(GitHubPassFor)}
			}
			a.emit(ev)
		}
		return nil
	case SetGitHubGrants:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		rows := slices.Clone(c.Rows)
		for i, r := range rows {
			if !r.EveryOther() && r.Repo != SearchesRow && !strings.Contains(r.Repo, "/") {
				return ValidationError{"a row is owner/name, owner/*, or every other repository, not " + r.Repo}
			}
			rows[i].Writes, rows[i].Own = nil, false
			if j := slices.IndexFunc(sp.GitHub, func(x GitHubGrantRow) bool { return strings.EqualFold(x.Repo, r.Repo) }); j >= 0 {
				rows[i].Writes, rows[i].Own = maps.Clone(sp.GitHub[j].Writes), sp.GitHub[j].Own
			}
		}
		if err := checkEveryOtherRows(rows); err != nil {
			return err
		}
		for _, ch := range gitHubGrantChanges(*sp, sp.GitHub, rows) {
			a.made(ch)
		}
		sp.GitHub = rows
		a.emit(MCPChanged{})
		return nil
	case SetGitHubWrites:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := checkGitHubWrites(sp.Name, c); err != nil {
			return err
		}
		own := isPlainRepo(c.Repo) && slices.ContainsFunc(c.Own, func(o string) bool { return strings.EqualFold(o, c.Repo) })
		for area, answer := range c.Writes {
			if answer == GrantYes && !own {
				return ValidationError{RepoWords(c.Repo) + " isn't one of " + sp.Name + "'s repositories: a change there always asks, so its " + area.Label() + " can't be Allow"}
			}
		}
		was := cloneGitHubRows(sp.GitHub)
		i := slices.IndexFunc(sp.GitHub, func(r GitHubGrantRow) bool { return strings.EqualFold(r.Repo, c.Repo) })
		if i < 0 {
			sp.GitHub = append([]GitHubGrantRow{{Repo: c.Repo}}, sp.GitHub...)
			i = 0
		}
		sp.GitHub[i].Writes, sp.GitHub[i].Own = maps.Clone(c.Writes), own
		if len(sp.GitHub[i].Writes) == 0 {
			sp.GitHub[i].Writes = nil
		}
		if err := checkEveryOtherRows(sp.GitHub); err != nil {
			sp.GitHub = was
			return err
		}
		for _, ch := range gitHubGrantChanges(*sp, was, sp.GitHub) {
			a.made(ch)
		}
		a.emit(MCPChanged{})
		return nil
	case RevokeGitHubGrant:
		same := func(g GitHubGrant) bool {
			return strings.EqualFold(g.Repo, c.Grant.Repo) && g.Area == c.Grant.Area && g.Number == c.Grant.Number
		}
		task := "The Concierge"
		ref := gitHubGrantRef(c.WorktreeID, c.Caller, c.Grant)
		if a.s.grantStands(ref) {
			a.made(a.s.grantChange(ref, false, takeBackOn(false)))
		}
		if c.Caller == CallerConcierge {
			a.s.MCP.Concierge = slices.DeleteFunc(a.s.MCP.Concierge, same)
		} else {
			_, wt := a.s.worktree(c.WorktreeID)
			if wt == nil {
				return NotFoundError{"worktree", c.WorktreeID}
			}
			wt.GitHubGrants = slices.DeleteFunc(wt.GitHubGrants, same)
			task = wt.DisplayName()
		}
		a.emit(MCPChanged{})
		return a.apply(AddNotice{Notice: Notice{Title: task + " may no longer read " + c.Grant.Words(), Body: "From its agent's next read.", Info: true,
			Until: a.now.Add(GitHubGrantUndoFor), Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreGitHubGrant(c), Plain: true}}}})
	case RestoreGitHubGrant:
		ref := gitHubGrantRef(c.WorktreeID, c.Caller, c.Grant)
		if !a.s.grantStands(ref) {
			defer a.grantMade(ref, true, onBalloonUndo)
		}
		if c.Caller == CallerConcierge {
			a.s.MCP.Concierge = append(a.s.MCP.Concierge, c.Grant)
		} else {
			_, wt := a.s.worktree(c.WorktreeID)
			if wt == nil {
				return NotFoundError{"worktree", c.WorktreeID}
			}
			wt.GitHubGrants = append(wt.GitHubGrants, c.Grant)
		}
		a.emit(MCPChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func gitHubGrantRef(worktree, caller ID, g GitHubGrant) GrantRef {
	if caller == CallerConcierge {
		return GrantRef{Scope: ScopeSession, Caller: CallerConcierge, Read: &g}
	}
	return GrantRef{Scope: ScopeTask, WorktreeID: worktree, Read: &g}
}

func allowInSpace(sp *Space, repo string, area GitHubArea) {
	repo = rowFor(repo)
	for i, r := range sp.GitHub {
		if strings.EqualFold(r.Repo, repo) {
			if sp.GitHub[i].Areas == nil {
				sp.GitHub[i].Areas = map[GitHubArea]GrantAnswer{}
			}
			sp.GitHub[i].Areas[area] = GrantYes
			return
		}
	}
	sp.GitHub = append([]GitHubGrantRow{{Repo: repo, Areas: map[GitHubArea]GrantAnswer{area: GrantYes}}}, sp.GitHub...)
}

func (AskGitHubRead) isCommand()      {}
func (AnswerGitHubRead) isCommand()   {}
func (SetGitHubGrants) isCommand()    {}
func (SetGitHubWrites) isCommand()    {}
func (RevokeGitHubGrant) isCommand()  {}
func (RestoreGitHubGrant) isCommand() {}

func (GitHubReadAnswered) isEvent() {}

func isPlainRepo(repo string) bool {
	owner, name, ok := strings.Cut(repo, "/")
	return ok && owner != "" && name != "" && name != "*" && !strings.Contains(name, "/")
}

func checkEveryOtherRows(rows []GitHubGrantRow) error {
	old := slices.ContainsFunc(rows, func(r GitHubGrantRow) bool { return r.Repo == EveryOtherRepo })
	split := slices.ContainsFunc(rows, func(r GitHubGrantRow) bool { return r.Repo == EveryOtherPublic || r.Repo == EveryOtherPrivate })
	if old && split {
		return ValidationError{"every other repository is either one row or a public and a private row, not both"}
	}
	return nil
}

func checkGitHubWrites(space string, c SetGitHubWrites) error {
	if c.Repo == SearchesRow || (!c.EveryOther() && !strings.Contains(c.Repo, "/")) {
		return ValidationError{"a write is set on owner/name, owner/* or every other repository, not " + c.Repo}
	}
	for area, answer := range c.Writes {
		if !slices.Contains(GitHubWriteAreas, area) {
			return ValidationError{area.Label() + " has no write in " + space}
		}
		if answer != GrantAsk && answer != GrantYes && answer != GrantNo {
			return ValidationError{"a write is Off, Ask or Allow, not " + string(answer)}
		}
	}
	return nil
}

func (c SetGitHubWrites) EveryOther() bool { return GitHubGrantRow{Repo: c.Repo}.EveryOther() }
