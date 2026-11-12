package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func presetName(t core.SandboxType) string { return sandbox.PresetOf(t).Name }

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

func (u *UI) presetCardsRow(gtx layout.Context, f *sandboxForm, pick func(t core.SandboxType)) layout.Dimensions {
	w := &u.settings.win.sp
	var cards []layout.FlexChild
	for _, c := range sandbox.Presets {
		id := "sandbox-type:" + c.Type.Key()
		click := w.click(id)
		selectable, status, _ := u.typeState(c.Type)
		if !u.sandboxTypeOffered(c.Type, f.loaded.Type) {
			selectable, status = false, "Beta is off"
		}
		on := f.sb.Type == c.Type
		if pick != nil && click.Clicked(gtx) && selectable && !on {
			pick(c.Type)
			on = true
		}
		blocks, changes := c.Blocks, 0
		if on {
			blocks, changes = blocksOf(f.sb), len(sandbox.PresetChanges(f.sb))
		}
		if len(cards) > 0 {
			cards = append(cards, hspace(8))
		}
		cards = append(cards, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			label := id
			if !selectable && !on {
				label += ":disabled"
			}
			card := func(gtx layout.Context) layout.Dimensions {
				return u.presetCard(gtx, c, blocks, changes, on, selectable, status)
			}
			if pick == nil || !selectable {
				return u.area(label, card)(gtx)
			}
			return click.Layout(gtx, labelledBox(label, card))
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, cards...)
}

func (u *UI) runPresetLink(gtx layout.Context, t core.SandboxType) layout.Widget {
	w := &u.settings.win.sp
	switch {
	case t == core.SandboxVM && !u.beta(core.BetaPrivateVM) && !u.dialog.isDraft():
		c := w.click("btn:preset-beta")
		if c.Clicked(gtx) {
			u.goToAppPage(pageBeta)
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, c, "btn:preset-beta", "Settings › Beta")
		}
	case t == core.SandboxDocker:
		engine := u.engineToStart()
		if engine == "" {
			return nil
		}
		c := w.click("btn:preset-start-engine")
		if c.Clicked(gtx) && u.sandbox != nil {
			u.sandbox.OpenEngine(engine)
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, c, "btn:preset-start-engine", "Start "+detect.App(engine))
		}
	}
	return nil
}

func (u *UI) engineToStart() string {
	if u.sandbox == nil {
		return ""
	}
	det, ok := u.sandbox.SandboxDetection()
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

func (u *UI) presetCard(gtx layout.Context, p sandbox.Preset, blocks []string, changes int, on, selectable bool, status string) layout.Dimensions {
	t, what := p.Type, p.What
	border, fill := theme.Border, theme.Popup
	if on {
		border = theme.Accent
	}
	nameInk := theme.Text
	if !selectable && !on {
		nameInk = theme.TextFaint
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := gtx.Dp(theme.Radius)
			fillRoundRect(gtx, gtx.Constraints.Min, fill, r)
			u.strokeRoundRect(gtx, gtx.Constraints.Min, border, r)
			if on {
				u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Accent, r)
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				blocked := "Blocks nothing"
				ink := sbAmber()
				if len(blocks) > 0 {
					blocked, ink = "✕ "+strings.ReplaceAll(strings.Join(blocks, " · "), " GB", "\u00a0GB"), theme.TextDim
				}
				children := []layout.FlexChild{
					layout.Rigid(u.presetTitle(t, nameInk)),
					vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what)
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
					vspace(5),
					layout.Rigid(u.area("preset-blocks:"+t.Key(), func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, ink, blocked)
						l.MaxLines = 3
						return l.Layout(gtx)
					})),
				}
				if on && changes > 0 {
					children = append(children, vspace(5), layout.Rigid(u.area("preset-changes:"+t.Key(), func(gtx layout.Context) layout.Dimensions {
						return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Accent, plural(changes, "change", "changes")).Layout(gtx)
					})))
				}
				if !selectable && !on {
					children = append(children, vspace(5), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Not here: "+status)
						l.MaxLines = 2
						return l.Layout(gtx)
					}))
					if way := u.runPresetLink(gtx, t); way != nil {
						children = append(children, vspace(3), layout.Rigid(way))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		},
	)
}

