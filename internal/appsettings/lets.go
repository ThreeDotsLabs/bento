package appsettings

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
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
			return say("bento", "resumes agents interrupted by quitting on the next launch, typing the resume prompt without asking", "")
		}
		if old == "resume" {
			return say("bento", "no longer auto-resumes interrupted agents: "+lowerFirst(r.ValueLabel(new)), "")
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
		return say("bento", "runs "+action+" immediately when you press "+new, "")
	case r.Key == "terminal.shell_integration":
		if !looser {
			return say("bento", "starts new shells without bento's startup file", "")
		}
		return say("bento", "starts new zsh, bash, and fish shells with bento's startup file to report command exit codes", "")
	case r.Key == "terminal.secure_prompts":
		if !looser {
			return say("bento", "turns on secure input when a terminal with keyboard focus prompts for a password", "")
		}
		return say("other apps on this Mac", "can read what you type at password prompts in bento", "")
	case r.Key == "terminal.secure_keyboard_entry":
		if !looser {
			return say("bento", "keeps secure input on while bento is in front so other apps can't read your keystrokes", "")
		}
		return say("other apps on this Mac", "can read what you type in bento again, except at password prompts", "")
	case r.Key == "terminal.typed_agents":
		if !looser {
			return say("bento", "runs claude, codex, or opencode typed in a shell tab as typed", "")
		}
		return say("a claude or codex you type in a shell tab", "starts as a bento agent tab (with hooks, tools, and the space's account)", "claude -p, codex exec and similar commands still run as typed")
	case r.Key == "markdown.remote_images":
		if !looser {
			return say("bento", "no longer fetches a document's images from the web", "")
		}
		return say("bento", "fetches remote images in documents and diffs; image hosts see those requests", "")
	case strings.HasPrefix(r.Key, "editor.language_servers."):
		if !looser {
			return say("bento", "turns off "+r.Label, "")
		}
		id := strings.TrimPrefix(r.Key, "editor.language_servers.")
		for _, l := range lang.ServerGroups() {
			if l.ID == id {
				return say("bento", "runs "+lang.TitleOf(l.Server)+" for "+lang.GroupName(l)+"'s ⌘B, implementations and usages, and offers to install it", "")
			}
		}
		return say("bento", "turns on "+r.Label, "")
	case r.Key == "review.channels":
		if !looser {
			return say("new agents", "get review comments without Claude Code's channels", "")
		}
		return say("new agents started as plain claude", "get review comments through Claude Code's channel API, which starts them with Claude Code's development-channels flag", "does not skip claude's permission prompts")
	case r.Key == "sandboxing.new_spaces_run_in":
		where := map[string]string{"none": "on your Mac, as you,", "mac": "in the Mac sandbox", "docker": "in Docker", "vm": "in a Private VM"}[new]
		if where == "" {
			return Lets{}
		}
		return say("every new space", "runs its agents "+where+" unless the space sets another", "existing spaces keep theirs")
	case r.Key == mcpThroughKey:
		if !looser {
			return say("every agent in every space", "reaches its MCP servers through bento again from its next start: bento keeps the sign-ins in the Keychain and holds writes on a card", "")
		}
		return say("every agent in every space, now and later", "signs in to its MCP servers itself and calls them directly from its next start: the token stays inside its sandbox, writes wait on no card and bento logs no call", "bento's own tools, GitHub and what you keep with bento stay through bento")
	case r.Key == mcpKeepKey:
		if !looser {
			return say("bento", "keeps "+new+" through bento while agents go on their own", "")
		}
		return say("every agent in every space", "reaches what you no longer keep with bento on its own, signing in itself", "")
	case r.Key == "sandboxing.usual_network":
		return say("every new space", "uses "+r.ValueLabel(new)+" as the default network choice", "existing spaces keep theirs")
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
			return say("bento", "skips files with keys or tokens when moving worktrees to "+at, "files committed to git and the agent's sign-in still go")
		}
		return say("bento", "copies selected files with keys or tokens (.env, credentials, private keys) when moving worktrees to "+at, "")
	case r.Key == codeHostKindKey:
		if !looser {
			return Lets{}
		}
		return say("Bento", "reads "+name(codeHostKindKey, key)+" as a GitLab and sends it the token in GITLAB_TOKEN, if you set one", "it signs in with nothing else: a token of yours for it is pasted in Settings › GitLab")
	case r.Key == "opencode.sign_in_in_sandboxes":
		if !looser {
			return say("new OpenCode tabs in sandboxes and on remote environments", "no longer get a copy of the API keys OpenCode has on this Mac", "existing copies stay until you remove them; your OpenCode account still works in sandboxes on this Mac")
		}
		return say("every OpenCode tab started in a sandbox or on a remote environment, in every space", "gets a copy of the API keys OpenCode has on this Mac, kept there until removed", "GitHub Copilot and ChatGPT sign-ins aren't copied; Anthropic and OpenAI models still use bento's accounts")
	case r.Key == "github.viewed_sync":
		if !looser {
			return say("bento", "no longer ticks GitHub's Viewed box with your ✓", "")
		}
		return say("bento", "syncs your reviewed checkmarks with GitHub's Viewed boxes in both directions", "")
	}
	return Lets{}
}

func say(who, what, not string) Lets { return Lets{Who: who, What: what, Not: not} }

func soundWhen(r Row) string {
	switch r.Key {
	case "notifications.sound_needs_you":
		return "when an agent needs you"
	case "notifications.sound_finished":
		return "when an agent finishes"
	case "notifications.sound_concierge":
		return "when the Concierge writes"
	case "notifications.sound_pull_requests":
		return "for news about your pull requests"
	case "usage.sound":
		return "with a usage alert"
	}
	return ""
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
