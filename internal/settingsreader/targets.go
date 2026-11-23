package settingsreader

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

func sw(key string, need [][]string, also []string, bare bool) target {
	return target{key: key, need: need, also: also, kind: vSwitch, bare: bare}
}

func ch(key string, need [][]string, also []string, choices ...choice) target {
	return target{key: key, need: need, also: also, kind: vChoice, choices: choices}
}

func c(value string, words ...string) choice { return choice{value: value, words: words} }

func n(alts ...[]string) [][]string { return alts }

func l(cs ...string) []string { return cs }

var targets = withVocab(append(appTargets(), spaceTargets()...))

func appTargets() []target {
	fontSize := func(key, area string, base float64) target {
		return target{key: key, kind: vNumber, need: n(l(area, "size"), l(area, "font"), l(area, "text"), l(area, "zoom")),
			also: l("font", "text", "size", "zoom", "lines"), min: core.MinTerminalFontSize, max: core.MaxTerminalFontSize, unit: "pt", step: 1, base: base, emptyOK: true}
	}
	weight := func(key, area string, withDefault bool) target {
		t := ch(key, n(l(area, "weight"), l(area, "font"), l(area, "text")), l("font", "text", "weight"),
			c("Light", "light"), c("Regular", "regular"), c("Medium", "medium"))
		if withDefault {
			t.choices = append(t.choices, c("", "default"))
		}
		return t
	}
	return []target{
		ch("appearance", n(l("appearance"), l("dark"), l("light"), l("auto", "appearance")), l("interface", "colours", "window"),
			c("dark", "dark"), c("light", "light"), c("auto", "auto")),
		ch("interface.font", n(l("interface", "font"), l("interface"), l("ibm plex sans"), l("inter")), l("font", "text"),
			c("Inter", "inter"), c("IBM Plex Sans", "ibm plex sans"), c("", "default")),
		{key: "interface.zoom", kind: vChoice, need: n(l("zoom"), l("interface", "size"), l("interface", "zoom"), l("interface", "text"), l("interface")),
			also: l("interface", "size", "text", "window", "font", "all"), choices: zoomChoices(), ordered: true, numChoices: true, unit: "%"},
		{key: "tabs.close_grace", kind: vChoice, need: n(l("closed tab"), l("close", "tab", "keep"), l("close", "tab", "undo")),
			also: l("keep", "undo", "program", "tab", "close"), choices: []choice{c("off", "never"), c("10"), c("60"), c("300")},
			offValue: "off", numChoices: true, unit: "s"},
		{key: "tabs.close_on_clean_exit", kind: vSwitch, need: n(l("close", "tab", "exit"), l("close", "tab", "program", "finish"), l("close", "tab", "finish", "exit"), l("keep open", "exit"), l("keep open", "program")),
			also: l("program", "finish", "exit", "tab"), on: l("close"), off: l("keep open"), bare: true},
		{key: "tabs.stop_working_agent", kind: vSwitch, need: n(l("close", "tab", "agent"), l("close", "tab", "working"), l("close", "tab", "stop agent")),
			also: l("working", "agent", "finish", "build"), on: l("stop agent"), off: l("let finish")},
		{key: "tabs.shell_titles", kind: vSwitch, need: n(l("title", "shell", "tab")), also: l("program", "commands", "build"),
			on: l("shell name"), off: l("running command")},
		{key: "tabs.agent_titles", kind: vSwitch, need: n(l("title", "agent", "tab")), also: l("session"),
			on: l("agent name"), off: l("session")},
		{key: "agents.sleep_after", kind: vChoice, need: n(l("sleep"), l("wake")), also: l("memory", "idle", "agent"),
			choices:  []choice{c("never", "never", "off"), c("30m", "half hour"), c("1h", "one hour"), c("4h", "four hours"), c("24h", "one day")},
			offValue: "never"},
		{key: "restart.working_agent", kind: vChoice, need: n(l("restart"), l("quit")), also: l("agent", "working", "prompt", "leave"),
			choices: []choice{c("resume", "resume"), c(core.AfterRestartIdle, "idle"), c("mark", "mark")},
			loose:   n(l("resume"))},
		{key: "restart.resume_prompt", kind: vText, need: n(l("resume"), l("resume prompt"), l("restart", "prompt")),
			also: l("prompt", "send", "agent", "restart", "text")},
		{key: "overview.send_pause", kind: vChoice, need: n(l("card", "send"), l("overview", "send")), also: l("keep", "seconds", "overview", "card"),
			choices: pauseChoices(), numChoices: true, unit: "s"},
		{key: "overview.working_pause", kind: vChoice, need: n(l("card", "send", "working"), l("overview", "send", "working")), also: l("keep", "seconds", "agent", "overview", "card"),
			choices: pauseChoices(), numChoices: true, unit: "s"},

		{key: "notifications.sound", kind: vSwitch, need: n(l("sound"), l("mute")), also: l("notify", "agent", "finish", "needs you"), off: l("mute"), bare: true},
		sw("notifications.dock_badge", n(l("dock"), l("badge", "icon")), l("badge", "icon", "count"), true),
		sw("notifications.notice", n(l("notice"), l("notify", "window")), l("notify", "window", "agent", "finish", "needs you"), true),
		sw("notifications.pulse", n(l("pulse"), l("status dot")), l("status dot", "agent"), true),
		sw("notifications.toast", n(l("macos"), l("notify", "background")), l("notify", "background", "window", "agent", "finish", "needs you", "interface"), true),
		sound("notifications.sound_needs_you", "needs you"),
		sound("notifications.sound_finished", "finished"),
		{key: "notifications.sound_finished", kind: vPath, need: n(l("finished sound")), also: l("sound", "play", "notify", "agent"), emptyOK: true},
		sound("notifications.sound_concierge", "concierge"),
		sound("notifications.sound_pull_requests", "pr"),

		ch("keymap.preset", n(l("keymap"), l("prefix"), l("jetbrains"), l("preset", "shortcut")), l("preset", "shortcut"),
			c(keymap.PresetJetBrains, "jetbrains"), c(keymap.PresetPrefix, "prefix")),

		{key: "terminal.block_agent_escape", kind: vSwitch, need: n(l("esc")), also: l("term", "agent", "block", "reach"), on: l("block"), off: l("reach"), bare: true},
		ch("terminal.font", n(l("term"), l("term", "font")), l("font", "text"),
			c("JetBrains Mono", "jetbrains mono"), c("Source Code Pro", "source code pro"), c("", "default")),
		fontSize("terminal.font_size", "term", 13),
		weight("terminal.weight", "term", true),
		{key: "terminal.thickness", kind: vChoice, need: n(l("term", "thick"), l("thick", "text"), l("thick", "font")),
			also: l("text", "font", "lines", "editor", "diff"), choices: thicknessChoices(), ordered: true, numChoices: true, signed: true},
		ch("terminal.colours", n(l("term", "dark"), l("term", "colours"), l("term", "match"), l("term", "appearance")), l("colours", "always", "appearance", "light", "dark"),
			c(core.TerminalColoursDark, "dark", "always"), c(core.TerminalColoursMatch, "match")),
		{key: "terminal.copy_on_select", kind: vSwitch, need: n(l("copy", "select"), l("clipboard", "select")), also: l("term", "text", "clipboard", "copy"), on: l("copy"), bare: true},
		sw("terminal.shell_integration", n(l("shell", "finish"), l("shell", "long", "finish"), l("term", "long", "finish"), l("shell integration")), l("long", "build", "term", "commands", "exit", "program"), true),
		{key: "terminal.offer_rerun", kind: vSwitch, need: n(l("rerun")), also: l("offer", "shell", "tab", "term", "commands", "open", "build", "program"), on: l("offer"), bare: true},

		ch("editor.open_in", n(l("file", "open"), l("open", "new tab"), l("open", "preview"), l("file", "new tab")), l("editor", "file", "open", "tab"),
			c("new_tab", "new tab"), c("preview", "preview")),
		{key: "editor.autosave", kind: vChoice, need: n(l("autosave"), l("save", "auto")), also: l("editor", "file", "save"),
			choices: []choice{c("window", "window change"), c("focus", "focus"), c("delay", "delay"), c("default", "default")}, offValue: "off"},
		{key: "editor.hide_unsaved_dot", kind: vSwitch, need: n(l("unsaved dot")), also: l("tab", "editor"), on: l("hide"), off: l("show")},
		fontSize("editor.font_size", "editor", 13),
		weight("editor.weight", "editor", false),
		{key: "editor.soft_wrap", kind: vChoice, need: n(l("wrap")), also: l("editor", "file", "files", "lines", "long", "all"),
			choices: []choice{c("all", "all", "always"), c("matching", "matching")}, offValue: "off"},
		sw("editor.wrap_indent", n(l("wrap", "indent")), l("lines", "editor"), true),
		sw("editor.word_count", n(l("word count")), l("markdown", "file", "text", "editor", "statusbar"), true),
		ch("markdown.opens_in", n(l("markdown", "open"), l("markdown", "split"), l("markdown", "rendered"), l("markdown", "source")), l("open", "file", "preview"),
			c(core.MDSplit, "split"), c(core.MDRendered, "rendered", "preview"), c(core.MDSource, "source")),
		ch("markdown.face", n(l("markdown", "font"), l("markdown", "serif"), l("markdown", "writer")), l("font", "text", "rendered"),
			c(core.MDFaceBook, "serif"), c(core.MDFaceWriter, "writer"), c(core.MDFaceQuiet, "quiet")),
		{key: "markdown.size", kind: vNumber, need: n(l("markdown", "size"), l("markdown", "text", "size"), l("markdown", "text"), l("markdown", "font")), also: l("text", "font", "rendered", "size"),
			min: core.MDSizeMin, max: core.MDSizeMax, unit: "px", step: 1},
		ch("markdown.width", n(l("markdown", "width"), l("markdown", "full"), l("markdown", "narrow"), l("markdown", "wide")), l("lines", "text", "rendered", "width"),
			c(core.MDWidthNarrow, "narrow"), c(core.MDWidthMedium, "medium"), c(core.MDWidthWide, "wide"), c(core.MDWidthFull, "full")),
		sw("markdown.outline", n(l("outline")), l("markdown", "rendered"), true),
		sw("markdown.images", n(l("markdown", "images", "local"), l("images", "local")), l("rendered", "worktree"), true),
		sw("markdown.remote_images", n(l("images", "remote")), l("markdown", "diff", "rendered", "preview", "open"), true),
		sw("markdown.source_styles", n(l("source", "styles")), l("markdown"), true),
		sw("markdown.smart_lists", n(l("smart lists")), l("markdown", "editor"), true),
		sw("markdown.renumber", n(l("renumber")), l("markdown", "lines"), true),
		{key: "markdown.close_pairs", kind: vSwitch, need: n(l("brackets")), also: l("markdown", "close", "auto", "editor"), on: l("close"), bare: true},
		sw("markdown.paste_link", n(l("paste link")), l("markdown", "select"), true),
		sw("editor.inline_blame", n(l("blame")), l("editor", "lines", "git"), true),
		{key: "editor.usages_popup", kind: vSwitch, need: n(l("usages")), also: l("editor", "popup", "panel"), on: l("popup"), off: l("panel")},
		{key: "editor.find_panel", kind: vSwitch, need: n(l("find in files")), also: l("panel", "dialog", "editor"), on: l("panel"), off: l("dialog")},
		{key: "editor.language_servers.go", kind: vSwitch, need: n(l("gopls"), l("server", "tool go")), also: l("editor", "server", "tool go"), bare: true},
		{key: "editor.language_servers.typescript", kind: vSwitch, need: n(l("vtsls"), l("server", "typescript")), also: l("editor", "server", "typescript"), bare: true},
		{key: "editor.language_servers.rust", kind: vSwitch, need: n(l("rust-analyzer"), l("server", "tool rust")), also: l("editor", "server", "tool rust"), bare: true},
		sw("editor.vim", n(l("vim")), l("editor"), true),
		sw("editor.vim_yanks_only", n(l("yank")), l("vim", "clipboard", "delete", "copy"), true),
		{key: "editor.vim_hints_off", kind: vSwitch, need: n(l("vim", "hints"), l("hints")), also: l("vim", "editor"), on: l("hide", "off"), off: l("show", "on")},

		fontSize("diff.font_size", "diff", 13),
		sw("diff.soft_wrap", n(l("diff", "wrap")), l("lines", "long"), true),
		{key: "diff.live_changes", kind: vChoice, need: n(l("diff", "highlight"), l("diff", "animation"), l("diff", "static"), l("highlight", "agent")),
			also: l("lines", "agent", "highlight", "animation", "add", "diff"), offValue: core.LiveOff,
			choices: []choice{c(core.LiveStatic, "static"), c(core.LiveAnimated, "animation")}},

		{key: "review.group", kind: vChoice, need: n(l("group", "importance"), l("group", "review")), also: l("review", "file", "files", "diff"),
			choices: []choice{c("always", "always"), c("never", "never"), c("above", "above")}, offValue: "never"},
		{key: "review.group_above", kind: vNumber, need: n(l("group", "importance"), l("group", "files")), also: l("review", "file", "files", "above"), min: 1, max: 10000},
		{key: "review.count_folded_reviewed", kind: vSwitch, need: n(l("fold", "reviewed")), also: l("files", "file", "count", "review"), on: l("count"), bare: true},
		sw("review.channels", n(l("channels")), l("review", "comments", "agent", "send"), true),
		reviewRule("identical"), reviewRule("generated"), reviewRule("lock"), reviewRule("vendored"), reviewRule("moved"),
		reviewRule("symlinks"), reviewRule("binary"), reviewRule("fixtures"), reviewRule("whitespace"), reviewRule("deleted"),
		reviewSignal("size"), reviewSignal("churn"), reviewSignal("authors"), reviewSignal("age"), reviewSignal("kind"),

		sw("notifications.pull_requests", n(l("notify", "pr")), nil, true),
		sw("notifications.pull_requests.comments", n(l("notify", "comments"), l("pr", "comments"), l("on", "comments")), l("pr", "notify"), true),
		sw("notifications.pull_requests.bots", n(l("bots")), l("pr", "notify", "comments"), true),
		sw("notifications.pull_requests.reviews", n(l("notify", "reviews"), l("pr", "reviews"), l("on", "reviews")), l("pr", "notify"), true),
		sw("notifications.pull_requests.checks", n(l("checks", "fail")), l("pr", "notify", "branch"), true),
		sw("notifications.pull_requests.weak_checks", n(l("weak checks")), l("checks", "pr", "notify", "merge", "fail"), true),
		sw("notifications.pull_requests.checks_pass", n(l("checks", "pass")), l("pr", "notify", "branch"), true),
		sw("notifications.pull_requests.after_merge", n(l("checks", "after merge"), l("after merge")), l("checks", "notify", "fail", "pr"), true),
		sw("notifications.pull_requests.after_merge_pass", n(l("after merge", "pass")), l("checks", "notify", "pr", "all"), true),
		sw("notifications.pull_requests.after_push", n(l("checks", "after push")), l("notify", "push", "main"), true),
		sw("notifications.pull_requests.review_requests", n(l("review request")), l("pr", "notify", "review"), true),
		ch("pull_requests.badge", n(l("pr", "badge")), l("badge", "worktree"), c("slim", "slim"), c("numbers", "numbers", "full")),
		{key: "pull_requests.suggest", kind: vChoice, need: n(l("suggest", "pr"), l("suggest", "push")), also: l("open", "push", "pr", "new"),
			choices: []choice{c("balloon", "balloon"), c("mark", "mark")}, offValue: "off"},

		{key: "worktrees.behind", kind: vChoice, need: n(l("behind")), also: l("commits", "main", "worktree", "show", "count"),
			choices: []choice{c("always", "always"), c("never", "never"), c("above", "above")}, offValue: "never"},
		{key: "worktrees.behind_above", kind: vNumber, need: n(l("behind")), also: l("commits", "main", "worktree", "count", "above"), min: 1, max: 10000},
		sw("worktrees.show_ahead", n(l("ahead")), l("commits", "worktree", "behind", "main"), true),
		{key: "worktrees.merged", kind: vChoice, need: n(l("merged", "dim"), l("merged", "leave")), also: l("worktree", "show"),
			choices: []choice{c("dim", "dim"), c("leave", "leave")}, offValue: "leave"},
		{key: "spaces.hide_merged", kind: vSwitch, need: n(l("merged")), also: l("worktree", "pr"), on: l("hide"), off: l("show")},
		{key: "spaces.hide_no_agents", kind: vSwitch, need: n(l("no agents")), also: l("worktree"), on: l("hide"), off: l("show")},
		{key: "worktrees.fetch_main", kind: vSwitch, need: n(l("fetch")), also: l("main", "background", "git"), on: l("fetch"), bare: true},
		{key: "worktrees.merge_prompt", kind: vText, need: n(l("merge", "prompt")), also: l("agent", "main")},
		sw("worktrees.uncommitted_count", n(l("uncommitted")), l("file", "files", "count", "worktree"), true),
		{key: "worktrees.uncommitted_hide_working", kind: vSwitch, need: n(l("uncommitted", "working")), also: l("file", "files", "count", "agent", "worktree"), on: l("hide"), off: l("show")},
		sw("worktrees.remove_in_background", n(l("remove", "background"), l("delete", "background")), l("worktree", "file", "files"), true),
		sw("push.reuse_connection", n(l("connection")), l("push", "origin"), true),
		sw("push.check_origin", n(l("origin", "push")), l("fetch"), true),
		sw("push.show_output", n(l("push", "output")), l("git"), true),

		{key: "sandboxing.new_spaces_run_in", kind: vChoice, need: n(l("new spaces")), also: l("sandbox", "default", "run in"),
			choices: []choice{c("vm", "vm"), c("docker", "docker"), c("mac", "mac sandbox"), c("none", "no sandbox")}},
		{key: "sandboxing.usual_network", kind: vChoice, need: n(l("network", "new sandbox"), l("new sandbox"), l("preselect"), l("network", "new spaces")),
			also: l("sandbox", "default"), choices: []choice{c("ask", "ask"), c("no-local", "internet"), c("open", "open net"), c("host", "host net")}},

		sw("github.viewed_sync", n(l("viewed")), l("github", "checkbox", "file", "pr"), true),
		{key: "github.clone_folder", kind: vPath, need: n(l("clone")), also: l("folder", "repo", "path")},
		ch("github.clone_name", n(l("clone", "title"), l("clone", "owner"), l("clone", "repo name"), l("clone")), l("folder", "title", "owner", "repo"),
			c("repo", "repo name", "repo"), c("owner-repo", "owner-repo"), c("owner/repo", "owner/repo")),

		{key: "search.read_sentences", kind: vSwitch, need: n(l("interpret"), l("search", "commands"), l("read", "commands")), also: l("search", "commands", "text"), on: l("interpret", "read"), bare: true},
		{key: "search.keep_log", kind: vSwitch, need: n(l("log", "commands"), l("log")), also: l("commands", "search", "keep", "save"), on: l("save", "keep", "log"), bare: true},

		sw("usage.show", n(l("usage", "statusbar"), l("usage", "show"), l("usage", "hide")), l("statusbar"), false),
		ch("usage.compact", n(l("usage", "compact"), l("compact", "statusbar"), l("usage", "all windows")), l("statusbar"), c("true", "compact"), c("false", "all windows")),
		{key: "usage.warn", kind: vNumber, need: n(l("warn")), also: l("usage", "percent", "threshold"), min: 1, max: 100, unit: "%"},
		{key: "usage.alert", kind: vNumber, need: n(l("alert")), also: l("usage", "percent", "threshold"), min: 1, max: 100, unit: "%"},
		sw("usage.alerts", n(l("usage", "alert", "threshold"), l("usage", "alert")), l("threshold", "notify"), false),
		sw("usage.pace", n(l("pace")), l("usage", "weekly"), true),
		sw("usage.reset", n(l("reset", "usage"), l("reset", "window")), l("usage", "weekly"), true),
		{key: "usage.sound", kind: vPath, need: n(l("sound", "usage"), l("sound", "alert")), also: l("play", "usage", "alert"), emptyOK: true, loose: n(l("sound"))},
		sw("usage.shares", n(l("share", "usage"), l("share", "agent")), l("weekly", "usage", "agent"), true),
	}
}

