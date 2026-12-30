package settingsview

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type SettingsDialog interface {
	Kind() uiview.DialogKind
	SetKind(uiview.DialogKind)
	Target() core.ID
	SetTarget(core.ID)
	SpaceTab() uiview.SpaceTab
	SetSpaceTab(uiview.SpaceTab)
	Focused() bool
	SetFocused(bool)
	Unsaved() bool
	SetUnsaved(bool)
	Heading() string
	SetHeading(string)
	PlanText() string
	SetPlanText(string)
	CheckedPath() string
	SetCheckedPath(string)
	RepoErr() string
	SetRepoErr(string)
	AgentToolsWas() bool
	SetAgentToolsWas(bool)
	Draft() *NewSpaceDraft
	SetDraft(*NewSpaceDraft)
	IsDraft() bool

	NameField() *widget.Editor
	PathField() *widget.Editor
	BodyList() *widget.List
	Repo() *worktree.Repo
	SaveFor() *uiview.SaveForChoice
	Agent() *AgentForm
	AgentTools() *widget.Bool
	Sandbox() *SandboxForm
	SandboxList() *widget.List
	Review() *SpaceReviewForm
	MCP() *SpaceMCPForm
	GitHub() *SpaceGitHubForm
	Worktrees() *WorktreesForm
	Move() *MoveSpec
}

type AgentForm struct {
	Cmd      widget.Editor
	Dir      kit.Combo
	Run      widget.Editor
	RunName  widget.Editor
	resetRun widget.Clickable
	Shared   widget.Bool
	resetCmd widget.Clickable
	resetDir widget.Clickable
	openFile widget.Clickable
	openErr  widget.Clickable

	root          string
	Cfg           spaceconfig.Config
	cfgErr        error
	dirErr        string
	dirsRead      chan []string
	reload        bool
	accountPick   string
	accountWas    string
	SpaceID       core.ID
	accountMenu   menus.Menu
	accountTest   widget.Clickable
	agentMenu     menus.Menu
	agentCopy     widget.Clickable
	agentAdd      widget.Clickable
	accountSignIn widget.Clickable
	Effort        string
	effortMenu    menus.Menu

	defaultCmd, defaultDir, defaultAccount widget.Clickable
	sandbox                                *core.Sandbox
	useHere                                widget.Clickable
}

func (f *AgentForm) loadAccount(u *SettingsView) {
	f.SpaceID, f.accountWas = "", ""
	for _, sp := range u.State().Spaces {
		if sp.Path == f.root && f.root != "" {
			f.SpaceID, f.accountWas = sp.ID, sp.Account
		}
	}
	if f.accountWas == "" && f.SpaceID != "" {
		if a, src, ok := u.State().SpaceAccount(f.SpaceID, u.State().AgentTypeOf(f.Values().Command)); ok && src == core.AccountFromSpaceProject {
			f.accountWas = a.Name
		}
	}
	f.accountPick = f.accountWas
}

func (f *AgentForm) AccountName() string {
	return strings.TrimSpace(f.accountPick)
}

func (f *AgentForm) AccountChanged() bool {
	return f.SpaceID != "" && f.AccountName() != f.accountWas
}

func (f *AgentForm) accountCommand(u *SettingsView) core.SetSpaceAccount {
	name := f.AccountName()
	project := f.Shared.Value
	if a, ok := u.State().AccountNamed(f.SpaceID, u.State().AgentTypeOf(f.Values().Command), name); ok && !a.Project() {
		project = false
	}
	return core.SetSpaceAccount{SpaceID: f.SpaceID, Name: name, Mine: !project, Project: project}
}

type SpaceConfigSource interface {
	SpaceConfig(root string) (spaceconfig.Config, error)
	SpaceDirs(root string) []string
}

