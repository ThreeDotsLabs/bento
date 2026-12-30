package core

const AgentPickRanThere AgentPickWhy = AgentPickLone + 1

func (s *State) ProjectAgent(ran AgentKind) AgentPick {
	if !s.AgentsFoundKnown {
		if w := s.Settings.NewSpaceAgent; w != "" {
			return AgentPick{Word: w, Why: AgentPickChosen}
		}
		return AgentPick{Why: AgentPickLooking}
	}
	var installed []string
	for _, f := range s.AgentsFound {
		if f.Installed() {
			installed = append(installed, f.Word)
		}
	}
	if len(installed) == 1 {
		return AgentPick{Word: installed[0], Why: AgentPickLone}
	}
	if ran != "" {
		if f, _ := s.FoundAgentOf(string(ran)); f.Installed() {
			return AgentPick{Word: string(ran), Why: AgentPickRanThere}
		}
	}
	return s.NewSpaceAgentNow()
}

func (s *State) AgentForNone(signedIn func(word string) bool) AgentPick {
	usual := AgentKindOf("").Name()
	if f, known := s.FoundAgentOf(usual); !known || f.Installed() && signedIn(usual) {
		return AgentPick{}
	}
	first := ""
	for _, word := range s.InstalledBuiltIns() {
		if signedIn(word) {
			return AgentPick{Word: word, Why: AgentPickNone}
		}
		if first == "" || word == usual {
			first = word
		}
	}
	if first == "" || first == usual {
		return AgentPick{}
	}
	return AgentPick{Word: first, Why: AgentPickNone}
}

func (s *State) InstalledBuiltIns() []string {
	var out []string
	for _, k := range BuiltInAgents {
		if f, _ := s.FoundAgentOf(string(k)); f.Installed() {
			out = append(out, f.Word)
		}
	}
	return out
}
