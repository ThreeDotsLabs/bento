package app

import (
	"cmp"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func environmentWords(c concierge.Caller, hostOS, hostArch string) string {
	if !c.Agent() {
		return ""
	}
	return joinNonEmpty("\n\n", placeEnvironmentWords(c, hostOS, hostArch), changeRulesWords(c))
}

func changeRulesWords(c concierge.Caller) string {
	if c.Access == core.AgentsNone || c.ToolsOff {
		return ""
	}
	return c.ChangeWords
}

func placeEnvironmentWords(c concierge.Caller, hostOS, hostArch string) string {
	if c.RemEnv != "" {
		return remEnvEnvironmentWords(c, hostOS, hostArch)
	}
	env := c.Env
	var b strings.Builder
	b.WriteString("Your environment, from bento. ")
	if keptUnseen(c) {
		b.WriteString(keptWhereWords(c.Sandbox, hostOS, hostArch))
	} else {
		b.WriteString(whereWords(c.Sandbox, env, hostOS, hostArch))
	}
	if env.Set() {
		b.WriteString("\n\nWhat you have:")
		for _, line := range haveLines(c.Sandbox, env) {
			b.WriteString("\n- " + line)
		}
		if s := homeWords(c); s != "" {
			b.WriteString("\n- " + s)
		}
	}
	if s := gitWords(c); s != "" {
		b.WriteString("\n\n" + s)
	}
	b.WriteString("\n\nWhat you can do from here: " + canWords(c))
	if s := whatLastsWords(c); s != "" {
		b.WriteString("\n\n" + s)
	}
	if (c.Sandbox == core.SandboxDocker || c.Sandbox == core.SandboxVM) && env.Set() {
		b.WriteString("\n\nA server you start here: " + forwardWords(c.Access != core.AgentsNone, machineName(env.HostOS)))
	}
	if c.Sandbox != core.SandboxNone {
		b.WriteString("\n\n" + refusalWords(c))
	}
	return b.String()
}

func environmentLine(c concierge.Caller, hostOS, hostArch string) string {
	if !c.Agent() || c.Sandbox == core.SandboxNone {
		return ""
	}
	if c.RemEnv != "" {
		return remEnvEnvironmentLine(c, hostOS, hostArch)
	}
	if keptUnseen(c) {
		return keptEnvironmentLine(c.Sandbox, hostOS, hostArch)
	}
	if c.Env.HostOS != "" {
		hostOS, hostArch = c.Env.HostOS, c.Env.HostArch
	}
	mac := machineName(hostOS)
	return "You run " + placeWords(c.Sandbox, c.Env) + ", not on " + mac + " (" + osArch(hostOS, hostArch) + "): what must run on " + mac +
		" goes through bento's tools or a setting's row, or you tell the user to run it in a Terminal on " + mac + ", outside bento's sandboxes, never in this session."
}

func machineName(os string) string {
	if os == "darwin" || os == "" {
		return "the user's Mac"
	}
	return "the user's computer"
}

func osArch(os, arch string) string {
	if arch == "" {
		return os
	}
	return os + "/" + arch
}

func placeWords(t core.SandboxType, env core.AgentEnv) string {
	at := osArch(env.OS, env.Arch)
	switch t {
	case core.SandboxMac:
		return "in bento's Mac sandbox (" + at + ")"
	case core.SandboxVM:
		return "in the space's Private VM, Linux (" + at + ")"
	}
	return "in a Linux container, Docker (" + at + ")"
}

func whereWords(t core.SandboxType, env core.AgentEnv, hostOS, hostArch string) string {
	if env.HostOS != "" {
		hostOS, hostArch = env.HostOS, env.HostArch
	}
	mac := machineName(hostOS)
	if t == core.SandboxNone || !env.Set() {
		return "You run on " + mac + " (" + osArch(hostOS, hostArch) + "), as the user, with no sandbox: what you run, the user's own terminal would."
	}
	s := "You run " + placeWords(t, env) + " on " + mac + " (" + osArch(hostOS, hostArch) + "). " +
		"Everything this session starts runs there too: your commands, subagents, background jobs and whatever the user types into this session. " +
		"You reach " + mac + " only through bento's tools. "
	if env.OS != hostOS {
		return s + "What only " + mac + " has isn't here: builds and tests for its OS, its programs and apps, its keychain and GPU."
	}
	return s + "Its programs run here, but only with the folders, network and tools below."
}

func haveLines(t core.SandboxType, env core.AgentEnv) []string {
	var out []string
	for _, p := range env.Places {
		out = append(out, placeLine(p))
	}
	nw := sandbox.NetworkWordsOf(t, env.Network)
	line := "network: " + nw.Name
	if nw.Works != "" {
		line += ", reaches " + nw.Works
	}
	if len(env.Except) > 0 {
		line += "; let through besides: " + strings.Join(env.Except, ", ")
	}
	out = append(out, line+" (row sandbox.network, sandbox.except)")
	if len(env.Tools) > 0 {
		out = append(out, "tools: "+listWords(env.Tools, 16)+" (row tools.<name>)")
	}
	if len(env.Packages) > 0 {
		out = append(out, "packages: "+listWords(env.Packages, 16)+" (row packages)")
	}
	if len(env.Secrets) > 0 {
		out = append(out, "secrets, as variables: "+strings.Join(env.Secrets, ", ")+" (row sandbox.secrets.<name>)")
	}
	if t != core.SandboxMac {
		if env.Sudo {
			out = append(out, "sudo: root inside, never on the Mac")
		} else {
			out = append(out, "no sudo (row sandbox.allow-sudo)")
		}
		switch {
		case env.DockerSocket && t == core.SandboxVM:
			out = append(out, "the Private VM's own Docker, through its socket: what it runs reaches all the VM holds, past the git and .bento rules above")
		case env.DockerSocket:
			out = append(out, "the Mac's Docker, through its socket")
		default:
			out = append(out, "no Docker (row sandbox.docker)")
		}
		if !env.GPU {
			out = append(out, "no GPU")
		}
	}
	return out
}

func placeLine(p core.EnvPlace) string {
	s := p.Name
	if p.Path != "" {
		s += " (" + p.Path + ")"
	}
	switch p.Access {
	case core.EnvWrite:
		s += ": read and write"
	case core.EnvRead:
		s += ": read-only"
	case core.EnvHidden:
		s += ": hidden"
	}
	if p.Access != core.EnvWrite {
		switch {
		case p.Note != "":
			s += " (" + p.Note + ")"
		case p.Row != "":
			s += " (row " + p.Row + ")"
		default:
			s += " (the user's alone)"
		}
	}
	return s
}

func listWords(xs []string, n int) string {
	if len(xs) <= n {
		return strings.Join(xs, ", ")
	}
	return strings.Join(xs[:n], ", ") + " and " + strconv.Itoa(len(xs)-n) + " more"
}

func gitWords(c concierge.Caller) string {
	own, main := gitAccess(c)
	cards := c.Access != core.AgentsNone
	switch {
	case own == core.EnvWrite && main == core.EnvWrite:
		s := "Git is yours here, as in the user's terminal: commit, rebase, merge and land your branch on main with git; that is how you commit unless the user asks for a card."
		if cards {
			s += " On your card when they ask: commit, update_worktree. On your card unless the space allows them (bento tells you): push, open_pr and the code host's writes."
		}
		return s
	case own == core.EnvWrite:
		s := "Git commits here, as in the user's terminal: commit and rebase with git; that is how you commit unless the user asks for a card. The main checkout's git is read-only here, so landing your branch on main "
		if cards {
			return s + "goes on your card: update_worktree with merge_into_base. On your card unless the space allows them (bento tells you): push, open_pr and the code host's writes."
		}
		return s + "is the user's."
	case own != "":
		s := "Git is " + accessWord(own) + " here: "
		if cards {
			return s + "commits go on your card (commit), and landing on main too (update_worktree with merge_into_base)."
		}
		return s + "commits and landing on main are the user's."
	}
	return ""
}

func gitAccess(c concierge.Caller) (own, main core.EnvAccess) {
	if c.Sandbox == core.SandboxNone {
		return core.EnvWrite, core.EnvWrite
	}
	for _, p := range c.Env.Places {
		switch {
		case p.Name == "git" && p.Note != "":
			return "", ""
		case p.Name == "git":
			own, main = p.Access, p.Access
		case strings.HasPrefix(p.Name, "this checkout's git"):
			own, main = p.Access, p.Access
		case strings.HasPrefix(p.Name, "this worktree's git"):
			own = p.Access
		case strings.HasPrefix(p.Name, "the main checkout's git"):
			main = p.Access
		}
	}
	if own != "" && main == "" {
		main = own
	}
	return own, main
}

func canWords(c concierge.Caller) string {
	switch c.Access {
	case core.AgentsNone:
		return "bento's tools are off for you (Settings › Concierge, the user's). What needs " + machineName("") +
			" or another agent you ask the user for, naming what they do in bento: a menu item, a setting."
	case core.AgentsRead:
		return "commit, push and open_pr go on your card and run on the Mac once the user approves, push and open_pr at once where the space allows them (bento tells you); " +
			"anything else (a setting, another agent, a command on the Mac) you ask the user for, naming where in bento."
	}
	var parts []string
	if !c.SpaceToolsOff {
		parts = append(parts, "a fresh agent with a task: create_worktrees (a new worktree, in this space or another; it has only what git has), "+
			"or open_tabs, a new agent tab beside you in this worktree (its files as they are), then send_prompts with the task")
	}
	if c.Sandbox != core.SandboxNone {
		parts = append(parts,
			"let your sandbox reach more: propose_settings with the row (each one above names it)",
			"on the Mac, outside every sandbox: move_changes, run_on_mac (its named commands only)",
			"a command of yours for the user to run on the Mac: open_tabs, a shell with it typed at the prompt, run when the user presses Return")
	} else {
		parts = append(parts, "move_changes, run_on_mac (its named commands only), and a setting: propose_settings")
	}
	parts = append(parts, "anything the user does by hand in bento: find its tool (search your tools for bento's)")
	return strings.Join(parts, "; ") + ". Each waits on your card for the user's approval, unless the space allows it (bento tells you)."
}

func shipLine(c concierge.Caller) string {
	if !c.Agent() || c.Access == core.AgentsNone {
		return ""
	}
	own, _ := gitAccess(c)
	switch {
	case own == core.EnvWrite && c.Sandbox == core.SandboxNone:
		return "When your work leaves uncommitted changes, end your reply by offering to commit them: git commits here, so you commit with git once the user asks; push and open_pr go on your card with bento's tools unless the space allows them."
	case own == core.EnvWrite:
		return "When your work leaves uncommitted changes, end your reply by offering to commit them: your sandbox lets git commit here (row sandbox.git), so you commit with git once the user asks; push and open_pr go on your card with bento's tools unless the space allows them."
	case own != "":
		return "When your work leaves uncommitted changes, end your reply by offering to propose them on your card with bento's tools: commit, push, open_pr; your sandbox can't commit with git here (row sandbox.git)."
	}
	return ""
}

func whatLastsWords(c concierge.Caller) string {
	restarts := c.Place.TmpGoesWithEachStart() || c.Sandbox == core.SandboxDocker || c.Sandbox == core.SandboxVM
	moves := c.Place.OffersAMove() || c.Places
	var when string
	switch {
	case restarts && moves:
		when = "your sandbox starts again or the user moves you to another place"
	case restarts:
		when = "your sandbox starts again"
	case moves:
		when = "the user moves you to another place"
	default:
		return ""
	}
	worktrees := "worktrees of its own"
	if c.Access == core.AgentsReadAsk && !c.SpaceToolsOff && !c.ToolsOff {
		worktrees += " (create_worktrees)"
	}
	return "Only this worktree and git last: /tmp, your scratchpad and the processes you start are gone when " + when + ". " +
		"Keep what you'll need later in this worktree or commit it, and give parallel work " + worktrees + ", not clones in /tmp."
}

func forwardWords(tools bool, mac string) string {
	through := "bento forwards a port to " + mac + " by reaching this sandbox's own localhost, so listening on 127.0.0.1 is enough. "
	if !tools {
		return through + "The user forwards it in " + forward.PanelName + " on your tab, to " + mac + "'s localhost or another of its addresses (its network, Tailscale), which others there reach."
	}
	return through + "list_ports lists what listens and where it is reached; forward_port asks the user for a forward to " + mac + "'s localhost. " +
		"Another address of " + mac + " (its network, Tailscale), which others there reach, is the user's pick in " + forward.PanelName + " on your tab."
}

func refusalWords(c concierge.Caller) string {
	mac := machineName(c.Env.HostOS)
	s := "When the sandbox says no (a read-only file system, permission denied, a host it can't reach, a command not found), that is the sandbox, not the task. "
	if c.Access == core.AgentsReadAsk {
		s += "First a tool above that does it outside the sandbox, then the row that lets the sandbox do it; only then "
	} else {
		s += "Then "
	}
	return s + "tell the user what to run and where: in a Terminal on " + mac + ", outside bento's sandboxes, never as something to type into this session."
}

var refusedRe = regexp.MustCompile(`(?i)(?:'(/[^']+)'|"(/[^"]+)"|(/[^\s:'"]+))?:?\s*(read-only file system|operation not permitted|permission denied)|(erofs): read-only file system, \w+ '(/[^']+)'`)

func refusalNote(c concierge.Caller, ev agent.Event) string {
	if !c.Agent() || c.Sandbox == core.SandboxNone || !c.Env.Set() || c.RemEnv != "" || ev.ToolName != "Bash" || !ev.MayHaveFailed() {
		return ""
	}
	m := firstRefusal(ev.ToolOutput)
	if m == nil {
		return ""
	}
	at := cmp.Or(m[1], m[2], m[3], m[6])
	marker := strings.ToLower(cmp.Or(m[4], m[5]))
	place, known := c.Env.EnvPlaceOf(at)
	if at != "" && known && place.Access != core.EnvWrite {
		return "bento: " + at + " is " + accessWord(place.Access) + " in your sandbox (" + place.Name + "): the sandbox refused it, not the file. " + placeNext(c, place)
	}
	sandboxed := marker == "read-only file system" || marker == "erofs" || (c.Sandbox == core.SandboxMac && marker == "operation not permitted")
	if !sandboxed || (known && place.Access == core.EnvWrite) {
		return ""
	}
	where := "That write"
	if at != "" {
		where = at
	}
	return "bento: " + where + " was refused by your sandbox, not by the file. " + nextWords(c, "")
}

func firstRefusal(out string) []string {
	for _, m := range refusedRe.FindAllStringSubmatch(out, -1) {
		if path.Base(cmp.Or(m[1], m[2], m[3], m[6])) != "packed-refs.lock" {
			return m
		}
	}
	return nil
}

func accessWord(a core.EnvAccess) string {
	if a == core.EnvHidden {
		return "hidden"
	}
	return "read-only"
}

func placeNext(c concierge.Caller, p core.EnvPlace) string {
	if p.Note != "" {
		return strings.ToUpper(p.Note[:1]) + p.Note[1:] + "."
	}
	return nextWords(c, p.Row)
}

func nextWords(c concierge.Caller, row string) string {
	mac := machineName(c.Env.HostOS)
	user := "tell the user what to run in a Terminal on " + mac + ", outside bento's sandboxes, never in this session."
	switch c.Access {
	case core.AgentsReadAsk:
		s := "Next: a bento tool that does it outside the sandbox (commit, push, move_changes, update_worktree, run_on_mac), "
		if row != "" {
			s += "or propose_settings with " + row + " to open it; "
		} else {
			s += "or the row that opens it (propose_settings); "
		}
		return s + "else open_tabs, a shell on " + mac + " with your command typed for the user to run; only then " + user
	case core.AgentsRead:
		s := "Next: commit, push or open_pr if that is the work; "
		if row != "" {
			s += "else ask the user for the row " + row + " in Space Settings, or "
		} else {
			s += "else "
		}
		return s + user
	}
	if row != "" {
		return "Next: ask the user for the row " + row + " in Space Settings, or " + user
	}
	return "Next: " + user
}

func (a *App) opencodeInstructions(pane core.ID) string {
	return joinNonEmpty("\n\n", a.hooks.PromptContext(pane), a.hooks.SessionContext(pane))
}
