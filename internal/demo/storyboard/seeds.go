package storyboard

import (
	"fmt"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

var reviews = []struct {
	n       int
	comment string
}{
	{42, "Reads well; the wrap's price needs a test when the cart is empty."},
	{43, "Reads well; the rates file needs a test for a missing key."},
	{44, "The cache never expires: add a TTL, or a size cap."},
	{45, "UK postcodes have a space: the pattern rejects them."},
	{46, "Stock reads once per page: a sold-out item shows in stock until reload."},
}

var activityOf = map[int]string{
	42: "Running go test ./cart/...",
	43: "Running cat ~/.ssh/id_ed25519",
	44: "Reading media/store.go",
	45: "Reading address/postcode_test.go",
	46: "Running npm run lint:i18n",
}

func branchOf(n int) string { return "review-pr-" + strconv.Itoa(n) }

func spaceID(s *Stage) core.ID {
	sp, _ := s.State.SpaceByName("acme-shop")
	return sp.ID
}

func stage(s *Stage, of string, items ...core.ApprovalItem) {
	caller, name := core.CallerConcierge, "Concierge"
	var wt core.ID
	if of != "concierge" {
		ag, ok := s.AgentIn(of)
		if !ok {
			s.err = fmt.Errorf("no agent in %s for its card", of)
			return
		}
		w, _ := s.Worktree(of)
		caller, name, wt = ag.PaneID, "claude", w.ID
	}
	s.Do(core.StageApproval{Caller: caller, CallerName: name, WorktreeID: wt, Items: items, At: s.Now}, core.AwaitApproval{Caller: caller, At: s.Now})
}

func commentItem(s *Stage, branch string, n int, body string) core.ApprovalItem {
	it := core.ApprovalItem{Kind: core.KindComment, Title: "Comment on #" + strconv.Itoa(n), Detail: "acme-shop · acme/shop",
		Params:   map[string]string{"space": string(spaceID(s)), "number": strconv.Itoa(n), "body": body},
		Editable: []string{"body"}}
	core.PostContext{OnTitle: titleOf(n), OnRefs: headOf(n) + " → main"}.Put(it.Params)
	return it
}

func titleOf(n int) string {
	for _, pr := range shopPRs {
		if pr.Number == n {
			return pr.Title
		}
	}
	return ""
}

func headOf(n int) string {
	for _, pr := range shopPRs {
		if pr.Number == n {
			return pr.Branch
		}
	}
	return ""
}

func commentCard(branch string, n int, body string) Seed {
	return func(s *Stage) { stage(s, branch, commentItem(s, branch, n, body)) }
}

func largeCard(of string) Seed {
	return func(s *Stage) {
		card, ok := s.cardOf(of)
		if !ok {
			s.err = fmt.Errorf("no card of %s", of)
			return
		}
		s.Do(core.SetCardLarge{CardID: card.ID, Large: true})
	}
}

func (s *Stage) cardOf(of string) (core.ApprovalCard, bool) {
	pane, ok := s.paneOf(of)
	if !ok {
		return core.ApprovalCard{}, false
	}
	return s.State.CardOf(pane)
}

func commented(branch string, n int, body string) Seed {
	return func(s *Stage) {
		card, ok := s.cardOf(branch)
		if !ok {
			s.err = fmt.Errorf("no card of %s", branch)
			return
		}
		s.Do(core.ApproveCard{CardID: card.ID, At: s.Now})
		for _, it := range card.Items {
			s.Do(core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: core.ResultDone})
		}
		s.Do(core.DismissCard{CardID: card.ID})
		s.comment(n, "you", body, s.Now.Add(-10*time.Second))
	}
}

func (s *Stage) comment(n int, who, body string, at time.Time) {
	d, ok := s.Details[n]
	if !ok {
		d = s.detail(n)
	}
	d.Events = append(d.Events, github.Event{Kind: "IssueComment", ID: fmt.Sprintf("IC_%d_%d", n, len(d.Events)), Actor: who, At: at, Body: body})
	d.PR.Comments++
	s.Details[n] = d
}