func reviewRule(name string) target {
	concept := "rule " + name
	return target{key: "review.rules." + name, kind: vChoice, need: n(l(concept)), also: l("file", "files", "review", "fold", "lower", "diff"),
		choices: []choice{c("fold", "fold"), c("lower", "lower")}, offValue: "off"}
}

func reviewSignal(name string) target {
	return sw("review.signals."+name, n(l("signal "+name)), l("review", "score", "count", "file", "files"), true)
}

func sound(key, what string) target {
	return target{key: key, kind: vPath, need: n(l("sound", what), l("play", what)), also: l("sound", "play", "notify", "agent"), emptyOK: true}
}

func zoomChoices() []choice {
	var out []choice
	for z := core.MinInterfaceZoom; z <= core.MaxInterfaceZoom; z += core.InterfaceZoomStep {
		out = append(out, c(strconv.Itoa(z)))
	}
	return out
}

func pauseChoices() []choice {
	r, _ := appsettings.Find("overview.send_pause")
	var out []choice
	for _, x := range r.Choices {
		out = append(out, c(x.Value))
	}
	return out
}

func thicknessChoices() []choice {
	var out []choice
	for th := core.MinTerminalThickness; th <= core.MaxTerminalThickness; th++ {
		out = append(out, c(strconv.Itoa(th)))
	}
	return out
}

