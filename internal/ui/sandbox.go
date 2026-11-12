package ui

import (
	"image"
	"image/color"
	"reflect"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type SandboxSource interface {
	SandboxDetection() (detect.Detection, bool)
	RefreshSandboxDetection()
	SandboxPlanText(spaceID, worktreeID core.ID) string
	SecretStatus(spaceID core.ID, name string) sandbox.SecretStatus
	TestSecret(spaceID core.ID, s core.Secret, approved map[string]bool)
	SandboxCaches(spaceID core.ID) ([]caches.Found, []caches.Folder)
	SandboxServices(spaceID core.ID) []sandbox.ServiceStatus
	PasteImage(paneID core.ID)
	PasteWithoutText(paneID core.ID)
	RepoSandbox(root string) (sandbox.RepoFile, error)
	SpaceWorktree(root string) (w spacefile.Worktree, mine bool, err error)
	SandboxDisk() sandbox.DiskState
	RefreshSandboxDisk()
	BuildSandboxImage()
	CleanSandbox()
	SandboxCacheState(spaceID core.ID) sandbox.CacheState
	RefreshSandboxCaches(spaceID core.ID)
	EmptySandboxCaches(spaceID core.ID)
	SpaceTools(spaceID core.ID) tools.State
	SpaceImage(spaceID core.ID) sandbox.SpaceImage
	RebuildSpaceImage(spaceID core.ID)
	OpenEngine(name string)
	ExceptionStatus(addr string) string
	SandboxGPU(t core.SandboxType) sandbox.GPUReport
	VerifySandbox(spaceID core.ID)
	SandboxVerify(spaceID core.ID) probe.State
	StartMeasure(spaceID core.ID, types []core.SandboxType)
	CancelMeasure()
	SandboxMeasure() measure.State
	MeasureBusy() string
	MeasureWhenIdle(spaceID core.ID)
	SandboxVMs() ([]sandbox.VMInfo, bool)
	RefreshVMs()
	StopVM(spaceID core.ID)
	DeleteVM(spaceID core.ID)
	VMDisk(spaceID core.ID) (sandbox.VMDisk, bool)
	RefreshVMDisk(spaceID core.ID)
	GrowVM(paneID core.ID, gb int) error
	CleanVM(spaceID, paneID core.ID)
	ContinueVMFull(paneID core.ID)
}

func (u *UI) SetSandbox(s SandboxSource) { u.sandbox = s }

func sbAmber() colour { return theme.StatusColor(core.Working) }
func sbGreen() colour { return theme.StatusColor(core.Done) }
func sbRed() colour   { return theme.Danger }

type sandboxIcons struct {
	types   map[core.SandboxType]*widget.Icon
	options map[sandbox.Option]*widget.Icon
	check   *widget.Icon
	cross   *widget.Icon
	partly  *widget.Icon
	shield  *widget.Icon
}

func newSandboxIcons() sandboxIcons {
	return sandboxIcons{
		types: map[core.SandboxType]*widget.Icon{
			core.SandboxNone:   mustIcon(icons.ActionLockOpen),
			core.SandboxMac:    mustIcon(icons.HardwareLaptopMac),
			core.SandboxDocker: mustIcon(icons.ActionViewModule),
			core.SandboxVM:     mustIcon(icons.HardwareComputer),
		},
		options: map[sandbox.Option]*widget.Icon{
			sandbox.OptFiles:     mustIcon(icons.FileFolder),
			sandbox.OptGit:       mustIcon(icons.CommunicationCallSplit),
			sandbox.OptWorktrees: mustIcon(icons.FileFolderShared),
			sandbox.OptHome:      mustIcon(icons.ActionHome),
			sandbox.OptCaches:    mustIcon(icons.DeviceStorage),
			sandbox.OptNetwork:   mustIcon(icons.SocialPublic),
			sandbox.OptSecrets:   mustIcon(icons.CommunicationVPNKey),
			sandbox.OptDocker:    mustIcon(icons.ActionViewModule),
			sandbox.OptTools:     mustIcon(icons.ActionBuild),
			sandbox.OptPorts:     mustIcon(icons.ActionSettingsEthernet),
			sandbox.OptLimits:    mustIcon(icons.DeviceDataUsage),
			sandbox.OptImage:     mustIcon(icons.ImageFilterNone),
			sandbox.OptAgent:     mustIcon(icons.ActionCode),
			sandbox.OptSetup:     mustIcon(icons.ActionSettingsApplications),
			sandbox.OptExtras:    mustIcon(icons.HardwareMemory),
			sandbox.OptGPU:       mustIcon(icons.HardwareDeveloperBoard),
			sandbox.OptSudo:      mustIcon(icons.ActionSupervisorAccount),
		},
		check:  mustIcon(icons.NavigationCheck),
		cross:  mustIcon(icons.NavigationClose),
		partly: mustIcon(icons.ContentRemove),
		shield: mustIcon(icons.ActionVerifiedUser),
	}
}

func (u *UI) typeState(t core.SandboxType) (selectable bool, status string, colour color.NRGBA) {
	if t == core.SandboxNone {
		return true, "Always available", theme.TextDim
	}
	if u.sandbox == nil {
		return false, "Not available", theme.TextDim
	}
	det, ok := u.sandbox.SandboxDetection()
	if !ok {
		return false, "Checking…", theme.TextDim
	}
	if u.sandboxRuns(t) {
		switch t {
		case core.SandboxVM:
			return true, "Lima · one VM per space", theme.TextDim
		case core.SandboxMac:
			return true, "Built into macOS", theme.TextDim
		case core.SandboxDocker:
			e, _ := det.Engine(u.state.Sandboxing.Engine)
			return true, e.Name + " " + e.Version + " · running", theme.TextDim
		}
	}
	switch t {
	case core.SandboxVM:
		return false, "Needs Lima: brew install lima", theme.TextDim
	case core.SandboxMac:
		if !det.Mac.Available {
			return false, det.Mac.Detail, theme.TextDim
		}
	case core.SandboxDocker:
		if _, ok := det.Engine(u.state.Sandboxing.Engine); !ok {
			return false, engineProblem(det), sbRed()
		}
	}
	if !sandbox.Implemented(t) {
		return false, "Not in this version yet", theme.TextDim
	}
	return false, "Not available", theme.TextDim
}

func engineProblem(det detect.Detection) string {
	for _, e := range det.Engines {
		if e.TooOld {
			return e.Name + " is too old · needs " + detect.MinDesktop
		}
	}
	for _, e := range det.Engines {
		if !e.Running {
			return e.Name + " isn't running"
		}
	}
	if len(det.Engines) == 0 {
		return "No Docker found"
	}
	return "Docker doesn't answer"
}

type sandboxForm struct {
	sb         core.Sandbox
	spaceID    core.ID
	vm         vmForm
	loaded     core.Sandbox
	repo       sandbox.RepoFile
	repoErr    error
	forProject bool
	fromRows   [2]widget.Clickable
	openFile   widget.Clickable

	typeRows                              [4]widget.Clickable
	mores                                 [4]widget.Clickable
	more                                  [4]bool
	nets                                  [4]widget.Clickable
	rows                                  map[sandbox.Option]*widget.Clickable
	grants                                []core.GrantSandbox
	confirm                               *sandboxConfirm
	netVerify, compareVerify, comparePage widget.Clickable

	command func() string
	staged  func() bool

	usual     widget.Bool
	portNum   widget.Editor
	portName  widget.Editor
	addPort   widget.Clickable
	portKeeps []widget.Clickable
	portDrops []widget.Clickable
	except    widget.Editor
	addExcept widget.Clickable
	exDrops   []widget.Clickable
	check     widget.Clickable
	secrets   secretsSheet
	caches    cachesSheet
	image     imageSheet
	setup     setupSheet
}

func (f *sandboxForm) load(sb core.Sandbox, spaceID core.ID) {
	*f = sandboxForm{sb: sb, loaded: sb, spaceID: spaceID, rows: map[sandbox.Option]*widget.Clickable{}}
	f.secrets.editing = -1
	for _, ed := range []*widget.Editor{&f.portNum, &f.portName, &f.except} {
		ed.SingleLine, ed.Submit = true, true
	}
}

func (f *sandboxForm) loadSource(repo sandbox.RepoFile, repoErr error) {
	f.repo, f.forProject, f.repoErr = repo, repo.Shared, repoErr
}

func (f *sandboxForm) following() bool { return f.repo.Shared }

func (f *sandboxForm) edited() bool {
	return !sameSandbox(f.sb, f.loaded) || len(f.grants) > 0
}

func (f *sandboxForm) ready() bool {
	return !f.sb.On() || f.sb.Network != core.NetUnset
}

func (f *sandboxForm) setType(t core.SandboxType, usual core.NetworkMode) {
	if f.sb.Type == t {
		return
	}
	if !f.sb.On() && f.sb.Preset == "" {
		f.sb = sandbox.Balanced(t)
	}
	f.sb.Type = t
	if f.sb.Network != core.NetUnset && !containsNet(sandbox.NetworkModes(t), f.sb.Network) {
		f.sb.Network = core.NetUnset
	}
	if f.sb.Network == core.NetUnset && containsNet(sandbox.NetworkModes(t), usual) {
		f.sb.Network = usual
	}
}

func containsNet(modes []core.NetworkMode, m core.NetworkMode) bool {
	for _, x := range modes {
		if x == m && m != core.NetUnset {
			return true
		}
	}
	return false
}

func (f *sandboxForm) row(o sandbox.Option) *widget.Clickable {
	if f.rows == nil {
		f.rows = map[sandbox.Option]*widget.Clickable{}
	}
	c, ok := f.rows[o]
	if !ok {
		c = new(widget.Clickable)
		f.rows[o] = c
	}
	return c
}

func (f *sandboxForm) grant(kind core.GrantKind, value string) {
	if kind == "" {
		return
	}
	for _, g := range f.grants {
		if g.Kind == kind && g.Value == value {
			return
		}
	}
	f.grants = append(f.grants, core.GrantSandbox{Kind: kind, SpaceID: f.spaceID, Value: value})
}

func (f *sandboxForm) commands(spaceID core.ID) []core.Command {
	var out []core.Command
	for _, g := range f.grants {
		g.SpaceID = spaceID
		out = append(out, g)
	}
	if !sameSandbox(f.sb, f.loaded) {
		out = append(out, core.SetSpaceSandbox{SpaceID: spaceID, Sandbox: f.sb, Project: f.forProject})
	}
	return out
}

func sameSandbox(a, b core.Sandbox) bool {
	if !reflect.DeepEqual(a.Frozen, b.Frozen) || !reflect.DeepEqual(a.FrozenPackages, b.FrozenPackages) {
		return false
	}
	a.Frozen, b.Frozen, a.FrozenPackages, b.FrozenPackages = nil, nil, nil, nil
	return sandbox.Key(a) == sandbox.Key(b)
}

func sbRadio(gtx layout.Context, on, disabled bool) layout.Dimensions {
	size := gtx.Dp(14)
	border := theme.TextDim
	if on {
		border = theme.Accent
	}
	if disabled {
		border = theme.TextFaint
	}
	r := size / 2
	fillEllipse(gtx, image.Rectangle{Max: image.Pt(size, size)}, border)
	in := gtx.Dp(1.5)
	fillEllipse(gtx, image.Rectangle{Min: image.Pt(in, in), Max: image.Pt(size-in, size-in)}, theme.Bg)
	if on {
		d := r / 2
		fillEllipse(gtx, image.Rectangle{Min: image.Pt(r-d, r-d), Max: image.Pt(r+d, r+d)}, theme.Accent)
	}
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func sbIcon(ic *widget.Icon, c color.NRGBA, size unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return drawIcon(gtx, ic, c)
	}
}

func (u *UI) point(ic *widget.Icon, c color.NRGBA, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1}.Layout(gtx, sbIcon(ic, c, 12))
			}),
			hspace(5),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
		)
	}
}

