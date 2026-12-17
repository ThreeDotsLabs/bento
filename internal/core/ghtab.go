package core

import (
	"strconv"
	"strings"
)

const PaneGitHub PaneKind = "github"

func GitHubRef(link string) (ref string, pull bool, ok bool) {
	ref, ok = IssueRefOf(link)
	if !ok {
		return "", false, false
	}
	return ref, strings.Contains(link, "/pull/") || strings.Contains(link, "/-/merge_requests/"), true
}

func RefParts(ref string) (repo, mark, n string) {
	at := strings.LastIndexAny(ref, "#!")
	if at < 0 {
		return ref, "", ""
	}
	return ref[:at], ref[at : at+1], ref[at+1:]
}

func RefLink(ref string) string {
	repo, mark, n := RefParts(ref)
	host, path, _ := strings.Cut(repo, "/")
	if !strings.Contains(host, ".") || !strings.Contains(path, "/") {
		return ref
	}
	if mark == "!" {
		return "https://" + repo + "/-/merge_requests/" + n
	}
	return "https://" + repo + "/-/issues/" + n
}

func GitHubTabTitle(ref, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ref
	}
	_, mark, n := RefParts(ref)
	return mark + n + " " + title
}

type OpenGitHubLink struct{ Link string }

type GitHubLinkOpenRequested struct {
	Link       string
	WorktreeID ID
}

type OpenGitHubTab struct {
	WorktreeID ID
	Link       string
	Title      string
}

type TitleGitHubTab struct {
	Ref   string
	Title string
}

func (OpenGitHubLink) isCommand()        {}
func (OpenGitHubTab) isCommand()         {}
func (TitleGitHubTab) isCommand()        {}
func (GitHubLinkOpenRequested) isEvent() {}

func gitHubTabOf(wt *Worktree, ref string) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneGitHub && t.only().Link == ref {
			return t
		}
	}
	return nil
}

func (a *applier) applyGitHubTab(cmd Command) error {
	switch c := cmd.(type) {
	case OpenGitHubLink:
		if _, _, ok := GitHubRef(c.Link); !ok {
			return ValidationError{"not a link to an issue or pull/merge request: " + strings.TrimSpace(c.Link)}
		}
		if a.s.ActiveWorktreeID == "" {
			return ValidationError{"no worktree is open: an issue or pull/merge request tab opens in one"}
		}
		a.emit(GitHubLinkOpenRequested{Link: strings.TrimSpace(c.Link), WorktreeID: a.s.ActiveWorktreeID})
		return nil
	case OpenGitHubTab:
		ref, pull, ok := GitHubRef(c.Link)
		if !ok {
			return ValidationError{"not a link to an issue or pull/merge request: " + strings.TrimSpace(c.Link)}
		}
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if t := gitHubTabOf(wt, ref); t != nil {
			a.setSelection(sp.ID, wt.ID, t.ID)
			return nil
		}
		a.addGitHubTab(wt, a.s.newID("tab"), ref, pull, GitHubTabTitle(ref, c.Title))
		return nil
	case TitleGitHubTab:
		for i := range a.s.Spaces {
			for j := range a.s.Spaces[i].Worktrees {
				if t := gitHubTabOf(&a.s.Spaces[i].Worktrees[j], c.Ref); t != nil && !t.Renamed {
					if title := GitHubTabTitle(c.Ref, c.Title); t.Title != title {
						t.Title = title
						a.emit(Renamed{t.ID})
					}
				}
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) addGitHubTab(wt *Worktree, id ID, ref string, pull bool, title string) {
	a.addTab(a.s.homeOf(wt), Tab{ID: id, Title: title}, PaneGitHub, "", "")
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.ID == id {
			p := t.only()
			p.Link = ref
			if pull {
				_, _, n := RefParts(ref)
				p.PR, _ = strconv.Atoi(n)
			}
			a.visitRecent(t.ID)
			a.noteNav(t.ID, false)
		}
	}
}

type gitHubPlace struct{ byContentPlace }

func (gitHubPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	if p.Link == "" {
		return false
	}
	e.Path, e.PR = p.Link, p.PR
	return true
}

func (gitHubPlace) same(e, o RecentTab) bool {
	return o.Kind == PaneGitHub && e.WorktreeID == o.WorktreeID && e.Path == o.Path
}

func (gitHubPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	if t := gitHubTabOf(wt, p.Path); t != nil {
		a.setSelection(sp.ID, wt.ID, t.ID)
		return nil
	}
	a.addGitHubTab(wt, a.freeTabID(p.TabID), p.Path, p.PR > 0, cmpOr(p.Title, p.Path))
	return nil
}

func gitHubPath(ref string, pull bool) string {
	repo, n, _ := strings.Cut(ref, "#")
	if pull {
		return repo + "/pull/" + n
	}
	return repo + "/issues/" + n
}

func (p Pane) GitHubURL() string {
	if l := RefLink(p.Link); l != p.Link {
		return l
	}
	return "https://github.com/" + gitHubPath(p.Link, p.PR > 0)
}
