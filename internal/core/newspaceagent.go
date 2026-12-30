package core

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const NewSpaceAgentKey = "new_space.agent"

const NewSpaceAgentLabel = "Agent for New Spaces"

type AgentPickWhy int

const (
	AgentPickNone AgentPickWhy = iota
	AgentPickLooking
	AgentPickChosen
	AgentPickLone
)

type AgentPick struct {
	Word string
	Why  AgentPickWhy
}

func (p AgentPick) Known() bool { return p.Word != "" }

const LoneWords = "the only agent on this Mac"

func (s *State) NewSpaceAgentOf(found []FoundAgent, known bool) AgentPick {
	if w := strings.TrimSpace(s.Settings.NewSpaceAgent); w != "" {
		return AgentPick{Word: w, Why: AgentPickChosen}
	}
	if !known {
		return AgentPick{Why: AgentPickLooking}
	}
	lone := ""
	for _, f := range found {
		if !f.Installed() {
			continue
		}
		if lone != "" {
			return AgentPick{Why: AgentPickNone}
		}
		lone = f.Word
	}
	if lone == "" {
		return AgentPick{Why: AgentPickNone}
	}
	return AgentPick{Word: lone, Why: AgentPickLone}
}

func (s *State) NewSpaceAgentNow() AgentPick {
	return s.NewSpaceAgentOf(s.AgentsFound, s.AgentsFoundKnown)
}

func (s *State) AgentWordKind(word string) AgentKind {
	return s.AgentTypeOf(word)
}

func (s *State) AgentWordName(word string) string {
	for _, c := range s.AgentCandidates() {
		if c.Word == word {
			return c.Name
		}
	}
	if word == "" {
		return ""
	}
	return s.AgentTypeName(AgentKindOf(word))
}

func AgentInstallLine(word string) string {
	if r := rowOf(AgentKind(word)); r != nil {
		return r.InstallLine
	}
	return ""
}

func AgentNeeds(word string) string {
	if r := rowOf(AgentKind(word)); r != nil {
		return r.Needs
	}
	return ""
}

const NotOnThisMac = "not on this Mac"

const NotOnThisMacSentence = "Not on this Mac."

func (s *State) MissingAgents() []string {
	if !s.AgentsFoundKnown {
		return nil
	}
	var out []string
	for _, f := range s.AgentsFound {
		if !f.Installed() {
			out = append(out, s.AgentWordName(f.Word))
		}
	}
	return out
}

func (s *State) CodexDropsTools(word string) string {
	st := s.Settings.Concierge
	if !st.ConciergeFollows() || len(st.Tools) == 0 {
		return ""
	}
	kind := s.AgentWordKind(word)
	if f, _ := FactsOf(kind); !f.ConciergeDropsTools {
		return ""
	}
	return "The Concierge follows it, and " + kind.Display() + " can't take the extra tools set in Settings › Concierge (" + strings.Join(st.Tools, ", ") + "). It runs without them."
}

func (s *State) FoundAgentOf(word string) (FoundAgent, bool) {
	for _, f := range s.AgentsFound {
		if f.Word == word {
			return f, s.AgentsFoundKnown
		}
	}
	return FoundAgent{Word: word, Name: s.AgentWordName(word)}, s.AgentsFoundKnown
}

func (c ConciergeSettings) ConciergeFollows() bool {
	return c.Provider == "" && strings.TrimSpace(c.Command) == ""
}

func (s *State) ConciergeRuns() (ConciergeSettings, bool) {
	return s.ConciergeRunsWith(s.Settings.Concierge)
}

func (s *State) ConciergeRunsWith(st ConciergeSettings) (ConciergeSettings, bool) {
	if !st.ConciergeFollows() {
		return st, true
	}
	pick := s.NewSpaceAgentNow()
	if !pick.Known() {
		return st, false
	}
	kind := s.AgentWordKind(pick.Word)
	if !kind.RunsConcierge() {
		return st, false
	}
	st.Provider = kind
	return st, true
}

func (k AgentKind) RunsConcierge() bool {
	f, _ := FactsOf(k)
	return f.RunsConcierge
}

func (k AgentKind) ConciergeReadsThroughBento() bool {
	f, _ := FactsOf(k)
	return f.ConciergeReadsThroughBento
}

func (k AgentKind) ConciergeTakesTools() bool {
	f, builtIn := FactsOf(k)
	return builtIn && f.RunsConcierge && !f.ConciergeDropsTools
}

func (s *State) ConciergeKind() AgentKind {
	st, ok := s.ConciergeRuns()
	if !ok {
		return ""
	}
	return st.AgentKind()
}

func (s *State) ConciergeProduct() string {
	st, ok := s.ConciergeRuns()
	if !ok {
		return ""
	}
	if w := ConciergeProgram(st); w != st.AgentKind().Name() {
		for _, t := range s.Settings.AgentTypes {
			if t.Command == w && t.Name != "" {
				return t.Name
			}
		}
	}
	return st.AgentKind().Display()
}

func ConciergeProgram(st ConciergeSettings) string {
	if f := strings.Fields(st.Command); len(f) > 0 {
		return filepath.Base(strings.Trim(f[0], `"'`))
	}
	return st.AgentKind().Name()
}

func (s *State) ConciergeKindOr() AgentKind {
	if k := s.ConciergeKind(); k != "" {
		return k
	}
	return AgentClaude
}

type SetNewSpaceAgent struct{ Word string }

func (SetNewSpaceAgent) isCommand() {}

type UsedAgent struct{ Word string }

func (UsedAgent) isCommand() {}

type AgentLearned struct{ Word string }

func (AgentLearned) isEvent() {}

type SetAgentsFound struct{ Found []FoundAgent }

func (SetAgentsFound) isCommand() {}

