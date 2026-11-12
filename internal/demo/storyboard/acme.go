package storyboard

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

const shopPath = "/Users/you/src/acme/shop"

func acmeShop(s *Stage) {
	s.State.Settings.AccountsMigrated = true
	s.DoAt(s.Now.Add(-time.Hour), core.NewSpace{Name: "acme-shop", Path: shopPath, Branch: "main", Sandbox: shopSandbox})
	sp, _ := s.State.SpaceByName("acme-shop")
	s.DoAt(s.Now.Add(-time.Hour), core.ImportWorktrees{SpaceID: sp.ID, Found: []core.WorktreeInfo{{Branch: "main", Path: shopPath, Main: true}}})
	sp, _ = s.State.SpaceByName("acme-shop")
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			s.Do(core.CloseTab{ID: t.ID, Now: true})
		}
	}
	s.Do(core.DismissFreshnessHint{})
	for _, pr := range shopPRs {
		s.PRs = append(s.PRs, prOf(s, pr))
	}
	s.Concierge = concierge.Status{State: concierge.Running, Provider: "Claude Code", Account: core.TerminalAccountName, Model: "Opus 5.5", ContextUsed: 9}
}

var shopSandbox = core.Sandbox{Type: core.SandboxMac, Preset: "balanced", Network: core.NetOpen}

func inMacSandbox(s *Stage) {
	sp, ok := s.State.SpaceByName("acme-shop")
	if !ok {
		return
	}
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.Kind != core.PaneAgent || p.Sandbox.Phase == core.PhaseRunning {
					continue
				}
				s.Do(core.SetPaneSandbox{PaneID: p.ID, Sandbox: core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhaseRunning,
					Facts: []string{"git read-only", "open network", "your Mac's toolchains"}, Started: s.Now.Add(-10 * time.Minute)}})
			}
		}
	}
}

func prOf(s *Stage, pr pullRequest) github.PR {
	return github.PR{ID: "PR_" + itoa(pr.Number), Number: pr.Number, Title: pr.Title, State: "OPEN", HeadRef: pr.Branch, BaseRef: "main",
		Author: pr.Author, Updated: s.Now.Add(-time.Duration(pr.HoursAgo) * time.Hour), Mergeable: "MERGEABLE", MergeState: "CLEAN",
		Checks: "SUCCESS", Additions: 12, Deletions: 3, ChangedFiles: 1, URL: "https://github.com/acme/shop/pull/" + itoa(pr.Number)}
}

func windows(names ...string) Seed {
	return func(s *Stage) { s.Do(core.SetOpenToolWindows{Windows: append([]string{}, names...)}) }
}

func prList(branch string) Seed {
	return func(s *Stage) {
		wt, _ := s.Worktree(branch)
		s.Do(core.SetPRTab{WorktreeID: wt.ID, Tab: core.TabList})
	}
}

func worktreeFor(branch string, pr int) Seed {
	return func(s *Stage) {
		sp, _ := s.State.SpaceByName("acme-shop")
		at := s.Now.Add(-30 * time.Second)
		s.DoAt(at, core.NewWorktree{SpaceID: sp.ID, Branch: branch, PullRequest: pr, Repo: "acme/shop"})
		sp, _ = s.State.SpaceByName("acme-shop")
		found := make([]core.WorktreeInfo, 0, len(sp.Worktrees)+1)
		for i, wt := range sp.Worktrees {
			found = append(found, core.WorktreeInfo{Branch: wt.Branch, Path: wt.Path, Main: i == 0})
		}
		found = append(found, core.WorktreeInfo{Branch: branch, Path: shopPath + "/.worktrees/" + branch, Base: "main"})
		s.DoAt(at, core.ImportWorktrees{SpaceID: sp.ID, Found: found})
		wt, _ := s.Worktree(branch)
		s.DoAt(at, core.OpenFirstTab{WorktreeID: wt.ID, Background: true}, core.OpenWorktree{ID: wt.ID})
		if s.Changes[branch] == nil {
			for _, w := range shopPRs {
				if w.Number != pr {
					continue
				}
				for _, path := range w.Changed {
					s.Changes[branch] = append(s.Changes[branch], gitdiff.File{Path: path, Kind: gitdiff.Modified, Added: 12, Deleted: 3})
				}
			}
		}
		if s.Changes[prKey(pr)] == nil {
			s.Changes[prKey(pr)] = s.Changes[branch]
		}
		if ag, ok := s.AgentIn(branch); ok {
			s.DoAt(at, core.AgentReady{AgentID: ag.ID}, core.AgentSetInfo{AgentID: ag.ID, Model: "Opus 5.5", ContextUsed: 4})
		}
	}
}

