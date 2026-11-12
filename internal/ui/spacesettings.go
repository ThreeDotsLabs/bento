package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type agentForm struct {
	cmd      widget.Editor
	dir      combo
	run      widget.Editor
	resetRun widget.Clickable
	shared   widget.Bool
	resetCmd widget.Clickable
	resetDir widget.Clickable
	openFile widget.Clickable
	openErr  widget.Clickable

	root        string
	cfg         spaceconfig.Config
	cfgErr      error
	dirErr      string
	reload      bool
	accountPick string
	accountWas  string
	spaceID     core.ID
	accountMenu menu
	accountTest widget.Clickable
	effort      string
	effortMenu  menu

	defaultCmd, defaultDir, defaultAccount widget.Clickable
	sandbox                                *core.Sandbox
	useHere                                widget.Clickable
}

const defaultAccount = "bento's default"

func (f *agentForm) loadAccount(u *UI) {
	f.spaceID, f.accountWas = "", ""
	for _, sp := range u.state.Spaces {
		if sp.Path == f.root && f.root != "" {
			f.spaceID, f.accountWas = sp.ID, sp.Account
		}
	}
	if f.accountWas == "" && f.spaceID != "" {
		if a, src, ok := u.state.SpaceAccount(f.spaceID, u.state.AgentTypeOf(f.values().Command)); ok && src == core.AccountFromSpaceProject {
			f.accountWas = a.Name
		}
	}
	f.accountPick = f.accountWas
}

func (f *agentForm) accountName() string {
	return strings.TrimSpace(f.accountPick)
}

func (f *agentForm) accountChanged() bool {
	return f.spaceID != "" && f.accountName() != f.accountWas
}

func (f *agentForm) accountCommand(u *UI) core.SetSpaceAccount {
	name := f.accountName()
	project := f.shared.Value
	if a, ok := u.state.AccountNamed(f.spaceID, u.state.AgentTypeOf(f.values().Command), name); ok && !a.Project() {
		project = false
	}
	return core.SetSpaceAccount{SpaceID: f.spaceID, Name: name, Mine: !project, Project: project}
}

type SpaceConfigSource interface {
	SpaceConfig(root string) (spaceconfig.Config, error)
	SpaceDirs(root string) []string
}

func (u *UI) SetSpaceConfig(s SpaceConfigSource) { u.spaceConfig = s }

func (f *agentForm) load(u *UI, root string) {
	f.root, f.dirErr, f.reload = root, "", false
	f.cfg, f.cfgErr = spaceconfig.Config{Agent: spaceconfig.DefaultAgent, Project: spaceconfig.DefaultAgent}, nil
	f.dir.options = nil
	if u.spaceConfig != nil && root != "" {
		f.cfg, f.cfgErr = u.spaceConfig.SpaceConfig(root)
		f.dir.options = u.spaceConfig.SpaceDirs(root)
	}
	f.cmd.SingleLine, f.cmd.Submit = true, true
	f.dir.ed.SingleLine, f.dir.ed.Submit = true, true
	f.run.SingleLine, f.run.Submit = true, true
	f.cmd.SetText(f.cfg.Agent.Command)
	f.cmd.SetCaret(f.cmd.Len(), f.cmd.Len())
	f.dir.setText(f.cfg.Agent.Dir)
	f.run.SetText(f.cfg.Run)
	f.run.SetCaret(f.run.Len(), f.run.Len())
	f.shared.Value = !f.cfg.Personal()
	f.effort = f.cfg.Agent.Effort
	f.loadAccount(u)
}

func (f *agentForm) values() spaceconfig.Agent {
	fallback := spaceconfig.DefaultAgent
	if !f.shared.Value {
		fallback = f.cfg.Project
	}
	v := spaceconfig.Agent{Command: strings.TrimSpace(f.cmd.Text()), Dir: strings.TrimSpace(f.dir.ed.Text()), Effort: f.effort}
	if v.Command == "" {
		v.Command = fallback.Command
	}
	if v.Dir == "" {
		v.Dir = fallback.Dir
	}
	return v
}

