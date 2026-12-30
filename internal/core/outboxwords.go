package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const AskTrustFolder = "whether you trust this folder"

type OutboxAt struct {
	Now   time.Time
	NoWay bool
	Ended bool
}

type OutboxSaid struct {
	Text, Note  string
	Kept, Waits int
	Count       string
	Rest        string
}

func (s *State) OutboxSays(ag *Agent, at OutboxAt) OutboxSaid {
	kept, _ := ag.kept()
	rest := ag.waiting()
	said := OutboxSaid{Kept: len(kept), Waits: len(rest), Rest: s.restWord(ag, at)}
	said.Count = said.count()
	name := AgentKindOfName(ag.Name).Name()
	waits, note := "", ""
	if len(rest) > 0 {
		waits, note = s.waitsFor(ag, rest, at)
	}
	v, refused := s.RefusedTurn(ag)
	switch {
	case ag.StartAsks != "" && !ag.Exited:
		said.Text = "Answer " + Possessive(name) + " question below."
		if returnQuits(ag) {
			said.Text = "Choose Yes. " + ReturnKey() + " alone picks No and quits " + name + "."
			if len(rest) > 0 {
				note = name + " gets " + itemsWords(rest) + " after."
			}
		} else if len(rest) > 0 {
			said.Text, note = name+" gets "+itemsWords(rest)+" once you answer it below.", ""
		}
		said.Note = sentences(isKept(kept), note)
	case refused:
		said.Text, said.Note = v.Says, sentences(s.RefusedKeepsWords(ag), waits)
	case len(kept) > 0:
		said.Text, said.Note = s.KeptSays(ag), sentences(waits, note)
	default:
		said.Text, said.Note = waits, note
	}
	return said
}

type itemWait int

const (
	waitsTurn itemWait = iota
	waitsTaken
	waitsKept
	waitsNoWay
	waitsEnded
	waitsOther
	waitsStartAsks
	waitsHeld
	waitsStart
	waitsUnsent
	waitsStopped
	waitsNothing
	waitsRead
	waitsAsk
)

func (s *State) waitOf(ag *Agent, it OutboxItem, at OutboxAt) (w itemWait, why string) {
	why = s.SendNowWaits(ag, it.ID, at.Now)
	_, gone := s.AgentGone(ag)
	switch {
	case it.WaitsForWord():
		return waitsTaken, why
	case it.Kept():
		return waitsKept, why
	case at.NoWay:
		return waitsNoWay, why
	case at.Ended && why == "", gone, ag.Exited:
		return waitsEnded, why
	case why != "" && !ag.Held():
		return waitsOther, why
	case ag.StartAsks != "":
		return waitsStartAsks, why
	case ag.Held():
		return waitsHeld, why
	case !ag.Ready:
		return waitsStart, why
	case ag.Unsent:
		return waitsUnsent, why
	case ag.OutboxHeld:
		return waitsStopped, why
	case it.Goes:
		return waitsNothing, why
	case s.AskReads(ag) == "":
		return waitsTurn, why
	case it.Reading:
		return waitsRead, why
	}
	return waitsAsk, why
}

func (s *State) OutboxItemSays(ag *Agent, it OutboxItem, at OutboxAt) string {
	name := AgentKindOfName(ag.Name)
	switch w, why := s.waitOf(ag, it, at); w {
	case waitsTaken:
		return "typed, not taken yet"
	case waitsKept:
		if why == SignInFirst {
			return "kept until you send it · " + why
		}
		return "kept until you send it"
	case waitsNoWay:
		return TakesNoPromptWords(name.Name())
	case waitsEnded:
		return name.Display() + " doesn't run"
	case waitsOther:
		return why
	case waitsStartAsks:
		return "sends once you answer its question"
	case waitsHeld:
		return "held · " + heldDoing(ag)
	case waitsStart:
		return "sends when it has started"
	case waitsUnsent:
		return "held while you type in its input"
	case waitsStopped:
		return "held: you stopped its turn"
	case waitsNothing:
		return "goes in now"
	case waitsRead:
		return "sends once " + s.AskReads(ag)
	case waitsAsk:
		return "sends after the ask to ship"
	}
	return afterTurn
}

func (s *State) AskSentence(ag *Agent, at OutboxAt) string {
	i := slices.IndexFunc(ag.Outbox, func(it OutboxItem) bool { return it.Ship })
	if i < 0 {
		return "It isn't typed yet."
	}
	who := ag.Name
	switch w, why := s.waitOf(ag, ag.Outbox[i], at); w {
	case waitsTaken:
		return who + " hasn't taken it yet."
	case waitsKept:
		return "It is kept until you send it."
	case waitsNoWay:
		return TakesNoPromptWords(who) + "."
	case waitsEnded:
		if gone, ok := s.AgentGone(ag); ok {
			return gone.Head + "."
		}
		return who + " exited."
	case waitsOther:
		return why + "."
	case waitsStartAsks, waitsHeld:
		return AsksFirstWords(who)
	case waitsStart:
		return who + " gets it when it has started."
	case waitsUnsent:
		return "It waits while you type in " + Possessive(who) + " input."
	case waitsStopped:
		return "It waits: you stopped " + Possessive(who) + " turn."
	case waitsNothing:
		return "It goes in now."
	case waitsRead:
		return who + " gets it once " + s.AskReads(ag) + "."
	}
	return who + " gets it when its turn ends."
}

