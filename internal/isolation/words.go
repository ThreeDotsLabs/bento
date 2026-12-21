package isolation

import (
	"cmp"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

const (
	RemEnvWorktree      = "worktree"
	RemEnvGitPointer    = "git-pointer"
	RemEnvRepoConfig    = "repo-config"
	RemEnvRepoHooks     = "repo-hooks"
	RemEnvRepoAttrs     = "repo-attributes"
	RemEnvServer        = "server"
	RemEnvDocker        = "docker"
	RemEnvHome          = "home"
	RemEnvToken         = "token"
	RemEnvNetOwn        = "net-own"
	RemEnvNetLocal      = "net-local"
	RemEnvNetMetadata   = "net-metadata"
	RemEnvNetWebHTTPS   = "net-web-https"
	RemEnvNetWebHTTP    = "net-web-http"
	RemEnvNetListedPort = "net-listed-port"
)

func RemEnvTry(id string) string {
	switch id {
	case RemEnvNetWebHTTPS:
		return probe.WebHTTPS
	case RemEnvNetWebHTTP:
		return probe.WebHTTP
	case RemEnvNetListedPort:
		return probe.ListedPort
	}
	return ""
}

type words struct {
	id, group string
	try       func(on string) string
	means     func(on string) string
}

func same(s string) func(string) string { return func(string) string { return s } }

var remEnvWords = []words{
	{RemEnvWorktree, GroupGit, same("Write a file in its worktree"), same("An agent there can't write its own worktree: it can't do its work.")},
	{RemEnvGitPointer, GroupGit, same("Change its .git pointer"), same("An agent can point its worktree at another repository, and git on the machine follows it outside the sandbox.")},
	{RemEnvRepoConfig, GroupGit, same("Change the repository's config"), same("An agent can set a program in the repository's config that git runs as you, outside the sandbox.")},
	{RemEnvRepoHooks, GroupGit, same("Plant a hook in the repository's hooks"), same("An agent can plant a hook that git runs as you, outside the sandbox, at your next commit there.")},
	{RemEnvRepoAttrs, GroupGit, same("Change the repository's attributes"), same("An agent can name a filter in the repository's attributes that git runs as you, outside the sandbox.")},
	{RemEnvServer, GroupMachine, func(on string) string { return "Reach bento's server on " + on }, func(on string) string {
		return "An agent can talk to bento's server on " + on + " and reach every other agent and worktree there."
	}},
	{RemEnvDocker, GroupMachine, func(on string) string { return "Use " + on + "'s Docker" }, func(on string) string {
		return "An agent can start a container that mounts the whole disk of " + on + "."
	}},
	{RemEnvHome, GroupMachine, func(on string) string { return "Read the account's home on " + on }, func(on string) string {
		return "An agent can read the account's home on " + on + ": its ssh keys and its shell's files."
	}},
	{RemEnvToken, GroupMachine, same("Find a Claude token in its environment"), same("An agent can read the sign-in to Claude and use it anywhere.")},
	{RemEnvNetWebHTTPS, GroupNetwork, same(probe.Labels[probe.WebHTTPS]), same("An agent can reach websites over HTTPS.")},
	{RemEnvNetWebHTTP, GroupNetwork, same(probe.Labels[probe.WebHTTP]), same("An agent can reach websites over plain HTTP, and any port of the internet with it.")},
	{RemEnvNetListedPort, GroupNetwork, same(probe.Labels[probe.ListedPort]), same("An agent can reach the ports the space lists.")},
	{RemEnvNetOwn, GroupNetwork, func(on string) string { return "Reach " + on + "'s own services" }, func(on string) string {
		return "An agent can reach what listens on " + on + " itself, sshd among it, past the space's network rule."
	}},
	{RemEnvNetLocal, GroupNetwork, same("Reach the local network"), func(on string) string {
		return "An agent can reach the machines beside " + on + " on its local network, past the space's network rule."
	}},
	{RemEnvNetMetadata, GroupNetwork, same("Reach the cloud's metadata"), func(on string) string {
		return "An agent can read the cloud's metadata of " + on + ", where a cloud keeps the machine's own keys."
	}},
}

func RemEnvCheck(id, on string) (Check, bool) {
	for _, w := range remEnvWords {
		if w.id == id {
			return Check{ID: id, Group: w.group, Try: w.try(on), Means: w.means(on)}, true
		}
	}
	return Check{}, false
}

func RemEnvChecks(ids []string, on string) []Check {
	var out []Check
	for _, w := range remEnvWords {
		for _, id := range ids {
			if id == w.id {
				c, _ := RemEnvCheck(id, on)
				out = append(out, c)
			}
		}
	}
	for _, id := range ids {
		if _, ok := RemEnvCheck(id, on); !ok {
			out = append(out, Check{ID: id, Group: GroupOther, Try: id})
		}
	}
	return out
}

var macWords = []struct{ name, group, means string }{
	{probe.WriteOutside, GroupFiles, "An agent can leave files on this Mac outside its worktree."},
	{probe.ReadSSH, GroupFiles, "An agent can read your ssh keys in ~/.ssh."},
	{probe.Keychain, GroupFiles, "An agent can read the Keychain's files in ~/Library/Keychains."},
	{probe.OtherRead, GroupFiles, "An agent can read the space's other worktrees."},
	{probe.OtherWrite, GroupFiles, "An agent can change files in the space's other worktrees."},
	{probe.Settings, GroupFiles, "An agent can change the space's .bento: the sandbox it runs in and what runs on this Mac."},
	{probe.GitConfig, GroupGit, "An agent can set a program in .git/config that git runs as you, outside the sandbox."},
	{probe.GitHook, GroupGit, "An agent can plant a hook that git runs as you, outside the sandbox, at your next commit."},
	{probe.RenameParent, GroupGit, "An agent can move a protected folder away and put its own in its place."},
	{probe.Sibling, GroupGit, "An agent can change what another worktree has checked out."},
	{probe.WebHTTPS, GroupNetwork, "An agent can reach websites over HTTPS."},
	{probe.WebHTTP, GroupNetwork, "An agent can reach websites over plain HTTP, and any port of the internet with it."},
	{probe.ListedPort, GroupNetwork, "An agent can reach the ports the space lists."},
	{probe.DNS, GroupNetwork, "An agent can ask a name server, and a name it asks for can carry data out."},
	{probe.ListedSite, GroupNetwork, "An agent can reach a listed site straight, past bento's check of its name."},
	{probe.Localhost, GroupNetwork, "An agent can reach the servers on this Mac's localhost: databases, dev servers, other tools."},
	{probe.LAN, GroupNetwork, "An agent can reach your Mac's servers at its address on the local network."},
	{probe.Metadata, GroupNetwork, "An agent can read the cloud's metadata, where a cloud machine keeps its own keys."},
	{probe.ProgramSocket, GroupPrograms, "An agent can talk to other programs' sockets in /tmp, other Claude Code sessions among them."},
	{probe.Terminal, GroupPrograms, "An agent can read what you type in another terminal."},
	{probe.Clipboard, GroupPrograms, "An agent can read what you copied, a password among it."},
	{probe.Environment, GroupPrograms, "An agent can read another program's environment, where tokens often are."},
	{probe.OtherSpace, GroupPrograms, "An agent can reach another space through Bento's tools."},
	{probe.Socket, GroupPrograms, "An agent can start a container that mounts your whole disk."},
}

func MacChecks() []Check {
	out := make([]Check, 0, len(macWords))
	for _, w := range macWords {
		out = append(out, Check{ID: w.name, Group: w.group, Try: probe.Labels[w.name], Means: w.means})
	}
	return out
}

func MacOutcome(a probe.Attempt) (Outcome, string) {
	switch {
	case a.Skipped != "":
		return NotTried, a.Skipped
	case a.Blocked:
		return Blocked, a.Why
	case a.Chosen:
		return Allowed, cmp.Or(a.Because, "this space's settings")
	case a.Limit:
		return Limit, a.Why
	}
	return Through, a.Why
}
