package settingsview

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func blocksOf(sb core.Sandbox) []string {
	if !sb.On() {
		return nil
	}
	var out []string
	if sb.Type.Containers() && sb.Network != core.NetOpen && sb.Network != core.NetHost || sb.Network == core.NetListed {
		out = append(out, "your Mac's ports")
	}
	if sb.Docker != core.DockerSocket {
		out = append(out, "Docker inside")
	}
	if sb.Type != core.SandboxVM && !(sb.Type == core.SandboxDocker && sb.AllowSudo) {
		out = append(out, "sudo")
	}
	out = append(out, "your keys")
	if sb.Type.Containers() {
		out = append(out, "macOS builds")
	}
	if sb.Type == core.SandboxDocker {
		out = append(out, memoryWords(sb.Limits, 0))
	}
	return out
}

type PresetTag struct {
	Words   string
	Ink     kit.Colour
	Changes bool
}

func (u *SettingsView) PresetCardsRow(gtx layout.Context, f *SandboxForm, pick func(t core.SandboxType), tag PresetTag) layout.Dimensions {
	w := &u.Settings.Win.Sp
	type choice struct {
		p          sandbox.Preset
		id         string
		click      *widget.Clickable
		selectable bool
		status     string
	}
	choices := make([]choice, 0, len(sandbox.Presets))
	for _, c := range sandbox.Presets {
		if !sandbox.OnThisOS(c.Type) {
			continue
		}
		id := "sandbox-type:" + c.Type.Key()
		selectable, status, _ := u.TypeState(c.Type)
		if !u.SandboxTypeOffered(c.Type, f.Loaded.Type) {
			selectable, status = false, "Beta is off"
		}
		choices = append(choices, choice{c, id, w.Click(id), selectable, status})
	}
	choose := func(t core.SandboxType) {
		if f.Sb.Type != t {
			pick(t)
		}
	}
	for i, c := range choices {
		if c.click.Clicked(gtx) && c.selectable {
			choose(c.p.Type)
			gtx.Execute(key.FocusCmd{Tag: c.click})
			w.pressedPreset = c.click
		}
		for {
			ev, ok := gtx.Event(key.Filter{Focus: c.click, Name: key.NameUpArrow}, key.Filter{Focus: c.click, Name: key.NameDownArrow})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); !ok || e.State != key.Press {
				continue
			} else if next := nextSelectable(len(choices), i, e.Name == key.NameUpArrow, func(j int) bool { return choices[j].selectable }); next >= 0 {
				choose(choices[next].p.Type)
				gtx.Execute(key.FocusCmd{Tag: choices[next].click})
				w.pressedPreset = nil
			}
		}
	}
	rows := make([]layout.FlexChild, 0, len(choices))
	for _, c := range choices {
		on := f.Sb.Type == c.p.Type
		blocks, changes := c.p.Blocks, []string(nil)
		if on {
			blocks = blocksOf(f.Sb)
			for _, ch := range sandbox.PresetChanges(f.Sb) {
				changes = append(changes, ch.Label)
			}
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := c.id
			if !c.selectable && !on {
				label += ":disabled"
			}
			ring := gtx.Source.Focused(c.click) && w.pressedPreset != c.click
			row := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.presetRow(gtx, c.p, blocks, changes, on, ring, c.selectable, c.status, tag)
			}
			if !c.selectable && !on {
				return u.TipWith(gtx, c.id, uiview.PresetName(c.p.Type)+" can't be chosen: "+c.status, "", kit.TipAbove, u.Area(label, row))
			}
			if !c.selectable {
				return u.Area(label, row)(gtx)
			}
			return c.click.Layout(gtx, kit.LabelledBox(label, row))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func nextSelectable(n, i int, up bool, ok func(j int) bool) int {
	step := 1
	if up {
		step = -1
	}
	for j := i + step; j >= 0 && j < n; j += step {
		if ok(j) {
			return j
		}
	}
	return -1
}

func (u *SettingsView) runPresetLink(gtx layout.Context, t core.SandboxType) layout.Widget {
	w := &u.Settings.Win.Sp
	switch {
	case t == core.SandboxVM && !u.Beta(core.BetaPrivateVM) && !u.ShownDialog().IsDraft():
		c := w.Click("btn:preset-beta")
		if c.Clicked(gtx) {
			u.GoToAppPage(uiview.PageBeta)
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, c, "btn:preset-beta", "Settings › Beta")
		}
	case t == core.SandboxDocker:
		engine := u.engineToStart()
		if engine == "" {
			return nil
		}
		c := w.Click("btn:preset-start-engine")
		if c.Clicked(gtx) && u.Sandbox() != nil {
			u.Sandbox().OpenEngine(engine)
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, c, "btn:preset-start-engine", "Start "+detect.App(engine))
		}
	}
	return nil
}

func (u *SettingsView) engineToStart() string {
	if u.Sandbox() == nil {
		return ""
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		return ""
	}
	for _, e := range det.Engines {
		if !e.Running && detect.App(e.Name) != "" {
			return e.Name
		}
	}
	return ""
}

