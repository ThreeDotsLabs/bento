package uiview

import "github.com/ThreeDotsLabs/bento/internal/forge"

type GitHubPageSource interface {
	GitHubPage(ref string, pull bool) (forge.Page, bool)
	ReadGitHubPage(ref string, pull bool)
}
