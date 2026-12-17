package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type issueArgs struct {
	Space       string   `json:"space"`
	Repo        string   `json:"repo"`
	Number      int      `json:"number"`
	On          string   `json:"on"`
	Action      string   `json:"action"`
	Reason      string   `json:"reason"`
	DuplicateOf int      `json:"duplicate_of"`
	Title       *string  `json:"title"`
	Body        *string  `json:"body"`
	Add         []string `json:"add"`
	Remove      []string `json:"remove"`
	Labels      []string `json:"labels"`
	Assignees   []string `json:"assignees"`
	Milestone   *string  `json:"milestone"`
	Why         string   `json:"why"`
	Ref         string   `json:"ref"`
	After       []string `json:"after"`
}

const RefOpenIssue = "open_issue"

type issueSeen struct {
	space core.Space
	repo  forge.Repo
	token string
	words forge.Words
	opens core.ApprovalItem
	place remEnvPlace
}

func (a *App) issueTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw []byte) (any, error) {
	var args issueArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	var seen issueSeen
	var err error
	if lerr := a.onLoop(ctx, func() { seen, err = a.issueSnapshot(caller, args) }); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	if seen.repo.Name == "" && !seen.place.outside() {
		r, rerr := a.remoteRepo(expandHome(a.Files, seen.space.Path), "origin")
		if rerr != nil {
			return nil, fmt.Errorf("%s has no repository on a code host bento can tell: %w", seen.space.Name, rerr)
		}
		seen.repo = r
		seen.token = a.tokenOfRepo(r)
	}
	f := a.forgeFor(seen.repo)
	if !f.Supported() {
		return nil, fmt.Errorf("%s's repository is on %s, which bento doesn't read yet", seen.space.Name, seen.repo.Host)
	}
	seen.words = f.Words()
	seen.place.repo, seen.place.words = seen.repo, seen.words
	if seen.token == "" {
		if err := a.signedInOutside(ctx, seen.repo); err != nil {
			return nil, err
		}
		seen.token = f.Token()
	}
	issues := t.Kind == core.KindOpenIssue
	c, err := f.ClientWithToken(seen.token)
	if err != nil {
		return nil, err
	}
	if err := a.refuseWrites(ctx, c, seen.repo, issues); err != nil {
		return nil, err
	}
	var row core.ApprovalItem
	if t.Kind == core.KindOpenIssue {
		row, err = a.openIssueRow(ctx, seen, args)
	} else {
		row, err = a.updateIssueRow(ctx, seen, args)
	}
	if err != nil {
		return nil, err
	}
	row.Kind, row.Replaces, row.After = t.Kind, strings.TrimSpace(args.Ref), args.After
	if why := strings.TrimSpace(args.Why); why != "" {
		row.Params[core.GitParamWhy] = why
	}
	var out any
	if lerr := a.onLoop(ctx, func() { out, err = a.stageBuilt(a.now(), caller, t, []core.ApprovalItem{row}) }); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) issueSnapshot(caller concierge.Caller, args issueArgs) (issueSeen, error) {
	if err := a.notAnAgentTab(caller); err != nil {
		return issueSeen{}, err
	}
	sc := a.scopeOf(caller.ID)
	place, err := a.remEnvPlaceOf(sc, args.Space, args.Repo)
	if err != nil {
		return issueSeen{}, err
	}
	sp := place.sp
	seen := issueSeen{space: sp, place: place, repo: place.repo}
	if !place.outside() {
		a.pulls.mu.Lock()
		if sv, ok := a.pulls.bySpace[sp.ID]; ok {
			seen.repo = sv.list.Repo
		}
		a.pulls.mu.Unlock()
	}
	if seen.repo.Name != "" {
		seen.token = a.tokenOfRepo(seen.repo)
	}
	switch strings.TrimSpace(args.On) {
	case "":
	case RefOpenIssue:
		if args.Number > 0 {
			return seen, errors.New("pass number or on, not both: number for an issue that is open, on: open_issue for the one your card opens")
		}
		opens, ok := a.openIssueStep(sc)
		if !ok {
			return seen, errors.New("your card has no open_issue row: stage open_issue above this, or pass the number of an issue")
		}
		if opens.Param("space") != string(sp.ID) || place.outside() && opens.Param(core.ParamRepo) != repoRef(place.repo) {
			return seen, errors.New("your open_issue row opens an issue in another repository")
		}
		seen.opens = opens
	default:
		return seen, fmt.Errorf("on is %q: open_issue, the row of your card that opens the issue", args.On)
	}
	return seen, nil
}