func (u *SettingsView) presetRow(gtx layout.Context, p sandbox.Preset, blocks, changes []string, on, ring, selectable bool, status string, tag PresetTag) layout.Dimensions {
	t := p.Type
	nameInk, whatInk := theme.TextDim, theme.TextDim
	if on {
		nameInk = theme.Text
	}
	if !selectable && !on {
		nameInk, whatInk = theme.TextFaint, theme.TextFaint
	}
	return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					dims := u.RadioDot(gtx, on)
					if ring {
						u.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(-2), dims.Size.X/2+2, 2, theme.Accent)
					}
					return dims
				})
			}),
			kit.Hspace(9),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.presetTitle(t, nameInk)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !on || tag.Words == "" {
									return layout.Dimensions{}
								}
								ink := tag.Ink
								if ink == (kit.Colour{}) {
									ink = theme.TextDim
								}
								return layout.Inset{Left: 8}.Layout(gtx, u.Area("preset-tag:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, ink, tag.Words).Layout))
							}),
						)
					}),
					kit.Vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, whatInk, p.What)
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				}
				switch {
				case !p.Sandbox.On():
					children = append(children, kit.Vspace(3), layout.Rigid(u.Area("preset-blocks:"+t.Key(), func(gtx layout.Context) layout.Dimensions {
						return u.CautionBefore(gtx, "preset:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Blocks nothing").Layout)
					})))
				case on:
					words := "✕ " + strings.ReplaceAll(strings.Join(blocks, " · "), " GB", "\u00a0GB")
					children = append(children, kit.Vspace(3), layout.Rigid(u.Area("preset-blocks:"+t.Key(), func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
						l.MaxLines = 3
						return l.Layout(gtx)
					})))
				}
				if on && len(changes) > 0 && tag.Changes {
					words := kit.Plural(len(changes), "change", "changes") + ": " + strings.Join(changes, ", ")
					children = append(children, kit.Vspace(2), layout.Rigid(u.Area("preset-changes:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)))
				}
				if !selectable && !on {
					children = append(children, kit.Vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Area("preset-why:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Not here: "+status).Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								way := u.runPresetLink(gtx, t)
								if way == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, way)
							}),
						)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	})
}

func (u *SettingsView) presetTitle(t core.SandboxType, ink kit.Colour) layout.Widget {
	name := uiview.PresetName(t)
	w := u.Label(theme.FontUIBold, theme.TextSize, ink, name).Layout
	f, ok := SandboxFeature(t)
	if !ok {
		return w
	}
	return func(gtx layout.Context) layout.Dimensions {
		if u.TextWidth(gtx, theme.FontUIBold, theme.TextSize, name)+gtx.Dp(BetaMarkGap)+u.BetaMarkWidth(gtx) <= gtx.Constraints.Max.X {
			return u.withBetaMark(f, w)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(w),
			kit.Vspace(3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.BetaMark(gtx, f) }),
		)
	}
}

func (u *SettingsView) SandboxPage(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	compare := w.Toggle(gtx, "btn:compare")
	changes := presetChangesOf(p)
	runsIn, _ := p.S.Value("sandbox.runs-in")
	p.Add(4, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.PresetCardsRow(gtx, f, func(t core.SandboxType) { u.switchPreset(p, t) }, PresetTag{})
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return flowMiddle(gtx, 10, 4,
					u.Area("sandbox:preset-line", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, presetChangesLine(f.Sb, changes)).Layout),
					func(gtx layout.Context) layout.Dimensions {
						if runsIn.Source == spacesettings.Default || runsIn.Key == "" {
							return layout.Dimensions{}
						}
						return u.spaceWord(gtx, p, runsIn, "sandbox.runs-in", nil)
					},
					func(gtx layout.Context) layout.Dimensions {
						words := "Compare ›"
						if compare {
							words = "Hide Compare"
						}
						return u.LinkWith(gtx, w.Click("btn:compare"), "btn:compare", words, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
					},
				)
			}),
		)
	}, "sandbox.runs-in")
	if compare {
		p.Add(8, u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.compareSheet(gtx, f) }))
	}
	u.RepoCheckSection(gtx, p)
	if line := u.pickedTabsLine(p.D.Target()); line != "" {
		p.Text("sandbox-picked-tabs", line)
	}
	if !f.Sb.On() {
		p.Heading("agents", "Agents", "")
		u.agentsAskRow(p, f, "")
		u.otherSpacesSection(gtx, p)
		u.whoSeesSection(p)
		u.sandboxFoot(p)
		return
	}
	p.Heading("choices", "In "+f.Sb.Type.Name(), "")
	if f.Sb.Type == core.SandboxVM {
		p.InGroup(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 9, Bottom: 9, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.vmPanel(gtx, f) })
		}, "sandbox.vm.cpus", "sandbox.vm.memory-gb", "sandbox.vm.disk-gb", "sandbox.vm.stop-after-min")
	}
	for _, o := range sandboxPageOrder {
		u.sandboxOptionRow(gtx, p, o)
	}
	p.Heading("setup", "Setup", "")
	for _, o := range sandboxSetupOrder {
		u.sandboxOptionRow(gtx, p, o)
	}
	u.otherSpacesSection(gtx, p)
	u.whoSeesSection(p)
	u.sandboxFoot(p)
}

func (u *SettingsView) switchPreset(p *SpacePage, t core.SandboxType) {
	f := p.D.Sandbox()
	next, sw := sandbox.SwitchPreset(f.Sb, t)
	f.Sb = next
	who := "only you"
	if p.D.SaveFor().Project {
		who = "the team"
	}
	u.Settings.Win.nextWhat = switchWords(p.Sp.Name, who, sw)
}

