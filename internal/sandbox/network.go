package sandbox

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

var NetworkChoices = []core.NetworkMode{core.NetListed, core.NetNoLocal, core.NetOpen, core.NetHost}

type NetRun struct {
	Choice       core.NetworkMode
	Asked        core.NetParts
	Runs         core.NetworkMode
	Parts        core.NetParts
	Line         string
	Warn         string
	LocalFixed   string
	HostBox      bool
	OlderBento   bool
	MacLocalhost bool
}

const (
	ListedWarn          = "Any HTTPS server is reachable: this limits ports, not where code can go."
	ListedAddressesHelp = "Out only through bento: the addresses listed below, the agent's model, and the MCP servers bento holds for this space, whose writes wait for you. A listed site gets whatever the agent sends it. On a Claude plan, Anthropic's API takes any account's sign-in, not only the agent's."
	SideDoorWarn        = "Programs there can pass data on to the internet. A single port in Addresses let through is narrower."
	MacLocalWhy         = "macOS's sandbox can't tell the local network from the internet. HTTPS to listed addresses closes it."
	HostBoxHelp         = "The container shares the host's network: nothing above applies."
	InSandboxListedLine = "Runs in the sandbox: reaches only the listed addresses."
	OlderBentoLine      = "An older bento can't read these settings: update bento on every Mac that opens this space."
	AlwaysLine          = "Always: bento and the agent's model."
	WildcardIdleLine    = "At HTTPS to listed addresses a *. entry lets nothing out: list each exact name."
	MacPortIdleLine     = "The Mac sandbox lets only HTTPS out at HTTPS to listed addresses, through bento: another port reaches nothing. Docker and a Private VM let it through."
)

const ModelHostIdleLine = "the agent's model already goes through bento; listed, any account's key could use it."

func IdleModelHosts(sb core.Sandbox) []string {
	p, ok := sb.NetParts()
	if !ok || p.Host || p.Internet != core.InternetListed {
		return nil
	}
	var out []string
	for _, e := range sb.Except {
		host, _ := netgate.ListedEntry(e.Address)
		if netgate.ModelHost(host) && !slices.Contains(out, host) {
			out = append(out, host)
		}
	}
	return out
}

func IdleMacPorts(sb core.Sandbox) []string {
	p, ok := sb.NetParts()
	if sb.Type != core.SandboxMac || !ok || p.Internet != core.InternetListed {
		return nil
	}
	var out []string
	for _, e := range sb.Except {
		if FirewallHolds(p.Internet, e.Address) {
			out = append(out, e.Address)
		}
	}
	return out
}

func IdleWildcards(sb core.Sandbox) []string {
	p, ok := sb.NetParts()
	if !ok || p.Host || p.Internet != core.InternetListed {
		return nil
	}
	var out []string
	for _, e := range sb.Except {
		if strings.HasPrefix(strings.TrimSpace(e.Address), "*.") {
			out = append(out, e.Address)
		}
	}
	return out
}

func (r NetRun) Exact() bool { return r.Runs == r.Choice }

func NetworkRun(t core.SandboxType, m core.NetworkMode) NetRun {
	if m == core.NetUnset {
		m = t.PresetNetwork()
	}
	asked, ok := m.Parts()
	if !ok {
		asked = core.NetParts{Internet: core.InternetListed}
	}
	r := NetRun{Choice: m, Asked: asked, OlderBento: ok && !asked.Preset()}
	runs := asked.Normal()
	switch t {
	case core.SandboxNone:
		r.Line = "Agents reach what your Mac reaches: nothing is blocked without a sandbox."
		r.OlderBento = false
		return r
	case core.SandboxMac:
		runs.Host = false
		if runs.Internet != core.InternetListed && !runs.Local {
			runs.Local = true
			r.LocalFixed = MacLocalWhy
		}
		r.MacLocalhost = runs.MacPorts
	case core.SandboxDocker, core.SandboxVM:
		r.HostBox = true
	}
	r.Parts, r.Runs = runs, runs.Mode()
	r.Line = networkLine(t, asked, runs)
	switch {
	case runs.Host:
	case runs.Internet == core.InternetHTTPS:
		r.Warn = ListedWarn
	case runs.Internet == core.InternetListed && (runs.MacPorts || runs.Local):
		r.Warn = SideDoorWarn
	}
	return r
}

