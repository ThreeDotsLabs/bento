package windowview

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const SlotHeight unit.Dp = 34

func (u *WindowView) SlotBars(now time.Time, pane core.Pane, ag core.Agent, hasAgent bool) (urg [uiview.SlotKinds]int8, n int) {
	if hasAgent {
		if card, ok := u.BarCard(pane.ID); ok && u.CardShown(card, now) && !u.State().CardPreparing(card) {
			urg[uiview.SlotApproval] = uiview.SlotNote
			if _, retry := uiview.FirstUndone(card); retry && card.State == core.CardDone {
				urg[uiview.SlotApproval] = uiview.SlotWaits
			}
			if card.Open() || card.Running() || card.State == core.CardInterrupted {
				urg[uiview.SlotApproval] = uiview.SlotBlocks
			}
		}
		if run, ok := u.State().RunningCardOf(pane.ID); ok {
			if card, ok := u.BarCard(pane.ID); !ok || card.ID != run.ID {
				urg[uiview.SlotApplying] = uiview.SlotWaits
			}
		}
		if uiview.Resumable(u.State(), ag) {
			urg[uiview.SlotInterrupted] = uiview.SlotWaits
			if _, put := u.State().ReminderOf(core.RemindInterrupted, ag.ID); put {
				urg[uiview.SlotInterrupted] = uiview.SlotNote
			}
		}
		if len(ag.Outbox) > 0 {
			urg[uiview.SlotOutbox] = uiview.SlotWaits
		}
		if ag.Refused != nil {
			if _, ok := u.State().RefusedTurn(&ag); ok {
				urg[uiview.SlotOutbox] = uiview.SlotBlocks
			}
		}
		if _, ok := u.State().KeptNeedsUser(&ag); ok {
			urg[uiview.SlotOutbox] = uiview.SlotBlocks
		}
		if u.SendHereShown(ag) {
			urg[uiview.SlotBatch] = uiview.SlotWaits
		}
		if pane.ManagedMCP {
			urg[uiview.SlotManagedMCP] = uiview.SlotQuiet
		}
		if pane.RestartNext != nil {
			urg[uiview.SlotRestart] = uiview.SlotNote
		} else if len(u.RowLacks(pane)) > 0 {
			urg[uiview.SlotRestart] = uiview.SlotNote
		}
		if continueBarShown(u.State(), pane) && !u.ContinueIsTheCards(pane) {
			urg[uiview.SlotContinue] = uiview.SlotNote
			if pane.ContinueNext != nil && pane.ContinueNext.Starting {
				urg[uiview.SlotContinue] = uiview.SlotBlocks
			}
		}
		if pane.AccountNext != "" {
			urg[uiview.SlotAccountMove] = uiview.SlotNote
		}
		if p, ok := u.PrAfterOf(ag.WorktreeID); ok && !u.ApprovedPRPreparing(ag.WorktreeID, p) {
			urg[uiview.SlotPR] = uiview.SlotNote
			if p.Needs() && !p.Answered {
				urg[uiview.SlotPR] = uiview.SlotWaits
			}
		}
		if _, ok := u.SignInOf(pane.ID); ok {
			urg[uiview.SlotSignIn] = uiview.SlotBlocks
		}
		for _, b := range u.State().MCP.Browsers {
			if b.Caller == pane.ID {
				urg[uiview.SlotSignIn] = uiview.SlotBlocks
			}
		}
		if u.PromptCount(pane.ID) > 0 {
			urg[uiview.SlotPrompt] = uiview.SlotBlocks
		}
		if _, ok := u.McpAskAnsweredOf(pane.ID); ok {
			urg[uiview.SlotMCPAsk] = uiview.SlotNote
		}
		urg[uiview.SlotHold], urg[uiview.SlotHoldAsk] = u.holdBars(ag)
		if _, ok := u.TurnBarOf(ag); ok {
			urg[uiview.SlotTurnBar] = uiview.SlotNote
		}
		if pane.MCP != nil {
			if len(u.McpWaiting(pane)) > 0 {
				urg[uiview.SlotMCPNew] = uiview.SlotWaits
			}
		}
	}
	if _, _, ok := u.State().PaneRolling(pane.ID); ok {
		urg[uiview.SlotRolling] = uiview.SlotNote
	}
	s := &u.Term.State(pane.ID).Slot
	s.Run = u.PaneRuns(pane)
	urg[uiview.SlotSandbox], urg[uiview.SlotNetwork] = uiview.SandboxBars(pane, &s.Run)
	if u.paneOnRemEnv(pane) && urg[uiview.SlotSandbox] == 0 && (pane.Kind != core.PaneShell || pane.RemEnvLinkDown) {
		urg[uiview.SlotSandbox] = uiview.SlotQuiet
	}
	if urg[uiview.SlotNetwork] > 0 && uiview.BlockedTotal(pane) <= u.NetworkShut()[pane.ID] {
		urg[uiview.SlotNetwork] = 0
	}
	if len(pane.Blocks) > 0 {
		urg[uiview.SlotNetwork] = max(urg[uiview.SlotNetwork], blockUrgency(pane, core.BlockAddress))
		urg[uiview.SlotMemory] = blockUrgency(pane, core.BlockMemory)
		urg[uiview.SlotCommand] = blockUrgency(pane, core.BlockCommand)
	}
	for _, v := range urg {
		if v > 0 {
			n++
		}
	}
	return urg, n
}

