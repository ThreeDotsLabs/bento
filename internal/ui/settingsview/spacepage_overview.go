package settingsview

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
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
	u.repoFindings(gtx, p)
	cantRun := ""
	if t := d.Sandbox().Sb.Type; t != core.SandboxNone {
		if ok, status, _ := u.TypeState(t); !ok && status != "Checking…" || !u.SandboxTypeOffered(t, core.SandboxNone) {
			p.Add(overNotice(p), func(gtx layout.Context) layout.Dimensions { return u.cantRunNote(gtx, p, t, status) }, "overview.cant-run")
			cantRun = uiview.PresetName(t)
		}
	}
	u.repoSection(gtx, p)
	if !d.IsDraft() {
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
	p.Row(uiview.SetRow{Key: "sandbox.runs-in", Label: "Runs in", Control: u.Area("overview:preset-line", u.Label(theme.FontUI, theme.TextSize, theme.Text, uiview.PresetName(d.Sandbox().Sb.Type)).Layout)})
	t := spacesettings.ReadTldr(u.TldrIn(p))
	p.InGroup(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if cantRun == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: 10}.Layout(gtx, u.Area("overview:tldr-once", u.NoteColour("In "+cantRun+", once it runs on this Mac:", theme.TextDim)))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tldrView(gtx, p, t, cantRun != "") }),
			)
		})
	}, "overview.tldr")
	u.presetChangesSection(gtx, p, changes)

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

	if who := u.whoSetWhat(gtx, p); who != nil {
		p.Heading("who", "Who set what", "")
		p.InGroup(inGroupRow(who), "overview.who")
	}

	if !d.IsDraft() {
		setUp := w.Click("btn:space-overview:set-up")
		p.Heading("set-up", "Set up", "")
		p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions {
			return u.setUpRow(gtx, setUp, "space-overview:set-up", sp.Name)
		}), "overview.set-up")
	}

}

func (u *SettingsView) cantRunNote(gtx layout.Context, p *SpacePage, t core.SandboxType, status string) layout.Dimensions {
	whose := p.Sp.Name + " runs its agents in " + uiview.PresetName(t) + "."
	if v, ok := p.S.Value("sandbox.runs-in"); ok && v.Source == spacesettings.Team {
		whose = p.Sp.Name + "'s team runs its agents in " + uiview.PresetName(t) + "."
	}
	if !u.SandboxTypeOffered(t, core.SandboxNone) {
		status = "the Private VM beta is off"
	}
	way := u.runPresetButton(gtx, t)
	title := "No agent of " + p.Sp.Name + " starts: " + strings.TrimSuffix(status, ".")
	detail := whose + " Another way to run, on Sandbox, changes it for you only: it goes to " + spacefile.LocalName + "."
	if !sandbox.OnThisOS(t) {
		title = "No agent of " + p.Sp.Name + " starts on this Mac: " + uiview.PresetName(t) + " is macOS only"
		detail = whose + " Pick another way to run on Sandbox: it changes for you only, in " + spacefile.LocalName + ", and the team's stays."
	}
	n := kit.Notice{ID: "overview:cant-run", Kind: kit.NoticeBad, Title: title, Text: detail, Actions: way}
	return u.NoticeView(gtx, n)
}

func overNotice(p *SpacePage) unit.Dp {
	if len(p.Items) == 0 {
		return 0
	}
	return 8
}

func (p *SpacePage) lookGroup() unit.Dp {
	if p.look && p.well != 0 {
		return 0
	}
	p.look = true
	p.NewGroup()
	if len(p.Items) == 0 {
		return 0
	}
	return 12
}

func problemThen(sp core.Space, pr spacefile.Problem, good bool) string {
	switch {
	case pr.Typo && sp.Sandbox.On():
		return "bento doesn't guess what it means: new agents of " + sp.Name + " start with the sandbox as it last read (" + sp.Sandbox.Type.Name() + "), never looser."
	case pr.Typo:
		return "bento doesn't guess what it means: new agents of " + sp.Name + " don't start until it's fixed."
	case good:
		return "until it's fixed, new agents of " + sp.Name + " use its last working version; the rows show it."
	}
	return "until it's fixed, new agents of " + sp.Name + " don't start."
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
	in := spacesettings.TldrIn{Space: sp.Name, Sandbox: u.formReach(d.Sandbox()), NoGit: sp.NoGit, Values: p.S, Home: u.Home(), RemEnvs: u.State().ReadyRemEnvNames(),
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
	wider := func(it spacesettings.TldrItem) bool {
		if it.Key == "" || greyed {
			return false
		}
		if it.Key == spacesettings.EditsKey {
			return true
		}
		v, ok := p.S.Value(it.Key)
		return ok && v.Source != spacesettings.Default && v.Row.Direction(v.Row.Default, v.Text) == spacesettings.Looser
	}
	return uiview.GetsColumns(u.Kit, gtx, []uiview.GetsCol{
		{Head: "tldr:can", Title: "Can", Items: uiview.GetsItems("tldr-item:can:", t.Can, wider)},
		{Head: "tldr:asks", Title: "Asks you first", Items: uiview.GetsItems("tldr-item:asks:", t.Asks, nil)},
		{Head: "tldr:cant", Title: "Can't", Items: uiview.GetsItems("tldr-item:cant:", t.Cant, nil)},
	}, greyed)
}

func (u *SettingsView) whoSetWhat(gtx layout.Context, p *SpacePage) layout.Widget {
	w := &u.Settings.Win
	n := map[spacesettings.Source]int{}
	for _, v := range p.S.Values {
		n[v.Source]++
	}
	var parts []layout.Widget
	button := func(chip, text string, n int) {
		c := w.Sp.Click("btn:who-set:" + chip)
		if c.Clicked(gtx) {
			w.chip = chip
			u.Settings.Find.query = "\x00"
		}
		if n > 0 {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return u.rowButton(gtx, c, "btn:who-set:"+chip, text+strconv.Itoa(n))
			})
		}
	}
	button("team", "The Team: ", n[spacesettings.Team])
	button("you", "Only You: ", n[spacesettings.You])
	button("mac", "Kept by bento: ", n[spacesettings.ThisMac])
	if len(parts) == 0 {
		return nil
	}
	rest := "The rest is at bento's default."
	if by, when := p.D.Sandbox().repo.By, p.D.Sandbox().repo.When; by != "" {
		rest = "The team's were last committed by " + by + ", " + when + ". " + rest
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.FlowRow(gtx, 8, 6, parts...) }),
			kit.Vspace(6),
			layout.Rigid(u.NoteColour(rest, theme.TextDim)),
		)
	}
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
