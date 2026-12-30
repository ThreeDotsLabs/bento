package settingsview

import (
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/semantic"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type conciergeSettings struct {
	command, tools, args              widget.Editor
	provider                          core.AgentKind
	agentMenu                         menus.Menu
	account                           core.ID
	accountMenu                       menus.Menu
	files                             [3]widget.Clickable
	filesOn                           int
	agents                            [3]widget.Clickable
	agentsOn                          int
	terminals                         [3]widget.Clickable
	terminalsOn                       int
	allow                             map[core.ApprovalKind]bool
	allowBtns                         map[core.ApprovalKind]*[2]widget.Clickable
	askFirst                          [2]widget.Clickable
	askFirstOn                        bool
	commands                          [2]widget.Clickable
	commandsOn                        bool
	suggestions                       widget.Bool
	blocked, always, runs             widget.Clickable
	blockedOpen, alwaysOpen, runsOpen bool
	instructions                      widget.Clickable
	reset                             widget.Clickable
	list                              widget.List
	revoke                            map[string]*widget.Clickable
}

var (
	filesChoices     = []core.FilesAccess{core.FilesOff, core.FilesAsk, core.FilesAllow}
	agentsChoices    = []core.AgentAccess{core.AgentsNone, core.AgentsRead, core.AgentsReadAsk}
	terminalsChoices = []core.AgentTerminals{core.TerminalsNone, core.TerminalsOwnSpace, core.TerminalsSeen}
	askKinds         = []struct {
		kind       core.ApprovalKind
		says, icon string
		name, what string
	}{
		{core.KindCreateWorktree, "Make worktrees and start agents", "git-fork", "create_worktrees", "new worktree and agent with a prompt, a worktree alone, an agent beside one"},
		{core.KindMoveChanges, "Move uncommitted files to another worktree", "arrows-left-right", "move_changes", "uncommitted files to another worktree"},
		{core.KindSendPrompt, "Send a prompt to an agent", "paper-plane-right", "send_prompts, send_pull_request", "type into another agent: a prompt, or a pull request's failed checks, conflicts with its base and new review threads and comments"},
		{core.KindReviewRule, "Set your review rules", "list-checks", "set_review_rules", "review rules and patterns, personal file only"},
		{core.KindRename, "Rename tabs, spaces and worktrees", "pencil-simple", "rename", "tabs, spaces and worktrees"},
		{core.KindFormatFile, "Format a file", "code", "format_file", "a worktree's file, with its language server's formatter"},
		{core.KindCloseTab, "Close tabs", "x", "close_tabs", "tabs, by agent or tab"},
	}
	alwaysKinds = []struct{ name, says, why, help string }{
		{"propose_settings", "Change a setting that loosens something", "Settings that loosen nothing have their own row.", proposeSettingsWhat},
		{"propose_space", "Add a space", "Nothing is made before you approve.", "a new space, from a folder or a git link"},
		{"propose_permission", "Change what a space's agents may do", "It is a permission.", "what a space's agents may do with an MCP server"},
		{"commit", "Commit a team change", "It writes the team's file.", "a team change: .bento/space.yml in a space's main checkout, nothing else; you push"},
		{"comment", "Comment on the code host", "It posts as you.", "posts to the code host as you, where it cannot be taken back"},
		{"remove_worktrees", "Remove worktrees", "It removes checkouts and their agents.", "removes checkouts and their agents, with Undo; an agent at Read proposes only its own worktree and the ones it made from it, never the main checkout"},
		{"kill_agents", "Stop agents", "It stops them and closes their tabs.", "stops agents and closes their tabs"},
		{"merge_pull_request", "Merge a pull request", "It merges on the code host.", "merges on the code host, or disables auto-merge"},
	}
	proposeSettingsWhat = "every row of bento's Settings pages and each space's, Beta's switches on its card; of this page only Suggestions; never Permissions' rules for every space or a secret's value (you paste it)"
	notAvailable        = []struct{ what, why string }{
		{"Task tabs with a shell line", "That would run commands."},
		{"This page, but for Suggestions", "It would widen its own reach."},
		{"Rules for every space, beyond a server's reads", "They are yours, in Settings › Permissions. It proposes a space's own."},
		{"Secrets' values", "You paste them on the card. It names the key only."},
		{"Accounts, code host and MCP sign-ins", "You sign in yourself."},
	}
)

