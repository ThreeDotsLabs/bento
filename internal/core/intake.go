package core

import (
	"cmp"
	"encoding/json"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	KindUseSpace  ApprovalKind = "use_space"
	KindAddRemote ApprovalKind = "add_remote"
)

const (
	FactSignIn      FactKind = "sign_in"
	FactPush        FactKind = "push"
	FactPermission  FactKind = "permission"
	FactMergeRules  FactKind = "merge_rules"
	FactIssueAuthor FactKind = "issue_author"
	FactLinkedPR    FactKind = "linked_pr"
	FactPRHead      FactKind = "pr_head"

	OfferSignIn FactOffer = "sign_in"
)

const (
	ParamIssueTitle    = "issue_title"
	ParamIssueAuthor   = "issue_author"
	ParamIssueStanding = "issue_standing"
	ParamIssueTheirs   = "issue_theirs"
	ParamIssueQuote    = "issue_quote"
	ParamRead          = "read"
	ParamImages        = "images"
	ParamFacts         = "facts"
	ParamExisting      = "existing"
	ParamInWorktree    = "in_worktree"
	ParamKept          = "kept"
	ParamSpaceRepo     = "space_repo"
	ParamPRHead        = "pr_head"
	ParamPRHeadRepo    = "pr_head_repo"
	ParamParent        = "parent"
	ParamFromWords     = "from_words"
)

const (
	UseParamPick      = "pick"
	UseParamRepo      = "repo"
	UseParamReason    = "reason"
	UseParamPath      = "path"
	UseParamURL       = "url"
	UseParamOptions   = "options"
	UseParamFirst     = "first_pick"
	UseParamFirstPath = "first_path"
	UseParamName      = "name"
	UseParamNewSpace  = "new_space"
	UseParamCreate    = "create"
)

type NewSpaceFacts struct {
	Folder     string  `json:"folder"`
	Root       string  `json:"root"`
	Branch     string  `json:"branch,omitempty"`
	Git        bool    `json:"git"`
	Sandbox    Sandbox `json:"sandbox"`
	ForProject bool    `json:"forProject,omitempty"`
	Command    string  `json:"command"`
	Create     bool    `json:"create,omitempty"`
	Waits      int     `json:"waits,omitempty"`
	Inside     string  `json:"inside,omitempty"`
	Real       string  `json:"real,omitempty"`
}

func (f NewSpaceFacts) At() FolderAt { return FolderAt{Path: f.Root, Real: f.Real, Git: f.Git} }

func (f NewSpaceFacts) WaitsWords() string {
	if f.Waits == 0 {
		return ""
	}
	return FileWaitsWords(f.Waits)
}

func FileWaitsWords(n int) string {
	what := strconv.Itoa(n) + " settings reach"
	if n == 1 {
		what = "1 setting reaches"
	}
	return what + " your Mac. No agent starts until you answer."
}

func FileInUseWords(n int) string {
	if n == 1 {
		return "1 setting reaches your Mac. It stays in use until you answer."
	}
	return strconv.Itoa(n) + " settings reach your Mac. They stay in use until you answer."
}

const CloneWaitsWords = "read after the clone: what reaches your Mac waits for your answer"

func (i ApprovalItem) NewSpaceFactsOf(folder string) (NewSpaceFacts, bool) {
	var f NewSpaceFacts
	if err := json.Unmarshal([]byte(i.Param(UseParamNewSpace)), &f); err != nil || f.Folder != folder {
		return NewSpaceFacts{}, false
	}
	return f, true
}

func (i ApprovalItem) NewSpaceFactsIn() (NewSpaceFacts, bool) {
	var f NewSpaceFacts
	if err := json.Unmarshal([]byte(i.Param(UseParamNewSpace)), &f); err != nil {
		return NewSpaceFacts{}, false
	}
	return f, true
}

const CloneFolderYouChose = "a new clone, in the folder you chose"

