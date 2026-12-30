package windowview

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type AgentAt struct {
	Rename, info func()
	RestartChord keymap.Action
}

var AgentGroupRows = map[string]bool{
	"mark-agent-unread": true, "resume-agent": true, "mark-agent-idle": true,
	"agent-restart": true, "agent-restart-fresh": true, "agent-continue": true, "agent-fork": true, "agent-move-account": true, "agent-move-place": true, "agent-restart-unsandboxed": true,
	"agent-restart-sandboxed": true, "agent-interrupt": true, "agent-sleep": true, "agent-wake": true, "agent-rename": true,
	"agent-info": true, "agent-forwarding": true, "agent-budget": true, "agent-space-settings": true, "copy-agent-path": true, "kill-agent": true,
}

const RenameBringForward = 6

func (u *WindowView) AgentGroup(ag core.Agent, at AgentAt) []menus.MenuItem {
	sp, _, pane, ok := u.State().Pane(ag.PaneID)
	if !ok {
		return nil
	}
	if at.Rename == nil {
		at.Rename = func() { u.RenameAgent(ag) }
	}
	if at.info == nil {
		at.info = func() {
			u.Sink().Push(core.FocusAgent{ID: ag.ID})
			u.OpenAgentInfo(ag.PaneID)
		}
	}
	if at.RestartChord == "" {
		at.RestartChord = keymap.AgentRestart
	}
	starting := pane.StartUnderway()
	one := []core.ID{pane.ID}
	items := []menus.MenuItem{
		{Id: "mark-agent-unread", Label: "Mark as Unread", Hint: u.Hint(keymap.MarkAgentUnread), Of: keymap.MarkAgentUnread, Action: func() { u.MarkUnread([]core.Agent{ag}) }},
	}
	if ag.Status != core.Idle {
		items[0].Disabled, items[0].Line = true, u.AgentTitle(&ag)+uiview.NotIdleWhy
	}
	if uiview.Resumable(u.State(), ag) {
		items = append(items,
			menus.MenuItem{Id: "resume-agent", Label: "Resume", Action: func() { u.Sink().Push(core.ResumeInterrupted{AgentID: ag.ID}) }}.Unless(u.State().ResumeOff(&ag)),
			menus.MenuItem{Id: "mark-agent-idle", Label: "Mark as Idle", Action: func() { u.Sink().Push(core.DismissInterrupted{AgentID: ag.ID}) }},
		)
	} else if u.State().MayBeDone(&ag) {
		items = append(items, menus.MenuItem{Id: "mark-agent-idle", Label: "Mark as Idle", Action: func() { u.Sink().Push(core.DismissInterrupted{AgentID: ag.ID}) }})
	}
	restart := menus.MenuItem{Id: "agent-restart", Label: "Restart", Hint: u.restartHint(sp, pane, ag, at.RestartChord), Of: keymap.AgentRestart, Action: func() { u.Restart(one, core.PendingRestart{}) }}
	fresh := menus.MenuItem{Id: "agent-restart-fresh", Label: "Restart in a New Conversation", Hint: u.Hint(keymap.AgentRestartFresh), Of: keymap.AgentRestartFresh, Action: func() {
		u.Restart(one, core.PendingRestart{Fresh: true})
	}}
	why := ""
	if starting {
		why = "starting"
	}
	restart, fresh = restart.Unless(why), fresh.Unless(why)
	items = append(items, menus.Separator(), restart, fresh, u.ContinueMenuItem(pane.ID), u.ForkMenuItem(pane.ID))
	items = append(items, u.MoveItems(pane.ID)...)
	items = append(items, u.MoveToAccountItem(ag))
	if u.State().CanRestartWithoutSandbox(pane.ID) {
		items = append(items, menus.MenuItem{Id: "agent-restart-unsandboxed", Label: "Restart Without a Sandbox…", Action: func() { u.AskRestartUnsandboxed(pane.ID) }}.Unless(why))
	}
	if u.State().RunsUnsandboxed(pane.ID) {
		items = append(items, menus.MenuItem{Id: "agent-restart-sandboxed", Label: "Restart in Its Sandbox", Action: func() {
			u.Restart(one, core.PendingRestart{Sandbox: core.RestartInItsSandbox})
		}}.Unless(why))
	}
	if ag.Status == core.Working {
		items = append(items, menus.MenuItem{Id: "agent-interrupt", Label: "Interrupt", Hint: "Esc", Action: func() { u.interruptAgent(ag) }})
	}
	items = append(items, u.sleepItem(ag))
	items = append(items,
		menus.Separator(),
		menus.MenuItem{Id: "agent-rename", Label: "Rename", Hint: u.Hint(keymap.RenamePane), Of: keymap.RenamePane, Action: at.Rename},
		menus.MenuItem{Id: "agent-info", Label: "Get Info", Hint: u.Hint(keymap.AgentInfo), Of: keymap.AgentInfo, Action: at.info},
	)
	if u.ForwardsOff(pane.ID) != forward.NoDockerSandbox {
		items = append(items, u.forwardingItem(ag))
	}
	return append(items,
		u.BudgetMenuItem(ag),
		menus.MenuItem{Id: "agent-space-settings", Label: "Space Settings…", Hint: u.Hint(keymap.SpaceSettings), Of: keymap.SpaceSettings, Action: func() { u.OpenSpaceSettings(sp) }},
		menus.MenuItem{Id: "copy-agent-path", Label: "Copy Path", Hint: u.Hint(keymap.CopyAgentPath), Of: keymap.CopyAgentPath, Action: func() {
			u.SetPendingCopy(u.agentPath(ag))
			u.WakeAt(u.Now())
		}},
		menus.Separator(),
		menus.MenuItem{Id: "kill-agent", Label: "Close", Hint: u.Hint(keymap.CloseTab), Of: keymap.CloseTab, Action: func() { u.Sink().Push(core.KillAgent{ID: ag.ID}) }},
	)
}