func switchWords(space, who string, sw sandbox.Switch) string {
	s := space + " runs in " + uiview.PresetName(sw.To) + " now, for " + who
	if sw.To == core.SandboxNone {
		s = space + "'s agents run on your Mac now, for " + who
	}
	names := func(cs []sandbox.Change) string {
		var a []string
		for _, c := range cs {
			a = append(a, c.Label)
		}
		return strings.Join(a, ", ")
	}
	if len(sw.Carried) > 0 {
		s += " · kept " + names(sw.Carried)
	}
	switch len(sw.Dropped) {
	case 0:
	case 1:
		s += " · dropped " + sw.Dropped[0].Label + ": " + sw.Dropped[0].Why
	default:
		s += " · dropped " + names(sw.Dropped)
	}
	return s
}

func (u *SettingsView) sandboxFoot(p *SpacePage) {
	if p.D.Sandbox().spaceID == "" {
		return
	}
	p.Heading("on-mac", "Runs on your Mac", "")
	d := p.D
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.scriptsLine(gtx, d) }, "mac.script-consent")
}

func networkLine(t core.SandboxType, m core.NetworkMode) string {
	switch m {
	case core.NetNoLocal:
		return "The internet and bento; your Mac and your network only as Let through lists them."
	case core.NetOpen:
		return "Agents reach services on your Mac and on your network."
	case core.NetHost:
		if t == core.SandboxVM {
			return "The VM's ports are on your Mac's localhost; agents reach your Mac and your network."
		}
		return "Agents are on your Mac's network: every port on it and on your network, as your Mac sees them."
	case core.NetListed:
		return "bento, the ports you list and HTTPS to anywhere; every other port is closed."
	}
	return sandbox.NetworkName(m) + "."
}

