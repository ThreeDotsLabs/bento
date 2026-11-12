package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type agentAt struct {
	rename, info func()
	restartChord keymap.Action
}

var agentGroupRows = map[string]bool{
	"mark-agent-unread": true, "resume-agent": true, "mark-agent-idle": true,
	"agent-restart": true, "agent-restart-fresh": true, "agent-continue": true, "agent-restart-unsandboxed": true,
	"agent-restart-sandboxed": true, "agent-interrupt": true, "agent-rename": true,
	"agent-info": true, "agent-space-settings": true, "copy-agent-path": true, "kill-agent": true,
}

const renameBringForward = 6

func (u *UI) agentGroup(ag core.Agent, at agentAt) []menuItem {
	sp, _, pane, ok := u.state.Pane(ag.PaneID)
	if !ok {
		return nil
	}
	if at.rename == nil {
		at.rename = func() { u.renameAgent(ag) }
	}
	if at.info == nil {
		at.info = func() {
			u.sink.Push(core.FocusAgent{ID: ag.ID})
			u.openAgentInfo(ag.PaneID)
		}
	}
	if at.restartChord == "" {
		at.restartChord = keymap.AgentRestart
	}
	starting := pane.StartUnderway()
	one := []core.ID{pane.ID}
	items := []menuItem{
		{id: "mark-agent-unread", label: "Mark as Unread", hint: u.hint(keymap.MarkAgentUnread), disabled: ag.Status != core.Idle, action: func() { u.markUnread([]core.Agent{ag}) }},
	}
	if resumable(ag) {
		items = append(items,
			menuItem{id: "resume-agent", label: "Resume", action: func() { u.sink.Push(core.ResumeInterrupted{AgentID: ag.ID}) }},
			menuItem{id: "mark-agent-idle", label: "Mark as Idle", action: func() { u.sink.Push(core.DismissInterrupted{AgentID: ag.ID}) }},
		)
	}
	restart := menuItem{id: "agent-restart", label: "Restart", hint: u.restartHint(sp, pane, ag, at.restartChord), action: func() { u.restart(one, core.PendingRestart{}) }}
	fresh := menuItem{id: "agent-restart-fresh", label: "Restart in a New Conversation", hint: u.hint(keymap.AgentRestartFresh), action: func() {
		u.restart(one, core.PendingRestart{Fresh: true})
	}}
	if starting {
		restart.disabled, restart.hint = true, "starting"
		fresh.disabled, fresh.hint = true, "starting"
	}
	items = append(items, separator(), restart, fresh, u.continueMenuItem(pane.ID))
	if u.state.RunsSandboxed(pane.ID) {
		items = append(items, menuItem{id: "agent-restart-unsandboxed", label: "Restart Without a Sandbox…", disabled: starting, action: func() { u.askRestartUnsandboxed(pane.ID) }})
	}
	if u.state.RunsUnsandboxed(pane.ID) {
		items = append(items, menuItem{id: "agent-restart-sandboxed", label: "Restart in Its Sandbox", disabled: starting, action: func() {
			u.restart(one, core.PendingRestart{Sandbox: core.RestartInItsSandbox})
		}})
	}
	if ag.Status == core.Working {
		items = append(items, menuItem{id: "agent-interrupt", label: "Interrupt", hint: "Esc", action: func() { u.interruptAgent(ag) }})
	}
	return append(items,
		separator(),
		menuItem{id: "agent-rename", label: "Rename", hint: u.hint(keymap.RenamePane), action: at.rename},
		menuItem{id: "agent-info", label: "Get Info", hint: u.hint(keymap.AgentInfo), action: at.info},
		menuItem{id: "agent-space-settings", label: "Space Settings…", hint: u.hint(keymap.SpaceSettings), action: func() { u.openSpaceSettings(sp) }},
		menuItem{id: "copy-agent-path", label: "Copy Path", hint: u.hint(keymap.CopyAgentPath), action: func() {
			u.pendingCopy = u.agentPath(ag)
			u.wakeAt(u.now)
		}},
		separator(),
		menuItem{id: "kill-agent", label: "Close", hint: u.hint(keymap.CloseTab), action: func() { u.sink.Push(core.KillAgent{ID: ag.ID}) }},
	)
}