func (f *AgentForm) load(u *SettingsView, root string) {
	f.root, f.dirErr, f.reload = root, "", false
	f.Cfg, f.cfgErr = spaceconfig.Config{Agent: spaceconfig.DefaultAgent, Project: spaceconfig.DefaultAgent}, nil
	f.Dir.Options, f.dirsRead = nil, nil
	if src := u.SpaceConfig(); src != nil && root != "" {
		f.Cfg, f.cfgErr = src.SpaceConfig(root)
		read := make(chan []string, 1)
		f.dirsRead = read
		u.ReadBehind(func() { read <- src.SpaceDirs(root) })
		f.takeDirs(u)
	}
	f.Cmd.SingleLine, f.Cmd.Submit = true, true
	f.Dir.Ed.SingleLine, f.Dir.Ed.Submit = true, true
	f.Run.SingleLine, f.Run.Submit = true, true
	f.RunName.SingleLine, f.RunName.Submit = true, true
	f.Cmd.SetText(f.Cfg.Agent.Command)
	f.Cmd.SetCaret(f.Cmd.Len(), f.Cmd.Len())
	f.Dir.SetText(f.Cfg.Agent.Dir)
	f.Run.SetText(f.Cfg.Run)
	f.Run.SetCaret(f.Run.Len(), f.Run.Len())
	f.RunName.SetText(f.Cfg.RunName)
	f.RunName.SetCaret(f.RunName.Len(), f.RunName.Len())
	f.Shared.Value = !f.Cfg.Personal()
	f.Effort = f.Cfg.Agent.Effort
	f.loadAccount(u)
}

func (f *AgentForm) takeDirs(u *SettingsView) {
	if f.dirsRead == nil {
		return
	}
	select {
	case dirs := <-f.dirsRead:
		f.Dir.Options, f.dirsRead = dirs, nil
	default:
		u.WakeAt(u.Now().Add(20 * time.Millisecond))
	}
}

func (f *AgentForm) Values() spaceconfig.Agent {
	fallback := spaceconfig.DefaultAgent
	if !f.Shared.Value {
		fallback = f.Cfg.Project
	}
	v := spaceconfig.Agent{Command: strings.TrimSpace(f.Cmd.Text()), Dir: strings.TrimSpace(f.Dir.Ed.Text()), Effort: f.Effort}
	if v.Command == "" {
		v.Command = fallback.Command
	}
	if v.Dir == "" {
		v.Dir = fallback.Dir
	}
	return v
}

func (f *AgentForm) edited() bool { return f.Values() != f.Cfg.Agent }

func (f *AgentForm) base() spaceconfig.Agent {
	if f.Shared.Value {
		return f.Cfg.Project
	}
	return f.Cfg.Agent
}

func (f *AgentForm) DirHeld() bool {
	return !f.valid() && f.Values().Dir != f.base().Dir
}

func (f *AgentForm) Sendable() spaceconfig.Agent {
	v := f.Values()
	if f.DirHeld() {
		v.Dir = f.base().Dir
	}
	return v
}

func (f *AgentForm) RunValue() string {
	v := strings.TrimSpace(f.Run.Text())
	if v == "" && !f.Shared.Value {
		return f.Cfg.RunProject
	}
	return v
}

func (f *AgentForm) RunChanged() bool {
	if f.Shared.Value {
		return f.RunValue() != f.Cfg.RunProject
	}
	return f.RunValue() != f.Cfg.Run
}

func (f *AgentForm) runCommand() core.SetSpaceRun {
	return core.SetSpaceRun{SpaceID: f.SpaceID, Command: f.RunValue(), Mine: !f.Shared.Value, Project: f.Shared.Value}
}

func (f *AgentForm) RunNameValue() string {
	v := strings.TrimSpace(f.RunName.Text())
	if v == "" && !f.Shared.Value {
		return f.Cfg.RunNameProject
	}
	return v
}

func (f *AgentForm) RunNameChanged() bool {
	if f.Shared.Value {
		return f.RunNameValue() != f.Cfg.RunNameProject
	}
	return f.RunNameValue() != f.Cfg.RunName
}

func (f *AgentForm) runNameCommand() core.SetSpaceLook {
	return core.SetSpaceLook{SpaceID: f.SpaceID, Key: core.LookRunName, Value: f.RunNameValue(), Mine: !f.Shared.Value, Project: f.Shared.Value}
}

func (f *AgentForm) changed() bool {
	return f.Sendable() != f.base()
}