func (f *agentForm) edited() bool { return f.values() != f.cfg.Agent }

func (f *agentForm) runValue() string {
	v := strings.TrimSpace(f.run.Text())
	if v == "" && !f.shared.Value {
		return f.cfg.RunProject
	}
	return v
}

func (f *agentForm) runChanged() bool {
	if f.shared.Value {
		return f.runValue() != f.cfg.RunProject
	}
	return f.runValue() != f.cfg.Run
}

func (f *agentForm) runCommand() core.SetSpaceRun {
	return core.SetSpaceRun{SpaceID: f.spaceID, Command: f.runValue(), Mine: !f.shared.Value, Project: f.shared.Value}
}

func (f *agentForm) changed() bool {
	if f.shared.Value {
		return f.values() != f.cfg.Project
	}
	return f.edited()
}

func (f *agentForm) settle() {
	v, run := f.values(), f.runValue()
	if f.shared.Value {
		f.cfg.Project, f.cfg.RunProject = v, run
		if f.cfg.CommandFrom != spaceconfig.LayerLocal {
			f.cfg.Agent.Command = v.Command
		}
		if f.cfg.DirFrom != spaceconfig.LayerLocal {
			f.cfg.Agent.Dir = v.Dir
		}
		if f.cfg.EffortFrom != spaceconfig.LayerLocal {
			f.cfg.Agent.Effort = v.Effort
		}
		if f.cfg.RunFrom != spaceconfig.LayerLocal {
			f.cfg.Run = run
		}
	} else {
		f.cfg.Agent, f.cfg.Run = v, run
	}
	f.accountWas = f.accountName()
}

func (f *agentForm) valid() bool {
	f.dirErr = ""
	if err := spaceconfig.CheckDir(f.values().Dir); err != nil {
		f.dirErr = capitalise(strings.TrimPrefix(err.Error(), "dir "))
		return false
	}
	return true
}

func (f *agentForm) save(path string) core.SaveSpaceConfig {
	v := f.values()
	c := core.SaveSpaceConfig{Path: path, Command: v.Command, Dir: v.Dir, Shared: f.shared.Value}
	was := f.cfg.Agent.Effort
	if f.shared.Value {
		was = f.cfg.Project.Effort
	}
	if v.Effort != was {
		c.Effort = &v.Effort
	}
	return c
}

func (f *agentForm) layerFile() string {
	if f.shared.Value {
		return filepath.Join(spacefile.Dir, spacefile.SharedName)
	}
	return filepath.Join(spacefile.Dir, spacefile.LocalName)
}

func (f *agentForm) layerStored() bool {
	if f.shared.Value {
		return f.cfg.CommandFrom == spaceconfig.LayerShared || f.cfg.DirFrom == spaceconfig.LayerShared || f.cfg.Project != spaceconfig.DefaultAgent
	}
	return f.cfg.Personal()
}

func (u *UI) updateAgentForm(gtx layout.Context, f *agentForm) (submit bool) {
	if f.reload {
		f.load(u, f.root)
	}
	if f.resetCmd.Clicked(gtx) {
		f.cmd.SetText(f.cfg.Project.Command)
	}
	if f.resetDir.Clicked(gtx) {
		f.dir.setText(f.cfg.Project.Dir)
	}
	if f.resetRun.Clicked(gtx) {
		f.run.SetText(f.cfg.RunProject)
	}
	if f.defaultCmd.Clicked(gtx) {
		f.cmd.SetText(spaceconfig.DefaultCommand)
	}
	if f.defaultDir.Clicked(gtx) {
		f.dir.setText(spaceconfig.DefaultDir)
	}
	if f.defaultAccount.Clicked(gtx) {
		f.accountPick = ""
	}
	if f.useHere.Clicked(gtx) && f.sandbox != nil {
		f.sandbox.Agent = ""
	}
	if f.openFile.Clicked(gtx) {
		u.openInBento(filepath.Join(f.root, f.layerFile()), 0)
	}
	for _, ed := range []*widget.Editor{&f.cmd, &f.run} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				submit = true
			}
		}
	}
	if f.dir.update(gtx) {
		submit = true
	}
	f.valid()
	return submit
}

