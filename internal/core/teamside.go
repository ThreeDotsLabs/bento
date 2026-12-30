package core

import (
	"slices"
	"strings"
)

type SwitchCardSide struct {
	CardID ID
	Items  []ID
	Side   ChangeSide
}

type AddTeamCommit struct {
	CardID ID
	Item   ApprovalItem
}

type TeamCommitWanted struct {
	CardID ID
	Spaces []ID
}

func (SwitchCardSide) isCommand() {}
func (AddTeamCommit) isCommand()  {}

func (TeamCommitWanted) isEvent() {}

func (a *applier) applyTeamSide(cmd Command) error {
	switch c := cmd.(type) {
	case SwitchCardSide:
		return a.switchCardSide(c)
	case AddTeamCommit:
		return a.addTeamCommit(c)
	}
	return ErrUnknownCommand
}

func (a *applier) switchCardSide(c SwitchCardSide) error {
	card := a.s.card(c.CardID)
	switch {
	case card == nil:
		return NotFoundError{"approval card", c.CardID}
	case !card.Open():
		return ValidationError{"the card was already decided"}
	case c.Side != SideTeam && c.Side != SideYou:
		return ValidationError{"a card's settings go to the team's side or yours"}
	case len(c.Items) == 0:
		return ValidationError{"no setting to move"}
	}
	from := SideYou
	if c.Side == SideYou {
		from = SideTeam
	}
	rows := make([]int, 0, len(c.Items))
	for _, id := range c.Items {
		i := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == id })
		if i < 0 {
			return NotFoundError{"approval item", id}
		}
		it := card.Items[i]
		ch, ok := SettingChangeOf(it)
		name := cmpOr(ch.Label, it.Title)
		switch {
		case !ok:
			return ValidationError{name + " is no setting: it has no team side"}
		case ch.ThisMac() || ch.Side == SideMac:
			return ValidationError{name + " is kept on this Mac: it has no team side"}
		case ch.Side != from:
			return ValidationError{name + " is on that side already"}
		case ch.Secret && c.Side == SideTeam:
			return ValidationError{"a secret's value never goes into the team's file: " + name + " stays yours"}
		case slices.ContainsFunc(card.Items, func(o ApprovalItem) bool {
			och, ok := SettingChangeOf(o)
			return ok && o.ID != it.ID && och.SpaceID == ch.SpaceID && och.Key == ch.Key && och.Side == c.Side
		}):
			return ValidationError{name + " has a row on that side already: change it there"}
		}
		rows = append(rows, i)
	}
	var spaces []ID
	for _, i := range rows {
		it := &card.Items[i]
		if _, edited := it.Proposed[ChangeParamSide]; !edited {
			if it.Proposed == nil {
				it.Proposed = map[string]string{}
			}
			it.Proposed[ChangeParamSide] = it.Params[ChangeParamSide]
		}
		it.Params[ChangeParamSide] = string(c.Side)
		if it.Proposed[ChangeParamSide] == string(c.Side) {
			delete(it.Proposed, ChangeParamSide)
			if len(it.Proposed) == 0 {
				it.Proposed = nil
			}
		}
		if sp := ID(it.Params[ChangeParamSpace]); !slices.Contains(spaces, sp) {
			spaces = append(spaces, sp)
		}
	}
	var wanted []ID
	for _, sp := range spaces {
		commit := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.TeamCommit() && it.Step.Team.Space == sp })
		if c.Side == SideTeam {
			if commit < 0 {
				wanted = append(wanted, sp)
			}
			continue
		}
		if commit < 0 || teamRowsOf(*card, sp) > 0 {
			continue
		}
		if card.Items[commit].ByUser {
			card.Items = slices.Delete(card.Items, commit, commit+1)
			continue
		}
		card.Items[commit].Off = true
		card.Items[commit].OffWhy = "nothing of the card goes into the team's file now: every setting of " + cmpOr(card.Items[commit].Step.Team.SpaceName, "the space") + " on the card is yours"
	}
	teamCommitNeeds(card)
	card.Edited = slices.ContainsFunc(card.Items, ApprovalItem.Edited)
	a.emit(ApprovalsChanged{card.ID})
	for _, i := range rows {
		if i < len(card.Items) {
			a.emit(ApprovalItemEdited{card.ID, card.Items[i].ID})
		}
	}
	if len(wanted) > 0 {
		a.emit(TeamCommitWanted{CardID: card.ID, Spaces: wanted})
	}
	return nil
}