func AsksFirstWords(who string) string { return who + " asks you something first, in its tab." }

const KeptToldWords = " (kept: only the user sends it)"

const afterTurn = "sends when its turn ends"

func (s *State) AskSays(ag *Agent, at OutboxAt) string {
	i := slices.IndexFunc(ag.Outbox, func(it OutboxItem) bool { return it.Ship })
	if i < 0 {
		return ""
	}
	return s.OutboxItemSays(ag, ag.Outbox[i], at)
}

func (s *State) OutboxToldWords(ag *Agent, it OutboxItem) string {
	if it.Kept() {
		return KeptToldWords
	}
	if !it.Ship {
		return ""
	}
	says := s.OutboxItemSays(ag, it, OutboxAt{})
	if says == afterTurn {
		return ""
	}
	return " (" + strings.NewReplacer("you type", "the user types", "you stopped", "the user stopped", "you answer", "the user answers").Replace(says) + ")"
}

func (s *State) takesPrompt(ag *Agent) bool {
	p := s.pane(ag.PaneID)
	if p == nil || p.stoppedStart() || !ag.Ready || ag.Status == Interrupted || !ag.atPrompt() || ag.Unsent || ag.OutboxHeld {
		return false
	}
	if _, refused := s.RefusedTurn(ag); refused {
		return false
	}
	return s.SendNowWaits(ag, "", time.Time{}) == ""
}

const (
	OutboxMoveBack = "Move Back"
	OutboxRemove   = "Remove"
)

func (it *OutboxItem) RemoveLabel() string {
	if it.isTask() || len(it.ThreadIDs) > 0 {
		return OutboxMoveBack
	}
	return OutboxRemove
}

func OutboxRemoveSays(items []OutboxItem) string {
	task, comment, others := false, false, false
	for _, it := range items {
		switch {
		case it.isTask():
			task = true
		case len(it.ThreadIDs) > 0:
			comment = true
		case !it.Ship && !it.ownLine():
			others = true
		}
	}
	var back, says []string
	if task {
		back = append(back, "a task back in New Worktree")
	}
	if comment {
		back = append(back, "comments back in the batch")
	}
	if len(back) > 0 {
		says = append(says, OutboxMoveBack+" puts "+joinAnd(back)+".")
	}
	if others {
		says = append(says, OutboxRemove+" has an Undo.")
	}
	return strings.Join(says, " ")
}

func returnQuits(ag *Agent) bool {
	f, _ := FactsOf(AgentKindOfName(ag.Name))
	return ag.StartAsks == AskTrustFolder && f.TrustPicksNo
}

func (ag *Agent) waiting() []OutboxItem {
	return slices.DeleteFunc(slices.Clone(ag.Outbox), func(it OutboxItem) bool { return it.Kept() })
}

func (said OutboxSaid) count() string {
	var parts []string
	if said.Kept > 0 {
		parts = append(parts, fmt.Sprintf("%d kept", said.Kept))
	}
	if said.Waits > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", said.Waits, said.Rest))
	}
	return strings.Join(parts, " · ")
}

func (s *State) restWord(ag *Agent, at OutboxAt) string {
	p := s.pane(ag.PaneID)
	switch {
	case at.NoWay, at.Ended, ag.Exited, p != nil && p.stoppedStart():
		return "not typed"
	case ag.Held():
		return "held"
	case s.AskReads(ag) != "":
		return "waiting for a read"
	}
	return "queued"
}

func (p *Pane) stoppedStart() bool {
	return p.DidntStart() || p.Sandbox.Phase == PhaseBlocked || p.JoinedFrom != "" && p.StartErrorAttach
}

func sentences(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), " ")
}

func isKept(kept []OutboxItem) string {
	switch len(kept) {
	case 0:
		return ""
	case 1:
		return upperFirst(itemsWords(kept)) + " is kept."
	}
	return upperFirst(itemsWords(kept)) + " are kept."
}

func sendAgain(kept []OutboxItem) string {
	if len(kept) > 1 {
		return "Send them again"
	}
	return "Send it again"
}

