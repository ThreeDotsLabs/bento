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
	Expires  time.Time
	Err      string
}

type PRList struct {
	Repo     Repo
	Info     RepoInfo
	PRs      []PR
	Viewer   string
	Err      string
	SAML     bool
	SSOURL   string
	ReadAt   time.Time
	Loading  bool
	WasRead  bool
	ListedAt time.Time
}

func (l PRList) Unread() bool { return l.Err != "" && !l.WasRead && len(l.PRs) == 0 }

func (l PRList) OfWork(branch string, here bool) (PR, bool) {
	owner := ""
	if here {
		owner = l.Repo.Owner
	}
	if l.Info.DefaultBranch != "" && branch == l.Info.DefaultBranch {
		return PR{}, false
	}
	for _, pr := range l.PRs {
		if pr.HeadIs(branch, owner) {
			return pr, true
		}
	}
	return PR{}, false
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
	Host      HostView
	Repo      Repo
	PR        *Detail
	Files     []PRFile
	FilesErr  string
	Issue     *IssueDetail
	Read      DetailRead
	Off       string
	HostState HostState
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
	Kind  Kind
	Host  string
	Words Words
	Lacks map[Capability]string
}

func (h HostView) Can(c Capability) (bool, string) {
	why, lacks := h.Lacks[c]
	return !lacks, why
}

func (h HostView) IsGitHub() bool { return h.Kind == KindGitHub }

func (h HostView) IsGitLab() bool { return h.Kind == KindGitLab }

func (h HostView) IsUnknown() bool { return h.Kind == KindUnknown }

var GitHubView = HostView{Kind: KindGitHub, Host: "github.com", Words: GitHubWords}

func UnknownWords(host string) Words {
	site := host
	if site == "" {
		site = "code host"
	}
	return Words{Site: site, PR: "pull request", PRs: "pull requests", PRTitle: "Pull Request", PRsTitle: "Pull Requests", Short: "PR", RefMark: "#", Update: "Update Branch"}
}

func UnknownView(host string) HostView {
	return HostView{Kind: KindUnknown, Host: host, Words: UnknownWords(host)}
}

func UnsupportedView(kind Kind, host string) HostView {
	w := UnknownWords(host)
	if s := kind.SiteName(); s != "" {
		w.Site = s
	}
	return HostView{Kind: kind, Host: host, Words: w}
}

type HostSignIn struct {
	Host                       string
	Auth                       AuthState
	GlabInstalled, GlabRunning bool
}
