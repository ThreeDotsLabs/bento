package settingsview

import (
	"image"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/oswords"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) AgentPage(gtx layout.Context, p *SpacePage) {
	d, f := p.D, p.D.Agent()
	sp := p.Sp
	v := f.Values()
	command := strings.TrimSpace(v.Command)
	kind := u.State().AgentTypeOf(kit.CmpOr(command, spaceconfig.DefaultCommand))
	help := "Typed as in a terminal, wrappers too (op run -- claude)."
	var hint layout.Widget
	if (!sp.Sandbox.On() || uiview.SandboxAgentSupported(kind.Name(), sp.Sandbox.Type)) && inSandboxSays(f, v.Command) {
		hint = u.inSandboxNote(f, v.Command)
	}
	if hint == nil && agent.HasOwnSettings(command) {
		help = agent.OwnSettingsWords
	}
	p.NewGroup()
	if hint != nil {
		help = ""
	}
	effective := kit.CmpOr(command, spaceconfig.DefaultCommand)
	face, _ := SpaceAgentFace(u.State(), effective)
	unread := unreadOf(d)
	if unread != nil && spacefile.ProblemOf(unread).Typo {
		unread = nil
	}
	agentRow := uiview.SetRow{Key: "agent.command", Keys: []string{"sandbox.agent"}, Id: spaceAgentRowID, Label: "Agent", KeepLine: true,
		LineW: u.spaceAgentLine(d, sp, effective), Control: u.spaceAgentControl(d, face, unread != nil)}
	if unread != nil {
		agentRow.LineW, agentRow.Grey = nil, spacefile.ProblemOf(unread).Head()+": nothing picked here applies until it's fixed."
	}
	if v, ok := p.S.Value("agent.command"); ok && v.Source != spacesettings.Default {
		agentRow.Tag = func(gtx layout.Context) layout.Dimensions {
			return u.spaceWord(gtx, p, v, "agent.command", agentRow.Keys)
		}
	}
	p.Row(agentRow)
	if f.SpaceID != "" {
		control, line := u.agentAccountControl(f, d.SaveFor().Project)
		p.Row(uiview.SetRow{Key: "account", Keys: []string{"accounts.*"}, Label: "Account", Control: control, More: line})
	}
	p.Row(uiview.SetRow{Key: "agent.command", Label: "Command", Help: help, More: hint, NoTag: true, ProposalAbove: true,
		Control: fieldAs(420, func(gtx layout.Context) layout.Dimensions {
			placeholder := spaceconfig.DefaultCommand
			if !f.Shared.Value && strings.TrimSpace(f.Cfg.Project.Command) != "" {
				placeholder = f.Cfg.Project.Command
			}
			return u.lookEditor(gtx, "field:agent-command", &f.Cmd, placeholder, kit.FieldCode)
		})})
	dirHelp := "A folder of the worktree, from its root."
	if dir := strings.TrimSpace(f.Dir.Ed.Text()); dir == "" || dir == spaceconfig.DefaultDir {
		dirHelp = "The worktree's own folder."
	}
	var dirWrong layout.Widget
	if f.dirErr != "" {
		dirHelp, dirWrong = "", u.Area("setting-line:agent.dir", u.NoteColour(f.dirErr, theme.Danger))
	}
	p.Row(uiview.SetRow{Key: "agent.dir", Label: "Starts in", Help: dirHelp, More: dirWrong, Control: fieldAs(320, func(gtx layout.Context) layout.Dimensions {
		f.Dir.Invalid = f.dirErr != ""
		f.takeDirs(u)
		return u.ComboRow("agent-dir", &f.Dir, spaceconfig.DefaultDir)(gtx)
	})})
	if f.SpaceID != "" {
		p.Row(uiview.SetRow{Key: "agent.effort", Label: "Effort", Help: "For new agents whose start picks none.",
			Control: fieldAs(260, u.spaceEffortWidget(f, kind))})
		p.Row(uiview.SetRow{Key: "run", Label: "Run", Help: "What Run in the tab strip starts on your Mac, in the active worktree. Leave it empty for no button.",
			Control: fieldAs(420, func(gtx layout.Context) layout.Dimensions {
				return u.lookEditor(gtx, "field:run-command", &f.Run, "go run ./cmd/app", kit.FieldCode)
			})})
		p.Row(uiview.SetRow{Key: "run-name", Label: "Run is called",
			Control: fieldAs(420, func(gtx layout.Context) layout.Dimensions {
				return u.lookEditor(gtx, "field:run-name", &f.RunName, kit.CmpOr(strings.TrimSpace(f.Run.Text()), "Build and run"), kit.FieldWords)
			})})
		u.serversItGet(gtx, p, kind)
		line := core.AgentToolsLine(sp.Name)
		if !d.AgentTools().Value {
			line = "Agents in " + sp.Name + " can't notify you or propose new worktrees until enabled here. They can still ask in their own tabs and submit work on cards."
		}
		p.Row(uiview.SetRow{Key: "mac.agent-tools", Label: "What agents may ask of you", Help: line, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Switch(gtx, "space-settings:agent-tools", d.AgentTools())
				}),
				kit.Hspace(8),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "Notify you and propose new worktrees").Layout),
			)
		}})
	}
	switch f.SpaceID {
	case "":
	case core.DraftSpaceID:
		p.Text("agent-line:draft", "The whole line a new agent runs shows here once "+sp.Name+" exists.")
	default:
		where := "on your Mac"
		if sp.Sandbox.On() {
			where = "in " + sp.Sandbox.Type.Name()
		}
		lines, _ := u.agentLines(p, kind, command)
		key := "space-agent:" + string(sp.ID) + ":" + kind.Name()
		p.HeadingWith("line", "A new agent runs, "+where, func(gtx layout.Context) layout.Dimensions {
			if len(lines) == 0 {
				return layout.Dimensions{}
			}
			return u.CopyCommand(gtx, key, lines)
		})
		p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.agentLineBox(gtx, p, kind, command) }), "agent.command")
	}
	u.variablesTable(gtx, p, kind, command)
}

