package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

var settleAfter = []time.Duration{2 * time.Second, 6 * time.Second}

type settleRead struct {
	key  string
	at   time.Time
	read func()
}

func (a *App) settle(now time.Time, key string, read func()) {
	read()
	a.settles = slices.DeleteFunc(a.settles, func(s settleRead) bool { return s.key == key })
	for _, d := range settleAfter {
		a.settles = append(a.settles, settleRead{key: key, at: now.Add(d), read: read})
	}
}

func (a *App) tickSettles(now time.Time) {
	var due []func()
	a.settles = slices.DeleteFunc(a.settles, func(s settleRead) bool {
		if now.Before(s.at) {
			return false
		}
		due = append(due, s.read)
		return true
	})
	for _, read := range due {
		read()
	}
}

func (a *App) settleWake() (time.Time, bool) {
	var t time.Time
	for _, s := range a.settles {
		if t.IsZero() || s.at.Before(t) {
			t = s.at
		}
	}
	return t, !t.IsZero()
}

func (a *App) pageRefOf(link string) (string, bool) {
	if _, open := a.ghPages[link]; open {
		return link, true
	}
	ref, _, ok := core.GitHubRef(link)
	return ref, ok
}

func (a *App) rereadPages(repo forge.Repo, number int) {
	p := a.providerFor(repo.Host)
	for _, link := range []string{p.IssueURL(repo, number), p.PRURL(repo, number)} {
		if ref, ok := a.pageRefOf(link); ok {
			if _, open := a.ghPages[ref]; open {
				a.ReadGitHubPage(ref, a.ghPages[ref].page.PR != nil)
			}
		}
	}
}
