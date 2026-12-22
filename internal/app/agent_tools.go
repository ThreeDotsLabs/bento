package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type restartArgs struct {
	Agent           string `json:"agent"`
	NewConversation bool   `json:"new_conversation"`
	When            string `json:"when"`
	Sandbox         string `json:"sandbox"`
	Action          string `json:"action"`
	RemEnv          string `json:"remote_environment"`
}

func (a *App) restartSelf(now time.Time, caller concierge.Caller, raw json.RawMessage) (out any, ok bool, err error) {
	if !caller.Agent() {
		return nil, false, nil
	}
	items, err := writeItems(raw)
	if err != nil || len(items) != 1 {
		return nil, false, nil
	}
	b, _ := json.Marshal(items[0])
	var r restartArgs
	if json.Unmarshal(b, &r) != nil {
		return nil, false, nil
	}
	if r.Action == helperTryAction {
		if err := a.Dispatch(now, core.RetryHelper{}); err != nil {
			return nil, true, err
		}
		return "Bento asks its daemon again now, for every tab it keeps. When it answers, they attach by themselves.", true, nil
	}
	if r.Action == reachTryAction {
		out, err := a.reachTryTool(now, r.RemEnv)
		return out, true, err
	}
	if r.Action != "" && r.Action != "restart" {
		return nil, false, nil
	}
	self, found := a.State.AgentForPane(caller.ID)
	if !found || a.changeWaits(caller.ID) {
		return nil, false, nil
	}
	if r.Agent != "" && r.Agent != string(self.ID) && r.Agent != string(self.PaneID) ||
		r.NewConversation || r.When == "now" || r.Sandbox != "" && r.Sandbox != "keep" {
		return nil, false, nil
	}
	if w := a.fileWaits(self.SpaceID); w != nil {
		return nil, true, toolWaits{w}
	}
	if err := a.Dispatch(now, core.RestartAgents{PaneIDs: []core.ID{caller.ID}, Later: true, Wake: true, From: core.RestartFromTool}); err != nil {
		return nil, true, err
	}
	return "You restart when this turn ends, with what a new agent of your space gets now; your conversation resumes, and bento wakes you to go on. End your turn now.", true, nil
}

func (a *App) changeWaits(caller core.ID) bool {
	card, ok := a.State.ProposalOf(caller)
	if !ok || !card.Open() {
		return false
	}
	items := card.Items
	if card.Revising() {
		items = card.Next
	}
	return slices.ContainsFunc(items, func(it core.ApprovalItem) bool { return !it.Off })
}

func (a *App) restartTarget(sc toolScope, ref string) (core.Agent, error) {
	if strings.TrimSpace(ref) == "" {
		if ag, ok := a.State.AgentForPane(sc.pane); ok {
			return ag, nil
		}
		return core.Agent{}, errors.New("agent is required")
	}
	return a.findAgent(sc, ref)
}

func (a *App) restartRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if helperAction(p["action"]) {
		return a.helperActionRow(sc, row, p)
	}
	if engineAction(p["action"]) {
		return a.engineActionRow(sc, row, p)
	}
	if p["action"] == reachTryAction {
		return a.reachActionRow(row, p)
	}
	if p["action"] == rollingNowAction {
		return a.rollingActionRow(sc, row, p)
	}
	ag, err := a.restartTarget(sc, p["agent"])
	if err != nil {
		return row, err
	}
	if act := p["action"]; act != "" && act != "restart" {
		if ag.PaneID != sc.pane {
			if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
				return row, err
			}
		}
		return a.restartActionRow(row, ag, p)
	}
	self := ag.PaneID == sc.pane
	if !self {
		if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
			return row, err
		}
	}
	switch p["when"] {
	case "", "turn_end", "now":
	default:
		return row, fmt.Errorf("unknown when %q", p["when"])
	}
	switch p["sandbox"] {
	case "", "keep":
	case "without":
		if !self {
			return row, errors.New("refused: only the user restarts another agent without its sandbox")
		}
		if !a.State.CanRestartWithoutSandbox(ag.PaneID) {
			if _, wt, _, ok := a.State.Pane(ag.PaneID); ok && wt.RemEnv != "" {
				return row, errors.New("you run in your container on " + hostName(a.State, wt.RemEnv) + ", which a restart can't leave")
			}
			return row, errors.New("you run without a sandbox already")
		}
	case "in_its_sandbox":
		if !a.State.RunsUnsandboxed(ag.PaneID) {
			return row, errors.New("it has no sandbox to go back to")
		}
	default:
		return row, fmt.Errorf("unknown sandbox %q", p["sandbox"])
	}
	if p["new_conversation"] != "true" {
		if err := a.noConversationLost(ag, self, p["sandbox"]); err != nil {
			return row, err
		}
	}
	delete(p, "message")
	delete(p, "wake")
	if self && p["new_conversation"] != "true" {
		p["wake"] = "true"
	}
	p["agent"] = string(ag.ID)
	sp, wt := a.whereIs(ag)
	row.Title = "Restart " + ag.Name + " in " + wt.DisplayName() + " · " + a.tabTitle(ag.TabID)
	var detail []string
	if p["when"] == "now" {
		detail = append(detail, "now: a turn under way stops")
	} else {
		detail = append(detail, "after its turn")
	}
	switch {
	case p["new_conversation"] == "true":
		detail = append(detail, "in a new conversation; the old one is kept")
	case a.carried(ag, p["sandbox"]):
		sb, kind := a.State.RestartCrossing(ag.PaneID, restartCommand(ag, p).Sandbox)
		detail = append(detail, "its conversation comes along: bento copies it between "+sp.Name+"'s "+sb.ConversationsKeptIn(kind)+" and the Mac's")
	default:
		detail = append(detail, "its conversation resumes")
	}
	core.UnmarkLooserSandbox(p)
	switch p["sandbox"] {
	case "without":
		core.MarkLooserSandbox(p, sp.Name, sp.Sandbox.Type, core.SandboxNone, core.LooserUntilRestart)
		detail = append(detail, "without a sandbox: it runs as you on this Mac, with every file you can reach, your network and your credentials, in this tab only, until it is restarted in its sandbox; "+sp.Name+"'s other agents keep theirs")
	case "in_its_sandbox":
		detail = append(detail, "back in "+sp.Name+"'s sandbox")
	}
	if p["wake"] == "true" {
		detail = append(detail, "then it goes on where it was")
	}
	if f, waits := a.State.StoppedWith(&ag); waits && p["new_conversation"] != "true" && p["sandbox"] != "without" {
		detail = []string{core.EngineHover(f) + ": it comes back with its conversation when " + f.Name + " runs; nothing starts before"}
	}
	row.Detail = strings.Join(detail, " · ")
	return row, nil
}