func (a *App) openIssueStep(sc toolScope) (core.ApprovalItem, bool) {
	card, ok := a.State.ProposalOf(sc.pane)
	if !ok {
		return core.ApprovalItem{}, false
	}
	var out core.ApprovalItem
	found := false
	for _, rows := range [][]core.ApprovalItem{card.Items, card.Next} {
		for _, it := range rows {
			if it.Kind == core.KindOpenIssue {
				out, found = it, true
			}
		}
	}
	return out, found
}

func issueRowBase(seen issueSeen, n int) core.ApprovalItem {
	p := map[string]string{"number": strconv.Itoa(n)}
	seen.place.put(p)
	p[core.IssueParamRepo] = repoRef(seen.repo)
	row := core.ApprovalItem{Params: p, Detail: seen.place.detail(seen.repo)}
	if seen.opens.ID != "" || seen.opens.Ref != "" {
		p["number"], p[core.CommentParamOn] = "", seen.opens.RefOf()
		row.Needs = []core.RowNeed{{Ref: seen.opens.RefOf(), Why: "it acts on the issue that row opens"}}
	}
	return row
}

func issueName(row core.ApprovalItem) string {
	if n := row.Param("number"); n != "" {
		return "#" + n
	}
	return core.OpenedIssueWords
}

func (a *App) updateIssueRow(ctx context.Context, seen issueSeen, args issueArgs) (core.ApprovalItem, error) {
	word := strings.TrimSpace(args.Action)
	row := issueRowBase(seen, args.Number)
	p := row.Params
	p[core.GitParamAction] = word
	if args.Number <= 0 && p[core.CommentParamOn] == "" {
		return row, errors.New("number is required: the issue (or pull request, for labels, assignees and milestone); or on: open_issue")
	}
	c, err := a.forgeFor(seen.repo).ClientWithToken(seen.token)
	if err != nil {
		return row, err
	}
	var d forge.IssueDetail
	known := false
	if args.Number > 0 {
		var err error
		if d, err = c.Issue(ctx, seen.repo, args.Number); err != nil {
			return row, fmt.Errorf("%s can't read #%d of %s: %w", seen.words.Site, args.Number, seen.repo, err)
		}
		known = true
		p[core.IssueParamStateWas], p[core.IssueParamTitleWas] = d.State, d.Title
		if d.Title != "" {
			row.Detail = fmt.Sprintf("#%d %s · %s", d.Number, d.Title, seen.repo)
		}
	}
	name := issueName(row)
	pull := known && d.IsPull
	if pull && (word == core.IssueWordClose || word == core.IssueWordReopen || word == core.IssueWordEdit) {
		return row, fmt.Errorf("#%d is a pull request: update_pull_request closes, reopens and edits it", args.Number)
	}
	var choices forge.RepoChoices
	readChoices := func() error {
		var err error
		if choices, err = c.Choices(ctx, seen.repo); err != nil {
			return fmt.Errorf("%s can't list %s's labels, people and milestones: %w", seen.words.Site, seen.repo, err)
		}
		return nil
	}
	switch word {
	case core.IssueWordClose:
		reason := cmpOr(strings.TrimSpace(args.Reason), core.IssueReasonCompleted)
		switch reason {
		case core.IssueReasonCompleted, core.IssueReasonNotPlanned:
		case core.IssueReasonDuplicate:
			switch {
			case args.DuplicateOf <= 0:
				return row, errors.New("duplicate_of is required with reason duplicate: the issue it duplicates")
			case args.DuplicateOf == args.Number:
				return row, fmt.Errorf("#%d can't be a duplicate of itself", args.Number)
			}
			if dup, err := c.Issue(ctx, seen.repo, args.DuplicateOf); err != nil {
				return row, fmt.Errorf("%s has no issue #%d bento can read: %w", seen.repo, args.DuplicateOf, err)
			} else if dup.IsPull {
				return row, fmt.Errorf("#%d is a pull request: a duplicate is of an issue", args.DuplicateOf)
			}
			p[core.IssueParamDuplicate] = strconv.Itoa(args.DuplicateOf)
		default:
			return row, fmt.Errorf("reason is completed, not_planned or duplicate, not %q", reason)
		}
		if known && d.State == "CLOSED" {
			return row, fmt.Errorf("#%d is already closed", args.Number)
		}
		p[core.IssueParamReason] = reason
		row.Title = fmt.Sprintf("Close %s %s", name, core.IssueReasonWords(reason, args.DuplicateOf))
		row.Verb = "Close Issue"
	case core.IssueWordReopen:
		if known && d.State != "CLOSED" {
			return row, fmt.Errorf("#%d is open", args.Number)
		}
		row.Title, row.Verb = "Reopen "+name, "Reopen Issue"
	case core.IssueWordEdit:
		if args.Title == nil && args.Body == nil {
			return row, errors.New("edit takes title, body or both: what changes")
		}
		changed := false
		if args.Title != nil {
			t := strings.TrimSpace(*args.Title)
			if t == "" {
				return row, errors.New("title can't be empty")
			}
			p["title"] = t
			changed = changed || t != d.Title
		}
		if args.Body != nil {
			p["body"] = *args.Body
			p[core.IssueParamBodyWas] = d.Body
			changed = changed || strings.TrimSpace(*args.Body) != strings.TrimSpace(d.Body)
		}
		if known && !changed {
			return row, fmt.Errorf("#%d already has that title and description: nothing to edit", args.Number)
		}
		var what []string
		if args.Title != nil {
			what = append(what, "title")
		}
		if args.Body != nil {
			what = append(what, "description")
		}
		row.Title, row.Verb = fmt.Sprintf("Edit %s: %s", name, strings.Join(what, " and ")), "Save"
		row.Editable = slices.DeleteFunc([]string{"title", "body"}, func(k string) bool { _, ok := p[k]; return !ok })
	case core.IssueWordLabels:
		if err := readChoices(); err != nil {
			return row, err
		}
		add, remove, err := changeOf(args, d.Labels, known, func(s string) (string, bool) {
			l, ok := choices.LabelNamed(s)
			return l.Name, ok
		}, "label", labelNames(choices.Labels), seen.repo)
		if err != nil {
			return row, err
		}
		p[core.IssueParamAdd], p[core.IssueParamRemove] = core.IssueListParam(add), core.IssueListParam(remove)
		row.Title, row.Verb = fmt.Sprintf("Label %s: %s", name, plusMinus(add, remove)), "Change Labels"
	case core.IssueWordAssignees:
		if err := readChoices(); err != nil {
			return row, err
		}
		add, remove, err := changeOf(args, d.Assignees, known, choices.Person, "person who can be assigned", choices.People, seen.repo)
		if err != nil {
			return row, err
		}
		p[core.IssueParamAdd], p[core.IssueParamRemove] = core.IssueListParam(add), core.IssueListParam(remove)
		switch {
		case len(remove) == 0:
			row.Title = fmt.Sprintf("Assign %s to %s", name, core.AndList(add))
		case len(add) == 0:
			row.Title = fmt.Sprintf("Unassign %s from %s", core.AndList(remove), name)
		default:
			row.Title = fmt.Sprintf("Assignees of %s: %s", name, plusMinus(add, remove))
		}
		row.Verb = "Change Assignees"
	case core.IssueWordMilestone:
		if args.Milestone == nil {
			return row, errors.New("milestone is required: its title or number, or \"\" to take the issue off its milestone")
		}
		m := strings.TrimSpace(*args.Milestone)
		if m == "" {
			if known && d.Milestone == "" {
				return row, fmt.Errorf("#%d has no milestone", args.Number)
			}
			p[core.IssueParamMilestone], p[core.IssueParamMilestoneNumber] = "", "0"
			row.Title, row.Verb = fmt.Sprintf("Take %s off its milestone", name), "Set Milestone"
			break
		}
		if err := readChoices(); err != nil {
			return row, err
		}
		num, ok := forge.MilestoneNumber(choices.Milestones, m)
		if !ok {
			return row, fmt.Errorf("%s has no open milestone %q: its open milestones are %s", seen.repo, m, orNone(milestoneTitles(choices.Milestones)))
		}
		title := m
		for _, ms := range choices.Milestones {
			if ms.Number == num {
				title = ms.Title
			}
		}
		if known && d.MilestoneNumber == num {
			return row, fmt.Errorf("#%d is in %s already", args.Number, title)
		}
		p[core.IssueParamMilestone], p[core.IssueParamMilestoneNumber] = title, strconv.Itoa(num)
		row.Title, row.Verb = fmt.Sprintf("Milestone of %s: %s", name, title), "Set Milestone"
	default:
		return row, fmt.Errorf("action is close, reopen, edit, labels, assignees or milestone, not %q", word)
	}
	return row, nil
}