func (u *UI) presetTitle(t core.SandboxType, ink colour) layout.Widget {
	name := presetName(t)
	w := u.label(theme.FontUIBold, theme.TextSize, ink, name).Layout
	f, ok := sandboxFeature(t)
	if !ok {
		return w
	}
	return func(gtx layout.Context) layout.Dimensions {
		if u.textWidth(gtx, theme.FontUIBold, theme.TextSize, name)+gtx.Dp(betaMarkGap)+u.betaMarkWidth(gtx) <= gtx.Constraints.Max.X {
			return u.withBetaMark(f, w)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(w),
			vspace(3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.betaMark(gtx, f) }),
		)
	}
}

func (u *UI) sandboxPage(gtx layout.Context, p *spacePage) {
	d, f := p.d, &p.d.sandbox
	w := &u.settings.win.sp
	compare := w.toggle(gtx, "btn:compare")
	p.add(4, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.presetCardsRow(gtx, f, func(t core.SandboxType) { u.switchPreset(p, t) })
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if eff := u.effectLine(p, []string{"sandbox.runs-in"}, "sandbox.runs-in"); eff != nil {
					return layout.Inset{Top: 6}.Layout(gtx, eff)
				}
				return layout.Dimensions{}
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.typeMeans("sandbox-type-means", f.sb.Type)),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.foldLink(gtx, "btn:compare", "Compare", compare)
					}),
				)
			}),
		)
	}, "sandbox.runs-in")
	if compare {
		p.add(8, u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.compareSheet(gtx, f) }))
	}
	u.repoCheckSection(gtx, p)
	if line := u.pickedTabsLine(d.target); line != "" {
		p.text("sandbox-picked-tabs", line)
	}
	if !f.sb.On() {
		p.heading("on-your-mac", "On your Mac", "no sandbox: agents run as you, with your files and keys")
		p.row(setRow{key: "sandbox.tools", label: "bento's tools", control: u.toolsSeg(f), help: toolsHelp(f.sb.Tools, p.sp.Name)})
		p.text("sandbox:none-note", "The command agents run and the folder they start in are on the Agent page.")
		u.sandboxFoot(p)
		return
	}
	p.heading("choices", "In "+f.sb.Type.Name(), "each choice in its row")
	if f.sb.Type == core.SandboxVM {
		p.add(8, func(gtx layout.Context) layout.Dimensions { return u.vmPanel(gtx, f) }, "sandbox.vm.cpus", "sandbox.vm.memory-gb", "sandbox.vm.disk-gb", "sandbox.vm.stop-after-min")
	}
	for _, o := range sandboxPageOrder {
		u.sandboxOptionRow(gtx, p, o)
	}
	for _, n := range u.planNotes(d) {
		p.add(8, u.noteColour(n, sbAmber()))
	}
	u.sandboxFoot(p)
}

func (u *UI) switchPreset(p *spacePage, t core.SandboxType) {
	f := &p.d.sandbox
	next, sw := sandbox.SwitchPreset(f.sb, t)
	f.sb = next
	who := "only you"
	if p.d.saveFor.project {
		who = "the team"
	}
	u.settings.win.nextWhat = switchWords(p.sp.Name, who, sw)
}