type Choice struct{ Name, Means string }

var AgentsCanMeans = []Choice{
	{"Nothing", "Agents in every space get none of bento's tools: no cards, nothing read. They commit and push with git where their sandbox lets them."},
	{"Read", "They read spaces, worktrees, pull requests and settings, and propose their own work on a card: commits, pushes, their pull request, its comments and its CI. No other change."},
	{"Read and ask", "They also propose any change you can make by hand (a setting, a rename, a worktree…) on a card above their terminal. Nothing changes until you approve it."},
}

const ConciergeLead = "Agents and the Concierge can read this page, and propose a change to Suggestions. Only you change the rest."

const AgentsCanFoot = "For every agent in every space, from its next start, until you choose another here."

var TerminalsMeans = []Choice{
	{"Nothing", "Agents read the lists and states of agents and shells, never a screen. You hand over one command's output with Send to claude…"},
	{"Their own space", "An agent reads the screen and last lines of the agents and shells in its own space; bento's secrets hidden. Another space's asks you first. It can't type there."},
	{"Every space they see", "Also the other spaces it sees, without asking. In Docker or a Private VM, its space's Your other spaces setting says which. It can't type there."},
}

const TerminalsFoot = "For every agent in every space, from its next call, until you choose another here."

func (s *conciergeSettings) seed(st core.ConciergeSettings) {
	s.provider, s.account = st.Provider, st.Account
	for ed, text := range map[*widget.Editor]string{&s.command: st.Command, &s.tools: strings.Join(st.Tools, ", "), &s.args: st.Args} {
		ed.SingleLine = true
		ed.SetText(text)
	}
	s.filesOn = max(slices.Index(filesChoices, st.Files), 0)
	s.agentsOn = max(slices.Index(agentsChoices, st.Agents), 0)
	s.terminalsOn = max(slices.Index(terminalsChoices, st.Terminals), 0)
	s.askFirstOn = st.AskFirst()
	s.commandsOn = !st.CommandsOff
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
		Provider:    s.provider,
		Account:     s.account,
		Command:     strings.TrimSpace(s.command.Text()),
		Files:       filesChoices[s.filesOn],
		Tools:       tools,
		Args:        strings.TrimSpace(s.args.Text()),
		Allow:       allow,
		Agents:      agentsChoices[s.agentsOn],
		Terminals:   terminalsChoices[s.terminalsOn],
		AtOnce:      !s.askFirstOn,
		CommandsOff: !s.commandsOn,
	}
}

func sameConcierge(a, b core.ConciergeSettings) bool {
	return a.Provider == b.Provider && a.Account == b.Account && a.Command == b.Command && a.Files == b.Files && slices.Equal(a.Tools, b.Tools) && a.Args == b.Args &&
		maps.Equal(a.Allow, b.Allow) && a.Agents == b.Agents && a.Terminals == b.Terminals && a.AtOnce == b.AtOnce && a.CommandsOff == b.CommandsOff
}

