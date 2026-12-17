package settingsview

import (
	"image/color"
	"reflect"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type SandboxSource interface {
	SandboxDetection() (detect.Detection, bool)
	RefreshSandboxDetection()
	SandboxPlanText(spaceID, worktreeID core.ID) string
	SecretStatus(spaceID core.ID, name string) sandbox.SecretStatus
	TestSecret(spaceID core.ID, s core.Secret, approved map[string]bool)
	SandboxCaches(spaceID core.ID) ([]caches.Found, []caches.Folder)
	SandboxServices(spaceID core.ID) []sandbox.ServiceStatus
	PasteInTab(paneID core.ID, text string, ctrlV bool, ask func(core.PictureAsk, func(int)), typeText func())
	RepoSandbox(root string) (sandbox.RepoFile, error)
	SpaceWorktree(root string) (w spacefile.Worktree, mine bool, err error)
	SandboxDisk() sandbox.DiskState
	RefreshSandboxDisk()
	MacConfig() (sandbox.MacConfig, bool)
	RefreshMacConfig()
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
	SandboxVerifyRun(spaceID core.ID) isolation.Run
	StopVerifySandbox(spaceID core.ID)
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
	FullDisk(paneID core.ID) (sandbox.FullDisk, bool)
	CleanFullDisk(paneID core.ID)
}

func SbRed() kit.Colour { return theme.Danger }

func NewSandboxIcons() uiview.SandboxIcons {
	return uiview.SandboxIcons{
		Types: map[core.SandboxType]*widget.Icon{
			core.SandboxNone:   kit.MustIcon(kit.ShieldOffIcon()),
			core.SandboxMac:    kit.MustIcon(icons.HardwareLaptopMac),
			core.SandboxDocker: kit.MustIcon(icons.ActionViewModule),
			core.SandboxVM:     kit.MustIcon(icons.HardwareComputer),
		},
		Options: map[sandbox.Option]*widget.Icon{
			sandbox.OptFiles:     kit.MustIcon(icons.FileFolder),
			sandbox.OptGit:       kit.MustIcon(icons.CommunicationCallSplit),
			sandbox.OptWorktrees: kit.MustIcon(icons.FileFolderShared),
			sandbox.OptHome:      kit.MustIcon(icons.ActionHome),
			sandbox.OptCaches:    kit.MustIcon(icons.DeviceStorage),
			sandbox.OptNetwork:   kit.MustIcon(icons.SocialPublic),
			sandbox.OptSecrets:   kit.MustIcon(icons.CommunicationVPNKey),
			sandbox.OptDocker:    kit.MustIcon(icons.ActionViewModule),
			sandbox.OptTools:     kit.MustIcon(icons.ActionBuild),
			sandbox.OptPorts:     kit.MustIcon(icons.ActionSettingsEthernet),
			sandbox.OptLimits:    kit.MustIcon(icons.DeviceDataUsage),
			sandbox.OptImage:     kit.MustIcon(icons.ImageFilterNone),
			sandbox.OptAgent:     kit.MustIcon(icons.ActionCode),
			sandbox.OptSetup:     kit.MustIcon(icons.ActionSettingsApplications),
			sandbox.OptExtras:    kit.MustIcon(icons.HardwareMemory),
			sandbox.OptGPU:       kit.MustIcon(icons.HardwareDeveloperBoard),
			sandbox.OptSudo:      kit.MustIcon(icons.ActionSupervisorAccount),
		},
		Check:  kit.MustIcon(icons.NavigationCheck),
		Cross:  kit.MustIcon(icons.NavigationClose),
		Partly: kit.MustIcon(icons.ContentRemove),
		Shield: kit.MustIcon(icons.ActionVerifiedUser),
	}
}

func (u *SettingsView) TypeState(t core.SandboxType) (selectable bool, status string, colour color.NRGBA) {
	if t == core.SandboxNone {
		return true, "Always available", theme.TextDim
	}
	if u.Sandbox() == nil {
		return false, "Not available", theme.TextDim
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		return false, "Checking…", theme.TextDim
	}
	if u.SandboxRuns(t) {
		switch t {
		case core.SandboxVM:
			return true, "Lima · one VM per space", theme.TextDim
		case core.SandboxMac:
			return true, "Built into macOS", theme.TextDim
		case core.SandboxDocker:
			e, _ := det.Engine(u.State().Sandboxing.Engine)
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
		if _, ok := det.Engine(u.State().Sandboxing.Engine); !ok {
			return false, engineProblem(det), SbRed()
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

type SandboxForm struct {
	Sb         core.Sandbox
	spaceID    core.ID
	vm         vmForm
	Loaded     core.Sandbox
	repo       sandbox.RepoFile
	repoErr    error
	forProject bool
	fromRows   [2]widget.Clickable
	openFile   widget.Clickable

	typeRows               [4]widget.Clickable
	mores                  [4]widget.Clickable
	more                   [4]bool
	nets                   [4]widget.Clickable
	rows                   map[sandbox.Option]*widget.Clickable
	grants                 []core.GrantSandbox
	skillLinks             []core.SkillLink
	takeLinks              bool
	chooseLinks            widget.Clickable
	Confirm                *sandboxConfirm
	macRead                time.Time
	netVerify, comparePage widget.Clickable
	compareVerify          uiview.IsolationButton
	compareIso             uiview.IsolationRunState

	command func() string
	staged  func() bool

	usual      widget.Bool
	memFocused bool
	portNum    widget.Editor
	addPort    widget.Clickable
	portDrops  []widget.Clickable
	except     widget.Editor
	addExcept  widget.Clickable
	exDrops    []widget.Clickable
	check      widget.Clickable
	secrets    secretsSheet
	caches     cachesSheet
	image      imageSheet
	setup      setupSheet
}

func (f *SandboxForm) load(sb core.Sandbox, spaceID core.ID) {
	*f = SandboxForm{Sb: sb, Loaded: sb, spaceID: spaceID, rows: map[sandbox.Option]*widget.Clickable{}}
	f.secrets.editing = -1
	for _, ed := range []*widget.Editor{&f.portNum, &f.except} {
		ed.SingleLine, ed.Submit = true, true
	}
}

func (f *SandboxForm) loadSource(repo sandbox.RepoFile, repoErr error) {
	f.repo, f.forProject, f.repoErr = repo, repo.Shared, repoErr
}

func (f *SandboxForm) following() bool { return f.repo.Shared }

func (f *SandboxForm) edited() bool {
	return !sameSandbox(f.Sb, f.Loaded) || len(f.grants) > 0 || f.takeLinks
}

func (f *SandboxForm) takeSkillLinks(links []core.SkillLink) {
	f.skillLinks, f.takeLinks = slices.Clone(links), true
}

func (f *SandboxForm) Ready() bool {
	return !f.Sb.On() || f.Sb.Network != core.NetUnset
}

func (f *SandboxForm) NetworkHeld() bool {
	if !f.Sb.Type.Containers() || f.Sb.Network != core.NetUnset {
		return false
	}
	return f.Loaded.Type != f.Sb.Type || f.Loaded.Network != core.NetUnset
}

func (f *SandboxForm) SetType(t core.SandboxType, usual core.NetworkMode) {
	if f.Sb.Type == t {
		return
	}
	if !f.Sb.On() && f.Sb.Preset == "" {
		others := f.Sb.OtherSpaces
		f.Sb = sandbox.Balanced(t)
		f.Sb.OtherSpaces = others
	}
	f.Sb.Type = t
	if f.Sb.Network != core.NetUnset && !containsNet(sandbox.NetworkModes(t), f.Sb.Network) {
		f.Sb.Network = core.NetUnset
	}
	if f.Sb.Network == core.NetUnset && containsNet(sandbox.NetworkModes(t), usual) {
		f.Sb.Network = usual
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

func (f *SandboxForm) row(o sandbox.Option) *widget.Clickable {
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

func (f *SandboxForm) grant(kind core.GrantKind, value string) {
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

func (f *SandboxForm) commands(spaceID core.ID) []core.Command {
	if f.NetworkHeld() {
		return nil
	}
	var out []core.Command
	for _, g := range f.grants {
		g.SpaceID = spaceID
		out = append(out, g)
	}
	if f.takeLinks {
		out = append(out, core.TakeSkillLinks{SpaceID: spaceID, Links: slices.Clone(f.skillLinks)})
	}
	if !sameSandbox(f.Sb, f.Loaded) {
		out = append(out, core.SetSpaceSandbox{SpaceID: spaceID, Sandbox: f.Sb, Project: f.forProject})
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

func (u *SettingsView) sbRadio(gtx layout.Context, on, disabled bool) layout.Dimensions {
	return u.RadioFace(gtx, on, disabled)
}

func (u *SettingsView) point(ic *widget.Icon, c color.NRGBA, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1}.Layout(gtx, uiview.SbIcon(ic, c, 12))
			}),
			kit.Hspace(5),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
		)
	}
}

func (u *SettingsView) listColumn(title string, lines []layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout),
			kit.Vspace(4),
		}
		for _, l := range lines {
			children = append(children, layout.Rigid(l), kit.Vspace(3))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) typeLists(t core.SandboxType) layout.Widget {
	w := sandbox.WordsOf(t)
	ic := u.SbIcons()
	var works, wont, protects []layout.Widget
	for _, s := range w.Works {
		works = append(works, u.point(ic.Check, uiview.SbGreen(), s))
	}
	for _, s := range w.WontWork {
		wont = append(wont, u.point(ic.Cross, SbRed(), s))
	}
	for _, p := range w.Protects {
		switch p.Avail {
		case sandbox.Works:
			protects = append(protects, u.point(ic.Check, uiview.SbGreen(), p.Text))
		case sandbox.SafeByDefault:
			protects = append(protects, u.point(ic.Partly, uiview.SbAmber(), p.Text))
		default:
			protects = append(protects, u.point(ic.Cross, SbRed(), p.Text))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, u.listColumn("Works", works)),
			kit.Hspace(12),
			layout.Flexed(1, u.listColumn("Won't work", wont)),
			kit.Hspace(12),
			layout.Flexed(1, u.listColumn("Protects", protects)),
		)
	}
}

func (u *SettingsView) sandboxPicker(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	usual := u.State().Sandboxing.UsualNetwork
	for i, t := range core.SandboxTypes {
		if f.mores[i].Clicked(gtx) {
			f.more[i] = !f.more[i]
		}
		if f.typeRows[i].Clicked(gtx) {
			if ok, _, _ := u.TypeState(t); ok {
				f.SetType(t, usual)
			}
		}
	}
	u.updateSettingsFrom(gtx, f)
	u.updateNetworkChoice(gtx, f)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.titledSeparator(gtx, "Runs in", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
		}),
		kit.Vspace(8),
	}
	for i, t := range core.SandboxTypes {
		if !u.SandboxTypeOffered(t, f.Loaded.Type) {
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.typeRow(gtx, f, i, t)
		}), kit.Vspace(6))
	}
	if f.Sb.On() && f.Sb.Network == core.NetUnset {
		children = append(children, layout.Rigid(u.Area("sandbox-needs-network", u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), "Choose a network to continue").Layout)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) typeRow(gtx layout.Context, f *SandboxForm, i int, t core.SandboxType) layout.Dimensions {
	selectable, status, statusColour := u.TypeState(t)
	on := f.Sb.Type == t
	nameColour, iconColour := theme.Text, theme.TextDim
	if !selectable {
		nameColour, iconColour = theme.TextFaint, theme.TextFaint
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.sbRadio(gtx, on, !selectable) })
				}),
				kit.Hspace(8),
				layout.Rigid(uiview.SbIcon(u.SbIcons().Types[t], iconColour, 16)),
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(u.SandboxTypeName(t, u.Label(theme.FontUIBold, theme.TextSize, nameColour, t.Name()).Layout)),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(u.Area("sandbox-status:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeSmall, statusColour, status).Layout)),
							)
						}),
						kit.Vspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sandbox.WordsOf(t).Line)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if status != "Checking…" {
								return layout.Dimensions{}
							}
							return u.LoadLine(gtx, "sandbox-check-wait:"+t.Key(), kit.Load{What: "bento is looking for Docker, OrbStack and Lima on this Mac", Op: "sandbox/detect"})
						}),
					)
				}),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic := u.Icons().Collapsed
					if f.more[i] {
						ic = u.Icons().Expanded
					}
					return u.IconButton(gtx, &f.mores[i], "sandbox-type-more:"+t.Key(), ic, false, 18)
				}),
			)
		})
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			kit.ChoiceFace(gtx, gtx.Constraints.Min, on, selectable && f.typeRows[i].Hovered())
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.typeRows[i].Layout(gtx, kit.LabelledBox("sandbox-type:"+t.Key(), head))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !f.more[i] {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 40, Right: 12, Bottom: 10}.Layout(gtx, u.Area("sandbox-lists:"+t.Key(), u.typeLists(t)))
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

