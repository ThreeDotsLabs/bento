package ui

import (
	"maps"
	"slices"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type conciergeSettings struct {
	command, tools, args widget.Editor
	provider             core.AgentKind
	providers            [2]widget.Clickable
	account              core.ID
	accountMenu          menu
	files                [3]widget.Clickable
	filesOn              int
	agents               [3]widget.Clickable
	agentsOn             int
	allow                map[core.ApprovalKind]bool
	allowBtns            map[core.ApprovalKind]*[2]widget.Clickable
	askFirst             [2]widget.Clickable
	askFirstOn           bool
	blocked              widget.Clickable
	blockedOpen          bool
	instructions         widget.Clickable
	reset                widget.Clickable
	list                 widget.List
}

var (
	filesChoices  = []core.FilesAccess{core.FilesAllow, core.FilesAsk, core.FilesOff}
	agentsChoices = []core.AgentAccess{core.AgentsNone, core.AgentsRead, core.AgentsReadAsk}
	askKinds      = []struct {
		kind       core.ApprovalKind
		name, what string
	}{
		{core.KindCreateWorktree, "create_worktrees", "new worktree and agent with a prompt"},
		{core.KindMoveChanges, "move_changes", "uncommitted files to another worktree"},
		{core.KindSendPrompt, "send_prompts", "type a prompt into another agent"},
		{core.KindSetSetting, "set_settings", "fonts, notifications, review, usage and the trees: the keys get_settings lists"},
		{core.KindReviewRule, "set_review_rules", "review rules and patterns, personal file only"},
		{core.KindRename, "rename", "tabs and spaces"},
		{core.KindCloseTab, "close_tabs", "tabs, by agent or tab"},
	}
	alwaysKinds = []struct{ name, what string }{
		{"comment", "posts to GitHub as you, where it cannot be taken back"},
		{"remove_worktrees", "removes checkouts and their agents, with Undo; an agent at Read proposes only its own worktree and the ones it made from it, never the main checkout"},
		{"kill_agents", "stops agents and closes their tabs"},
		{"merge_pull_request", "merges on GitHub, or disables auto-merge"},
		{"set_space_file", "rewrites .bento/space.yml, whose scripts run on your Mac"},
	}
	notAvailable = []struct{ what, why string }{
		{"Task tabs with a shell line", "that is running commands"},
		{"Channels (Settings › Review)", "adds a --dangerously-… flag"},
		{"GitHub sign-in and tokens", "credentials"},
		{"Sound file paths", "the app would open any file"},
		{"Settings › Concierge", "the Concierge would widen its own reach"},
		{"The Review rules in the shared .bento/space.yml", "committed for everyone; patterns go to space.local.yml"},
	}
	configureKinds = []struct{ name, what string }{
		{"propose_space", "a new space, from a folder or a git link; nothing is made before you approve"},
		{"propose_permission", "what a space's agents may do with an MCP server"},
		{"commit", "a team change: .bento/space.yml in a space's main checkout, nothing else; you push"},
	}
	proposeSettingsWhat   = "every Settings row of This Mac and each space; never this page, Beta, Permissions' rules for every space or a secret's value (you paste it)"
	notAvailableConfigure = []struct{ what, why string }{
		{"Task tabs with a shell line", "that is running commands"},
		{"Settings › Concierge and Beta", "the Concierge would widen its own reach"},
		{"Rules for every agent in every space", "yours, in Settings › Permissions; a space's own go through propose_permission"},
		{"Secrets' values", "you paste them on the card; the Concierge names the key only"},
		{"Accounts, GitHub and MCP sign-ins", "credentials: yours, by hand"},
	}
)

func (s *conciergeSettings) seed(st core.ConciergeSettings) {
	s.provider, s.account = st.Provider, st.Account
	for ed, text := range map[*widget.Editor]string{&s.command: st.Command, &s.tools: strings.Join(st.Tools, ", "), &s.args: st.Args} {
		ed.SingleLine = true
		ed.SetText(text)
	}
	s.filesOn = max(slices.Index(filesChoices, st.Files), 0)
	s.agentsOn = max(slices.Index(agentsChoices, st.Agents), 0)
	s.askFirstOn = st.AskFirst
	s.allow = maps.Clone(st.Allow)
	if s.allow == nil {
		s.allow = map[core.ApprovalKind]bool{}
	}
	s.allowBtns = map[core.ApprovalKind]*[2]widget.Clickable{}
	s.list.Axis = layout.Vertical
}

func (s *conciergeSettings) staged() core.ConciergeSettings {
	var tools []string
	for _, t := range strings.FieldsFunc(s.tools.Text(), func(r rune) bool { return r == ',' || r == ' ' }) {
		if t = strings.TrimSpace(t); t != "" {
			tools = append(tools, t)
		}
	}
	allow := map[core.ApprovalKind]bool{}
	for k, v := range s.allow {
		if v {
			allow[k] = true
		}
	}
	if len(allow) == 0 {
		allow = nil
	}
	return core.ConciergeSettings{
		Provider: s.provider,
		Account:  s.account,
		Command:  strings.TrimSpace(s.command.Text()),
		Files:    filesChoices[s.filesOn],
		Tools:    tools,
		Args:     strings.TrimSpace(s.args.Text()),
		Allow:    allow,
		Agents:   agentsChoices[s.agentsOn],
		AskFirst: s.askFirstOn,
	}
}

func sameConcierge(a, b core.ConciergeSettings) bool {
	return a.Provider == b.Provider && a.Account == b.Account && a.Command == b.Command && a.Files == b.Files && slices.Equal(a.Tools, b.Tools) && a.Args == b.Args &&
		maps.Equal(a.Allow, b.Allow) && a.Agents == b.Agents && a.AskFirst == b.AskFirst
}

func (u *UI) conciergeAccountPicker(s *conciergeSettings, kind core.AgentKind) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		def, _ := u.state.DefaultAccount(kind)
		label := "Default · " + def.Name
		missing := false
		if s.account != "" {
			if acc, ok := u.state.Account(s.account); ok && acc.Agent == kind {
				label = acc.Name
			} else {
				label, missing = "Account unavailable · choose another", true
			}
		}
		s.accountMenu.area.Activation = pointer.ButtonPrimary
		s.accountMenu.area.AbsolutePosition = true
		s.accountMenu.width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return s.accountMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if missing {
				border = theme.Danger
			}
			return u.area("settings:concierge-account", func(gtx layout.Context) layout.Dimensions {
				return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, u.icons.dropdown, theme.IconChevron) }))
				})
			})(gtx)
		}, func() []menuItem {
			items := []menuItem{{id: "concierge-account:default", label: "Use " + kind.Display() + " default", hint: def.Name, ticked: s.account == "", action: func() { s.account = "" }}, separator()}
			for _, acc := range u.state.MacAccounts(kind) {
				items = append(items, menuItem{id: "concierge-account:" + string(acc.ID), label: acc.Name, hint: u.accountMenuHint(acc), ticked: s.account == acc.ID, action: func() { s.account = acc.ID }})
			}
			return items
		})
	}
}