func (u *SettingsView) conciergeAccountPicker(s *conciergeSettings, kind core.AgentKind) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		def, _ := u.State().DefaultAccount(kind)
		label := "Default · " + def.Name
		missing := false
		if s.account != "" {
			if acc, ok := u.State().Account(s.account); ok && acc.Agent == kind {
				label = acc.Name
			} else {
				label, missing = "Account unavailable · choose another", true
			}
		}
		s.accountMenu.Corner = lookFieldRadius
		s.accountMenu.Area.Activation = pointer.ButtonPrimary
		s.accountMenu.Area.AbsolutePosition = true
		s.accountMenu.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return s.accountMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if missing {
				border = theme.Danger
			}
			return u.Area("settings:concierge-account", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, border, label)
			})(gtx)
		}, func() []menus.MenuItem {
			items := []menus.MenuItem{{Id: "concierge-account:default", Label: "Use " + kind.Display() + " default", Hint: def.Name, Radio: true, Ticked: s.account == "", Action: func() { s.account = "" }}, menus.Separator()}
			for _, acc := range u.State().MacAccounts(kind) {
				items = append(items, menus.MenuItem{Id: "concierge-account:" + string(acc.ID), Label: acc.Name, Hint: u.AccountMenuHint(acc), Radio: true, Ticked: s.account == acc.ID, Action: func() { s.account = acc.ID }})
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

func (u *SettingsView) conciergePage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.concierge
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
	for i := range s.terminals {
		if s.terminals[i].Clicked(gtx) {
			s.terminalsOn = i
		}
	}
	for i := range s.commands {
		if s.commands[i].Clicked(gtx) {
			s.commandsOn = i == 1
		}
	}
	for i := range s.askFirst {
		if s.askFirst[i].Clicked(gtx) {
			s.askFirstOn = i == 0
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
	for _, f := range []struct {
		c    *widget.Clickable
		open *bool
	}{{&s.blocked, &s.blockedOpen}, {&s.always, &s.alwaysOpen}, {&s.runs, &s.runsOpen}} {
		if f.c.Clicked(gtx) {
			*f.open = !*f.open
		}
	}
	if s.reset.Clicked(gtx) {
		s.seed(core.ConciergeSettings{})
		s.suggestions.Value = true
	}
	for _, g := range u.State().StandingEverywhere() {
		if c := s.revoke[StandingKey(g)]; c != nil && c.Clicked(gtx) && g.Ref.Caller == core.CallerConcierge {
			u.Sink().Push(core.RevokeGrant{Grant: g.Ref, At: u.Now()})
		}
	}
	if s.instructions.Clicked(gtx) && u.ConciergeSrc != nil {
		if dir := u.ConciergeSrc.Concierge().Dir; dir != "" {
			u.OpenInBento(conciergeInstructions(dir), 0)
		}
	}
	b := u.NewRows(uiview.PageConcierge)
	u.conciergeRows(b)
	return u.LayoutRows(gtx, b)
}

func (s *conciergeSettings) allowButtons(k core.ApprovalKind) *[2]widget.Clickable {
	btns, ok := s.allowBtns[k]
	if !ok {
		btns = &[2]widget.Clickable{}
		s.allowBtns[k] = btns
	}
	return btns
}

func (u *SettingsView) conciergeRows(b *PageRows) {
	s := &u.Settings.concierge
	var status struct {
		version, line, dir string
	}
	if u.ConciergeSrc != nil {
		st := u.ConciergeSrc.Concierge()
		status.version, status.dir = st.Version, st.Dir
		status.line = u.ConciergeSrc.ConciergeLine(s.staged())
	}
	field := func(id string, ed *widget.Editor, hint string, width int, holds kit.FieldText) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Constraints.Max.X, gtx.Dp(UnitDp(width)))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return u.lookEditor(gtx, id, ed, hint, holds)
		}
	}
	mono := func(id, text string) layout.Widget {
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, text)
			l.MaxLines = 2
			return l.Layout(gtx)
		})
	}
	risky := s.risky()

	b.Group("guard", "", nil)
	b.OnPage(0, u.Area("settings:concierge-lead", u.NoteColour(ConciergeLead, theme.TextDim)))

	b.Group("agents", core.AgentsGroupLabel, nil)
	agentIDs := []string{"settings:concierge-agents:none", "settings:concierge-agents:read", "settings:concierge-agents:ask"}
	b.Row(LookRow{ID: "settings:concierge-agents:none", Label: core.AgentTabsCanLabel, Control: func(gtx layout.Context) layout.Dimensions {
		return u.permChoices(gtx, s.agents[:], agentIDs, AgentsCanMeans, s.agentsOn, 2, nil, AgentsCanFoot)
	}}, choicesHelp(AgentsCanMeans)+" "+AgentsCanFoot)
	termIDs := []string{"settings:concierge-terminals:none", "settings:concierge-terminals:own", "settings:concierge-terminals:seen"}
	b.Row(LookRow{ID: "settings:concierge-terminals:none", Label: core.TerminalsLabel, Caution: s.terminalsOn == 2, Control: func(gtx layout.Context) layout.Dimensions {
		return u.permChoices(gtx, s.terminals[:], termIDs, TerminalsMeans, s.terminalsOn, 1, []bool{false, false, true}, TerminalsFoot)
	}}, choicesHelp(TerminalsMeans)+" "+TerminalsFoot)

	b.Group("launch", "The Concierge", nil)
	runs, known := u.State().ConciergeRunsWith(s.staged())
	kind := runs.AgentKind()
	version := kind.Display() + " " + kit.CmpOr(status.version, "not checked yet (checked when Concierge opens)")
	if !known {
		kind, version = core.AgentClaude, "No default agent selected yet in Settings › Accounts › "+core.NewSpaceAgentLabel+"."
	}
	b.Row(LookRow{ID: "settings:concierge-provider", Label: "Agent", Control: u.conciergeAgentPicker(s), LineW: u.Area("settings:concierge-version", u.NoteColour(version, theme.TextDim))}, "How bento starts the Concierge: the Agent for New Spaces, or one of its own.")
	account := LookRow{ID: "settings:concierge-account", Label: "Account", Control: u.conciergeAccountPicker(s, kind)}
	placeholder := kind.Name()
	if !known {
		account.Control, account.Grey, placeholder = nil, "Select an agent first.", ""
	} else if kind == core.AgentOpencode {
		account.Control, account.Grey = nil, OpencodeConciergeAccount
	}
	b.Row(account,
		"The selected account pays for the Concierge through bento's proxy. Default follows this agent type when a conversation starts; running conversations keep their account until you switch it.")
	suggestions := LookRow{ID: "check:concierge-suggestions", Label: "Suggestions", Control: u.boolSwitch("check:concierge-suggestions", &s.suggestions), Line: core.SuggestionsHelp}
	if why := u.SetUpWhy(); why != "" && s.suggestions.Value {
		suggestions.Line += " The Concierge's suggestions can't come now. " + uiview.UpperFirst(why)
	}
	b.Row(u.macRow("concierge.suggestions", suggestions), core.SuggestionsHelp)
	b.Row(LookRow{ID: "btn:concierge-instructions", Label: "Your instructions", Control: besides(
		u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, "concierge.md").Layout,
		u.smallButton(&s.instructions, "btn:concierge-instructions", "Open in bento")),
	}, "Added to the Concierge's instructions, which the app rewrites on every start.")
	open := s.runsOpen || len(risky) > 0
	b.Fold(&s.runs, open, "settings:concierge-runs", "How it runs", "Command, tools, arguments, folder", "")
	add := func(r LookRow, help string) {
		if open {
			b.Row(r, help)
			return
		}
		b.found(r.ID, r.Label, strings.TrimSpace(r.Line+" "+help))
		b.Entries[len(b.Entries)-1].InFold(func() { s.runsOpen = true })
	}
	add(LookRow{ID: "settings:concierge-command", Label: "Command", Control: field("settings:concierge-command", &s.command, placeholder, 260, kit.FieldCode), Line: "Runs on this Mac, not the space's agent command."}, "")
	toolsNote := "Additional Claude Code tool names, comma-separated."
	argsHint := "--model opus"
	if !kind.ConciergeTakesTools() {
		toolsNote = "Extra native tools are unavailable for " + kind.Display() + "'s restricted Concierge. Clear this field to use its supported tool set."
		argsHint = "--model your-model"
	}
	other := LookRow{ID: "settings:concierge-tools", Label: "Other tools", Control: field("settings:concierge-tools", &s.tools, "none", 300, kit.FieldCodeAsked), Line: toolsNote}
	if len(risky) > 0 {
		other.Caution = true
		other.LineW = u.Area("settings:concierge-risky", u.NoteColour("Allows the Concierge to run "+strings.Join(risky, ", ")+" without asking, even in response to a pull request comment.", theme.TextDim))
	}
	add(other, toolsNote)
	args := LookRow{ID: "settings:concierge-args", Label: "Extra arguments", Control: field("settings:concierge-args", &s.args, argsHint, 300, kit.FieldCode)}
	switch kind {
	case core.AgentCodex:
		args.Line = "Model, reasoning, personality and service-tier options; nothing here widens its restricted session."
	case core.AgentOpencode:
		args.Line = "--model provider/model alone; nothing here widens its restricted session."
	}
	add(args, "Codex accepts model, reasoning, personality and service-tier options here. Permissions, hooks, plugins, MCP and profile imports cannot widen this restricted session.")
	add(LookRow{ID: "settings:concierge-dir", Label: "Working directory", Control: mono("settings:concierge-dir", status.dir)}, "")
	add(LookRow{ID: "settings:concierge-line", Label: "Command line", Control: mono("settings:concierge-line", status.line)}, "")
	u.conciergeLevelRows(b, s, kind)

	b.OnPage(14, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return u.rowButton(gtx, &s.reset, "settings:concierge-reset", "Reset Page to Defaults")
	})
	b.Entry("settings:concierge-reset", "Reset Page to Defaults")
}

