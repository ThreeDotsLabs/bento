package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type carryCopy func(ctx context.Context, pane core.ID, c core.TypedCarry, to core.Worktree) (bool, error)

func (a *App) carriedShells(from core.ID, to core.ID) map[core.ID]core.TypedCarry {
	_, wt, ok := a.worktreeOf(from)
	if !ok {
		return nil
	}
	out := map[core.ID]core.TypedCarry{}
	for _, prog := range a.State.MoveShellPrograms(from, to) {
		if !prog.Carried {
			continue
		}
		_, _, p, _ := a.State.Pane(prog.Pane)
		c := core.TypedCarry{Program: string(core.AgentClaude), Session: prog.Session, Saved: p.Saved,
			FromRemEnv: wt.RemEnv, FromPath: wt.Path}
		if _, cp, ok := a.remEnvCopyOf(prog.Pane); ok {
			c.FromCfg, c.FromProject, c.FromMac = cp.cfg, cp.folder, cp.mac
		}
		out[prog.Pane] = c
	}
	return out
}

func (a *App) shellsGo(now time.Time, from core.Worktree, to core.ID, own, rolled bool, restart []core.MoveRestart, actor analytics.Actor) (map[core.ID]core.TypedCarry, string) {
	_, target, _ := a.worktreeOf(to)
	carried := a.carriedShells(from.ID, target.RemEnv)
	runs := map[core.ID]string{}
	if rolled {
		for _, prog := range a.State.MoveShellPrograms(from.ID, target.RemEnv) {
			if !prog.Agent || prog.InTurn {
				runs[prog.Pane] = prog.Program
				delete(carried, prog.Pane)
			}
		}
	}
	var stayed []string
	for _, tab := range from.Tabs {
		switch {
		case tab.Kind() == core.PaneShell:
			if len(tab.Panes) > 0 && runs[tab.Panes[0].ID] != "" {
				stayed = append(stayed, runs[tab.Panes[0].ID])
				continue
			}
			opened := a.reopenShell(now, tab, from, to, carried, restart, actor)
			_ = a.Dispatch(now, core.CloseTab{ID: tab.ID, Now: true, KeepWorktree: true})
			if len(tab.Panes) > 0 {
				a.forwardsGo(now, tab.Panes[0], opened)
			}
			continue
		case !own || tab.Kind() == core.PaneAgent:
			continue
		}
		_ = a.Dispatch(now, core.CloseTab{ID: tab.ID, Now: true, KeepWorktree: true})
	}
	return carried, shellsStayWords(stayed, a.State.PlaceName(from.RemEnv))
}

func shellsStayWords(programs []string, from string) string {
	switch len(programs) {
	case 0:
		return ""
	case 1:
		return "1 shell tab of " + from + " still runs " + programs[0] + ": it stays there."
	}
	return plural(len(programs), "shell tab", "shell tabs") + " of " + from + " still run " + joinComma(slices.Compact(slices.Sorted(slices.Values(programs)))) + ": they stay there."
}

func (a *App) addToNotice(now time.Time, title, line string) bool {
	for i := len(a.State.Notices) - 1; i >= 0 && title != ""; i-- {
		if n := a.State.Notices[i]; n.Title == title {
			n.Body = strings.TrimSpace(n.Body + " " + line)
			_ = a.Dispatch(now, core.UpdateNotice{Notice: n})
			return true
		}
	}
	return false
}

func (a *App) reopenShell(now time.Time, tab core.Tab, from core.Worktree, to core.ID, carried map[core.ID]core.TypedCarry, restart []core.MoveRestart, actor analytics.Actor) core.ID {
	sp, target, _ := a.worktreeOf(to)
	var carry *core.TypedCarry
	var old core.Pane
	for _, p := range tab.Panes {
		if c, ok := carried[p.ID]; ok {
			carry = &c
		}
	}
	if len(tab.Panes) > 0 {
		old = tab.Panes[0]
	}
	dir := core.MovedShellDir(from, target, old.Cwd)
	if dir != "" && a.State.WorktreePlace(target).FoldersOnThisMac() {
		if st, err := a.Files.Stat(dir); err != nil || !st.IsDir() {
			dir = ""
		}
	}
	open := core.NewTab{WorktreeID: to, Kind: core.PaneShell, Title: tab.Title, Background: true, Dir: dir}
	if carry != nil || old.InSandbox {
		open.InSandbox = a.State.WorktreePlace(target).TypedClaudeShellInSandbox(sp.Sandbox.On())
	}
	if err := a.Dispatch(now, open); err != nil {
		return ""
	}
	_, target, _ = a.worktreeOf(to)
	if len(target.Tabs) == 0 || len(target.Tabs[len(target.Tabs)-1].Panes) == 0 {
		return ""
	}
	pane := target.Tabs[len(target.Tabs)-1].Panes[0].ID
	if carry != nil {
		if err := a.Dispatch(now, core.SetPaneCarry{PaneID: pane, Carry: carry}); err != nil {
			log.Printf("move: %s's shell tab there can't carry it: %v", carry.Program, err)
			return pane
		}
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.RemoteEnvironments.TypedAgentsMoved++ })
		return pane
	}
	if _, typed := a.State.AgentForPane(old.ID); typed || old.ID == "" {
		return pane
	}
	start, offer := core.MoveRestartOf(old, restart, core.MovedBefore(from.DisplayName(), a.State.PlaceName(target.RemEnv)))
	if !old.Running.None() {
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.RemoteEnvironments.ShellPrograms.Ended++ })
		if start != "" {
			a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.RemoteEnvironments.ShellPrograms.AskedToStartAgain++ })
		}
	}
	switch {
	case start != "":
		a.apply(now, core.SetPaneStartLine{PaneID: pane, Line: start})
		a.tickStartLines(now)
	case !offer.None():
		a.apply(now, core.OfferMovedRerun{PaneID: pane, Rerun: offer})
	}
	return pane
}