func inSandboxSays(f *AgentForm, command string) bool {
	if f.sandbox == nil || !f.sandbox.On() {
		return false
	}
	words, from := core.SandboxAgentCommand(*f.sandbox, command)
	if from == core.CommandFromSandboxing {
		return true
	}
	command = strings.TrimSpace(command)
	return words != command && core.AgentKindOf(command) == core.AgentClaude
}

type linePart struct {
	text, why, setting string
	yours              bool
}

func lineParts(typed string, lines []core.CommandLine) []linePart {
	out := []linePart{{text: kit.CmpOr(typed, spaceconfig.DefaultCommand), why: "Your Command, as you typed it.", setting: core.CommandFromAgents, yours: true}}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		own := l.Setting != "" && l.Setting == lines[0].Setting && strings.HasPrefix(l.Why, "in the space's agent command")
		if l.Env || l.Depth > 0 || i == 0 || own {
			continue
		}
		part := linePart{text: l.Text, why: l.Why, setting: l.Setting}
		var names, whys []string
		for j := i + 1; j < len(lines) && lines[j].Depth > 0; j++ {
			if lines[j].Depth == 1 {
				names = append(names, strings.Fields(lines[j].Text + " ")[0])
				whys = append(whys, lines[j].Text+": "+lines[j].Why)
				if part.setting == "" {
					part.setting = lines[j].Setting
				}
			}
		}
		if len(names) > 0 && strings.HasSuffix(part.text, "{…}") {
			part.text = strings.TrimSuffix(part.text, "{…}") + "{" + strings.Join(names, ", ") + "}"
			part.why = strings.TrimSuffix(part.why, ":") + ": " + strings.Join(whys, "; ") + "."
		}
		if part.why != "" && !strings.HasSuffix(part.why, ".") {
			part.why += "."
		}
		out = append(out, part)
	}
	return out
}

func (u *SettingsView) agentLines(p *SpacePage, kind core.AgentKind, typed string) ([]core.CommandLine, bool) {
	f := p.D.Agent()
	var staged core.CommandInputs
	if typed != "" && typed != f.Cfg.Agent.Command {
		staged.Agent = &typed
	}
	lines, ok := u.NewAgentCommand(p.Sp.ID, kind, staged)
	if !ok && !staged.Zero() {
		lines, ok = u.NewAgentCommand(p.Sp.ID, kind, core.CommandInputs{})
	}
	return lines, ok
}

func (u *SettingsView) newAgentLine(gtx layout.Context, p *SpacePage, kind core.AgentKind, typed string, titled bool) layout.Dimensions {
	lines, ok := u.agentLines(p, kind, typed)
	where := "on your Mac"
	if p.Sp.Sandbox.On() {
		where = "in " + p.Sp.Sandbox.Type.Name()
	}
	key := "space-agent:" + string(p.Sp.ID) + ":" + kind.Name()
	return layout.Inset{Left: uiview.LabelWidth}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if !titled {
							return layout.Dimensions{}
						}
						return u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "A new agent runs, "+where).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !ok {
							return layout.Dimensions{}
						}
						return u.CopyCommand(gtx, key, lines)
					}),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.agentLineBox(gtx, p, kind, typed) }),
		)
	})
}

