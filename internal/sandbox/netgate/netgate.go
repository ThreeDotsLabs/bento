package netgate

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

type Mode string

const (
	NoLocal Mode = "nolocal"
	Listed  Mode = "listed"
	Open    Mode = "open"
)

func (m Mode) Known() bool {
	_, ok := m.Parts()
	return ok
}

type Internet string

const (
	EveryPort  Internet = "every-port"
	HTTPS      Internet = "https"
	OnlyListed Internet = "listed-addresses"
)

type Parts struct {
	Internet Internet
	MacPorts bool
	Local    bool
}

const (
	partMac   = "mac-ports"
	partLocal = "local-network"
)

var modeWords = map[Mode]Parts{
	NoLocal: {Internet: EveryPort},
	Listed:  {Internet: HTTPS},
}

func (m Mode) Parts() (Parts, bool) {
	if m == Open {
		return Parts{Internet: EveryPort, Local: true}, true
	}
	if p, ok := modeWords[m]; ok {
		return p, true
	}
	words := strings.Split(string(m), "+")
	p := Parts{Internet: Internet(words[0])}
	switch p.Internet {
	case EveryPort, HTTPS, OnlyListed:
	default:
		return Parts{}, false
	}
	for _, w := range words[1:] {
		switch w {
		case partMac:
			p.MacPorts = true
		case partLocal:
			p.Local = true
		default:
			return Parts{}, false
		}
	}
	if p.Mode() != m {
		return Parts{}, false
	}
	return p, true
}

func (p Parts) Mode() Mode {
	for m, w := range modeWords {
		if w == p {
			return m
		}
	}
	s := string(p.Internet)
	if p.MacPorts {
		s += "+" + partMac
	}
	if p.Local {
		s += "+" + partLocal
	}
	return Mode(s)
}

func (p Parts) DNS() bool { return p.Internet != OnlyListed }

type Target struct {
	Prefix netip.Prefix
	Port   uint16
}

func (t Target) String() string {
	s := t.Prefix.String()
	if t.Port != 0 {
		s += " port " + strconv.Itoa(int(t.Port))
	}
	return s
}

type Gate struct {
	Mode     Mode
	Mac      netip.Addr
	MacAddrs []netip.Addr
	Allow    []Target
	Own      []netip.Addr
}

type Rule struct {
	Prefix netip.Prefix
	Port   uint16
	Accept bool
	Why    string
}

func (r Rule) Matches(addr netip.Addr, port uint16, tcp bool) bool {
	if r.Prefix.IsValid() && !r.Prefix.Contains(addr) {
		return false
	}
	return r.Port == 0 || tcp && r.Port == port
}

const (
	WhyMac     = "your Mac"
	WhyOwn     = "the machine's own address"
	WhyNever   = "the machine's own or no one's address"
	WhyLocal   = "a local address"
	WhyListed  = "only HTTPS (port 443) and what the space lets through"
	WhyOnly    = "only bento and the addresses the space lists"
	WhyDNS     = "no name server: bento resolves names at HTTPS to listed addresses"
	WhyInvalid = "no address"
)

var LocalRanges = mustPrefixes(
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10", "198.18.0.0/15", "0.250.250.0/24",
	"fc00::/7", "fe80::/10", "fec0::/10",
)

var NeverRanges = mustPrefixes(
	"0.0.0.0/8", "127.0.0.0/8", "224.0.0.0/4", "240.0.0.0/4",
	"::/96", "ff00::/8", "2002::/16", "2001::/32", "100::/64", "64:ff9b:1::/48",
)

var NAT64 = netip.MustParsePrefix("64:ff9b::/96")