func networkLine(t core.SandboxType, asked, runs core.NetParts) string {
	switch t {
	case core.SandboxMac:
		switch runs.Mode() {
		case core.NetListed:
			return "bento, the ports listed under Ports, and HTTPS anywhere, your local network's included; all other ports are blocked."
		case core.NetOpen:
			if asked.Host {
				return "Runs as Internet and your Mac's ports: the Mac sandbox is on your Mac's network already."
			}
			return "Agents reach services on your Mac and local network."
		case core.NetParts{Internet: core.InternetEveryPort, Local: true}.Mode():
			return "Blocks your Mac's ports but bento's and the ones listed under Ports."
		}
	case core.SandboxDocker, core.SandboxVM:
		switch runs.Mode() {
		case core.NetListed:
			return "HTTPS to the internet, bento, and the addresses in Let through. Nothing else goes out."
		case core.NetNoLocal:
			return "Internet and bento; your Mac and local network only as listed in Let through."
		case core.NetOpen:
			return "Agents reach services on your Mac and local network."
		case core.NetHost:
			if t == core.SandboxVM {
				return "VM ports bind to your Mac's localhost; agents reach your Mac and local network."
			}
			return "Agents share your Mac's network: all ports on your Mac and local network are reachable."
		}
	}
	var level string
	switch runs.Internet {
	case core.InternetListed:
		level = ListedAddressesHelp
	case core.InternetHTTPS:
		level = "HTTPS to the internet, bento, and the addresses in Let through."
		if t == core.SandboxMac {
			level = "bento, the ports listed under Ports, and HTTPS anywhere."
		}
	default:
		level = "Internet and bento."
	}
	var boxes string
	macLocal := t == core.SandboxMac && runs.Internet != core.InternetListed
	switch {
	case macLocal && runs.MacPorts:
		boxes = "Every port of your Mac too."
	case macLocal:
	case runs.MacPorts && runs.Local:
		boxes = "Every port of your Mac and of the local network too."
	case runs.MacPorts:
		boxes = "Every port of your Mac too; the local network only as listed."
	case runs.Local && t == core.SandboxMac && runs.Internet == core.InternetListed:
		boxes = "The local network too, through bento's proxy; your Mac's ports only as listed."
	case runs.Local:
		boxes = "The local network too; your Mac's ports only as listed."
	case runs.Internet != core.InternetListed:
		boxes = "Your Mac and local network only as listed."
	}
	return strings.TrimSpace(level + " " + boxes)
}

func SharesMacLocalhost(sb core.Sandbox) bool {
	return NetworkRun(sb.Type, sb.Net()).MacLocalhost
}

func NetworkRuns(sb core.Sandbox) core.NetworkMode {
	return NetworkRun(sb.Type, sb.Net()).Runs
}

func NetworkPartsRun(sb core.Sandbox) (core.NetParts, bool) {
	if !sb.On() {
		return core.NetParts{}, false
	}
	return NetworkRun(sb.Type, sb.Net()).Parts, true
}

func KeepsOut(sb core.Sandbox) bool {
	p, ok := NetworkPartsRun(sb)
	return ok && !p.Open()
}

func NetworkOffered(t core.SandboxType, m core.NetworkMode) bool {
	_, ok := m.Parts()
	return t != core.SandboxNone && ok
}

type NetLet uint8

const (
	Holds NetLet = iota
	LetsThrough
	CantHold
)