func (u *SettingsView) sandboxOptionRow(gtx layout.Context, p *SpacePage, o sandbox.Option) {
	f := p.D.Sandbox()
	pre := presetSandbox(f.Sb.Type)
	cell := u.optionCell(f, o)
	grey := ""
	if cell.Avail == sandbox.NotAvailable {
		grey = "Not available · " + cell.Text
	}
	effect, sub, _ := u.optionEffect(f, o)
	if grey != "" && !(o == sandbox.OptSudo && f.Sb.Type == core.SandboxVM) {
		switch o {
		case sandbox.OptLimits, sandbox.OptExtras, sandbox.OptAgent:
			return
		}
		key, id := optionKey(o), "sandbox."+string(o)
		p.Row(uiview.SetRow{Key: key, Id: id, Label: optionLabel(o), GreyW: u.availability(o, cell)})
		return
	}
	switch o {
	case sandbox.OptGit:
		ids := []string{"hidden", "read-only", "commit"}
		on := gitRank[f.Sb.Git]
		levels := []core.GitLevel{core.GitHidden, core.GitReadOnly, core.GitCommit}
		main := f.Sb.Git == core.GitCommit && f.Sb.Type.Containers()
		var keys []string
		if !main {
			keys = []string{"sandbox.main-checkout"}
		}
		p.Row(uiview.SetRow{Key: "sandbox.git", Keys: keys, Label: "Git", Help: GitRowHelp(f.Sb.Git), Grey: grey, Caution: gitRank[f.Sb.Git] > gitRank[pre.Git], Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-git", []string{"Hidden", "Read-only", "Commit"}, ids, on, grey != "", func(i int) { f.Sb.Git = levels[i] })
		}})
		if main {
			allowed := f.Sb.MainCheckout == core.MainCheckoutAllowed
			on := 0
			if allowed {
				on = 1
			}
			p.Row(uiview.SetRow{Key: "sandbox.main-checkout", Label: "Main checkout", Indent: true, Help: MainCheckoutHelp(f.Sb.MainCheckout, u.spaceWords(f)), Grey: grey, Caution: allowed, Control: func(gtx layout.Context) layout.Dimensions {
				return u.sbTrack(gtx, "sandbox-main-checkout", []string{"Asks", "Allowed"}, []string{"asks", "allowed"}, on, grey != "", func(i int) {
					if i == 0 {
						f.Sb.MainCheckout = core.MainCheckoutAsks
						return
					}
					if u.granted(f, core.GrantMainCheckout, string(core.MainCheckoutAllowed)) {
						f.Sb.MainCheckout = core.MainCheckoutAllowed
						return
					}
					f.Confirm = mainCheckoutConfirm()
				})
			}})
		}
	case sandbox.OptNetwork:
		u.networkRow(gtx, p, grey)
	case sandbox.OptLimits:
		if f.Sb.Type != core.SandboxDocker {
			return
		}
		u.limitsRows(p, f)
	case sandbox.OptSudo:
		space := u.spaceWords(f)
		switch {
		case f.Sb.Type == core.SandboxVM:
			p.Row(uiview.SetRow{Key: "sandbox.allow-sudo", Label: "Root (sudo)", Control: u.sudoInVM})
		case grey != "":
			p.Row(uiview.SetRow{Key: "sandbox.allow-sudo", Label: "Root (sudo)", GreyW: u.availability(o, cell)})
		default:
			p.Row(uiview.SetRow{Key: "sandbox.allow-sudo", Label: "Root (sudo)", Caution: f.Sb.AllowSudo,
				Help: "Every agent and shell in " + space + " is root inside its own container, never on your Mac or in other containers; what it installs goes with the container.",
				Control: func(gtx layout.Context) layout.Dimensions {
					return u.switchOf(gtx, "checkbox:sandbox-sudo", f.Sb.AllowSudo, func(v bool) { f.Sb.AllowSudo = v })
				}})
		}
	case sandbox.OptDocker:
		on := 0
		if f.Sb.Docker == core.DockerSocket {
			on = 1
		}
		p.Row(uiview.SetRow{Key: "sandbox.docker", Label: "Docker inside", Grey: grey, Help: dockerHelp(f.Sb), Caution: on == 1 && f.Sb.Type != core.SandboxVM, Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-docker", []string{"None", dockerChoice(f.Sb.Type)}, []string{"none", "socket"}, on, grey != "", func(i int) {
				switch {
				case i == 0:
					f.Sb.Docker = core.DockerNone
				case f.Sb.Type == core.SandboxVM || u.granted(f, core.GrantSocket, "socket"):
					f.Sb.Docker = core.DockerSocket
				default:
					f.Confirm = SocketConfirm()
				}
			})
		}})
	case sandbox.OptWorktrees:
		modes := []core.WorktreesMode{core.WorktreesHidden, core.WorktreesRead, core.WorktreesWrite}
		on := worktreesRank[f.Sb.Worktrees]
		help := strings.TrimSuffix(strings.TrimSpace(effect+". "+sub), ".") + "."
		if sub == "" {
			help = effect + "."
		}
		p.Row(uiview.SetRow{Key: "sandbox.worktrees", Label: "Other worktrees", Grey: grey, Help: help, Caution: on > worktreesRank[pre.Worktrees], Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-worktrees", []string{"Hidden", "Read-only", "Read and write"}, []string{"hidden", "read", "write"}, on, grey != "", func(i int) {
				m := modes[i]
				if m == core.WorktreesHidden || u.granted(f, core.GrantWorktrees, string(m)) || u.granted(f, core.GrantWorktrees, string(core.WorktreesWrite)) {
					f.Sb.Worktrees = m
					return
				}
				f.Confirm = worktreesConfirm(m)
			})
		}})
	case sandbox.OptTools:
		u.agentsAskRow(p, f, grey)
	case sandbox.OptHome:
		modes := []core.HomeMode{core.HomeNone, core.HomeShared, core.HomeLive}
		on := map[core.HomeMode]int{core.HomeNone: 0, core.HomeShared: 1, core.HomeLive: 2}[f.Sb.Home]
		p.Row(uiview.SetRow{Key: "sandbox.home", Label: "Home config", Grey: grey, Help: u.homeHelp(f), Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-home", HomeConfigLabels(u.spaceRunsCodex(f)), []string{"none", "shared", "live"}, on, grey != "", func(i int) { f.Sb.Home = modes[i] })
		}})
	case sandbox.OptSkills:
		modes := []core.SkillsMode{core.SkillsOff, core.SkillsRead, core.SkillsWrite}
		on := skillsRank[f.Sb.Skills]
		p.Row(uiview.SetRow{Key: "sandbox.skills", Label: sandbox.OptSkills.Name(), Grey: grey, Help: u.skillsHelp(f), Caution: on > skillsRank[pre.Skills], Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-skills", []string{"Off", "Read-only", "Read and write"}, []string{"off", "read", "write"}, on, grey != "", func(i int) {
				m := modes[i]
				if m != core.SkillsWrite || u.granted(f, core.GrantSkills, string(m)) {
					f.Sb.Skills = m
					return
				}
				f.Confirm = skillsConfirm()
			})
		}})
	case sandbox.OptGPU:
		if grey != "" {
			p.Row(uiview.SetRow{Key: "sandbox.extras", Id: "sandbox.gpu", Label: "GPU", GreyW: u.availability(o, cell)})
			return
		}
		space := u.spaceWords(f)
		effect, sub, amber := u.gpuEffect(f.Sb)
		box := "Use the engine host's GPU"
		gives := "Every agent and shell in " + space + " gets the engine host's GPU devices, nothing else of it."
		if f.Sb.Type == core.SandboxMac {
			box = "Use the GPU (Metal), for tests that draw"
			gives = "Every agent and shell in " + space + " draws with your Mac's GPU through Metal, nothing else of your Mac."
		}
		help := gives
		switch {
		case !f.Sb.GPU() || f.Sb.Type == core.SandboxMac:
		case strings.HasPrefix(effect, "On:") && sub != "":
			help = sub
		default:
			help = strings.TrimSpace(effect + ": " + sub)
		}
		p.Row(uiview.SetRow{Key: "sandbox.extras", Id: "sandbox.gpu", Label: "GPU", Help: help, Caution: amber, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.switchOf(gtx, "checkbox:sandbox-gpu", f.Sb.GPU(), func(v bool) {
						f.Sb.Extras = withExtra(f.Sb.Extras, core.ExtraGPU, v)
						if v && f.Sb.Type == core.SandboxMac {
							f.grant(core.GrantExtra, core.ExtraGPU)
						}
					})
				}),
				kit.Hspace(10),
				layout.Rigid(u.Area("sandbox-effect:gpu", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, box).Layout)),
			)
		}})
	case sandbox.OptExtras:
		if f.Sb.Type != core.SandboxMac {
			return
		}
		var on []string
		for _, x := range []struct{ id, words string }{{core.ExtraWebKit, "WebKit"}, {core.ExtraTerminals, "new terminals"}} {
			if containsString(f.Sb.Extras, x.id) {
				on = append(on, x.words)
			}
		}
		help := "WebKit, for tests that render in a web view; new terminals, for tests and tools that open one."
		if len(on) > 0 {
			help = "Every agent in " + u.spaceWords(f) + " gets " + joinAnd(on) + ", past the Mac sandbox's default."
		}
		p.Row(uiview.SetRow{Key: "sandbox.extras", Id: "sandbox.extras", Label: "Extras", Help: help, Caution: len(on) > 0, Control: func(gtx layout.Context) layout.Dimensions {
			extra := func(id, x, words string) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.switchOf(gtx, id, containsString(f.Sb.Extras, x), func(v bool) {
								f.Sb.Extras = withExtra(f.Sb.Extras, x, v)
								if v {
									f.grant(core.GrantExtra, x)
								}
							})
						}),
						kit.Hspace(8),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout),
					)
				})
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				extra("checkbox:sandbox-webkit", core.ExtraWebKit, "WebKit"),
				kit.Hspace(18),
				extra("checkbox:sandbox-terminals", core.ExtraTerminals, "New terminals"),
			)
		}})
	case sandbox.OptAgent:
	case sandbox.OptImage:
		u.imageLinkRow(gtx, p)
	case sandbox.OptSecrets, sandbox.OptCaches, sandbox.OptSetup:
		u.sandboxListRow(gtx, p, o, effect, sub, grey)
	}
}