func (g Gate) Rules() []Rule {
	p, ok := g.Mode.Parts()
	if !ok {
		return []Rule{{Why: "no rule"}}
	}
	var out []Rule
	add := func(r Rule) {
		out = append(out, r)
		if r.Prefix.IsValid() && r.Prefix.Addr().Is4() {
			b := NAT64.Addr().As16()
			a := r.Prefix.Addr().As4()
			copy(b[12:], a[:])
			r.Prefix = netip.PrefixFrom(netip.AddrFrom16(b), 96+r.Prefix.Bits())
			out = append(out, r)
		}
	}
	for _, m := range g.macs() {
		mac := single(m)
		if p.MacPorts {
			add(Rule{Prefix: mac, Accept: true})
		}
		for _, t := range g.Allow {
			if t.Prefix.Contains(g.Mac.Unmap()) || t.Prefix.Contains(m) {
				add(Rule{Prefix: mac, Port: t.Port, Accept: true})
			}
		}
		add(Rule{Prefix: mac, Why: WhyMac})
	}
	for _, a := range g.Own {
		if a.IsValid() {
			add(Rule{Prefix: single(a), Why: WhyOwn})
		}
	}
	for _, n := range NeverRanges {
		add(Rule{Prefix: n, Why: WhyNever})
	}
	for _, t := range g.Allow {
		add(Rule{Prefix: t.Prefix, Port: t.Port, Accept: true})
	}
	for _, n := range LocalRanges {
		r := Rule{Prefix: n, Accept: p.Local}
		if !p.Local {
			r.Why = WhyLocal
		}
		add(r)
	}
	switch p.Internet {
	case EveryPort:
		out = append(out, Rule{Accept: true})
	case HTTPS:
		out = append(out, Rule{Port: 443, Accept: true}, Rule{Why: WhyListed})
	default:
		out = append(out, Rule{Why: WhyOnly})
	}
	return out
}

func (g Gate) macs() []netip.Addr {
	if !g.Mac.IsValid() {
		return nil
	}
	out := []netip.Addr{g.Mac.Unmap()}
	for _, a := range g.MacAddrs {
		a = a.Unmap().WithZone("")
		if !a.IsValid() || a.IsLoopback() || a.IsUnspecified() || a.Is6() && a.IsLinkLocalUnicast() || a.IsMulticast() || inAny(NeverRanges, a) || slices.Contains(out, a) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func inAny(ps []netip.Prefix, a netip.Addr) bool {
	for _, p := range ps {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func (g Gate) Check(addr netip.Addr, port uint16, tcp bool) (bool, string) {
	a := addr.Unmap().WithZone("")
	if !a.IsValid() || tcp && port == 0 {
		return false, WhyInvalid
	}
	return Decide(g.Rules(), a, port, tcp)
}

func Decide(rules []Rule, addr netip.Addr, port uint16, tcp bool) (bool, string) {
	for _, r := range rules {
		if r.Matches(addr, port, tcp) {
			return r.Accept, r.Why
		}
	}
	return false, "no rule"
}

func ParseTarget(s string, mac netip.Addr, lookup func(string) ([]netip.Addr, error)) ([]Target, bool) {
	s = strings.TrimSpace(s)
	addr, port := s, uint16(0)
	if h, p, ok := SplitHostPort(s); ok {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return nil, false
		}
		addr, port = h, uint16(n)
	} else if strings.Count(s, ":") == 1 {
		return nil, false
	}
	if p, err := netip.ParsePrefix(addr); err == nil {
		p = p.Masked()
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		return []Target{{Prefix: p, Port: port}}, true
	}
	if a, err := netip.ParseAddr(addr); err == nil {
		if a.Zone() != "" {
			return nil, false
		}
		return []Target{{Prefix: single(a), Port: port}}, true
	}
	name := strings.ToLower(strings.TrimSuffix(addr, "."))
	if name == "localhost" || name == "host.docker.internal" {
		if !mac.IsValid() {
			return nil, false
		}
		return []Target{{Prefix: single(mac), Port: port}}, true
	}
	if !ValidHostName(name) {
		return nil, false
	}
	ips, err := lookup(name)
	if err != nil || len(ips) == 0 {
		return nil, false
	}
	var out []Target
	for _, ip := range ips {
		out = append(out, Target{Prefix: single(ip.WithZone("")), Port: port})
	}
	return out, true
}

func ValidHostName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func SplitHostPort(s string) (host, port string, ok bool) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return "", "", false
	}
	if !strings.HasPrefix(s, "[") {
		host = s[:i]
		return host, s[i+1:], !strings.ContainsAny(host, ":") && !strings.ContainsAny(s, "[]")
	}
	end := strings.IndexByte(s, ']')
	if end+1 != i || strings.ContainsAny(s[1:], "[") || strings.ContainsAny(s[end+1:], "]") {
		return "", "", false
	}
	return s[1:end], s[i+1:], true
}

func JoinHostPort(host, port string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]:" + port
	}
	return host + ":" + port
}

func single(a netip.Addr) netip.Prefix {
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen())
}

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}
