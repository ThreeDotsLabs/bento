package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const issuesFor = time.Minute

type issuesRead struct {
	list forge.IssueList
	err  string
	busy bool
	at   time.Time
}

type choicesRead struct {
	choices forge.RepoChoices
	err     string
	busy    bool
	at      time.Time
}

func (a *App) repoOfSpace(space core.ID) (forge.API, forge.Repo, error) {
	a.pulls.mu.Lock()
	repo := a.pulls.space(space).list.Repo
	a.pulls.mu.Unlock()
	if repo.Owner == "" {
		return nil, forge.Repo{}, errors.New("bento hasn't read the space's repository on its host yet")
	}
	c, err := a.repoAPI(repo)
	return c, repo, err
}

func (a *App) repoAPI(repo forge.Repo) (forge.API, error) {
	f := a.forgeFor(repo)
	if !f.Supported() {
		return nil, f.Err()
	}
	tok := f.Token()
	if tok == "" {
		return nil, signedOut(f.NotSignedIn())
	}
	return f.ClientWithToken(tok)
}

func (a *App) outsideRepo(ref string) (forge.API, forge.Repo, error) {
	l, err := a.parseLink(ref)
	if err != nil {
		return nil, forge.Repo{}, err
	}
	if !a.forgeFor(l.Repo).Supported() {
		return nil, l.Repo, fmt.Errorf("bento doesn't reach %s yet", l.Repo.Host)
	}
	c, err := a.repoAPI(l.Repo)
	return c, l.Repo, err
}

func repoRef(r forge.Repo) string { return core.RepoRef(r.Host, r.Owner, r.Name) }

func (a *App) siteOf(repo forge.Repo) string { return a.repoWords(repo).Site }

func (a *App) Issues(wt core.ID, state forge.IssueState) (forge.IssueList, string) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return forge.IssueList{}, "the worktree is gone"
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	repo := s.list.Repo
	token := a.tokenLocked(repo.Host)
	if s.issues == nil {
		s.issues = map[forge.IssueState]*issuesRead{}
	}
	r, ok := s.issues[state]
	now := a.now()
	if ok && (r.busy || now.Sub(r.at) < issuesFor) {
		a.pulls.mu.Unlock()
		if r.busy && r.at.IsZero() {
			return forge.IssueList{}, "reading"
		}
		return r.list, r.err
	}
	if token == "" || repo.Owner == "" {
		a.pulls.mu.Unlock()
		return forge.IssueList{}, a.notSignedIn(repo.Host)
	}
	if !ok {
		r = &issuesRead{}
		s.issues[state] = r
	}
	r.busy = true
	a.pulls.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c, err := a.forgeFor(repo).ClientWithToken(token)
		var list forge.IssueList
		if err == nil {
			list, err = c.Issues(ctx, repo, state)
			list.ListedAt = a.now()
		}
		a.post(func() {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			got := &issuesRead{list: list, at: a.now()}
			if err != nil {
				got.err = hostSentence(a.siteOf(repo)+" can't list "+repo.String()+"'s issues", err)
				if old := a.pulls.space(sp.ID).issues[state]; old != nil && !old.at.IsZero() {
					got.list = old.list
				}
			}
			a.pulls.space(sp.ID).issues[state] = got
		})
	})
	if ok && !r.at.IsZero() {
		return r.list, r.err
	}
	return forge.IssueList{}, "reading"
}

func (a *App) KnownIssues(wt core.ID, state forge.IssueState) (forge.IssueList, string) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return forge.IssueList{}, ""
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[sp.ID]
	if !ok {
		return forge.IssueList{}, ""
	}
	if r := s.issues[state]; r != nil {
		return r.list, r.err
	}
	return forge.IssueList{}, ""
}

func (a *App) RefreshIssues(wt core.ID) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return
	}
	a.staleIssues(sp.ID)
}

func (a *App) staleIssues(space core.ID) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	for _, r := range a.pulls.space(space).issues {
		if !r.busy {
			r.at = r.at.Add(-issuesFor)
		}
	}
}

