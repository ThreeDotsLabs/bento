package core

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type Place struct {
	Name     string
	remEnv   ID
	revision uint64
	gone     bool
	noKeys   bool
}

func (s *State) WorktreePlace(wt Worktree) Place {
	return s.PlaceIn(wt.RemEnv)
}

func (s *State) PlaceIn(remEnv ID) Place {
	h, found := s.RemEnv(remEnv)
	switch {
	case found:
		return Place{Name: h.Name, remEnv: h.ID, revision: h.Revision, noKeys: h.NoKeys}
	case remEnv != "":
		return Place{Name: "its remote environment", remEnv: remEnv, gone: true}
	}
	return Place{Name: "this Mac"}
}

func (s *State) PlaceOfPane(paneID ID) (Place, bool) {
	_, wt, _ := s.tabOfPane(paneID)
	if wt == nil {
		return Place{}, false
	}
	return s.PlaceIn(wt.RemEnv), true
}

func (p Place) remote() bool { return p.remEnv != "" }

func (p Place) FoldersOnThisMac() bool { return !p.remote() }

func (p Place) ForwardsFrom(sandbox SandboxType, pane Pane) bool {
	if pane.Kind != PaneAgent && !pane.InSandbox {
		return false
	}
	if p.remote() {
		return true
	}
	if pane.SandboxPick != nil {
		sandbox = *pane.SandboxPick
	}
	return sandbox.Containers()
}

func (p Place) TypedClaudeShellInSandbox(sandboxOn bool) bool { return p.remote() || sandboxOn }

func (p Place) HasMacSandbox() bool { return !p.remote() }

func (p Place) LangServersInSandbox() bool { return p.remote() }

func (p Place) KeepsConversationsOnThisMac() bool { return !p.remote() }

func (p Place) StartsInLoginShell() bool { return !p.remote() }

func (p Place) SwapsAccountsMidTurn() bool { return !p.remote() }

func (p Place) PlansSignInHere() bool {
	return !p.remote() || p.revision >= RemEnvPlanSignInSince
}

func (p Place) PlanSignInOff() string {
	if p.PlansSignInHere() {
		return ""
	}
	return needsNewerServer("A Claude plan's sign-in", p.Name)
}

func (s *State) placeIDs() []ID {
	out := []ID{""}
	for _, h := range s.Settings.RemEnvs {
		out = append(out, h.ID)
	}
	return out
}

func (p Place) CopiesConversationsToThisMac() bool { return p.remote() }

func (p Place) TmpGoesWithEachStart() bool { return p.remote() }

func (p Place) OffersAMove() bool { return p.remote() }

func (p Place) StartIsItsServers() bool { return p.remote() }

func (p Place) ServerKeepsItsPrograms() bool { return p.remote() }

func (p Place) HoldsOpencodesOwnSignIn() bool { return !p.remote() }

func (p Place) RunsOnThisMacsCodexSignIn() bool { return !p.remote() }

func (p Place) CopiesOpencodesKeys() bool { return !p.remote() }

func (p Place) AgentsSpace(sp Space) Space {
	if p.remote() {
		sp.Sandbox.Type = SandboxDocker
	}
	return sp
}

func (p Place) SandboxIsAContainer() bool { return p.remote() }

func (p Place) ReachedThroughItsServer() bool { return p.remote() }

func (p Place) SandboxFixedWhy() string {
	if p.remote() {
		return "it runs in its container on " + p.Name
	}
	return ""
}

func (p Place) SleepWhy() string {
	if p.remote() {
		return "it runs on " + p.Name + ", where agents don't sleep in this build"
	}
	return ""
}

func (p Place) Trash() string {
	if p.remote() {
		return "the Trash on " + p.Name
	}
	return "the Trash"
}

func (p Place) GoneWhy() string {
	if p.gone {
		return "its remote environment was removed from bento"
	}
	return ""
}

func (p Place) FolderThere(path string) string {
	if !p.remote() {
		return path
	}
	if rest, ok := strings.CutPrefix(path, remenv.RemEnvPrefix(string(p.remEnv))+"/"); ok {
		return "/" + rest
	}
	return path
}

func (p Place) SetsAsideWhy() string {
	if p.remote() && p.revision < RemEnvSetAsideSince {
		return p.Name + "'s server is older: a removal there can't be undone"
	}
	return ""
}

func (p Place) KeepsOldFolderWhy() string {
	if p.SetsAsideWhy() == "" {
		return ""
	}
	return "The old folder stays on " + p.Name + " after the move: bento's server there is too old to move it to bento's trash. Update Now in Settings › Remote Environments › " + p.Name + " fixes that; until then remove the folder from its row."
}

func (p Place) TaskTerminalWhy() string {
	if p.remote() {
		return "bento has no terminal on " + p.Name + " to run it in"
	}
	return ""
}

func (p Place) HookCheckWhy() string {
	if p.remote() {
		return "Its hooks go to " + p.Name + "'s server, which bento can't check from this Mac yet"
	}
	return ""
}

func (p Place) CountsUseWhy() string {
	if p.remote() && p.revision < RemEnvUsageSince {
		return needsNewerServer("counting an agent's use", p.Name)
	}
	return ""
}

func (p Place) ownSignIn(kind AgentKind) (string, bool) {
	if p.remote() {
		return p.Name + "'s own " + kind.signInName() + " sign-in", true
	}
	return "", false
}

func (s *State) OpencodeBoxed(paneID ID) bool {
	pl, ok := s.PlaceOfPane(paneID)
	return ok && (!pl.HoldsOpencodesOwnSignIn() || s.RunsSandboxed(paneID))
}

func (s *State) OwnSignIn(paneID ID) (string, bool) {
	pl, ok := s.PlaceOfPane(paneID)
	p := s.pane(paneID)
	if !ok || p == nil || p.AccountRan != "" || !pl.remote() {
		return "", false
	}
	kind := AgentClaude
	if ag, found := s.AgentForPane(paneID); found {
		kind = AgentKindOfName(ag.Name)
	}
	if p.RemEnvTerm == "" {
		if kind == AgentOpencode {
			return "", false
		}
		if acc, _, found := s.AccountFor(paneID, kind); found && s.holdsThere(pl, acc) {
			return "", false
		}
	}
	return pl.ownSignIn(kind)
}

func (s *State) holdsThere(p Place, acc Account) bool {
	if acc.SignsInItself() {
		return p.PlansSignInHere()
	}
	h, ok := s.RemEnv(p.remEnv)
	return ok && h.HoldsKey(acc.ID)
}
