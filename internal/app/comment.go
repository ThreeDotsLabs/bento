package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type commentArg struct {
	Space       string     `json:"space"`
	Repo        string     `json:"repo"`
	Number      int        `json:"number"`
	Body        string     `json:"body"`
	Thread      string     `json:"thread"`
	Resolve     bool       `json:"resolve"`
	ReplyTo     string     `json:"reply_to"`
	Review      *reviewArg `json:"review"`
	Attachments []string   `json:"attachments"`
	On          string     `json:"on"`
	Ref         string     `json:"ref"`
}

func checkOn(it commentArg) error {
	switch {
	case it.On == "" && it.Number <= 0:
		return errors.New("number is required, or on: open_pr for the pull request your open_pr step opens")
	case it.On == "":
		return nil
	case it.On == RefOpenIssue:
		switch {
		case it.Number > 0:
			return errors.New("pass number or on, not both: number for an issue that is open, on: open_issue for the one your card opens")
		case it.Thread != "" || it.ReplyTo != "" || it.Review != nil:
			return errors.New("the issue your open_issue row opens has no comments yet: post a comment on it")
		}
		return nil
	case it.On != core.RefOpenPR:
		return fmt.Errorf("on is %q: open_pr, the step of your card that opens the pull request", it.On)
	case it.Number > 0:
		return errors.New("pass number or on, not both: number for a pull request that is open, on: open_pr for the one your card opens")
	case it.Thread != "" || it.ReplyTo != "":
		return errors.New("the pull request your open_pr step opens has no threads or comments yet: post a comment or a review on it")
	case it.Review != nil && it.Review.Event != "COMMENT":
		return errors.New("cannot APPROVE or REQUEST_CHANGES on your own pull request: use review.event COMMENT")
	}
	return nil
}

type reviewArg struct {
	Event    string `json:"event"`
	Comments []struct {
		Path        string   `json:"path"`
		Line        int      `json:"line"`
		StartLine   int      `json:"start_line"`
		Side        string   `json:"side"`
		Body        string   `json:"body"`
		Attachments []string `json:"attachments"`
	} `json:"comments"`
}

type commentSeen struct {
	space   core.Space
	repo    forge.Repo
	detail  forge.Detail
	loaded  bool
	use     core.ApprovalItem
	opens   core.ApprovalItem
	dir     string
	viewer  string
	outside bool
}

