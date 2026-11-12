package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) overviewPage(gtx layout.Context, p *spacePage) {
	sp, d := p.sp, p.d
	w := &u.settings.win.sp
	if pr := p.s.Problem; pr != nil {
		open := w.click("btn:space-file-open-error")
		if open.Clicked(gtx) {
			u.openInBento(filepath.Join(sp.Path, pr.Path), pr.Line)
		}
		good := p.s.LastGood()
		p.add(4, func(gtx layout.Context) layout.Dimensions {
			return u.overviewProblem(gtx, sp, *pr, good, open)
		}, "overview.problem")
	}
	cantRun := ""
	if t := d.sandbox.sb.Type; t != core.SandboxNone {
		if ok, status, _ := u.typeState(t); !ok && status != "Checking…" || !u.sandboxTypeOffered(t, core.SandboxNone) {
			p.add(4, func(gtx layout.Context) layout.Dimensions { return u.cantRunNote(gtx, p, t, status) }, "overview.cant-run")
			cantRun = presetName(t)
		}
	}
	if asking := sp.Team.Asking(); len(asking) > 0 {
		p.add(4, func(gtx layout.Context) layout.Dimensions { return u.teamWaitBar(gtx, p, asking) }, "overview.team-wait")
		if w.open["btn:team-review"] {
			p.add(12, func(gtx layout.Context) layout.Dimensions { return u.teamReview(gtx, p, asking) }, "overview.team-review")
		}
	}
	p.heading("preset", "What agents here get", "a preset, and the changes to it")
	sandboxLink := w.click("btn:overview-sandbox")
	if sandboxLink.Clicked(gtx) {
		u.showSpacePage(sp, spaceTabSandbox)
	}
	changes := presetChangesOf(p)
	p.add(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.presetCardsRow(gtx, &d.sandbox, nil) }),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area("overview:preset-line", u.noteColour(presetChangesLine(d.sandbox.sb, changes), theme.TextDim))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, sandboxLink, "btn:overview-sandbox", "Change on Sandbox ›")
					}),
				)
			}),
		)
	}, "sandbox.runs-in")

	t := spacesettings.ReadTldr(u.tldrIn(p))
	if cantRun != "" {
		p.text("overview:tldr-once", "In "+cantRun+", once it runs on this Mac:")
	}
	p.add(14, func(gtx layout.Context) layout.Dimensions { return u.tldrView(gtx, t, cantRun != "") }, "overview.tldr")
	u.presetChangesSection(gtx, p, changes)
	u.fromTheTeam(gtx, p)

	if f := &d.agent; f.spaceID != "" {
		v := f.values()
		command := strings.TrimSpace(v.Command)
		kind := u.state.AgentTypeOf(cmpOr(command, "claude"))
		p.heading("line", "A new agent runs", u.runsWhere(sp))
		p.add(6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: -labelWidth}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.newAgentLine(gtx, p, kind, command, false)
			})
		}, "agent.command")
	}

	p.heading("who", "Who set what", "each opens its filter")
	p.add(8, func(gtx layout.Context) layout.Dimensions { return u.whoSetWhatLinks(gtx, p) }, "overview.who")

	if len(p.s.Unknown) > 0 {
		p.heading("ignored", "Keys bento doesn't know", "ignored, and kept as they are when bento writes the file")
		w := &u.settings.win
		if w.ignoredOpen == nil {
			w.ignoredOpen = map[string]*widget.Clickable{}
		}
		for _, k := range p.s.Unknown {
			text := fmt.Sprintf("%s · line %d of %s", k.Key, k.Line, k.Path)
			c := w.ignoredOpen[k.Path+":"+k.Key]
			if c == nil {
				c = &widget.Clickable{}
				w.ignoredOpen[k.Path+":"+k.Key] = c
			}
			path := filepath.Join(expandHomeUI(u.home(), p.sp.Path), k.Path)
			line := k.Line
			p.add(4, func(gtx layout.Context) layout.Dimensions {
				if c.Clicked(gtx) {
					u.openInBento(path, line)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area("overview-ignored:"+k.Key, u.noteColour(text, theme.TextDim))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, c, "link:open-ignored:"+k.Key, "Open in Editor")
					}),
				)
			}, unknownKey(k))
		}
	}
}

func (u *UI) cantRunNote(gtx layout.Context, p *spacePage, t core.SandboxType, status string) layout.Dimensions {
	whose := p.sp.Name + " runs " + presetName(t)
	if v, ok := p.s.Value("sandbox.runs-in"); ok && v.Source == spacesettings.Team {
		whose = p.sp.Name + "'s team runs " + presetName(t)
	}
	if !u.sandboxTypeOffered(t, core.SandboxNone) {
		status = "the Private VM beta is off"
	}
	way := u.runPresetLink(gtx, t)
	head := whose + "; on this Mac: " + status
	detail := "No agent of " + p.sp.Name + " starts until it runs. Another card on Sandbox changes it for you only: it goes to space.local.yml."
	return u.area("overview:cant-run", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.strokeRoundRect(gtx, gtx.Constraints.Min, sbAmber(), gtx.Dp(theme.Radius))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout),
								vspace(3),
								layout.Rigid(u.noteColour(detail, theme.TextDim)),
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

func (u *UI) overviewProblem(gtx layout.Context, sp core.Space, pr spacefile.Problem, good bool, open *widget.Clickable) layout.Dimensions {
	head := pr.Head()
	detail := pr.Detail() + " · " + problemThen(sp, pr, good)
	return u.area("overview:problem", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.Radius)
				u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Danger, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Danger, head).Layout),
								vspace(3),
								layout.Rigid(u.noteColour(detail, theme.TextDim)),
							)
						}),
						hspace(12),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, open, "btn:space-file-open-error", "Open in Editor", true)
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

