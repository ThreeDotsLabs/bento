package sandbox

import (
	"strings"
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
			Protects: []Point{{"Files outside the worktree", Works}, {"~/.ssh, cloud credentials, Keychain", Works}, {"Your clipboard: images are shared only when pasted", Works}, {"Not a second wall: the same macOS kernel", SafeByDefault}, {"Your Mac's localhost and your network: reachable while the network is Open", NotAvailable}, {"Other apps' environment variables stay readable (macOS exposes them to any of your processes)", NotAvailable}, {"A live worktree can still carry traps", NotAvailable}},
		}
	case core.SandboxDocker:
		return Words{
			Line:     "Same build speed, faster tests, ready in a fraction of a second. Only what you mount exists. Can't build macOS apps.",
			Works:    []string{"Go, Node, Python: builds and tests on Linux", "Tests after an edit, faster than on the Mac", "Your skills and CLAUDE.md, read-only", "Dev servers, as links on the tab"},
			WontWork: []string{"Building macOS or iOS apps", "Docker inside, unless you give it the socket", "Your Mac's Keychain and ssh keys", "Tools installed only on your Mac"},
			Protects: []Point{{"Files outside the worktree", Works}, {"~/.ssh, cloud credentials, Keychain", Works}, {"git config and hooks", Works}, {"Your clipboard: images are shared only when pasted", Works}, {"Shares your Mac's Docker VM with other containers", SafeByDefault}, {"With the Docker socket: nothing", NotAvailable}},
		}
	case core.SandboxVM:
		return Words{
			Line:     "Dedicated Linux VM with its own Docker and only this space's folders. Uses memory up to its limit while running (freed when stopped), 3–4 GB of disk, ~1 minute to create, seconds to start.",
			Works:    []string{"Docker inside, without access to your Mac's files", "Intel images, through Rosetta"},
			WontWork: []string{"Edits on your Mac don't trigger file watchers inside", "Building macOS or iOS apps"},
			Protects: []Point{
				{"Your files outside this space", Works},
				{"Your Mac's Docker and its other containers", Works},
				{"Your Mac's localhost and network: reachable (as in Docker) unless set to Internet or HTTPS and listed ports", NotAvailable},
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
	name := NetworkName(m)
	switch m {
	case core.NetOpen:
		if t == core.SandboxMac {
			return NetWords{m, name, "everything", "nothing: the agent can reach services on your Mac and your network"}
		}
		return NetWords{m, name, "everything plain Docker does today", "nothing, but the agent can reach services on your Mac and your network"}
	case core.NetNoLocal:
		if t == core.SandboxMac {
			return NetWords{m, name, "the internet, package registries, GitHub, bento, your local network",
				"a database or API on your Mac, local MCP servers, Ollama, unless you list their ports; macOS can't block the local network, so other machines on it stay reachable"}
		}
		return NetWords{m, name, "the internet, package registries, GitHub, bento", "a database or API on your Mac, local MCP servers, Ollama, Tailscale, LAN and VPN hosts, unless you list them"}
	case core.NetHost:
		switch t {
		case core.SandboxVM:
			return NetWords{m, name, "code using localhost (as most test suites do): VM ports appear on your Mac's localhost, and bento forwards needed Mac services", "two agents on the same port; the VM can still reach other services on your Mac and your network"}
		case core.SandboxMac:
			return NetWords{m, name, "everything, as Internet and your Mac's ports: the Mac sandbox is on your Mac's network already", "nothing: the agent can reach services on your Mac and your network"}
		}
		return NetWords{m, name, "code using localhost (as most test suites do)", "two agents on the same port; servers on 0.0.0.0 are visible on your network"}
	case core.NetListed:
		if t.Containers() {
			return NetWords{m, name, "bento, HTTPS to the internet (Claude's API, packages, GitHub), and the addresses you let through",
				"all other ports (SSH, plain HTTP, unlisted databases and servers), your Mac and the local network unless you let them through"}
		}
		return NetWords{m, name, "bento, the localhost ports you list, and HTTPS to anywhere (Claude's API, packages, GitHub)",
			"all other ports (SSH, plain HTTP, unlisted databases and servers)"}
	}
	r := NetworkRun(t, m)
	if r.Choice != m || t == core.SandboxNone {
		return NetWords{Mode: m, Name: name}
	}
	return partsWords(m, name, r)
}

func partsWords(m core.NetworkMode, name string, r NetRun) NetWords {
	p := r.Parts
	var works, wont []string
	switch p.Internet {
	case core.InternetListed:
		works = append(works, "bento, the agent's model, and the addresses you list")
		wont = append(wont, "the rest of the internet, and names no address you list (no name server)")
	case core.InternetHTTPS:
		works = append(works, "bento, HTTPS to the internet (Claude's API, packages, GitHub)")
		wont = append(wont, "other ports on the internet (SSH, plain HTTP)")
	default:
		works = append(works, "bento, the internet on every port")
	}
	if p.MacPorts {
		works = append(works, "your Mac's ports")
	} else {
		wont = append(wont, "your Mac's ports unless you list them")
	}
	switch {
	case p.Local && p.Internet == core.InternetListed && !r.HostBox:
		works = append(works, "the local network, through bento")
	case p.Local:
		works = append(works, "the local network")
	default:
		wont = append(wont, "the local network unless you list its addresses")
	}
	return NetWords{Mode: m, Name: name, Works: strings.Join(works, ", "), Wont: strings.Join(wont, "; ")}
}

func NetworkName(m core.NetworkMode) string {
	switch m {
	case core.NetListed:
		return "HTTPS and listed ports"
	case core.NetNoLocal:
		return "Internet"
	case core.NetOpen:
		return "Internet and your Mac's ports"
	case core.NetHost:
		return "Host"
	case core.NetUnset:
		return "the kind's preset"
	}
	p, ok := m.Parts()
	if !ok {
		return string(m)
	}
	name := LevelName(p.Internet)
	if p.Internet == core.InternetEveryPort {
		name = "Internet"
	}
	switch {
	case p.MacPorts && p.Local:
		return name + ", your Mac's ports and the local network"
	case p.MacPorts && p.Internet == core.InternetEveryPort:
		return name + " and your Mac's ports, without the local network"
	case p.MacPorts:
		return name + " and your Mac's ports"
	case p.Local:
		return name + " and the local network"
	}
	return name
}

func LevelName(l core.NetInternet) string {
	switch l {
	case core.InternetListed:
		return "HTTPS to listed addresses"
	case core.InternetHTTPS:
		return "HTTPS"
	}
	return "Every port"
}

const (
	MacPortsBox = "Your Mac's ports"
	LocalBox    = "The local network"
	HostBox     = "The host's network"
)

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