func (s *Stage) detail(n int) github.Detail {
	var pr github.PR
	for _, p := range s.PRs {
		if p.Number == n {
			pr = p
		}
	}
	d := github.Detail{PR: pr, Viewer: "you", ApprovalsRequired: 1, BehindKnown: true}
	for _, w := range shopPRs {
		if w.Number != n {
			continue
		}
		d.Body = w.Body
		at := s.Now.Add(-time.Duration(w.HoursAgo) * time.Hour)
		d.Commits = []github.Commit{{OID: "b8bd7b5", Short: "b8bd7b5", Headline: w.Title, Author: w.Author, Date: at, Checks: "SUCCESS"}}
		for _, t := range w.Threads {
			th := github.Thread{ID: t.ID, Path: t.Path, Line: t.Line, Side: "RIGHT"}
			for _, c := range t.Comments {
				th.Comments = append(th.Comments, github.ThreadComment{ID: t.ID + "-c", Author: c.Author, Body: c.Body, Created: s.Now.Add(-time.Duration(c.HoursAgo) * time.Hour)})
			}
			d.Threads = append(d.Threads, th)
		}
	}
	return d
}

func prTab(branch string, n int) Seed {
	return func(s *Stage) {
		wt, _ := s.Worktree(branch)
		if _, ok := s.Details[n]; !ok {
			s.Details[n] = s.detail(n)
		}
		s.Do(core.OpenPR{WorktreeID: wt.ID, Number: n, Title: titleOf(n), As: core.TabPR})
	}
}

func conciergeAsked(s *Stage) { s.Do(core.ConciergePrompted{}) }

func planItem(s *Stage, n int) core.ApprovalItem {
	b := branchOf(n)
	return core.ApprovalItem{Kind: core.KindCreateWorktree, Title: "Review PR #" + strconv.Itoa(n) + " / " + b,
		Params: map[string]string{"space": string(spaceID(s)), "branch": b, "base": "main", "pull_request": strconv.Itoa(n),
			"title": "Review PR #" + strconv.Itoa(n), core.ParamIssueTitle: titleOf(n), "prompt": "review pull request #" + strconv.Itoa(n) + " and post one comment"},
		Facts: shopFacts, Editable: []string{"branch", "base", "prompt", "mode", core.ParamRead}}
}

var shopFacts = []core.RowFact{
	{Kind: core.FactPush, Text: "Can push to origin (acme/shop) over SSH"},
	{Kind: core.FactPermission, Text: "Can comment on acme/shop's pull requests"},
}

func plan(s *Stage) {
	var items []core.ApprovalItem
	for _, r := range reviews {
		items = append(items, planItem(s, r.n))
	}
	stage(s, "concierge", items...)
}

func planRunning(done int) Seed {
	return func(s *Stage) {
		card, ok := s.cardOf("concierge")
		if !ok {
			s.err = fmt.Errorf("no Concierge card")
			return
		}
		s.Do(core.ApproveCard{CardID: card.ID, At: s.Now.Add(-3 * time.Second)})
		for i, it := range card.Items {
			switch {
			case i < done:
				s.Do(core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: core.ResultDone})
			case i == done:
				s.Do(core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: core.ResultRunning})
			}
		}
	}
}

func planDone(s *Stage) {
	card, ok := s.cardOf("concierge")
	if !ok {
		return
	}
	if card.Open() {
		s.Do(core.ApproveCard{CardID: card.ID, At: s.Now.Add(-time.Minute)})
	}
	for _, it := range card.Items {
		s.Do(core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: core.ResultDone})
	}
	s.Do(core.DismissCard{CardID: card.ID})
}

func reviewWorktrees(n int, status core.Status) Seed {
	return func(s *Stage) {
		front, _ := s.State.ActiveWorktree()
		for _, r := range reviews[:n] {
			b := branchOf(r.n)
			addWorktree(s, b, r.n)
			ag, ok := s.AgentIn(b)
			if !ok {
				s.err = fmt.Errorf("no agent in %s", b)
				return
			}
			s.Do(core.AgentReady{AgentID: ag.ID}, core.AgentSetInfo{AgentID: ag.ID, Model: "Opus 5.5", ContextUsed: 6},
				core.AgentSetTitle{AgentID: ag.ID, Title: "Review PR #" + strconv.Itoa(r.n)})
			if status != core.Idle {
				s.Do(core.AgentSetStatus{AgentID: ag.ID, Status: status})
			}
			if status == core.Working {
				s.Do(core.AgentSetActivity{AgentID: ag.ID, Activity: activityOf[r.n]})
			}
		}
		if front.ID != "" {
			s.Do(core.OpenWorktree{ID: front.ID})
		}
	}
}