func changeOf(args issueArgs, has []string, known bool, find func(string) (string, bool), noun string, all []string, repo forge.Repo) (add, remove []string, err error) {
	if len(args.Add)+len(args.Remove) == 0 {
		return nil, nil, errors.New("add or remove is required: what changes")
	}
	on := func(x string) bool {
		return slices.ContainsFunc(has, func(h string) bool { return strings.EqualFold(h, x) })
	}
	for _, x := range args.Add {
		name, ok := find(x)
		if !ok {
			return nil, nil, fmt.Errorf("%s has no %s %q: they are %s", repo, noun, x, orNone(all))
		}
		if !(known && on(name)) && !slices.Contains(add, name) {
			add = append(add, name)
		}
	}
	for _, x := range args.Remove {
		name, ok := find(x)
		if !ok {
			name = strings.TrimSpace(x)
		}
		if (!known || on(name)) && !slices.Contains(remove, name) {
			remove = append(remove, name)
		}
	}
	if len(add)+len(remove) == 0 {
		return nil, nil, fmt.Errorf("#%d already has that: nothing changes", args.Number)
	}
	return sortedFold(add), sortedFold(remove), nil
}

func plusMinus(add, remove []string) string {
	var parts []string
	for _, x := range add {
		parts = append(parts, "+ "+x)
	}
	for _, x := range remove {
		parts = append(parts, "− "+x)
	}
	return strings.Join(parts, " ")
}