var (
	sandboxPageOrder = []sandbox.Option{
		sandbox.OptGit, sandbox.OptNetwork, sandbox.OptLimits, sandbox.OptSudo, sandbox.OptDocker,
		sandbox.OptWorktrees, sandbox.OptTools, sandbox.OptGPU, sandbox.OptExtras,
	}
	sandboxSetupOrder = []sandbox.Option{sandbox.OptSecrets, sandbox.OptSetup, sandbox.OptCaches, sandbox.OptHome, sandbox.OptSkills, sandbox.OptImage}
)

func (u *SettingsView) imageLinkRow(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	c := u.Settings.Win.Sp.Click("btn:open-image")
	if c.Clicked(gtx) {
		u.ShowSpacePage(p.Sp, uiview.SpaceTabImage)
	}
	what := "bento's image"
	switch {
	case f.Sb.Type == core.SandboxMac:
		what = "no image: macOS"
	case f.Sb.Image.Dockerfile != "":
		what = "your Dockerfile, " + f.Sb.Image.Dockerfile
	case len(f.Sb.Packages) > 0:
		what += " with " + kit.Plural(len(f.Sb.Packages), "package", "packages")
	}
	if len(f.Sb.Toolchains) > 0 {
		what += " · " + sandbox.ToolchainWords(f.Sb.Toolchains)
	} else {
		what += " · no tools"
	}
	p.InGroup(func(gtx layout.Context) layout.Dimensions {
		return u.SetRowView(gtx, p, uiview.SetRow{Id: "sandbox.image-link", Label: "Image and tools", NoTag: true, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area("sandbox-effect:image", u.PlainValue(what, false))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.moreLink(gtx, c, "btn:open-image", "Image and tools")
					})
				}),
			)
		}})
	})
}

func optionKey(o sandbox.Option) string {
	switch o {
	case sandbox.OptSudo:
		return "sandbox.allow-sudo"
	case sandbox.OptGPU, sandbox.OptExtras:
		return "sandbox.extras"
	case sandbox.OptSecrets, sandbox.OptCaches, sandbox.OptImage, sandbox.OptSetup:
		return listRowKeys[o][0]
	}
	return "sandbox." + string(o)
}

func optionLabel(o sandbox.Option) string {
	switch o {
	case sandbox.OptSudo:
		return "Root (sudo)"
	case sandbox.OptDocker:
		return "Docker inside"
	case sandbox.OptWorktrees:
		return "Other worktrees"
	case sandbox.OptTools:
		return "bento's tools"
	case sandbox.OptHome:
		return "Home config"
	case sandbox.OptGPU:
		return "GPU"
	}
	if n, ok := listRowNames[o]; ok {
		return n
	}
	return o.Name()
}

func withExtra(extras []string, x string, on bool) []string {
	has := map[string]bool{}
	for _, e := range extras {
		has[e] = true
	}
	has[x] = on
	out := []string{}
	for _, e := range []string{core.ExtraGPU, core.ExtraWebKit, core.ExtraTerminals} {
		if has[e] {
			out = append(out, e)
		}
	}
	for _, e := range extras {
		if e != core.ExtraGPU && e != core.ExtraWebKit && e != core.ExtraTerminals {
			out = append(out, e)
		}
	}
	return out
}

var listRowKeys = map[sandbox.Option][]string{
	sandbox.OptSecrets: {"sandbox.secrets.*"},
	sandbox.OptCaches:  {"sandbox.caches.*", "sandbox.built-inside"},
	sandbox.OptImage:   {"sandbox.image.dockerfile", "sandbox.image.context", "sandbox.image.tag", "sandbox.image.user", "sandbox.image.own-claude", "sandbox.image.args.*"},
	sandbox.OptSetup:   {"sandbox.setup", "sandbox.services.*", "sandbox.folders.*", "sandbox.agent"},
}

var listRowNames = map[sandbox.Option]string{
	sandbox.OptSecrets: "Secrets",
	sandbox.OptCaches:  "Caches",
	sandbox.OptImage:   "Image",
	sandbox.OptSetup:   "Setup, services and folders",
}