func (u *SettingsView) agentLineBox(gtx layout.Context, p *SpacePage, kind core.AgentKind, typed string) layout.Dimensions {
	lines, ok := u.agentLines(p, kind, typed)
	if !ok {
		return u.NoteColour("Reading what a new agent would start with…", theme.TextDim)(gtx)
	}
	w := &u.Settings.Win.Sp
	parts := lineParts(typed, lines)
	shownKey := "command-why:" + string(p.Sp.ID)
	if w.Open == nil {
		w.Open = map[string]bool{}
	}
	var shown *linePart
	var chips []layout.Widget
	for i := range parts {
		part := parts[i]
		id := "command-part:" + strings.Fields(part.text + " ")[0]
		c := w.Click(id)
		if c.Clicked(gtx) {
			if w.Open[shownKey+":"+id] {
				w.Open[shownKey+":"+id] = false
			} else {
				for _, q := range parts {
					w.Open[shownKey+":command-part:"+strings.Fields(q.text + " ")[0]] = false
				}
				w.Open[shownKey+":"+id] = true
			}
		}
		lit := w.Open[shownKey+":"+id]
		if lit {
			shown = &parts[i]
		}
		ink := theme.TextDim
		if part.yours {
			ink = theme.Text
		}
		chips = append(chips, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
				return u.lineChip(gtx, part.text, ink, c.Hovered() || lit, !part.yours)
			}))
		})
	}
	set := w.Click("btn:command-setting")
	if set.Clicked(gtx) && shown != nil && shown.setting != "" && !shown.yours {
		u.OpenCommandSetting(p.Sp, shown.setting)
	}
	return u.Area("space-agent:line", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRow(gtx, 6, 6, chips...)
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if shown == nil {
					return u.Area("space-agent:line-hint", u.NoteColour("Grey parts are set by bento.", theme.TextDim))(gtx)
				}
				words := core.CommandSettingWords(shown.setting)
				if i := strings.LastIndex(words, "› "); i >= 0 {
					words = words[i+len("› "):]
				}
				if words == "always" || words == "the task" {
					words = ""
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Area("space-agent:why", func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, shown.text+": "+shown.why)
						l.MaxLines = 0
						return l.Layout(gtx)
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if words == "" || shown.yours {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.moreLink(gtx, set, "btn:command-setting", words)
						})
					}),
				)
			}),
		)
	})(gtx)
}

func (u *SettingsView) lineChip(gtx layout.Context, text string, ink kit.Colour, lit, dotted bool) layout.Dimensions {
	dims := u.commandChip(gtx, text, ink, lit)
	if dotted {
		y := dims.Size.Y - gtx.Dp(1)
		step, dash := gtx.Dp(4), gtx.Dp(2)
		for x := gtx.Dp(3); x < dims.Size.X-gtx.Dp(3); x += step {
			kit.FillRectAt(gtx, image.Rect(x, y, min(x+dash, dims.Size.X-gtx.Dp(3)), y+max(gtx.Dp(1), 1)), theme.TextFaint)
		}
	}
	return dims
}

func (u *SettingsView) commandChip(gtx layout.Context, text string, ink kit.Colour, over bool) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.ChipFace(gtx, gtx.Constraints.Min, false, over, false)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 3, Right: 3, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeNote, ink, text)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		},
	)
}