func orNone(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

func labelNames(ls []forge.Label) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.Name
	}
	return out
}

func milestoneTitles(ms []forge.Milestone) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Title
	}
	return out
}

func (a *App) openIssueRow(ctx context.Context, seen issueSeen, args issueArgs) (core.ApprovalItem, error) {
	if args.Title == nil || strings.TrimSpace(*args.Title) == "" {
		return core.ApprovalItem{}, errors.New("title is required")
	}
	p := map[string]string{"title": strings.TrimSpace(*args.Title)}
	seen.place.put(p)
	p[core.IssueParamRepo] = repoRef(seen.repo)
	if args.Body != nil {
		p["body"] = *args.Body
	}
	row := core.ApprovalItem{Params: p, Detail: seen.place.detail(seen.repo)}
	if len(args.Labels)+len(args.Assignees) > 0 || args.Milestone != nil && strings.TrimSpace(*args.Milestone) != "" {
		c, err := a.forgeFor(seen.repo).ClientWithToken(seen.token)
		if err != nil {
			return row, err
		}
		choices, err := c.Choices(ctx, seen.repo)
		if err != nil {
			return row, fmt.Errorf("%s can't list %s's labels, people and milestones: %w", seen.words.Site, seen.repo, err)
		}
		var labels, people []string
		for _, x := range args.Labels {
			l, ok := choices.LabelNamed(x)
			if !ok {
				return row, fmt.Errorf("%s has no label %q: they are %s", seen.repo, x, orNone(labelNames(choices.Labels)))
			}
			labels = append(labels, l.Name)
		}
		for _, x := range args.Assignees {
			login, ok := choices.Person(x)
			if !ok {
				return row, fmt.Errorf("%s has no person who can be assigned %q: they are %s", seen.repo, x, orNone(choices.People))
			}
			people = append(people, login)
		}
		p[core.IssueParamLabels], p[core.IssueParamAssignees] = core.IssueListParam(sortedFold(labels)), core.IssueListParam(sortedFold(people))
		if args.Milestone != nil && strings.TrimSpace(*args.Milestone) != "" {
			num, ok := forge.MilestoneNumber(choices.Milestones, *args.Milestone)
			if !ok {
				return row, fmt.Errorf("%s has no open milestone %q: its open milestones are %s", seen.repo, *args.Milestone, orNone(milestoneTitles(choices.Milestones)))
			}
			for _, m := range choices.Milestones {
				if m.Number == num {
					p[core.IssueParamMilestone], p[core.IssueParamMilestoneNumber] = m.Title, strconv.Itoa(num)
				}
			}
		}
	}
	row.Title, row.Verb = "Open issue: "+p["title"], "Open Issue"
	row.Editable = []string{"title", "body"}
	return row, nil
}

