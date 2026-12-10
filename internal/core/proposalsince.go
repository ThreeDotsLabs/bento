package core

const FactChangedSince FactKind = "changed_since"

const ProposalChangedSince = "A row changed since the proposal"

func (i ApprovalItem) ChangedSince() (string, bool) {
	for _, f := range i.Facts {
		if f.Kind == FactChangedSince {
			return f.Text, true
		}
	}
	return "", false
}

func changedBy(ch SettingsChange) string {
	switch ch.By {
	case SetByHand:
		return "you, in Settings"
	case SetByTyping:
		return "you, typed"
	case SetByConcierge, SetByConciergeAtOnce:
		return "the Concierge"
	case SetByAgent:
		if ch.Agent != "" {
			return ch.Agent
		}
		return "an agent"
	case SetByTeam:
		return "a teammate's pull"
	case SetByItself:
		return "the tool itself, a newer release"
	case SetByUndo:
		return "Undo This"
	case SetByUpdate:
		return "bento's update"
	case SetByYouInProposal:
		return "you, in the Concierge's proposal"
	}
	return "someone"
}

func (a *applier) markChangedSince(changes []SettingsChange) {
	for ci := range a.s.Approvals {
		card := &a.s.Approvals[ci]
		if !card.Open() || !card.Configures() {
			continue
		}
		marked := false
		for ii := range card.Items {
			it := &card.Items[ii]
			ch, ok := SettingChangeOf(*it)
			if !ok {
				continue
			}
			for _, c := range changes {
				if c.Kind == ChangeOfSpace || c.SpaceID != ch.SpaceID || c.Key != ch.Key {
					continue
				}
				now := c.AfterLabel
				if now == "" {
					now = c.After
				}
				if now == "" {
					now = "not set"
				}
				fact := RowFact{Kind: FactChangedSince, Text: now + " (" + changedBy(c) + ")", Warn: true}
				facts := make([]RowFact, 0, len(it.Facts)+1)
				for _, f := range it.Facts {
					if f.Kind != FactChangedSince {
						facts = append(facts, f)
					}
				}
				it.Facts = append(facts, fact)
				marked = true
			}
		}
		if marked {
			card.Stale = ProposalChangedSince
			a.emit(ApprovalsChanged{card.ID})
		}
	}
}