func (u *UI) agentSection(gtx layout.Context, f *agentForm) layout.Dimensions {
	edited := f.edited()
	v := f.values()
	personal := !f.shared.Value

	var cmdHint, dirHint layout.Widget
	switch {
	case personal && v.Command != f.cfg.Project.Command:
		cmdHint = u.projectValueHint("reset-command", &f.resetCmd, f.cfg.Project.Command)
	case !edited && f.cfg.CommandFrom != spaceconfig.LayerDefault:
		cmdHint = u.note("From " + layerName(f.cfg.CommandFrom))
	}
	switch {
	case f.dirErr != "":
		dirHint = u.noteColour(f.dirErr, theme.Danger)
	case personal && v.Dir != f.cfg.Project.Dir:
		dirHint = u.projectValueHint("reset-dir", &f.resetDir, f.cfg.Project.Dir)
	case edited && f.shared.Value:
		dirHint = u.note("Saved to " + f.layerFile() + " on Create. Commit it to share with the team.")
	case edited:
		dirHint = u.note("Saved to " + f.layerFile() + " on Create, only for you.")
	case f.cfg.DirFrom != spaceconfig.LayerDefault:
		dirHint = u.note("From " + layerName(f.cfg.DirFrom) + " · relative to each worktree's root")
	case f.cfg.Stored():
		dirHint = u.note("Relative to each worktree's root.")
	default:
		dirHint = u.note("Relative to each worktree's root. Defaults: nothing is saved.")
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.titledSeparator(gtx, "Agent", func(gtx layout.Context) layout.Dimensions {
				if !edited {
					return layout.Dimensions{}
				}
				return u.checkbox("checkbox:store-shared", &f.shared, "Store as project file")(gtx)
			})
		}),
		vspace(8),
		layout.Rigid(u.fieldWithHint("field:agent-command", "Command", &f.cmd, spaceconfig.DefaultCommand, cmdHint)),
		vspace(12),
		layout.Rigid(u.comboFieldWithHint("agent-dir", "Working directory", &f.dir, spaceconfig.DefaultDir, f.dirErr != "", dirHint)),
	}
	if f.cfgErr != nil {
		children = append(children, vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.spaceFileError(gtx, spacefile.ProblemOf(f.cfgErr), f.root, &f.openErr)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func layerName(l spaceconfig.Layer) string {
	if l == spaceconfig.LayerLocal {
		return filepath.Join(spacefile.Dir, spacefile.LocalName)
	}
	return filepath.Join(spacefile.Dir, spacefile.SharedName)
}

func (u *UI) projectValueHint(id string, reset *widget.Clickable, project string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Only for you. Project value: ").Layout),
			layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, project).Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, reset, "link:"+id, "Reset")
			}),
		)
	}
}

func (u *UI) note(text string) layout.Widget { return u.noteColour(text, theme.TextDim) }

func (u *UI) noteColour(text string, c colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, c, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *UI) link(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.linkSized(gtx, c, id, text, theme.TextSizeSmall)
}

func (u *UI) titledSeparator(gtx layout.Context, title string, right layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, title).Layout),
		hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(1)
			fillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, h), theme.BorderLight)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}),
		hspace(8),
		layout.Rigid(right),
	)
}

func (u *UI) fileProblemThen(root string, p spacefile.Problem) string {
	for _, sp := range u.state.Spaces {
		if sp.Path != "" && (sp.Path == root || expandHomeUI(u.home(), sp.Path) == root) {
			pt := problemThen(sp, p, u.spaceSettingsOf(sp).LastGood())
			if rest, ok := strings.CutPrefix(pt, "until"); ok {
				pt = "Until" + rest
			}
			return pt
		}
	}
	return "bento can't read it: fix it before Create."
}

