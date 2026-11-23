package github

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type Provider struct {
	API, Web, Uploads string
}

var _ forge.Provider = Provider{}

func (Provider) Name() string { return "GitHub" }

func (Provider) Serves(host string) bool { return host == "github.com" }

func (Provider) ParseRemote(url string) (forge.Repo, error) { return ParseRemote(url) }

func (Provider) ParseLink(raw string) (forge.Link, error) { return ParseLink(raw) }

func (Provider) PRURL(r forge.Repo, number int) string {
	return fmt.Sprintf("%s/pull/%d", r.URL(), number)
}

func (Provider) IssueURL(r forge.Repo, number int) string {
	return fmt.Sprintf("%s/issues/%d", r.URL(), number)
}

func (Provider) HeadRef(number int) string { return fmt.Sprintf("refs/pull/%d/head", number) }

func (Provider) FindToken(fsys files.FS, host string) (string, forge.TokenSource) {
	return FindToken(fsys, host)
}

func (p Provider) Connect(c forge.Connection) forge.API {
	return &Client{Token: c.Token, API: p.API, Web: p.Web, Uploads: p.Uploads, HTTP: c.HTTP}
}

func (Provider) View() forge.HostView { return forge.GitHubView }
