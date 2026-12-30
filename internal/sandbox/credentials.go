package sandbox

import (
	"net/netip"
	"path"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
)

var CredentialStores = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", ".config/gcloud", ".config/gh", ".config/glab-cli", ".netrc", ".npmrc",
	".pypirc", ".password-store", ".cargo/credentials", ".cargo/credentials.toml", "Library/Keychains",
	".zsh_history", ".bash_history", ".claude/.credentials.json", ".codex/auth.json", ".config/bento",
	".local/share/opencode",
	".orbstack", ".colima", ".lima", ".rd", ".docker",
	"Library/Application Support/Google/Chrome", "Library/Application Support/Firefox", "Library/Safari",
	"Library/Cookies", "Library/Mail", "Library/Messages",
}

func opensKeys(sb core.Sandbox) bool {
	return slices.ContainsFunc(sb.Mounts, func(m core.SandboxMount) bool { return holdsKeys(m.Source) }) ||
		slices.ContainsFunc(sb.Secrets, func(s core.Secret) bool { return s.Group != core.SecretSignIn })
}

func holdsKeys(folder string) bool {
	p := strings.ToLower(path.Clean(strings.TrimSpace(folder)))
	in := ""
	if rest, ok := strings.CutPrefix(p, "~"); ok {
		in = strings.Trim(rest, "/")
	} else {
		parts := strings.Split(strings.Trim(p, "/"), "/")
		switch {
		case parts[0] == "root":
			in = strings.Join(parts[1:], "/")
		case parts[0] != "" && parts[0] != "users" && parts[0] != "home":
			return false
		case len(parts) > 2:
			in = strings.Join(parts[2:], "/")
		}
	}
	return slices.ContainsFunc(CredentialStores, func(store string) bool {
		s := strings.ToLower(store)
		return in == "" || in == s || strings.HasPrefix(in, s+"/") || strings.HasPrefix(s, in+"/")
	})
}

func opensMacPorts(sb core.Sandbox) bool {
	if parts, ok := NetworkPartsRun(sb); !ok || parts.Host || parts.MacPorts {
		return true
	}
	return sb.Type == core.SandboxMac && len(sb.Ports) > 0 ||
		slices.ContainsFunc(sb.Except, func(e core.NetException) bool { return ofThisMac(e.Address) })
}

func ofThisMac(address string) bool {
	host := strings.ToLower(strings.TrimSpace(address))
	if h, _, ok := netgate.SplitHostPort(host); ok {
		host = h
	}
	switch host {
	case "localhost", "host.docker.internal", "host.lima.internal":
		return true
	}
	if at, err := netip.ParsePrefix(host); err == nil {
		return at.Addr().IsLoopback() || at.Bits() == 0
	}
	at, err := netip.ParseAddr(host)
	return err == nil && (at.IsLoopback() || at.IsUnspecified())
}
