package search

import (
	"fmt"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
)

var smallActions = map[string]bool{
	localcmd.Mute: true, localcmd.Unmute: true, localcmd.SetBudget: true, localcmd.Rename: true, localcmd.ForwardPort: true,
}

func smallTitle(c localcmd.Call) string {
	switch c.Action {
	case localcmd.Mute:
		return "Mute Notifications"
	case localcmd.Unmute:
		return "Unmute"
	case localcmd.SetBudget:
		return "Set Budget"
	case localcmd.ForwardPort:
		return "Forward Port"
	}
	switch c.Kind {
	case localcmd.OfTab:
		return "Rename Tab"
	case localcmd.OfAgent:
		return "Rename Agent"
	}
	return "Rename Worktree"
}

type PortReady struct {
	Why string
	Cmd core.Command
	At  string
}

func (u *Search) smallPart(c localcmd.Call) (CommandPart, bool) {
	p := CommandPart{Title: smallTitle(c)}
	switch c.Action {
	case localcmd.Mute:
		return u.mutePart(p, c), true
	case localcmd.Unmute:
		p.Cmd = core.MuteNotifications{}
		if !u.State().Settings.Muted(u.Now()) {
			p.Why = "notifications aren't muted"
		}
		return p, true
	case localcmd.Rename:
		if c.Kind != localcmd.OfWorktree {
			return u.renameTabPart(p, c), true
		}
	}
	sp, ok := u.State().SpaceByName(c.Space)
	if !ok {
		return p, false
	}
	space := CommandName{Before: "in", Text: sp.Name, Kind: localcmd.SpanSpace}
	if c.Action == localcmd.SetBudget && c.Worktree == "" {
		space.Before = "of"
		p.Where, p.Names = sp.Name, []CommandName{space}
		return budgetOf(p, core.BudgetOwner{Kind: core.BudgetOfSpace, ID: sp.ID}, c.Percent), true
	}
	wt, why, ok := u.worktreeCalled(sp, c.Worktree)
	if !ok {
		return p, false
	}
	p.Where, p.Why = sp.Name+" › "+wt.DisplayName(), why
	name := CommandName{Text: wt.DisplayName(), Kind: localcmd.SpanWorktree}
	switch c.Action {
	case localcmd.SetBudget:
		name.Before = "of"
		p.Names = []CommandName{name, space}
		return budgetOf(p, core.BudgetOwner{Kind: core.BudgetOfWorktree, ID: wt.ID}, c.Percent), true
	case localcmd.Rename:
		p.Names = []CommandName{name, {Before: "to", Text: c.Name, Kind: localcmd.SpanWorktree, Fresh: true}, space}
		p.Cmd = core.RenameWorktree{ID: wt.ID, Name: c.Name}
		switch {
		case p.Why != "":
		case wt.Removing || wt.Gone:
			p.Why = wt.DisplayName() + " is being removed"
		case c.Name == wt.DisplayName():
			p.Why = "it is called " + c.Name + " already"
		default:
			if p.Why = core.RenameWorktreeOff(sp, wt); p.Why == "" {
				p.Why = core.WorktreeNameTaken(sp, wt.ID, c.Name)
			}
		}
		return p, true
	}
	name.Before = "of"
	p.Names = []CommandName{{Text: fmt.Sprint(c.Port), Kind: localcmd.SpanPick, Said: true}, name, space}
	if p.Why == "" {
		ready := u.TypedPort(wt, c.Port)
		p.Why, p.Cmd = ready.Why, ready.Cmd
		if ready.At != "" {
			p.Files = "on " + ready.At
		}
	}
	return p, true
}

func budgetOf(p CommandPart, of core.BudgetOwner, percent int) CommandPart {
	p.Names = append(p.Names, CommandName{Before: "to", Text: fmt.Sprintf("%d%%", percent), Kind: localcmd.SpanPick, Said: true})
	p.Files = "of the week, for each agent"
	p.Cmd = core.SetBudget{Owner: of, Percent: percent}
	return p
}

func (u *Search) mutePart(p CommandPart, c localcmd.Call) CommandPart {
	now := u.Now()
	cmd := core.MuteNotifications{Until: now.Add(time.Duration(c.Minutes) * time.Minute)}
	switch c.Until {
	case localcmd.UntilTomorrow:
		cmd.Until = core.TomorrowMorning(now)
	case localcmd.UntilTurnedBackOn:
		cmd = core.MuteNotifications{NoEnd: true}
	}
	p.Cmd = cmd
	p.Files = core.Settings{MutedUntil: cmd.Until, MuteNoEnd: cmd.NoEnd}.MutedUntilWords(now)
	return p
}

func (u *Search) renameTabPart(p CommandPart, c localcmd.Call) CommandPart {
	tab, ok := u.State().ActiveTab()
	if !ok {
		p.Why = "no tab is open here"
		return p
	}
	old := tab.Title
	p.Cmd = core.RenameTab{ID: tab.ID, Title: c.Name}
	if c.Kind == localcmd.OfAgent {
		pane := tab.Active().ID
		i := slices.IndexFunc(u.State().Agents, func(ag core.Agent) bool { return ag.PaneID == pane })
		if i < 0 {
			p.Why = "this tab has no agent"
			return p
		}
		ag := &u.State().Agents[i]
		old = u.AgentTitle(ag)
		p.Cmd = core.RenamePane{ID: ag.PaneID, Name: c.Name}
	}
	if c.Name == old {
		p.Why = "it is called " + c.Name + " already"
	}
	p.Names = []CommandName{
		{Text: old, Kind: localcmd.SpanWorktree, Said: true, Gives: true},
		{Before: "to", Text: c.Name, Kind: localcmd.SpanWorktree, Fresh: true},
	}
	return p
}

func (u *Search) worktreeCalled(sp core.Space, name string) (wt core.Worktree, why string, ok bool) {
	var named []core.Worktree
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if w.DisplayName() != name {
			continue
		}
		if w.ID == u.State().ActiveWorktreeID {
			return *w, "", true
		}
		named = append(named, *w)
	}
	if len(named) == 0 {
		return wt, "", false
	}
	if len(named) > 1 {
		why = fmt.Sprintf("%q fits %d worktrees", name, len(named))
	}
	return named[0], why, true
}