func (u *SettingsView) sandboxListRow(gtx layout.Context, p *SpacePage, o sandbox.Option, effect, sub, grey string) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	id := "sandbox-option:" + string(o)
	open := w.Toggle(gtx, id) && grey == ""
	keys := listRowKeys[o]
	var more layout.Widget
	if open {
		more = u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.inlineList(gtx, f, o) })
	}
	btn := "Change…"
	if open {
		btn = "Done"
	}
	p.Row(uiview.SetRow{Key: keys[0], Keys: keys[1:], Id: "sandbox." + string(o), Label: listRowNames[o], Grey: grey, Help: sub, More: more,
		Control: u.valueWithButton("sandbox-effect:"+string(o), effect, id, btn, grey != "")})
}

func (u *SettingsView) inlineList(gtx layout.Context, f *SandboxForm, o sandbox.Option) layout.Dimensions {
	w := &u.Settings.Win.Sp
	if w.Seeded == nil {
		w.Seeded = map[sandbox.Option]string{}
	}
	if w.Seeded[o] != sandbox.Key(f.Sb) {
		u.seedInline(f, o)
	}
	var dims layout.Dimensions
	switch o {
	case sandbox.OptSecrets:
		dims = u.secretsSheet(gtx, f)
	case sandbox.OptCaches:
		dims = u.cachesSheet(gtx, f)
	case sandbox.OptImage:
		dims = u.imageSheet(gtx, f)
	case sandbox.OptSetup:
		dims = u.setupSheet(gtx, f)
	}
	u.applyInline(f, o)
	w.Seeded[o] = sandbox.Key(f.Sb)
	return dims
}

func (u *SettingsView) seedInline(f *SandboxForm, o sandbox.Option) {
	switch o {
	case sandbox.OptSecrets:
		f.secrets.open(f.Sb)
	case sandbox.OptCaches:
		f.caches.open(u, f)
	case sandbox.OptImage:
		f.image.open(f.Sb)
	case sandbox.OptSetup:
		f.setup.open(f.Sb)
	}
}

func (u *SettingsView) applyInline(f *SandboxForm, o sandbox.Option) {
	switch o {
	case sandbox.OptSecrets:
		f.Sb.Secrets = f.secrets.result()
	case sandbox.OptImage:
		f.image.apply(&f.Sb)
	case sandbox.OptSetup:
		f.setup.apply(&f.Sb)
	}
}

func dockerHelp(sb core.Sandbox) string {
	switch {
	case sb.Docker == core.DockerSocket && sb.Type == core.SandboxVM:
		return "docker, compose and tests that start containers work, against the VM's Docker, never your Mac's."
	case sb.Docker == core.DockerSocket:
		return "The agent controls your engine, which can mount any folder on your Mac: the same as no sandbox for what it does with Docker."
	case sb.Type == core.SandboxVM:
		return "None: the VM's own Docker is one choice away; it never reaches your Mac's."
	}
	return "None: docker isn't there for the agent; compose stays on your Mac."
}

func (u *SettingsView) networkRow(gtx layout.Context, p *SpacePage, grey string) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	words := sandbox.NetworkWords(f.Sb.Type)
	slices.SortStableFunc(words, func(a, b sandbox.NetWords) int { return netRank[a.Mode] - netRank[b.Mode] })
	var labels, ids []string
	on := -1
	for i, nw := range words {
		labels = append(labels, netShort(nw.Mode))
		ids = append(ids, string(nw.Mode))
		if nw.Mode == f.Sb.Network {
			on = i
		}
	}
	help := "Not chosen: choose one to start agents."
	if on >= 0 {
		help = networkLine(f.Sb.Type, words[on].Mode)
	}
	wider := on >= 0 && netRank[f.Sb.Network] > netRank[presetSandbox(f.Sb.Type).Network]
	p.Row(uiview.SetRow{Key: "sandbox.network", Keys: []string{"sandbox.except", "sandbox.ports"}, Label: "Network", Grey: grey, Help: help, Caution: wider, Control: func(gtx layout.Context) layout.Dimensions {
		return u.sbTrack(gtx, "sandbox-network", labels, ids, on, grey != "", func(i int) { u.chooseNetwork(f, words[i].Mode) })
	}})
	if grey != "" {
		return
	}
	open := w.Toggle(gtx, "sandbox-option:network")
	var more layout.Widget
	if open {
		more = u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.networkLists(gtx, f) })
	}
	what := "no addresses, no ports"
	if len(f.Sb.Except)+len(f.Sb.Ports) > 0 {
		what = strings.TrimPrefix(addressesWords(f.Sb), "Let through: ")
	}
	btn := "Add…"
	switch {
	case open:
		btn = "Done"
	case len(f.Sb.Except)+len(f.Sb.Ports) > 0:
		btn = "Change…"
	}
	row := LookRow{ID: "sandbox.let-through", Label: "Let through", Indent: true, More: more,
		Control: u.valueWithButton("sandbox-network-through", what, "sandbox-option:network", btn, false)}
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) })
}

func netShort(m core.NetworkMode) string {
	switch m {
	case core.NetListed:
		return "HTTPS and listed ports"
	case core.NetNoLocal:
		return "Internet"
	case core.NetOpen:
		return "Internet and your Mac's ports"
	case core.NetHost:
		return "Host"
	}
	return string(m)
}

func addressesWords(sb core.Sandbox) string {
	var parts []string
	for _, e := range sb.Except {
		parts = append(parts, e.Address)
	}
	for _, p := range sb.Ports {
		parts = append(parts, fmt.Sprintf("port %d opened", p.Port))
	}
	return "Let through: " + strings.Join(parts, ", ")
}