func (u *SettingsView) variablesTable(gtx layout.Context, p *SpacePage, kind core.AgentKind, typed string) {
	sb := &p.D.Sandbox().Sb
	w := &u.Settings.Win.Sp
	lines, _ := u.NewAgentCommand(p.Sp.ID, kind, core.CommandInputs{})
	var bentos []core.CommandLine
	for _, l := range lines {
		if l.Env && !slices.ContainsFunc(sb.Env, func(e core.EnvVar) bool { return strings.HasPrefix(l.Text, e.Name+"=") }) {
			bentos = append(bentos, l)
		}
	}
	p.Heading("variables", "Variables", "")
	if !sb.On() {
		p.Text("variables:mac", "Agents on your Mac get your shell's variables. These reach agents in a sandbox.")
		p.NewGroup()
	}
	for i := range sb.Env {
		e := sb.Env[i]
		name := e.Name
		ed := w.editor("var-value:" + name)
		if !gtx.Source.Focused(ed) && ed.Text() != e.Value {
			ed.SetText(e.Value)
		}
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); !ok {
				continue
			}
			if i < len(sb.Env) && sb.Env[i].Name == name && !sb.Env[i].FromMac {
				sb.Env[i].Value = ed.Text()
			}
		}
		drop := w.Click("btn:var-remove:" + name)
		if drop.Clicked(gtx) {
			sb.Env = slices.Delete(slices.Clone(sb.Env), i, i+1)
			return
		}
		key := "sandbox.env." + name
		p.InGroup(func(gtx layout.Context) layout.Dimensions {
			row := LookRow{ID: key, Label: name, Mono: true, Control: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if e.FromMac {
							return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "your Mac's, as your shell has it").Layout(gtx)
						}
						return fieldAs(320, func(gtx layout.Context) layout.Dimensions {
							return u.lookEditor(gtx, "field:var-value:"+name, ed, "", kit.FieldCode)
						})(gtx)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.QuietLink(gtx, drop, "btn:var-remove:"+name, "Remove")
					}),
				)
			}}
			if v, ok := p.S.Value(key); ok && v.Source != spacesettings.Default {
				row.Word = func(gtx layout.Context) layout.Dimensions { return u.spaceWord(gtx, p, v, key, nil) }
			}
			return u.Area("variable:"+name, func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) })(gtx)
		}, key)
	}
	nameEd, valueEd := w.editor("var-new-name"), w.editor("var-new-value")
	add := w.Click("btn:var-add")
	addNow := add.Clicked(gtx)
	for {
		ev, ok := valueEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			addNow = true
		}
	}
	if addNow {
		n, val := strings.TrimSpace(nameEd.Text()), valueEd.Text()
		if n != "" && !slices.ContainsFunc(sb.Env, func(e core.EnvVar) bool { return e.Name == n }) {
			sb.Env = append(slices.Clone(sb.Env), core.EnvVar{Name: n, Value: val, FromMac: val == ""})
			nameEd.SetText("")
			valueEd.SetText("")
		}
	}
	p.InGroup(inGroupRow(labelColumn(
		func(gtx layout.Context) layout.Dimensions {
			return u.lookEditor(gtx, "field:var-new-name", nameEd, "NAME", kit.FieldCode)
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, fieldAs(320, func(gtx layout.Context) layout.Dimensions {
					return u.lookEditor(gtx, "field:var-new-value", valueEd, oswords.Say("your Mac's"), kit.FieldCodeAsked)
				})),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.lookSmallButton(gtx, add, "btn:var-add", "Add")
				}),
			)
		},
	)), "sandbox.env.*")
	if len(bentos) == 0 {
		return
	}
	if !u.foldRow(gtx, p, "agent-variables", "bento's own", kit.Plural(len(bentos), "variable", "variables")+" agents get for bento's tools", theme.TextDim, nil) {
		return
	}
	for _, l := range bentos {
		name, value, _ := strings.Cut(l.Text, "=")
		why := strings.TrimSuffix(kit.CmpOr(l.Why, "bento's"), ".")
		p.InGroup(u.Area("variable:"+name, func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: "variable:" + name, Label: name, Mono: true, Line: uiview.UpperFirst(why) + ".",
				Control: u.DimMono(value)})
		}))
	}
}

func (u *SettingsView) serversItGet(gtx layout.Context, p *SpacePage, kind core.AgentKind) {
	lines, _ := u.NewAgentCommand(p.Sp.ID, kind, core.CommandInputs{})
	var servers []string
	in := false
	for _, l := range lines {
		switch {
		case l.Depth == 0:
			in = strings.HasPrefix(l.Text, "--mcp-config") || strings.HasPrefix(l.Text, "-c mcp_servers")
		case l.Depth == 1 && in:
			servers = append(servers, strings.Fields(l.Text + " ")[0])
		}
	}
	link := u.Settings.Win.Sp.Click("btn:agent-servers")
	if link.Clicked(gtx) {
		u.ShowSpacePage(p.Sp, uiview.SpaceTabMCP)
	}
	what := "None"
	if len(servers) > 0 {
		what = strings.Join(servers, ", ")
	}
	p.Row(uiview.SetRow{Key: "mcp.through", Id: "agent.servers", Label: "MCP servers it gets", NoTag: true, Control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Area("agent-servers", u.PlainValue(what, len(servers) == 0))),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.moreLink(gtx, link, "btn:agent-servers", uiview.SpaceTabName(uiview.SpaceTabMCP))
			}),
		)
	}})
}

func (u *SettingsView) CodeBox(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return u.CodeFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(10).Layout(gtx, w)
	})
}

func (u *SettingsView) CodeFrame(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.AreaFace(gtx, gtx.Constraints.Min, theme.BorderLight)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			dims := w(gtx)
			dims.Size.X = gtx.Constraints.Max.X
			return dims
		},
	)
}
