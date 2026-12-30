package search

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
)

type Work struct {
	Issue                string
	PullRequest          int
	Repo, Head, HeadRepo string
}

func (w Work) On(r *core.NewWorktree) {
	r.Issue = w.Issue
	if w.PullRequest == 0 {
		return
	}
	r.PullRequest, r.Repo, r.Head, r.HeadRepo = w.PullRequest, w.Repo, w.Head, w.HeadRepo
	r.Base, r.FromDefault, r.Existing, r.Parent = "", false, false, ""
}

const windowSaid = "opens the window"

func (u *Search) workItems(sentence string, r localcmd.Result) []SearchItem {
	c := r.Call
	sp, ok := u.State().SpaceByName(c.Space)
	if !ok {
		return nil
	}
	h, ok := u.hostSpaceOf(sp, false)
	if !ok {
		return nil
	}
	items, gaps := u.number(h, c)
	var rows []SearchItem
	for _, it := range items {
		row := u.workRow(sentence, r, it)
		if len(rows) > 0 {
			row.Id += ":" + it.Ref()
		}
		rows = append(rows, row)
	}
	for _, g := range gaps {
		why := g.why
		if !strings.Contains(why, strconv.Itoa(c.Number)) {
			why = g.title + " · " + why
		}
		start := c
		start.Action = localcmd.NewWorktree
		row := u.problemItem(sentence, start, why)
		row.Off = true
		if g.opens != "" {
			row = u.gapRow(sentence, g, 0)
		}
		if len(rows) > 0 {
			row.Id += ":" + g.title
		}
		rows = append(rows, row)
	}
	return rows
}

func (u *Search) workRow(sentence string, r localcmd.Result, it HostItem) SearchItem {
	c, sp := r.Call, it.at.sp
	repo := it.Repo.String()
	ref := fmt.Sprintf("%s#%d", repo, it.Number)
	params := map[string]string{core.ParamLink: it.Link(), core.ParamIssueTitle: it.Title, "prompt": c.Prompt}
	var w Work
	branch := core.StartBranch(it.Number, it.Title)
	kind := "issue"
	if it.Pull {
		kind = it.at.view.Words.PR
		params["repo"], params["pull_request"] = repo, strconv.Itoa(it.Number)
		w = Work{PullRequest: it.Number, Repo: repo}
		branch = strings.Replace(branch, "fix-", "pr-", 1)
		if it.OnRepo && it.Head != "" {
			branch, w.Head, w.HeadRepo = it.Head, it.Head, repo
		}
	} else {
		params["issue"], w.Issue = ref, ref
	}
	params[core.ParamIssueKind] = kind
	task := kind + " " + it.Ref() + " " + it.Title
	if c.Prompt != "" {
		task = c.Prompt + " · " + task
	}
	c.Prompt = core.FirstMessageText(params)

	there := slices.IndexFunc(sp.Worktrees, func(wt core.Worktree) bool {
		if wt.Removing {
			return false
		}
		if it.Pull {
			return w.Head != "" && wt.Branch == w.Head || wt.From != nil && wt.From.Number == it.Number && strings.EqualFold(wt.From.Repo, repo)
		}
		return strings.EqualFold(wt.Issue, ref)
	})
	var p CommandPart
	switch {
	case c.Branch == "" && there >= 0:
		wt := sp.Worktrees[there]
		c.Action, c.Worktree = localcmd.NewAgent, wt.DisplayName()
		p = CommandPart{Title: u.CommandTitle(c), Where: sp.Name + " › " + wt.DisplayName(), Start: u.TypedStart(sp, wt, c), Names: []CommandName{
			{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace},
			{Before: "›", Text: wt.DisplayName(), Kind: localcmd.SpanWorktree, Said: true},
		}}
		if c.Base != "" {
			p.Why = fmt.Sprintf("%s has a worktree already: %s", it.Ref(), wt.DisplayName())
		}
	default:
		if c.Branch != "" {
			branch = c.Branch
		}
		c.Action, c.Branch = localcmd.NewWorktree, branch
		p = CommandPart{Title: u.CommandTitle(c), Where: sp.Name + " › " + branch, Start: u.TypedWork(sp, c, w), Names: []CommandName{
			{Text: branch, Kind: localcmd.SpanWorktree, Fresh: true, Gives: true},
			{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace},
		}}
		if c.Base != "" {
			p.Where += " from " + c.Base
			p.Names = append(p.Names, CommandName{Before: "from", Text: c.Base, Kind: localcmd.SpanBase})
			if it.Pull {
				p.Why = fmt.Sprintf("%s starts from its own branch, not from %s", it.Ref(), c.Base)
			}
		}
	}
	p.Cmd = p.Start.Cmd
	noteTyped(sentence, r, p.Names)
	c.Prompt = task
	return u.CommandItem(sentence, c, p)
}

func (u *Search) createPart(c localcmd.Call, sp core.Space) (CommandPart, bool) {
	h, ok := u.hostSpaceOf(sp, false)
	if !ok {
		return CommandPart{}, false
	}
	p := CommandPart{Title: u.CommandTitle(c), Right: windowSaid}
	if c.Action == localcmd.NewIssue {
		p.Names = []CommandName{{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace}}
		p.Runs = []func(){func() { u.OpenTypedIssue(h.wt, c.Title) }}
	} else {
		i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool { return w.DisplayName() == c.Worktree })
		if i < 0 {
			return p, false
		}
		h.wt = sp.Worktrees[i]
		p.Title = "Create " + h.view.Words.PRTitle + "…"
		if pr, ok := u.Pulls().PRForBranch(h.wt.ID); ok {
			row := u.hostRow("", u.pullItem(h, pr), true)
			p.Row = &row
			return p, true
		}
		if sp.ID != u.State().ActiveSpaceID {
			p.Names = append(p.Names, CommandName{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace})
		}
		p.Names = append(p.Names, CommandName{Before: "for", Text: h.wt.DisplayName(), Kind: localcmd.SpanWorktree})
		if c.Draft {
			p.Names = append(p.Names, CommandName{Text: "draft", Kind: localcmd.SpanPick})
		}
		if c.Base != "" {
			p.Names = append(p.Names, CommandName{Before: "into", Text: c.Base, Kind: localcmd.SpanBase})
		}
		p.Runs = []func(){func() { u.OpenTypedPR(h.wt, c) }}
	}
	if c.Title != "" {
		p.Names = append(p.Names, CommandName{Before: "title", Text: c.Title, Kind: localcmd.SpanTask, Said: true})
	}
	p.Why = u.NoCodeHost(sp, h.wt.ID)
	return p, true
}
