package appsettings

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type Lets = spacesettings.Lets

func ChangeLets(ch core.SettingChange, runs core.SandboxType) Lets {
	d := neutralDir
	switch {
	case ch.Looser():
		d = looser
	case ch.Direction == core.DirectionTighter:
		d = tighter
	}
	if ch.ThisMac() && ch.Side == "" {
		return LetsOf(ch.Key, ch.Old, ch.InEffect(), d)
	}
	return spacesettings.LetsOf(spacesettings.LetsChange{Space: ch.SpaceName, Key: ch.Key, Old: ch.Old, New: ch.InEffect(), Direction: d, Runs: runs})
}

func LetsOf(key, old, new string, d Direction) Lets {
	r, ok := Find(key)
	if !ok || d == neutralDir {
		return Lets{}
	}
	old, new = strings.TrimSpace(old), strings.TrimSpace(new)
	looser := d == looser
	switch {
	case r.Key == "restart.working_agent":
		if new == "resume" {
			return say("bento", "resumes an agent whose turn a quit cut off, at the next start, typing the resume prompt without asking", "")
		}
		if old == "resume" {
			return say("bento", "no longer resumes an agent a quit cut off by itself: it "+lowerFirst(r.ValueLabel(new)), "")
		}
	case r.Key == "restart.resume_prompt":
		return say("bento", "types “"+clip(cmpOr(new, "continue"), 60)+"” into an agent it resumes, without asking", "")
	case r.Type == File:
		when := soundWhen(r)
		if new == "" {
			return say("bento", "plays its built-in sound again "+when, "")
		}
		return say("bento", "plays "+new+" "+when, "it only reads that file")
	case r.Key == "keymap.shortcuts.*":
		if !looser {
			return Lets{}
		}
		action := strings.TrimPrefix(key, "keymap.shortcuts.")
		if info, ok := keymap.Lookup(keymap.Action(action)); ok {
			action = info.Label
		}
		return say("bento", "does "+action+" at once when you press "+new+", with no other press", "")
	case r.Key == "terminal.shell_integration":
		if !looser {
			return say("bento", "starts new shells without its startup file", "")
		}
		return say("bento", "starts new zsh, bash and fish shells with its startup file, which reports each command's end and exit code", "")
	case r.Key == "terminal.secure_prompts":
		if !looser {
			return say("bento", "turns on secure input while a terminal with your keys asks for a password", "")
		}
		return say("other apps on this Mac", "can read the keys you type at a password prompt in bento, as at any other line", "")
	case r.Key == "terminal.secure_keyboard_entry":
		if !looser {
			return say("bento", "keeps secure input on while it is in front: other apps can't read anything you type in it", "")
		}
		return say("other apps on this Mac", "can read what you type in bento again, but at a password prompt", "")
	case r.Key == "terminal.typed_agents":
		if !looser {
			return say("bento", "runs a claude or codex you type in a shell tab exactly as typed", "")
		}
		return say("a claude or codex you type in a shell tab", "starts as bento's agents do: with bento's hooks and tools, behind Agent tabs can, and the space's account", "claude -p, codex exec and the like still run as typed")
	case r.Key == "markdown.remote_images":
		if !looser {
			return say("bento", "no longer fetches a document's images from the web", "")
		}
		return say("bento", "fetches a document's or a diff's images from the web: the servers they're on see each request", "")
	case strings.HasPrefix(r.Key, "editor.language_servers."):
		if !looser {
			return say("bento", "turns off "+r.Label, "")
		}
		what, _ := strings.CutPrefix(strings.TrimSuffix(r.Help, "."), "bento ")
		return say("bento", what, "")
	case r.Key == "review.channels":
		if !looser {
			return say("new agents", "get review comments without Claude Code's channels", "")
		}
		return say("new agents started as plain claude", "get review comments through Claude Code's channel API, which starts them with Claude Code's development-channels flag", "it doesn't skip claude's permission prompts")
	case r.Key == "sandboxing.new_spaces_run_in":
		where := map[string]string{"none": "on your Mac, as you,", "mac": "in the Mac sandbox", "docker": "in Docker", "vm": "in a Private VM"}[new]
		if where == "" {
			return Lets{}
		}
		return say("every new space", "runs its agents "+where+" until it says otherwise", "spaces you have keep theirs")
	case r.Key == "sandboxing.usual_network":
		return say("every new space", "starts with "+r.ValueLabel(new)+" preselected for its network", "spaces you have keep theirs")
	case r.Key == whileKey:
		return whileLets(old, new, looser)
	case strings.HasPrefix(r.Key, "usage.budget") || strings.HasPrefix(r.Key, "usage.rules."):
		return usageLets(r, key, old, new, looser)
	case r.Key == accountNameKey:
		return accountNameLets(old, new)
	case r.Key == macAccountKey:
		return macAccountLets(key, new)
	case r.Key == remEnvNoKeysKey:
		at := strings.TrimPrefix(key, "remote_environments.never_send_keys.")
		if !looser {
			return say("bento", "leaves files with keys or tokens where they are on a move to "+at+", and says so on its sheet", "files committed to git and the agent's sign-in still go")
		}
		return say("bento", "sends files with keys or tokens (.env, credentials, private keys) to "+at+" with a move, as their ticks say", "")
	case r.Key == "opencode.sign_in_in_sandboxes":
		if !looser {
			return say("new OpenCode tabs in sandboxes and on remote environments", "no longer get a copy of OpenCode's sign-ins on this Mac", "copies already made stay there until you remove them")
		}
		return say("every OpenCode tab started in a sandbox or on a remote environment, in every space", "gets a copy of the sign-ins OpenCode keeps on this Mac, kept there until you remove it", "Anthropic's and OpenAI's models still run on bento's accounts")
	case r.Key == "github.viewed_sync":
		if !looser {
			return say("bento", "no longer ticks GitHub's Viewed box with your ✓", "")
		}
		return say("bento", "ticks GitHub's Viewed box on github.com with your ✓, as you, and your ✓ with it", "")
	}
	return Lets{}
}

func say(who, what, not string) Lets { return Lets{Who: who, What: what, Not: not} }

func soundWhen(r Row) string {
	h, _ := strings.CutPrefix(r.Help, "The file played ")
	h, _, _ = strings.Cut(h, ";")
	return strings.TrimSuffix(h, ".")
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var NoLets = map[string]string{}
