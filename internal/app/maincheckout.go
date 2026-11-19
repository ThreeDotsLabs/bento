package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type mainGitHold struct {
	common, worktree string
	nested           []string
	where            string
	refused          bool
}

type mainGits struct {
	mu   sync.Mutex
	held map[core.ID]mainGitHold
}

func (m *mainGits) set(pane core.ID, h mainGitHold, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !ok {
		delete(m.held, pane)
		return
	}
	if m.held == nil {
		m.held = map[core.ID]mainGitHold{}
	}
	m.held[pane] = h
}

func (m *mainGits) get(pane core.ID) (mainGitHold, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.held[pane]
	return h, ok
}

func (m *mainGits) refuse(pane core.ID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.held[pane]; ok {
		h.refused = true
		m.held[pane] = h
	}
}

func heldMainGit(s *sandboxStart, g sandbox.GitFacts, plan sandbox.Plan, refused bool) (mainGitHold, bool) {
	if s.kind != sandbox.KindAgent || !slices.Contains(plan.Notes, sandbox.MainCheckoutReadOnly) {
		return mainGitHold{}, false
	}
	return mainGitHold{common: g.Common, worktree: s.worktree, nested: g.Nested, where: sandboxWhere(s.sb.Type), refused: refused}, true
}

func sandboxWhere(t core.SandboxType) string {
	if t == core.SandboxVM {
		return "the Private VM"
	}
	return "Docker"
}

func (h mainGitHold) inside(dir string) bool {
	dir = filepath.Clean(dir)
	under := func(root string) bool { return dir == root || strings.HasPrefix(dir, root+"/") }
	if !under(h.worktree) {
		return false
	}
	return !slices.ContainsFunc(h.nested, under)
}

func (h mainGitHold) writes(ev agent.Event) (fromOutput, ok bool) {
	cwd := ev.Cwd
	if cwd == "" {
		cwd = h.worktree
	}
	switch ev.Hook {
	case agent.HookPreToolUse:
		if ev.ToolName != "Bash" || ev.Agent == core.AgentCodex {
			return false, false
		}
		return false, slices.ContainsFunc(agent.GitWriteDirs(ev.ToolCommand, cwd), h.inside)
	case agent.HookPostToolUse:
		out := ev.ToolOutput
		if !strings.Contains(out, "Read-only file system") {
			return false, false
		}
		return true, strings.Contains(out, h.common+"/") || strings.Contains(out, ".git") && h.inside(cwd)
	}
	return false, false
}

func (a *App) gitHold(ev agent.Event) string {
	h, ok := a.mainGit.get(ev.PaneID)
	if !ok {
		return ""
	}
	fromOutput, writes := h.writes(ev)
	switch {
	case !writes:
		return ""
	case h.refused:
		return core.GitRefusedForTabNote
	case fromOutput:
		return "bento: " + core.GitAskedReason
	}
	return core.GitAskedReason
}

func (a *App) noteGitWrite(now time.Time, ev agent.Event) {
	h, ok := a.mainGit.get(ev.PaneID)
	if !ok || h.refused {
		return
	}
	fromOutput, writes := h.writes(ev)
	if !writes {
		return
	}
	a.apply(now, core.AskGit{Ask: core.GitAsk{PaneID: ev.PaneID, Command: ev.ToolCommand, Folder: h.worktree, Where: h.where}, Tell: fromOutput && ev.Agent == core.AgentCodex})
}

func (a *App) gitAnswered(now time.Time, ev core.GitAnswered) {
	switch ev.Answer {
	case core.GitDontAskAgain:
		a.mainGit.refuse(ev.Ask.PaneID)
		return
	case core.GitDontAllow:
		return
	case core.GitAllowSpace:
		a.allowMainCheckout(now, ev.Ask.SpaceID)
	}
	a.mainGit.set(ev.Ask.PaneID, mainGitHold{}, false)
	ag, ok := a.State.AgentForPane(ev.Ask.PaneID)
	if !ok {
		return
	}
	a.apply(now,
		core.RestartAgents{PaneIDs: []core.ID{ev.Ask.PaneID}, Later: true},
		core.QueuePrompt{AgentID: ag.ID, Text: core.GitAllowedPrompt, At: now})
}

func (a *App) allowMainCheckout(now time.Time, spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Sandbox.MainCheckout == core.MainCheckoutAllowed {
		return
	}
	next := sp.Sandbox
	next.MainCheckout = core.MainCheckoutAllowed
	a.apply(now,
		core.GrantSandbox{Kind: core.GrantMainCheckout, SpaceID: sp.ID, Value: string(core.MainCheckoutAllowed)},
		core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: next},
		core.AddNotice{Notice: core.Notice{Kind: core.NetworkNoticeKind, SpaceID: sp.ID, Info: true,
			Title: "git writes without asking in " + sp.Name + "'s main checkout",
			Body:  "every agent there, from its next start, until you take it back in Settings › " + sp.Name + " › Sandbox › Git",
			Until: now.Add(core.AnswerUndoFor), Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: sp.Sandbox}}}}})
}

func (a *App) removeStaleGitLock(common string, began time.Time) bool {
	lock := filepath.Join(common, "index.lock")
	st, err := a.Files.Stat(lock)
	if err != nil || st.ModTime().Before(began) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsofWait)
	defer cancel()
	var exit interface{ ExitCode() int }
	if err := a.programs().Command(ctx, "lsof", "-t", lock).Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 || ctx.Err() != nil {
		return false
	}
	return a.Files.Remove(lock) == nil
}

const lsofWait = 30 * time.Second

const GitLockRemoved = "bento removed .git/index.lock"

func (a *App) clearGitLock(c sandboxContainer) {
	if !a.removeStaleGitLock(c.gitCommon, c.began) {
		return
	}
	a.post(func() {
		_, wt, _, _ := a.State.Pane(c.pane)
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{WorktreeID: wt.ID, Info: true,
			Title: GitLockRemoved,
			Body:  "An agent's sandbox stopped in the middle of a git command in the main checkout and left it; no git was using it.",
			Until: a.now().Add(refusedFor)}})
	})
}