func (u *WindowView) restartHint(sp core.Space, pane core.Pane, ag core.Agent, chord keymap.Action) string {
	hint := u.Hint(chord)
	if n := len(u.RestartChanges(sp, pane, ag)); n > 0 {
		return strings.TrimSpace(kit.Plural(n, "change", "changes") + "  " + hint)
	}
	return hint
}

type turnInterrupter interface {
	InterruptTurn() (bool, error)
}

func (u *WindowView) InterruptAgent(ag core.Agent) { u.interruptAgent(ag) }

func (u *WindowView) interruptAgent(ag core.Agent) {
	if u.Shells() == nil {
		return
	}
	t := u.Shells()(ag.PaneID)
	if t == nil {
		return
	}
	var sent bool
	if stop, ok := t.(turnInterrupter); ok {
		sent, _ = stop.InterruptTurn()
	} else {
		sent, _ = t.SendKey(key.Event{Name: key.NameEscape, State: key.Press}, "")
	}
	if sent {
		u.Sink().Push(core.AgentInterrupted{AgentID: ag.ID})
	}
}

func (u *WindowView) Restart(panes []core.ID, how core.PendingRestart) {
	cmd := core.RestartAgents{PaneIDs: panes, Fresh: how.Fresh, Sandbox: how.Sandbox, From: cmp.Or(how.From, core.RestartFromAgentMenu)}
	var busy []core.Agent
	for _, p := range panes {
		if ag, ok := u.State().AgentForPane(p); ok && ag.InTurn() {
			busy = append(busy, ag)
		}
	}
	if len(busy) == 0 {
		u.Sink().Push(cmd)
		return
	}
	later := cmd
	later.Later = true
	spec := uiview.ConfirmSpec{Plain: true, Wide: true, Cmd: cmd, Action: "Restart Now",
		Other: RestartLaterLabel(len(panes)), OtherDo: func() { u.Sink().Push(later) }, OtherBeside: true}
	result := "The conversation resumes."
	if how.Fresh {
		result = "A new conversation starts, and Undo brings the old one back."
	}
	if len(panes) == 1 {
		ag := busy[0]
		spec.Title = "Restart " + ag.Name + " now?"
		spec.Message = u.busyLine(ag) + " Restarting now stops this turn. " + result
		if ag.Status == core.Blocked {
			spec.Message = u.busyLine(ag) + " Restarting now drops the prompt. " + result
		}
		spec.Rows = []uiview.ConfirmRow{{Id: string(ag.ID), Kind: ag.Name, Name: u.agentWhere(ag), Prose: true, What: u.busyFor(ag)}}
		u.OpenConfirm(spec)
		return
	}
	spec.Title = fmt.Sprintf("Restart %d agents now?", len(panes))
	spec.Message = fmt.Sprintf("%d of them", len(busy))
	switch {
	case len(busy) == len(panes):
		spec.Message = "All of them are"
	case len(busy) == 1:
		spec.Message += " is"
	default:
		spec.Message += " are"
	}
	spec.Message += " busy. Restarting now stops their turns. " + strings.Replace(result, "The conversation resumes", "The conversations resume", 1)
	for _, p := range panes {
		ag, ok := u.State().AgentForPane(p)
		if !ok {
			continue
		}
		what := "Idle. It restarts at once."
		switch ag.Status {
		case core.Working:
			what = "Working on “" + u.AgentTitle(&ag) + "”."
		case core.Blocked:
			what = "Waits on a prompt, which is dropped."
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: string(ag.ID), Kind: ag.Name, Name: u.AgentWorktree(ag), What: what, Stays: !ag.InTurn(), Prose: true})
	}
	u.OpenConfirm(spec)
}