func (u *WindowView) SlotViewOf(gtx layout.Context, pane core.Pane, ag core.Agent, s *uiview.PaneSlot, k uiview.SlotKind) uiview.SlotView {
	switch k {
	case uiview.SlotApproval:
		card, _ := u.BarCard(pane.ID)
		return u.ApprovalBar(card)
	case uiview.SlotNetwork:
		if notFoundFirst(pane) {
			return u.notFoundBar(gtx, pane, ag, &s.Run)
		}
		if len(pane.Sandbox.Blocked) == 0 {
			return u.AddressBlockBar(gtx, pane, ag, ag.ID != "", &s.Run)
		}
		return u.NetworkBar(pane, &s.Run)
	case uiview.SlotMemory:
		return u.MemoryBlockBar(gtx, pane, ag, ag.ID != "", &s.Run)
	case uiview.SlotCommand:
		return u.CommandBlockBar(gtx, pane, ag, ag.ID != "", &s.Run)
	case uiview.SlotInterrupted:
		return u.InterruptedBar(ag, gtx.Now)
	case uiview.SlotOutbox:
		if pane.ID == core.CallerConcierge {
			return u.ConciergeOutboxBar()
		}
		return u.OutboxBar(ag, gtx.Now)
	case uiview.SlotBatch:
		return u.SendHereBar(gtx, ag)
	case uiview.SlotManagedMCP:
		return u.managedMCPBar(pane)
	case uiview.SlotApplying:
		card, _ := u.State().RunningCardOf(pane.ID)
		return u.ApprovalBar(card)
	case uiview.SlotPR:
		p, _ := u.PrAfterOf(ag.WorktreeID)
		return u.PrAfterBar(pane, ag, p)
	case uiview.SlotSignIn:
		return u.SignInBar(pane, ag, "bar:")
	case uiview.SlotMCPNew:
		return u.McpNewBar(pane, ag)
	case uiview.SlotMCPAsk:
		return u.McpAskBar(pane)
	case uiview.SlotRestart:
		v, _ := u.PaneRestartBar(pane, ag)
		return v
	case uiview.SlotContinue:
		return u.ContinueBar(pane)
	case uiview.SlotAccountMove:
		return u.AccountMoveBar(pane)
	case uiview.SlotHold:
		return u.holdBar(pane, ag)
	case uiview.SlotHoldAsk:
		return u.holdAskView(pane, ag)
	case uiview.SlotRolling:
		return u.RollingBar(pane)
	case uiview.SlotTurnBar:
		return u.TurnBarView(gtx, pane, ag)
	}
	if u.paneOnRemEnv(pane) {
		return u.RestingView(gtx, pane)
	}
	return u.SandboxBar(gtx, pane, &s.Run)
}

func notFoundFirst(pane core.Pane) bool {
	_, block := pane.BlockOf(core.BlockAddress)
	return !block && len(pane.Sandbox.Blocked) == 0 && len(pane.Sandbox.NotFound) > 0
}

func (u *WindowView) notFoundBar(gtx layout.Context, pane core.Pane, ag core.Agent, r *uiview.PaneRun) uiview.SlotView {
	sp := r.Sp
	v := uiview.SlotView{Strip: "network:" + string(pane.ID), Accent: uiview.SbAmber(), TextID: "sandbox-not-found:" + string(pane.ID),
		Text: uiview.NotFoundWords(pane.Sandbox.NotFound, ag.ID != ""), Ink: theme.Text}
	if ag.ID != "" {
		label := "Restart Agent"
		if ag.InTurn() {
			label = RestartLaterLabel(1)
		}
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:not-found-restart", Label: label, Do: func() {
			u.Sink().Push(core.RestartAgents{PaneIDs: []core.ID{pane.ID}, Later: true, From: core.RestartFromChange})
		}})
	}
	v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:not-found-settings", Label: "Space Settings…", Do: func() { u.OpenSpaceSettingsRow(sp, "sandbox.network") }})
	return u.WithNetworkShut(gtx, v, pane)
}