func (a *applier) addTeamCommit(c AddTeamCommit) error {
	card := a.s.card(c.CardID)
	switch {
	case card == nil:
		return NotFoundError{"approval card", c.CardID}
	case !card.Open():
		return ValidationError{"the card was already decided"}
	case !c.Item.TeamCommit():
		return ValidationError{"only the commit of a space's team file joins a card this way"}
	}
	sp := c.Item.Step.Team.Space
	if teamRowsOf(*card, sp) == 0 || slices.ContainsFunc(card.Items, func(it ApprovalItem) bool { return it.TeamCommit() && it.Step.Team.Space == sp }) {
		return nil
	}
	it := a.newItem(card, c.Item)
	it.ByUser = true
	at := len(card.Items)
	for i := len(card.Items) - 1; i >= 0; i-- {
		if card.Items[i].Kind == KindChangeSetting {
			at = i + 1
			break
		}
	}
	card.Items = slices.Insert(card.Items, at, it)
	teamCommitNeeds(card)
	card.Edited = true
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func teamRowsOf(card ApprovalCard, space ID) int {
	n := 0
	for _, it := range card.Items {
		if ch, ok := SettingChangeOf(it); ok && ch.Side == SideTeam && ch.SpaceID == space {
			n++
		}
	}
	return n
}

func teamCommitNeeds(card *ApprovalCard) {
	for i := range card.Items {
		it := &card.Items[i]
		if !it.TeamCommit() {
			continue
		}
		it.Needs = slices.DeleteFunc(slices.Clone(it.Needs), func(n RowNeed) bool {
			j := card.itemByRef(n.Ref)
			if j < 0 {
				return true
			}
			ch, ok := SettingChangeOf(card.Items[j])
			return ok && ch.Side != SideTeam
		})
	}
	stepNeeds(card.Items, nil)
	for i := range card.Items {
		it := &card.Items[i]
		if !it.TeamCommit() || !it.Off || teamRowsOf(*card, it.Step.Team.Space) == 0 {
			continue
		}
		ticked := true
		for _, n := range it.Needs {
			if j := card.itemByRef(n.Ref); j >= 0 && card.Items[j].Off {
				ticked = false
			}
		}
		if ticked {
			it.Off, it.OffWhy = false, ""
		}
	}
}

func TeamCommitMessage(card ApprovalCard, space ID) string {
	type verbed struct {
		verb  string
		names []string
	}
	var groups []verbed
	var clauses []clause
	for _, it := range card.Items {
		ch, ok := SettingChangeOf(it)
		if !ok || it.Off || ch.Side != SideTeam || ch.SpaceID != space {
			continue
		}
		cl := settingClause(ch)
		cl.where = ""
		clauses = append(clauses, cl)
		name := ch.Label
		for _, e := range entryNouns {
			if strings.HasPrefix(ch.Key, e.prefix) {
				name = strings.TrimPrefix(ch.Key, e.prefix)
			}
		}
		if i := slices.IndexFunc(groups, func(g verbed) bool { return g.verb == cl.verb }); i >= 0 {
			groups[i].names = append(groups[i].names, name)
			continue
		}
		groups = append(groups, verbed{verb: cl.verb, names: []string{name}})
	}
	if len(groups) == 0 {
		return "space: update " + TeamFile
	}
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, g.verb+" "+andList(g.names))
	}
	subject := "space: " + andList(parts)
	if len([]rune(subject)) > 72 {
		subject = "space: " + joinClauses(clauses, len(clauses), 0)
	}
	if why := card.Reason(); why != "" {
		return subject + "\n\n" + why
	}
	return subject
}