func RestartLaterLabel(n int) string {
	if n == 1 {
		return "Restart After This Turn"
	}
	return "Restart After These Turns"
}

func (u *WindowView) AskRestartUnsandboxed(paneID core.ID) {
	ag, ok := u.State().AgentForPane(paneID)
	sp, wt, _, found := u.State().Pane(paneID)
	if !ok || !found {
		return
	}
	cmd := core.RestartAgents{PaneIDs: []core.ID{paneID}, Sandbox: core.RestartWithoutSandbox, From: core.RestartFromAgentMenu}
	name := ag.Name
	where := kit.CmpOr(sp.Sandbox.Type.Name(), "its sandbox")
	asks := "Claude Code's own permission prompts still ask before it acts."
	if agent.SkipsPermissions(u.SpaceConfigOf(sp, u.Now()).Agent.Command) {
		asks = "Nothing: its command skips Claude Code's permission prompts."
	}
	verb := "Restart"
	if _, _, p, ok := u.State().Pane(paneID); ok && p.Sandbox.Phase == core.PhaseBlocked {
		verb = "Start"
		cmd.From = core.RestartFromEnded
	}
	spec := uiview.ConfirmSpec{
		Title:   verb + " " + name + " without a sandbox?",
		Message: fmt.Sprintf("%s in %s then runs as you on this Mac.", name, wt.DisplayName()),
		Rows: []uiview.ConfirmRow{
			{Id: "reaches", Kind: "Reaches", Prose: true, Name: "Every file you can, as you. Your network, without the sandbox's rules. Your credentials: SSH keys, tokens and the tools you are signed in to."},
			{Id: "until", Kind: "Until", Prose: true, Name: fmt.Sprintf("You restart it in its sandbox. This tab only: the other agents of %s stay in %s.", sp.Name, where)},
			{Id: "asks", Kind: "Asks", Prose: true, Name: asks},
		},
		Action: verb + " Without a Sandbox",
		Cmd:    cmd,
		Widens: true,
		Wide:   true,
	}
	sb, kind := u.State().RestartCrossing(paneID, core.RestartWithoutSandbox)
	switch sb.Conversations(kind) {
	case core.ConversationsCarried:
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "keeps", Kind: "Keeps", Prose: true,
			Name: "Its conversation. bento copies it from " + sp.Name + "'s " + sb.ConversationsKeptIn(kind) + " to your Mac's, and back when it returns to its sandbox."})
	case core.ConversationsApart:
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "starts", Kind: "Starts", Prose: true,
			Name: "A new conversation. This one stays in the sandbox (" + sp.Name + "'s sandbox " + sb.ConversationsApartWhy() + "). Undo or Restart in Its Sandbox brings it back."})
		spec.Action = verb + " Without a Sandbox in a New Conversation"
		cmd.Fresh = true
		spec.Cmd = cmd
	}
	if ag.InTurn() {
		later := spec.Cmd.(core.RestartAgents)
		later.Later = true
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "when", Kind: "When", Prose: true, Name: u.busyLine(ag)})
		spec.Action = "Restart Now"
		spec.Other, spec.OtherDo, spec.OtherBeside = RestartLaterLabel(1), func() { u.Sink().Push(later) }, true
		spec.OtherLine = "Restart Now interrupts " + name + "'s turn and restarts it outside the sandbox."
	}
	u.OpenConfirm(spec)
}