type RecordNewSpaceAgentMigrated struct{ At time.Time }

func (RecordNewSpaceAgentMigrated) isCommand() {}

const NewSpaceAgentMigratedWhy = "the agent the Concierge ran"

func (s *State) MigrateNewSpaceAgent() {
	if s.Settings.NewSpaceAgentMigrated {
		return
	}
	s.Settings.NewSpaceAgentMigrated = true
	if strings.TrimSpace(s.Settings.NewSpaceAgent) != "" || len(s.Spaces) == 0 {
		return
	}
	s.Settings.NewSpaceAgent = s.Settings.Concierge.AgentKind().Name()
	s.newSpaceAgentMoved = true
}

func (a *applier) applyNewSpaceAgent(cmd Command) error {
	switch c := cmd.(type) {
	case SetNewSpaceAgent:
		w := strings.TrimSpace(c.Word)
		if w == a.s.Settings.NewSpaceAgent {
			return nil
		}
		if w == "" {
			return ValidationError{"pick an agent: " + strings.Join(a.s.agentWords(), ", ")}
		}
		if !slices.Contains(a.s.agentWords(), w) {
			return ValidationError{w + " isn't a known agent (" + strings.Join(a.s.agentWords(), ", ") + "); add your own in Settings › Accounts › Agent Types…"}
		}
		before := a.s.ConciergeKind()
		was := a.s.Settings.NewSpaceAgent
		a.s.Settings.NewSpaceAgent = w
		if err := a.conciergeKindMoves(before); err != nil {
			a.s.Settings.NewSpaceAgent = was
			return err
		}
		a.emit(SettingsChanged{})
		return nil
	case UsedAgent:
		return a.usedAgent(c.Word)
	case SetRanFolders:
		a.s.RanFolders, a.s.RanFoldersKnown = slices.Clone(c.Folders), true
		a.emit(SettingsChanged{})
		return nil
	case SetAgentsFound:
		before := a.s.ConciergeKind()
		a.s.AgentsFound, a.s.AgentsFoundKnown = slices.Clone(c.Found), true
		a.followConciergeKind(before)
		a.emit(SettingsChanged{})
		return nil
	case RecordNewSpaceAgentMigrated:
		if !a.s.newSpaceAgentMoved {
			return nil
		}
		a.s.newSpaceAgentMoved = false
		w := a.s.Settings.NewSpaceAgent
		return a.apply(RecordSettingsChanges{Changes: []SettingsChange{{At: c.At, Kind: ChangeOfSetting, Key: NewSpaceAgentKey, Label: NewSpaceAgentLabel,
			After: w, AfterLabel: a.s.AgentWordName(w), By: SetByUpdate, Why: NewSpaceAgentMigratedWhy}}})
	}
	return nil
}

func (a *applier) usedAgent(word string) error {
	st := &a.s.Settings
	if strings.TrimSpace(st.NewSpaceAgent) != "" || !slices.Contains(a.s.agentWords(), word) {
		return nil
	}
	if here, known := a.s.FoundAgentOf(word); !known || !here.Installed() {
		return nil
	}
	before := a.s.ConciergeKind()
	st.NewSpaceAgent = word
	if err := a.conciergeKindMoves(before); err != nil {
		st.NewSpaceAgent = ""
		return nil
	}
	a.emit(SettingsChanged{})
	a.emit(AgentLearned{Word: word})
	name := a.s.AgentWordName(word)
	return a.apply(RecordSettingsChanges{Changes: []SettingsChange{{At: a.now, Kind: ChangeOfSetting, Key: NewSpaceAgentKey, Label: NewSpaceAgentLabel,
		After: word, AfterLabel: name, By: SetByYou, On: "by starting a task in " + name}}})
}

func (s *State) agentWords() []string {
	var out []string
	for _, c := range s.AgentCandidates() {
		if c.Word != "" {
			out = append(out, c.Word)
		}
	}
	return out
}

func (a *applier) conciergeKindMoves(before AgentKind) error {
	after := a.s.ConciergeKind()
	if after == before || before == "" || after == "" {
		a.followConciergeKind(before)
		return nil
	}
	if err := a.conciergeKindChangeRefused(); err != nil {
		return err
	}
	a.followConciergeKind(before)
	return nil
}

func (a *applier) conciergeKindChangeRefused() error {
	if a.s.Concierge.Unsent {
		return ValidationError{"send or clear the Concierge's unsent message before changing its agent type"}
	}
	if a.s.Concierge.Working {
		return ValidationError{"wait for the Concierge's turn to end or stop it before changing its agent type"}
	}
	for _, card := range a.s.Approvals {
		if card.Caller == CallerConcierge && (card.Open() || card.Running()) {
			return ValidationError{"finish or withdraw the Concierge's approval card before changing its agent type"}
		}
	}
	return nil
}

func (a *applier) followConciergeKind(before AgentKind) {
	after := a.s.ConciergeKind()
	if after == before || before == "" || after == "" {
		return
	}
	chat := &a.s.Concierge
	if chat.Conversations == nil {
		chat.Conversations = map[AgentKind]ConciergeConversation{}
	}
	chat.Conversations[before] = ConciergeConversation{SessionID: chat.SessionID, Prompted: chat.Prompted, AccountRan: chat.AccountRan, Outbox: chat.Outbox, AtOnce: chat.AtOnce}
	next := chat.Conversations[after]
	chat.SessionID, chat.Prompted, chat.AccountRan, chat.Outbox, chat.AtOnce = next.SessionID, next.Prompted, next.AccountRan, next.Outbox, next.AtOnce
	chat.Unsent = false
	a.emit(ConciergeRestartRequested{})
}

func InstallWaits(name string) string { return "Wait for " + name + " to finish installing" }

func InstallingAgent(name string) string { return "Installing " + name + "…" }
