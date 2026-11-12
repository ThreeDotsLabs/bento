package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) agentPage(gtx layout.Context, p *spacePage) {
	d, f := p.d, &p.d.agent
	sp := p.sp
	v := f.values()
	command := strings.TrimSpace(v.Command)
	kind := u.state.AgentTypeOf(cmpOr(command, spaceconfig.DefaultCommand))
	var hints []layout.Widget
	if sp.Sandbox.On() && !sandboxAgentSupported(kind.Name()) {
		hints = append(hints, u.noteColour(notInSandboxYet(u.state.AgentTypeName(kind))+" (planned): this space's agent tabs won't start while it runs in "+sp.Sandbox.Type.Name()+". Set Sandbox to On your Mac, or keep claude here and open "+u.state.AgentTypeName(kind)+" with ⌘T › Agent with…", sbAmber()))
	}
	hints = append(hints, u.inSandboxNote(f, v.Command))
	p.row(setRow{key: "agent.command", keys: []string{"sandbox.agent"}, label: "Command",
		help: "Typed as in a terminal, wrappers too (op run -- claude): every new agent tab of " + sp.Name + " runs it. Running agents keep theirs.",
		control: func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(u.field("field:agent-command", "", &f.cmd, spaceconfig.DefaultCommand, false))}
			for _, h := range hints {
				children = append(children, vspace(4), layout.Rigid(h))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}})
	switch f.spaceID {
	case "":
	case core.DraftSpaceID:
		p.text("agent-line:draft", "The full line, with what bento adds, shows here once "+sp.Name+" exists: Create, then Settings › "+sp.Name+" › Agent.")
	default:
		p.add(6, func(gtx layout.Context) layout.Dimensions { return u.newAgentLine(gtx, p, kind, command, true) })
	}
	u.variablesTable(gtx, p, kind, command)

	p.heading("starts", "How it starts", "the account it signs in with, the folder it starts in and its effort")
	if f.spaceID != "" {
		p.row(setRow{key: "account", keys: []string{"accounts.*"}, label: "Account", control: u.spaceAccountWidget(f, false)})
	}
	dirHelp := "Relative to each worktree's root."
	if f.dirErr != "" {
		dirHelp = ""
	}
	p.row(setRow{key: "agent.dir", label: "Starts in", help: dirHelp, control: func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.comboFieldWithHint("agent-dir", "", &f.dir, spaceconfig.DefaultDir, f.dirErr != "", nil)(gtx)
		})}
		if f.dirErr != "" {
			children = append(children, vspace(4), layout.Rigid(u.noteColour(f.dirErr, theme.Danger)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}})
	if f.spaceID != "" {
		p.row(setRow{key: "agent.effort", label: "Effort", help: "New agents start at it (claude --effort, codex model_reasoning_effort) unless their start picks one.",
			control: u.spaceEffortWidget(f, kind)})
		p.row(setRow{key: "run", label: "Run", help: "Run in the tab strip starts it on your Mac, in the active worktree, in a tab of its own; Stop ends it. Empty: no button.",
			control: u.field("field:run-command", "", &f.run, "go run ./cmd/app", false)})
		u.serversItGet(gtx, p, kind)
		p.row(setRow{key: "mac.agent-tools", label: "What agents may ask of you", control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.checkbox("space-settings:agent-tools", &d.agentTools, "Notify you and propose new worktrees")),
				vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					line := core.AgentToolsLine(sp.Name)
					if !d.agentTools.Value {
						line = "No agent in " + sp.Name + " can notify you or propose new worktrees, until you turn this on here. Each still asks in its own tab and ships its work on a card."
					}
					return u.area("space-settings:agent-tools-line", u.noteColour(line, theme.TextDim))(gtx)
				}),
			)
		}})
	}
}

type linePart struct {
	text, why, setting string
	yours              bool
}

func lineParts(typed string, lines []core.CommandLine) []linePart {
	out := []linePart{{text: cmpOr(typed, spaceconfig.DefaultCommand), why: "Your Command, as you typed it.", setting: core.CommandFromAgents, yours: true}}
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

func (u *UI) newAgentLine(gtx layout.Context, p *spacePage, kind core.AgentKind, typed string, titled bool) layout.Dimensions {
	f := &p.d.agent
	var staged core.CommandInputs
	if typed != "" && typed != f.cfg.Agent.Command {
		staged.Agent = &typed
	}
	lines, ok := u.newAgentCommand(p.sp.ID, kind, staged)
	if !ok && !staged.Zero() {
		lines, ok = u.newAgentCommand(p.sp.ID, kind, core.CommandInputs{})
	}
	if !ok {
		return layout.Inset{Left: labelWidth}.Layout(gtx, u.noteColour("Reading what a new agent would start with…", theme.TextDim))
	}
	w := &u.settings.win.sp
	parts := lineParts(typed, lines)
	src := spacesettings.Default
	if v, ok := p.s.Value("agent.command"); ok {
		src = v.Source
	}
	yours := sourceInk(src)
	if src == spacesettings.Default {
		yours = theme.Text
	}
	where := "on your Mac"
	if p.sp.Sandbox.On() {
		where = "in " + p.sp.Sandbox.Type.Name()
	}
	var chips []layout.Widget
	for _, part := range parts {
		id := "command-part:" + strings.Fields(part.text + " ")[0]
		c := w.click(id)
		if c.Clicked(gtx) && part.setting != "" && !part.yours {
			u.openCommandSetting(p.sp, part.setting)
		}
		ink := theme.TextDim
		if part.yours {
			ink = yours
		}
		chips = append(chips, func(gtx layout.Context) layout.Dimensions {
			why := part.why
			if s := core.CommandSettingWords(part.setting); s != "" && !part.yours {
				why += " Click for " + s + "."
			}
			return u.winTip(gtx, id, why, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
					return u.commandChip(gtx, part.text, ink, c.Hovered())
				}))
			})
		})
	}
	key := "space-agent:" + string(p.sp.ID) + ":" + kind.Name()
	return layout.Inset{Left: labelWidth}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.area("space-agent:line", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if !titled {
								return layout.Dimensions{}
							}
							return u.label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "A new agent runs, "+where).Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.copyCommand(gtx, key, lines) }),
					)
				}),
				vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.codeBox(gtx, func(gtx layout.Context) layout.Dimensions {
						return flowRow(gtx, 6, 6, chips...)
					})
				}),
				vspace(4),
				layout.Rigid(u.noteColour("Grey parts are bento's: hover one for why, click it for its setting.", theme.TextDim)),
			)
		})(gtx)
	})
}