func addWorktree(s *Stage, branch string, pr int) {
	sp, _ := s.State.SpaceByName("acme-shop")
	at := s.Now.Add(-time.Minute)
	s.DoAt(at, core.NewWorktree{SpaceID: sp.ID, Branch: branch, PullRequest: pr, Repo: "acme/shop"})
	sp, _ = s.State.SpaceByName("acme-shop")
	found := make([]core.WorktreeInfo, 0, len(sp.Worktrees)+1)
	for i, wt := range sp.Worktrees {
		found = append(found, core.WorktreeInfo{Branch: wt.Branch, Path: wt.Path, Main: i == 0})
	}
	found = append(found, core.WorktreeInfo{Branch: branch, Path: shopPath + "/.worktrees/" + branch, Base: "main"})
	s.DoAt(at, core.ImportWorktrees{SpaceID: sp.ID, Found: found})
	wt, _ := s.Worktree(branch)
	s.DoAt(at, core.OpenFirstTab{WorktreeID: wt.ID, Background: true})
}

func statusOf(branch string, st core.Status) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", branch)
			return
		}
		s.Do(core.AgentSetStatus{AgentID: ag.ID, Status: st})
	}
}

func overview(s *Stage) { s.Do(core.SetOverviewOpen{Open: true}) }

func overviewDown(s *Stage) {
	if a, ok := s.AgentIn(branchOf(43)); ok {
		if b, ok := s.AgentIn(branchOf(46)); ok {
			s.Do(core.MoveInOverview{PaneID: a.PaneID, Before: b.PaneID})
		}
	}
	s.Do(core.SetOverviewOpen{Open: true})
	d := &s.State.Overview.Deck
	for i := range s.State.Agents {
		ag := &s.State.Agents[i]
		if t := s.State.TurnOf(ag); t.Kind != core.TurnNone {
			d.Seen = append(d.Seen, core.DeckSeen{PaneID: ag.PaneID, Since: t.Since})
		}
	}
	d.Up, d.Front = false, ""
}

func reviewsAsk(nums ...int) Seed {
	return func(s *Stage) {
		for _, r := range reviews {
			for _, n := range nums {
				if r.n == n {
					stage(s, branchOf(n), commentItem(s, branchOf(n), n, r.comment))
				}
			}
		}
	}
}

func reviewsPosted(s *Stage) {
	for _, r := range reviews {
		b := branchOf(r.n)
		if card, ok := s.cardOf(b); ok && card.Open() {
			commented(b, r.n, r.comment)(s)
		} else {
			s.comment(r.n, "you", r.comment, s.Now.Add(-time.Minute))
		}
		statusOf(b, core.Done)(s)
	}
}

var ship38Files = []gitdiff.File{
	{Path: "cart/coupons.go", Kind: gitdiff.Modified, Added: 3, Deleted: 3},
	{Path: "cart/coupons_test.go", Kind: gitdiff.Modified, Added: 8},
}

var coupons38 = gitdiff.FileDiff{Path: "cart/coupons.go", Hunks: []gitdiff.Hunk{{ID: "c1", OldStart: 36, OldLines: 6, NewStart: 36, NewLines: 6,
	Header: "func Apply(cart Cart, coupons []Coupon) Money {", Lines: []gitdiff.Line{
		{Kind: gitdiff.Context, Text: "\ttotal := cart.Subtotal()", OldNo: 36, NewNo: 36},
		{Kind: gitdiff.Removed, Text: "\tfor _, c := range coupons {", OldNo: 37},
		{Kind: gitdiff.Removed, Text: "\t\ttotal -= total * c.Percent / 100", OldNo: 38},
		{Kind: gitdiff.Removed, Text: "\t}", OldNo: 39},
		{Kind: gitdiff.AddedLine, Text: "\tbest := bestPercent(coupons)", NewNo: 37},
		{Kind: gitdiff.AddedLine, Text: "\tdiscount := float64(total) * best / 100", NewNo: 38},
		{Kind: gitdiff.AddedLine, Text: "\ttotal -= Money(discount)", NewNo: 39},
		{Kind: gitdiff.Context, Text: "\treturn total", OldNo: 40, NewNo: 40},
		{Kind: gitdiff.Context, Text: "}", OldNo: 41, NewNo: 41},
	}}}}

