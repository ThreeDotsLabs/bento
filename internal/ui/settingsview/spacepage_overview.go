package settingsview

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) overviewPage(gtx layout.Context, p *SpacePage) {
	sp, d := p.Sp, p.D
	w := &u.Settings.Win.Sp
	if pr := p.S.Problem; pr != nil {
		open := w.Click("btn:space-file-open-error")
		if open.Clicked(gtx) {
			u.OpenInBento(filepath.Join(sp.Path, pr.Path), pr.Line)
		}
		good := p.S.LastGood()
		p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.overviewProblem(gtx, sp, *pr, good, open)
		}, "overview.problem")
	}
	cantRun := ""
	if t := d.Sandbox().Sb.Type; t != core.SandboxNone {
		if ok, status, _ := u.TypeState(t); !ok && status != "Checking…" || !u.SandboxTypeOffered(t, core.SandboxNone) {
			p.Add(4, func(gtx layout.Context) layout.Dimensions { return u.cantRunNote(gtx, p, t, status) }, "overview.cant-run")
			cantRun = uiview.PresetName(t)
		}
	}
	if asking := sp.Team.Asking(); len(asking) > 0 {
		p.Add(4, func(gtx layout.Context) layout.Dimensions { return u.TeamWaitBar(gtx, p, asking) }, "overview.team-wait")
	} else if u.TeamAnsweredShown(sp) {
		p.Add(4, func(gtx layout.Context) layout.Dimensions { return u.TeamAnswered(gtx, sp) }, "overview.team-answered")
	}
	if !d.IsDraft() {
		p.Heading("look", "Icon", "")
		u.iconRow(gtx, p)
	}
	sandboxLink := w.Click("btn:overview-sandbox")
	if sandboxLink.Clicked(gtx) {
		u.ShowSpacePage(sp, uiview.SpaceTabSandbox)
	}
	p.HeadingWith("preset", "What agents here get", func(gtx layout.Context) layout.Dimensions {
		return u.moreLink(gtx, sandboxLink, "btn:overview-sandbox", "Sandbox")
	})
	changes := presetChangesOf(p)
	u.newWorktreesOnRow(p)
	p.Row(uiview.SetRow{Key: "sandbox.runs-in", Label: "Runs in", Control: func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 2}.Layout(gtx, u.Area("overview:preset-line", u.Label(theme.FontUI, theme.TextSize, theme.Text, presetChangesLine(d.Sandbox().Sb, changes)).Layout))
	}})
	t := spacesettings.ReadTldr(u.TldrIn(p))
	p.InGroup(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 4, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if cantRun == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: 8}.Layout(gtx, u.Area("overview:tldr-once", u.NoteColour("In "+cantRun+", once it runs on this Mac:", theme.TextDim)))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tldrView(gtx, p, t, cantRun != "") }),
			)
		})
	}, "overview.tldr")
	u.presetChangesSection(gtx, p, changes)
	u.FromTheTeam(gtx, p)

	if f := d.Agent(); f.SpaceID != "" {
		v := f.Values()
		command := strings.TrimSpace(v.Command)
		kind := u.State().AgentTypeOf(kit.CmpOr(command, "claude"))
		lines, _ := u.agentLines(p, kind, command)
		key := "space-agent:" + string(sp.ID) + ":" + kind.Name()
		p.HeadingWith("line", "A new agent runs", func(gtx layout.Context) layout.Dimensions {
			if len(lines) == 0 {
				return layout.Dimensions{}
			}
			return u.CopyCommand(gtx, key, lines)
		})
		p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.agentLineBox(gtx, p, kind, command) }), "agent.command")
	}

	p.Heading("who", "Who set what", "")
	p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.whoSetWhatLinks(gtx, p) }), "overview.who")

	if !d.IsDraft() {
		setUp := w.Click("btn:space-overview:set-up")
		p.Heading("set-up", "Set up", "")
		p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions {
			return u.setUpRow(gtx, setUp, "space-overview:set-up", sp.Name)
		}), "overview.set-up")
	}

	if len(p.S.Unknown) > 0 {
		p.Heading("ignored", "Keys bento doesn't know", "ignored, and kept as they are when bento writes the file")
		w := &u.Settings.Win
		if w.ignoredOpen == nil {
			w.ignoredOpen = map[string]*widget.Clickable{}
		}
		for _, k := range p.S.Unknown {
			text := fmt.Sprintf("%s · line %d of %s", k.Key, k.Line, k.Path)
			c := w.ignoredOpen[k.Path+":"+k.Key]
			if c == nil {
				c = &widget.Clickable{}
				w.ignoredOpen[k.Path+":"+k.Key] = c
			}
			path := filepath.Join(uiview.ExpandHomeUI(u.Home(), p.Sp.Path), k.Path)
			line := k.Line
			p.Add(4, func(gtx layout.Context) layout.Dimensions {
				if c.Clicked(gtx) {
					u.OpenInBento(path, line)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Area("overview-ignored:"+k.Key, u.NoteColour(text, theme.TextDim))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, c, "link:open-ignored:"+k.Key, "Open in Editor")
					}),
				)
			}, unknownKey(k))
		}
	}
}