func (u *SettingsView) sandboxInline(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.settingsFrom(gtx, f) }),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.presetSummary(f.Sb))
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.networkChoice(gtx, f, false) }),
	)
}

func (u *SettingsView) presetSummary(sb core.Sandbox) string {
	var parts []string
	switch {
	case sb.Git == core.GitHidden:
		parts = append(parts, "no git inside")
	case sb.Git == core.GitCommit:
		parts = append(parts, "git: commits, in the main checkout too")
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
		parts = append(parts, "~/.claude read-only, what its agents set is offered")
	case core.HomeShared:
		parts = append(parts, "a copy of ~/.claude, what its agents set is offered")
	default:
		parts = append(parts, "nothing of ~/.claude")
	}
	switch sb.Skills {
	case core.SkillsOff:
		parts = append(parts, "no skills from your home folder")
	case core.SkillsWrite:
		parts = append(parts, "skills from your home folder writable")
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

func (u *SettingsView) updateNetworkChoice(gtx layout.Context, f *SandboxForm) {
	for i, w := range sandbox.NetworkWords(f.Sb.Type) {
		if i < len(f.nets) && f.nets[i].Clicked(gtx) {
			u.chooseNetwork(f, w.Mode)
		}
	}
	if f.usual.Update(gtx) {
		if f.usual.Value && f.Sb.Network != core.NetUnset {
			u.Sink().Push(core.SetSandboxDefaults{DefaultType: u.State().Sandboxing.DefaultType, UsualNetwork: f.Sb.Network, Engine: u.State().Sandboxing.Engine})
		}
	}
}

func (u *SettingsView) chooseNetwork(f *SandboxForm, m core.NetworkMode) {
	if m == core.NetHost && !u.granted(f, core.GrantHostNetwork, "host") {
		f.Confirm = remEnvConfirm()
		return
	}
	f.Sb.Network = m
}

func (u *SettingsView) granted(f *SandboxForm, kind core.GrantKind, value string) bool {
	for _, g := range f.grants {
		if g.Kind == kind && g.Value == value {
			return true
		}
	}
	return f.spaceID != "" && u.State().Sandboxing.Granted(kind, f.spaceID, u.State().SpaceRepo(f.spaceID), value)
}

func (u *SettingsView) networkChoice(gtx layout.Context, f *SandboxForm, remember bool) layout.Dimensions {
	words := sandbox.NetworkWords(f.Sb.Type)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Network").Layout),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.Sb.Network != core.NetUnset {
						return layout.Dimensions{}
					}
					return u.Pill(gtx, uiview.SbAmber(), theme.TextOnAccent, "choose one")
				}),
			)
		}),
		kit.Vspace(6),
	}
	for i, w := range words {
		on := f.Sb.Network == w.Mode
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return f.nets[i].Layout(gtx, kit.LabelledBox("sandbox-net:"+string(w.Mode), func(gtx layout.Context) layout.Dimensions {
				return u.netCard(gtx, w, on)
			}))
		}), kit.Vspace(5))
	}
	if remember {
		children = append(children, layout.Rigid(u.Checkbox("checkbox:usual-network", &f.usual, "Remember as my usual choice for new spaces")))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) netCard(gtx layout.Context, w sandbox.NetWords, on bool) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			kit.ChoiceFace(gtx, gtx.Constraints.Min, on, false)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 7, Bottom: 7, Left: 9, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.sbRadio(gtx, on, false) })
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						name := theme.Text
						if w.Mode == core.NetHost {
							name = uiview.SbAmber()
						}
						works := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Works: "+w.Works)
						works.MaxLines = 0
						wont := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Won't work: "+w.Wont)
						wont.MaxLines = 0
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, name, w.Name).Layout),
							kit.Vspace(2),
							layout.Rigid(works.Layout),
							layout.Rigid(wont.Layout),
						)
					}),
				)
			})
		}),
	)
}

func (u *SettingsView) Scrolled(gtx layout.Context, l *widget.List, w layout.Widget) layout.Dimensions {
	l.Axis = layout.Vertical
	limit := min(gtx.Dp(560), gtx.Constraints.Max.Y-gtx.Dp(120))
	if limit < gtx.Dp(160) {
		limit = gtx.Dp(160)
	}
	if gtx.Constraints.Max.Y > limit {
		gtx.Constraints.Max.Y = limit
	}
	gtx.Constraints.Min.Y = 0
	return u.MaterialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 10}.Layout(gtx, w)
	})
}

func (u *SettingsView) availability(o sandbox.Option, c sandbox.Cell) layout.Widget {
	switch c.Avail {
	case sandbox.SafeByDefault:
		return u.Area("sandbox-safe:"+string(o), u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbGreen(), "Safe by default · "+c.Text).Layout)
	case sandbox.NotAvailable:
		return u.Area("sandbox-unavailable:"+string(o), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Not available · "+c.Text).Layout)
	}
	return func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
}
