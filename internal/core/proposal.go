package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

func (c ApprovalCard) Reaches() bool {
	return slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return !it.Off && it.Param(ParamReach) != "" })
}

func (c ApprovalCard) NotItsWorktree() []string {
	var out []string
	for _, it := range c.Items {
		if !it.Off && it.Param(ParamReach) == ReachWorktree && !slices.Contains(out, it.Param(ParamReachName)) {
			out = append(out, it.Param(ParamReachName))
		}
	}
	return out
}

func (c ApprovalCard) Configures() bool {
	return slices.ContainsFunc(c.Items, func(it ApprovalItem) bool {
		return it.Kind == KindChangeSetting || ProposesSpace(it) || it.TeamCommit()
	})
}

const AddedByYou = "added by you"

const PinnedLines = 4

type GetsLine struct {
	Head          string
	Gains, Losses []string
	Note          string
}

type PinLine struct {
	Item  ID
	Where string
	What  string
	Why   string
}

type ProposalPins struct {
	Gets  []GetsLine
	Loose []PinLine
}

func (p ProposalPins) Empty() bool { return len(p.Gets) == 0 && len(p.Loose) == 0 }

func (p ProposalPins) Shown() ([]PinLine, int) {
	if len(p.Loose) <= PinnedLines {
		return p.Loose, 0
	}
	return p.Loose[:PinnedLines], len(p.Loose) - PinnedLines
}

func (s *State) ProposalPins(c ApprovalCard) ProposalPins {
	var p ProposalPins
	var places []GetsLine
	gets := func(head string, team bool) *GetsLine {
		note := ""
		if team {
			note = teamNote
		}
		i := slices.IndexFunc(places, func(g GetsLine) bool { return g.Head == head && g.Note == note })
		if i < 0 {
			i = len(places)
			places = append(places, GetsLine{Head: head, Note: note})
		}
		return &places[i]
	}
	newSpaces, newLoose := 0, 0
	for _, it := range c.Items {
		if it.Off {
			continue
		}
		switch {
		case it.Kind == KindChangeSetting:
			ch, _ := SettingChangeOf(it)
			what := ch.Label + " → " + cmpOr(ch.ValueLabel, cmpOr(ch.Value, "not set"))
			why := ch.Why
			if it.ByUser {
				why = AddedByYou
			}
			switch {
			case ch.Reach == ReachOutside:
				p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: ReachWords(ch.Reach), What: ch.SpaceName + " › " + what, Why: why})
			case ch.Reach == ReachEvery:
				p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: ReachWords(ch.Reach), What: what, Why: why})
			case ch.Looser():
				p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: ch.Where(), What: what, Why: why})
			}
			if ch.ThisMac() {
				continue
			}
			g := gets("Agents in "+ch.SpaceName, ch.Side == SideTeam)
			switch {
			case ch.Secret:
				g.Gains = append(g.Gains, ch.Label)
			case ch.Looser():
				g.Gains = append(g.Gains, cmpOr(ch.LetsShort, ch.Label+": "+cmpOr(ch.ValueLabel, "not set")))
			case ch.Direction == DirectionTighter:
				g.Losses = append(g.Losses, ch.Label+": "+cmpOr(ch.OldLabel, "not set"))
			}
		case ProposesSpace(it):
			newSpaces++
			name := cmpOr(it.Param(UseParamName), it.Param(UseParamPath))
			loose := false
			if it.Param(UseParamRuns) == "on_your_mac" {
				loose = true
				p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: name, What: "runs with No sandbox: agents run as you", Why: it.Param(UseParamWhy)})
			}
			for _, ch := range NewSpaceSettings(it) {
				if ch.WidensNewSpace() {
					loose = true
					p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: name, What: ch.Label + " → " + cmpOr(ch.ValueLabel, cmpOr(ch.Value, "not set")), Why: ch.Why})
				}
			}
			if loose {
				newLoose++
			}
		case it.Param(ParamReach) == ReachWorktree:
			where, name := ReachWords(ReachWorktree), it.Param(ParamReachName)
			if !slices.ContainsFunc(p.Loose, func(l PinLine) bool { return l.Where == where && l.What == name }) {
				p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: where, What: name})
			}
		case IsCommand(it):
			p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: "your Mac", What: "runs a command as you, outside every sandbox", Why: it.Param(HandParamWhy)})
		case it.Kind == KindRemoveRemEnvServer:
			p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: it.Param(RemEnvParamName), What: "bento's server goes, and every agent running there ends", Why: it.Param(HandParamWhy)})
		case it.Param(ParamReach) != "":
			p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: ReachWords(it.Param(ParamReach)), What: strings.TrimSuffix(it.Title, " (every space)"), Why: it.Param("why")})
		case it.Kind == KindPermission:
			what, looser := s.permissionGain(it)
			if !looser {
				continue
			}
			where := "every space"
			if sp, ok := s.Space(ID(it.Param("space"))); ok && it.Param("where") != "everywhere" {
				where = sp.Name
			}
			p.Loose = append(p.Loose, PinLine{Item: it.ID, Where: where, What: what, Why: it.Param("why")})
			g := gets("Agents in "+where, false)
			g.Gains = append(g.Gains, what)
		}
	}
	if newSpaces > 0 {
		news := GetsLine{Head: count(newSpaces, "new space", "new spaces")}
		switch {
		case newLoose == 1:
			news.Note = "1 loosens"
		case newLoose > 1:
			news.Note = strconv.Itoa(newLoose) + " loosen"
		}
		p.Gets = append(p.Gets, news)
	}
	for _, g := range places {
		if len(g.Gains) > 0 || len(g.Losses) > 0 || g.Note != "" {
			p.Gets = append(p.Gets, g)
		}
	}
	if len(p.Loose) == 0 {
		var team []GetsLine
		for _, g := range p.Gets {
			if g.Note == teamNote {
				team = append(team, g)
			}
		}
		return ProposalPins{Gets: team}
	}
	return p
}

