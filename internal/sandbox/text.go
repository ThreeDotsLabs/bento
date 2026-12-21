package sandbox

import (
	"fmt"
	"sort"
	"strings"
)

func (p Plan) Text() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("Image      %s", p.Image)
	if p.Build != nil {
		line("  built from %s (folder %s)", p.Build.Dockerfile, p.Build.Context)
	}
	if p.Root {
		line("User       %s   (sudo works: root inside the container with %s only; init)", p.User, strings.Join(RootCaps, ", "))
	} else {
		line("User       %s   (never root; every capability dropped, no new privileges, init)", p.User)
	}
	line("Home       %s", p.Home)
	if p.GPU.NVIDIA {
		line("GPU        all NVIDIA GPUs (the NVIDIA Container Toolkit, as --gpus all)")
	}
	for _, d := range p.GPU.Devices {
		line("GPU        %s (group %d)", d.Path, d.GID)
	}
	line("Starts in  %s", p.WorkDir)
	line("Runs       %s %s", strings.Join(p.Entrypoint, " "), strings.Join(p.Cmd, " "))
	net := string(p.Network)
	switch p.Network {
	case "open":
		net = "Internet and your Mac's ports (the engine's bridge; the Mac as host.docker.internal)"
	case "nolocal":
		net = "Internet (a firewall installed from outside the container: the Mac and the local network refused)"
	case "listed":
		net = "HTTPS and listed ports (a firewall installed from outside the container: DNS, HTTPS out and what is allowed; the rest refused)"
	case "host":
		net = "Host (the engine's own network)"
	}
	line("Network    %s", net)
	if p.Firewall != nil {
		line("  allowed: bento's port %d %s", p.Firewall.BentoPort, strings.Join(p.Firewall.Exceptions, " "))
		if len(p.Firewall.MacAddrs) > 0 {
			var as []string
			for _, a := range p.Firewall.MacAddrs {
				as = append(as, a.String())
			}
			line("  your Mac, also at: %s", strings.Join(as, " "))
		}
	}
	line("Limits     memory %d MB, %d processes", p.Memory>>20, p.PidsLimit)
	line("Mounts")
	for _, m := range p.Mounts {
		mode := "rw"
		if m.ReadOnly {
			mode = "ro"
		}
		src := m.Source
		if m.Kind == Tmpfs {
			src = "(empty)"
		}
		line("  %-6s %s %s → %s   %s", m.Kind, mode, src, m.Target, m.Why)
	}
	line("Environment")
	env := append([]string(nil), p.Env...)
	sort.Strings(env)
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		if strings.HasPrefix(k, "BENTO_") && strings.Contains(v, "://") {
			v = redactURL(v)
		}
		line("  %s=%s", k, v)
	}
	if len(p.Secrets) > 0 {
		line("Secrets (fetched once by bento-agent, never in the environment above)")
		for _, s := range p.Secrets {
			where := "the agent and what it runs"
			switch s.Delivery {
			case "all":
				where = "everything in the sandbox"
			case "file":
				where = "a file at " + s.Path
			}
			line("  %s → %s", s.Name, where)
		}
	}
	for _, n := range p.Notes {
		line("Note: %s", n)
	}
	return b.String()
}

func redactURL(u string) string {
	if i := strings.LastIndex(u, "/"); i > 0 {
		return u[:i] + "/…"
	}
	return u
}