func (a *App) tickStartLines(now time.Time) {
	for pane, line := range a.State.PaneStartLines() {
		s, ok := a.sessions.lookup(pane)
		if !ok || s.term == nil || s.exited || s.password.typing != "" {
			continue
		}
		if a.typeAtPrompt(now, pane, line+"\r") {
			a.apply(now, core.SetPaneStartLine{PaneID: pane})
		}
	}
}

func (a *App) tickCarries(now time.Time) {
	for pane, c := range a.State.PaneCarries() {
		if c.Line == "" {
			a.carryConversation(pane, c)
			continue
		}
		s, ok := a.sessions.lookup(pane)
		if !ok || s.term == nil || s.exited || s.password.typing != "" {
			continue
		}
		if a.typeAtPrompt(now, pane, c.Line+"\r") {
			a.apply(now, core.SetPaneCarry{PaneID: pane})
		}
	}
}

func (a *App) carryConversation(pane core.ID, c core.TypedCarry) {
	if a.carryCopying[pane] {
		return
	}
	_, to, ok := a.worktreeOf(a.worktreeOfPane(pane))
	if !ok {
		return
	}
	if a.carryCopying == nil {
		a.carryCopying = map[core.ID]bool{}
	}
	a.carryCopying[pane] = true
	bring := a.CarryCopy
	if bring == nil {
		bring = a.bringCarried
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		resume, err := bring(ctx, pane, c, to)
		a.post(func() {
			delete(a.carryCopying, pane)
			_, _, p, ok := a.State.Pane(pane)
			if !ok || p.Carry == nil {
				return
			}
			now := a.now()
			if err != nil {
				a.apply(now, core.SetPaneCarry{PaneID: pane})
				place, from := a.State.PlaceName(to.RemEnv), a.State.PlaceName(c.FromRemEnv)
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: c.Program + " didn't start again on " + place,
					Body: CarryFailedWords(c.Program, place, from, err), WorktreeID: to.ID,
					Open: core.OpenWorktree{ID: to.ID}, OpenLabel: "Show Worktree"}})
				return
			}
			next := c
			next.Line = core.TypedCarryLine(c.Program, c.Session, resume)
			a.apply(now, core.SetPaneCarry{PaneID: pane, Carry: &next})
			a.tickCarries(now)
		})
	})
}

func carriedWords(n int) string {
	if n == 1 {
		return string(core.AgentClaude)
	}
	return plural(n, "claude", "claudes")
}

func CarryFailedWords(program, place, from string, err error) string {
	return err.Error() + ". bento started no new " + program + " in its place: its shell tab is open on " + place + ", and the conversation stays on " + from + "."
}

func (a *App) worktreeOfPane(pane core.ID) core.ID {
	_, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return ""
	}
	return wt.ID
}

func (a *App) bringCarried(ctx context.Context, pane core.ID, c core.TypedCarry, to core.Worktree) (bool, error) {
	if c.FromRemEnv != "" {
		if err := a.bringFromRemEnv(ctx, c); err != nil {
			return false, err
		}
	}
	mac := a.macTranscript(c.Session)
	if mac == "" {
		if !c.Saved {
			return false, nil
		}
		return false, errors.New(c.Program + "'s conversation " + c.Session + " has no transcript on " + core.ThisMac)
	}
	if a.State.WorktreePlace(to).KeepsConversationsOnThisMac() {
		return true, nil
	}
	h, cp, ok := a.remEnvCopyOf(pane)
	if !ok {
		return false, errors.New("bento can't read where claude's conversations are on " + a.State.PlaceName(to.RemEnv))
	}
	b, err := readTranscript(a.Files, mac)
	if err != nil {
		return false, err
	}
	api, release, err := a.remEnvAPIWithin(ctx, h, a.remEnvAPIAsked)
	if err != nil {
		return false, err
	}
	defer release()
	dir := path.Join(cp.cfg, "projects", cp.folder)
	if err := api.MakeDir(ctx, dir); err != nil && !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	err = a.copyConversation(ctx, api, moveCopy{pane: pane, remEnv: h, session: c.Session, file: path.Join(dir, c.Session+".jsonl"), conv: b, log: io.Discard})
	return err == nil, err
}

func (a *App) bringFromRemEnv(ctx context.Context, c core.TypedCarry) error {
	h, ok := a.State.RemEnv(c.FromRemEnv)
	if !ok {
		return errors.New(c.Program + "'s conversation was on a remote environment bento no longer has")
	}
	if c.FromCfg == "" {
		return errors.New("bento couldn't read where " + c.Program + "'s conversation is on " + h.Name)
	}
	return a.copyRemEnvConversations(ctx, h, remEnvCopy{remEnv: h.ID, cfg: c.FromCfg, folder: c.FromProject, mac: c.FromMac})
}
