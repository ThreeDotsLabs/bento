package app

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const ghReadFor = 30 * time.Second

type ghPage struct {
	page   forge.Page
	loaded bool
	again  bool
}

func (a *App) openGitHubLink(now time.Time, ev core.GitHubLinkOpenRequested) {
	l, err := a.parseLink(ev.Link)
	if err != nil || !l.Pull {
		a.openGitHubTab(now, ev)
		return
	}
	type candidate struct {
		dir string
		wt  core.ID
	}
	var spaces []candidate
	for _, sp := range a.State.Spaces {
		if sp.NoGit || len(sp.Worktrees) == 0 {
			continue
		}
		c := candidate{dir: expandHome(a.Files, sp.Path), wt: sp.Worktrees[0].ID}
		for _, w := range sp.Worktrees {
			if w.ID == ev.WorktreeID {
				c.wt = w.ID
			}
		}
		spaces = append(spaces, c)
	}
	a.background(func() {
		var in core.ID
		for _, c := range spaces {
			for _, r := range a.remotesOf(c.dir) {
				if sameRepo(r.repo, l.Repo) && in == "" {
					in = c.wt
				}
			}
		}
		a.post(func() {
			if in == "" {
				a.openGitHubTab(a.now(), ev)
				return
			}
			a.apply(a.now(), core.OpenPR{WorktreeID: in, Number: l.Number, As: core.TabPR})
		})
	})
}

func (a *App) openGitHubTab(now time.Time, ev core.GitHubLinkOpenRequested) {
	title := ""
	if ref, _, ok := core.GitHubRef(ev.Link); ok {
		if p, ok := a.ghPages[ref]; ok {
			title = pageTitle(p.page)
		}
	}
	a.apply(now, core.OpenGitHubTab{WorktreeID: ev.WorktreeID, Link: ev.Link, Title: title})
}

func pageTitle(p forge.Page) string {
	switch {
	case p.PR != nil:
		return p.PR.PR.Title
	case p.Issue != nil:
		return p.Issue.Title
	}
	return ""
}

func (a *App) GitHubPage(ref string, pull bool) (forge.Page, bool) {
	p, ok := a.ghPages[ref]
	if !ok {
		a.ReadGitHubPage(ref, pull)
		p = a.ghPages[ref]
	}
	return p.page, p.loaded
}

func (a *App) ReadGitHubPage(ref string, pull bool) {
	if a.ghPages == nil {
		a.ghPages = map[string]*ghPage{}
	}
	p, ok := a.ghPages[ref]
	if !ok {
		p = &ghPage{}
		a.ghPages[ref] = p
	}
	if p.page.Read.Reading {
		p.again = true
		return
	}
	p.page.Read.Reading = true
	l, err := a.parseLink(core.RefLink(ref))
	token := a.tokenOfRepo(l.Repo)
	a.background(func() {
		var got forge.Page
		switch {
		case err != nil:
			got.Read.Err = err.Error()
		case !a.readsPulls(l.Repo.Host):
			got.Off = l.Repo.Host + " isn't supported yet: bento reads GitHub and GitLab only."
		case token == "" && a.otherHost(l.Repo.Host):
			got.Off = "Not signed in to " + a.providerFor(l.Repo.Host).View().Words.Site + ": bento can't read it. " + core.GitLabSignInLabel + " in Settings › GitLab."
		case token == "":
			got.Off = "Not signed in to GitHub: bento can't read it. " + core.GitHubSignInLabel + " in Settings › GitHub, or Open on GitHub."
		default:
			got = a.readGitHubPage(token, l, pull)
		}
		a.post(func() {
			p := a.ghPages[ref]
			if got.Read.Err != "" && (p.page.PR != nil || p.page.Issue != nil) {
				p.page.Read = forge.DetailRead{At: p.page.Read.At, Err: got.Read.Err}
			} else {
				p.page = got
				if got.Read.Err == "" && got.Off == "" {
					p.page.Read.At = a.now()
				}
			}
			p.page.Read.Reading, p.loaded = false, true
			if title := pageTitle(p.page); title != "" {
				a.apply(a.now(), core.TitleGitHubTab{Ref: ref, Title: title})
			}
			if p.again {
				p.again = false
				a.ReadGitHubPage(ref, pull)
			}
		})
	})
}

func (a *App) readGitHubPage(token string, l forge.Link, pull bool) forge.Page {
	ctx, cancel := context.WithTimeout(context.Background(), ghReadFor)
	defer cancel()
	c := a.remEnvClient(l.Repo, token)
	var p forge.Page
	if !pull {
		d, err := c.Issue(ctx, l.Repo, l.Number)
		if err != nil {
			p.Read.Err = hostRefused("the read", err).Error()
			return p
		}
		if !d.IsPull {
			p.Issue = &d
			return p
		}
	}
	d, err := c.PRDetail(ctx, l.Repo, l.Number)
	if err != nil {
		p.Read.Err = hostRefused("the read", err).Error()
		var ge *forge.Error
		if errors.As(err, &ge) && ge.Status == 404 {
			w := a.repoWords(l.Repo)
			p.Read.Err = w.Site + " has no " + w.PR + " " + w.Ref(l.Number) + " in " + l.Repo.String() + " that you can read"
		}
		return p
	}
	p.PR = &d
	if p.Files, err = c.PRFiles(ctx, l.Repo, l.Number); err != nil {
		p.FilesErr = hostRefused("the read of its files", err).Error()
	}
	return p
}
