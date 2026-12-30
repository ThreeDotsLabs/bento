package spacesettings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

const (
	EditsKey  = core.EditsAndCommandsKey
	RunsInKey = core.RunsInKey
	dockerKey = "sandbox.docker"
)

const (
	allowStays  = "Edits and commands stays on Allow: agents there don't ask first, until you set it back to Ask."
	allowEnds   = "Edits and commands goes back to Ask."
	allowPaused = "With Docker's socket, agents ask before edits and commands again."
)

var reachRows = []string{
	"sandbox.network", "sandbox.except", "sandbox.ports", dockerKey, "sandbox.allow-sudo", "sandbox.git", "sandbox.worktrees", "sandbox.home",
	"sandbox.skills", "sandbox.tools", "sandbox.extras", "sandbox.other-spaces.*", "sandbox.folders.*", "sandbox.secrets.*", "sandbox.services.*",
}

func SandboxWith(sb core.Sandbox, key, value string) core.Sandbox {
	v := scriptText(value)
	if name, ok := strings.CutPrefix(key, "sandbox.folders."); ok {
		sb.Mounts = slices.DeleteFunc(slices.Clone(sb.Mounts), func(m core.SandboxMount) bool { return m.Source == name })
		if v != "" {
			sb.Mounts = append(sb.Mounts, core.SandboxMount{Source: name})
		}
		return sb
	}
	if name, ok := strings.CutPrefix(key, "sandbox.secrets."); ok {
		sb.Secrets = slices.DeleteFunc(slices.Clone(sb.Secrets), func(s core.Secret) bool { return s.Name == name })
		if v != "" {
			sb.Secrets = append(sb.Secrets, core.Secret{Name: name})
		}
		return sb
	}
	switch key {
	case "sandbox.except", "sandbox.ports":
		if c, err := spacefile.Parse("space.yml", []byte("sandbox:\n  runs-in: docker\n  "+strings.TrimPrefix(key, "sandbox.")+": "+cmp.Or(strings.TrimSpace(value), "[]")+"\n")); err == nil {
			if key == "sandbox.except" {
				sb.Except = c.Sandbox.Except
			} else {
				sb.Ports = c.Sandbox.Ports
			}
		}
	case RunsInKey:
		sb.Type = map[string]core.SandboxType{"mac": core.SandboxMac, "docker": core.SandboxDocker, "vm": core.SandboxVM}[v]
	case "sandbox.network":
		sb.Network, _ = spacefile.NetworkOf(v)
	case dockerKey:
		sb.Docker = core.DockerNone
		if v == "socket" {
			sb.Docker = core.DockerSocket
		}
	case EditsKey:
		sb.Edits = core.EditsAsk
		if v == "allow" {
			sb.Edits = core.EditsAllow
		}
	}
	return sb
}

func SandboxOnCard(sp core.Space, card core.ApprovalCard, it core.ApprovalItem) core.Sandbox {
	sb := sp.Sandbox
	for _, row := range card.Items {
		if !row.Off && row.ID != it.ID {
			sb = sandboxWithRow(sb, sp.ID, row)
		}
	}
	return sandboxWithRow(sb, sp.ID, it)
}

func sandboxWithRow(sb core.Sandbox, space core.ID, it core.ApprovalItem) core.Sandbox {
	if it.Kind == core.KindSpaceFile && it.Param("space") == string(space) {
		in := InTeam
		if it.Param("file") == "mine" {
			in = InYou
		}
		for key, v := range layerValues([]byte(it.Param("content")), in) {
			sb = SandboxWith(sb, key, v)
		}
		return sb
	}
	if ch, ok := core.SettingChangeOf(it); ok && ch.SpaceID == space {
		sb = SandboxWith(sb, ch.Key, ch.InEffect())
	}
	return sb
}

func EditsOnCard(sp core.Space, card core.ApprovalCard, it core.ApprovalItem, remEnvs []string) string {
	sb := SandboxOnCard(sp, card, it)
	if why := sandbox.AllowWhy(sb); why != "" {
		return why
	}
	return sandbox.EditsAllowWords(sp.Name, sb, remEnvs)
}