func spaceTargets() []target {
	sp := func(t target) target { t.space = true; return t }
	var out []target
	add := func(ts ...target) {
		for _, t := range ts {
			out = append(out, sp(t))
		}
	}
	add(
		target{key: "agent.command", kind: vChoice, need: n(l("agent kind")), also: l("agent", "run", "commands"),
			choices: []choice{c("codex", "codex"), c("claude", "claude")}},
		target{key: "agent.effort", kind: vChoice, need: n(l("effort"), l("try harder")), also: l("agent", "high", "low", "max", "xhigh", "medium"),
			choices: []choice{c("low", "low"), c("medium", "medium"), c("high", "high"), c("xhigh", "xhigh"), c("max", "max")}, ordered: true},
		target{key: "run", kind: vCommand, need: n(l("run button")), also: l("commands", "build")},
		target{key: "sandbox.runs-in", kind: vChoice, need: n(l("run in"), l("sandbox"), l("no sandbox"), l("vm"), l("docker"), l("mac sandbox")),
			also:    l("agent", "sandbox", "run in"),
			choices: []choice{c("vm", "vm"), c("docker", "docker"), c("mac", "mac sandbox"), c("none", "no sandbox")}},
		target{key: "sandbox.network", kind: vChoice, need: n(l("network"), l("listed"), l("host net"), l("open net"), l("internet")),
			also:    l("agent", "sandbox", "network", "reach", "can", "port"),
			choices: []choice{c("listed", "listed"), c("no-local", "internet"), c("open", "open net"), c("host", "host net")}},
		target{key: "sandbox.except", kind: vList, need: n(l("reach"), l("except"), l("postgres")), also: l("agent", "postgres", "port", "can", "network", "local"),
			item: exceptItem},
		target{key: "sandbox.ports", kind: vList, need: n(l("expose"), l("expose", "port")), also: l("port", "sandbox"), item: portItem},
		target{key: "sandbox.docker", kind: vSwitch, need: n(l("docker inside")), also: l("sandbox", "agent", "docker", "can"), bare: true, yes: "socket", no: "none"},
		target{key: "sandbox.allow-sudo", kind: vSwitch, need: n(l("sudo")), also: l("agent", "sandbox", "can"), bare: true},
		target{key: "sandbox.git", kind: vChoice, need: n(l("git", "commit"), l("can", "commit"), l("git", "read only"), l("git", "hide")),
			also: l("agent", "git", "can", "sandbox"), choices: []choice{c("commit", "commit"), c("read-only", "read only"), c("hidden", "hide")}},
		target{key: "sandbox.main-checkout", kind: vChoice, need: n(l("main checkout")), also: l("git", "commit", "agent", "can", "always"),
			choices: []choice{c("allowed", "can"), c("allowed", "always"), c("asks", "ask")}},
		target{key: "sandbox.worktrees", kind: vChoice, need: n(l("other worktrees")), also: l("agent", "show", "read", "can"),
			choices: []choice{c("read", "read only", "read"), c("write", "write"), c("hidden", "hide")}, offValue: "hidden"},
		target{key: "sandbox.home", kind: vChoice, need: n(l("home config")), also: l("agent", "share"),
			choices: []choice{c("live", "live"), c("shared", "shared copy"), c("none", "neg")}},
		target{key: "sandbox.skills", kind: vChoice, need: n(l("skills")), also: l("agent", "read", "write", "can", "home config"),
			choices: []choice{c("write", "write"), c("read", "read only", "read"), c("off", "neg")}, offValue: "off"},
		target{key: "sandbox.tools", kind: vChoice, need: n(l("bento tools")), also: l("agent", "can"),
			choices: []choice{c("all", "all spaces"), c("space", "this space")}, offValue: "off"},
		target{key: "sandbox.limits.memory-mb", kind: vNumber, need: n(l("memory")), also: l("agent", "sandbox"), unit: "mb", min: 256, max: 1 << 20, base: 4096, notVM: true},
		target{key: "sandbox.limits.cpus", kind: vNumber, need: n(l("cpu")), also: l("agent", "sandbox"), unit: "cpu", min: 1, max: 256, step: 2, base: 2, notVM: true},
		target{key: "sandbox.limits.memory-percent", kind: vNumber, need: n(l("memory", "percent")), also: l("agent", "sandbox"), unit: "%", min: 1, max: 100, notVM: true},
		target{key: "sandbox.limits.cpus-percent", kind: vNumber, need: n(l("cpu", "percent"), l("all cpu")), also: l("agent", "sandbox", "cpu"), unit: "%", min: 1, max: 100, notVM: true,
			fixed: []choice{c("100", "all cpu")}},
		target{key: "sandbox.vm.cpus", kind: vNumber, need: n(l("vm", "cpu")), also: l("agent"), unit: "cpu", min: 1, max: 256, step: 2, base: 4, vm: true},
		target{key: "sandbox.vm.memory-gb", kind: vNumber, need: n(l("vm", "memory")), also: l("agent"), unit: "gb", min: 1, max: 1024, base: 8, vm: true},
		target{key: "sandbox.vm.disk-gb", kind: vNumber, need: n(l("disk"), l("vm", "disk")), also: l("agent", "vm"), unit: "gb", min: 1, max: 1 << 14, base: 64, vm: true},
		target{key: "sandbox.vm.stop-after-min", kind: vNumber, need: n(l("vm", "vm stop")), also: l("agent", "idle"), unit: "min", min: 1, max: 10000, vm: true},
		target{key: "packages", kind: vList, need: n(l("add", "package"), l("add", "image"), l("package")), also: l("image", "sandbox"), item: packageItem},
		target{key: "worktree.on-create", kind: vCommand, need: n(l("worktree", "created"), l("created")), also: l("worktree", "run", "commands")},
		target{key: "worktree.on-remove", kind: vCommand, need: n(l("worktree", "removed"), l("removed")), also: l("worktree", "run", "commands")},
		target{key: "worktree.path", kind: vPath, need: n(l("worktree")), also: l("path", "folder", "new")},
		target{key: "sandbox.extras", kind: vList, need: n(l("gpu"), l("webkit")), also: l("sandbox", "agent", "can"), item: extraItem},
		target{key: "sandbox.setup", kind: vCommand, need: n(l("setup")), also: l("sandbox", "agent", "run", "commands")},
		target{key: "sandbox.env.*", kind: vEnv, need: n(l("env")), also: l("agent", "sandbox", "add")},
	)
	for _, t := range tools.Catalogue {
		concept := "tool " + t.Name
		if _, ok := lexicon[concept]; !ok {
			continue
		}
		add(target{key: "tools." + t.Name, kind: vVersion, need: n(l(concept, "version"), l(concept, "latest"), l(concept, "lts"), l(concept)),
			also: l("version", "latest", "lts", "agent", "up", "build")})
	}
	return out
}

