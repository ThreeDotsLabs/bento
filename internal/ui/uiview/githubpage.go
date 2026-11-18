package uiview

import "github.com/ThreeDotsLabs/bento/internal/github"

type GitHubPageSource interface {
	GitHubPage(ref string, pull bool) (github.Page, bool)
	ReadGitHubPage(ref string, pull bool)
}
