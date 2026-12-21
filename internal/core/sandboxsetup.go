package core

type SandboxSetup struct {
	HomeLabels []string
	Home       func(h HomeMode, space string) string
	Skills     func(SkillsMode) string
	Hears      func(HomeMode, SkillsMode) string
}

var opencodeSandboxSetup = SandboxSetup{
	HomeLabels: []string{"Nothing", "~/.config/opencode", "~/.config/opencode, live"},
	Home: func(h HomeMode, space string) string {
		conversations := " OpenCode's conversations in " + space + " are kept apart from this Mac's, and bento copies each one to this Mac's OpenCode."
		if h == HomeNone {
			return "Nothing from ~/.config/opencode on this Mac, its skills included." + conversations
		}
		words := "Read-only from ~/.config/opencode on this Mac: its agents, commands, plugins and AGENTS.md, and opencode.json without keys." + conversations
		if h == HomeShared {
			return "For OpenCode, the same as ~/.config/opencode, live. " + words
		}
		return words
	},
	Skills: func(m SkillsMode) string {
		switch m {
		case SkillsOff:
			return "OpenCode's skills in ~/.config/opencode on this Mac stay out: only the project's own."
		case SkillsWrite:
			return "OpenCode's skills in ~/.config/opencode on this Mac, read-only: OpenCode's can't be written from a sandbox."
		}
		return "OpenCode's skills in ~/.config/opencode on this Mac, read-only."
	},
	Hears: func(h HomeMode, m SkillsMode) string {
		const conversations = " Your conversations are your space's own; bento copies each to the Mac's OpenCode."
		if h == HomeNone {
			return "In your sandbox your OpenCode setup is bento's folder for the space, with nothing of the Mac's, its skills included." + conversations
		}
		skills := " The Mac's OpenCode skills are there too, read-only."
		if m == SkillsOff {
			skills = " The Mac's OpenCode skills aren't (Skills from your home folder: Off)."
		}
		return "In your sandbox your OpenCode setup is bento's folder for the space: the Mac's opencode.json without its keys, its other settings linked read-only and live." + skills + conversations
	},
}