func (u *UI) restartHint(sp core.Space, pane core.Pane, ag core.Agent, chord keymap.Action) string {
	hint := u.hint(chord)
	if n := len(u.restartChanges(sp, pane, ag)); n > 0 {
		return strings.TrimSpace(plural(n, "change", "changes") + "  " + hint)
	}
	return hint
}

func (u *UI) renameAgent(ag core.Agent) {
	tab, ok := u.tabOf(&ag)
	if !ok {
		return
	}
	front, _ := u.state.ActiveTab()
	u.startRename(renameTab, tab.ID, u.agentTitle(&ag))
	if front.ID != tab.ID || u.state.Overview.Open {
		u.sink.Push(core.FocusAgent{ID: ag.ID})
		u.rename.age = -renameBringForward
	}
}

func (u *UI) interruptAgent(ag core.Agent) {
	if u.shells == nil {
		return
	}
	t := u.shells(ag.PaneID)
	if t == nil {
		return
	}
	if sent, _ := t.SendKey(key.Event{Name: key.NameEscape, State: key.Press}, ""); sent {
		u.sink.Push(core.AgentInterrupted{AgentID: ag.ID})
	}
}

func (u *UI) restart(panes []core.ID, how core.PendingRestart) {
	cmd := core.RestartAgents{PaneIDs: panes, Fresh: how.Fresh, Sandbox: how.Sandbox}
	var busy []core.Agent
	for _, p := range panes {
		if ag, ok := u.state.AgentForPane(p); ok && ag.InTurn() {
			busy = append(busy, ag)
		}
	}
	if len(busy) == 0 {
		u.sink.Push(cmd)
		return
	}
	later := cmd
	later.Later = true
	spec := confirmSpec{safe: true, wide: true, cmd: later, other: "Restart Now", otherApart: true, otherDo: func() { u.sink.Push(cmd) }}
	result := "the conversation resumes."
	if how.Fresh {
		result = "a new conversation starts; Undo brings the old one back."
	}
	if len(panes) == 1 {
		ag := busy[0]
		spec.title = u.busyLine(ag)
		spec.message = "Restarting now stops this turn; " + result
		if ag.Status == core.Blocked {
			spec.message = "Restarting now drops the prompt; " + result
		}
		spec.list = []confirmRow{{id: string(ag.ID), name: u.agentWhere(ag), what: u.busyFor(ag)}}
		spec.action = restartLaterLabel(1)
		u.openConfirm(spec)
		return
	}
	spec.title = fmt.Sprintf("%d of the %d agents are busy.", len(busy), len(panes))
	spec.message = "Restarting now stops their turns; " + strings.Replace(result, "the conversation resumes", "the conversations resume", 1)
	for _, p := range panes {
		ag, ok := u.state.AgentForPane(p)
		if !ok {
			continue
		}
		what := "is idle and restarts at once"
		switch ag.Status {
		case core.Working:
			what = "is working on “" + u.agentTitle(&ag) + "”"
		case core.Blocked:
			what = "waits on a prompt: the prompt is dropped"
		}
		spec.list = append(spec.list, confirmRow{id: string(ag.ID), name: ag.Name + " · " + u.agentWorktree(ag), what: what, stays: !ag.InTurn()})
	}
	spec.action = restartLaterLabel(len(panes))
	u.openConfirm(spec)
}

func restartLaterLabel(n int) string {
	if n == 1 {
		return "Restart When Its Turn Ends"
	}
	return "Restart When Their Turns End"
}