func (u *SettingsView) engineTotals() (memMB, cpus int, name string) {
	if u.Sandbox() == nil {
		return 0, 0, ""
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		return 0, 0, ""
	}
	e, ok := det.Engine(u.State().Sandboxing.Engine)
	if !ok {
		return 0, 0, ""
	}
	return int(e.Memory >> 20), e.CPUs, e.Name
}

func memoryWords(l core.SandboxLimits, totalMB int) string {
	switch {
	case l.MemoryPct > 0 && totalMB > 0:
		return fmt.Sprintf("%d%% · %s", l.MemoryPct, gbWords(totalMB*l.MemoryPct/100))
	case l.MemoryPct > 0:
		return fmt.Sprintf("%d%% of the engine's memory", l.MemoryPct)
	case l.MemoryMB > 0:
		return gbWords(l.MemoryMB)
	}
	return "8 GB"
}

func gbWords(mb int) string {
	gb := float64(mb) / 1024
	if gb == math.Trunc(gb) {
		return fmt.Sprintf("%d GB", int(gb))
	}
	return fmt.Sprintf("%.1f GB", gb)
}

const (
	memStepMB = 1024
	pctStep   = 5
)

func defaultMemMB(totalMB int) int {
	if totalMB > 0 && totalMB/2 < 8192 {
		return totalMB / 2
	}
	return 8192
}

func (u *SettingsView) limitsRows(p *SpacePage, f *SandboxForm) {
	totalMB, cpus, engine := u.engineTotals()
	l := &f.Sb.Limits
	memKey, cpusKey := "sandbox.limits.memory-mb", "sandbox.limits.cpus"
	if l.MemoryPct > 0 {
		memKey = "sandbox.limits.memory-percent"
	}
	if l.CPUsPct > 0 {
		cpusKey = "sandbox.limits.cpus-percent"
	}
	p.Row(uiview.SetRow{Key: memKey, Keys: []string{"sandbox.limits.memory-mb", "sandbox.limits.memory-percent"}, Id: "sandbox.limits.memory-mb", Label: "Memory",
		Help:    memoryLine(*l, totalMB, engine),
		Control: func(gtx layout.Context) layout.Dimensions { return u.memoryControl(gtx, l, totalMB, engine) }})
	p.Row(uiview.SetRow{Key: cpusKey, Keys: []string{"sandbox.limits.cpus", "sandbox.limits.cpus-percent"}, Id: "sandbox.limits.cpus", Label: "CPUs",
		Help:    cpusLine(*l, cpus, engine),
		Control: func(gtx layout.Context) layout.Dimensions { return u.cpusControl(gtx, l, cpus, engine) }})
}

func memoryLine(l core.SandboxLimits, totalMB int, engine string) string {
	has := " of the " + gbWords(totalMB) + " " + kit.CmpOr(engine, "the engine") + " has"
	switch {
	case totalMB > 0 && l.MemoryPct > 0:
		return "For each agent, " + gbWords(totalMB*l.MemoryPct/100) + has + "; past it, its container is stopped."
	case totalMB > 0:
		return fmt.Sprintf("For each agent, %d%%", memMB(l, totalMB)*100/totalMB) + has + "; past it, its container is stopped."
	case l.MemoryPct > 0:
		return "For each agent, of what the engine has; past it, its container is stopped."
	}
	return "For each agent; past it, its container is stopped."
}

func memMB(l core.SandboxLimits, totalMB int) int {
	switch {
	case l.MemoryPct > 0:
		return totalMB * l.MemoryPct / 100
	case l.MemoryMB > 0:
		return l.MemoryMB
	}
	return defaultMemMB(totalMB)
}

func pctOf(v, total int) int {
	return min(100, max(pctStep, (v*100/max(total, 1)+pctStep/2)/pctStep*pctStep))
}

func (u *SettingsView) memoryControl(gtx layout.Context, l *core.SandboxLimits, totalMB int, engine string) layout.Dimensions {
	w := &u.Settings.Win.Sp
	inPct := l.MemoryPct > 0
	step := func(less bool) {
		if inPct {
			if less {
				l.MemoryPct = max(pctStep, l.MemoryPct-pctStep)
			} else {
				l.MemoryPct = min(100, l.MemoryPct+pctStep)
			}
			return
		}
		cur := memMB(*l, totalMB) / memStepMB * memStepMB
		if less {
			cur = max(memStepMB, cur-memStepMB)
		} else {
			cur += memStepMB
			if totalMB > 0 {
				cur = min(cur, totalMB/memStepMB*memStepMB)
			}
		}
		l.MemoryMB = cur
	}
	if w.Click("btn:limits-memory-less").Clicked(gtx) {
		step(true)
	}
	if w.Click("btn:limits-memory-more").Clicked(gtx) {
		step(false)
	}
	value := strconv.Itoa(memMB(*l, totalMB) / 1024)
	if mb := memMB(*l, totalMB); mb%1024 != 0 {
		value = strings.TrimSuffix(gbWords(mb), " GB")
	}
	unit, state := "GB", "gb"
	if inPct {
		value, unit, state = strconv.Itoa(l.MemoryPct), "%", "pct"
	}
	toGB := func() {
		if l.MemoryPct > 0 {
			l.MemoryMB, l.MemoryPct = max(memStepMB, (totalMB*l.MemoryPct/100+memStepMB/2)/memStepMB*memStepMB), 0
		}
	}
	toPct := func() {
		if l.MemoryPct == 0 && totalMB > 0 {
			l.MemoryPct, l.MemoryMB = pctOf(memMB(*l, totalMB), totalMB), 0
		}
	}
	pctLine := "one value fits every Mac: " + kit.CmpOr(engine, "the engine") + " has " + gbWords(totalMB) + " here"
	if totalMB == 0 {
		pctLine = "a share needs the engine's size: start " + kit.CmpOr(engine, "your engine")
	}
	return flowOnLine(gtx, 8, 6,
		func(gtx layout.Context) layout.Dimensions {
			return u.stepper(gtx, "btn:limits-memory-less", "btn:limits-memory-more", "limits-memory:value", value)
		},
		func(gtx layout.Context) layout.Dimensions {
			return u.PopUp(gtx, "limits-memory-unit", unit, state, func() []menus.MenuItem {
				return []menus.MenuItem{
					{Id: "limits-memory-unit:gb", Label: "GB", Line: "the same on every Mac", Radio: true, Ticked: !inPct, Action: toGB},
					{Id: "limits-memory-unit:pct", Label: "% of What the Engine Has", Line: pctLine, Radio: true, Ticked: inPct, Disabled: totalMB == 0 && !inPct, Action: toPct},
				}
			})
		},
	)
}