func (u *UI) listColumn(title string, lines []layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout),
			vspace(4),
		}
		for _, l := range lines {
			children = append(children, layout.Rigid(l), vspace(3))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) typeLists(t core.SandboxType) layout.Widget {
	w := sandbox.WordsOf(t)
	ic := u.sbIcons
	var works, wont, protects []layout.Widget
	for _, s := range w.Works {
		works = append(works, u.point(ic.check, sbGreen(), s))
	}
	for _, s := range w.WontWork {
		wont = append(wont, u.point(ic.cross, sbRed(), s))
	}
	for _, p := range w.Protects {
		switch p.Avail {
		case sandbox.Works:
			protects = append(protects, u.point(ic.check, sbGreen(), p.Text))
		case sandbox.SafeByDefault:
			protects = append(protects, u.point(ic.partly, sbAmber(), p.Text))
		default:
			protects = append(protects, u.point(ic.cross, sbRed(), p.Text))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, u.listColumn("Works", works)),
			hspace(12),
			layout.Flexed(1, u.listColumn("Won't work", wont)),
			hspace(12),
			layout.Flexed(1, u.listColumn("Protects", protects)),
		)
	}
}

func (u *UI) sandboxPicker(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	usual := u.state.Sandboxing.UsualNetwork
	for i, t := range core.SandboxTypes {
		if f.mores[i].Clicked(gtx) {
			f.more[i] = !f.more[i]
		}
		if f.typeRows[i].Clicked(gtx) {
			if ok, _, _ := u.typeState(t); ok {
				f.setType(t, usual)
			}
		}
	}
	u.updateSettingsFrom(gtx, f)
	u.updateNetworkChoice(gtx, f)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.titledSeparator(gtx, "Runs in", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
		}),
		vspace(8),
	}
	for i, t := range core.SandboxTypes {
		if !u.sandboxTypeOffered(t, f.loaded.Type) {
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.typeRow(gtx, f, i, t)
		}), vspace(6))
	}
	if f.sb.On() && f.sb.Network == core.NetUnset {
		children = append(children, layout.Rigid(u.area("sandbox-needs-network", u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), "Choose a network to continue").Layout)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) typeRow(gtx layout.Context, f *sandboxForm, i int, t core.SandboxType) layout.Dimensions {
	selectable, status, statusColour := u.typeState(t)
	on := f.sb.Type == t
	nameColour, iconColour := theme.Text, theme.TextDim
	if !selectable {
		nameColour, iconColour = theme.TextFaint, theme.TextFaint
	}
	border := theme.BorderLight
	if on {
		border = theme.Accent
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return sbRadio(gtx, on, !selectable) })
				}),
				hspace(8),
				layout.Rigid(sbIcon(u.sbIcons.types[t], iconColour, 16)),
				hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(u.sandboxTypeName(t, u.label(theme.FontUIBold, theme.TextSize, nameColour, t.Name()).Layout)),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(u.area("sandbox-status:"+t.Key(), u.label(theme.FontUI, theme.TextSizeSmall, statusColour, status).Layout)),
							)
						}),
						vspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sandbox.WordsOf(t).Line)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
					)
				}),
				hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic := u.icons.collapsed
					if f.more[i] {
						ic = u.icons.expanded
					}
					return u.iconButton(gtx, &f.mores[i], "sandbox-type-more:"+t.Key(), ic, false, 18)
				}),
			)
		})
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if on {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(6))
			}
			u.strokeRoundRect(gtx, gtx.Constraints.Min, border, gtx.Dp(6))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.typeRows[i].Layout(gtx, labelledBox("sandbox-type:"+t.Key(), head))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !f.more[i] {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 40, Right: 12, Bottom: 10}.Layout(gtx, u.area("sandbox-lists:"+t.Key(), u.typeLists(t)))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !on || t == core.SandboxNone {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 40, Right: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.sandboxInline(gtx, f)
					})
				}),
			)
		}),
	)
}

