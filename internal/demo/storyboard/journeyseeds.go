package storyboard

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

type job struct {
	branch string
	issue  string
	title  string
	files  []gitdiff.File
}

var (
	job38 = job{branch: "only-best-percent-coupon-applies", issue: "acme/shop#38", title: "Only the best percent coupon applies",
		files: []gitdiff.File{{Path: "cart/cart.go", Kind: gitdiff.Modified, Added: 2, Deleted: 1}, {Path: "cart/coupons.go", Kind: gitdiff.Modified, Added: 12, Deleted: 3}}}
	job52 = job{branch: "fix-empty-cart", issue: "acme/shop#52", title: "Fix the crash on an empty cart",
		files: []gitdiff.File{{Path: "cart/cart.go", Kind: gitdiff.Modified, Added: 4}}}
	job39 = job{branch: "fix-cart-rounding", issue: "acme/shop#39", title: "Round the cart total once",
		files: []gitdiff.File{{Path: "cart/money.go", Kind: gitdiff.Modified, Added: 6, Deleted: 2}}}
)

const TaskJ = "only the best percent coupon applies (#38)"

func made(j job) Seed {
	return func(s *Stage) {
		sp, _ := s.State.SpaceByName("acme-shop")
		at := s.Now.Add(-2 * time.Minute)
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

var twoJobs = []Seed{made(job52), made(job39),
	working(job52.branch, "Running go test ./cart/..."), working(job39.branch, "Reading cart/money.go"),
	front("main")}

var threeJobs = []Seed{made(job52), made(job39), made(job38),
	working(job38.branch, "Running go test ./cart/..."), working(job52.branch, "Running go test ./cart/..."), working(job39.branch, "Reading cart/money.go"),
	front("main")}

func asks(branch, question string) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", branch)
			return
		}
		s.DoAt(s.Now.Add(-5*time.Minute), core.AgentSetStatus{AgentID: ag.ID, Status: core.Blocked},
			core.AgentSetWaiting{AgentID: ag.ID, Waiting: core.Waiting{Kind: core.WaitQuestion, Detail: question}})
	}
}

const NoteJ = "use Money here, no floats"