func (f *AgentForm) settle() {
	v, run, name := f.Sendable(), f.RunValue(), f.RunNameValue()
	if f.Shared.Value {
		f.Cfg.Project, f.Cfg.RunProject, f.Cfg.RunNameProject = v, run, name
		if f.Cfg.CommandFrom != spaceconfig.LayerLocal {
			f.Cfg.Agent.Command = v.Command
		}
		if f.Cfg.DirFrom != spaceconfig.LayerLocal {
			f.Cfg.Agent.Dir = v.Dir
		}
		if f.Cfg.EffortFrom != spaceconfig.LayerLocal {
			f.Cfg.Agent.Effort = v.Effort
		}
		if f.Cfg.RunFrom != spaceconfig.LayerLocal {
			f.Cfg.Run = run
		}
		if f.Cfg.RunNameFrom != spaceconfig.LayerLocal {
			f.Cfg.RunName = name
		}
	} else {
		f.Cfg.Agent, f.Cfg.Run, f.Cfg.RunName = v, run, name
	}
	f.accountWas = f.AccountName()
}

func (f *AgentForm) valid() bool {
	f.dirErr = ""
	if err := spaceconfig.CheckDir(f.Values().Dir); err != nil {
		f.dirErr = uiview.Capitalise(strings.TrimPrefix(err.Error(), "dir "))
		return false
	}
	return true
}

func (f *AgentForm) save(path string) core.SaveSpaceConfig {
	v := f.Sendable()
	c := core.SaveSpaceConfig{Path: path, Command: v.Command, Dir: v.Dir, Shared: f.Shared.Value}
	was := f.Cfg.Agent.Effort
	if f.Shared.Value {
		was = f.Cfg.Project.Effort
	}
	if v.Effort != was {
		c.Effort = &v.Effort
	}
	return c
}

func (f *AgentForm) layerFile() string {
	if f.Shared.Value {
		return filepath.Join(spacefile.Dir, spacefile.SharedName)
	}
	return filepath.Join(spacefile.Dir, spacefile.LocalName)
}

func (f *AgentForm) layerStored() bool {
	if f.Shared.Value {
		return f.Cfg.CommandFrom == spaceconfig.LayerShared || f.Cfg.DirFrom == spaceconfig.LayerShared || f.Cfg.Project != spaceconfig.DefaultAgent
	}
	return f.Cfg.Personal()
}

func (u *SettingsView) UpdateAgentForm(gtx layout.Context, f *AgentForm) (submit bool) {
	if f.reload {
		f.load(u, f.root)
	}
	if f.resetCmd.Clicked(gtx) {
		f.Cmd.SetText(f.Cfg.Project.Command)
	}
	if f.resetDir.Clicked(gtx) {
		f.Dir.SetText(f.Cfg.Project.Dir)
	}
	if f.resetRun.Clicked(gtx) {
		f.Run.SetText(f.Cfg.RunProject)
	}
	if f.defaultCmd.Clicked(gtx) {
		f.Cmd.SetText(spaceconfig.DefaultCommand)
	}
	if f.defaultDir.Clicked(gtx) {
		f.Dir.SetText(spaceconfig.DefaultDir)
	}
	if f.defaultAccount.Clicked(gtx) {
		f.accountPick = ""
	}
	if f.useHere.Clicked(gtx) && f.sandbox != nil {
		f.sandbox.Agent = ""
	}
	if f.openFile.Clicked(gtx) {
		u.OpenInBento(filepath.Join(f.root, f.layerFile()), 0)
	}
	for _, ed := range []*widget.Editor{&f.Cmd, &f.Run, &f.RunName} {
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
	if f.Dir.Update(gtx) {
		submit = true
	}
	f.valid()
	return submit
}

func (u *SettingsView) agentSection(gtx layout.Context, f *AgentForm) layout.Dimensions {
	edited := f.edited()
	v := f.Values()
	personal := !f.Shared.Value

	var cmdHint, dirHint layout.Widget
	switch {
	case personal && v.Command != f.Cfg.Project.Command:
		cmdHint = u.projectValueHint("reset-command", &f.resetCmd, f.Cfg.Project.Command)
	case !edited && f.Cfg.CommandFrom != spaceconfig.LayerDefault:
		cmdHint = u.note("From " + layerName(f.Cfg.CommandFrom))
	}
	switch {
	case f.dirErr != "":
		dirHint = u.NoteColour(f.dirErr, theme.Danger)
	case personal && v.Dir != f.Cfg.Project.Dir:
		dirHint = u.projectValueHint("reset-dir", &f.resetDir, f.Cfg.Project.Dir)
	case edited && f.Shared.Value:
		dirHint = u.note("Saved to " + f.layerFile() + " on Create. Commit it to share with the team.")
	case edited:
		dirHint = u.note("Saved to " + f.layerFile() + " on Create, for you only.")
	case f.Cfg.DirFrom != spaceconfig.LayerDefault:
		dirHint = u.note("From " + layerName(f.Cfg.DirFrom) + " · relative to each worktree's root")
	case f.Cfg.Stored():
		dirHint = u.note("Relative to each worktree's root.")
	default:
		dirHint = u.note("Relative to each worktree's root (default; nothing saved).")
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.titledSeparator(gtx, "Agent", func(gtx layout.Context) layout.Dimensions {
				if !edited {
					return layout.Dimensions{}
				}
				return u.Checkbox("checkbox:store-shared", &f.Shared, "Store as project file")(gtx)
			})
		}),
		kit.Vspace(8),
		layout.Rigid(u.fieldWithHint("field:agent-command", "Command", &f.Cmd, spaceconfig.DefaultCommand, cmdHint)),
		kit.Vspace(12),
		layout.Rigid(u.comboFieldWithHint("agent-dir", "Working directory", &f.Dir, spaceconfig.DefaultDir, f.dirErr != "", dirHint)),
	}
	if f.cfgErr != nil {
		children = append(children, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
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

func (u *SettingsView) projectValueHint(id string, reset *widget.Clickable, project string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Only for you. Project value: ").Layout),
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, project).Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, reset, "link:"+id, "Reset")
			}),
		)
	}
}