func (s *State) UseWords(it ApprovalItem) (title, detail string) {
	p := it.Params
	pick, _ := ParseUsePick(p[UseParamPick])
	o, picked := it.PickedOption()
	first := cmpOr(p[UseParamFirst], p[UseParamPick])
	detail = p[UseParamReason]
	if picked && p[UseParamPick] != first {
		detail = o.Reason
	}
	switch {
	case p[UseParamPick] == "" && p[UseParamOptions] != "":
		return "Work in", ""
	case pick.Space != "":
		title = "Use a space that is gone"
		if sp, ok := s.Space(pick.Space); ok {
			title = "Use space " + sp.Name
		}
	case pick.Folder != "":
		title = "Add " + pick.Folder + " as a space"
		if p[UseParamCreate] != "" && p[UseParamCreate] == pick.Folder {
			title = "Create " + pick.Folder + " and add it as a space"
		}
		if name := p[UseParamName]; name != "" && name != folderName(pick.Folder) {
			title = strings.TrimSuffix(title, "a space") + "the space " + name
		}
		if s.NoAgentFor(it) {
			title += " · no agent"
		}
	case pick.Clone:
		path := strings.TrimSpace(p[UseParamPath])
		title = "Clone " + p[UseParamRepo] + " to " + path
		said := o.Path
		if p[UseParamPick] == first && p[UseParamFirstPath] != "" {
			said = p[UseParamFirstPath]
		}
		if path != "" && said != "" && path != said {
			detail = CloneFolderYouChose
		}
	}
	return title, detail
}

func (i ApprovalItem) OptionShown(o UseOption) UseOption {
	path := strings.TrimSpace(i.Param(UseParamPath))
	if o.Pick != "clone" || i.Param(UseParamPick) != "clone" || path == "" || path == o.Path {
		return o
	}
	if o.Path != "" && strings.HasSuffix(o.Label, o.Path) {
		o.Label = strings.TrimSuffix(o.Label, o.Path) + path
	}
	o.Reason, o.Path = "the folder you chose", path
	return o
}