const teamNote = "for the team: teammates get it when they pull"

func (s *State) permissionGain(it ApprovalItem) (string, bool) {
	server := MCPServerWords(it.Param("server"))
	switch it.Param("use") {
	case "this_space":
		return "use " + server + " in every agent of the space", true
	case "only_for_a_task":
		return "use " + server + " for one task", true
	case "never_here":
		return "", false
	}
	rule, _ := ParseMCPRule(it.Param("rule"))
	if rule != MCPRuleRuns {
		return "", false
	}
	what, _, _ := permObject(PermSubject{Rule: rule, Server: it.Param("server"), Tool: it.Param("tool"), Group: MCPGroup(it.Param("group"))})
	return what(true), true
}

func (c SettingChange) Where() string {
	if c.ThisMac() {
		return "This Mac"
	}
	return c.SpaceName
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func SandboxOfRuns(runs string) (SandboxType, bool) {
	switch runs {
	case "on_your_mac":
		return SandboxNone, true
	case "mac_sandbox":
		return SandboxMac, true
	case "docker":
		return SandboxDocker, true
	case "private_vm":
		return SandboxVM, true
	}
	return "", false
}

func RunsWord(t SandboxType) string {
	switch t {
	case SandboxMac:
		return "mac_sandbox"
	case SandboxDocker:
		return "docker"
	case SandboxVM:
		return "private_vm"
	}
	return "on_your_mac"
}

const ChangeOutHistory = "settings_change"

const ProposalUndoFor = CardDoneFor

type UndoProposal struct {
	CardID ID
	At     time.Time
}

type MarkSecretPasted struct {
	CardID, ItemID ID
	Pasted         bool
}

const SecretWaits = "waits for the secret's value: paste it on the card"

func (UndoProposal) isCommand()     {}
func (MarkSecretPasted) isCommand() {}

func (c ApprovalCard) ProposalUndoable(now time.Time) bool {
	if c.State != CardDone || c.Undone || c.Until.IsZero() || !now.Before(c.Until) || !c.ProposalUndoes() {
		return false
	}
	return len(c.proposalChanges()) > 0 && slices.IndexFunc(c.Items, func(it ApprovalItem) bool {
		return !it.Off && (it.Result != ResultDone || it.Out[ChangeOutHistory] == "")
	}) < 0
}

func (c ApprovalCard) ProposalUndoes() bool {
	ticked := false
	for _, it := range c.Items {
		if it.Off {
			continue
		}
		if it.Kind != KindChangeSetting {
			return false
		}
		ticked = true
	}
	return ticked
}

func (c ApprovalCard) proposalChanges() []ID {
	var out []ID
	for _, it := range c.Items {
		if id := it.Out[ChangeOutHistory]; id != "" && it.Result == ResultDone {
			out = append(out, ID(id))
		}
	}
	return out
}

func (a *applier) applyProposal(cmd Command) error {
	switch c := cmd.(type) {
	case UndoProposal:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if !card.ProposalUndoable(c.At) {
			return ValidationError{"the proposal can't be taken back from the card any more: History has each change, with Undo This"}
		}
		for _, id := range card.proposalChanges() {
			if err := a.applySettingsHistory(UndoSettingsChange{ID: id}); err != nil {
				return err
			}
		}
		card.Undone = true
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case MarkSecretPasted:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		if it.Param(ChangeParamSecret) != "true" {
			return ValidationError{"the row is no secret"}
		}
		problem := SecretWaits
		if c.Pasted {
			problem = ""
		}
		if it.Problem == problem {
			return nil
		}
		it.Problem = problem
		a.emit(ApprovalsChanged{card.ID})
		return nil
	}
	return ErrUnknownCommand
}
