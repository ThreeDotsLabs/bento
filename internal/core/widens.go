package core

import (
	"slices"
	"strings"
)

func (s *State) CardWidens(c ApprovalCard) bool {
	return slices.ContainsFunc(c.Items, func(it ApprovalItem) bool {
		return !it.Off && s.RowWidens(it)
	})
}

func (s *State) RowWidens(it ApprovalItem) bool {
	return s.itemLoosens(it) || it.Param(ParamAskedBy) != ""
}

func (s *State) itemLoosens(it ApprovalItem) bool {
	switch {
	case it.Kind == KindChangeSetting:
		ch, _ := SettingChangeOf(it)
		return ch.Reach == ReachOutside || ch.Reach == ReachEvery || ch.Looser()
	case ProposesSpace(it):
		if it.Param(UseParamRuns) == "on_your_mac" {
			return true
		}
		return slices.ContainsFunc(NewSpaceSettings(it), SettingChange.WidensNewSpace)
	case it.Param(ParamReach) != "":
		return true
	case it.Param(ParamLooserThan) != "":
		return true
	case IsCommand(it):
		return true
	case it.Kind == KindRemoveRemEnvServer:
		return true
	case it.Kind == KindPermission:
		_, looser := s.permissionGain(it)
		return looser
	}
	return false
}

func ReadWidens(r GitHubRead) bool {
	if r.Across() {
		return r.ReachesPrivate()
	}
	return r.Target != "" && !strings.EqualFold(r.Repo, r.Target)
}

func MCPAskWidens(x MCPAsk) bool { return readsTerminal(x.Server, x.Tool) }

func (s *State) waitWidens(ag *Agent, kind WaitKind, card *ApprovalCard) bool {
	switch kind {
	case WaitCard:
		return card != nil && s.CardWidens(*card)
	case WaitRead:
		return slices.ContainsFunc(s.MCP.GitHubReads, func(r GitHubRead) bool { return r.Caller == ag.PaneID && ReadWidens(r) })
	case WaitPermission:
		x, ok := s.mcpAskOf(ag.PaneID)
		return ok && MCPAskWidens(x)
	case WaitStart:
		return true
	}
	return false
}
