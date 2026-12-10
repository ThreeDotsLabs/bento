package sandbox

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Words struct {
	Line     string
	Works    []string
	WontWork []string
	Protects []Point
}

type Point struct {
	Text  string
	Avail Avail
}

func WordsOf(t core.SandboxType) Words {
	switch t {
	case core.SandboxMac:
		return Words{
			Line:     "Same speed. Blocks writes outside the worktree and reads of your secrets. Can't run Docker or Chromium inside.",
			Works:    []string{"Building and testing macOS and iOS code", "The GPU (Metal), when allowed", "Your toolchains, exactly as installed", "File watching, hot reload"},
			WontWork: []string{"Docker can't run inside it", "Chromium won't start inside it", "Keychain tools (gh, gcloud login): use a token", "brew install, global npm installs", "Swift and Xcode tools that ignore TMPDIR"},
			Protects: []Point{{"Files outside the worktree", Works}, {"~/.ssh, cloud credentials, Keychain", Works}, {"Your clipboard: an image goes in only when you paste it", Works}, {"Not a second wall: the same macOS kernel", SafeByDefault}, {"Your Mac's localhost and your network: reachable while the network is Open", NotAvailable}, {"Your other programs' environment variables stay readable (macOS gives them to any program of yours)", NotAvailable}, {"A live worktree can still carry traps", NotAvailable}},
		}
	case core.SandboxDocker:
		return Words{
			Line:     "Same build speed, faster tests, ready in a fraction of a second. Only what you mount exists. Can't build macOS apps.",
			Works:    []string{"Go, Node, Python: builds and tests on Linux", "Tests after an edit, faster than on the Mac", "Your skills and CLAUDE.md, read-only", "Dev servers, as links on the tab"},
			WontWork: []string{"Building macOS or iOS apps", "Docker inside, unless you give it the socket", "Your Mac's Keychain and ssh keys", "Tools installed only on your Mac"},
			Protects: []Point{{"Files outside the worktree", Works}, {"~/.ssh, cloud credentials, Keychain", Works}, {"git config and hooks", Works}, {"Your clipboard: an image goes in only when you paste it", Works}, {"Shares your Mac's Docker VM with other containers", SafeByDefault}, {"With the Docker socket: nothing", NotAvailable}},
		}
	case core.SandboxVM:
		return Words{
			Line:     "Its own Linux and its own Docker, with only this space's folders inside. Memory up to its ceiling while it runs, given back when it stops; 3 to 4 GB of disk; about a minute to make, seconds to start.",
			Works:    []string{"Docker inside, with no way to your Mac's files", "Intel images, through Rosetta"},
			WontWork: []string{"Edits made on the Mac don't wake file watchers inside", "Building macOS or iOS apps"},
			Protects: []Point{
				{"Your files outside this space", Works},
				{"Your Mac's Docker and its other containers", Works},
				{"Your Mac's localhost and your network: reachable, as in Docker, unless No local network", NotAvailable},
			},
		}
	}
	return Words{
		Line:     "Agents run as you, like in any terminal. Nothing is blocked.",
		Works:    []string{"Everything, as in your terminal"},
		WontWork: []string{"Nothing is blocked"},
		Protects: []Point{{"Nothing: the agent runs as you, with all your files and keys", NotAvailable}},
	}
}

type NetWords struct {
	Mode  core.NetworkMode
	Name  string
	Works string
	Wont  string
}

func NetworkWords(t core.SandboxType) []NetWords {
	var out []NetWords
	for _, m := range NetworkModes(t) {
		out = append(out, netWords(t, m))
	}
	return out
}

func netWords(t core.SandboxType, m core.NetworkMode) NetWords {
	switch m {
	case core.NetOpen:
		if t == core.SandboxMac {
			return NetWords{m, "Open", "everything", "nothing: the agent reaches your Mac's services and your network"}
		}
		return NetWords{m, "Open", "everything plain Docker does today", "nothing, but the agent can reach services on your Mac and your network"}
	case core.NetNoLocal:
		return NetWords{m, "No local network", "the internet, package registries, GitHub, bento", "a database or API on your Mac, local MCP servers, Ollama, Tailscale, LAN and VPN hosts, unless you list them"}
	case core.NetHost:
		if t == core.SandboxVM {
			return NetWords{m, "Host", "code that says localhost, as most test suites do: the VM's own ports appear on your Mac's localhost, and bento forwards the Mac services the sandbox needs", "two agents on the same port; the VM still reaches your Mac's other services and your network"}
		}
		return NetWords{m, "Host", "code that says localhost, as most test suites do", "two agents on the same port; servers on 0.0.0.0 are visible on your network"}
	case core.NetListed:
		return NetWords{m, "Only bento, listed ports and HTTPS", "bento, the localhost ports you list, and HTTPS to anywhere (Claude's API, packages, GitHub)",
			"every other port: ssh, plain HTTP, databases and servers you didn't list"}
	}
	return NetWords{Mode: m, Name: string(m)}
}

func NetworkName(m core.NetworkMode) string {
	if m == core.NetUnset {
		return "not chosen"
	}
	return netWords(core.SandboxDocker, m).Name
}

type SecretStatus struct {
	Resolved bool
	Testing  bool
	At       time.Time
	From     string
	Err      string
}

func NetworkWordsOf(t core.SandboxType, m core.NetworkMode) NetWords {
	return netWords(t, m)
}