func (u *SettingsView) note(text string) layout.Widget { return u.NoteColour(text, theme.TextDim) }

func (u *SettingsView) titledSeparator(gtx layout.Context, title string, right layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, title).Layout),
		kit.Hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(1)
			kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, h), theme.BorderLight)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}),
		kit.Hspace(8),
		layout.Rigid(right),
	)
}

func (u *SettingsView) fileProblemThen(root string, p spacefile.Problem) string {
	for _, sp := range u.State().Spaces {
		if sp.Path != "" && (sp.Path == root || uiview.ExpandHomeUI(u.Home(), sp.Path) == root) {
			pt := problemThen(sp, p, u.SpaceSettingsOf(sp).LastGood())
			if rest, ok := strings.CutPrefix(pt, "until"); ok {
				pt = "Until" + rest
			}
			return pt
		}
	}
	return "bento can't read it: fix it before Create."
}

func (u *SettingsView) spaceFileError(gtx layout.Context, p spacefile.Problem, root string, open *widget.Clickable) layout.Dimensions {
	if open.Clicked(gtx) && p.Path != "" {
		u.OpenInBento(filepath.Join(root, p.Path), p.Line)
	}
	u.AddDangerID("config-error")
	return u.Box(gtx, theme.Danger, theme.BlockedTint, u.Area("config-error", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Danger, p.Head()+":").Layout),
							kit.Hspace(6),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, p.Detail())
								l.MaxLines = 0
								return l.Layout(gtx)
							}),
						)
					}),
					kit.Vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.fileProblemThen(root, p))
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
					return u.Link(gtx, open, "link:open-config-error", "Open in Editor")
				})
			}),
		)
	}))
}