func switchWords(space, who string, sw sandbox.Switch) string {
	s := space + " runs in " + presetName(sw.To) + " now, for " + who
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

func (u *UI) sandboxFoot(p *spacePage) {
	d := p.d
	if d.sandbox.spaceID != "" {
		p.add(18, func(gtx layout.Context) layout.Dimensions { return u.scriptsLine(gtx, d) }, "mac.script-consent")
	}
	p.text("sandbox:files", "Kept in the space's files, read from its main checkout only. No sandbox can write them, so nothing an agent edits from inside loosens it.")
	if d.sandbox.spaceID != "" {
		p.text("sandbox:copied", "This space's own: copied from Settings › Sandboxing when the space was made. A change there is for new spaces; this one keeps what it has here.")
	}
}

func (u *UI) sandboxOptionRow(gtx layout.Context, p *spacePage, o sandbox.Option) {
	f := &p.d.sandbox
	cell := u.optionCell(f, o)
	grey := ""
	if cell.Avail == sandbox.NotAvailable {
		grey = "Not available · " + cell.Text
	}
	effect, sub, _ := u.optionEffect(f, o)
	if grey != "" && !(o == sandbox.OptSudo && f.sb.Type == core.SandboxVM) {
		switch o {
		case sandbox.OptLimits, sandbox.OptExtras, sandbox.OptAgent:
			return
		}
		key, id := optionKey(o), "sandbox."+string(o)
		p.row(setRow{key: key, id: id, label: optionLabel(o), greyW: u.availability(o, cell)})
		return
	}
	switch o {
	case sandbox.OptGit:
		ids := []string{"hidden", "read-only", "commit"}
		on := map[core.GitLevel]int{core.GitHidden: 0, core.GitReadOnly: 1, core.GitCommit: 2}[f.sb.Git]
		levels := []core.GitLevel{core.GitHidden, core.GitReadOnly, core.GitCommit}
		tips := []string{"No git inside: the agent sees the files only.", "The agent reads history and diffs; bento's Commit and you commit.", "The agent commits in worktrees; config, hooks and other worktrees stay read-only."}
		p.row(setRow{key: "sandbox.git", label: "Git", help: tips[on], grey: grey, control: func(gtx layout.Context) layout.Dimensions {
			return u.segRow(gtx, "sandbox-git", []string{"Hidden", "Read-only", "Commit"}, ids, tips, on, grey != "", func(i int) { f.sb.Git = levels[i] })
		}})
	case sandbox.OptNetwork:
		u.networkRow(gtx, p, grey)
	case sandbox.OptLimits:
		if f.sb.Type != core.SandboxDocker {
			return
		}
		p.row(setRow{key: limitsKey(f.sb.Limits), keys: []string{"sandbox.limits.memory-mb", "sandbox.limits.cpus", "sandbox.limits.memory-percent", "sandbox.limits.cpus-percent"}, id: "sandbox.limits", label: "Memory and CPUs",
			control: func(gtx layout.Context) layout.Dimensions { return u.limitsControl(gtx, f) }, help: "For each agent. Past its memory the agent's container is stopped."})
	case sandbox.OptSudo:
		space := u.spaceWords(f)
		switch {
		case f.sb.Type == core.SandboxVM:
			p.row(setRow{key: "sandbox.allow-sudo", label: "Root (sudo)", control: u.sudoInVM})
		case grey != "":
			p.row(setRow{key: "sandbox.allow-sudo", label: "Root (sudo)", greyW: u.availability(o, cell)})
		default:
			p.row(setRow{key: "sandbox.allow-sudo", label: "Root (sudo)",
				help: "Every agent and shell in " + space + " can be root inside its own container: install packages (sudo apt install) and change its system files. " +
					"It can't reach your Mac or other containers: no privileged mode, no new mounts. What it installs goes when the container is recreated. " +
					"Until you turn it off in " + space + " Settings › Sandbox. A tab gets the change when it starts again.",
				control: func(gtx layout.Context) layout.Dimensions {
					return u.checkRow(gtx, "checkbox:sandbox-sudo", f.sb.AllowSudo, "Allow sudo in the container", false, func(v bool) { f.sb.AllowSudo = v })
				}})
		}
	case sandbox.OptDocker:
		on := 0
		if f.sb.Docker == core.DockerSocket {
			on = 1
		}
		p.row(setRow{key: "sandbox.docker", label: "Docker inside", grey: grey, help: dockerHelp(f.sb), more: u.confirmIn("sandbox-socket", f), control: func(gtx layout.Context) layout.Dimensions {
			return u.segRow(gtx, "sandbox-docker", []string{"None", dockerChoice(f.sb.Type)}, []string{"none", "socket"}, []string{"docker isn't there for the agent.", dockerChoiceWhy(f.sb.Type)}, on, grey != "", func(i int) {
				switch {
				case i == 0:
					f.sb.Docker = core.DockerNone
				case f.sb.Type == core.SandboxVM || u.granted(f, core.GrantSocket, "socket"):
					f.sb.Docker = core.DockerSocket
				default:
					f.confirm = socketConfirm()
				}
			})
		}})
	case sandbox.OptWorktrees:
		modes := []core.WorktreesMode{core.WorktreesHidden, core.WorktreesRead, core.WorktreesWrite}
		on := map[core.WorktreesMode]int{core.WorktreesHidden: 0, core.WorktreesRead: 1, core.WorktreesWrite: 2}[f.sb.Worktrees]
		p.row(setRow{key: "sandbox.worktrees", label: "Other worktrees", grey: grey, help: strings.TrimSpace(effect + ". " + sub), more: u.confirmIn("sandbox-worktrees-ask", f), control: func(gtx layout.Context) layout.Dimensions {
			return u.segRow(gtx, "sandbox-worktrees", []string{"Hidden", "Read-only", "Read and write"}, []string{"hidden", "read", "write"},
				[]string{"The agent's own worktree is all there is.", "Reads the other worktrees, the main checkout too, uncommitted work included. Asks first.", "Reads and changes files in every worktree; commits only in its own. Asks first."}, on, grey != "", func(i int) {
					m := modes[i]
					if m == core.WorktreesHidden || u.granted(f, core.GrantWorktrees, string(m)) || u.granted(f, core.GrantWorktrees, string(core.WorktreesWrite)) {
						f.sb.Worktrees = m
						return
					}
					f.confirm = worktreesConfirm(m)
				})
		}})
	case sandbox.OptTools:
		p.row(setRow{key: "sandbox.tools", label: "bento's tools", grey: grey, help: toolsHelp(f.sb.Tools, p.sp.Name), more: u.confirmIn("sandbox-tools", f), control: u.toolsSeg(f)})
	case sandbox.OptHome:
		modes := []core.HomeMode{core.HomeLive, core.HomeShared, core.HomeNone}
		on := map[core.HomeMode]int{core.HomeLive: 0, core.HomeShared: 1, core.HomeNone: 2}[f.sb.Home]
		p.row(setRow{key: "sandbox.home", label: "Home config", grey: grey, help: strings.TrimSpace(effect + ". " + sub), control: func(gtx layout.Context) layout.Dimensions {
			return u.segRow(gtx, "sandbox-home", []string{"Yours, live", "A shared copy", "Nothing"}, []string{"live", "shared", "none"},
				[]string{"Your CLAUDE.md, skills, agents, commands and plugins, read-only, as they are now.", "One shared config for these agents, seeded once from ~/.claude.", "The agent starts with an empty configuration."}, on, grey != "", func(i int) { f.sb.Home = modes[i] })
		}})
	case sandbox.OptGPU:
		if grey != "" {
			p.row(setRow{key: "sandbox.extras", id: "sandbox.gpu", label: "GPU", greyW: u.availability(o, cell)})
			return
		}
		space := u.spaceWords(f)
		effect, sub, amber := u.gpuEffect(f.sb)
		box := "Use the engine host's GPU"
		gives := "Every agent and shell in " + space + " gets the GPU devices of the Docker engine's host: every NVIDIA GPU, or the render devices in /dev/dri. No other device, no root, no privileged mode."
		if f.sb.Type == core.SandboxMac {
			box = "Use the GPU (Metal), for tests that draw"
			gives = "Every agent and shell in " + space + " can draw with your Mac's GPU through Metal. Nothing else of your Mac it couldn't reach before."
		}
		gives += " Until you turn it off in " + space + " Settings › Sandbox; a tab gets the change when it starts again."
		ink := theme.TextDim
		if amber {
			ink = sbAmber()
		}
		p.row(setRow{key: "sandbox.extras", id: "sandbox.gpu", label: "GPU", help: gives, control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.checkRow(gtx, "checkbox:sandbox-gpu", f.sb.GPU(), box, false, func(v bool) {
						f.sb.Extras = withExtra(f.sb.Extras, core.ExtraGPU, v)
						if v && f.sb.Type == core.SandboxMac {
							f.grant(core.GrantExtra, core.ExtraGPU)
						}
					})
				}),
				vspace(4),
				layout.Rigid(u.area("sandbox-effect:gpu", u.noteColour(effect, ink))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if sub == "" {
						return layout.Dimensions{}
					}
					return u.noteColour(sub, theme.TextDim)(gtx)
				}),
			)
		}})
	case sandbox.OptExtras:
		if f.sb.Type != core.SandboxMac {
			return
		}
		p.row(setRow{key: "sandbox.extras", id: "sandbox.extras", label: "Extras", help: "Each box says what it gives away: ticking it is its approval.", control: func(gtx layout.Context) layout.Dimensions {
			extra := func(id, x, words string) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.checkRow(gtx, id, containsString(f.sb.Extras, x), words, false, func(v bool) {
						f.sb.Extras = withExtra(f.sb.Extras, x, v)
						if v {
							f.grant(core.GrantExtra, x)
						}
					})
				})
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				extra("checkbox:sandbox-webkit", core.ExtraWebKit, "WebKit, for tests that render in a web view"),
				vspace(4),
				extra("checkbox:sandbox-terminals", core.ExtraTerminals, "New terminals, for tests and tools that open one"),
			)
		}})
	case sandbox.OptAgent:
	case sandbox.OptImage:
		u.imageLinkRow(gtx, p)
	case sandbox.OptSecrets, sandbox.OptCaches, sandbox.OptSetup:
		u.sandboxListRow(gtx, p, o, effect, sub, grey)
	}
}