func (u *SettingsView) cantRunNote(gtx layout.Context, p *SpacePage, t core.SandboxType, status string) layout.Dimensions {
	whose := p.Sp.Name + " runs " + uiview.PresetName(t)
	if v, ok := p.S.Value("sandbox.runs-in"); ok && v.Source == spacesettings.Team {
		whose = p.Sp.Name + "'s team runs " + uiview.PresetName(t)
	}
	if !u.SandboxTypeOffered(t, core.SandboxNone) {
		status = "the Private VM beta is off"
	}
	way := u.runPresetLink(gtx, t)
	head := whose + "; on this Mac: " + status
	detail := "No agent of " + p.Sp.Name + " starts until it runs. Another way to run on Sandbox changes it for you only: it goes to space.local.yml."
	if !sandbox.OnThisOS(t) {
		head = whose + ", which is macOS only"
		detail = "No agent of " + p.Sp.Name + " starts on this Mac until you pick another way to run on Sandbox: for you only, in space.local.yml; the team's stays."
	}
	return u.Area("overview:cant-run", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.NoticeFace(gtx, gtx.Constraints.Min, uiview.SbAmber())
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout),
								kit.Vspace(3),
								layout.Rigid(u.NoteColour(detail, theme.TextDim)),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if way == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 12}.Layout(gtx, way)
						}),
					)
				})
			},
		)
	})(gtx)
}

func (u *SettingsView) overviewProblem(gtx layout.Context, sp core.Space, pr spacefile.Problem, good bool, open *widget.Clickable) layout.Dimensions {
	head := pr.Head()
	detail := pr.Detail() + " · " + problemThen(sp, pr, good)
	return u.Area("overview:problem", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.NoticeFace(gtx, gtx.Constraints.Min, theme.Danger)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Danger, head).Layout),
								kit.Vspace(3),
								layout.Rigid(u.NoteColour(detail, theme.TextDim)),
							)
						}),
						kit.Hspace(12),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, open, "btn:space-file-open-error", "Open in Editor", true)
						}),
					)
				})
			},
		)
	})(gtx)
}

func problemThen(sp core.Space, pr spacefile.Problem, good bool) string {
	switch {
	case pr.Typo && sp.Sandbox.On():
		return "bento doesn't guess what it means: new agents of " + sp.Name + " start with the sandbox as it last read (" + sp.Sandbox.Type.Name() + "), never looser."
	case pr.Typo:
		return "bento doesn't guess what it means: new agents of " + sp.Name + " don't start until it's fixed."
	case good:
		return "until it reads, new agents of " + sp.Name + " start with the last settings that read; the rows show them."
	}
	return "until it reads, new agents of " + sp.Name + " don't start."
}

func (u *SettingsView) runsWhere(sp core.Space) string {
	where := "on your Mac, as you"
	if sp.Sandbox.On() {
		where = "in " + sp.Sandbox.Type.Name()
	}
	if a, _, ok := u.State().SpaceAccount(sp.ID, u.State().AgentTypeOf("claude")); ok && a.Name != "" {
		where += " · account " + a.Name
	}
	return where
}

func (u *SettingsView) TldrIn(p *SpacePage) spacesettings.TldrIn {
	sp, d := p.Sp, p.D
	in := spacesettings.TldrIn{Space: sp.Name, Sandbox: u.formReach(d.Sandbox()), NoGit: sp.NoGit, Values: p.S, Home: u.Home(),
		Agent: u.State().AgentTypeOf(d.Agent().Values().Command).Name()}
	for _, o := range u.State().Spaces {
		if o.ID != sp.ID {
			in.Others = append(in.Others, spacesettings.TldrOther{Name: o.Name, Path: o.Path})
		}
	}
	for _, r := range sp.GitHub {
		if r.Repo != core.EveryOtherRepo && r.Repo != core.SearchesRow && !strings.HasSuffix(r.Repo, "/*") {
			in.GitHubRepo = r.Repo
			break
		}
	}
	if !sp.NoGit && in.GitHubRepo == "" {
		in.GitHubRepo = "this repository"
	}
	in.OnCreate, in.OnRemove = d.Worktrees().W.OnCreate, d.Worktrees().W.OnRemove
	repo := sp.Repo()
	in.Allowed = func(key string) bool {
		text := in.OnCreate
		kind := core.ScriptOnCreate
		if key == "worktree.on-remove" {
			text, kind = in.OnRemove, core.ScriptOnRemove
		}
		_, ok := u.State().Sandboxing.Allows(repo, kind, text)
		return ok
	}
	if u.McpSrc != nil {
		if plan, ok := u.McpPlan(sp.ID); ok {
			f := d.MCP()
			f.Load(u.State(), sp)
			s := sp
			v := u.permsBuild(f, &s, plan, d.SaveFor().Project)
			for _, srv := range v.Servers {
				ts := spacesettings.TldrServer{Name: srv.Name, OnMac: srv.Use.Route != mcp.ThroughBento}
				rules := []*core.MCPRule{&ts.Reads, &ts.Changes, &ts.Deletes}
				for i, g := range srv.Groups {
					switch {
					case g.N == 0:
						*rules[i] = core.MCPRuleMark
					case g.On == 0:
						*rules[i] = core.MCPRuleOff
					case g.On == 2:
						*rules[i] = core.MCPRuleRuns
					default:
						*rules[i] = core.MCPRuleAsks
					}
				}
				in.Servers = append(in.Servers, ts)
			}
		}
	}
	return in
}

