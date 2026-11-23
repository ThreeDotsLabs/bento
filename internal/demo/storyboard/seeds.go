package storyboard

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

var shopIssues = []shopIssue{
	{47, "Search ignores accents", "sam", "search-accents", "Running go test ./search/...", "", true},
	{48, "Order emails show the time in UTC", "maria", "order-email-timezone", "Reading mail/order.go", "Updating mail/order.go", false},
	{49, "Old carts are never cleaned up", "sam", "expire-old-carts", "Reading cart/store.go", "Writing cart/expire.go", false},
	{50, "The invoice PDF cuts long names", "dana", "invoice-long-names", "Running go test ./invoice/...", "", true},
	{51, "The wishlist loses items on logout", "maria", "keep-wishlist", "Reading web/wishlist/useWishlist.ts", "Running npm test -- wishlist", false},
}

type shopIssue struct {
	n             int
	title, author string
	branch        string
	doing, after  string
	done          bool
}

func issueBranch(n int) string {
	for _, is := range shopIssues {
		if is.n == n {
			return is.branch
		}
	}
	return ""
}

func issueTitle(n int) string {
	for _, is := range shopIssues {
		if is.n == n {
			return is.title
		}
	}
	return ""
}

func spaceID(s *Stage) core.ID {
	sp, _ := s.State.SpaceByName("acme-shop")
	return sp.ID
}

func stage(s *Stage, of string, items ...core.ApprovalItem) { stageAt(s, of, s.Now, items...) }

func stageAt(s *Stage, of string, at time.Time, items ...core.ApprovalItem) {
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
	s.DoAt(at, core.StageApproval{Caller: caller, CallerName: name, WorktreeID: wt, Items: items, At: at}, core.AwaitApproval{Caller: caller, At: at})
}

func titleOf(n int) string {
	if n == PRJ.N {
		return PRJ.Title
	}
	for _, pr := range shopPRs {
		if pr.Number == n {
			return pr.Title
		}
	}
	return ""
}

func (s *Stage) cardOf(of string) (core.ApprovalCard, bool) {
	pane, ok := s.paneOf(of)
	if !ok {
		return core.ApprovalCard{}, false
	}
	return s.State.CardOf(pane)
}