func (s *conciergeSettings) risky() []string {
	var out []string
	for _, t := range s.staged().Tools {
		if slices.Contains(core.RiskyTools, t) {
			out = append(out, t)
		}
	}
	return out
}

func (u *UI) conciergePage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.concierge
	for i, kind := range []core.AgentKind{core.AgentClaude, core.AgentCodex} {
		if s.providers[i].Clicked(gtx) {
			old := s.staged().AgentKind()
			s.provider = kind
			if old != kind {
				s.account = ""
				if command := strings.TrimSpace(s.command.Text()); command == "claude" || command == "codex" {
					s.command.SetText(kind.Name())
				}
			}
		}
	}
	for i := range s.files {
		if s.files[i].Clicked(gtx) {
			s.filesOn = i
		}
	}
	for i := range s.agents {
		if s.agents[i].Clicked(gtx) {
			s.agentsOn = i
		}
	}
	for i := range s.askFirst {
		if s.askFirst[i].Clicked(gtx) {
			s.askFirstOn = i == 1
		}
	}
	for _, k := range askKinds {
		btns := s.allowButtons(k.kind)
		if btns[0].Clicked(gtx) {
			s.allow[k.kind] = false
		}
		if btns[1].Clicked(gtx) {
			s.allow[k.kind] = true
		}
	}
	if s.blocked.Clicked(gtx) {
		s.blockedOpen = !s.blockedOpen
	}
	if s.reset.Clicked(gtx) {
		s.seed(core.ConciergeSettings{})
	}
	if s.instructions.Clicked(gtx) && u.conciergeSrc != nil {
		if dir := u.conciergeSrc.Concierge().Dir; dir != "" {
			u.openInBento(conciergeInstructions(dir), 0)
		}
	}
	b := u.newRows(pageConcierge)
	u.conciergeRows(b)
	return u.layoutRows(gtx, b)
}