func (u *SettingsView) fieldWithHint(id, label string, ed *widget.Editor, placeholder string, hint layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(u.Field(id, label, ed, placeholder, false))}
		if hint != nil {
			children = append(children, kit.Vspace(4), layout.Rigid(hint))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) comboFieldWithHint(id, label string, c *kit.Combo, placeholder string, invalid bool, hint layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c.Invalid = invalid
		children := []layout.FlexChild{layout.Rigid(u.ComboField(id, label, c, placeholder))}
		if hint != nil {
			children = append(children, kit.Vspace(4), layout.Rigid(hint))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func FollowSaveForOf(d SettingsDialog) {
	p := d.SaveFor().Project
	d.Agent().Shared.Value, d.Sandbox().forProject, d.Worktrees().ForProject, d.Review().addShared = p, p, p, p
}

func saveForFileOf(d SettingsDialog) (path, about string) {
	const mine = "only for you: git-ignored, and overrides team settings"
	r := d.Sandbox().repo
	switch {
	case d.SpaceTab() == uiview.SpaceTabReview && d.SaveFor().Project:
		return "", "the team's: to commit, for everyone"
	case d.SpaceTab() == uiview.SpaceTabReview:
		return "", mine
	case !d.SaveFor().Project:
		if r.Local && r.Path != "" {
			path = localFileOf(r.Path)
		}
		return path, mine
	case r.Shared && r.By != "":
		return r.Path, "committed by " + r.By + " " + r.When + " · read-only to agents in every sandbox"
	case r.Shared:
		return r.Path, "uncommitted · read-only to agents in every sandbox"
	}
	return "", "not created yet · team changes write this file for you to commit"
}

func unreadOf(d SettingsDialog) error {
	if d.Sandbox().repoErr != nil {
		return d.Sandbox().repoErr
	}
	return d.Agent().cfgErr
}

func (u *SettingsView) saveForAbout(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	if err := unreadOf(d); err != nil {
		return u.spaceFileError(gtx, spacefile.ProblemOf(err), d.Agent().root, &d.Agent().openErr)
	}
	path, about := saveForFileOf(d)
	if d.SaveFor().Open.Clicked(gtx) && path != "" {
		u.OpenInBento(path, 0)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, about)
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if path == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &d.SaveFor().Open, "btn:space-file-open", "Open in Editor")
			})
		}),
	)
}

func (u *SettingsView) LoadSpaceForms(d SettingsDialog, sp core.Space) {
	d.SetTarget(sp.ID)
	d.Agent().load(u, sp.Path)
	d.Review().load(u, sp.Path)
	d.Sandbox().load(sp.Sandbox, sp.ID)
	repo, err := u.RepoFile(sp.Path)
	d.Sandbox().loadSource(repo, err)
	d.Worktrees().load(u, sp.Path, repo)
	d.GitHub().load(sp)
	d.AgentTools().Value = !sp.AgentToolsOff
	d.SetAgentToolsWas(!sp.AgentToolsOff)
	d.Sandbox().command = func() string { return d.Agent().Values().Command }
	d.Sandbox().staged = func() bool { return u.spaceFormsChanged(d) }
	d.Agent().sandbox = &d.Sandbox().Sb
	d.SaveFor().Project = d.Agent().Shared.Value && d.Sandbox().forProject && d.Worktrees().ForProject
	FollowSaveForOf(d)
	if u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
}

func (u *SettingsView) spaceAccountRow(f *AgentForm) layout.Widget {
	return u.SpaceAccountWidget(f, true)
}

