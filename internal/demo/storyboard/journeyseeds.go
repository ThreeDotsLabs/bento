package storyboard

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type job struct {
	branch string
	issue  string
	title  string
	files  []gitdiff.File
}

var (
	job38 = job{branch: "only-best-percent-coupon-applies", issue: "acme/shop#38", title: "Only the best percent coupon applies",
		files: []gitdiff.File{{Path: "cart/cart.go", Kind: gitdiff.Modified, Added: 2, Deleted: 1}, {Path: "cart/coupons.go", Kind: gitdiff.Modified, Added: 11, Deleted: 4}}}
	job52 = job{branch: "fix-empty-cart", issue: "acme/shop#52", title: "Fix the crash on an empty cart",
		files: []gitdiff.File{{Path: "cart/cart.go", Kind: gitdiff.Modified, Added: 4}}}
	job39 = job{branch: "fix-cart-rounding", issue: "acme/shop#39", title: "Round the cart total once",
		files: []gitdiff.File{{Path: "cart/money.go", Kind: gitdiff.Modified, Added: 6, Deleted: 2}}}
)

const TaskJ = "only the best percent coupon applies (#38)"

func made(j job) Seed { return madeAgo(j, 2*time.Minute) }

func madeAgo(j job, ago time.Duration) Seed {
	return func(s *Stage) {
		sp, _ := s.State.SpaceByName("acme-shop")
		at := s.Now.Add(-ago)
		s.DoAt(at, core.NewWorktree{SpaceID: sp.ID, Branch: j.branch, Issue: j.issue, Repo: "acme/shop"})
		sp, _ = s.State.SpaceByName("acme-shop")
		found := make([]core.WorktreeInfo, 0, len(sp.Worktrees)+1)
		for i, wt := range sp.Worktrees {
			found = append(found, core.WorktreeInfo{Branch: wt.Branch, Path: wt.Path, Main: i == 0})
		}
		found = append(found, core.WorktreeInfo{Branch: j.branch, Path: shopPath + "/.worktrees/" + j.branch, Base: "main"})
		s.DoAt(at, core.ImportWorktrees{SpaceID: sp.ID, Found: found})
		wt, _ := s.Worktree(j.branch)
		s.DoAt(at, core.OpenFirstTab{WorktreeID: wt.ID, Background: true})
		ag, ok := s.AgentIn(j.branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", j.branch)
			return
		}
		s.DoAt(at, core.AgentReady{AgentID: ag.ID}, core.AgentSetInfo{AgentID: ag.ID, Model: "Opus 5.5", ContextUsed: 7},
			core.AgentSetTitle{AgentID: ag.ID, Title: j.title})
		s.Changes[j.branch] = j.files
	}
}

func working(branch, activity string) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", branch)
			return
		}
		s.Do(core.AgentSetStatus{AgentID: ag.ID, Status: core.Working}, core.AgentSetActivity{AgentID: ag.ID, Activity: activity})
	}
}

var idleJobs = []Seed{
	madeAgo(job{branch: "bump-go-modules", title: "Bump the Go modules"}, 26*time.Hour),
	madeAgo(job{branch: "checkout-button-copy", issue: "acme/shop#31", title: "Shorter checkout button labels"}, 5*time.Hour),
	madeAgo(job{branch: "orders-csv-export", issue: "acme/shop#34", title: "Export orders as CSV"}, 3*time.Hour),
	madeAgo(job{branch: "search-forgives-typos", issue: "acme/shop#36", title: "Search forgives typos"}, 90*time.Minute),
}

var twoJobs = []Seed{idleJobs[0], idleJobs[1], idleJobs[2], idleJobs[3], made(job52), made(job39),
	working(job52.branch, "Running go test ./cart/..."), working(job39.branch, "Reading cart/money.go"),
	front("main")}

var threeJobs = []Seed{idleJobs[0], idleJobs[1], idleJobs[2], idleJobs[3], made(job52), made(job39), made(job38),
	working(job38.branch, "Running go test ./cart/..."), working(job52.branch, "Running go test ./cart/..."), working(job39.branch, "Reading cart/money.go"),
	front("main")}