var sandboxPageOrder = []sandbox.Option{
	sandbox.OptGit, sandbox.OptNetwork, sandbox.OptLimits, sandbox.OptSecrets, sandbox.OptSudo, sandbox.OptDocker,
	sandbox.OptWorktrees, sandbox.OptTools, sandbox.OptGPU, sandbox.OptExtras, sandbox.OptSetup, sandbox.OptCaches,
	sandbox.OptHome, sandbox.OptImage,
}

func (u *UI) imageLinkRow(gtx layout.Context, p *spacePage) {
	f := &p.d.sandbox
	c := u.settings.win.sp.click("btn:open-image")
	if c.Clicked(gtx) {
		u.showSpacePage(p.sp, spaceTabImage)
	}
	what := "bento's image"
	switch {
	case f.sb.Type == core.SandboxMac:
		what = "no image: macOS"
	case f.sb.Image.Dockerfile != "":
		what = "your Dockerfile, " + f.sb.Image.Dockerfile
	case len(f.sb.Packages) > 0:
		what += " with " + plural(len(f.sb.Packages), "package", "packages")
	}
	if len(f.sb.Toolchains) > 0 {
		what += " · " + sandbox.ToolchainWords(f.sb.Toolchains)
	} else {
		what += " · no tools"
	}
	p.add(0, func(gtx layout.Context) layout.Dimensions {
		return u.setRowView(gtx, p, setRow{id: "sandbox.image-link", label: "Image and tools", noTag: true, control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.area("sandbox-effect:image", u.plainValue(what, false))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, c, "btn:open-image", "Image and tools ›")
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

func (u *UI) sandboxListRow(gtx layout.Context, p *spacePage, o sandbox.Option, effect, sub, grey string) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	id := "sandbox-option:" + string(o)
	open := w.toggle(gtx, id) && grey == ""
	keys := listRowKeys[o]
	var more layout.Widget
	if open {
		more = u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.inlineList(gtx, f, o) })
	}
	if o == sandbox.OptCaches {
		for _, id := range []string{"sandbox-empty-caches", "sandbox-cache-mac"} {
			if c := u.confirmIn(id, f); c != nil {
				list := more
				more = func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(c), vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if list == nil {
							return layout.Dimensions{}
						}
						return list(gtx)
					}))
				}
			}
		}
	}
	p.row(setRow{key: keys[0], keys: keys[1:], id: "sandbox." + string(o), label: listRowNames[o], grey: grey, help: sub, more: more, control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("sandbox-effect:"+string(o), u.plainValue(effect, false))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if grey != "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.foldLink(gtx, id, "Change", open)
				})
			}),
		)
	}})
}