func (a *App) RepoChoices(repo string) (forge.RepoChoices, string) {
	l, err := a.parseLink(repo)
	if err != nil {
		return forge.RepoChoices{}, err.Error()
	}
	a.pulls.mu.Lock()
	token := a.tokenLocked(l.Repo.Host)
	if a.issueChoices == nil {
		a.issueChoices = map[string]*choicesRead{}
	}
	r, ok := a.issueChoices[repo]
	if ok && (r.busy || a.now().Sub(r.at) < issuesFor) {
		a.pulls.mu.Unlock()
		if r.busy {
			return forge.RepoChoices{}, "reading"
		}
		return r.choices, r.err
	}
	if token == "" {
		a.pulls.mu.Unlock()
		return forge.RepoChoices{}, a.notSignedIn(l.Repo.Host)
	}
	a.issueChoices[repo] = &choicesRead{busy: true}
	a.pulls.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c, err := a.forgeFor(l.Repo).ClientWithToken(token)
		var ch forge.RepoChoices
		if err == nil {
			ch, err = c.Choices(ctx, l.Repo)
		}
		a.post(func() {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			got := &choicesRead{choices: ch, at: a.now()}
			if err != nil {
				got.err = hostSentence(a.siteOf(l.Repo)+" can't list "+repo+"'s labels, people and milestones", err)
			}
			a.issueChoices[repo] = got
		})
	})
	return forge.RepoChoices{}, "reading"
}

func (a *App) issueAction(now time.Time, act core.IssueAction) {
	a.issueActionThen(now, act, nil)
}

func (a *App) issueActionThen(now time.Time, act core.IssueAction, then func(note string, err error)) {
	finish := func(note string, err error) {
		if then != nil {
			then(note, err)
		}
	}
	actor := a.actor
	wrote, failed := issueWrite(act.Kind)
	ended := func(err error) error {
		err = counted(err, hostFailed(failed, hostWhy(err)))
		if then == nil {
			a.Analytics.Error(a.actorCtx(), err)
		}
		return err
	}
	l, err := a.parseLink(act.Repo)
	var c forge.API
	if err == nil {
		if c, err = a.repoAPI(l.Repo); err != nil {
			a.apply(now, core.AddNotice{Notice: a.signInNotice(l.Repo.Host)})
			err = ended(err)
		}
	}
	if err != nil {
		a.refuse(act, err.Error())
		finish("", err)
		return
	}
	repo := l.Repo
	busy := a.startBusy(act)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		done, err := doIssueAction(ctx, c, repo, act)
		why := hostWhy(err)
		err = hostRefused(fmt.Sprintf("the change to #%d", act.Number), a.whyRefused(ctx, c, repo, err))
		if err != nil {
			err = counted(err, hostFailed(failed, why))
		}
		a.post(func() {
			defer a.acting(actor)()
			busy(err != nil)
			now := a.now()
			if err != nil {
				a.refuse(act, err.Error())
				if then == nil {
					a.Analytics.Error(a.actorCtx(), err)
					title := a.siteOf(repo) + " refused the change"
					if unreachableHost(err) {
						title = "Could not change the issue"
					}
					n := core.Notice{Retry: act}
					hostFailedNotice(&n, title, err)
					a.apply(now, core.AddNotice{Notice: n})
				}
			} else {
				a.count(wrote)
				n := core.Notice{Title: done, Info: true}
				if act.Kind == core.IssueClose {
					n.Until = now.Add(core.PRCloseUndoFor)
					n.Actions = []core.NoticeAction{{Label: "Undo", Cmd: core.IssueAction{SpaceID: act.SpaceID, WorktreeID: act.WorktreeID, Repo: act.Repo, Number: act.Number, Kind: core.IssueReopen, Link: act.Link}}}
				}
				a.apply(now, core.AddNotice{Notice: n})
			}
			a.issueChanged(act.SpaceID, act.WorktreeID, act.Repo, act.Number, act.Link)
			if err != nil {
				finish("", err)
				return
			}
			finish(strings.ToLower(done[:1])+done[1:], nil)
		})
	})
}