func (a *App) noConversationLost(ag core.Agent, self bool, move string) error {
	sp, _, _, ok := a.State.Pane(ag.PaneID)
	if !ok {
		return nil
	}
	var then, stay string
	var dir core.RestartSandbox
	switch move {
	case "without":
		dir, then, stay = core.RestartWithoutSandbox, "a start on the Mac would begin a new one, and this one would wait in the sandbox", "Keep your sandbox"
	case "in_its_sandbox":
		dir, then, stay = core.RestartInItsSandbox, "a start back in it would go back to the conversation left there, or begin a new one", "Leave it on the Mac"
	default:
		return nil
	}
	sb, kind := a.State.RestartCrossing(ag.PaneID, dir)
	if sb.Conversations(kind) != core.ConversationsApart {
		return nil
	}
	whose := "its"
	if self {
		whose = "your"
		if move == "in_its_sandbox" {
			stay = "Stay on the Mac"
		}
	}
	return fmt.Errorf("refused: %s conversation can't come along: %s's sandbox (%s) %s, so %s. %s, or pass new_conversation to start over.",
		whose, sp.Name, sb.Type.Name(), strings.Replace(sb.ConversationsApartWhy(), "your Mac", "the Mac", 1), then, stay)
}

func (a *App) carried(ag core.Agent, move string) bool {
	dir := map[string]core.RestartSandbox{"without": core.RestartWithoutSandbox, "in_its_sandbox": core.RestartInItsSandbox}[move]
	if dir == core.RestartKeepsSandbox {
		return false
	}
	sb, kind := a.State.RestartCrossing(ag.PaneID, dir)
	return sb.Conversations(kind) == core.ConversationsCarried
}

func restartCommand(ag core.Agent, p map[string]string) core.RestartAgents {
	cmd := core.RestartAgents{PaneIDs: []core.ID{ag.PaneID}, Fresh: p["new_conversation"] == "true", Later: p["when"] != "now", Wake: p["wake"] == "true", From: core.RestartFromTool}
	switch p["sandbox"] {
	case "without":
		cmd.Sandbox = core.RestartWithoutSandbox
	case "in_its_sandbox":
		cmd.Sandbox = core.RestartInItsSandbox
	}
	return cmd
}

func (a *App) accountOf(ag core.Agent, ref string) (core.Account, error) {
	ref = strings.TrimSpace(ref)
	for _, acc := range a.State.SwitchAccounts(ag.PaneID) {
		if string(acc.ID) == ref || strings.EqualFold(acc.Name, ref) {
			return acc, nil
		}
	}
	return core.Account{}, fmt.Errorf("no account %q for %s (see list_accounts)", ref, ag.Name)
}

func (a *App) moveWords(ag core.Agent, to core.Account) string {
	ran, _ := a.State.PaneAccount(ag.PaneID)
	switch {
	case ran.ID == to.ID:
		return "runs here"
	case a.State.MovesAtOnce(ag.PaneID, to):
		return "moves without a restart"
	case a.State.MoveWaitsForTurn(ag.PaneID, to, a.clock()):
		return "restarts with its conversation resumed when its turn ends"
	}
	return "restarts with its conversation resumed"
}