func (s *Stage) detail(n int) forge.Detail {
	var pr forge.PR
	for _, p := range s.PRs {
		if p.Number == n {
			pr = p
		}
	}
	d := forge.Detail{PR: pr, Viewer: "you", ApprovalsRequired: 1, BehindKnown: true}
	for _, w := range shopPRs {
		if w.Number != n {
			continue
		}
		d.Body = w.Body
		at := s.Now.Add(-time.Duration(w.HoursAgo) * time.Hour)
		d.Commits = []forge.Commit{{OID: "b8bd7b5", Short: "b8bd7b5", Headline: w.Title, Author: w.Author, Date: at, Checks: "SUCCESS"}}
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
	b, num := issueBranch(n), strconv.Itoa(n)
	return core.ApprovalItem{Kind: core.KindCreateWorktree, Title: "Fix #" + num + " / " + b,
		Params: map[string]string{"space": string(spaceID(s)), "branch": b, "base": "main", "issue": num,
			"title": issueTitle(n), core.ParamIssueTitle: issueTitle(n), "prompt": issuePrompt(n)},
		Facts: shopFacts, Editable: []string{"branch", "base", "prompt", "mode", core.ParamRead}}
}

func issuePrompt(n int) string {
	return "fix issue #" + strconv.Itoa(n) + ": " + issueTitle(n) + ". " + shipAsked
}

const shipAsked = "Then propose the commit, the push and a PR."

var shopFacts = []core.RowFact{
	{Kind: core.FactPush, Text: "Can push to origin (acme/shop) over SSH"},
}

func planOf(ns ...int) Seed {
	return func(s *Stage) {
		var items []core.ApprovalItem
		for _, n := range ns {
			items = append(items, planItem(s, n))
		}
		stage(s, "concierge", items...)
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

func issueWorktrees(status core.Status, ns ...int) Seed {
	return func(s *Stage) {
		front, _ := s.State.ActiveWorktree()
		for _, is := range shopIssues {
			if !slices.Contains(ns, is.n) {
				continue
			}
			addWorktree(s, is.branch, "acme/shop#"+strconv.Itoa(is.n))
			ag, ok := s.AgentIn(is.branch)
			if !ok {
				s.err = fmt.Errorf("no agent in %s", is.branch)
				return
			}
			s.Do(core.AgentReady{AgentID: ag.ID}, core.AgentSetInfo{AgentID: ag.ID, Model: "Opus 5.5", ContextUsed: 6},
				core.AgentSetTitle{AgentID: ag.ID, Title: is.title})
			if status != core.Idle {
				s.Do(core.AgentSetStatus{AgentID: ag.ID, Status: status})
			}
			if status == core.Working {
				s.Do(core.AgentSetActivity{AgentID: ag.ID, Activity: is.doing})
			}
		}
		if front.ID != "" {
			s.Do(core.OpenWorktree{ID: front.ID})
		}
	}
}

func addWorktree(s *Stage, branch, issue string) {
	sp, _ := s.State.SpaceByName("acme-shop")
	at := s.Now.Add(-time.Minute)
	s.DoAt(at, core.NewWorktree{SpaceID: sp.ID, Branch: branch, Issue: issue, Repo: "acme/shop"})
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

func shipOf38(s *Stage) []core.ApprovalItem {
	return shipItems(s, job38.branch, shipJ38Files, "p", Commit38, PRJ.Title, PRJ.Body)
}

func shipItems(s *Stage, branch string, files []gitdiff.File, blob, message, title, body string) []core.ApprovalItem {
	wt, _ := s.Worktree(branch)
	var paths []string
	var pins []core.PinnedFile
	for i, f := range files {
		paths = append(paths, f.Path)
		pins = append(pins, core.PinnedFile{Path: f.Path, Blob: blob + strconv.Itoa(i+1)})
	}
	commit := core.ApprovalItem{Ref: core.RefCommit, Kind: core.KindCommit, Title: "Commit " + strconv.Itoa(len(paths)) + " files", Verb: "Commit",
		Params: map[string]string{core.ParamMessage: message},
		Step:   &core.ShipStep{Worktree: wt.ID, Head: "b8bd7b5", Message: message, Files: paths, Seen: paths, Pins: pins}}
	target := core.PushTarget{Remote: "origin", Branch: branch}
	push := core.ApprovalItem{Ref: core.RefPush, Kind: core.KindPush, Title: "Push to " + branch, Verb: "Push", Detail: "a new branch on origin",
		Params: map[string]string{"remote": "origin", "branch": branch}, Editable: []string{"remote", "branch"},
		Needs: []core.RowNeed{{Ref: core.RefCommit, Met: true}},
		Step: &core.ShipStep{Worktree: wt.ID, Target: target, Targets: []core.PushChoice{
			{Remote: "origin", Branch: branch, Tag: "new branch", Words: "acme/shop. A new branch, for the pull request."}}}}
	open := core.ApprovalItem{Ref: core.RefOpenPR, Kind: core.KindOpenPR, Verb: "Open PR",
		Title:    "Open PR into main: " + title,
		Detail:   "acme/shop · " + branch,
		Params:   map[string]string{"title": title, "body": body, "base": "main", "draft": "false", "reviewers": ""},
		Editable: []string{"title", "body", "base", "draft", "reviewers", "stack"},
		Needs:    []core.RowNeed{{Ref: core.RefPush, Why: branch + " isn't on origin yet"}},
		Step:     &core.ShipStep{Worktree: wt.ID, Target: target, Base: "main", Sha: "b8bd7b5"}}
	return []core.ApprovalItem{commit, push, open}
}

func shipWith38(s *Stage) {
	s.Changes[job38.branch] = shipJ38Files
	s.Diffs["cart/coupons.go"] = couponsJMoney
	s.Diffs["cart/coupons_test.go"] = couponsTest38
	wt, _ := s.Worktree(job38.branch)
	stage(s, job38.branch, shipOf38(s)...)
	s.Do(core.OpenShip{WorktreeID: wt.ID})
}

func shipped38(s *Stage) {
	card, ok := s.cardOf(job38.branch)
	if !ok {
		return
	}
	s.Do(core.ApproveCard{CardID: card.ID, At: s.Now.Add(-20 * time.Second)})
	for _, it := range card.Items {
		r := core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: core.ResultDone}
		if it.Kind == core.KindOpenPR {
			r.Out = map[string]string{"pr": strconv.Itoa(PRJ.N)}
		}
		s.Do(r)
	}
}

func inFrontOf(branch string) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", branch)
			return
		}
		s.Do(core.DeckOpen{PaneID: ag.PaneID})
	}
}

func unified(s *Stage) { s.Do(core.SetDiffUnified{On: true}) }