func (u *UI) spaceFileError(gtx layout.Context, p spacefile.Problem, root string, open *widget.Clickable) layout.Dimensions {
	if open.Clicked(gtx) && p.Path != "" {
		u.openInBento(filepath.Join(root, p.Path), p.Line)
	}
	u.dangerIDs = append(u.dangerIDs, "config-error")
	return u.box(gtx, theme.Danger, theme.BlockedTint, u.area("config-error", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Danger, p.Head()+":").Layout),
							hspace(6),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, p.Detail())
								l.MaxLines = 0
								return l.Layout(gtx)
							}),
						)
					}),
					vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.fileProblemThen(root, p))
						l.MaxLines = 0
						return l.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.Path == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, open, "link:open-config-error", "Open in Editor")
				})
			}),
		)
	}))
}

func (u *UI) fieldWithHint(id, label string, ed *widget.Editor, placeholder string, hint layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.field(id, label, ed, placeholder, false))}
		if hint != nil {
			children = append(children, vspace(4), layout.Rigid(hint))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) comboFieldWithHint(id, label string, c *combo, placeholder string, invalid bool, hint layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c.invalid = invalid
		children := []layout.FlexChild{layout.Rigid(u.comboField(id, label, c, placeholder))}
		if hint != nil {
			children = append(children, vspace(4), layout.Rigid(hint))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type spaceTab int

const (
	spaceTabAgent spaceTab = iota
	spaceTabReview
	spaceTabSandbox
	spaceTabWorktrees
	spaceTabMCP
	spaceTabGitHub
	spaceTabOverview
	spaceTabScripts
	spaceTabImage
)

func spaceSettingsName(sp core.Space) string { return sp.Name + " Settings" }

type saveForChoice struct {
	project bool
	options [2]widget.Clickable
	open    widget.Clickable
}

func (s *saveForChoice) targets() []event.Tag {
	return []event.Tag{&s.options[0], &s.options[1]}
}

func (d *dialogState) followSaveFor() {
	p := d.saveFor.project
	d.agent.shared.Value, d.sandbox.forProject, d.worktrees.forProject, d.review.addShared = p, p, p, p
}

func (d *dialogState) saveForFile() (path, about string) {
	const mine = "yours alone: git ignores it, and its keys win over the team's, rows the team set included"
	r := d.sandbox.repo
	switch {
	case d.spaceTab == spaceTabReview && d.saveFor.project:
		return "", "the team's: to commit, for everyone"
	case d.spaceTab == spaceTabReview:
		return "", mine
	case !d.saveFor.project:
		if r.Local && r.Path != "" {
			path = localFileOf(r.Path)
		}
		return path, mine
	case r.Shared && r.By != "":
		return r.Path, "committed by " + r.By + " " + r.When + " · agents can't change it: .bento is read-only in every sandbox"
	case r.Shared:
		return r.Path, "not committed yet · agents can't change it: .bento is read-only in every sandbox"
	}
	return "", "not there yet: a change for the team writes it, to commit"
}

func (d *dialogState) unread() error {
	if d.sandbox.repoErr != nil {
		return d.sandbox.repoErr
	}
	return d.agent.cfgErr
}

func (u *UI) saveForAbout(gtx layout.Context, d *dialogState) layout.Dimensions {
	if err := d.unread(); err != nil {
		return u.spaceFileError(gtx, spacefile.ProblemOf(err), d.agent.root, &d.agent.openErr)
	}
	path, about := d.saveForFile()
	if d.saveFor.open.Clicked(gtx) && path != "" {
		u.openInBento(path, 0)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, about)
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if path == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &d.saveFor.open, "btn:space-file-open", "Open in Editor")
			})
		}),
	)
}