func exceptItem(wi *wish) (string, []int) {
	for i, t := range wi.toks {
		if t.kind == tAddr {
			return t.raw, []int{i}
		}
	}
	for i, t := range wi.toks {
		if t.kind == tNum && !t.signed && t.unit == "" && t.n >= 1 && t.n <= 65535 && t.n == float64(int(t.n)) {
			return "host.docker.internal:" + strconv.Itoa(int(t.n)), []int{i}
		}
	}
	return "", nil
}

func portItem(wi *wish) (string, []int) {
	for i, t := range wi.toks {
		if t.kind == tNum && !t.signed && t.unit == "" && t.n >= 1 && t.n <= 65535 && t.n == float64(int(t.n)) {
			return strconv.Itoa(int(t.n)), []int{i}
		}
	}
	return "", nil
}

func packageItem(wi *wish) (string, []int) {
	found, at := "", -1
	for i, t := range wi.toks {
		if t.kind != tWord || t.spaceName != "" || t.used || stopwords[t.w] || t.fixed {
			continue
		}
		if !packageName(t.raw) {
			continue
		}
		if at >= 0 {
			return "", nil
		}
		found, at = strings.ToLower(t.raw), i
	}
	if at < 0 {
		return "", nil
	}
	return found, []int{at}
}

func packageName(s string) bool {
	if len(s) < 2 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '+') {
			return false
		}
	}
	return true
}