func (u *UI) inlineList(gtx layout.Context, f *sandboxForm, o sandbox.Option) layout.Dimensions {
	w := &u.settings.win.sp
	if w.seeded == nil {
		w.seeded = map[sandbox.Option]string{}
	}
	if w.seeded[o] != sandbox.Key(f.sb) {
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
	w.seeded[o] = sandbox.Key(f.sb)
	return dims
}

func (u *UI) seedInline(f *sandboxForm, o sandbox.Option) {
	switch o {
	case sandbox.OptSecrets:
		f.secrets.open(f.sb)
	case sandbox.OptCaches:
		f.caches.open(u, f)
	case sandbox.OptImage:
		f.image.open(f.sb)
	case sandbox.OptSetup:
		f.setup.open(f.sb)
	}
}

func (u *UI) applyInline(f *sandboxForm, o sandbox.Option) {
	switch o {
	case sandbox.OptSecrets:
		f.sb.Secrets = f.secrets.result()
	case sandbox.OptImage:
		f.image.apply(&f.sb)
	case sandbox.OptSetup:
		f.setup.apply(&f.sb)
	}
}

func (u *UI) confirmIn(id string, f *sandboxForm) layout.Widget {
	if f.confirm == nil || f.confirm.id != id {
		return nil
	}
	return u.rowBox(func(gtx layout.Context) layout.Dimensions {
		if f.confirm == nil {
			return layout.Dimensions{}
		}
		return u.confirmPanel(gtx, f)
	})
}

func (u *UI) toolsSeg(f *sandboxForm) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		scopes := []core.ToolsScope{core.ToolsSpace, core.ToolsAll, core.ToolsOff}
		on := map[core.ToolsScope]int{core.ToolsSpace: 0, core.ToolsAll: 1, core.ToolsOff: 2}[f.sb.Tools]
		return u.segRow(gtx, "sandbox-tools", []string{"This space", "Every space", "Off"}, []string{"space", "all", "off"},
			[]string{"Agents read this space's agents, worktrees and pull requests; other spaces read as not found.", "Agents read every space's. Asks first.", "No bento tools for this space's agents."}, on, false, func(i int) {
				if scopes[i] == core.ToolsAll && !u.granted(f, core.GrantToolsAll, "all") {
					f.confirm = toolsAllConfirm()
					return
				}
				f.sb.Tools = scopes[i]
			})
	}
}

