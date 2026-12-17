package forge

import (
	"context"
	"net/http"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Limits struct {
	CheckAttachment func(path string, size int64) error
	MaxFileBytes    int64
	MaxDiffFiles    int
}

type Provider interface {
	Kind() Kind
	Name() string
	Serves(host string) bool
	ParseRemote(url string) (Repo, error)
	ParseLink(raw string) (Link, error)
	PRURL(r Repo, number int) string
	IssueURL(r Repo, number int) string
	FilesURL(r Repo, ref string) string
	HeadRef(number int) string
	FindToken(fsys files.FS, host string) (string, TokenSource)
	View() HostView
	Limits() Limits
	SettingsPage() string
	SignInLabel() string
	Connect(c Connection) API
}

type Connection struct {
	Host    string
	Token   string
	OAuth   bool
	HTTP    *http.Client
	Machine string
	Renew   func(ctx context.Context) string
}

type Providers []Provider

func (ps Providers) For(host string) (Provider, bool) {
	for _, p := range ps {
		if p.Serves(host) {
			return p, true
		}
	}
	return nil, false
}