func cpusLine(l core.SandboxLimits, cpus int, engine string) string {
	if l.CPUsPct == 0 || cpus == 0 {
		return ""
	}
	return fmt.Sprintf("%d of the %d %s has, for each agent.", max(1, (cpus*l.CPUsPct+50)/100), cpus, kit.CmpOr(engine, "the engine"))
}

var cpuCounts = []float64{1, 2, 4, 6, 8, 12, 16, 24, 32, 48, 64}

var cpuShares = []int{25, 50, 75}

func (u *SettingsView) cpusControl(gtx layout.Context, l *core.SandboxLimits, cpus int, engine string) layout.Dimensions {
	every := "Every one"
	if cpus > 0 {
		every = fmt.Sprintf("Every one of %d", cpus)
	}
	counts := slices.Clone(cpuCounts)
	if l.CPUs > 0 && !slices.Contains(counts, l.CPUs) {
		counts = append(counts, l.CPUs)
		slices.Sort(counts)
	}
	shares := slices.Clone(cpuShares)
	if l.CPUsPct > 0 && !slices.Contains(shares, l.CPUsPct) {
		shares = append(shares, l.CPUsPct)
		slices.Sort(shares)
	}
	countWords := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
	value, state := every, "every"
	switch {
	case l.CPUsPct > 0:
		value, state = fmt.Sprintf("%d%%", l.CPUsPct), fmt.Sprintf("pct-%d", l.CPUsPct)
	case l.CPUs > 0:
		value, state = countWords(l.CPUs), countWords(l.CPUs)
	}
	return u.PopUp(gtx, "limits-cpus", value, state, func() []menus.MenuItem {
		pick := func(n float64, pct int) func() {
			return func() { l.CPUs, l.CPUsPct = n, pct }
		}
		items := []menus.MenuItem{{Id: "limits-cpus:every", Label: every, Line: "bento's default", Radio: true, Ticked: state == "every", Action: pick(0, 0)}}
		for _, n := range counts {
			if cpus > 0 && n >= float64(cpus) && n != l.CPUs {
				continue
			}
			id := countWords(n)
			items = append(items, menus.MenuItem{Id: "limits-cpus:" + id, Label: id, Radio: true, Ticked: state == id, Action: pick(n, 0)})
		}
		items = append(items, menus.Separator())
		for _, pct := range shares {
			id := fmt.Sprintf("pct-%d", pct)
			line := "of what the engine has, on every Mac"
			if cpus > 0 {
				line = fmt.Sprintf("%d of the %d %s has here", max(1, (cpus*pct+50)/100), cpus, kit.CmpOr(engine, "the engine"))
			}
			items = append(items, menus.MenuItem{Id: "limits-cpus:" + id, Label: fmt.Sprintf("%d%% of Them", pct), Line: line, Radio: true, Ticked: state == id, Action: pick(0, pct)})
		}
		return items
	})
}

func (u *SettingsView) stepper(gtx layout.Context, lessID, moreID, valueID, value string) layout.Dimensions {
	w := &u.Settings.Win.Sp
	return u.stepperBox(gtx, w.Click(lessID), w.Click(moreID), lessID, moreID, u.Area(valueID, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, value).Layout))
}

func (u *SettingsView) scriptsLine(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	sp, ok := u.State().Space(d.Target())
	if !ok {
		return layout.Dimensions{}
	}
	c := u.Settings.Win.Sp.Click("btn:runs-on-mac")
	if c.Clicked(gtx) {
		u.ShowSpacePage(sp, uiview.SpaceTabScripts)
	}
	text := "none allowed yet: each asks the first time it would run"
	if n := AllowedScripts(u.State().Sandboxing, sp.Repo()); n > 0 {
		text = kit.Plural(n, "script", "scripts") + " allowed, each for its exact text"
	}
	row := LookRow{ID: "space-scripts", Label: "Scripts", Line: "They run as you, outside any sandbox: a changed text asks again.",
		Control: func(gtx layout.Context) layout.Dimensions {
			return flowOnLine(gtx, 10, 4,
				u.Area("space-scripts:what", u.Label(theme.FontUI, theme.TextSize, theme.Text, text).Layout),
				func(gtx layout.Context) layout.Dimensions {
					return u.moreLink(gtx, c, "btn:runs-on-mac", "Runs on Your Mac")
				},
			)
		}}
	return kit.LabelledBox("space-scripts", func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) })(gtx)
}