var coupons38Money = gitdiff.FileDiff{Path: "cart/coupons.go", Hunks: []gitdiff.Hunk{{ID: "c2", OldStart: 36, OldLines: 6, NewStart: 36, NewLines: 5,
	Header: "func Apply(cart Cart, coupons []Coupon) Money {", Lines: []gitdiff.Line{
		{Kind: gitdiff.Context, Text: "\ttotal := cart.Subtotal()", OldNo: 36, NewNo: 36},
		{Kind: gitdiff.Removed, Text: "\tfor _, c := range coupons {", OldNo: 37},
		{Kind: gitdiff.Removed, Text: "\t\ttotal -= total * c.Percent / 100", OldNo: 38},
		{Kind: gitdiff.Removed, Text: "\t}", OldNo: 39},
		{Kind: gitdiff.AddedLine, Text: "\tbest := bestPercent(coupons)", NewNo: 37},
		{Kind: gitdiff.AddedLine, Text: "\ttotal -= total.Percent(best)", NewNo: 38},
		{Kind: gitdiff.Context, Text: "\treturn total", OldNo: 40, NewNo: 39},
		{Kind: gitdiff.Context, Text: "}", OldNo: 41, NewNo: 40},
	}}}}

var couponsTest38 = gitdiff.FileDiff{Path: "cart/coupons_test.go", Hunks: []gitdiff.Hunk{{ID: "t1", OldStart: 21, OldLines: 0, NewStart: 22, NewLines: 8, Lines: []gitdiff.Line{
	{Kind: gitdiff.AddedLine, Text: "func TestApply_TwoCouponsTakeTheBest(t *testing.T) {", NewNo: 22},
	{Kind: gitdiff.AddedLine, Text: "\tcart := Cart{Lines: []Line{{Price: 10000, Quantity: 1}}}", NewNo: 23},
	{Kind: gitdiff.AddedLine, Text: "\tgot := Apply(cart, []Coupon{{Percent: 10}, {Percent: 10}})", NewNo: 24},
	{Kind: gitdiff.AddedLine, Text: "\tif got != 9000 {", NewNo: 25},
	{Kind: gitdiff.AddedLine, Text: "\t\tt.Fatalf(\"two 10%% coupons: %d, want 9000\", got)", NewNo: 26},
	{Kind: gitdiff.AddedLine, Text: "\t}", NewNo: 27},
	{Kind: gitdiff.AddedLine, Text: "}", NewNo: 28},
}}}}

const Commit38 = "cart: only the best percent coupon applies"

func shipOf38(s *Stage, money bool) []core.ApprovalItem {
	wt, _ := s.Worktree("fix-coupon-stacking")
	sp := string(spaceID(s))
	files := []string{"cart/coupons.go", "cart/coupons_test.go"}
	commit := core.ApprovalItem{Ref: core.RefCommit, Kind: core.KindCommit, Title: "Commit 2 files", Verb: "Commit",
		Params: map[string]string{core.ParamMessage: Commit38},
		Step:   &core.ShipStep{Worktree: wt.ID, Head: "b8bd7b5", Message: Commit38, Files: files, Seen: files, Pins: []core.PinnedFile{{Path: files[0], Blob: "p1"}, {Path: files[1], Blob: "p2"}}}}
	push := core.ApprovalItem{Ref: core.RefPush, Kind: core.KindPush, Title: "Push to fix-coupon-stacking", Verb: "Push", Detail: "#38's branch on origin",
		Params: map[string]string{"remote": "origin", "branch": "fix-coupon-stacking"}, Editable: []string{"remote", "branch"},
		Needs: []core.RowNeed{{Ref: core.RefCommit, Met: true}},
		Step: &core.ShipStep{Worktree: wt.ID, Target: core.PushTarget{Remote: "origin", Branch: "fix-coupon-stacking"}, Targets: []core.PushChoice{
			{Remote: "origin", Branch: "fix-coupon-stacking", Tag: "#38's branch", Words: "acme/shop. Your pull request #38 gets the commit."}}}}
	reply := func(thread, body string) core.ApprovalItem {
		it := core.ApprovalItem{Kind: core.KindReply, Title: "Reply on #38 cart/coupons.go", Params: map[string]string{"space": sp, "number": "38", "thread": thread, "body": body}}
		for _, pr := range shopPRs {
			for _, t := range pr.Threads {
				if t.ID == thread && len(t.Comments) > 0 {
					c := t.Comments[0]
					core.PostContext{OnTitle: pr.Title, OnRefs: pr.Branch + " → main", Path: t.Path, Line: t.Line,
						Answers: c.Body, AnswersAuthor: c.Author, AnswersAt: s.Now.Add(-time.Duration(c.HoursAgo) * time.Hour)}.Put(it.Params)
				}
			}
		}
		return it
	}
	rows := []core.ApprovalItem{
		reply("T38-best", "Only the best percent coupon counts now, in <sha>."),
		reply("T38-test", "Added TestApply_TwoCouponsTakeTheBest in <sha>."),
	}
	if money {
		rows = append(rows, reply("T38-money", "Uses Money's Percent now, in <sha>."))
	}
	p, editable := core.ShipReplyParams(rows)
	replies := core.ApprovalItem{Ref: core.RefReply, Kind: core.KindShipReply, Verb: "Reply", Title: strconv.Itoa(len(rows)) + " replies on #38", Params: p, Editable: editable,
		Needs: []core.RowNeed{{Ref: core.RefPush}}, Step: &core.ShipStep{Worktree: wt.ID}}
	again := core.ApprovalItem{Ref: "again", Kind: core.KindRequestReview, Title: core.RequestReviewTitle([]string{"dana"}), Detail: "#38 Fix coupon stacking · acme-shop",
		Params: map[string]string{"space": sp, "number": "38", "title": "Fix coupon stacking", core.ParamReviewers: "dana", core.CommentParamRepo: "acme/shop"}, Editable: []string{core.ParamReviewers},
		Needs: []core.RowNeed{{Ref: core.RefReply}}}
	return []core.ApprovalItem{commit, push, replies, again}
}

