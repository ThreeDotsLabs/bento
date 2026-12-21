package remenv

import (
	"net/netip"
	"regexp"
	"strings"
)

var connectFailed = regexp.MustCompile(`connect to host (\S+) port \d+: (No route to host|Operation timed out|Connection timed out)`)

const ownLimit = "didn't answer in"

func LocalNetworkBlocked(goos string, t Target, words string) (string, bool) {
	if goos != "darwin" {
		return "", false
	}
	if m := connectFailed.FindStringSubmatch(words); m != nil {
		return m[1], localAddress(m[1])
	}
	if !strings.Contains(words, ownLimit) {
		return "", false
	}
	first := t.Dest
	if t.Jump != "" {
		first, _, _ = strings.Cut(t.Jump, ",")
	}
	addr := hostOf(first)
	return addr, localAddress(addr)
}

func LocalNetworkWords(addr string) string {
	return "macOS may be keeping bento off your local network, where " + addr +
		" is. Turn Bento on in System Settings › Privacy & Security › Local Network, then try again."
}

func hostOf(dest string) string {
	if i := strings.LastIndex(dest, "@"); i >= 0 {
		dest = dest[i+1:]
	}
	if strings.HasPrefix(dest, "[") {
		if end := strings.Index(dest, "]"); end > 0 {
			return dest[1:end]
		}
	}
	if strings.Count(dest, ":") == 1 {
		dest, _, _ = strings.Cut(dest, ":")
	}
	return dest
}

var macLocalNetworks = mustPrefixes(
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16",
	"fc00::/7", "fe80::/10",
)

func localAddress(addr string) bool {
	if a, err := netip.ParseAddr(addr); err == nil {
		a = a.WithZone("").Unmap()
		for _, p := range macLocalNetworks {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	name := strings.ToLower(strings.TrimSuffix(addr, "."))
	return strings.HasSuffix(name, ".local")
}

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}
