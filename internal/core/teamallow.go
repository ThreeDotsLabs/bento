package core

import (
	"slices"
	"strconv"
	"strings"
)

const (
	ChangeParamTeamAllow = "team_allow"
	ChangeParamTeamTitle = "team_title"
	ChangeParamTeamGroup = "team_group"
	ChangeParamTeamWrote = "team_wrote"
)

func TeamAllows(it ApprovalItem) bool {
	return it.Kind == KindChangeSetting && it.Param(ChangeParamTeamAllow) == "true"
}

const TeamAllowVerb = "Allow"

func TeamAllowLine(space string) string {
	return "These values, for every agent in " + space + ", until space.yml changes one."
}

func TeamAllowWrote(who string, n int) string {
	if n > 1 {
		return who + " may have written these " + strconv.Itoa(n) + " changes: they aren't committed, in the main checkout " + who + " works in"
	}
	return who + " may have written this change: it isn't committed, in the main checkout " + who + " works in"
}

func teamAllowClause(it ApprovalItem) clause {
	space := it.Param(ChangeParamSpaceName)
	head := space + "'s space.yml "
	wide := "you to allow what " + space + "'s space.yml sets"
	if rest, ok := strings.CutPrefix(it.Param(ChangeParamTeamTitle), head); ok && rest != "" {
		wide += ": it " + rest
	}
	return clause{verb: "allow", single: wide, n: 1, wide: wide}
}

func (c ApprovalCard) TeamAllowSpaces() []string {
	var out []string
	for _, it := range c.Items {
		if it.Off || !TeamAllows(it) {
			continue
		}
		if n := it.Param(ChangeParamSpaceName); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (c ApprovalCard) RowsTick() bool {
	if len(c.Items) < 2 {
		return c.OnlyAllowsEdits()
	}
	for _, it := range c.Items {
		if !TeamAllows(it) {
			return true
		}
	}
	return false
}

func (c ApprovalCard) TrustsOnly() (string, bool) {
	if c.Ticked() != 1 {
		return "", false
	}
	for _, it := range c.Items {
		if it.Off {
			continue
		}
		ch, ok := SettingChangeOf(it)
		if ok && ch.Key == RepoTrustKey && ch.Value == RepoTrustTrusted && ch.SpaceName != "" {
			return ch.SpaceName, true
		}
	}
	return "", false
}