func titled(branch, title string, status core.Status) Seed {
	return func(s *Stage) {
		ag, ok := s.AgentIn(branch)
		if !ok {
			s.err = fmt.Errorf("no agent in %s", branch)
			return
		}
		s.Do(core.AgentSetTitle{AgentID: ag.ID, Title: title})
		if status != core.Idle {
			s.Do(core.AgentSetStatus{AgentID: ag.ID, Status: status})
		}
	}
}

func cwdOf(branch string) string { return "~/src/acme/shop/.worktrees/" + branch }

func wideSide(s *Stage) { s.Do(core.SetSidebarWidth{Width: 440}) }

func front(branch string) Seed {
	return func(s *Stage) {
		wt, _ := s.Worktree(branch)
		s.Do(core.OpenWorktree{ID: wt.ID})
	}
}

type pullRequest struct {
	Number   int
	Title    string
	Body     string
	Author   string
	Branch   string
	Changed  []string
	Threads  []thread
	HoursAgo int
}

type thread struct {
	ID       string
	Path     string
	Line     int
	Comments []comment
}

type comment struct {
	Author   string
	Body     string
	HoursAgo int
}

var shopPRs = []pullRequest{
	{Number: 41, Title: "Fix cart total rounding", Author: "maria", Branch: "fix-cart-rounding", HoursAgo: 48,
		Body:    "Totals were off by a cent on carts with three or more items. This rounds each line.",
		Changed: []string{"cart/cart.go"}},
	{Number: 42, Title: "Add gift wrap option", Author: "sam", Branch: "gift-wrap", HoursAgo: 30},
	{Number: 43, Title: "Load shipping rates from config", Author: "maria", Branch: "shipping-config", HoursAgo: 26},
	{Number: 44, Title: "Cache product images", Author: "sam", Branch: "image-cache", HoursAgo: 20},
	{Number: 45, Title: "Validate postcodes", Author: "dana", Branch: "postcodes", HoursAgo: 12},
	{Number: 46, Title: "Show stock on the product page", Author: "maria", Branch: "stock-badge", HoursAgo: 6},
	{Number: 38, Title: "Fix coupon stacking", Author: "you", Branch: "fix-coupon-stacking", HoursAgo: 24,
		Body:    "Two percent coupons stacked to more than either.",
		Changed: []string{"cart/coupons.go"},
		Threads: []thread{
			{ID: "T38-best", Path: "cart/coupons.go", Line: 22, Comments: []comment{{Author: "dana", HoursAgo: 20, Body: "Two 10% coupons give 19% off. Should only the best one count?"}}},
			{ID: "T38-money", Path: "cart/coupons.go", Line: 38, Comments: []comment{{Author: "dana", HoursAgo: 20, Body: "Float math on money: we have Money for this."}}},
			{ID: "T38-test", Path: "cart/coupons.go", Line: 40, Comments: []comment{{Author: "sam", HoursAgo: 18, Body: "A test for two coupons, please."}}},
		}},
}

const (
	PromptByHand = "review this pull request and post one comment"
	AskConcierge = "review each open pull request in acme/shop and post one comment on each"
	Ask38        = "https://github.com/acme/shop/pull/38 address the review comments"
	Prompt38     = "address the review comments on pull request #38, then propose the ship"
	Note38       = "use the existing Money type"
	Comment41    = "**One change:** round the sum once in `Total()`, not each line. Tests pass."
)

func SentenceFor(space string) string {
	return "review each open pull request in " + space + " and post one comment on each"
}
