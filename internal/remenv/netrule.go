package remenv

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

const (
	NetNoLocal = "nolocal"
	NetListed  = "listed"
	NetOpen    = "open"
)

func OpenNetGate() NetGate { return NetGate{mode: NetOpen} }

const MaxNetAllow = 256

type NetRule struct {
	Mode  string
	Allow []string
}

type netTarget struct {
	prefix netip.Prefix
	port   uint16
}

type NetGate struct {
	mode    string
	allow   []netTarget
	Skipped []string
	Own     []netip.Addr
}

func (g NetGate) Mode() string { return g.mode }

func CompileNetRule(r NetRule, lookup func(string) ([]netip.Addr, error)) (NetGate, error) {
	if r.Mode != NetNoLocal && r.Mode != NetListed {
		return NetGate{}, fmt.Errorf("%q is no network rule a remote environment holds", r.Mode)
	}
	if len(r.Allow) > MaxNetAllow {
		return NetGate{}, fmt.Errorf("%d exceptions: at most %d", len(r.Allow), MaxNetAllow)
	}
	g := NetGate{mode: r.Mode}
	for _, a := range r.Allow {
		if len(a) > 300 || strings.ContainsFunc(a, func(c rune) bool { return c < ' ' || c == 0x7f }) {
			return NetGate{}, errors.New("an exception holds a control character or is too long")
		}
		if r.Mode != NetNoLocal {
			continue
		}
		ts, ok := netTargets(a, lookup)
		if !ok {
			g.Skipped = append(g.Skipped, a)
			continue
		}
		g.allow = append(g.allow, ts...)
	}
	return g, nil
}

func netTargets(s string, lookup func(string) ([]netip.Addr, error)) ([]netTarget, bool) {
	s = strings.TrimSpace(s)
	addr, port := s, uint16(0)
	if h, p, ok := splitHostPort(s); ok {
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
		return []netTarget{{prefix: p, port: port}}, true
	}
	if a, err := netip.ParseAddr(addr); err == nil {
		if a.Zone() != "" {
			return nil, false
		}
		a = a.Unmap()
		return []netTarget{{prefix: netip.PrefixFrom(a, a.BitLen()), port: port}}, true
	}
	name := strings.ToLower(strings.TrimSuffix(addr, "."))
	if name == "" || name == "localhost" || name == "host.docker.internal" || !ValidHostName(name) {
		return nil, false
	}
	ips, err := lookup(name)
	if err != nil || len(ips) == 0 {
		return nil, false
	}
	var out []netTarget
	for _, ip := range ips {
		ip = ip.Unmap().WithZone("")
		out = append(out, netTarget{prefix: netip.PrefixFrom(ip, ip.BitLen()), port: port})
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

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

var localRanges = mustPrefixes(
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10", "198.18.0.0/15", "0.250.250.0/24",
	"fc00::/7", "fe80::/10", "fec0::/10",
)

var neverRanges = mustPrefixes(
	"0.0.0.0/8", "127.0.0.0/8", "224.0.0.0/4", "240.0.0.0/4",
	"::/96", "ff00::/8", "2002::/16", "2001::/32", "100::/64",
)

var nat64 = mustPrefixes("64:ff9b::/96", "64:ff9b:1::/48")

func (g NetGate) Allows(addr netip.Addr, port uint16) (bool, string) {
	a := addr.Unmap().WithZone("")
	for _, p := range nat64 {
		if p.Contains(a) {
			b := a.As16()
			a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
			break
		}
	}
	if !a.IsValid() || port == 0 {
		return false, "no address"
	}
	for _, p := range neverRanges {
		if p.Contains(a) {
			return false, "the remote environment's own or no one's address"
		}
	}
	for _, o := range g.Own {
		if o.Unmap().WithZone("") == a {
			return false, "the remote environment's own address"
		}
	}
	local := false
	for _, p := range localRanges {
		if p.Contains(a) {
			local = true
			break
		}
	}
	switch g.mode {
	case NetListed:
		if local {
			return false, "a local address"
		}
		if port != 443 {
			return false, "only HTTPS (port 443)"
		}
		return true, ""
	case NetNoLocal:
		for _, t := range g.allow {
			if t.prefix.Contains(a) && (t.port == 0 || t.port == port) {
				return true, ""
			}
		}
		if local {
			return false, "a local address"
		}
		return true, ""
	case NetOpen:
		return true, ""
	}
	return false, "no rule"
}

func BlockedEntries(body []byte) ([]byte, bool) {
	type entry struct {
		Addr  string `json:"addr"`
		Asked string `json:"asked,omitempty"`
		Count int    `json:"count"`
	}
	var got []entry
	if json.Unmarshal(body, &got) != nil {
		return nil, false
	}
	var keep []entry
	for _, b := range got {
		ap, err := netip.ParseAddrPort(b.Addr)
		if err != nil || ap.Port() == 0 || ap.Addr().Zone() != "" || b.Count < 1 {
			continue
		}
		if b.Asked != "" && !ValidHostName(b.Asked) {
			continue
		}
		b.Addr = ap.String()
		keep = append(keep, b)
		if len(keep) == 256 {
			break
		}
	}
	if len(keep) == 0 {
		return nil, false
	}
	out, _ := json.Marshal(keep)
	return out, true
}

type netGateJSON struct {
	Mode    string          `json:"mode"`
	Allow   []netTargetJSON `json:"allow"`
	Skipped []string        `json:"skipped,omitempty"`
}

type netTargetJSON struct {
	Prefix string `json:"prefix"`
	Port   uint16 `json:"port,omitempty"`
}

func (g NetGate) MarshalJSON() ([]byte, error) {
	j := netGateJSON{Mode: g.mode, Skipped: g.Skipped}
	for _, t := range g.allow {
		j.Allow = append(j.Allow, netTargetJSON{Prefix: t.prefix.String(), Port: t.port})
	}
	return json.Marshal(j)
}

func (g *NetGate) UnmarshalJSON(b []byte) error {
	var j netGateJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	if j.Mode != NetNoLocal && j.Mode != NetListed && j.Mode != NetOpen {
		return fmt.Errorf("%q is no network rule a remote environment holds", j.Mode)
	}
	if len(j.Allow) > MaxNetAllow*64 {
		return errors.New("too many pinned addresses")
	}
	out := NetGate{mode: j.Mode, Skipped: j.Skipped}
	for _, t := range j.Allow {
		p, err := netip.ParsePrefix(t.Prefix)
		if err != nil || p != p.Masked() || p.Addr().Zone() != "" {
			return fmt.Errorf("%q is no pinned address", t.Prefix)
		}
		out.allow = append(out.allow, netTarget{prefix: p, port: t.Port})
	}
	*g = out
	return nil
}

func splitHostPort(s string) (host, port string, ok bool) {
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