type ConciergeAgentChoice struct {
	ID, Label, Hint string
	Provider        core.AgentKind
	Command         string
}

const OpencodeConciergeAccount = "Each provider's default in Settings › Accounts; the others on your OpenCode's own sign-in on this Mac."

func ConciergeAgentChoices(s *core.State) []ConciergeAgentChoice {
	same := "Same as New Spaces"
	if pick := s.NewSpaceAgentNow(); pick.Known() {
		same += " (" + s.AgentWordName(pick.Word) + ")"
	}
	out := []ConciergeAgentChoice{
		{ID: "same", Label: same},
		{ID: string(core.AgentClaude), Label: core.AgentClaude.Display(), Provider: core.AgentClaude},
		{ID: string(core.AgentCodex), Label: core.AgentCodex.Display(), Provider: core.AgentCodex},
		{ID: string(core.AgentOpencode), Label: core.AgentOpencode.Display(), Provider: core.AgentOpencode},
	}
	for _, t := range s.Settings.AgentTypes {
		k := s.AgentTypeOf(t.Command)
		if t.Command == "" || !k.RunsConcierge() || k == core.AgentOpencode && !agent.IsBareOpencode(t.Command) {
			continue
		}
		out = append(out, ConciergeAgentChoice{ID: "type:" + t.Command, Label: kit.CmpOr(t.Name, t.Command), Hint: "your agent type · runs " + k.Display(), Provider: k, Command: t.Command})
	}
	return out
}