func issueStillAsStaged(it core.ApprovalItem, d forge.IssueDetail) error {
	n, site := it.Param("number"), it.PRWords().SiteName()
	switch it.Param(core.GitParamAction) {
	case core.IssueWordClose:
		if d.State == "CLOSED" {
			return stepError{err: fmt.Errorf("#%s was closed on %s since the row was staged", n, site), noRetry: true, retryWhy: "it is closed already"}
		}
	case core.IssueWordReopen:
		if d.State != "CLOSED" {
			return stepError{err: fmt.Errorf("#%s was reopened on %s since the row was staged", n, site), noRetry: true, retryWhy: "it is open already"}
		}
	case core.IssueWordEdit:
		if was, ok := it.Params[core.IssueParamTitleWas]; ok && was != "" && was != d.Title {
			return stepError{err: fmt.Errorf("#%s's title changed on %s since the row was staged (now %q)", n, site, d.Title), noRetry: true, stageAgain: "stage the edit again from what " + site + " has now"}
		}
		if was, ok := it.Params[core.IssueParamBodyWas]; ok && strings.TrimSpace(was) != strings.TrimSpace(d.Body) {
			return stepError{err: fmt.Errorf("#%s's description changed on %s since the row was staged", n, site), noRetry: true, stageAgain: "stage the edit again from what " + site + " has now"}
		}
	}
	return nil
}

func issueActionOf(it core.ApprovalItem) core.IssueAction {
	p := it.Params
	act := core.IssueAction{SpaceID: core.ID(p["space"]), Repo: p[core.IssueParamRepo], Number: issueNumberParam(it), Kind: core.IssueActionKind(p[core.GitParamAction])}
	switch act.Kind {
	case core.IssueClose:
		act.Reason = p[core.IssueParamReason]
		act.DuplicateOf, _ = strconv.Atoi(p[core.IssueParamDuplicate])
	case core.IssueEdit:
		if t, ok := p["title"]; ok {
			act.Title = &t
		}
		if b, ok := p["body"]; ok {
			act.Body = &b
		}
	case core.IssueLabels, core.IssueAssignees:
		act.Add, act.Remove = core.IssueList(it, core.IssueParamAdd), core.IssueList(it, core.IssueParamRemove)
	case core.IssueMilestone:
		act.Milestone, _ = strconv.Atoi(p[core.IssueParamMilestoneNumber])
		act.MilestoneTitle = p[core.IssueParamMilestone]
	}
	return act
}

func (a *App) executeUpdateIssue(it core.ApprovalItem, done rowDone) {
	act := issueActionOf(it)
	if act.Number <= 0 {
		done.onErr(errors.New("the issue this row acts on was not opened"))
		return
	}
	l, err := a.parseLink(act.Repo)
	var c forge.API
	if err == nil {
		c, err = a.repoAPI(l.Repo)
	}
	if err != nil {
		done.onErr(err)
		return
	}
	actor := a.actor
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		d, err := c.Issue(ctx, l.Repo, act.Number)
		err = hostRefused(fmt.Sprintf("the read of #%d", act.Number), err)
		if err == nil {
			err = issueStillAsStaged(it, d)
		}
		a.post(func() {
			defer a.acting(actor)()
			if err != nil {
				done.onErr(err)
				return
			}
			if d.IsPull {
				act.WorktreeID = a.prWorktree(act.SpaceID, act.Number)
			}
			a.issueActionThen(a.now(), act, func(note string, err error) {
				if err != nil {
					done.onErr(err)
					return
				}
				done(rowResult{Note: note, Out: map[string]string{"url": d.URL}})
			})
		})
	})
}

func (a *App) prWorktree(space core.ID, n int) core.ID {
	sp, ok := a.State.Space(space)
	if !ok || len(sp.Worktrees) == 0 {
		return ""
	}
	for _, wt := range sp.Worktrees {
		if wt.PR.Number == n {
			return wt.ID
		}
	}
	return sp.Worktrees[0].ID
}

func (a *App) executeOpenIssue(it core.ApprovalItem, done rowDone) {
	p := it.Params
	m, _ := strconv.Atoi(p[core.IssueParamMilestoneNumber])
	c := core.IssueCreate{SpaceID: core.ID(p["space"]), Repo: p[core.IssueParamRepo], Title: p["title"], Body: p["body"],
		Labels: core.IssueList(it, core.IssueParamLabels), Assignees: core.IssueList(it, core.IssueParamAssignees), Milestone: m}
	if strings.TrimSpace(c.Title) == "" {
		done.onErr(errors.New("the title is empty"))
		return
	}
	a.issueCreateThen(a.now(), c, func(n int, url string, err error) {
		if err != nil {
			done.onErr(err)
			return
		}
		done(rowResult{Note: fmt.Sprintf("opened #%d", n), Out: map[string]string{"issue": strconv.Itoa(n), "url": url}})
	})
}

func describeIssueEdited(it core.ApprovalItem) string {
	if _, ok := it.Params["title"]; ok && strings.TrimSpace(it.Param("title")) == "" {
		return "the title is empty: write it, or untick the row"
	}
	return ""
}