var shipJ38Files = []gitdiff.File{
	{Path: "cart/cart.go", Kind: gitdiff.Modified, Added: 2, Deleted: 1},
	{Path: "cart/coupons.go", Kind: gitdiff.Modified, Added: 12, Deleted: 3},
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

var couponsJ38 = gitdiff.FileDiff{Path: "cart/coupons.go", Hunks: []gitdiff.Hunk{{ID: "j3", OldStart: 36, OldLines: 6, NewStart: 36, NewLines: 15,
	Header: "func Apply(cart Cart, coupons []Coupon) Money {", Lines: append([]gitdiff.Line{
		{Kind: gitdiff.Context, Text: "\ttotal := cart.Subtotal()", OldNo: 36, NewNo: 36},
		{Kind: gitdiff.Removed, Text: "\tfor _, c := range coupons {", OldNo: 37},
		{Kind: gitdiff.Removed, Text: "\t\ttotal -= total * c.Percent / 100", OldNo: 38},
		{Kind: gitdiff.Removed, Text: "\t}", OldNo: 39},
		{Kind: gitdiff.AddedLine, Text: "\tbest := bestPercent(coupons)", NewNo: 37},
		{Kind: gitdiff.AddedLine, Text: "\tdiscount := float64(total) * best / 100", NewNo: 38},
		{Kind: gitdiff.AddedLine, Text: "\ttotal -= Money(discount)", NewNo: 39},
		{Kind: gitdiff.Context, Text: "\treturn total", OldNo: 40, NewNo: 40},
		{Kind: gitdiff.Context, Text: "}", OldNo: 41, NewNo: 41},
	}, bestPercentJ(42)...)}}}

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

func shipJ38(money bool) []Seed {
	return []Seed{front(job38.branch), statusOf(job38.branch, core.Idle), shipWith38(money),
		func(s *Stage) { s.Diffs["cart/cart.go"] = cartJ38 }}
}

func shipCard38(s *Stage) {
	s.Changes[job38.branch] = shipJ38Files
	s.Diffs["cart/coupons.go"] = couponsJ38
	s.Diffs["cart/coupons_test.go"] = couponsTest38
	s.Diffs["cart/cart.go"] = cartJ38
	statusOf(job38.branch, core.Idle)(s)
	stage(s, job38.branch, shipOf38(s)...)
}

func threeAt(more ...Seed) []Seed {
	return append(append([]Seed{acmeShop, unified}, threeJobs...), more...)
}

const AskJ = "start on the five open issues, an agent each"

var jShipped = []Seed{shipped38, pr53("PENDING"), statusOf(job38.branch, core.Done)}

func jAfter38(more ...Seed) []Seed {
	return threeAt(append(append(shipJ38(true), jShipped...), append([]Seed{front("main")}, more...)...)...)
}

var jIssues = []Seed{conciergeAsked, plan, planDone, issueWorktrees(core.Working)}

func pr53(checks string) Seed {
	return func(s *Stage) {
		pr := prOf(s, pullRequest{Number: PRJ.N, Title: PRJ.Title, Author: "you", Branch: job38.branch})
		pr.Checks = checks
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

func failed53(s *Stage) {
	sp, _ := s.State.SpaceByName("acme-shop")
	wt, _ := s.Worktree(job38.branch)
	s.DoAt(s.Now.Add(-3*time.Minute), core.SetPRWaits{SpaceID: sp.ID, Waits: map[core.ID]core.PRWait{
		wt.ID: {Number: PRJ.N, Title: PRJ.Title, Failed: []string{"lint"}}}})
}

func sent53(s *Stage) {
	sp, _ := s.State.SpaceByName("acme-shop")
	wt, _ := s.Worktree(job38.branch)
	s.DoAt(s.Now.Add(-2*time.Minute), core.HandlePR{WorktreeID: wt.ID, Sent: true})
	s.Do(core.SetPRWaits{SpaceID: sp.ID, Waits: map[core.ID]core.PRWait{}})
}

func fixed53(s *Stage) {
	for i := range s.PRs {
		if s.PRs[i].Number == PRJ.N {
			s.PRs[i].Checks, s.PRs[i].MergeState = "SUCCESS", ""
		}
	}
	sent53(s)
}

func checks53Running(s *Stage) { checks53Of(s, checksRunning) }
func checks53(s *Stage)        { checks53Of(s, checksFailed) }
func checks53Fixed(s *Stage)   { checks53Of(s, checksFixed) }

type checksAt int

const (
	checksRunning checksAt = iota
	checksFailed
	checksFixed
)

func checks53Of(s *Stage, at checksAt) {
	var pr github.PR
	for _, p := range s.PRs {
		if p.Number == PRJ.N {
			pr = p
		}
	}
	opened := s.Now.Add(-4 * time.Minute)
	ci := func(name string, took time.Duration) github.Check {
		return github.Check{Name: name, Status: "COMPLETED", Conclusion: "SUCCESS", Required: name != "build", Workflow: "ci", Event: "pull_request", Started: opened, Completed: opened.Add(took)}
	}
	lint := ci("lint", 40*time.Second)
	lint.Conclusion, lint.Why = "FAILURE", `cart/coupons_test.go:31: ineffectual assignment to total`
	test, build := ci("test", 70*time.Second), ci("build", 55*time.Second)
	commits := []github.Commit{{OID: "a1b2c3d", Short: "a1b2c3d", Headline: Commit38, Author: "you", Date: opened, Checks: "FAILURE"}}
	switch at {
	case checksRunning:
		opened = s.Now.Add(-20 * time.Second)
		commits[0].Date, commits[0].Checks = opened, "PENDING"
		running := func(name string) github.Check {
			return github.Check{Name: name, Status: "IN_PROGRESS", Required: name != "build", Workflow: "ci", Event: "pull_request", Started: opened}
		}
		lint, test, build = running("lint"), running("test"), running("build")
	case checksFixed:
		fixedAt := s.Now.Add(-1 * time.Minute)
		lint = github.Check{Name: "lint", Status: "COMPLETED", Conclusion: "SUCCESS", Required: true, Workflow: "ci", Event: "pull_request", Started: fixedAt, Completed: fixedAt.Add(38 * time.Second)}
		commits = append(commits, github.Commit{OID: "5ca1ab1", Short: "5ca1ab1", Headline: "cart: drop the ineffectual assignment", Author: "you", Date: fixedAt, Checks: "SUCCESS"})
	}
	s.Details[PRJ.N] = github.Detail{PR: pr, Viewer: "you", ApprovalsRequired: 1, BehindKnown: true,
		Body: PRJ.Body, Commits: commits, Checks: []github.Check{lint, test, build}}
	s.Changes[prKey(PRJ.N)] = shipJ38Files
}

func doneFinished(s *Stage) { s.Do(core.DoneWithAllFinished{}) }

var issueAsks = []struct {
	n        int
	question string
}{
	{48, "Send order times in the customer's timezone or the shop's?"},
	{49, "Delete a cart left 30 days, or only empty it?"},
	{51, "Merge a guest's wishlist into the account's on login?"},
}

func issuesAsk(s *Stage) {
	for _, a := range issueAsks {
		asks(issueBranch(a.n), a.question)(s)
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

func issuesAnswered(s *Stage) {
	for _, is := range shopIssues {
		st := core.Working
		if is.done {
			st = core.Done
		}
		ag, ok := s.AgentIn(issueBranch(is.n))
		if !ok {
			s.err = fmt.Errorf("no agent in %s", issueBranch(is.n))
			return
		}
		s.Do(core.AgentSetWaiting{AgentID: ag.ID}, core.AgentSetStatus{AgentID: ag.ID, Status: st})
		if st == core.Working {
			s.Do(core.AgentSetActivity{AgentID: ag.ID, Activity: is.after})
		}
	}
}