func (u *SettingsView) SpaceAccountWidget(f *AgentForm, withName bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		kind := u.State().AgentTypeOf(f.Values().Command)
		name := f.AccountName()
		a, known := u.State().AccountNamed(f.SpaceID, kind, name)
		def, _ := u.State().DefaultAccount(kind)
		chosen := a
		if name == "" {
			chosen, known = def, true
		}
		if f.accountTest.Clicked(gtx) && u.AccountsSrc() != nil && known {
			u.AccountsSrc().TestAccount(chosen, "")
		}
		text := name
		switch {
		case name == "":
			text = uiview.DefaultAccount + " · " + def.Name
		case known && a.Project():
			text = "The repository's · " + a.Name
		}
		if !withName {
			f.accountMenu.Corner = lookFieldRadius
		}
		f.accountMenu.Area.Activation = pointer.ButtonPrimary
		f.accountMenu.Area.AbsolutePosition = true
		f.accountMenu.Width = 320
		agentName := u.State().AgentTypeName(kind)
		var children []layout.FlexChild
		if withName {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Account").Layout), kit.Vspace(4))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return f.accountMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if name != "" && !known {
						border = theme.Danger
					}
					return u.Area("space-account", func(gtx layout.Context) layout.Dimensions {
						if !withName {
							return u.widePopUpFace(gtx, border, text)
						}
						return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, text).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return uiview.SmallIcon(gtx, u.Icons().Dropdown, theme.IconChevron)
								}),
							)
						})
					})(gtx)
				}, func() []menus.MenuItem {
					items := []menus.MenuItem{{Id: "space-account:default", Label: uiview.DefaultAccount, Hint: def.Name, Radio: true, Ticked: name == "", Action: func() { f.accountPick = "" }}, menus.Separator()}
					if sp, ok := u.State().Space(f.SpaceID); ok {
						for _, pa := range sp.Accounts {
							if pa.Agent.Name() != kind.Name() {
								continue
							}
							items = append(items, menus.MenuItem{Id: "space-account:" + string(pa.ID), Label: "The repository's · " + pa.Name, Hint: u.AccountMenuHint(pa), Radio: true, Ticked: name == pa.Name, Action: func() { f.accountPick = pa.Name }})
						}
					}
					for _, ma := range u.State().MacAccounts(kind) {
						items = append(items, menus.MenuItem{Id: "space-account:" + string(ma.ID), Label: ma.Name, Hint: u.AccountMenuHint(ma), Radio: true, Ticked: name == ma.Name, Action: func() { f.accountPick = ma.Name }})
					}
					return append(items, menus.Separator(), menus.MenuItem{Id: "space-account:add", Label: "Add Account…", Action: func() {
						u.StackDialog(func() {
							u.OpenSettingsAt(uiview.PageAccounts)
							u.openAddAccount()
						})
					}})
				})
			}),
			kit.Vspace(5),
		)
		if withName {
			children = append(children, layout.Rigid(u.defaultRow("account", name == "", def.Name, false, "Settings › Accounts", &f.defaultAccount)), kit.Vspace(3))
		}
		switch {
		case !known:
			children = append(children, layout.Rigid(u.NoteColour("No "+agentName+" account is named "+name+": pick one, or add it in Settings › Accounts.", theme.Danger)))
		case a.Project() && a.SignsInItself():
			children = append(children,
				layout.Rigid(u.detailNote("Written in .bento/space.yml: a Claude plan, signed in with claude where its agents run. Only this project can use it.")),
				kit.Vspace(6),
				layout.Rigid(u.projectAccountBox(a, &f.accountTest)),
			)
		case a.Project():
			children = append(children,
				layout.Rigid(u.detailNote("Written in .bento/space.yml: its key comes from the script below. Only this project can use it.")),
				kit.Vspace(6),
				layout.Rigid(u.projectAccountBox(a, &f.accountTest)),
				kit.Vspace(6),
				layout.Rigid(u.detailNote(u.projectScriptNote(f.SpaceID))),
			)
		default:
			about := "This space runs " + kind.Name() + ", so these are " + agentName + " accounts."
			if kind.Name() == string(core.AgentClaude) {
				about += " Spaces using codex list Codex accounts."
			}
			about += " Running agents keep their current account until restarted."
			if f.SpaceID == core.DraftSpaceID {
				about = agentName + "'s accounts, as the space starts " + kind.Name() + ". Its key is added outside the sandbox: agents never see it."
				if chosen.SignsInItself() {
					about = agentName + "'s accounts, as the space starts " + kind.Name() + ". A Claude plan's " + PlanSandboxWords
				}
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.detailNote(about)),
					kit.Vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &f.accountTest, "btn:space-account-test", "Test This Account")
							}),
							kit.Hspace(10),
							layout.Flexed(1, u.testedState(chosen)),
						)
					}),
					layout.Rigid(u.testedOutputBox(chosen)),
				)
			}))
			if name != "" {
				children = append(children, kit.Vspace(4), layout.Rigid(u.detailNote(a.Name+" is an account of this Mac, so the choice can only be yours: "+filepath.Join(spacefile.Dir, spacefile.LocalName)+", which git ignores.")))
			}
			if line := u.accountSignInLine(f, chosen); line != nil {
				children = append(children, kit.Vspace(4), layout.Rigid(line))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) formSignInPlace(f *AgentForm) core.SignInPlace {
	sp, _ := u.State().Space(f.SpaceID)
	sb := sp.Sandbox
	if f.SpaceID == core.DraftSpaceID && u.ShownDialog().IsDraft() {
		sb = u.ShownDialog().Sandbox().Sb
	}
	if sb.On() {
		return core.SignInSandboxes
	}
	return core.SignInThisMac
}