func conciergeAgentOn(choices []ConciergeAgentChoice, st core.ConciergeSettings) int {
	if st.ConciergeFollows() {
		return 0
	}
	cmd := strings.TrimSpace(st.Command)
	for i, c := range choices[1:] {
		if c.Command != "" && c.Command == cmd {
			return i + 1
		}
	}
	for i, c := range choices[1:] {
		if c.Command == "" && c.Provider == st.AgentKind() {
			return i + 1
		}
	}
	return 0
}

func (u *SettingsView) conciergeAgentPicker(s *conciergeSettings) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		choices := ConciergeAgentChoices(u.State())
		on := conciergeAgentOn(choices, s.staged())
		s.agentMenu.Corner = lookFieldRadius
		s.agentMenu.Area.Activation = pointer.ButtonPrimary
		s.agentMenu.Area.AbsolutePosition = true
		s.agentMenu.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return s.agentMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:concierge-agent", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, theme.BorderLight, choices[on].Label)
			})(gtx)
		}, func() []menus.MenuItem {
			var items []menus.MenuItem
			for i, c := range choices {
				line := ""
				if len(s.staged().Tools) > 0 {
					switch {
					case i == 0 && !u.State().AgentWordKind(u.State().NewSpaceAgentNow().Word).ConciergeTakesTools():
						line = u.State().AgentWordKind(u.State().NewSpaceAgentNow().Word).Display() + " can't take the extra tools set below: it runs without them."
					case i > 0 && !c.Provider.ConciergeTakesTools():
						line = c.Provider.Display() + " can't take the extra tools set below: clear Other tools first."
					}
				}
				items = append(items, menus.MenuItem{Id: "concierge-agent:" + c.ID, Label: c.Label, Hint: c.Hint, Radio: true, Ticked: i == on, Line: line,
					Action: func() { s.pickAgent(u.State(), c) }})
			}
			return items
		})
	}
}