func (s *State) StoppedStartSays(ag *Agent) string {
	name := AgentKindOfName(ag.Name).Name()
	kept, _ := ag.kept()
	v, refused := s.RefusedTurn(ag)
	switch until := v.Until(); {
	case len(kept) == 0:
		return "bento has your task. It goes in once " + name + " runs."
	case !refused:
		return isKept(kept) + " " + sendAgain(kept) + " once " + name + " runs."
	case until == "":
		return v.Says + " " + isKept(kept) + " " + sendAgain(kept) + "."
	default:
		return v.Says + " " + isKept(kept) + " " + sendAgain(kept) + " " + until + "."
	}
}

func heldDoing(ag *Agent) string {
	if ag.Status == Blocked || ag.Activity == "" {
		return "Permission prompt · will wait"
	}
	return ag.Activity + " · will wait"
}

func (s *State) waitsFor(ag *Agent, rest []OutboxItem, at OutboxAt) (text, note string) {
	n, kind := len(rest), AgentKindOfName(ag.Name)
	name, what := kind.Name(), itemsWords(rest)
	one, many := OutboxNoun(rest)
	wait := func(words string) string { return pluralWord(n, one+" waits", many+" wait") + " for " + words }
	some := pluralWord(n, one, many)
	them := "them"
	if n == 1 {
		them = "it"
	}
	p := s.pane(ag.PaneID)
	if p == nil {
		return wait("its turn"), ""
	}
	if f, away := s.PaneNotReached(*p); away {
		return wait(s.PlaceIn(f.RemEnv).Name), ""
	}
	switch {
	case at.NoWay:
		return some + " not typed", ""
	case p.JoinedFrom != "" && p.StartErrorAttach:
		return some + " not typed: " + p.StartError, ""
	case p.StartErrorAttach || p.Sandbox.Unattached && p.stoppedStart():
		return some + " not typed: " + name + " isn't attached · Try Again types " + them, ""
	case p.stoppedStart():
		return some + " not typed: " + name + " didn't start · Try Again types " + them, ""
	case ag.QuitFirst():
		return QuitFirstWords(ag) + ".", AgainLabel(*p) + " starts it with the same words."
	case ag.Exited || at.Ended:
		return some + " not typed: " + name + " exited", ""
	}
	if st, held := s.heldStart(ag.PaneID); held {
		in := "they go in after"
		if n == 1 {
			in = "it goes in after"
		}
		return wait(st.For) + " · " + in, ""
	}
	typed := slices.IndexFunc(rest, func(it OutboxItem) bool { return it.WaitsForWord() })
	if !ag.Ready || ag.Status == Interrupted {
		if s.SendNowWaits(ag, "", at.Now) == "" {
			note = "Send Now types it into whatever shows below, so look first."
		}
		switch {
		case s.TaskHeld(ag) && typed >= 0:
			return "bento typed " + what + ", but " + name + " hasn't taken " + them + ". It may be asking you something: answer it here.", note
		case s.TaskHeld(ag):
			return name + " hasn't taken " + what + " yet. It may be asking you something: answer it here.", note
		case typed == 0:
			return sentWords(name, rest), note
		case ag.Silent(at.Now):
			return name + " has shown nothing for over 30 s. It gets " + what + " when it is ready.", note
		}
		return name + " gets " + what + " when it is ready. If it asks something first, answer it here.", note
	}
	switch {
	case typed == 0:
		return sentWords(name, rest), ""
	case ag.Held():
		return some + " held · " + heldDoing(ag), ""
	case ag.Unsent:
		return some + " held while you type in its input · Send Now types it into your line", ""
	case ag.OutboxHeld:
		return some + " held: you stopped its turn · after your next prompt's turn, or Send Now", ""
	}
	if slices.ContainsFunc(rest, func(it OutboxItem) bool { return it.Goes }) {
		if n == 1 {
			return some + " goes in now", ""
		}
		return "1 of " + some + " goes in now", ""
	}
	if read := s.AskReads(ag); read != "" {
		return pluralWord(n, one+" waits", many+" wait") + " until " + read, ""
	}
	return wait("this turn to end"), ""
}

func sentWords(name string, rest []OutboxItem) string {
	them := "them"
	if len(rest) == 1 {
		them = "it"
	}
	return "You sent " + name + " " + itemsWords(rest) + ". " + name + " hasn't taken " + them + " yet."
}

func (a *applier) messageRemoved(ag *Agent, it OutboxItem, at int) {
	one, _ := OutboxNoun([]OutboxItem{it})
	first, _, _ := strings.Cut(strings.TrimSpace(it.Text), "\n")
	a.s.Notices = append(a.s.Notices, Notice{
		ID: a.s.newID("notice"), WorktreeID: ag.WorktreeID, Info: true,
		Title: upperFirst(one) + " removed", Body: first, Until: a.now.Add(ThreadUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreOutboxItem{AgentID: ag.ID, Item: it, At: at}}},
	})
	a.emit(NoticesChanged{})
}