func extraItem(wi *wish) (string, []int) {
	switch {
	case wi.plain("gpu") && !wi.present("webkit"):
		return "gpu", nil
	case wi.plain("webkit") && !wi.present("gpu"):
		return "webkit", nil
	}
	return "", nil
}

var shortcutTargets []target

func buildShortcuts() {
	seen := map[string]int{}
	var out []target
	for _, a := range keymap.Actions {
		if a.ID == keymap.Prefix {
			continue
		}
		var need []string
		for _, w := range strings.Fields(fold(a.Label)) {
			w = strings.Trim(w, "…().,/")
			if w == "" || stopwords[w] {
				continue
			}
			cs := wordConcepts(w)
			if len(cs) == 0 {
				cs = []string{"w:" + w}
			}
			need = appendOnce(need, cs[0])
		}
		if len(need) == 0 {
			continue
		}
		sig := strings.Join(need, "+")
		seen[sig]++
		out = append(out, target{key: "keymap.shortcuts." + string(a.ID), kind: vChord, need: n(need), also: l("shortcut", "keymap", "reset", "default", "remove", "off"), words: true})
	}
	var keep []target
	for _, t := range out {
		if seen[strings.Join(t.need[0], "+")] == 1 {
			keep = append(keep, t)
		}
	}
	shortcutTargets = withVocab(keep)
}

func withVocab(ts []target) []target {
	for i := range ts {
		t := &ts[i]
		t.vocab = map[string]bool{}
		for _, alt := range t.need {
			for _, c := range alt {
				t.vocab[c] = true
			}
		}
		for _, list := range [][]string{t.also, t.on, t.off} {
			for _, c := range list {
				t.vocab[c] = true
			}
		}
		for _, ch := range t.choices {
			for _, w := range ch.words {
				t.vocab[w] = true
			}
		}
		for _, alt := range t.loose {
			for _, c := range alt {
				t.vocab[c] = true
			}
		}
		switch t.kind {
		case vNumber, vChoice:
			for _, c := range []string{"up", "down", "much", "little", "percent", "seconds"} {
				t.vocab[c] = true
			}
		}
	}
	return ts
}