func (u *SettingsView) tldrView(gtx layout.Context, p *SpacePage, t spacesettings.Tldr, greyed bool) layout.Dimensions {
	text := theme.Text
	if greyed {
		text = theme.TextDim
	}
	wider := func(it spacesettings.TldrItem) bool {
		if it.Key == "" || greyed {
			return false
		}
		v, ok := p.S.Value(it.Key)
		return ok && v.Source != spacesettings.Default && v.Row.Direction(v.Row.Default, v.Text) == spacesettings.Looser
	}
	col := func(id, title string, items []spacesettings.TldrItem, marks bool) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.Area("tldr:"+id, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, title).Layout)),
				kit.Vspace(6),
			}
			if len(items) == 0 {
				children = append(children, layout.Rigid(u.NoteColour("Nothing", theme.TextDim)))
			}
			for _, it := range items {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Area("tldr-item:"+id+":"+it.Text, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							name := func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeNote, text, it.Text)
								l.MaxLines = 2
								return l.Layout(gtx)
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if marks && wider(it) {
										return u.CautionBefore(gtx, "tldr-item:"+id+":"+it.Text, name)
									}
									return name(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if it.Why == "" {
										return layout.Dimensions{}
									}
									l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.Why)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
							)
						})
					})(gtx)
				}))
			}
			return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		col("can", "Can", t.Can, true),
		col("asks", "Asks you first", t.Asks, false),
		col("cant", "Can't", t.Cant, false),
	)
}

func (u *SettingsView) whoSetWhatLinks(gtx layout.Context, p *SpacePage) layout.Dimensions {
	w := &u.Settings.Win
	n := map[spacesettings.Source]int{}
	for _, v := range p.S.Values {
		n[v.Source]++
	}
	button := func(chip, text string) layout.Widget {
		c := w.Sp.Click("btn:who-set:" + chip)
		if c.Clicked(gtx) {
			w.chip = chip
			u.Settings.Find.query = "\x00"
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, c, "btn:who-set:"+chip, text, false)
		}
	}
	rest := "the rest at bento's default"
	if by, when := p.D.Sandbox().repo.By, p.D.Sandbox().repo.When; by != "" {
		rest = "the team's last committed by " + by + ", " + when + " · " + rest
	}
	return uiview.FlowRow(gtx, 6, 6,
		button("team", "the team · "+strconv.Itoa(n[spacesettings.Team])),
		button("you", "you · "+strconv.Itoa(n[spacesettings.You])),
		button("mac", "bento · "+strconv.Itoa(n[spacesettings.ThisMac])),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 4, Top: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, rest).Layout)
		},
	)
}

func unknownKey(k spacefile.Unknown) string { return "unknown:" + k.Path + ":" + k.Key }

func (u *SettingsView) newWorktreesOnRow(p *SpacePage) {
	sp := p.Sp
	if len(u.State().Settings.RemEnvs) == 0 || p.D.IsDraft() {
		return
	}
	name, help := core.ThisMac, ""
	if h, ok := u.State().RemEnv(sp.NewWorktreesOn); ok {
		name, help = h.Name, "On "+h.Name+" agents run in Docker there; Runs in below is for This Mac."
	}
	p.Row(uiview.SetRow{Key: core.NewWorktreesOnKey, Label: core.NewWorktreesOnLabel, Help: help, Control: func(gtx layout.Context) layout.Dimensions {
		m := u.Settings.Win.Sp.Menu("space-settings:new-worktrees-on")
		m.Width, m.AtTicked = 420, true
		return u.PopUp(gtx, "space-settings:new-worktrees-on", name, name, func() []menus.MenuItem {
			return u.PlaceItems("new-worktrees-on", sp, sp.NewWorktreesOn, func(remEnv core.ID) {
				u.Sink().Push(core.SetSpaceNewWorktreesOn{SpaceID: sp.ID, RemEnv: remEnv})
			})
		})
	}})
}
