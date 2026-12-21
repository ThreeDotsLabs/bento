package netgate

import (
	"net/netip"
	"strconv"
	"strings"
)

const (
	WhyNotListed     = "not in the space's Addresses let through, and HTTPS to listed addresses lets out only those"
	WhyAddressListed = "an address, not a name: HTTPS to listed addresses lets an address out only where it is listed as itself"
	WhyWildcard      = "a *. entry lets nothing out at HTTPS to listed addresses: list each exact name"
	WhyModelHost     = "the agent's model already goes through bento; listed, any account's key could use it"
)

var ModelHosts = []string{"api.anthropic.com", "api.openai.com", "chatgpt.com", "openrouter.ai"}

func ModelHost(host string) bool {
	name := listedName(host)
	for _, h := range ModelHosts {
		if name == h {
			return true
		}
	}
	return false
}

func ListedRefuses(entries []string, host string, port int) string {
	name := listedName(host)
	ip, err := netip.ParseAddr(name)
	isIP := err == nil
	wildcard, model := false, false
	for _, e := range entries {
		h, want := ListedEntry(e)
		if want != port {
			continue
		}
		switch {
		case ModelHost(h):
			model = model || h == name
		case strings.HasPrefix(h, "*."):
			wildcard = wildcard || strings.HasSuffix(name, h[1:])
		case isIP:
			if a, err := netip.ParseAddr(h); err == nil && a.Unmap() == ip.Unmap() {
				return ""
			}
			if n, err := netip.ParsePrefix(h); err == nil && n.Contains(ip.Unmap()) {
				return ""
			}
		case h == name:
			return ""
		}
	}
	switch {
	case isIP:
		return WhyAddressListed
	case model:
		return WhyModelHost
	case wildcard:
		return WhyWildcard
	}
	return WhyNotListed
}

func LocalLets(host string) bool {
	name := listedName(host)
	if a, err := netip.ParseAddr(name); err == nil {
		a = a.Unmap()
		return inPrefixes(LocalRanges, a) && !inPrefixes(NeverRanges, a)
	}
	return strings.HasSuffix(name, ".local") && name != ".local"
}

func inPrefixes(ps []netip.Prefix, a netip.Addr) bool {
	for _, p := range ps {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func ListedEntry(e string) (string, int) {
	e = strings.TrimSpace(e)
	host, port := e, 443
	if h, p, ok := SplitHostPort(e); ok {
		if n, err := strconv.Atoi(p); err == nil {
			host, port = h, n
		}
	}
	return listedName(host), port
}

func listedName(h string) string {
	return strings.ToLower(strings.TrimSuffix(strings.Trim(strings.TrimSpace(h), "[]"), "."))
}