func (u *UI) commandChip(gtx layout.Context, text string, ink colour, over bool) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			if over {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Hover, gtx.Dp(3))
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 3, Right: 3, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeNote, ink, text)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		},
	)
}

func (u *UI) variablesTable(gtx layout.Context, p *spacePage, kind core.AgentKind, typed string) {
	sb := &p.d.sandbox.sb
	w := &u.settings.win.sp
	lines, _ := u.newAgentCommand(p.sp.ID, kind, core.CommandInputs{})
	var bentos []core.CommandLine
	for _, l := range lines {
		if l.Env && !slices.ContainsFunc(sb.Env, func(e core.EnvVar) bool { return strings.HasPrefix(l.Text, e.Name+"=") }) {
			bentos = append(bentos, l)
		}
	}
	p.heading("variables", "Variables", plural(len(bentos)+len(sb.Env), "variable", "variables")+" · what the agent's environment holds, and who put each there")
	if !sb.On() {
		p.text("variables:mac", "Agents on your Mac get your shell's variables; the ones below reach agents in a sandbox. Pick one on the Sandbox page.")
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
		drop := w.click("btn:var-remove:" + name)
		if drop.Clicked(gtx) {
			sb.Env = slices.Delete(slices.Clone(sb.Env), i, i+1)
			return
		}
		value := func(gtx layout.Context) layout.Dimensions {
			if e.FromMac {
				return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "your Mac's, as your shell has it").Layout(gtx)
			}
			return u.field("field:var-value:"+name, "", ed, "", false)(gtx)
		}
		p.add(0, func(gtx layout.Context) layout.Dimensions {
			return u.varRow(gtx, p, "sandbox.env."+name, name, value, "", drop)
		}, "sandbox.env."+name)
	}
	for _, l := range bentos {
		name, value, _ := strings.Cut(l.Text, "=")
		why := l.Why
		if why == "" {
			why = "bento's"
		}
		p.add(0, func(gtx layout.Context) layout.Dimensions {
			return u.varRow(gtx, p, "", name, u.dimMono(value), "bento: "+why, nil)
		})
	}
	nameEd, valueEd := w.editor("var-new-name"), w.editor("var-new-value")
	add := w.click("btn:var-add")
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
	side := "space.local.yml, only you"
	if p.d.saveFor.project {
		side = "space.yml, for the team"
	}
	p.add(4, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
				return layout.Inset{Right: 12}.Layout(gtx, u.field("field:var-new-name", "", nameEd, "NAME", false))
			}),
			layout.Flexed(1, u.field("field:var-new-value", "", valueEd, "its value", false)),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.smallButton(gtx, add, "btn:var-add", "+ Add", false)
			}),
			hspace(10),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "goes to "+side).Layout),
		)
	}, "sandbox.env.*")
}

func (u *UI) varRow(gtx layout.Context, p *spacePage, key, name string, value layout.Widget, why string, drop *widget.Clickable) layout.Dimensions {
	return u.area("variable:"+name, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
							l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, name)
							l.MaxLines = 1
							return layout.Inset{Right: 12}.Layout(gtx, l.Layout)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if why == "" {
								return value(gtx)
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(0.5, value),
								hspace(12),
								layout.Flexed(0.5, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if drop == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.quietLink(gtx, drop, "btn:var-remove:"+name, "Remove")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if key == "" {
								return layout.Inset{Left: 12}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "bento").Layout)
							}
							v, _ := p.s.Value(key)
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.sourceTag(gtx, "setting-tag:"+key, v.Source)
							})
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func (u *UI) serversItGet(gtx layout.Context, p *spacePage, kind core.AgentKind) {
	lines, _ := u.newAgentCommand(p.sp.ID, kind, core.CommandInputs{})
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
	link := u.settings.win.sp.click("btn:agent-servers")
	if link.Clicked(gtx) {
		u.showSpacePage(p.sp, spaceTabMCP)
	}
	what := "None"
	if len(servers) > 0 {
		what = strings.Join(servers, ", ")
	}
	p.row(setRow{key: "mcp.through", id: "agent.servers", label: "MCP servers it gets", noTag: true, help: "What each may call, by tool, is on Tools and permissions.", control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("agent-servers", u.plainValue(what, len(servers) == 0))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, link, "btn:agent-servers", "Tools and permissions ›")
			}),
		)
	}})
}

func (u *UI) codeBox(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := gtx.Dp(theme.Radius)
			fillRoundRect(gtx, gtx.Constraints.Min, theme.Bg, r)
			u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Border, r)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				dims := w(gtx)
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			})
		},
	)
}