func (u *UI) runsWhere(sp core.Space) string {
	where := "on your Mac, as you"
	if sp.Sandbox.On() {
		where = "in " + sp.Sandbox.Type.Name()
	}
	if a, _, ok := u.state.SpaceAccount(sp.ID, u.state.AgentTypeOf("claude")); ok && a.Name != "" {
		where += " · account " + a.Name
	}
	return where
}

func (u *UI) tldrIn(p *spacePage) spacesettings.TldrIn {
	sp, d := p.sp, p.d
	in := spacesettings.TldrIn{Space: sp.Name, Sandbox: d.sandbox.sb, NoGit: sp.NoGit, Values: p.s}
	for _, r := range sp.GitHub {
		if r.Repo != core.EveryOtherRepo && !strings.HasSuffix(r.Repo, "/*") {
			in.GitHubRepo = r.Repo
			break
		}
	}
	if !sp.NoGit && in.GitHubRepo == "" {
		in.GitHubRepo = "this repository"
	}
	in.OnCreate, in.OnRemove = d.worktrees.w.OnCreate, d.worktrees.w.OnRemove
	repo := sp.Repo()
	in.Allowed = func(key string) bool {
		text := in.OnCreate
		kind := core.ScriptOnCreate
		if key == "worktree.on-remove" {
			text, kind = in.OnRemove, core.ScriptOnRemove
		}
		_, ok := u.state.Sandboxing.Allows(repo, kind, text)
		return ok
	}
	if u.beta(core.BetaMCP) && u.mcpSrc != nil {
		if plan, ok := u.mcpPlan(sp.ID); ok {
			f := &d.mcp
			f.load(u.state, sp)
			s := sp
			v := u.permsBuild(f, &s, plan, d.saveFor.project)
			for _, srv := range v.servers {
				ts := spacesettings.TldrServer{Name: srv.name, OnMac: srv.use.Route != mcp.ThroughBento}
				rules := []*core.MCPRule{&ts.Reads, &ts.Changes, &ts.Deletes}
				for i, g := range srv.groups {
					switch {
					case g.n == 0:
						*rules[i] = core.MCPRuleMark
					case g.on == 0:
						*rules[i] = core.MCPRuleOff
					case g.on == 2:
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

func (u *UI) tldrView(gtx layout.Context, t spacesettings.Tldr, greyed bool) layout.Dimensions {
	text := theme.Text
	if greyed {
		text = theme.TextDim
	}
	col := func(id, title, mark string, ink colour, items []spacesettings.TldrItem) layout.FlexChild {
		if greyed {
			ink = theme.TextDim
		}
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.area("tldr:"+id, u.label(theme.FontUIBold, theme.TextSize, ink, mark+" "+title).Layout)),
				vspace(6),
			}
			if len(items) == 0 {
				children = append(children, layout.Rigid(u.noteColour("Nothing", theme.TextDim)))
			}
			for _, it := range items {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.area("tldr-item:"+id+":"+it.Text, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSizeNote, text, it.Text)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if it.Why == "" {
										return layout.Dimensions{}
									}
									l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.Why)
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
	return u.codeBox(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			col("can", "Can", "✓", sbGreen(), t.Can),
			col("asks", "Asks you first", "?", sbAmber(), t.Asks),
			col("cant", "Can't", "✕", theme.Danger, t.Cant),
		)
	})
}

func (u *UI) whoSetWhatLinks(gtx layout.Context, p *spacePage) layout.Dimensions {
	w := &u.settings.win
	n := map[spacesettings.Source]int{}
	for _, v := range p.s.Values {
		n[v.Source]++
	}
	link := func(chip, text string, src spacesettings.Source) layout.Widget {
		c := w.sp.click("btn:who-set:" + chip)
		if c.Clicked(gtx) {
			w.chip = chip
			u.settings.find.query = "\x00"
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.linkWith(gtx, c, "btn:who-set:"+chip, text, theme.TextSizeNote, sourceInk(src), sourceInk(src), theme.Text)
		}
	}
	team := plural(n[spacesettings.Team], "setting", "settings")
	if by, when := p.d.sandbox.repo.By, p.d.sandbox.repo.When; by != "" {
		team += " · last committed by " + by + ", " + when
	}
	return flowRow(gtx, 14, 6,
		link("team", "Team: "+team, spacesettings.Team),
		link("you", "Only you: "+plural(n[spacesettings.You], "setting", "settings"), spacesettings.You),
		link("mac", "This Mac: "+plural(n[spacesettings.ThisMac], "setting", "settings"), spacesettings.ThisMac),
		u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "the rest at bento's default").Layout,
	)
}

func unknownKey(k spacefile.Unknown) string { return "unknown:" + k.Path + ":" + k.Key }
