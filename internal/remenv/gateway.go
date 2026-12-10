package remenv

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

func CheckGatewayURL(s string) (*url.URL, error) {
	if s != strings.TrimSpace(s) || strings.ContainsFunc(s, func(c rune) bool { return c < ' ' || c == 0x7f || c == ' ' }) {
		return nil, errors.New("a gateway's address has no spaces or control characters")
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, errors.New("a gateway's address doesn't parse")
	}
	switch {
	case u.Scheme != "https":
		return nil, errors.New("a gateway's address is https")
	case u.User != nil:
		return nil, errors.New("a gateway's address carries no name or password")
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "":
		return nil, errors.New("a gateway's address has no query or fragment")
	case u.RawPath != "" || strings.Contains(s, "%"):
		return nil, errors.New("a gateway's address has no escapes")
	}
	remEnv := strings.ToLower(u.Hostname())
	if _, err := netip.ParseAddr(remEnv); err == nil || strings.HasPrefix(u.Host, "[") {
		return nil, errors.New("a gateway is named by its name, not an address")
	}
	if !ValidHostName(remEnv) || !strings.Contains(remEnv, ".") {
		return nil, errors.New("a gateway's host is a name with a dot")
	}
	last := remEnv[strings.LastIndex(remEnv, ".")+1:]
	if strings.HasPrefix(last, "0x") || strings.Trim(last, "0123456789") == "" {
		return nil, errors.New("a gateway is named by its name, not an address")
	}
	for _, local := range []string{"localhost", "local", "internal", "lan", "home", "arpa"} {
		if last == local || remEnv == local {
			return nil, errors.New("a gateway is on the internet, not a name of this machine or its network")
		}
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("a gateway's port is 1 to 65535")
		}
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return nil, errors.New("a gateway's path has no dot segments")
		}
	}
	out := &url.URL{Scheme: "https", Host: remEnv, Path: strings.TrimRight(u.Path, "/")}
	if port != "" {
		out.Host = remEnv + ":" + port
	}
	return out, nil
}