func toolsHelp(t core.ToolsScope, space string) string {
	const what = "bento's tools are how an agent asks bento for what you'd do by hand: list agents and worktrees, read changes and pull requests, and stage a commit, a push or a pull request on a card for you. "
	switch t {
	case core.ToolsAll:
		return what + "Every space: agents here read every space's, and can stage prompts to agents in other spaces."
	case core.ToolsOff:
		return what + "Off: agents in " + space + " have none."
	}
	return what + "This space: agents read " + space + "'s only; other spaces read as not found."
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

func (u *UI) networkRow(gtx layout.Context, p *spacePage, grey string) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	words := sandbox.NetworkWords(f.sb.Type)
	rank := map[core.NetworkMode]int{core.NetListed: 0, core.NetNoLocal: 1, core.NetOpen: 2, core.NetHost: 3}
	slices.SortStableFunc(words, func(a, b sandbox.NetWords) int { return rank[a.Mode] - rank[b.Mode] })
	var labels, ids, tips []string
	on := -1
	for i, nw := range words {
		labels = append(labels, netShort(nw.Mode))
		ids = append(ids, string(nw.Mode))
		tips = append(tips, nw.Name+". Works: "+nw.Works+". Breaks: "+nw.Wont+".")
		if nw.Mode == f.sb.Network {
			on = i
		}
	}
	help := "Not chosen: choose one to start agents."
	if on >= 0 {
		help = "Works: " + words[on].Works + ". Breaks: " + words[on].Wont + "."
	}
	open := w.toggle(gtx, "sandbox-option:network")
	var lists []layout.Widget
	if c := u.confirmIn("sandbox-host", f); c != nil {
		lists = append(lists, c)
	}
	if open {
		lists = append(lists, u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.networkLists(gtx, f) }))
	}
	var more layout.Widget
	if len(lists) > 0 {
		more = func(gtx layout.Context) layout.Dimensions {
			var children []layout.FlexChild
			for i, l := range lists {
				if i > 0 {
					children = append(children, vspace(8))
				}
				children = append(children, layout.Rigid(l))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
	}
	through := len(f.sb.Except) + len(f.sb.Ports)
	p.row(setRow{key: "sandbox.network", keys: []string{"sandbox.except", "sandbox.ports"}, label: "Network", grey: grey, help: help, more: more, control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segRow(gtx, "sandbox-network", labels, ids, tips, on, grey != "", func(i int) { u.chooseNetwork(f, words[i].Mode) })
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				what := "No addresses let through · no ports opened"
				if through > 0 {
					what = addressesWords(f.sb)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area("sandbox-network-through", u.noteColour(what, theme.TextDim))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.foldLink(gtx, "sandbox-option:network", "Addresses and ports", open)
						})
					}),
				)
			}),
		)
	}})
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

func limitsKey(l core.SandboxLimits) string {
	switch {
	case l.MemoryPct > 0:
		return "sandbox.limits.memory-percent"
	case l.MemoryMB > 0:
		return "sandbox.limits.memory-mb"
	case l.CPUsPct > 0:
		return "sandbox.limits.cpus-percent"
	case l.CPUs > 0:
		return "sandbox.limits.cpus"
	}
	return "sandbox.limits.memory-mb"
}