func (a *App) comment(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Items []commentArg `json:"items"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if len(args.Items) == 0 {
		return nil, errors.New("items is empty: pass what to post")
	}
	var seen []commentSeen
	var token string
	var files gitPlace
	var err error
	if lerr := a.onLoop(ctx, func() {
		if err = a.notAnAgentTab(caller); err != nil {
			return
		}
		token = a.currentToken()
		if seen, err = a.commentSeen(a.scopeOf(caller.ID), args.Items); err != nil {
			return
		}
		if hasAttachments(args.Items) {
			files, err = a.gitPlaceOf(a.scopeOf(caller.ID), "")
		}
	}); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	rows := make([]core.ApprovalItem, len(args.Items))
	for i, it := range args.Items {
		row, err := a.commentRow(ctx, token, it, seen[i])
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		if err := a.attachToPost(&row, it, files); err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		row.Replaces = strings.TrimSpace(it.Ref)
		rows[i] = row
	}
	var out any
	if lerr := a.onLoop(ctx, func() { out, err = a.stageBuilt(a.now(), caller, t, rows) }); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) commentSeen(sc toolScope, items []commentArg) ([]commentSeen, error) {
	seen := make([]commentSeen, len(items))
	for i, it := range items {
		if err := checkOn(it); err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		if it.On == RefOpenIssue {
			s, err := a.onOpenIssue(sc, it)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i+1, err)
			}
			seen[i] = s
			continue
		}
		if it.On != "" {
			s, err := a.onOpenPR(sc, it)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i+1, err)
			}
			seen[i] = s
			continue
		}
		if strings.TrimSpace(it.Repo) != "" {
			place, err := a.remEnvPlaceOf(sc, it.Space, it.Repo)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i+1, err)
			}
			if place.outside() {
				seen[i] = commentSeen{repo: place.repo, outside: true}
				continue
			}
			it.Space = string(place.sp.ID)
		}
		if use, ok := a.stagedUse(sc, it.Space); ok {
			repo, _ := a.linkRepo(use.Param(core.UseParamRepo))
			seen[i] = commentSeen{repo: repo, use: use}
			continue
		}
		sp, err := a.findSpace(sc, it.Space)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		s := commentSeen{space: sp}
		a.pulls.mu.Lock()
		if sv, ok := a.pulls.bySpace[sp.ID]; ok {
			s.repo = sv.list.Repo
			if e, ok := sv.byNumber[it.Number]; ok && e.loaded {
				s.detail, s.loaded = e.detail, true
			}
		}
		a.pulls.mu.Unlock()
		seen[i] = s
	}
	return seen, nil
}

func (a *App) onOpenPR(sc toolScope, it commentArg) (commentSeen, error) {
	opens, ok := a.openPRStep(sc)
	if !ok {
		return commentSeen{}, errors.New("your card has no open_pr step: stage open_pr above this, or pass the number of a pull request that is open")
	}
	sp, wt, ok := a.worktreeOf(opens.Step.Worktree)
	if !ok {
		return commentSeen{}, errors.New("the worktree your open_pr step opens a pull request from is gone")
	}
	if it.Space != "" {
		named, err := a.findSpace(sc, it.Space)
		if err != nil {
			return commentSeen{}, err
		}
		if named.ID != sp.ID {
			return commentSeen{}, fmt.Errorf("your open_pr step opens a %s in %s, not %s", a.spaceWords(sp.ID).PR, sp.Name, named.Name)
		}
	}
	s := commentSeen{space: sp, opens: opens, dir: expandHome(a.Files, wt.Path)}
	a.pulls.mu.Lock()
	if sv, ok := a.pulls.bySpace[sp.ID]; ok {
		s.repo = sv.list.Repo
	}
	if rf := a.forgeFor(s.repo); rf.isOther() {
		s.viewer = a.pulls.host(s.repo.Host).auth.Login
	} else if s.repo.Host == "" || rf.Kind == forge.KindGitHub {
		s.viewer = a.pulls.auth.Login
	}
	a.pulls.mu.Unlock()
	return s, nil
}

func (a *App) onOpenIssue(sc toolScope, it commentArg) (commentSeen, error) {
	opens, ok := a.openIssueStep(sc)
	if !ok {
		return commentSeen{}, errors.New("your card has no open_issue row: stage open_issue above this, or pass the number of an issue")
	}
	sp, ok := a.State.Space(core.ID(opens.Param("space")))
	if !ok {
		return commentSeen{}, errors.New("the space your open_issue row opens an issue in is gone")
	}
	if it.Space != "" {
		named, err := a.findSpace(sc, it.Space)
		if err != nil {
			return commentSeen{}, err
		}
		if named.ID != sp.ID {
			return commentSeen{}, fmt.Errorf("your open_issue row opens an issue in %s, not %s", sp.Name, named.Name)
		}
	}
	s := commentSeen{space: sp, opens: opens}
	s.repo, _ = a.linkRepo(opens.Param(core.IssueParamRepo))
	return s, nil
}

func (a *App) openPRStep(sc toolScope) (core.ApprovalItem, bool) {
	card, ok := a.State.ProposalOf(sc.pane)
	if !ok {
		return core.ApprovalItem{}, false
	}
	for _, rows := range [][]core.ApprovalItem{card.Next, card.Items} {
		for _, it := range rows {
			if it.Kind == core.KindOpenPR && it.Step != nil {
				return it, true
			}
		}
	}
	return core.ApprovalItem{}, false
}

func (a *App) commentRow(ctx context.Context, token string, it commentArg, s commentSeen) (core.ApprovalItem, error) {
	repo := s.repo
	if s.outside {
		if err := a.signedInOutside(ctx, repo); err != nil {
			return core.ApprovalItem{}, err
		}
	}
	if repo.Name == "" {
		r, err := a.remoteRepo(expandHome(a.Files, s.space.Path), "origin")
		if err != nil {
			return core.ApprovalItem{}, fmt.Errorf("%s has no %s repository bento can tell: %w", s.space.Name, a.spaceWords(s.space.ID).Site, err)
		}
		repo = r
	}
	f := a.forgeFor(repo)
	if repo.Host != "" && !f.Supported() {
		return core.ApprovalItem{}, fmt.Errorf("bento doesn't reach %s yet", repo.Host)
	}
	token = f.TokenOr(token)
	var c forge.API
	if token != "" {
		var err error
		if c, err = f.ClientWithToken(token); err != nil {
			return core.ApprovalItem{}, err
		}
		if err := a.refuseArchived(ctx, c, repo); err != nil {
			return core.ApprovalItem{}, err
		}
	}
	n := it.Number
	w := f.Words()
	p := map[string]string{"space": string(s.space.ID), "number": strconv.Itoa(n), core.CommentParamRepo: repoRef(repo), "body": strings.TrimSpace(it.Body)}
	putRepoForge(p, repo, w)
	row := core.ApprovalItem{Params: p, Detail: s.space.Name + " · " + repo.String()}
	if s.outside {
		delete(p, "space")
		row.Detail = repo.String() + " on " + w.Site
	}
	if s.use.Ref != "" {
		p["space"], row.Detail = "", "the repository above · "+repo.String()
		row.Needs = []core.RowNeed{{Ref: s.use.Ref}}
	}
	if it.On == RefOpenIssue {
		if p["body"] == "" {
			return row, errors.New("body is required")
		}
		p["number"], p[core.CommentParamOn] = "", s.opens.RefOf()
		core.PostContext{OnIssue: true}.Put(p)
		row.Needs = append(row.Needs, core.RowNeed{Ref: s.opens.RefOf(), Why: "it posts on the issue that row opens"})
		row.Kind, row.Title = core.KindComment, "Comment on "+core.OpenedIssueWords
		row.Detail = "issue: " + s.opens.Param("title")
		row.Editable = []string{"body"}
		return row, nil
	}
	if it.On != "" {
		return a.openedRow(ctx, it, s, row, w)
	}
	detail, loaded := s.detail, s.loaded
	if !loaded && c != nil && (it.Thread != "" || it.ReplyTo != "" || it.Review != nil) {
		if d, err := c.PRDetail(ctx, repo, n); err == nil {
			detail, loaded = d, true
		}
	}
	switch {
	case it.Review != nil:
		row, err := reviewRow(row, it, w.Ref(n))
		if err != nil {
			return row, err
		}
		on := a.postOnNumber(ctx, token, repo, n, detail, loaded)
		on.Last = nil
		if loaded && it.Review.Event != "COMMENT" && detail.Viewer != "" && strings.EqualFold(detail.PR.Author, detail.Viewer) {
			return row, fmt.Errorf("you opened %s: %s refuses APPROVE and REQUEST_CHANGES on your own %s: review.event COMMENT", w.Ref(n), w.Site, w.PR)
		}
		on.Put(row.Params)
		if token != "" {
			a.reviewCode(ctx, token, repo, detail, loaded, row.Params, it)
		}
		return row, nil
	case it.Thread != "":
		if p["body"] == "" {
			return row, errors.New("body is required")
		}
		row.Kind, row.Title = core.KindReply, "Reply on "+w.Ref(n)
		p["thread"] = it.Thread
		if it.Resolve {
			p["resolve"] = "true"
		}
		if loaded {
			th, ok := threadIn(detail, it.Thread)
			if !ok {
				return row, fmt.Errorf("%s has no review thread %s: take its id from get_pull_request", w.Ref(n), it.Thread)
			}
			row.Title += " " + th.Path
			if th.Line > 0 {
				row.Title += fmt.Sprintf(":%d", th.Line)
			}
			if len(th.Comments) > 0 {
				first := th.Comments[0]
				row.Detail = "thread by @" + first.Author + ": " + firstLineOf(first.Body)
			}
			on := postOn(detail)
			on.Path, on.Line, on.ThreadURL = th.Path, th.Line, th.URL
			if len(th.Comments) > 0 {
				last := th.Comments[len(th.Comments)-1]
				on.Answers, on.AnswersAuthor, on.AnswersAt = last.Body, last.Author, last.Created
			}
			for _, l := range forge.HunkTail(th.DiffHunk, 4) {
				on.Code = append(on.Code, core.CodeLine{No: l.No, Text: l.Text})
			}
			on.Put(p)
		}
		row.Editable = []string{"body", "resolve"}
		return row, nil
	case it.ReplyTo != "":
		if p["body"] == "" {
			return row, errors.New("body is required")
		}
		author, quote, ok := commentIn(detail, it.ReplyTo)
		if !ok {
			if token == "" {
				return row, errors.New(a.notSignedIn(repo.Host) + ": bento can't read the comment the reply quotes")
			}
			if c != nil {
				if d, err := c.Issue(ctx, repo, n); err == nil {
					for _, cm := range d.Comments {
						if cm.ID == it.ReplyTo {
							author, quote, ok = cm.Author, cm.Body, true
						}
					}
				}
			}
		}
		if !ok {
			return row, fmt.Errorf("%s has no comment %s: take its id from get_pull_request's conversation or get_issue's comments", w.Ref(n), it.ReplyTo)
		}
		row.Kind, row.Title = core.KindComment, "Reply to @"+author+" on "+w.Ref(n)
		p[core.CommentParamReplyTo], p[core.CommentParamQuote], p[core.CommentParamQuoteAuthor] = it.ReplyTo, quote, author
		on := a.postOnNumber(ctx, token, repo, n, detail, loaded)
		on.Answers, on.AnswersAuthor = quote, author
		on.Put(p)
		row.Detail = "quotes: " + firstLineOf(quote)
		row.Editable = []string{"body"}
		return row, nil
	}
	if p["body"] == "" {
		return row, errors.New("body is required")
	}
	row.Kind, row.Title = core.KindComment, "Comment on "+w.Ref(n)
	if loaded && detail.PR.Title != "" {
		row.Detail = w.PR + ": " + detail.PR.Title
	}
	a.postOnNumber(ctx, token, repo, n, detail, loaded).Put(p)
	row.Editable = []string{"body"}
	return row, nil
}

func (a *App) openedRow(ctx context.Context, it commentArg, s commentSeen, row core.ApprovalItem, w forge.Words) (core.ApprovalItem, error) {
	p := row.Params
	p["number"], p[core.CommentParamOn] = "", core.RefOpenPR
	row.Needs = append(row.Needs, core.RowNeed{Ref: core.RefOpenPR, Why: "it posts on the " + w.PR + " that step opens"})
	on := core.PostContext{OnTitle: s.opens.Param("title"), OnAuthor: s.viewer}
	if s.opens.Step.Target.Branch != "" && s.opens.Param("base") != "" {
		on.OnRefs = s.opens.Step.Target.Branch + " → " + s.opens.Param("base")
	}
	if it.Review != nil {
		row, err := reviewRow(row, it, "on "+core.OpenedPR(coreWords(w)))
		if err != nil {
			return row, err
		}
		on.Put(row.Params)
		if err := a.reviewHere(ctx, s.dir, s.opens.Param("base"), row.Params, it, w); err != nil {
			return row, err
		}
		return row, nil
	}
	if p["body"] == "" {
		return row, errors.New("body is required")
	}
	row.Kind, row.Title = core.KindComment, "Comment on "+core.OpenedPR(coreWords(w))
	on.Put(p)
	row.Editable = []string{"body"}
	return row, nil
}

func (a *App) reviewHere(ctx context.Context, dir, base string, p map[string]string, it commentArg, w forge.Words) error {
	g := a.gitAt(dir)
	old := ""
	if bp, err := gitdiff.BranchBase(ctx, g, base); err == nil {
		old = bp.MergeBase
	}
	diffs := map[string]*git.FileDiff{}
	texts := map[string]string{}
	for i, c := range it.Review.Comments {
		side := "RIGHT"
		if strings.EqualFold(c.Side, "LEFT") {
			side = "LEFT"
		}
		start := c.Line
		if c.StartLine > 0 && c.StartLine < c.Line {
			start = c.StartLine
		}
		if old != "" {
			d, ok := diffs[c.Path]
			if !ok {
				if fd, err := g.FileDiff(ctx, git.Commit(git.Oid(old)), git.Worktree, c.Path, git.DiffOptions{}); err == nil {
					d = &fd
				}
				diffs[c.Path] = d
			}
			if d != nil {
				if why := outsideDiff(w, *d, c.Path, side, start, c.Line); why != "" {
					return fmt.Errorf("review comment %d: %s", i+1, why)
				}
			}
		}
		if i >= 20 {
			continue
		}
		rev := ""
		if side == "LEFT" {
			if old == "" {
				continue
			}
			rev = old
		}
		key := rev + "\x00" + c.Path
		text, ok := texts[key]
		if !ok {
			if lines, err := gitdiff.ShowFile(a.Files, ctx, g, dir, rev, c.Path); err == nil {
				text = strings.Join(lines, "\n")
			}
			texts[key] = text
		}
		if text == "" {
			continue
		}
		core.PutReviewCommentCode(p, i, codeAround(text, start, c.Line))
	}
	return nil
}

func outsideDiff(w forge.Words, d git.FileDiff, path, side string, start, line int) string {
	if len(d.Hunks) == 0 {
		return path + " has no changes in the " + w.PR + ": " + w.Site + " takes inline comments only on its diff; say it in the review's body instead"
	}
	if start <= 0 {
		start = line
	}
	var ranges []string
	for _, h := range d.Hunks {
		from, n := h.NewStart, h.NewLines
		if side == "LEFT" {
			from, n = h.OldStart, h.OldLines
		}
		if n == 0 {
			continue
		}
		if start >= from && line <= from+n-1 {
			return ""
		}
		ranges = append(ranges, linesWords(from, from+n-1))
	}
	of := "of the new file"
	if side == "LEFT" {
		of = "of the old file"
	}
	if len(ranges) == 0 {
		return fmt.Sprintf("%s has no lines %s in the %s's diff: %s takes inline comments only on its diff", path, of, w.PR, w.Site)
	}
	return fmt.Sprintf("%s:%s is outside the %s's diff: its changed lines %s (with 3 around them) are %s; %s takes inline comments only there, a range within one of them",
		path, linesWords(start, line), w.PR, of, strings.Join(ranges, ", "), w.Site)
}

func linesWords(from, to int) string {
	if from == to {
		return strconv.Itoa(from)
	}
	return strconv.Itoa(from) + "–" + strconv.Itoa(to)
}

func reviewRow(row core.ApprovalItem, it commentArg, on string) (core.ApprovalItem, error) {
	r := it.Review
	words := core.ReviewEventWords(r.Event)
	if words == "" {
		return row, fmt.Errorf("review.event is %q: COMMENT, REQUEST_CHANGES or APPROVE", r.Event)
	}
	if len(r.Comments) == 0 && r.Event != "APPROVE" && row.Params["body"] == "" {
		return row, errors.New("a review needs comments or a body")
	}
	p := row.Params
	p[core.ReviewParamEvent] = r.Event
	p[core.ReviewParamComments] = strconv.Itoa(len(r.Comments))
	row.Editable = []string{"body", core.ReviewParamEvent}
	for i, c := range r.Comments {
		if strings.TrimSpace(c.Path) == "" || c.Line <= 0 || strings.TrimSpace(c.Body) == "" {
			return row, fmt.Errorf("review comment %d: path, line and body are required", i+1)
		}
		side := strings.ToUpper(c.Side)
		if side != "LEFT" {
			side = "RIGHT"
		}
		p[core.ReviewCommentKey(i, "path")] = c.Path
		p[core.ReviewCommentKey(i, "line")] = strconv.Itoa(c.Line)
		if c.StartLine > 0 && c.StartLine < c.Line {
			p[core.ReviewCommentKey(i, "start_line")] = strconv.Itoa(c.StartLine)
		}
		p[core.ReviewCommentKey(i, "side")] = side
		p[core.ReviewCommentKey(i, "body")] = strings.TrimSpace(c.Body)
		row.Editable = append(row.Editable, core.ReviewCommentKey(i, "body"))
	}
	row.Kind = core.KindReview
	row.Title = "Review " + on + " · " + words
	if len(r.Comments) > 0 {
		row.Title += " · " + plural(len(r.Comments), "inline comment", "inline comments")
	}
	return row, nil
}

func threadIn(d forge.Detail, id string) (forge.Thread, bool) {
	for _, t := range d.Threads {
		if t.ID == id {
			return t, true
		}
	}
	return forge.Thread{}, false
}

func commentIn(d forge.Detail, id string) (author, body string, ok bool) {
	for _, e := range d.Events {
		if e.Kind == "IssueComment" && e.ID == id {
			return e.Actor, e.Body, true
		}
	}
	return "", "", false
}

func (a *App) repoParam(p map[string]string) (forge.Repo, bool) {
	a.pulls.mu.Lock()
	s, ok := a.pulls.bySpace[core.ID(p["space"])]
	var own forge.Repo
	if ok {
		own = s.list.Repo
	}
	a.pulls.mu.Unlock()
	ref := p[core.CommentParamRepo]
	if own.Name != "" && (ref == "" || strings.EqualFold(core.RepoRef(own.Host, own.Owner, own.Name), ref)) {
		return own, true
	}
	if r, ok := a.linkRepo(ref); ok && r.Name != "" {
		return r, true
	}
	return forge.Repo{}, false
}

func (a *App) commentTarget(p map[string]string) (forge.Repo, forge.API, error) {
	repo, ok := a.repoParam(p)
	if !ok {
		return forge.Repo{}, nil, errors.New("bento can't tell which repository to post on")
	}
	stagedKind := a.inferRowKind(p, repo)
	if !stagedKind.Supported() {
		f := resolvedForge{Kind: stagedKind, Host: repo.Host, app: a}
		return forge.Repo{}, nil, f.Err()
	}
	if repo.Host != "" && a.resolveHost(repo.Host).Kind != stagedKind {
		if stagedKind == forge.KindGitLab {
			return forge.Repo{}, nil, fmt.Errorf("%s is no longer configured as GitLab; add it in Settings › GitLab before retrying", repo.Host)
		}
		return forge.Repo{}, nil, fmt.Errorf("%s is no longer configured as %s", repo.Host, stagedKind.SiteName())
	}
	repo.Kind = stagedKind
	f := a.forgeFor(repo)
	token := f.Token()
	if token == "" {
		return forge.Repo{}, nil, a.notSignedInTo(repo.Host, func(u *reportpb.Usage) { u.CodeHost.Comments.Failed++ })
	}
	c, err := f.ClientWithToken(token)
	if err != nil {
		return forge.Repo{}, nil, err
	}
	return repo, c, nil
}

func (a *App) executeComment(it core.ApprovalItem, sha string, done rowDone) {
	p := it.Params
	repo, c, err := a.commentTarget(p)
	if err != nil {
		done.onErr(err)
		return
	}
	n, _ := strconv.Atoi(p["number"])
	pt, err := a.postTextsOf(it)
	if err != nil {
		done.onErr(err)
		return
	}
	body := core.FillSha(p["body"], sha)
	quote := p[core.CommentParamQuote]
	space := core.ID(p["space"])
	actor := a.actor
	a.background(func() {
		texts := map[string]string{"body": body}
		err := pt.place(a, context.Background(), c, repo, texts)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var u string
		if err == nil {
			body := texts["body"]
			if quote != "" {
				body = core.QuotedReply(quote, body)
			}
			u, err = c.IssueComment(ctx, repo, n, !core.PostContextOf(func(k string) string { return p[k] }).OnIssue, body)
		}
		err = a.commentRefused(ctx, c, repo, "the comment", err)
		a.post(func() {
			defer a.acting(actor)()
			a.postedOn(space, repo, n)
			if err != nil {
				done.onErr(err)
				return
			}
			a.count(func(u *reportpb.Usage) { u.CodeHost.Comments.CommentsAdded++ })
			done(rowResult{Out: map[string]string{"url": u}})
		})
	})
}

func (a *App) executeReply(it core.ApprovalItem, sha string, done rowDone) {
	p := it.Params
	repo, c, err := a.commentTarget(p)
	if err != nil {
		done.onErr(err)
		return
	}
	n, _ := strconv.Atoi(p["number"])
	thread, body, resolve := p["thread"], core.FillSha(p["body"], sha), p["resolve"] == "true"
	went := it.Went(core.PostedReply)
	pt, err := a.postTextsOf(it)
	if err != nil && !went {
		done.onErr(err)
		return
	}
	space := core.ID(p["space"])
	actor := a.actor
	a.background(func() {
		var err error
		posted := false
		if !went {
			texts := map[string]string{"body": body}
			err = pt.place(a, context.Background(), c, repo, texts)
			body = texts["body"]
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if !went && err == nil {
			if _, err = c.Reply(ctx, thread, "", body); err == nil {
				posted = true
				a.post(func() { a.markPosted(it.ID, core.PostedReply) })
			} else {
				err = counted(hostRefused("the reply", err), hostFailed(func(u *reportpb.Usage) { u.CodeHost.Comments.Failed++ }, hostWhy(err)))
			}
		}
		if err == nil && resolve {
			if rerr := c.Resolve(ctx, thread, true); rerr != nil {
				err = hostFailedAs("The reply went, but the thread wasn't resolved", rerr)
			}
		}
		a.post(func() {
			defer a.acting(actor)()
			a.postedOn(space, repo, n)
			if posted {
				a.count(func(u *reportpb.Usage) { u.CodeHost.Comments.CommentsAdded++ })
			}
			if err != nil {
				done.onErr(err)
				return
			}
			res := rowResult{Out: map[string]string{"url": a.forgeFor(repo).PRURL(repo, n)}}
			if went {
				res.Note = "the reply went before"
				if resolve {
					res.Note += "; resolved the thread"
				}
			}
			done(res)
		})
	})
}

func (a *App) executeReview(it core.ApprovalItem, done rowDone) {
	p := it.Params
	repo, c, err := a.commentTarget(p)
	if err != nil {
		done.onErr(err)
		return
	}
	n, _ := strconv.Atoi(p["number"])
	pt, err := a.postTextsOf(it)
	if err != nil {
		done.onErr(err)
		return
	}
	count, _ := strconv.Atoi(p[core.ReviewParamComments])
	drafts := make([]forge.ReviewDraft, 0, count)
	for i := range count {
		line, _ := strconv.Atoi(p[core.ReviewCommentKey(i, "line")])
		start, _ := strconv.Atoi(p[core.ReviewCommentKey(i, "start_line")])
		drafts = append(drafts, forge.ReviewDraft{Path: p[core.ReviewCommentKey(i, "path")], Line: line, StartLine: start,
			Side: p[core.ReviewCommentKey(i, "side")], Body: p[core.ReviewCommentKey(i, "body")]})
	}
	event, body := p[core.ReviewParamEvent], p["body"]
	space := core.ID(p["space"])
	actor := a.actor
	a.background(func() {
		texts := map[string]string{"body": body}
		for i, d := range drafts {
			texts[core.ReviewCommentKey(i, "body")] = d.Body
		}
		err := pt.place(a, context.Background(), c, repo, texts)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var u string
		if err == nil {
			for i := range drafts {
				drafts[i].Body = texts[core.ReviewCommentKey(i, "body")]
			}
			u, err = c.PostReview(ctx, repo, n, event, texts["body"], drafts)
		}
		err = a.commentRefused(ctx, c, repo, "the review", err)
		a.post(func() {
			defer a.acting(actor)()
			a.postedOn(space, repo, n)
			if err != nil {
				done.onErr(err)
				return
			}
			a.count(func(u *reportpb.Usage) { u.CodeHost.Comments.CommentsAdded++ })
			done(rowResult{Out: map[string]string{"url": u}})
		})
	})
}

func (a *App) postedOn(space core.ID, repo forge.Repo, n int) {
	a.settle(a.now(), "posted:"+repo.String()+"#"+strconv.Itoa(n), func() {
		if repo.Name != "" {
			a.rereadPages(repo, n)
		}
		sp, ok := a.State.Space(space)
		if !ok {
			return
		}
		for _, wt := range sp.Worktrees {
			if wt.PR.Number == n {
				a.refreshPRDetail(wt.ID, n)
			}
		}
	})
}

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func describeCommentEdited(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindReview:
		if core.ReviewEventWords(it.Param(core.ReviewParamEvent)) == "" {
			return "pick Comment, Request changes or Approve"
		}
		count, _ := strconv.Atoi(it.Param(core.ReviewParamComments))
		for i := range count {
			if strings.TrimSpace(it.Param(core.ReviewCommentKey(i, "body"))) == "" {
				return fmt.Sprintf("the comment on %s is empty: write it, or untick the review", it.Param(core.ReviewCommentKey(i, "path")))
			}
		}
		return ""
	}
	if strings.TrimSpace(it.Param("body")) == "" {
		return "the text is empty: write it, or untick the row"
	}
	return ""
}

func (a *App) shipReplies(it core.ApprovalItem, sha string, done rowDone) {
	repo, c, err := a.commentTarget(it.Params)
	if err != nil {
		done.onErr(err)
		return
	}
	lines := it.ShipReplies()
	space := core.ID(it.Param("space"))
	mark := func(key string) { a.post(func() { a.markPosted(it.ID, key) }) }
	actor := a.actor
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var failed error
		replies, resolves := 0, 0
		for _, r := range lines {
			if r.Off || it.Went(r.PostedKey()) && (!r.Resolve || it.Went(r.ResolvedKey())) {
				continue
			}
			body := core.FillSha(r.Body, sha)
			var err error
			what := r.Title + " didn't go"
			switch r.Kind {
			case core.KindReply:
				if !it.Went(r.PostedKey()) {
					if _, err = c.Reply(ctx, r.Thread, "", body); err == nil {
						mark(r.PostedKey())
						replies++
					}
				}
				if err == nil && r.Resolve {
					if err = c.Resolve(ctx, r.Thread, true); err == nil {
						mark(r.ResolvedKey())
						resolves++
					} else {
						what = r.Title + " went, but the thread wasn't resolved"
					}
				}
			default:
				if r.Quote != "" {
					body = core.QuotedReply(r.Quote, body)
				}
				if _, err = c.IssueComment(ctx, repo, r.Number, true, body); err == nil {
					mark(r.PostedKey())
					replies++
				}
			}
			if err != nil {
				failed = counted(hostFailedAs(what, err), hostFailed(func(u *reportpb.Usage) { u.CodeHost.Comments.Failed++ }, hostWhy(err)))
				break
			}
		}
		a.post(func() {
			defer a.acting(actor)()
			for _, r := range lines {
				a.postedOn(space, repo, r.Number)
			}
			if replies > 0 {
				a.count(func(u *reportpb.Usage) { u.CodeHost.Comments.CommentsAdded += uint32(replies) })
			}
			if failed != nil {
				if replies > 0 {
					failed = fmt.Errorf("Posted %s. %w", plural(replies, "reply", "replies"), failed)
				}
				done.onErr(failed)
				return
			}
			note := "posted " + plural(replies, "reply", "replies")
			if resolves > 0 {
				note += ", resolved " + plural(resolves, "thread", "threads")
			}
			done(rowResult{Note: note})
		})
	})
}

func (a *App) markPosted(item core.ID, key string) {
	if card, ok := a.cardOfItem(item); ok {
		a.apply(a.now(), core.RowPosted{CardID: card.ID, ItemID: item, Key: key})
	}
}

func postOn(d forge.Detail) core.PostContext {
	c := core.PostContext{OnTitle: d.PR.Title, OnURL: d.PR.URL, OnState: strings.ToLower(d.PR.State), OnAuthor: d.PR.Author}
	if d.PR.HeadRef != "" && d.PR.BaseRef != "" {
		c.OnRefs = d.PR.HeadRef + " → " + d.PR.BaseRef
	}
	for _, e := range d.Events {
		if e.Kind == "IssueComment" && strings.TrimSpace(e.Body) != "" {
			c.Last = append(c.Last, core.PostComment{Author: e.Actor, At: e.At, Body: e.Body})
		}
	}
	return c
}

const reviewCodeLines = 6

func (a *App) reviewCode(ctx context.Context, token string, repo forge.Repo, d forge.Detail, loaded bool, p map[string]string, it commentArg) {
	head, base := "", ""
	if loaded {
		head, base = d.PR.HeadOID, d.PR.BaseRef
	}
	texts := map[string]string{}
	for i, c := range it.Review.Comments {
		if i >= 20 {
			break
		}
		ref := head
		if strings.EqualFold(c.Side, "LEFT") {
			ref = base
		}
		key := ref + "\x00" + c.Path
		text, ok := texts[key]
		if !ok {
			if cl, cerr := a.forgeFor(repo).ClientWithToken(token); cerr == nil {
				if t, found, err := cl.File(ctx, repo, c.Path, ref); err == nil && found {
					text = t
				}
			}
			texts[key] = text
		}
		if text == "" {
			continue
		}
		start := c.Line
		if c.StartLine > 0 && c.StartLine < c.Line {
			start = c.StartLine
		}
		core.PutReviewCommentCode(p, i, codeAround(text, start, c.Line))
	}
}

func codeAround(text string, from, to int) []core.CodeLine {
	lines := strings.Split(text, "\n")
	if to <= 0 || to > len(lines) {
		return nil
	}
	first := max(1, min(from, to-reviewCodeLines+1))
	out := make([]core.CodeLine, 0, to-first+1)
	for n := first; n <= to; n++ {
		out = append(out, core.CodeLine{No: n, Text: lines[n-1]})
	}
	return out
}

func (a *App) postOnNumber(ctx context.Context, token string, repo forge.Repo, n int, d forge.Detail, loaded bool) core.PostContext {
	if loaded && d.PR.Number == n {
		return postOn(d)
	}
	if token == "" {
		return core.PostContext{}
	}
	cl, err := a.forgeFor(repo).ClientWithToken(token)
	if err != nil {
		return core.PostContext{}
	}
	if d, err := cl.PRDetail(ctx, repo, n); err == nil && d.PR.Number == n {
		return postOn(d)
	}
	if is, err := cl.Issue(ctx, repo, n); err == nil {
		c := core.PostContext{OnTitle: is.Title, OnURL: is.URL, OnIssue: true, OnState: strings.ToLower(is.State), OnAuthor: is.Author}
		for _, cm := range is.Comments {
			if strings.TrimSpace(cm.Body) != "" {
				c.Last = append(c.Last, core.PostComment{Author: cm.Author, Body: cm.Body})
			}
		}
		return c
	}
	return core.PostContext{}
}