func (s *conciergeSettings) pickAgent(st *core.State, c ConciergeAgentChoice) {
	old, _ := st.ConciergeRunsWith(s.staged())
	s.provider = c.Provider
	s.command.SetText(c.Command)
	now, _ := st.ConciergeRunsWith(s.staged())
	if old.AgentKind() != now.AgentKind() {
		s.account = ""
	}
}

func choicesHelp(cs []Choice) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteString(c.Name + ": " + c.Means + " ")
	}
	return strings.TrimSpace(b.String())
}

func (u *SettingsView) permChoices(gtx layout.Context, clicks []widget.Clickable, ids []string, choices []Choice, on, def int, caution []bool, foot string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	u.ChoicesIn(gtx, clicks[:len(choices)], on, kit.ArrowMoves)
	children := make([]layout.FlexChild, 0, len(choices)+1)
	for i, c := range choices {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, &clicks[i], gtx.Dp(7), func(gtx layout.Context) layout.Dimensions {
				return clicks[i].Layout(gtx, kit.LabelledBox(ids[i], func(gtx layout.Context) layout.Dimensions {
					semantic.SelectedOp(i == on).Add(gtx.Ops)
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							kit.ChoiceFace(gtx, gtx.Constraints.Min, i == on, clicks[i].Hovered() || u.Held(&clicks[i], ids[i]))
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Inset{Top: 6, Bottom: 7, Left: 8, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return layout.Inset{Top: 1, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.radioMark(gtx, i == on) })
									}),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										name := func(gtx layout.Context) layout.Dimensions {
											return flowMiddle(gtx, 6, 2,
												u.Label(theme.FontUIBold, theme.TextSize, theme.Text, c.Name).Layout,
												func(gtx layout.Context) layout.Dimensions {
													if i != def {
														return layout.Dimensions{}
													}
													return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "default").Layout(gtx)
												},
												func(gtx layout.Context) layout.Dimensions {
													if !kit.Moved(gtx, &clicks[i], i == on) {
														return layout.Dimensions{}
													}
													return u.Area("move-hint:"+ids[i], u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, keymap.Spell("Space to set it")).Layout)(gtx)
												},
											)
										}
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												if i < len(caution) && caution[i] {
													return u.CautionBefore(gtx, ids[i], name)
												}
												return name(gtx)
											}),
											kit.Vspace(2),
											layout.Rigid(u.NoteColour(c.Means, theme.TextDim)),
										)
									}),
								)
							})
						},
					)
				}))
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6, Left: 8}.Layout(gtx, u.Area(ids[0]+":foot", u.NoteColour(foot, theme.TextDim)))
	}))
	lift := max(gtx.Dp(6)-(gtx.Dp(LookLine)-u.textLine(gtx, theme.FontUIBold, theme.TextSize))/2, 0)
	m := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	call := m.Stop()
	st := op.Offset(image.Pt(-gtx.Dp(8), -lift)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	dims.Size.Y -= lift
	return dims
}

