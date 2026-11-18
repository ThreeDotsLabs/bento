package sandbox

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type RunGrant struct {
	Kind  core.GrantKind
	Value string
	Text  string
	For   string
	At    time.Time
}

func RunGrants(sp core.Space, st core.SandboxSettings) []RunGrant {
	sb := sp.Sandbox
	if !sb.On() {
		return nil
	}
	var out []RunGrant
	seen := map[string]bool{}
	add := func(kind core.GrantKind, value, text, what string) {
		if strings.TrimSpace(value) == "" || seen[string(kind)+"\x00"+value] {
			return
		}
		seen[string(kind)+"\x00"+value] = true
		if at, ok := st.GrantAt(kind, sp.ID, value); ok {
			out = append(out, RunGrant{Kind: kind, Value: value, Text: text, For: what, At: at})
		}
	}
	command := func(cmd, what string) {
		cmd = strings.TrimSpace(cmd)
		add(core.GrantCommand, cmd, cmd, what)
	}
	for _, s := range sb.Secrets {
		what := "the secret " + s.Name
		if s.Delivery == core.DeliverTools {
			what = "the download sign-in " + s.Name
		}
		for _, src := range s.Sources {
			if src.Kind == core.SourceCommand {
				command(src.Value, what)
			}
		}
	}
	for _, svc := range sb.Services {
		command(svc.Command, "the service "+svc.Name)
	}
	for _, f := range sb.Image.Fresh {
		command(f.Run, "the image's check "+f.Arg)
	}
	for _, m := range sb.Mounts {
		target, mode := m.Target, "writable"
		if target == "" {
			target = m.Source
		}
		if m.ReadOnly {
			mode = "read-only"
		}
		add(core.GrantMount, MountValue(m), fmt.Sprintf("%s → %s, %s", m.Source, target, mode), "the folder "+m.Source)
	}
	return out
}
