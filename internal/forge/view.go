package forge

import (
	"strconv"
	"time"
)

type AuthState struct {
	Checked  bool
	LoggedIn bool
	Login    string
	Source   TokenSource
	Device   *DeviceCode
	Err      string
}

type PRList struct {
	Repo    Repo
	Info    RepoInfo
	PRs     []PR
	Viewer  string
	Err     string
	SAML    bool
	SSOURL  string
	ReadAt  time.Time
	Loading bool
}

type DetailRead struct {
	At      time.Time
	Reading bool
	Err     string
}

type CreatePRInfo struct {
	Base      string
	Title     string
	Body      string
	Pushed    bool
	Reviewers []string
	Existing  int
	Commits   []string
}

type Page struct {
	PR       *Detail
	Files    []PRFile
	FilesErr string
	Issue    *IssueDetail
	Read     DetailRead
	Off      string
}

type Words struct {
	Site                              string
	PR, PRs, PRTitle, PRsTitle, Short string
	RefMark                           string
	Update                            string
}

func (w Words) Ref(n int) string { return w.RefMark + strconv.Itoa(n) }

var GitHubWords = Words{Site: "GitHub", PR: "pull request", PRs: "pull requests", PRTitle: "Pull Request", PRsTitle: "Pull Requests", Short: "PR", RefMark: "#", Update: "Update Branch"}

type Capability string

const (
	CanViewed        Capability = "viewed"
	CanStackWrites   Capability = "stack-writes"
	CanUpdateByMerge Capability = "update-by-merge"
	CanPickMethod    Capability = "pick-method"
)

type HostView struct {
	Words Words
	Lacks map[Capability]string
}

func (h HostView) Can(c Capability) (bool, string) {
	why, lacks := h.Lacks[c]
	return !lacks, why
}

var GitHubView = HostView{Words: GitHubWords}

type HostSignIn struct {
	Host                       string
	Auth                       AuthState
	GlabInstalled, GlabRunning bool
}