func (u *WindowView) busyLine(ag core.Agent) string {
	title := u.AgentTitle(&ag)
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

func (u *WindowView) busyFor(ag core.Agent) string {
	if ag.Status == core.Blocked {
		return "waits on a prompt"
	}
	if d := u.Now().Sub(ag.TurnAt); !ag.TurnAt.IsZero() && d >= time.Minute {
		return "working for " + core.FormatDuration(d)
	}
	return "working"
}

func (u *WindowView) agentWhere(ag core.Agent) string {
	sp, _ := u.State().Space(ag.SpaceID)
	return sp.Name + " › " + u.AgentWorktree(ag)
}

func (u *WindowView) AgentWorktree(ag core.Agent) string {
	if wt, ok := u.WorktreeByID(ag.WorktreeID); ok {
		return wt.DisplayName()
	}
	return ""
}

func (u *WindowView) RestartBar(pane core.Pane) uiview.SlotView {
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
		sb, kind := u.State().RestartCrossing(pane.ID, r.Sandbox)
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
	return uiview.SlotView{
		Strip: "restart:" + string(pane.ID), Accent: working, Icon: u.Icons().History, IconInk: working,
		TextID: "restart-bar", Text: "Restarts when its turn ends", Ink: theme.Text, Note: note,
		Actions: []uiview.StripAction{
			{Id: "restart-bar-cancel", Label: "Cancel", Do: func() { u.Sink().Push(core.CancelRestart{PaneID: pane.ID}) }},
		},
	}
}

func (u *WindowView) sleepItem(ag core.Agent) menus.MenuItem {
	one := []core.ID{ag.PaneID}
	if ag.Asleep {
		return menus.MenuItem{Id: "agent-wake", Label: "Wake Up", Hint: u.Hint(keymap.AgentWake), Of: keymap.AgentWake, Action: func() { u.Sink().Push(core.WakeAgents{PaneIDs: one}) }}
	}
	it := menus.MenuItem{Id: "agent-sleep", Label: "Put to Sleep", Hint: u.Hint(keymap.AgentSleep), Of: keymap.AgentSleep, Action: func() { u.Sink().Push(core.SleepAgents{PaneIDs: one}) }}
	if why := u.State().SleepBlocker(ag.PaneID); why != "" {
		it.Disabled, it.Line = true, "Can't now: "+why+"."
	}
	return it
}

func (u *WindowView) sleepItems(sel []core.Agent) []menus.MenuItem {
	var asleep, sleepy []core.ID
	awake, why := 0, ""
	for _, ag := range sel {
		if ag.Asleep {
			asleep = append(asleep, ag.PaneID)
			continue
		}
		awake++
		if w := u.State().SleepBlocker(ag.PaneID); w == "" {
			sleepy = append(sleepy, ag.PaneID)
		} else if why == "" {
			why = w
		}
	}
	n := len(sel)
	var items []menus.MenuItem
	if len(asleep) > 0 {
		items = append(items, menus.MenuItem{Id: "agents-wake", Label: "Wake Up", Hint: uiview.Some(len(asleep), n, u.Hint(keymap.AgentWake), "agents"), Of: keymap.AgentWake, Action: func() {
			u.Sink().Push(core.WakeAgents{PaneIDs: asleep})
		}})
	}
	if awake > 0 {
		it := menus.MenuItem{Id: "agents-sleep", Label: "Put to Sleep", Hint: uiview.Some(len(sleepy), n, u.Hint(keymap.AgentSleep), "agents"), Of: keymap.AgentSleep, Action: func() {
			u.Sink().Push(core.SleepAgents{PaneIDs: sleepy})
		}}
		if len(sleepy) == 0 {
			it.Disabled, it.Hint, it.Line = true, "", "Can't now: "+why+"."
		}
		items = append(items, it)
	}
	return items
}

func (u *WindowView) forwardingItem(ag core.Agent) menus.MenuItem {
	it := menus.MenuItem{Id: "agent-forwarding", Label: forward.PanelName, Hint: u.Hint(keymap.ForwardingPanel), Of: keymap.ForwardingPanel, Action: func() {
		u.Sink().Push(core.FocusAgent{ID: ag.ID})
		u.OpenForwards(ag.PaneID)
	}}
	if why := u.ForwardsOff(ag.PaneID); why != "" {
		it.Disabled, it.Hint, it.Action, it.Of = true, why, nil, ""
	}
	return it
}
