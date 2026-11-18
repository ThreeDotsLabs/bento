package github

import "time"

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
