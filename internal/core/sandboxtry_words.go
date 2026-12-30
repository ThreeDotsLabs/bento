package core

import (
	"slices"
	"strings"
	"time"
)

func Possessive(name string) string {
	if strings.HasSuffix(name, "s") {
		return name + "'"
	}
	return name + "'s"
}

func SandboxTypeWords(t SandboxType) string {
	switch t {
	case SandboxMac:
		return "the Mac sandbox"
	case SandboxDocker:
		return "Docker"
	case SandboxVM:
		return "a Private VM"
	}
	return "no sandbox"
}

const StepAgent = "agent"

func StartStepWords(name, agent string) string {
	switch name {
	case StepAgent:
		return agent
	case StepWaiting:
		return "Wait for its turn"
	case StepServer:
		return "Reach bento's server"
	case "Git":
		return "Read the worktree"
	case "Profile":
		return "Write the Mac sandbox's rules"
	case "Image":
		return "Get the sandbox's image ready"
	case "Tools":
		return "Get the space's tools ready"
	case "Services":
		return "Start the services on your Mac"
	case "Volumes":
		return "Get its volumes ready"
	case "Container":
		return "Create its container"
	case "The VM":
		return "Start the VM"
	case StepContainerStarting:
		return "Start the sandbox"
	case StepClaudeStarting:
		return "Start " + AgentKindOfName(agent).Display()
	case StepOpening:
		return "Open the conversation"
	case StepFirstScreen:
		return "Wait for its first screen"
	}
	if strings.HasSuffix(name, " for Linux") {
		return "Get " + name
	}
	return name
}

func StartStepFailed(name, agent string) string {
	switch name {
	case "Image":
		return "The image isn't ready"
	case "Tools":
		return "The space's tools aren't ready"
	case "Services":
		return "The services on your Mac didn't start"
	case "Volumes":
		return "The sandbox's volumes aren't ready"
	case "Container":
		return "The sandbox's container wasn't created"
	case "The VM":
		return "The VM didn't start"
	case "Git":
		return "The worktree couldn't be read"
	case "Profile":
		return "The Mac sandbox's rules weren't written"
	case StepContainerStarting:
		return "The sandbox didn't start"
	case StepClaudeStarting:
		return AgentKindOfName(agent).Display() + " didn't start"
	case StepOpening:
		return "The conversation didn't open"
	case StepFirstScreen:
		return "Its first screen didn't come"
	}
	if strings.HasSuffix(name, " for Linux") {
		return name + " didn't download"
	}
	return name + " failed"
}

func (s *State) SandboxTryHead(t *SandboxTry) string {
	if !t.Going() {
		return "Tried " + Possessive(s.trySpaceName(t)) + " sandbox"
	}
	return "Trying " + Possessive(s.trySpaceName(t)) + " sandbox: " + t.Agent + " starts in it once, with no tab"
}

func (s *State) SandboxTryRowHead(t *SandboxTry) string {
	if !t.Going() {
		return "Tried " + SandboxTypeWords(t.Sandbox.Type) + " for " + s.trySpaceName(t)
	}
	return "Trying " + SandboxTypeWords(t.Sandbox.Type) + " for " + s.trySpaceName(t) + ": " + t.Agent + " starts in it once"
}

func (s *State) trySpaceName(t *SandboxTry) string {
	sp, ok := s.Space(t.SpaceID)
	if !ok {
		return "the space"
	}
	return sp.Name
}

func (s *State) SandboxTryPlace(space ID, now time.Time) (wt Worktree, why string) {
	sp, ok := s.Space(space)
	if !ok {
		return Worktree{}, "the space is gone"
	}
	h, _, remote := s.DefaultPlace(space, now)
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if on := wt.RemEnv; !wt.Gone && !wt.Removing && (remote && on == h.ID || !remote && on == "") {
			return *wt, ""
		}
	}
	if remote {
		return Worktree{}, "its agents start on " + h.Name + ", where " + sp.Name + " has no worktree yet: try it once a task runs there"
	}
	return Worktree{}, "there is no worktree in " + sp.Name + " to start its agent in"
}

func (s *State) tryPlace(t *SandboxTry) string {
	out := SandboxTypeWords(t.Sandbox.Type)
	if _, wt := s.worktree(t.WorktreeID); wt != nil {
		if p := s.WorktreePlace(*wt); p.remote() {
			out += " on " + p.Name
		}
	}
	return out
}

func (s *State) SandboxTryEndWords(t *SandboxTry) string {
	switch t.End {
	case TryWorks:
		started := t.Agent + " started in " + s.tryPlace(t)
		switch t.SignIn {
		case TrySignInThere:
			started += " and is signed in"
		case TrySignInUnread:
			started += ". Bento couldn't read whether it is signed in"
		}
		return Possessive(s.trySpaceName(t)) + " sandbox works. " + started + "."
	case TryFailed:
		return s.trySpaceName(t) + " is set to " + SandboxTypeWords(t.Sandbox.Type) + ". Agents already running stay where they are."
	}
	return ""
}

func (s *State) SandboxTryWaitWords(t *SandboxTry) string {
	if !t.Waits() {
		return ""
	}
	w := t.Pane().Starting.SignIn
	acc := Account{}
	if w != nil {
		acc, _ = s.Account(w.Account)
	}
	switch {
	case w == nil:
		return Possessive(s.trySpaceName(t)) + " sandbox runs commands on your Mac. The try goes on when you answer whether they may."
	case !acc.SignsInItself():
		return s.NotSignedInWords(*w) + "."
	case w.Place != SignInSandboxes:
		return s.SignInWho(w.Account) + " isn't signed in " + s.SignInPlaceWords(w.Place) + ". A plan signs in once in each place."
	case acc.Way == WayTerminal:
		return s.sandboxLacksMacSignIn(acc)
	}
	return s.SignInWho(w.Account) + " isn't signed in for sandboxes yet. One sign-in covers every sandbox on this Mac."
}

func (s *State) sandboxLacksMacSignIn(acc Account) string {
	if s.LocalOS == "linux" {
		return "A sandbox doesn't get This Mac's sign-in. One sign-in covers every sandbox on this Mac."
	}
	return acc.Agent.Display() + " keeps This Mac's sign-in in the Keychain, which a sandbox can't read."
}

func (t *SandboxTry) SandboxTryBackLabel() string {
	switch {
	case t.Was == nil:
		return ""
	case t.Was.Type == t.Sandbox.Type:
		return "Go Back to the Old Settings"
	}
	switch t.Was.Type {
	case SandboxNone:
		return "Go Back to No Sandbox"
	case SandboxMac:
		return "Go Back to the Mac Sandbox"
	}
	return "Go Back to " + t.Was.Type.Name()
}

const TryOnMacLabel = "Use the Mac Sandbox"

func TryOnMacWords(sb Sandbox) string {
	out := "The Mac sandbox needs nothing installed."
	if sb.Edits == EditsAllow {
		out += " Agents there ask before edits and commands."
	}
	return out
}

func (t *SandboxTry) SandboxTryStepNow() (StartStep, bool) {
	steps := t.Steps()
	i := slices.IndexFunc(steps, func(st StartStep) bool { return st.State == StepWaitsForYou || st.State == StepFailed })
	if i < 0 {
		i = slices.IndexFunc(steps, func(st StartStep) bool { return st.State == StepNow })
	}
	if i < 0 {
		return StartStep{}, false
	}
	return steps[i], true
}