func (u *UI) loadSpaceForms(d *dialogState, sp core.Space) {
	d.target = sp.ID
	d.agent.load(u, sp.Path)
	d.review.load(u, sp.Path)
	d.sandbox.load(sp.Sandbox, sp.ID)
	repo, err := u.repoFile(sp.Path)
	d.sandbox.loadSource(repo, err)
	d.worktrees.load(u, sp.Path, repo)
	d.github.load(sp)
	d.agentTools.Value, d.agentToolsWas = !sp.AgentToolsOff, !sp.AgentToolsOff
	d.sandbox.command = func() string { return d.agent.values().Command }
	d.sandbox.staged = func() bool { return u.spaceFormsChanged(d) }
	d.agent.sandbox = &d.sandbox.sb
	d.saveFor.project = d.agent.shared.Value && d.sandbox.forProject && d.worktrees.forProject
	d.followSaveFor()
	if u.sandbox != nil {
		u.sandbox.RefreshSandboxDetection()
	}
}

func (u *UI) spaceAccountRow(f *agentForm) layout.Widget { return u.spaceAccountWidget(f, true) }

func (u *UI) spaceAccountWidget(f *agentForm, withName bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		kind := u.state.AgentTypeOf(f.values().Command)
		name := f.accountName()
		a, known := u.state.AccountNamed(f.spaceID, kind, name)
		def, _ := u.state.DefaultAccount(kind)
		chosen := a
		if name == "" {
			chosen, known = def, true
		}
		if f.accountTest.Clicked(gtx) && u.accountsSrc != nil && known {
			u.accountsSrc.TestAccount(chosen, "")
		}
		text := name
		switch {
		case name == "":
			text = defaultAccount + " · " + def.Name
		case known && a.Project():
			text = "The repository's · " + a.Name
		}
		f.accountMenu.area.Activation = pointer.ButtonPrimary
		f.accountMenu.area.AbsolutePosition = true
		f.accountMenu.width = 320
		agentName := u.state.AgentTypeName(kind)
		var children []layout.FlexChild
		if withName {
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Account").Layout), vspace(4))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.accountMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if name != "" && !known {
						border = theme.Danger
					}
					return u.area("space-account", func(gtx layout.Context) layout.Dimensions {
						return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, text).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
								}),
							)
						})
					})(gtx)
				}, func() []menuItem {
					items := []menuItem{{id: "space-account:default", label: defaultAccount, hint: def.Name, ticked: name == "", action: func() { f.accountPick = "" }}, separator()}
					if sp, ok := u.state.Space(f.spaceID); ok {
						for _, pa := range sp.Accounts {
							if pa.Agent.Name() != kind.Name() {
								continue
							}
							items = append(items, menuItem{id: "space-account:" + string(pa.ID), label: "The repository's · " + pa.Name, hint: u.accountMenuHint(pa), ticked: name == pa.Name, action: func() { f.accountPick = pa.Name }})
						}
					}
					for _, ma := range u.state.MacAccounts(kind) {
						items = append(items, menuItem{id: "space-account:" + string(ma.ID), label: ma.Name, hint: u.accountMenuHint(ma), ticked: name == ma.Name, action: func() { f.accountPick = ma.Name }})
					}
					return append(items, separator(), menuItem{id: "space-account:add", label: "Add Account…", action: func() {
						u.stackDialog(func() {
							u.openSettingsAt(pageAccounts)
							u.openAddAccount()
						})
					}})
				})
			}),
			vspace(5),
		)
		if withName {
			children = append(children, layout.Rigid(u.defaultRow("account", name == "", def.Name, false, "Settings › Accounts", &f.defaultAccount)), vspace(3))
		}
		switch {
		case !known:
			children = append(children, layout.Rigid(u.noteColour("No "+agentName+" account is named "+name+": pick one, or add it in Settings › Accounts.", theme.Danger)))
		case a.Project():
			children = append(children,
				layout.Rigid(u.detailNote("Written in .bento/space.yml: its key comes from the script below. Only this project can use it.")),
				vspace(6),
				layout.Rigid(u.projectAccountBox(a, &f.accountTest)),
				vspace(6),
				layout.Rigid(u.detailNote(u.projectScriptNote(f.spaceID))),
			)
		default:
			about := "This space starts " + kind.Name() + ", so these are " + agentName + "'s accounts."
			if kind.Name() == string(core.AgentClaude) {
				about += " With codex as its command the row lists Codex's."
			}
			about += " Running agents keep theirs until they restart."
			if f.spaceID == core.DraftSpaceID {
				about = agentName + "'s accounts, as the space starts " + kind.Name() + ". Its key is added outside the sandbox: agents never see it."
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.detailNote(about)),
					vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &f.accountTest, "btn:space-account-test", "Test This Account")
							}),
							hspace(10),
							layout.Flexed(1, u.testedState(chosen)),
						)
					}),
				)
			}))
			if name != "" {
				children = append(children, vspace(4), layout.Rigid(u.detailNote(a.Name+" is an account of this Mac, so the choice can only be yours: "+filepath.Join(spacefile.Dir, spacefile.LocalName)+", which git ignores.")))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) spaceEffortWidget(f *agentForm, kind core.AgentKind) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		f.effortMenu.area.Activation = pointer.ButtonPrimary
		f.effortMenu.area.AbsolutePosition = true
		f.effortMenu.width = 320
		return f.effortMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.area("space-effort", func(gtx layout.Context) layout.Dimensions {
				return u.inputBox(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, core.EffortName(f.effort)).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
						}),
					)
				})
			})(gtx)
		}, func() []menuItem {
			items := []menuItem{{id: "space-effort:default", label: core.EffortName(""), ticked: f.effort == "", action: func() { f.effort = "" }}, separator()}
			for _, level := range kind.EffortLevels() {
				items = append(items, menuItem{id: "space-effort:" + level, label: core.EffortName(level), ticked: f.effort == level, action: func() { f.effort = level }})
			}
			return items
		})
	}
}