func (u *UI) sandboxInline(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.settingsFrom(gtx, f) }),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.presetSummary(f.sb))
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.networkChoice(gtx, f, false) }),
	)
}

func (u *UI) presetSummary(sb core.Sandbox) string {
	var parts []string
	switch sb.Git {
	case core.GitHidden:
		parts = append(parts, "no git inside")
	case core.GitCommit:
		parts = append(parts, "git: commits in worktrees")
	default:
		parts = append(parts, "git read-only")
	}
	switch sb.Worktrees {
	case core.WorktreesRead:
		parts = append(parts, "other worktrees read-only")
	case core.WorktreesWrite:
		parts = append(parts, "other worktrees writable")
	}
	switch sb.Home {
	case core.HomeLive:
		parts = append(parts, "your skills and CLAUDE.md, read-only")
	case core.HomeShared:
		parts = append(parts, "shared Claude config")
	default:
		parts = append(parts, "nothing of your ~/.claude")
	}
	switch {
	case sb.Docker == core.DockerSocket && sb.Type == core.SandboxVM:
		parts = append(parts, "the VM's own Docker")
	case sb.Docker == core.DockerSocket:
		parts = append(parts, "your Docker's socket")
	case sb.Type.Containers():
		parts = append(parts, "no Docker for the agent")
	}
	line := strings.Join(parts, " · ")
	return line + ".\nCaches per space. Secrets: only the ones listed in Space Settings."
}