func (u *WindowView) paneOnRemEnv(pane core.Pane) bool {
	_, wt, _, ok := u.State().Pane(pane.ID)
	return ok && wt.RemEnv != ""
}

func (u *WindowView) managedMCPBar(pane core.Pane) uiview.SlotView {
	id := "managed-mcp:" + string(pane.ID)
	return uiview.SlotView{Strip: id, Accent: theme.BorderLight, Icon: u.Icons().Info, IconInk: theme.TextDim, TextID: id, Text: uiview.ManagedMCPWords, Ink: theme.Text}
}

func (u *WindowView) SlotTitle(pane core.Pane, ag core.Agent, s *uiview.PaneSlot, k uiview.SlotKind) string {
	switch k {
	case uiview.SlotApproval:
		card, _ := u.BarCard(pane.ID)
		if card.Open() && card.IsShip() {
			return uiview.ShipToWord(card) + " · " + card.Summary()
		}
		if card.Open() {
			return uiview.Changes(len(card.Items)) + " to approve"
		}
		return u.CardTitle(card)
	case uiview.SlotNetwork:
		if b, ok := pane.BlockOf(core.BlockAddress); ok && len(pane.Sandbox.Blocked) == 0 {
			return "Blocked: " + b.Detail
		}
		if notFoundFirst(pane) {
			return "Not found: " + strings.Join(pane.Sandbox.NotFound, ", ")
		}
		return "Blocked network requests"
	case uiview.SlotMemory:
		b, _ := pane.BlockOf(core.BlockMemory)
		return "Killed: out of memory at " + b.Detail
	case uiview.SlotCommand:
		b, _ := pane.BlockOf(core.BlockCommand)
		return "Command not in the image: " + strings.Join(core.BlockDetails(b), ", ")
	case uiview.SlotInterrupted:
		return "Interrupted" + ag.InterruptedBy()
	case uiview.SlotOutbox:
		if v, ok := u.State().RefusedTurn(&ag); ok {
			return strings.TrimSuffix(v.Says, ".")
		}
		return u.OutboxSays(ag, u.Now()).Count
	case uiview.SlotBatch:
		return "Batch · " + kit.Plural(u.State().BatchCount(ag.WorktreeID), "comment", "comments")
	case uiview.SlotManagedMCP:
		return "MCP managed by your organisation"
	case uiview.SlotApplying:
		card, _ := u.State().RunningCardOf(pane.ID)
		return u.CardTitle(card)
	case uiview.SlotPR:
		p, _ := u.PrAfterOf(ag.WorktreeID)
		return p.Words()
	case uiview.SlotSignIn:
		w, _ := u.SignInOf(pane.ID)
		if u.SignInViewOf(w.URL, w.Server, u.Now()).Waits {
			return w.Server + " · waiting for the browser"
		}
		return w.Server + " needs a sign-in"
	case uiview.SlotMCPNew:
		if w := u.McpWaiting(pane); len(w) > 0 {
			return w[0].Name + ": not used yet"
		}
	case uiview.SlotMCPAsk:
		if x, ok := u.McpAskAnsweredOf(pane.ID); ok {
			return x.Answered
		}
	case uiview.SlotRestart:
		if a, ok := u.RestartAsk(pane, ag); ok {
			return a.Title
		}
		if lacks := restart.Restartable(u.PaneLacks(pane)); len(lacks) > 0 {
			return u.RestartWords(lacks, kit.CmpOr(ag.Name, "the agent"))
		}
		return "Restarts when its turn ends"
	case uiview.SlotContinue:
		return u.ContinueBar(pane).Text
	case uiview.SlotAccountMove:
		if next, ok := u.State().Account(pane.AccountNext); ok {
			return "Moves to " + next.Name + " when its turn ends"
		}
	case uiview.SlotRolling:
		return core.RollingMark[len("· "):]
	case uiview.SlotHold:
		a, _ := u.holdOf(ag)
		return a.Bar.Title
	case uiview.SlotHoldAsk:
		a, _ := u.holdOf(ag)
		return a.Head
	case uiview.SlotTurnBar:
		return u.TurnBarWords(ag)
	}
	if _, wt, _, ok := u.State().Pane(pane.ID); ok && wt.RemEnv != "" {
		if h, ok := u.State().RemEnv(wt.RemEnv); ok {
			return core.RemEnvAgentWords(h)
		}
	}
	name, _, _ := uiview.SandboxName(pane, &s.Run)
	return name
}

func (u *WindowView) ContinueIsTheCards(pane core.Pane) bool {
	pc := pane.ContinueNext
	if pc == nil || !pc.Starting || pc.ByHand() {
		return false
	}
	if card, ok := u.BarCard(pane.ID); ok && card.Running() {
		return true
	}
	_, ok := u.State().RunningCardOf(pane.ID)
	return ok
}