func StandingAllowOnCard(sp core.Space, card core.ApprovalCard, it core.ApprovalItem) string {
	ch, ok := core.SettingChangeOf(it)
	if !ok || ch.SpaceID != sp.ID {
		return ""
	}
	return standingAllow(sp.Sandbox, SandboxOnCard(sp, card, it), ch.Key, ch.Looser())
}

func StandingAllowInFile(sp core.Space, cs []core.TeamChange, c core.TeamChange) string {
	next := sp.Sandbox
	for _, o := range cs {
		next = SandboxWith(next, o.Key, o.Now)
	}
	return standingAllow(sp.Sandbox, next, c.Key, true)
}

func StandingAllowFileLine(sp core.Space, old, now []byte, mine bool) string {
	in := InTeam
	if mine {
		in = InYou
	}
	line, asks := "", FileAsks(old, now, mine)
	next := sp.Sandbox
	was, is := layerValues(old, in), layerValues(now, in)
	for key, v := range is {
		next = SandboxWith(next, key, v)
	}
	for _, c := range Diff(was, is) {
		s := standingAllow(sp.Sandbox, next, c.Key, c.Direction == Looser)
		if s == "" {
			continue
		}
		if slices.ContainsFunc(asks, func(a core.TeamChange) bool { return a.Key == c.Key }) {
			return ""
		}
		line = s
	}
	return line
}

func ChangeOnCard(s *core.State, card core.ApprovalCard, it core.ApprovalItem) (ch core.SettingChange, standing bool) {
	ch, ok := core.SettingChangeOf(it)
	if !ok {
		return ch, false
	}
	sp, ok := s.Space(ch.SpaceID)
	switch {
	case !ok || core.TeamAllows(it):
	case ch.Key == EditsKey && ch.Looser():
		ch.Lets = oswords.Say(EditsOnCard(sp, card, it, s.ReadyRemEnvNames()))
	default:
		if line := StandingAllowOnCard(sp, card, it); line != "" {
			ch.Lets, standing = joinSentences(ch.Lets, line), true
		}
	}
	return ch, standing
}

func WakesAllow(sp core.Space, ch core.SettingChange) bool {
	return standingAllow(sp.Sandbox, SandboxWith(sp.Sandbox, ch.Key, ch.InEffect()), ch.Key, ch.Looser()) == allowStays
}

func standingAllow(was, next core.Sandbox, key string, looser bool) string {
	if was.Edits != core.EditsAllow || next.Edits != core.EditsAllow {
		return ""
	}
	if was.AllowEndsIn(next.Type) {
		if key == RunsInKey {
			return allowEnds
		}
		return ""
	}
	r, _ := Find(key)
	had, has := sandbox.EditsAllowed(was), sandbox.EditsAllowed(next)
	switch {
	case !has && had && key == dockerKey && next.On():
		return allowPaused
	case !has:
		return ""
	case key == dockerKey && !had, looser && slices.Contains(reachRows, r.Key):
		return allowStays
	}
	return ""
}

func PromptRowsIn(sp core.Space, cs []core.TeamChange, sb core.SandboxType, remote string) []PromptRow {
	rows := PromptRows(sp.Name, cs, sb, remote)
	for i := range rows {
		for _, c := range rows[i].Changes {
			if s := StandingAllowInFile(sp, cs, c); s != "" {
				rows[i].Sub = joinSentences(rows[i].Sub, s)
				break
			}
		}
	}
	return rows
}

func PromptSubIn(sp core.Space, cs []core.TeamChange, c core.TeamChange, sb core.SandboxType, remote string) string {
	return joinSentences(PromptSub(sp.Name, c, sb, remote), StandingAllowInFile(sp, cs, c))
}

func joinSentences(a, b string) string {
	switch {
	case a == "" || b == "":
		return a + b
	case strings.HasSuffix(a, "."):
		return a + " " + b
	}
	return a + ". " + b
}
