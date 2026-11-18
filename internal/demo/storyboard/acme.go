package storyboard

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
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
	HoursAgo int
}

var shopPRs = []pullRequest{
	{Number: 42, Title: "Add gift wrap option", Author: "sam", Branch: "gift-wrap", HoursAgo: 30},
	{Number: 43, Title: "Load shipping rates from config", Author: "maria", Branch: "shipping-config", HoursAgo: 26},
	{Number: 44, Title: "Cache product images", Author: "sam", Branch: "image-cache", HoursAgo: 20},
	{Number: 45, Title: "Validate postcodes", Author: "dana", Branch: "postcodes", HoursAgo: 12},
	{Number: 46, Title: "Show stock on the product page", Author: "maria", Branch: "stock-badge", HoursAgo: 6},
}