func (u *SettingsView) accountSignInLine(f *AgentForm, acc core.Account) layout.Widget {
	from := core.SignInFromUnsaid
	if f.SpaceID == core.DraftSpaceID {
		from = core.SignInFromNewSpace
	}
	need, ok := u.SignInNeedAt(acc, u.formSignInPlace(f), from)
	if !ok {
		return nil
	}
	words := u.detailNote(need.Words)
	if need.Missing {
		words = u.dotLine(need.Words, SbRed(), true)
	}
	words = u.Area("space-account-sign-in-why", words)
	if need.SignIn == nil {
		return words
	}
	return func(gtx layout.Context) layout.Dimensions {
		if f.accountSignIn.Clicked(gtx) {
			u.Sink().Push(need.SignIn)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, words),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &f.accountSignIn, "btn:space-account-sign-in", "Sign In…", true)
			}),
		)
	}
}

func (u *SettingsView) spaceEffortWidget(f *AgentForm, kind core.AgentKind) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		f.effortMenu.Corner = lookFieldRadius
		f.effortMenu.Area.Activation = pointer.ButtonPrimary
		f.effortMenu.Area.AbsolutePosition = true
		f.effortMenu.Width = 320
		return f.effortMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("space-effort", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, theme.BorderLight, core.EffortName(f.Effort))
			})(gtx)
		}, func() []menus.MenuItem {
			items := []menus.MenuItem{{Id: "space-effort:default", Label: core.EffortName(""), Radio: true, Ticked: f.Effort == "", Action: func() { f.Effort = "" }}, menus.Separator()}
			for _, level := range kind.EffortLevels() {
				items = append(items, menus.MenuItem{Id: "space-effort:" + level, Label: core.EffortName(level), Radio: true, Ticked: f.Effort == level, Action: func() { f.Effort = level }})
			}
			return items
		})
	}
}

func (u *SettingsView) AccountMenuHint(a core.Account) string {
	for _, l := range u.State().AccountMeter(a.ID).Limits {
		if l.Kind == "session" {
			return fmt.Sprintf("5h %d%%", int(usage.LiveLimit(l, u.Now()).Percent))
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

func (u *SettingsView) testedState(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.AccountsSrc() == nil {
			return layout.Dimensions{}
		}
		t, ok := u.AccountsSrc().AccountTestOf(a.ID)
		switch {
		case !ok:
			return layout.Dimensions{}
		case t.Running:
			return u.UnderLoad(gtx, "space-account-test-wait", accountTestLoad(a, t), layout.Inset{}, u.dotLine("Testing…", theme.TextDim, false))
		case t.OK:
			return u.Area("space-account-state", u.dotLine(t.Line, testInk(t), true))(gtx)
		}
		line := u.Area("space-account-state", u.dotLine(t.Line, SbRed(), true))
		if !u.testOutputOpens() {
			return line(gtx)
		}
		return u.withTestOutput(line, "space-account-state", dotLineLead, a, t)(gtx)
	}
}

func (u *SettingsView) testedOutputBox(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.AccountsSrc() == nil || u.testOutputOpens() {
			return layout.Dimensions{}
		}
		t, ok := u.AccountsSrc().AccountTestOf(a.ID)
		if !ok {
			return layout.Dimensions{}
		}
		return u.testOutputBox(gtx, "space-account-state", a.ID, t)
	}
}

func (u *SettingsView) projectAccountBox(a core.Account, test *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		_, _, code := u.wayTitle(a)
		if a.Way == core.WayScript {
			code = strings.TrimSpace(a.Value)
		}
		return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
			var lines []layout.FlexChild
			for _, l := range strings.Split(code, "\n") {
				lines = append(lines, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, l).Layout))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.SignsInItself() {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, u.Area("space-account-script", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
					}))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.SignsInItself() {
						return layout.Dimensions{}
					}
					return kit.Hline(theme.Border)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						opens := u.testOutputOpens()
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, u.accountStateOf(a, opens)),
									kit.Hspace(10),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, test, "btn:space-account-test", "Test")
									}),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								t, shown := u.stateTest(a)
								if opens || !shown {
									return layout.Dimensions{}
								}
								return u.testOutputBox(gtx, "account-status:"+string(a.ID), a.ID, t)
							}),
						)
					})
				}),
			)
		})
	}
}

func (u *SettingsView) projectScriptNote(spaceID core.ID) string {
	return "Runs on your Mac as you and asks for confirmation on first run for its exact text (Runs on your Mac). To use your own plan instead, choose one of your personal accounts above."
}