func (a *App) moveRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	ag, err := a.restartTarget(sc, p["agent"])
	if err != nil {
		return row, err
	}
	if ag.PaneID != sc.pane {
		if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
			return row, err
		}
	}
	if p["cancel"] == "true" {
		return a.cancelMoveRow(row, ag, p)
	}
	if a.State.OpencodePane(ag.PaneID) {
		return a.opencodeMoveRow(row, ag, p)
	}
	to, err := a.accountOf(ag, p["account"])
	if err != nil {
		return row, err
	}
	if ran, _ := a.State.PaneAccount(ag.PaneID); ran.ID == to.ID {
		return row, fmt.Errorf("%s runs on %s already", ag.Name, to.Name)
	}
	p["agent"], p["account"] = string(ag.ID), string(to.ID)
	_, wt := a.whereIs(ag)
	row.Title = "Move " + ag.Name + " in " + wt.DisplayName() + " to " + to.Name
	words := a.moveWords(ag, to)
	if p["when"] == "now" && a.State.MoveWaitsForTurn(ag.PaneID, to, a.clock()) {
		words = "stops its turn and restarts with its conversation resumed"
	}
	row.Detail = "its requests are paid by " + to.Name + " from then on · " + words
	return row, nil
}

type accountOut struct {
	ID           core.ID       `json:"id"`
	Name         string        `json:"name"`
	Agent        string        `json:"agent"`
	Kind         string        `json:"kind"`
	Space        string        `json:"space,omitempty"`
	NewAgentsUse bool          `json:"new_agents_use,omitempty"`
	Windows      []windowOut   `json:"windows,omitempty"`
	Agents       []core.ID     `json:"agents,omitempty"`
	Move         string        `json:"move,omitempty"`
	SignedIn     []signedInOut `json:"signed_in,omitempty"`
}

type signedInOut struct {
	Place       string    `json:"place"`
	As          string    `json:"as,omitempty"`
	Read        bool      `json:"read"`
	Expected    string    `json:"expected,omitempty"`
	Waiting     int       `json:"waiting,omitempty"`
	Running     int       `json:"running,omitempty"`
	SigningIn   bool      `json:"signing_in,omitempty"`
	Trouble     string    `json:"trouble,omitempty"`
	Unreachable bool      `json:"unreachable,omitempty"`
	ReadAt      time.Time `json:"read_at,omitzero"`
}

func (a *App) signedInListed(acc core.Account) []signedInOut {
	var out []signedInOut
	for _, r := range a.State.SignInRows(acc.ID) {
		o := signedInOut{Place: r.Words, Read: r.Read, Waiting: len(r.Waiting), Running: len(r.Running), SigningIn: r.SigningIn && r.SignIn.Running()}
		if r.SignedIn() {
			o.As = r.Reading.Email
		}
		if r.Differs {
			o.Expected = r.Want
		}
		if r.HasTrouble {
			o.Trouble = r.Trouble.Words()
		}
		if r.Read {
			o.ReadAt = r.Reading.At
		}
		o.Unreachable = r.Unreached
		out = append(out, o)
	}
	return out
}

type windowOut struct {
	Name     string    `json:"name"`
	Percent  int       `json:"percent"`
	ResetsAt time.Time `json:"resets_at,omitzero"`
}

func (a *App) listAccounts(sc toolScope, ref string) (any, error) {
	ag, err := a.restartTarget(sc, ref)
	if err != nil {
		return nil, err
	}
	kind := core.AgentKindOfName(ag.Name)
	def, _ := a.State.DefaultAccount(kind)
	out := []accountOut{}
	accts := a.State.SwitchAccounts(ag.PaneID)
	if a.State.OpencodePane(ag.PaneID) {
		accts = a.opencodeAccounts(ag.PaneID)
	}
	for _, acc := range accts {
		o := accountOut{ID: acc.ID, Name: acc.Name, Agent: acc.Agent.Name(), Kind: string(acc.Kind), NewAgentsUse: acc.ID == def.ID, Move: a.moveWords(ag, acc), SignedIn: a.signedInListed(acc)}
		if sp, ok := a.State.Space(acc.SpaceID); ok && acc.Project() && sc.knows(sp.ID) {
			o.Space = sp.Name
		}
		for _, l := range a.State.AccountMeter(acc.ID).Limits {
			o.Windows = append(o.Windows, windowOut{Name: l.Name(), Percent: int(l.Percent), ResetsAt: l.ResetsAt})
		}
		for _, on := range a.State.AgentsOn(acc.ID) {
			if sc.sees(on.SpaceID) {
				o.Agents = append(o.Agents, on.ID)
			}
		}
		out = append(out, o)
	}
	return out, nil
}