func asks(branch, question string) Seed { return asksFor(branch, question, 5*time.Minute) }

func asksFor(branch, question string, ago time.Duration) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", branch)
			return
		}
		s.DoAt(s.Now.Add(-ago), core.AgentSetStatus{AgentID: ag.ID, Status: core.Blocked},
			core.AgentSetWaiting{AgentID: ag.ID, Waiting: core.Waiting{Kind: core.WaitQuestion, Detail: question}})
	}
}

var shipJ38Files = []gitdiff.File{
	{Path: "cart/cart.go", Kind: gitdiff.Modified, Added: 2, Deleted: 1},
	{Path: "cart/coupons.go", Kind: gitdiff.Modified, Added: 11, Deleted: 4},
	{Path: "cart/coupons_test.go", Kind: gitdiff.Modified, Added: 8},
}

var cartJ38 = gitdiff.FileDiff{Path: "cart/cart.go", Hunks: []gitdiff.Hunk{{ID: "j1", OldStart: 18, OldLines: 3, NewStart: 18, NewLines: 4,
	Header: "func (c Cart) Total() Money {", Lines: []gitdiff.Line{
		{Kind: gitdiff.Context, Text: "\tsum := c.Subtotal()", OldNo: 18, NewNo: 18},
		{Kind: gitdiff.Removed, Text: "\treturn sum - c.discounts()", OldNo: 19},
		{Kind: gitdiff.AddedLine, Text: "\t// One pass: only the best percent coupon applies.", NewNo: 19},
		{Kind: gitdiff.AddedLine, Text: "\treturn Apply(c, c.Coupons)", NewNo: 20},
		{Kind: gitdiff.Context, Text: "}", OldNo: 20, NewNo: 21},
	}}}}

func bestPercentJ(from int) []gitdiff.Line {
	words := []string{"", "// bestPercent is the largest percent off among coupons.", "func bestPercent(coupons []Coupon) float64 {",
		"\tbest := 0.0", "\tfor _, c := range coupons {", "\t\tbest = max(best, c.Percent)", "\t}", "\treturn best", "}"}
	var out []gitdiff.Line
	for i, w := range words {
		out = append(out, gitdiff.Line{Kind: gitdiff.AddedLine, Text: w, NewNo: from + i})
	}
	return out
}

var couponsJMoney = gitdiff.FileDiff{Path: "cart/coupons.go", Hunks: []gitdiff.Hunk{{ID: "j2", OldStart: 36, OldLines: 6, NewStart: 36, NewLines: 13,
	Header: "func Apply(cart Cart, coupons []Coupon) Money {", Lines: append([]gitdiff.Line{
		{Kind: gitdiff.Context, Text: "\ttotal := cart.Subtotal()", OldNo: 36, NewNo: 36},
		{Kind: gitdiff.Removed, Text: "\tfor _, c := range coupons {", OldNo: 37},
		{Kind: gitdiff.Removed, Text: "\t\ttotal -= total * c.Percent / 100", OldNo: 38},
		{Kind: gitdiff.Removed, Text: "\t}", OldNo: 39},
		{Kind: gitdiff.Removed, Text: "\treturn total", OldNo: 40},
		{Kind: gitdiff.AddedLine, Text: "\tbest := bestPercent(coupons)", NewNo: 37},
		{Kind: gitdiff.AddedLine, Text: "\treturn total - total.Percent(best)", NewNo: 38},
		{Kind: gitdiff.Context, Text: "}", OldNo: 41, NewNo: 39},
	}, bestPercentJ(40)...)}}}

var PRJ = struct {
	N           int
	Title, Body string
}{53, "Only the best percent coupon applies", "Fixes #38: two percent coupons took more off than either. `Apply` now takes the best percent coupon, in `Money`."}

func shipJ38() []Seed {
	return []Seed{front(job38.branch), statusOf(job38.branch, core.Idle), shipWith38,
		func(s *Stage) { s.Diffs["cart/cart.go"] = cartJ38 }}
}