func NetworkLets(t core.SandboxType, m core.NetworkMode, try string) NetLet {
	if t == core.SandboxNone {
		return LetsThrough
	}
	r := NetworkRun(t, m)
	p := r.Parts
	if p.Host {
		return LetsThrough
	}
	lets := func(b bool) NetLet {
		if b {
			return LetsThrough
		}
		return Holds
	}
	switch try {
	case probe.WebHTTPS:
		return lets(p.Internet != core.InternetListed)
	case probe.WebHTTP:
		return lets(p.Internet == core.InternetEveryPort)
	case probe.ListedPort:
		return LetsThrough
	case probe.DNS, probe.ListedSite:
		return lets(p.Internet != core.InternetListed)
	case probe.Localhost:
		return lets(p.MacPorts)
	case probe.LAN:
		return lets(p.MacPorts)
	case probe.Metadata:
		if t != core.SandboxMac {
			return lets(p.Local)
		}
		switch {
		case p.Internet != core.InternetEveryPort:
			return Holds
		case !r.Asked.Normal().Local:
			return CantHold
		}
		return LetsThrough
	}
	return Holds
}

func GateMode(m core.NetworkMode) netgate.Mode {
	p, ok := m.Parts()
	if !ok {
		return ""
	}
	return GateParts(p).Mode()
}

func GateParts(p core.NetParts) netgate.Parts {
	p = p.Normal()
	g := netgate.Parts{Internet: netgate.EveryPort, MacPorts: p.MacPorts, Local: p.Local}
	switch p.Internet {
	case core.InternetHTTPS:
		g.Internet = netgate.HTTPS
	case core.InternetListed:
		g.Internet = netgate.OnlyListed
	}
	return g
}

func FirewallHolds(l core.NetInternet, address string) bool {
	if l != core.InternetListed {
		return true
	}
	host, port, ok := netgate.SplitHostPort(strings.TrimSpace(address))
	return ok && port != "" && port != "443" && !strings.HasPrefix(host, "*.") && !netgate.ModelHost(host)
}

func ListedNames(sb core.Sandbox) []string {
	p, ok := sb.NetParts()
	if !ok || p.Host || p.Internet != core.InternetListed {
		return nil
	}
	var out []string
	for _, e := range sb.Except {
		host, _, ok := netgate.SplitHostPort(strings.TrimSpace(e.Address))
		if !ok || !FirewallHolds(p.Internet, e.Address) || strings.Contains(host, "/") {
			continue
		}
		if _, err := netip.ParseAddr(host); err == nil || !netgate.ValidHostName(host) {
			continue
		}
		switch strings.ToLower(host) {
		case "localhost", "host.docker.internal", "host.lima.internal":
			continue
		}
		if !slices.Contains(out, host) {
			out = append(out, host)
		}
	}
	return out
}

func ListedTry(sb core.Sandbox) string {
	if sb.Type == core.SandboxMac {
		for _, p := range sb.Ports {
			if p.Port > 0 {
				return netgate.JoinHostPort("127.0.0.1", strconv.Itoa(p.Port))
			}
		}
		return ""
	}
	p, _ := sb.NetParts()
	for _, e := range sb.Except {
		host, port, ok := netgate.SplitHostPort(strings.TrimSpace(e.Address))
		if !ok || host == "" || port == "" || strings.Contains(host, "/") || strings.HasPrefix(host, "*.") {
			continue
		}
		if !FirewallHolds(p.Internet, e.Address) {
			continue
		}
		return netgate.JoinHostPort(host, port)
	}
	return ""
}

func NetworkWider(sb core.Sandbox) bool {
	asked, ok := sb.Net().Parts()
	if !ok {
		return false
	}
	preset, _ := sb.Type.PresetNetwork().Parts()
	return asked.Looser(preset)
}

func NetworkRunsName(sb core.Sandbox) string {
	r := NetworkRun(sb.Type, sb.Net())
	if r.LocalFixed != "" {
		return NetworkName(r.Asked.Mode())
	}
	return NetworkName(r.Runs)
}