func doIssueAction(ctx context.Context, c forge.API, repo forge.Repo, act core.IssueAction) (string, error) {
	n := act.Number
	switch act.Kind {
	case core.IssueClose:
		if body := strings.TrimSpace(act.Comment); body != "" {
			if _, err := c.IssueComment(ctx, repo, n, false, body); err != nil {
				return "", err
			}
		}
		reason := forge.ClosedCompleted
		switch act.Reason {
		case core.IssueReasonNotPlanned:
			reason = forge.ClosedNotPlanned
		case core.IssueReasonDuplicate:
			reason = forge.ClosedDuplicate
		}
		if err := c.CloseIssue(ctx, repo, n, reason, act.DuplicateOf); err != nil {
			return "", err
		}
		return fmt.Sprintf("Closed #%d %s", n, core.IssueReasonWords(act.Reason, act.DuplicateOf)), nil
	case core.IssueReopen:
		return fmt.Sprintf("Reopened #%d", n), c.ReopenIssue(ctx, repo, n)
	case core.IssueEdit:
		return fmt.Sprintf("Saved #%d", n), c.EditIssue(ctx, repo, n, act.Title, act.Body)
	case core.IssueLabels:
		if err := c.AddLabels(ctx, repo, n, act.Add); err != nil {
			return "", err
		}
		return fmt.Sprintf("Changed #%d's labels", n), c.RemoveLabels(ctx, repo, n, act.Remove)
	case core.IssueAssignees:
		if err := c.AddAssignees(ctx, repo, n, act.Add); err != nil {
			return "", err
		}
		return fmt.Sprintf("Changed who #%d is assigned to", n), c.RemoveAssignees(ctx, repo, n, act.Remove)
	case core.IssueMilestone:
		if act.Milestone == 0 {
			return fmt.Sprintf("Took #%d off its milestone", n), c.SetMilestone(ctx, repo, n, 0)
		}
		return fmt.Sprintf("Put #%d in %s", n, cmpOr(act.MilestoneTitle, "its milestone")), c.SetMilestone(ctx, repo, n, act.Milestone)
	case core.IssueComment:
		_, err := c.IssueComment(ctx, repo, n, false, act.Comment)
		return fmt.Sprintf("Commented on #%d", n), err
	}
	return "", fmt.Errorf("unknown issue action %q", act.Kind)
}

func (a *App) issueChanged(space, wt core.ID, repo string, number int, link string) {
	if link == "" {
		if l, err := a.parseLink(repo); err == nil {
			link = a.forgeFor(l.Repo).IssueURL(l.Repo, number)
		}
	}
	ref, onPage := a.pageRefOf(link)
	a.settle(a.now(), "issue:"+repo+"#"+strconv.Itoa(number), func() {
		if space != "" {
			a.staleIssues(space)
		}
		if _, open := a.ghPages[ref]; onPage && open {
			a.ReadGitHubPage(ref, a.ghPages[ref].page.PR != nil)
		}
		if wt != "" {
			a.refreshPRDetail(wt, number)
		}
	})
}

func (a *App) issueCreate(now time.Time, c core.IssueCreate) {
	a.issueCreateThen(now, c, nil)
}

func (a *App) issueCreateThen(now time.Time, c core.IssueCreate, then func(n int, url string, err error)) {
	finish := func(n int, url string, err error) {
		if then != nil {
			then(n, url, err)
		}
	}
	actor := a.actor
	failed := func(u *reportpb.Usage) { u.CodeHost.Issues.Created.Failed++ }
	l, err := a.parseLink(c.Repo)
	var cl forge.API
	if err == nil {
		if cl, err = a.repoAPI(l.Repo); err != nil {
			err = counted(err, hostFailed(failed, hostWhy(err)))
			if then == nil {
				a.Analytics.Error(a.actorCtx(), err)
			}
		}
	}
	if err != nil {
		a.refuse(c, err.Error())
		finish(0, "", err)
		return
	}
	busy := a.startBusy(c)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		n, url, err := cl.CreateIssue(ctx, l.Repo, forge.NewIssue{Title: strings.TrimSpace(c.Title), Body: c.Body, Labels: c.Labels, Assignees: c.Assignees, Milestone: c.Milestone})
		why := hostWhy(err)
		err = hostRefused("the new issue", a.whyRefused(ctx, cl, l.Repo, err))
		if err != nil {
			err = counted(err, hostFailed(failed, why))
		}
		a.post(func() {
			defer a.acting(actor)()
			busy(err != nil)
			now := a.now()
			if err != nil {
				if then == nil {
					a.Analytics.Error(a.actorCtx(), err)
				}
				a.refuse(c, err.Error())
				finish(0, "", err)
				return
			}
			a.count(func(u *reportpb.Usage) { u.CodeHost.Issues.Created.Ok++ })
			if c.SpaceID != "" {
				a.settle(now, "issues:"+string(c.SpaceID), func() { a.staleIssues(c.SpaceID) })
			}
			if then == nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: fmt.Sprintf("Opened #%d %s", n, strings.TrimSpace(c.Title)), Info: true}})
				if c.WorktreeID != "" {
					a.apply(now, core.OpenGitHubTab{WorktreeID: c.WorktreeID, Link: url, Title: strings.TrimSpace(c.Title)})
				}
			}
			finish(n, url, nil)
		})
	})
}

func sortedFold(xs []string) []string {
	out := slices.Clone(xs)
	slices.SortFunc(out, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return out
}

func issueNumberParam(it core.ApprovalItem) int {
	n, _ := strconv.Atoi(it.Param("number"))
	return n
}
