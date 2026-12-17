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

func (Provider) Kind() forge.Kind { return forge.KindGitHub }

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

func (Provider) FilesURL(r forge.Repo, ref string) string { return r.URL() + "/blob/" + ref + "/" }

func (Provider) HeadRef(number int) string { return fmt.Sprintf("refs/pull/%d/head", number) }

func (Provider) FindToken(fsys files.FS, host string) (string, forge.TokenSource) {
	return FindToken(fsys, host)
}

func (p Provider) Connect(c forge.Connection) forge.API {
	return &Client{Token: c.Token, API: p.API, Web: p.Web, Uploads: p.Uploads, HTTP: c.HTTP, Machine: c.Machine}
}

func (Provider) View() forge.HostView { return forge.GitHubView }

func (Provider) Limits() forge.Limits {
	return forge.Limits{
		CheckAttachment: CheckAttachment,
		MaxFileBytes:    100 << 20,
		MaxDiffFiles:    3000,
	}
}

func (Provider) SettingsPage() string { return "Settings › GitHub" }
func (Provider) SignInLabel() string  { return "Sign In to GitHub…" }