func (u *SettingsView) radioMark(gtx layout.Context, on bool) layout.Dimensions {
	return u.RadioFace(gtx, on, false)
}

var conciergeLegend = [3][2]string{{"Allow", "without asking, with Undo after"}, {"Ask", "on a card"}, {"Off", "never"}}

func (u *SettingsView) conciergeLevelRows(b *PageRows, s *conciergeSettings, kind core.AgentKind) {
	level := func(t Thing, entry, hint string) {
		b.InGroup(func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) })
		b.found(entry, t.Name, strings.TrimSpace(t.Beside+" "+hint))
	}
	track := func(segs []widget.Clickable, ids, words []string, on int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.LevelTrack(gtx, segs, nil, ids, words, on, kit.ArrowMoves, "", nil)
		}
	}
	b.Group("permissions", "Without a card", nil)
	b.OnPage(0, u.LevelLegend("settings:concierge-legend", conciergeLegend[:], ""))
	level(Thing{ID: "settings:concierge-tool:Read the app", Tile: u.IconMark("eye"), Name: "Read the app", Line: "Spaces, worktrees, agents, changes, pull requests and settings.",
		Actions: u.Area("settings:concierge-tool:Read the app:fixed", u.plainWords("", "Allowed: it only reads", true))}, "settings:concierge-tool:Read the app",
		"spaces, worktrees, agents, changes, pull requests, settings; showing things")
	askFirst := 1
	if s.askFirstOn {
		askFirst = 0
	}
	level(Thing{ID: "settings:concierge-loosens-nothing", Tile: u.IconMark("gear-six"), Name: "Settings that loosen nothing", Line: "Text size or a tighter network, for example. What loosens anything always asks.",
		Actions: track(s.askFirst[:], askFirstIDs[:], LevelWords[1:], askFirst)}, "settings:concierge-ask-first:at-once", "Changes that loosen nothing. "+AskFirstMeans)
	commandsOn := 0
	if s.commandsOn {
		commandsOn = 1
	}
	level(Thing{ID: "settings:concierge-commands", Tile: u.IconMark("terminal-window"), Name: "Commands on your Mac", Line: CommandsLine,
		Actions: track(s.commands[:], commandsIDs[:], LevelWords[:2], commandsOn)}, "settings:concierge-commands:ask", CommandsMeans)
	filesNote := "Allow: never asks. Ask: Claude Code asks in the chat the first time. Off: it splits work without looking at code."
	if kind.ConciergeReadsThroughBento() {
		filesNote = "Allow: reads without asking. Ask: bento asks before opening files; allow once or until you quit. Off: it splits work without looking at code."
	}
	level(Thing{ID: "settings:concierge-files", Tile: u.IconMark("folder"), Name: "Read project files", Line: "In every space's repository.",
		Actions: track(s.files[:], filesIDs[:], LevelWords[:], s.filesOn)}, "settings:concierge-files:allow", "Project files. Read files in every space's repository. "+filesNote)
	for _, k := range askKinds {
		btns := s.allowButtons(k.kind)
		on := 0
		wider := ""
		if s.allow[k.kind] {
			on = 1
			wider = "The Concierge acts without asking (" + k.what + ") until you change this setting; each action has Undo."
		}
		ids := [2]string{"settings:concierge-allow:" + string(k.kind) + ":ask", "settings:concierge-allow:" + string(k.kind) + ":allow"}
		level(Thing{ID: "settings:concierge-tool:" + k.name, Tile: u.IconMark(k.icon), Name: k.says, Beside: k.name, BesideMono: true, Caution: wider != "", Line: wider,
			Actions: track(btns[:], ids[:], LevelWords[1:], on)}, ids[0], k.what)
	}

	b.Fold(&s.always, s.alwaysOpen, "settings:concierge-always", kit.Plural(len(alwaysKinds), "thing", "things")+" always "+map[bool]string{true: "asks", false: "ask"}[len(alwaysKinds) == 1],
		"Stopping agents, removing worktrees, merging and more", "")
	always := make([]TableRow, 0, len(alwaysKinds))
	for _, k := range alwaysKinds {
		always = append(always, TableRow{ID: "settings:concierge-tool:" + k.name, Cells: []string{k.says, k.name, k.why}, Line: ""})
	}
	fixedCols := []Col{{Head: "What", Flex: 1}, {Head: "Tool", W: 150, Mono: true, Dim: true}, {Head: "Why it asks", Flex: 1, Dim: true, Wraps: true}}
	if s.alwaysOpen {
		b.Table(fixedCols, always, "Always asks on a card.")
	} else {
		for i, r := range always {
			b.found(r.ID, r.Cells[0], r.Cells[1]+" "+alwaysKinds[i].help+"; it always asks on a card.")
			b.Entries[len(b.Entries)-1].InFold(func() { s.alwaysOpen = true })
		}
	}
	b.Fold(&s.blocked, s.blockedOpen, "settings:concierge-blocked", kit.Plural(len(notAvailable), "thing", "things")+" it can't do", "Secrets, sign-ins, this page and more", "")
	blocked := make([]TableRow, 0, len(notAvailable))
	for i, n := range notAvailable {
		blocked = append(blocked, TableRow{ID: "settings:concierge-blocked:" + strconv.Itoa(i), Cells: []string{n.what, n.why}})
	}
	if s.blockedOpen {
		b.Table([]Col{{Head: "What", Flex: 1, Wraps: true}, {Head: "Why", Flex: 1, Dim: true, Wraps: true}}, blocked, "Not the Concierge's.")
	}

	if s.revoke == nil {
		s.revoke = map[string]*widget.Clickable{}
	}
	b.Group("concierge-until-quit", "Until you quit bento", nil)
	any := false
	for _, g := range u.State().StandingEverywhere() {
		if g.Ref.Caller != core.CallerConcierge {
			continue
		}
		any = true
		k := StandingKey(g)
		c := s.revoke[k]
		if c == nil {
			c = &widget.Clickable{}
			s.revoke[k] = c
		}
		says, line := GrantWords(g, false)
		id := "settings:concierge-grant:" + k
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4, Bottom: 4, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.GrantRowView(gtx, kit.GrantRow{Id: id, RevokeID: "btn:concierge-revoke:" + k, Says: says, Line: line, Wider: true, Revoke: c})
			})
		})
		b.found(id, says, line)
	}
	if !any {
		b.Foot("settings:concierge-no-grant", "Nothing is allowed until you quit bento.")
	}
}

var (
	askFirstIDs = [2]string{"settings:concierge-ask-first:ask-first", "settings:concierge-ask-first:at-once"}
	commandsIDs = [2]string{"settings:concierge-commands:off", "settings:concierge-commands:ask"}
	filesIDs    = [3]string{"settings:concierge-files:off", "settings:concierge-files:ask", "settings:concierge-files:allow"}
)

const AskFirstMeans = "Allow: changes that loosen nothing and stay yours (text size, a tighter network) apply immediately, with Undo. Ask: they wait on a card. Loosening changes, team changes, new spaces, and where agents run always ask."

const CommandsLine = "Ask: a shell line an agent or the Concierge writes waits on its card and runs on your Mac, as you, outside every sandbox, only when you press Run, until you choose Off."

const CommandsMeans = "Ask: agents and the Concierge propose shell commands on their card. Pressing Run executes the command once on your Mac as you (unsandboxed), until you switch to Off. Off: they only show the command for you to run."