func presetLabel(n string) string {
	switch n {
	case sandbox.PresetBalanced:
		return "Balanced"
	case sandbox.PresetCustom:
		return "Custom…"
	}
	return n
}

func (u *UI) updateNetworkChoice(gtx layout.Context, f *sandboxForm) {
	for i, w := range sandbox.NetworkWords(f.sb.Type) {
		if i < len(f.nets) && f.nets[i].Clicked(gtx) {
			u.chooseNetwork(f, w.Mode)
		}
	}
	if f.usual.Update(gtx) {
		if f.usual.Value && f.sb.Network != core.NetUnset {
			u.sink.Push(core.SetSandboxDefaults{DefaultType: u.state.Sandboxing.DefaultType, UsualNetwork: f.sb.Network, Engine: u.state.Sandboxing.Engine})
		}
	}
}

func (u *UI) chooseNetwork(f *sandboxForm, m core.NetworkMode) {
	if m == core.NetHost && !u.granted(f, core.GrantHostNetwork, "host") {
		f.confirm = hostConfirm()
		return
	}
	f.sb.Network = m
}

func (u *UI) granted(f *sandboxForm, kind core.GrantKind, value string) bool {
	for _, g := range f.grants {
		if g.Kind == kind && g.Value == value {
			return true
		}
	}
	return f.spaceID != "" && u.state.Sandboxing.Granted(kind, f.spaceID, u.state.SpaceRepo(f.spaceID), value)
}