func shipCard38(s *Stage) {
	s.Changes[job38.branch] = shipJ38Files
	s.Diffs["cart/coupons.go"] = couponsJMoney
	s.Diffs["cart/coupons_test.go"] = couponsTest38
	s.Diffs["cart/cart.go"] = cartJ38
	statusOf(job38.branch, core.Idle)(s)
	stage(s, job38.branch, shipOf38(s)...)
}

func threeAt(more ...Seed) []Seed {
	return append(append([]Seed{acmeShop, unified}, threeJobs...), more...)
}

const (
	SmallJ            = "new worktree for #47 and open a PR when it's done"
	ConciergeJMorning = "what is open in acme/shop this morning?"
	AskJ              = "now do the same for every open issue"
)

var jShipped = []Seed{shipped38, pr53("PENDING"), statusOf(job38.branch, core.Done)}

func jAfter38(more ...Seed) []Seed {
	return threeAt(append(append(shipJ38(), jShipped...), append([]Seed{front("main")}, more...)...)...)
}

var (
	jIssueOne = []Seed{conciergeAsked, planOf(47), planDone, issueWorktrees(core.Working, 47)}
	jIssues   = append(append([]Seed{}, jIssueOne...), planOf(48, 49, 50, 51), planDone, issueWorktrees(core.Working, 48, 49, 50, 51))
)

func pr53(checks string) Seed {
	return func(s *Stage) {
		pr := prOf(s, pullRequest{Number: PRJ.N, Title: PRJ.Title, Author: "you", Branch: job38.branch})
		pr.Checks = checks
		pr.Additions, pr.Deletions, pr.ChangedFiles = 0, 0, len(shipJ38Files)
		for _, f := range shipJ38Files {
			pr.Additions += f.Added
			pr.Deletions += f.Deleted
		}
		if checks != "SUCCESS" {
			pr.MergeState = "BLOCKED"
		}
		for i := range s.PRs {
			if s.PRs[i].Number == PRJ.N {
				s.PRs[i] = pr
				return
			}
		}
		s.PRs = append(s.PRs, pr)
	}
}

func checks53Running(s *Stage) {
	var pr forge.PR
	for _, p := range s.PRs {
		if p.Number == PRJ.N {
			pr = p
		}
	}
	opened := s.Now.Add(-20 * time.Second)
	running := func(name string) forge.Check {
		return forge.Check{Name: name, Status: "IN_PROGRESS", Required: name != "build", Workflow: "ci", Event: "pull_request", Started: opened}
	}
	commits := []forge.Commit{{OID: "a1b2c3d", Short: "a1b2c3d", Headline: Commit38, Author: "you", Date: opened, Checks: "PENDING"}}
	s.Details[PRJ.N] = forge.Detail{PR: pr, Viewer: "you", ApprovalsRequired: 1, BehindKnown: true,
		Body: PRJ.Body, Commits: commits, Checks: []forge.Check{running("lint"), running("test"), running("build")}}
	s.Changes[prKey(PRJ.N)] = shipJ38Files
}

var issueAsks = []struct {
	n        int
	question string
}{
	{48, "Send order times in the customer's timezone or the shop's?"},
	{49, "Delete a cart left 30 days, or only empty it?"},
	{51, "Merge a guest's wishlist into the account's on login?"},
}

func issuesAsk(s *Stage) {
	for i, a := range issueAsks {
		asksFor(issueBranch(a.n), a.question, time.Duration(len(issueAsks)-i)*time.Second)(s)
	}
}

var issueAnswer = map[int]int{48: 1, 49: 0, 51: 0}

func answeredIssue(n int) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(issueBranch(n))
		if !ok {
			s.err = fmt.Errorf("no agent in %s", issueBranch(n))
			return
		}
		for _, is := range shopIssues {
			if is.n == n {
				s.Do(core.AgentSetWaiting{AgentID: ag.ID}, core.AgentSetStatus{AgentID: ag.ID, Status: core.Working},
					core.AgentSetActivity{AgentID: ag.ID, Activity: is.after})
			}
		}
	}
}

func inFront(id core.ID) Seed { return func(s *Stage) { s.Do(core.DeckOpen{PaneID: id}) } }

func pickUp(s *Stage) { s.Do(core.DeckPickUp{}) }