func (u *UI) accountMenuHint(a core.Account) string {
	for _, l := range u.state.AccountMeter(a.ID).Limits {
		if l.Kind == "session" {
			return fmt.Sprintf("5h %d%%", int(liveLimit(l, u.now).Percent))
		}
	}
	switch a.Kind {
	case core.AccountGateway:
		return "gateway"
	case core.AccountAPIKey:
		return "API key"
	}
	return ""
}

func (u *UI) testedState(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.accountsSrc == nil {
			return layout.Dimensions{}
		}
		t, ok := u.accountsSrc.AccountTestOf(a.ID)
		switch {
		case !ok:
			return layout.Dimensions{}
		case t.Running:
			return u.dotLine("Testing…", theme.TextDim, false)(gtx)
		case t.OK:
			return u.area("space-account-state", u.dotLine(t.Line, testInk(t), true))(gtx)
		}
		return u.area("space-account-state", u.dotLine(t.Line, sbRed(), true))(gtx)
	}
}

func (u *UI) projectAccountBox(a core.Account, test *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		_, _, code := u.wayTitle(a)
		if a.Way == core.WayScript {
			code = strings.TrimSpace(a.Value)
		}
		return u.framedBox(gtx, func(gtx layout.Context) layout.Dimensions {
			var lines []layout.FlexChild
			for _, l := range strings.Split(code, "\n") {
				lines = append(lines, layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, l).Layout))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, u.area("space-account-script", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
					}))
				}),
				layout.Rigid(hline(theme.Border)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.accountState(a)),
							hspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, test, "btn:space-account-test", "Test")
							}),
						)
					})
				}),
			)
		})
	}
}

func (u *UI) projectScriptNote(spaceID core.ID) string {
	return "Its script runs on your Mac, as you: it asks the first time, for its exact text (Runs on your Mac). To use your own plan here, pick one of your accounts: that is saved for you alone."
}