func (u *UI) engineTotals() (memMB, cpus int, name string) {
	if u.sandbox == nil {
		return 0, 0, ""
	}
	det, ok := u.sandbox.SandboxDetection()
	if !ok {
		return 0, 0, ""
	}
	e, ok := det.Engine(u.state.Sandboxing.Engine)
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

func (u *UI) limitsControl(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	w := &u.settings.win.sp
	totalMB, cpus, engine := u.engineTotals()
	l := &f.sb.Limits
	pct := func(v, total int) int { return min(100, max(pctStep, (v*100/max(total, 1)+pctStep/2)/pctStep*pctStep)) }
	memPct := l.MemoryPct > 0
	if w.click("limits-memory-unit:gb").Clicked(gtx) && memPct {
		l.MemoryMB, l.MemoryPct = max(memStepMB, (totalMB*l.MemoryPct/100+memStepMB/2)/memStepMB*memStepMB), 0
		memPct = false
	}
	if w.click("limits-memory-unit:pct").Clicked(gtx) && !memPct && totalMB > 0 {
		cur := l.MemoryMB
		if cur == 0 {
			cur = defaultMemMB(totalMB)
		}
		l.MemoryPct, l.MemoryMB = pct(cur, totalMB), 0
		memPct = true
	}
	step := func(less bool) {
		switch {
		case memPct && less:
			l.MemoryPct = max(pctStep, l.MemoryPct-pctStep)
		case memPct:
			l.MemoryPct = min(100, l.MemoryPct+pctStep)
		default:
			cur := l.MemoryMB
			if cur == 0 {
				cur = defaultMemMB(totalMB)
			}
			cur = cur / memStepMB * memStepMB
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
	}
	if w.click("btn:limits-memory-less").Clicked(gtx) {
		step(true)
	}
	if w.click("btn:limits-memory-more").Clicked(gtx) {
		step(false)
	}
	cpuPct := l.CPUsPct > 0
	if w.click("limits-cpus-unit:n").Clicked(gtx) && cpuPct {
		l.CPUs, l.CPUsPct = float64(max(1, (cpus*l.CPUsPct+50)/100)), 0
		cpuPct = false
	}
	if w.click("limits-cpus-unit:pct").Clicked(gtx) && !cpuPct && cpus > 0 {
		cur := int(l.CPUs)
		if cur == 0 {
			cur = cpus
		}
		l.CPUsPct, l.CPUs = pct(cur, cpus), 0
		cpuPct = true
	}
	stepCPU := func(less bool) {
		switch {
		case cpuPct && less:
			l.CPUsPct = max(pctStep, l.CPUsPct-pctStep)
		case cpuPct:
			l.CPUsPct = min(100, l.CPUsPct+pctStep)
		default:
			cur := int(math.Ceil(l.CPUs))
			if cur == 0 {
				if !less || cpus == 0 {
					return
				}
				cur = cpus
			}
			if less {
				cur = max(1, cur-1)
			} else if cpus == 0 || cur < cpus {
				cur++
			}
			if cpus > 0 && cur >= cpus {
				l.CPUs = 0
				return
			}
			l.CPUs = float64(cur)
		}
	}
	if w.click("btn:limits-cpus-less").Clicked(gtx) {
		stepCPU(true)
	}
	if w.click("btn:limits-cpus-more").Clicked(gtx) {
		stepCPU(false)
	}
	if w.click("btn:limits-reset").Clicked(gtx) {
		*l = core.SandboxLimits{}
	}

	memMB := l.MemoryMB
	switch {
	case l.MemoryPct > 0:
		memMB = totalMB * l.MemoryPct / 100
	case memMB == 0:
		memMB = defaultMemMB(totalMB)
	}
	memValue := gbWords(memMB)
	memOf := "of the engine's memory"
	switch {
	case totalMB > 0 && l.MemoryPct > 0:
		memValue = fmt.Sprintf("%d%%", l.MemoryPct)
		memOf = gbWords(memMB) + " of " + gbWords(totalMB) + " " + engine + " has"
	case l.MemoryPct > 0:
		memValue = fmt.Sprintf("%d%%", l.MemoryPct)
	case totalMB > 0:
		memOf = fmt.Sprintf("%d%% of %s %s has", memMB*100/totalMB, gbWords(totalMB), engine)
	}
	if l.MemoryMB == 0 && l.MemoryPct == 0 {
		memOf += " · bento's default"
	}
	cpuValue, cpuOf := "all", "of the engine's"
	switch {
	case l.CPUsPct > 0 && cpus > 0:
		cpuValue, cpuOf = fmt.Sprintf("%d%%", l.CPUsPct), plural(max(1, (cpus*l.CPUsPct+50)/100), "CPU", "CPUs")+fmt.Sprintf(" of %d", cpus)
	case l.CPUsPct > 0:
		cpuValue = fmt.Sprintf("%d%%", l.CPUsPct)
	case l.CPUs > 0 && cpus > 0:
		n := int(math.Ceil(l.CPUs))
		cpuValue, cpuOf = plural(n, "CPU", "CPUs"), fmt.Sprintf("%d%% of %d", n*100/cpus, cpus)
	case l.CPUs > 0:
		cpuValue = plural(int(math.Ceil(l.CPUs)), "CPU", "CPUs")
	case cpus > 0:
		cpuOf = fmt.Sprintf("every one of %d · bento's default", cpus)
	}
	pctWhy := ""
	if totalMB == 0 {
		pctWhy = "Percent needs the engine's size: start " + cmpOr(engine, "your engine") + "."
	}
	memUnit := 0
	if memPct {
		memUnit = 1
	}
	cpuUnit := 0
	if cpuPct {
		cpuUnit = 1
	}
	line := func(name, value, of string, lessID, moreID string, unitID string, units []string, unitIDs []string, unit int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ofLabel := func(gtx layout.Context) layout.Dimensions {
				return u.area(unitID+":of", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, of).Layout)(gtx)
			}
			under := gtx.Constraints.Max.X < gtx.Dp(60+120+2*28+10+110+10)+u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, of)
			controls := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}
			if under {
				unitSeg := func(gtx layout.Context) layout.Dimensions {
					g := gtx
					if totalMB == 0 && unitID == "limits-memory-unit" || cpus == 0 && unitID == "limits-cpus-unit" {
						g = gtx.Disabled()
					}
					return u.segmentedTipsWin(g, unitID, []*widget.Clickable{w.click(unitID + ":" + unitIDs[0]), w.click(unitID + ":" + unitIDs[1])}, units, unitIDs, nil, unit)
				}
				segW := gtx.Dp(2 * segRegular.inset)
				for _, l := range units {
					segW += u.textWidth(gtx, theme.FontUIBold, segRegular.text, l) + gtx.Dp(2*segRegular.padX)
				}
				unitsUnder := gtx.Constraints.Max.X < gtx.Dp(60+120+2*28+10)+segW
				first := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(60)
						return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.stepper(gtx, lessID, moreID, unitID+":value", value)
					}),
				}
				if !unitsUnder {
					first = append(first, hspace(10), layout.Rigid(unitSeg))
				}
				rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return controls.Layout(gtx, first...) })}
				if unitsUnder {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 60, Top: 4}.Layout(gtx, unitSeg)
					}))
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 60, Top: 3}.Layout(gtx, ofLabel)
				}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			}
			return controls.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(60)
					return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.stepper(gtx, lessID, moreID, unitID+":value", value)
				}),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					g := gtx
					if totalMB == 0 && unitID == "limits-memory-unit" || cpus == 0 && unitID == "limits-cpus-unit" {
						g = gtx.Disabled()
					}
					return u.segmentedTipsWin(g, unitID, []*widget.Clickable{w.click(unitID + ":" + unitIDs[0]), w.click(unitID + ":" + unitIDs[1])}, units, unitIDs, nil, unit)
				}),
				hspace(10),
				layout.Flexed(1, ofLabel),
			)
		})
	}
	children := []layout.FlexChild{
		line("Memory", memValue, memOf, "btn:limits-memory-less", "btn:limits-memory-more", "limits-memory-unit", []string{"GB", "%"}, []string{"gb", "pct"}, memUnit),
		vspace(6),
		line("CPUs", cpuValue, cpuOf, "btn:limits-cpus-less", "btn:limits-cpus-more", "limits-cpus-unit", []string{"CPUs", "%"}, []string{"n", "pct"}, cpuUnit),
	}
	if pctWhy != "" {
		children = append(children, vspace(4), layout.Rigid(u.noteColour(pctWhy, theme.TextDim)))
	}
	if *l != (core.SandboxLimits{}) {
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.quietLink(gtx, w.click("btn:limits-reset"), "btn:limits-reset", "Back to bento's default: "+gbWords(defaultMemMB(totalMB))+", every CPU")
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) stepper(gtx layout.Context, lessID, moreID, valueID, value string) layout.Dimensions {
	w := &u.settings.win.sp
	btn := func(id, glyph string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, w.click(id), id, glyph, false)
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		btn(lessID, "−"),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(unit.Dp(120))
			return layout.Center.Layout(gtx, u.area(valueID, u.label(theme.FontUIMedium, theme.TextSize, theme.Text, value).Layout))
		}),
		btn(moreID, "+"),
	)
}