type UseOption struct {
	Pick    string `json:"pick"`
	Label   string `json:"label"`
	Reason  string `json:"reason"`
	Path    string `json:"path,omitempty"`
	Match   string `json:"match,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Command string `json:"command,omitempty"`
	Base    string `json:"base,omitempty"`
}

func (i ApprovalItem) UseOptions() []UseOption {
	return slices.Clone(i.useOptions())
}

func (i ApprovalItem) useOptions() []UseOption {
	return useOptionsOf(i.Param(UseParamOptions))
}

var decoded = struct {
	sync.Mutex
	options map[string][]UseOption
}{}

func useOptionsOf(raw string) []UseOption {
	if raw == "" {
		return nil
	}
	decoded.Lock()
	defer decoded.Unlock()
	if out, ok := decoded.options[raw]; ok {
		return out
	}
	var out []UseOption
	_ = json.Unmarshal([]byte(raw), &out)
	if decoded.options == nil || len(decoded.options) >= 32 {
		decoded.options = map[string][]UseOption{}
	}
	decoded.options[raw] = slices.Clip(out)
	return out
}

func (i ApprovalItem) Lenders() []string {
	var same, forks []string
	for _, o := range i.useOptions() {
		switch {
		case o.Path == "" || o.Pick == "clone":
		case o.Match == "same":
			same = append(same, o.Path)
		case o.Match == "fork":
			forks = append(forks, o.Path)
		}
	}
	return append(same, forks...)
}

func (i ApprovalItem) PickedOption() (UseOption, bool) {
	for _, o := range i.useOptions() {
		if o.Pick == i.Param(UseParamPick) {
			return o, true
		}
	}
	return UseOption{}, false
}

type UsePick struct {
	Space  ID
	Folder string
	Clone  bool
}

func ParseUsePick(s string) (UsePick, bool) {
	switch {
	case s == "clone":
		return UsePick{Clone: true}, true
	case strings.HasPrefix(s, "space:") && len(s) > len("space:"):
		return UsePick{Space: ID(strings.TrimPrefix(s, "space:"))}, true
	case strings.HasPrefix(s, "folder:") && len(s) > len("folder:"):
		return UsePick{Folder: strings.TrimPrefix(s, "folder:")}, true
	}
	return UsePick{}, false
}

func UseVerb(pick string) string {
	p, _ := ParseUsePick(pick)
	switch {
	case p.Clone:
		return "Clone"
	case p.Folder != "":
		return "Add Space"
	}
	return ""
}

func UseSpaceRef(repo string) string { return "space:" + strings.ToLower(repo) }

type CloneName string

const (
	CloneRepo        CloneName = ""
	CloneOwnerRepo   CloneName = "owner-repo"
	CloneOwnerFolder CloneName = "owner/repo"
)

var CloneNames = []CloneName{CloneRepo, CloneOwnerRepo, CloneOwnerFolder}

func (n CloneName) Label() string {
	switch n {
	case CloneOwnerRepo:
		return "Owner-repo"
	case CloneOwnerFolder:
		return "Owner / repo"
	}
	return "Repo"
}

const DefaultCloneFolder = "~/src"

type CloneSettings struct {
	Folder string    `json:"folder,omitempty"`
	Name   CloneName `json:"name,omitempty"`
}

func (c CloneSettings) FolderOrDefault() string {
	return cmp.Or(strings.TrimSpace(c.Folder), DefaultCloneFolder)
}

func (c CloneSettings) PathFor(n CloneName, owner, name string) string {
	dir := c.FolderOrDefault()
	switch n {
	case CloneOwnerRepo:
		return path.Join(dir, owner+"-"+name)
	case CloneOwnerFolder:
		return path.Join(dir, owner, name)
	}
	return path.Join(dir, name)
}

type SetCloneSettings struct {
	Settings CloneSettings
}

type GrantGitHubToTask struct {
	WorktreeID ID
	Grants     []GitHubGrant
}

func (SetCloneSettings) isCommand()  {}
func (GrantGitHubToTask) isCommand() {}

func (a *applier) applyIntake(cmd Command) error {
	switch c := cmd.(type) {
	case SetCloneSettings:
		if !slices.Contains(CloneNames, c.Settings.Name) {
			return ValidationError{"a clone's name is repo, owner-repo or owner/repo"}
		}
		c.Settings.Folder = strings.TrimSpace(c.Settings.Folder)
		a.s.Settings.Clone = c.Settings
		a.emit(SettingsChanged{})
		return nil
	case GrantGitHubToTask:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		for _, g := range c.Grants {
			if !strings.Contains(g.Repo, "/") {
				return ValidationError{"a grant names owner/name, not " + g.Repo}
			}
			if !slices.ContainsFunc(wt.GitHubGrants, func(x GitHubGrant) bool { return strings.EqualFold(x.Repo, g.Repo) && x.Area == g.Area }) {
				wt.GitHubGrants = append(wt.GitHubGrants, g)
				a.grantMade(GrantRef{Scope: ScopeTask, WorktreeID: wt.ID, Read: &g}, true, "")
			}
		}
		a.emit(MCPChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func IssueBlock(author, standing, text string) string {
	return IssueBlockOf("issue", author, standing, text)
}

func IssueBlockOf(kind, author, standing, text string) string {
	head := "The " + kind + " (by " + author
	if standing != "" {
		head += " · " + standing
	}
	head += ") says:"
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight("> "+l, " ")
	}
	return head + "\n" + strings.Join(lines, "\n")
}

func QuotesIssue(instruction, issue string) bool {
	flat := strings.Join(strings.Fields(instruction), " ")
	sentences := strings.FieldsFunc(issue, func(r rune) bool { return r == '\n' || r == '.' || r == '!' || r == '?' })
	for _, l := range sentences {
		l = strings.Join(strings.Fields(l), " ")
		if len(l) >= 24 && strings.Contains(flat, l) {
			return true
		}
	}
	return false
}