func (s *conciergeSettings) allowButtons(k core.ApprovalKind) *[2]widget.Clickable {
	btns, ok := s.allowBtns[k]
	if !ok {
		btns = &[2]widget.Clickable{}
		s.allowBtns[k] = btns
	}
	return btns
}

func (u *UI) conciergeRows(b *pageRows) {
	s := &u.settings.concierge
	var status struct {
		version, line, dir string
	}
	if u.conciergeSrc != nil {
		st := u.conciergeSrc.Concierge()
		status.version, status.dir = st.Version, st.Dir
		status.line = u.conciergeSrc.ConciergeLine(s.staged())
	}
	row := func(id, label string, content layout.Widget) {
		b.widget(8, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(140), gtx.Dp(140)
					return u.label(theme.FontUI, theme.TextSize, theme.TextDim, label).Layout(gtx)
				}),
				layout.Flexed(1, content),
			)
		})
		b.entry(id, label)
	}
	input := func(id string, ed *widget.Editor, hint string, width int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Constraints.Max.X, gtx.Dp(unitDp(width)))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := material.Editor(u.th.Theme, ed, hint)
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
				return u.area(id, es.Layout)(gtx)
			})
		}
	}
	side := func(w layout.Widget, text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(w),
				hspace(10),
				layout.Flexed(1, u.noteColour(text, theme.TextDim)),
			)
		}
	}
	under := func(text string) {
		b.widget(0, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 140}.Layout(gtx, u.noteColour(text, theme.TextDim))
		})
	}
	version := status.version
	if version == "" {
		version = "not checked yet (the Concierge window checks it)"
	}
	risky := s.risky()

	b.section("launch", "Launch")
	b.note("How the app starts the Concierge. The Concierge cannot read or change this page.")
	kind := s.staged().AgentKind()
	row("settings:concierge-provider", "Agent", func(gtx layout.Context) layout.Dimensions {
		return u.segmented(gtx, "settings:concierge-provider", []*widget.Clickable{&s.providers[0], &s.providers[1]}, []string{"Claude Code", "Codex"}, []string{"claude", "codex"}, max(slices.Index([]core.AgentKind{core.AgentClaude, core.AgentCodex}, kind), 0))
	})
	row("settings:concierge-account", "Account", u.conciergeAccountPicker(s, kind))
	under("The selected account pays for the Concierge through bento's proxy. Default follows this agent type when a conversation starts; running conversations keep their account until you switch it.")
	row("settings:concierge-command", "Command", side(input("settings:concierge-command", &s.command, kind.Name(), 300), "Runs on this Mac, not the space's agent command."))
	row("", kind.Display(), u.area("settings:concierge-version", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, version).Layout))
	row("settings:concierge-files:allow", "Project files", side(func(gtx layout.Context) layout.Dimensions {
		return u.segmented(gtx, "settings:concierge-files", []*widget.Clickable{&s.files[0], &s.files[1], &s.files[2]}, []string{"Allow", "Ask", "Off"}, []string{"allow", "ask", "off"}, s.filesOn)
	}, "Read files in every space's repository."))
	filesNote := "Allow: never asks. Ask: Claude Code asks in the chat the first time. Off: it splits work without looking at code."
	if kind == core.AgentCodex {
		filesNote = "Allow: reads without asking. Ask: bento asks before opening files; allow once or until you quit. Off: it splits work without looking at code."
	}
	under(filesNote)
	toolsNote := "Additional Claude Code tool names, comma-separated."
	argsHint := "--model opus"
	if kind == core.AgentCodex {
		toolsNote = "Extra native tools are unavailable for Codex's restricted Concierge. Clear this field to use its supported tool set."
		argsHint = "--model your-model"
	}
	row("settings:concierge-tools", "Other tools", side(input("settings:concierge-tools", &s.tools, "none", 300), toolsNote))
	if len(risky) > 0 {
		b.widget(4, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 140}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
				return u.box(gtx, theme.Danger, theme.DiffDelBg, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(14)) }),
						hspace(8),
						layout.Flexed(1, u.area("settings:concierge-risky", u.noteColour(
							"With "+strings.Join(risky, ", ")+", the Concierge can act without asking you, and a pull request comment could ask it to. Default: none.", theme.Text))),
					)
				})
			})
		})
	}
	row("settings:concierge-args", "Extra arguments", input("settings:concierge-args", &s.args, argsHint, 420))
	if kind == core.AgentCodex {
		under("Codex accepts model, reasoning, personality and service-tier options here. Permissions, hooks, plugins, MCP and profile imports cannot widen this restricted session.")
	}
	row("", "Working directory", u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, status.dir).Layout)
	row("btn:concierge-instructions", "Your instructions", side(func(gtx layout.Context) layout.Dimensions {
		return u.nowButton(gtx, &s.instructions, "btn:concierge-instructions", "Open concierge.md")
	}, "Added to the Concierge's instructions, which the app rewrites on every start."))
	row("", "Command line", func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.area("settings:concierge-line", u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, status.line).Layout)(gtx)
		})
	})
	b.widget(8, u.nowNote)

	b.section("permissions", "Permissions")
	b.note("What the Concierge may do without the approval card. \"Approve, and Don't Ask Again Until You Quit bento\", beside a card's Approve, lasts until you quit bento; Allow here is for good.")
	if u.state.Settings.Beta(core.BetaConfigure) {
		on := 0
		if s.askFirstOn {
			on = 1
		}
		b.widget(8, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(140), gtx.Dp(140)
					l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Changes that loosen nothing")
					l.MaxLines = 2
					return layout.Inset{Right: 8}.Layout(gtx, l.Layout)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.segmented(gtx, "settings:concierge-ask-first", []*widget.Clickable{&s.askFirst[0], &s.askFirst[1]}, []string{"At once", "Ask first"}, []string{"at-once", "ask-first"}, on)
				}),
			)
		})
		b.entry("settings:concierge-ask-first:at-once", "Changes that loosen nothing")
		b.widget(4, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 140}.Layout(gtx, u.area("settings:concierge-ask-first-means", u.noteColour(askFirstMeans, theme.TextDim)))
		})
		b.found("", "At once", askFirstMeans)
	}
	b.widget(8, func(gtx layout.Context) layout.Dimensions { return u.permissionsTable(gtx, s) })
	for _, k := range askKinds {
		if k.kind == core.KindSetSetting && u.state.Settings.Beta(core.BetaConfigure) {
			continue
		}
		b.found("settings:concierge-allow:"+string(k.kind)+":ask", k.name, k.what)
	}

	b.section("agents", "Agents")
	b.note("The same tools for the agents in your tabs. Their changes wait on a card above their own terminal. Agents start with it next time they start.")
	row("settings:concierge-agents:none", "Agent tabs can", side(func(gtx layout.Context) layout.Dimensions {
		return u.segmented(gtx, "settings:concierge-agents", []*widget.Clickable{&s.agents[0], &s.agents[1], &s.agents[2]}, []string{"Nothing", "Read", "Read and ask"}, []string{"none", "read", "ask"}, s.agentsOn)
	}, "Their changes always ask, whatever the table above says."))
	b.widget(12, func(gtx layout.Context) layout.Dimensions {
		return u.link(gtx, &s.reset, "settings:concierge-reset", "Reset to defaults")
	})
	b.widget(12, layout.Spacer{}.Layout)
}