func (u *UI) askRestartUnsandboxed(paneID core.ID) {
	ag, ok := u.state.AgentForPane(paneID)
	sp, wt, _, found := u.state.Pane(paneID)
	if !ok || !found {
		return
	}
	cmd := core.RestartAgents{PaneIDs: []core.ID{paneID}, Sandbox: core.RestartWithoutSandbox}
	name := ag.Name
	where := cmpOr(sp.Sandbox.Type.Name(), "its sandbox")
	msg := fmt.Sprintf("%s in %s then runs as you on this Mac: it can read and change every file you can, use your network without the sandbox's rules, and use your credentials (SSH keys, tokens, the tools you are signed in to). ", name, wt.DisplayName())
	msg += fmt.Sprintf("This tab only, until you restart it in its sandbox; the other agents of %s stay in %s.", sp.Name, where)
	if agent.SkipsPermissions(u.spaceConfigOf(sp, u.now).Agent.Command) {
		msg += " Its command skips Claude Code's permission prompts, so nothing asks before it acts."
	} else {
		msg += " Claude Code's own permission prompts still ask before it acts."
	}
	spec := confirmSpec{
		title:   "Restart " + name + " without a sandbox?",
		message: msg,
		action:  "Restart Without a Sandbox",
		cmd:     cmd,
		wide:    true,
	}
	sb, kind := u.state.RestartCrossing(paneID, core.RestartWithoutSandbox)
	switch sb.Conversations(kind) {
	case core.ConversationsCarried:
		spec.aside = "Its conversation comes along: bento copies it from " + sp.Name + "'s " + sb.ConversationsKeptIn(kind) + " to your Mac's, and back when it returns to its sandbox."
	case core.ConversationsApart:
		why := "Its conversation can't come along. " + sp.Name + "'s sandbox " + sb.ConversationsApartWhy() + ". On your Mac " + name + " starts a new conversation; this one waits in the sandbox, and Undo or Restart in Its Sandbox brings it back."
		spec.note = func(bool) string { return why }
		spec.action = "Restart Without a Sandbox in a New Conversation"
		cmd.Fresh = true
		spec.cmd = cmd
	}
	if ag.InTurn() {
		later := cmd
		later.Later = true
		spec.cmd = later
		spec.message += " " + u.busyLine(ag) + " It restarts when the turn ends; Restart Now stops it."
		spec.other, spec.otherApart, spec.otherDo = "Restart Now", true, func() { u.sink.Push(cmd) }
	}
	u.openConfirm(spec)
}

func (u *UI) busyLine(ag core.Agent) string {
	title := u.agentTitle(&ag)
	switch {
	case ag.Status == core.Blocked && title != ag.Name:
		return ag.Name + " waits on a prompt in “" + title + "”."
	case ag.Status == core.Blocked:
		return ag.Name + " waits on a prompt."
	case title != ag.Name:
		return ag.Name + " is working on “" + title + "”."
	}
	return ag.Name + " is working."
}

func (u *UI) busyFor(ag core.Agent) string {
	if ag.Status == core.Blocked {
		return "waits on a prompt"
	}
	if d := u.now.Sub(ag.TurnAt); !ag.TurnAt.IsZero() && d >= time.Minute {
		return "working for " + core.FormatDuration(d)
	}
	return "working"
}

func (u *UI) agentWhere(ag core.Agent) string {
	sp, _ := u.state.Space(ag.SpaceID)
	return sp.Name + " › " + u.agentWorktree(ag)
}

func (u *UI) agentWorktree(ag core.Agent) string {
	if wt, ok := u.worktreeByID(ag.WorktreeID); ok {
		return wt.DisplayName()
	}
	return ""
}

func (u *UI) restartBar(pane core.Pane) slotView {
	working := theme.StatusColor(core.Working)
	note := "the conversation resumes"
	if r := pane.RestartNext; r != nil {
		where := ""
		switch r.Sandbox {
		case core.RestartWithoutSandbox:
			where = "without a sandbox · "
		case core.RestartInItsSandbox:
			where = "in its sandbox · "
		}
		sb, kind := u.state.RestartCrossing(pane.ID, r.Sandbox)
		apart := r.Sandbox != core.RestartKeepsSandbox && sb.Conversations(kind) == core.ConversationsApart
		switch {
		case r.Fresh, apart && (r.Sandbox == core.RestartWithoutSandbox || pane.LeftInSandbox == nil):
			note = where + "in a new conversation"
		case apart:
			note = where + "back in the conversation it had there"
		default:
			note = where + "the conversation resumes"
		}
	}
	return slotView{
		strip: "restart:" + string(pane.ID), accent: working, icon: u.icons.history, iconInk: working,
		textID: "restart-bar", text: "Restarts when its turn ends", ink: theme.Text, note: note,
		actions: []stripAction{
			{id: "restart-bar-cancel", label: "Cancel", do: func() { u.sink.Push(core.CancelRestart{PaneID: pane.ID}) }},
		},
	}
}