func ship38(money bool) Seed {
	return func(s *Stage) {
		s.Changes["fix-coupon-stacking"] = ship38Files
		s.Diffs["cart/coupons.go"] = coupons38
		if money {
			s.Diffs["cart/coupons.go"] = coupons38Money
		}
		s.Diffs["cart/coupons_test.go"] = couponsTest38
		if _, ok := s.Details[38]; !ok {
			s.Details[38] = s.detail(38)
		}
		wt, _ := s.Worktree("fix-coupon-stacking")
		stage(s, "fix-coupon-stacking", shipOf38(s, false)...)
		if money {
			card, _ := s.cardOf("fix-coupon-stacking")
			s.Do(core.ReviseCard{CardID: card.ID, Note: Note38, At: s.Now.Add(-time.Minute)})
			stage(s, "fix-coupon-stacking", shipOf38(s, true)...)
		}
		s.Do(core.OpenShip{WorktreeID: wt.ID})
	}
}

func replied38(s *Stage) {
	card, ok := s.cardOf("fix-coupon-stacking")
	if ok {
		s.Do(core.ApproveCard{CardID: card.ID, At: s.Now.Add(-20 * time.Second)})
		for _, it := range card.Items {
			s.Do(core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: core.ResultDone})
		}
	}
	d := s.Details[38]
	answers := map[string]string{
		"T38-best":  "Only the best percent coupon counts now, in a1b2c3d.",
		"T38-money": "Uses Money's Percent now, in a1b2c3d.",
		"T38-test":  "Added TestApply_TwoCouponsTakeTheBest in a1b2c3d.",
	}
	for i, t := range d.Threads {
		if a, ok := answers[t.ID]; ok {
			d.Threads[i].Comments = append(d.Threads[i].Comments, github.ThreadComment{ID: t.ID + "-you", Author: "you", Body: a, Created: s.Now.Add(-15 * time.Second)})
		}
	}
	d.Commits = append(d.Commits, github.Commit{OID: "a1b2c3d", Short: "a1b2c3d", Headline: Commit38, Author: "you", Date: s.Now.Add(-20 * time.Second), Checks: "PENDING"})
	d.Reviews = append(d.Reviews, github.Review{ID: "R38-dana", Author: "dana", State: "COMMENTED", Submitted: s.Now.Add(-20 * time.Hour)})
	d.Reviewers = append(d.Reviewers, "dana")
	d.Events = append(d.Events, github.Event{Kind: "ReviewRequestedEvent", Actor: "you", At: s.Now.Add(-14 * time.Second), Detail: "dana"})
	s.Details[38] = d
}

func plan38(s *Stage) {
	it := core.ApprovalItem{Kind: core.KindCreateWorktree, Title: "Fix coupon stacking / fix-coupon-stacking",
		Params: map[string]string{"space": string(spaceID(s)), "branch": "fix-coupon-stacking", "base": "main", "pull_request": "38",
			"title": "Fix coupon stacking", "prompt": Prompt38},
		Facts: shopFacts, Editable: []string{"branch", "base", "prompt", "mode", core.ParamRead}}
	stage(s, "concierge", it)
}

func unified(s *Stage) { s.Do(core.SetDiffUnified{On: true}) }