func (u *UI) permissionsTable(gtx layout.Context, s *conciergeSettings) layout.Dimensions {
	line := func(name, what string, control layout.Widget) layout.FlexChild {
		return layout.Rigid(u.area("settings:concierge-tool:"+name, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(hline(theme.Border)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(200), gtx.Dp(200)
								return u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, name).Layout(gtx)
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what)
								l.MaxLines = 2
								return layout.Inset{Right: 8}.Layout(gtx, l.Layout)
							}),
							layout.Rigid(control),
						)
					})
				}),
			)
		}))
	}
	fixed := func(text string, c colour) layout.Widget {
		return u.label(theme.FontUI, theme.TextSizeSmall, c, text).Layout
	}
	always := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.lock, 12, theme.Batch) }),
			hspace(4),
			layout.Rigid(fixed("Always asks", theme.Batch)),
		)
	}
	configure := u.state.Settings.Beta(core.BetaConfigure)
	children := []layout.FlexChild{
		line("Read the app", "spaces, worktrees, agents, changes, pull requests, settings; showing things", fixed("Free · read only", theme.PROpen)),
	}
	if configure {
		settingsAsk := always
		if !s.askFirstOn {
			settingsAsk = fixed("At once if it loosens nothing", theme.TextDim)
		}
		children = append(children, line("propose_settings", proposeSettingsWhat, settingsAsk))
	}
	for _, k := range askKinds {
		k := k
		if configure && k.kind == core.KindSetSetting {
			continue
		}
		btns := s.allowBtns[k.kind]
		on := 0
		if s.allow[k.kind] {
			on = 1
		}
		children = append(children, line(k.name, k.what, func(gtx layout.Context) layout.Dimensions {
			return u.segmented(gtx, "settings:concierge-allow:"+string(k.kind), []*widget.Clickable{&btns[0], &btns[1]}, []string{"Ask", "Allow"}, []string{"ask", "allow"}, on)
		}))
	}
	if configure {
		for _, k := range configureKinds {
			children = append(children, line(k.name, k.what, always))
		}
	}
	for _, k := range alwaysKinds {
		if configure && k.name == "set_space_file" {
			continue
		}
		children = append(children, line(k.name, k.what, always))
	}
	blocked := notAvailable
	if configure {
		blocked = notAvailableConfigure
	}
	children = append(children, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return s.blocked.Layout(gtx, labelled("settings:concierge-blocked", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ic := u.icons.collapsed
				if s.blockedOpen {
					ic = u.icons.expanded
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, ic, theme.IconChevron) }),
					hspace(6),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Not available to the Concierge ("+plural(len(blocked), "tool", "tools")+")").Layout),
				)
			})
		}))
	}))
	if s.blockedOpen {
		for _, n := range blocked {
			n := n
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 34, Right: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(260)
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, n.what).Layout(gtx)
						}),
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, n.why).Layout),
					)
				})
			}))
		}
	}
	return u.box(gtx, theme.Border, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

const askFirstMeans = "At once: a change that loosens nothing and stays with you (text size, a tighter network) is made without a card; its balloon has Undo and History ›. Ask first: it comes on a card like any other change. What loosens, a team change, a new space and where a space's agents run always ask."