func (u *UI) networkChoice(gtx layout.Context, f *sandboxForm, remember bool) layout.Dimensions {
	words := sandbox.NetworkWords(f.sb.Type)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Network").Layout),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.sb.Network != core.NetUnset {
						return layout.Dimensions{}
					}
					return u.pill(gtx, sbAmber(), theme.TextOnAccent, "choose one")
				}),
			)
		}),
		vspace(6),
	}
	for i, w := range words {
		on := f.sb.Network == w.Mode
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return f.nets[i].Layout(gtx, labelledBox("sandbox-net:"+string(w.Mode), func(gtx layout.Context) layout.Dimensions {
				return u.netCard(gtx, w, on)
			}))
		}), vspace(5))
	}
	if remember {
		children = append(children, layout.Rigid(u.checkbox("checkbox:usual-network", &f.usual, "Remember as my usual choice for new spaces")))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) netCard(gtx layout.Context, w sandbox.NetWords, on bool) layout.Dimensions {
	border := theme.BorderLight
	if on {
		border = theme.Accent
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			u.strokeRoundRect(gtx, gtx.Constraints.Min, border, gtx.Dp(5))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 7, Bottom: 7, Left: 9, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return sbRadio(gtx, on, false) })
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						name := theme.Text
						if w.Mode == core.NetHost {
							name = sbAmber()
						}
						works := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Works: "+w.Works)
						works.MaxLines = 0
						wont := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Won't work: "+w.Wont)
						wont.MaxLines = 0
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, name, w.Name).Layout),
							vspace(2),
							layout.Rigid(works.Layout),
							layout.Rigid(wont.Layout),
						)
					}),
				)
			})
		}),
	)
}

func (d *dialogState) chosenSandbox() core.Sandbox {
	return d.sandbox.sb
}

func (u *UI) scrolled(gtx layout.Context, l *widget.List, w layout.Widget) layout.Dimensions {
	l.Axis = layout.Vertical
	limit := min(gtx.Dp(560), gtx.Constraints.Max.Y-gtx.Dp(120))
	if limit < gtx.Dp(160) {
		limit = gtx.Dp(160)
	}
	if gtx.Constraints.Max.Y > limit {
		gtx.Constraints.Max.Y = limit
	}
	gtx.Constraints.Min.Y = 0
	return u.materialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 10}.Layout(gtx, w)
	})
}

func (u *UI) availability(o sandbox.Option, c sandbox.Cell) layout.Widget {
	switch c.Avail {
	case sandbox.SafeByDefault:
		return u.area("sandbox-safe:"+string(o), u.label(theme.FontUI, theme.TextSizeSmall, sbGreen(), "Safe by default · "+c.Text).Layout)
	case sandbox.NotAvailable:
		return u.area("sandbox-unavailable:"+string(o), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Not available · "+c.Text).Layout)
	}
	return func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
}
