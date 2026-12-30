package settingsview

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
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
	if p, ok := sandbox.NetworkPartsRun(sb); ok && !p.MacPorts {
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
		out = append(out, "more than "+memoryWords(sb.Limits, 0))
	}
	return out
}

func blocksWords(blocks []string) string {
	return "Blocks " + strings.ReplaceAll(joinAnd(blocks), " GB", "\u00a0GB") + "."
}

type PresetTag struct {
	Words     string
	Ink       kit.Colour
	Changes   bool
	Under     func(gtx layout.Context, above int) layout.Dimensions
	Line, End layout.Widget
}

const (
	presetDot unit.Dp = 16
	presetGap unit.Dp = 9
)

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
	members, picked := make([]*widget.Clickable, 0, len(choices)), -1
	for _, c := range choices {
		if f.Sb.Type == c.p.Type {
			picked = len(members)
		}
		members = append(members, c.click)
		if w.pressedPreset != nil && w.pressedPreset != c.click && gtx.Focused(c.click) {
			w.pressedPreset = nil
		}
	}
	u.Choices(gtx, members, picked, kit.ArrowMoves)
	for _, c := range choices {
		if c.click.Clicked(gtx) && c.selectable {
			keyed := gtx.Focused(c.click) && w.pressedPreset != c.click
			choose(c.p.Type)
			u.FocusPressed(gtx, c.click)
			if !keyed {
				w.pressedPreset = c.click
			}
		}
	}
	rows, above := make([]layout.FlexChild, 0, len(choices)), 0
	for i, c := range choices {
		on := f.Sb.Type == c.p.Type
		blocks, changes := c.p.Blocks, []string(nil)
		if on {
			blocks = blocksOf(f.Sb)
			for _, ch := range sandbox.PresetChanges(f.Sb) {
				changes = append(changes, ch.Label)
			}
		}
		drawn := func(gtx layout.Context) layout.Dimensions {
			label := c.id
			if !c.selectable && !on {
				label += ":disabled"
			}
			ring := gtx.Source.Focused(c.click) && w.pressedPreset != c.click
			hint := ""
			if ring && !on && c.selectable {
				hint = switchHint(f.Sb, c.p.Type)
			}
			row := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				bottom := lookRowPadY
				if on && tag.Line != nil {
					bottom = 2
				}
				return layout.Inset{Top: lookRowPadY, Bottom: bottom, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.presetRow(gtx, c.p, blocks, changes, on, ring, hint, c.selectable, c.status, tag, f.room(c.p.Type))
				})
			}
			if !c.selectable && !on {
				return u.TipWith(gtx, c.id, presetWhy(c.status), "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
					return u.GreyedMember(gtx, c.click, u.Area(label, row))
				})
			}
			if !c.selectable {
				return u.GreyedMember(gtx, c.click, u.Area(label, row))
			}
			return c.click.Layout(gtx, kit.LabelledBox(label, row))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.presetInGroup(gtx, i > 0, drawn, on, tag)
			above += dims.Size.Y
			return dims
		}))
		if on && tag.Under != nil {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: lookRowPadX + presetDot + presetGap, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return tag.Under(gtx, above) })
			}))
		}
	}
	return InWell(gtx, wellAlone, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *SettingsView) presetInGroup(gtx layout.Context, haired bool, row layout.Widget, on bool, tag PresetTag) layout.Dimensions {
	if !on || tag.Line == nil && tag.End == nil {
		return hairedRow(gtx, haired, row)
	}
	return hairedRow(gtx, haired, func(gtx layout.Context) layout.Dimensions {
		return u.presetPicked(gtx, row, tag)
	})
}

func (u *SettingsView) presetPicked(gtx layout.Context, row layout.Widget, tag PresetTag) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(1, row),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if tag.End == nil {
						return layout.Dimensions{}
					}
					gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X/3, gtx.Constraints.Max.Y)}
					return layout.Inset{Top: lookRowPadY, Right: lookRowPadX}.Layout(gtx, tag.End)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if tag.Line == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: lookRowPadX + presetDot + presetGap, Right: lookRowPadX, Bottom: lookRowPadY}.Layout(gtx, tag.Line)
		}),
	)
}

func presetWhy(status string) string { return "Not here: " + status }

func switchHint(sb core.Sandbox, to core.SandboxType) string {
	hint := keymap.Spell("Space to switch")
	_, sw := sandbox.SwitchPreset(sb, to)
	if n := len(sw.Dropped); n > 0 {
		hint += " · drops " + kit.Plural(n, uiview.PresetName(sb.Type)+" change", uiview.PresetName(sb.Type)+" changes")
	}
	if sw.AsksAgain && to != core.SandboxNone {
		hint += " · agents ask again"
	}
	return hint
}

type presetWay struct {
	c         *widget.Clickable
	id, label string
}

func (u *SettingsView) presetWayOf(gtx layout.Context, t core.SandboxType) (presetWay, bool) {
	w := &u.Settings.Win.Sp
	switch {
	case t == core.SandboxVM && !u.Beta(core.BetaPrivateVM) && !u.ShownDialog().IsDraft():
		c := w.Click("btn:preset-beta")
		if c.Clicked(gtx) {
			u.GoToAppPage(uiview.PageBeta)
		}
		return presetWay{c, "btn:preset-beta", "Settings › Beta"}, true
	case t == core.SandboxDocker:
		engine := u.engineToStart()
		if engine == "" {
			return u.installDockerWay(gtx)
		}
		c := w.Click("btn:preset-start-engine")
		if c.Clicked(gtx) && u.Sandbox() != nil {
			u.Sandbox().OpenEngine(engine)
		}
		return presetWay{c, "btn:preset-start-engine", "Start " + detect.App(engine)}, true
	}
	return presetWay{}, false
}

func (u *SettingsView) runPresetLink(gtx layout.Context, t core.SandboxType) layout.Widget {
	way, ok := u.presetWayOf(gtx, t)
	if !ok {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, way.c, way.id, way.label) }
}

func (u *SettingsView) runPresetButton(gtx layout.Context, t core.SandboxType) layout.Widget {
	way, ok := u.presetWayOf(gtx, t)
	if !ok {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, way.c, way.id, way.label, true) }
}

func (u *SettingsView) sandboxesLooking() bool {
	if u.Sandbox() == nil {
		return false
	}
	_, known := u.Sandbox().SandboxDetection()
	return !known
}

const installDockerURL = "https://docs.docker.com/engine/install/"

func (u *SettingsView) installDockerWay(gtx layout.Context) (presetWay, bool) {
	if u.Sandbox() == nil {
		return presetWay{}, false
	}
	if det, ok := u.Sandbox().SandboxDetection(); !ok || len(det.Engines) > 0 {
		return presetWay{}, false
	}
	c := u.Settings.Win.Sp.Click("btn:preset-install-docker")
	if c.Clicked(gtx) {
		u.Sink().Push(core.OpenURL{URL: installDockerURL})
	}
	return presetWay{c, "btn:preset-install-docker", "Install Docker ↗"}, true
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
		if !e.Running && !e.Silent && detect.App(e.Name) != "" {
			return e.Name
		}
	}
	return ""
}

func (u *SettingsView) presetRow(gtx layout.Context, p sandbox.Preset, blocks, changes []string, on, ring bool, hint string, selectable bool, status string, tag PresetTag, room *lateRoom) layout.Dimensions {
	t, looking := p.Type, u.sandboxesLooking()
	nameInk, whatInk := theme.Text, theme.TextDim
	if !selectable && !on {
		nameInk, whatInk = theme.TextFaint, theme.TextFaint
	}
	return layout.Inset{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(presetDot)
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					dims := u.RadioDot(gtx, on)
					if ring {
						u.RingHere(gtx, t, image.Rectangle{Max: dims.Size}, dims.Size.X/2)
					}
					return dims
				})
			}),
			kit.Hspace(presetGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						line := []layout.FlexChild{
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
						}
						if hint != "" {
							line = append(line,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Left: 8}.Layout(gtx, u.Area("move-hint:sandbox-type:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, hint).Layout))
								}),
							)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, line...)
					}),
					kit.Vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.NoteColour(p.What, whatInk)(gtx)
					}),
				}
				switch {
				case !p.Sandbox.On():
					children = append(children, kit.Vspace(3), layout.Rigid(u.Area("preset-blocks:"+t.Key(), func(gtx layout.Context) layout.Dimensions {
						return u.CautionBefore(gtx, "preset:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Blocks nothing.").Layout)
					})))
				case on:
					children = append(children, kit.Vspace(1), layout.Rigid(u.Area("preset-blocks:"+t.Key(), u.NoteColour(blocksWords(blocks), theme.TextDim))))
				}
				if on && len(changes) > 0 && tag.Changes {
					words := kit.Plural(len(changes), "change", "changes") + ": " + strings.Join(changes, ", ") + "."
					children = append(children, kit.Vspace(2), layout.Rigid(u.Area("preset-changes:"+t.Key(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return room.layout(gtx, looking && !on, 0, func(gtx layout.Context) layout.Dimensions {
						if selectable || on {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return u.Area("preset-why:"+t.Key(), func(gtx layout.Context) layout.Dimensions {
								why := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, presetWhy(status)).Layout
								way := u.runPresetLink(gtx, t)
								if way == nil {
									return why(gtx)
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(why),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Inset{Left: 8}.Layout(gtx, way) }),
								)
							})(gtx)
						})
					})
				}))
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
	p.Add(0, func(gtx layout.Context) layout.Dimensions {
		return u.PresetCardsRow(gtx, f, func(t core.SandboxType) { u.switchPreset(p, t) }, PresetTag{
			Under: u.sandboxTryUnder(f.spaceID, &w.List(p.D.SpaceTab()).Position),
			End:   func(gtx layout.Context) layout.Dimensions { return u.sandboxTryButton(gtx, f.spaceID) },
			Line: func(gtx layout.Context) layout.Dimensions {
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
			},
		})
	}, "sandbox.runs-in")
	if compare {
		p.Add(12, func(gtx layout.Context) layout.Dimensions {
			return InWell(gtx, wellAlone, inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.compareSheet(gtx, f) }))
		})
	}
	u.RepoCheckSection(gtx, p)
	if line := u.pickedTabsLine(p.D.Target()); line != "" {
		p.Text("sandbox-picked-tabs", line)
	}
	if !f.Sb.On() {
		p.Heading("agents", "Agents", "")
		u.agentsAskRow(p, f, "")
		if u.alwaysForwardShown(f) {
			u.alwaysForwardRow(p, f)
		}
		u.otherSpacesSection(gtx, p)
		u.whoSeesSection(p)
		u.sandboxFoot(p)
		return
	}
	if f.Sb.Type == core.SandboxVM {
		p.Heading("vm", "This space's VM", "")
		u.vmRows(gtx, p)
	}
	for i, part := range sandboxPageParts {
		if i == 0 {
			p.Heading("choices", part.title, "")
		} else {
			p.Heading(part.id, part.title, "")
		}
		at := len(p.Items)
		for _, o := range part.options {
			u.sandboxOptionRow(gtx, p, o)
		}
		if len(p.Items) == at {
			p.Items = p.Items[:at-1]
		}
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
	if sw.AsksAgain {
		s += " · Edits and commands is back to Ask"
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
	return sandbox.NetworkRun(t, m).Line
}

func (u *SettingsView) sandboxOptionRow(gtx layout.Context, p *SpacePage, o sandbox.Option) {
	f := p.D.Sandbox()
	pre := presetSandbox(f.Sb.Type)
	cell := u.optionCell(f, o)
	grey := ""
	if cell.Avail == sandbox.NotAvailable {
		grey = "Not available · " + cell.Text
	}
	effect, sub, amber := u.optionEffect(f, o)
	if grey != "" && !(o == sandbox.OptSudo && f.Sb.Type == core.SandboxVM) {
		switch o {
		case sandbox.OptLimits, sandbox.OptExtras, sandbox.OptAgent:
			return
		}
		key, id := optionKey(o), "sandbox."+string(o)
		p.Row(uiview.SetRow{Key: key, Id: id, Label: optionLabel(o), GreyW: u.availability(o, cell)})
		if o == sandbox.OptNetwork && u.alwaysForwardShown(f) {
			u.alwaysForwardRow(p, f)
		}
		return
	}
	switch o {
	case sandbox.OptEdits:
		u.editsRow(p, f)
	case sandbox.OptGit:
		ids := []string{"hidden", "read-only", "commit"}
		on := gitRank[f.Sb.Git]
		levels := []core.GitLevel{core.GitHidden, core.GitReadOnly, core.GitCommit}
		p.Row(uiview.SetRow{Key: "sandbox.git", Label: "Git", Help: GitRowHelp(f.Sb), Grey: grey, Caution: gitRank[f.Sb.Git] > gitRank[pre.Git], Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-git", []string{"Hidden", "Read-only", "Read and write"}, ids, on, grey != "", func(i int) {
				if levels[i] == core.GitCommit && f.Sb.Git != core.GitCommit && f.Sb.Type.Containers() {
					f.Confirm = gitCommitConfirm(f.Sb.Worktrees)
					return
				}
				f.Sb.Git = levels[i]
			})
		}})
	case sandbox.OptNetwork:
		u.networkRow(gtx, p, grey)
	case sandbox.OptLimits:
		if !f.Sb.Type.Containers() {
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
				Help: "Every agent and shell in " + space + " runs as root inside its own container, never on your Mac or in other containers. Installed packages stay inside that container.",
				Control: func(gtx layout.Context) layout.Dimensions {
					return u.switchOf(gtx, "checkbox:sandbox-sudo", f.Sb.AllowSudo, func(v bool) { f.Sb.AllowSudo = v })
				}})
		}
	case sandbox.OptDocker:
		on := 0
		if f.Sb.Docker == core.DockerSocket {
			on = 1
		}
		p.Row(uiview.SetRow{Key: "sandbox.docker", Label: "Docker inside", Grey: grey, Help: dockerHelp(f.Sb), Caution: on == 1, Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-docker", []string{"None", dockerChoice(f.Sb.Type)}, []string{"none", "socket"}, on, grey != "", func(i int) {
				switch {
				case i == 0:
					f.Sb.Docker = core.DockerNone
				case f.Sb.Type == core.SandboxVM && u.granted(f, core.GrantSocket, "vm"),
					f.Sb.Type != core.SandboxVM && u.granted(f, core.GrantSocket, "socket"):
					f.Sb.Docker = core.DockerSocket
				case f.Sb.Type == core.SandboxVM:
					f.Confirm = VMSocketConfirm()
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
				f.Confirm = worktreesConfirm(m, f.Sb.Git)
			})
		}})
	case sandbox.OptTools:
		u.agentsAskRow(p, f, grey)
	case sandbox.OptHome:
		modes := []core.HomeMode{core.HomeNone, core.HomeShared, core.HomeLive}
		on := map[core.HomeMode]int{core.HomeNone: 0, core.HomeShared: 1, core.HomeLive: 2}[f.Sb.Home]
		p.Row(uiview.SetRow{Key: "sandbox.home", Label: "Home config", Grey: grey, LineW: u.foldedLine("sandbox.home", u.homeHelp(f)), Control: func(gtx layout.Context) layout.Dimensions {
			return u.sbTrack(gtx, "sandbox-home", u.homeLabels(f), []string{"none", "shared", "live"}, on, grey != "", func(i int) { f.Sb.Home = modes[i] })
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
				cfg, known := u.macConfig(f)
				f.Confirm = skillsConfirm(cfg, known)
			})
		}})
		if f.Sb.Skills == core.SkillsWrite && grey == "" {
			u.skillLinksRow(gtx, p, f)
		}
	case sandbox.OptGPU:
		if grey != "" {
			p.Row(uiview.SetRow{Key: "sandbox.extras", Id: "sandbox.gpu", Label: "GPU", GreyW: u.availability(o, cell)})
			return
		}
		space := u.spaceWords(f)
		effect, sub, amber := u.gpuEffect(f.Sb)
		box := "Use the Docker engine's GPU"
		gives := "Every agent and shell in " + space + " can use the Docker engine's GPU devices, and nothing else."
		if f.Sb.Type == core.SandboxMac {
			box = "Use the GPU (Metal), for tests that draw"
			gives = "Every agent and shell in " + space + " can use your Mac's GPU via Metal, and nothing else."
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
		help := "WebKit for tests that render a web view; new terminals for tests and tools that open one."
		if len(on) > 0 {
			help = "Allows every agent in " + u.spaceWords(f) + " to use " + joinAnd(on) + ", beyond the Mac sandbox's default."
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
		u.sandboxListRow(gtx, p, o, effect, sub, grey, amber)
	}
}

func (u *SettingsView) editsRow(p *SpacePage, f *SandboxForm) {
	space, remEnvs, on := u.spaceWords(f), u.State().ReadyRemEnvNames(), 0
	help, grey := "", sandbox.AllowWhy(f.Sb)
	if f.Sb.Edits == core.EditsAllow {
		on, help = 1, sandbox.EditsAllowWords(space, f.Sb, remEnvs)
		if grey != "" {
			grey = sandbox.AllowPausedWords(f.Sb)
		}
	} else {
		help = sandbox.EditsAskWords(space, f.Sb, remEnvs)
		if sp, ok := u.State().Space(f.spaceID); ok && grey == "" && sp.AllowGiven != nil && sp.AllowGiven.Ended {
			help = sandbox.AllowLeftWords(*sp.AllowGiven, f.Sb.Type) + " " + help
		}
	}
	p.Row(uiview.SetRow{Key: spacesettings.EditsKey, Label: sandbox.OptEdits.Name(), Help: help + " " + sandbox.EditsAppliesWords, Grey: grey, Caution: on == 1 && grey == "", Control: func(gtx layout.Context) layout.Dimensions {
		return u.sbTrackOrPopUp(gtx, "sandbox-edits", []string{"Ask", "Allow"}, []string{"ask", "allow"}, []string{grey, grey}, []bool{false, true}, on, grey != "", func(i int) {
			f.Sb.Edits = []core.EditsMode{core.EditsAsk, core.EditsAllow}[i]
		})
	}})
}

var (
	sandboxPageParts = []struct {
		id, title string
		options   []sandbox.Option
	}{
		{"reaches", "What agents reach and do", []sandbox.Option{sandbox.OptGit, sandbox.OptNetwork, sandbox.OptEdits}},
		{"limits", "Limits", []sandbox.Option{sandbox.OptLimits}},
		{"inside", "Inside the sandbox", []sandbox.Option{sandbox.OptSudo, sandbox.OptDocker, sandbox.OptWorktrees, sandbox.OptTools, sandbox.OptGPU, sandbox.OptExtras}},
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
	case sandbox.OptEdits:
		return "sandbox.edits-and-commands"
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

func (u *SettingsView) sandboxListRow(gtx layout.Context, p *SpacePage, o sandbox.Option, effect, sub, grey string, amber bool) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	id := "sandbox-option:" + string(o)
	open := w.Toggle(gtx, id) && grey == ""
	keys := listRowKeys[o]
	btn := "Change…"
	if open {
		btn = "Done"
	}
	p.Row(uiview.SetRow{Key: keys[0], Keys: keys[1:], Id: "sandbox." + string(o), Label: listRowNames[o], Grey: grey, Help: sub, Caution: amber && grey == "",
		Control: u.valueWithButton("sandbox-effect:"+string(o), effect, id, btn, grey != "")})
	if !open {
		return
	}
	p.InGroup(func(gtx layout.Context) layout.Dimensions {
		switch o {
		case sandbox.OptCaches, sandbox.OptSetup:
			return u.inlineList(gtx, f, o)
		}
		return inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.inlineList(gtx, f, o) })(gtx)
	})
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
		return "Containers started inside can access everything in this VM, bypassing git and .bento rules, never your Mac."
	case sb.Docker == core.DockerSocket:
		return "Agents control your Docker engine, which can mount any folder on your Mac—equivalent to no sandbox for Docker actions."
	case sb.Type == core.SandboxVM:
		return "Docker isn't available inside; the VM's own Docker is available one option over and never reaches your Mac."
	}
	return "Docker isn't available inside the sandbox; compose stays on your Mac."
}

func (u *SettingsView) networkRow(gtx layout.Context, p *SpacePage, grey string) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	run := sandbox.NetworkRun(f.Sb.Type, f.Sb.Net())
	help := run.Line + remEnvNetworkWords(u.State(), p.Sp, f.Sb)
	hostHelp := sandbox.HostBoxHelp + remEnvHostWords(u.State(), p.Sp, f.Sb)
	parts := u.networkPartsOf(f, run, grey != "")
	p.Row(uiview.SetRow{Key: "sandbox.network", Label: "Network", Grey: grey, Caution: sandbox.NetworkWider(f.Sb), KeepLine: true,
		Control: parts.level,
		LineW: func(gtx layout.Context) layout.Dimensions {
			return u.networkLines(gtx, f, parts, help, hostHelp)
		}})
	if grey != "" {
		return
	}
	open := w.Toggle(gtx, "sandbox-option:network")
	what := "Nothing"
	if len(f.Sb.Except) > 0 {
		what = strings.TrimPrefix(addressesWords(f.Sb), "Let through: ")
	}
	btn := "Add…"
	switch {
	case open:
		btn = "Done"
	case len(f.Sb.Except) > 0:
		btn = "Change…"
	}
	row := uiview.SetRow{Key: "sandbox.except", Id: "sandbox.let-through", Label: "Let through", Indent: true,
		Control: u.valueWithButton("sandbox-network-through", what, "sandbox-option:network", btn, false)}
	var lines []string
	if idle := sandbox.IdleWildcards(f.Sb); len(idle) > 0 {
		lines = append(lines, strings.Join(idle, ", ")+": "+sandbox.WildcardIdleLine)
	}
	for _, h := range sandbox.IdleModelHosts(f.Sb) {
		lines = append(lines, h+": "+sandbox.ModelHostIdleLine)
	}
	if idle := sandbox.IdleMacPorts(f.Sb); len(idle) > 0 {
		lines = append(lines, strings.Join(idle, ", ")+": "+sandbox.MacPortIdleLine)
	}
	row.Help = strings.Join(lines, " ")
	p.Row(row)
	if open {
		p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.networkLists(gtx, f) })
	}
	if u.alwaysForwardShown(f) {
		u.alwaysForwardRow(p, f)
	}
}

func (u *SettingsView) alwaysForwardShown(f *SandboxForm) bool {
	if f.Sb.Type.Containers() && f.Sb.Network != core.NetHost {
		return true
	}
	sp, _ := u.State().Space(f.spaceID)
	return len(sp.AlwaysForward) > 0 || len(f.Sb.Ports) > 0
}

func (u *SettingsView) alwaysForwardRow(p *SpacePage, f *SandboxForm) {
	w := &u.Settings.Win.Sp
	sp, _ := u.State().Space(f.spaceID)
	file := ".bento/space.local.yml"
	if f.forProject {
		file = ".bento/space.yml"
	}
	control := func(gtx layout.Context) layout.Dimensions {
		adding := w.Toggle(gtx, "btn:forward-rule-adding")
		if f.addPort.Clicked(gtx) {
			if n, err := strconv.Atoi(strings.TrimSpace(f.portNum.Text())); err == nil && n > 0 && n <= 65535 && sp.ID != "" {
				u.Sink().Push(core.AddForwardRule{SpaceID: sp.ID, Port: n})
				f.portNum.SetText("")
				w.Open["btn:forward-rule-adding"] = false
			}
		}
		if len(f.portDrops) < len(f.Sb.Ports) {
			f.portDrops = make([]widget.Clickable, len(f.Sb.Ports)+4)
		}
		for i := range f.Sb.Ports {
			if f.portDrops[i].Clicked(gtx) {
				f.Sb.Ports = append(f.Sb.Ports[:i:i], f.Sb.Ports[i+1:]...)
				break
			}
		}
		var children []layout.FlexChild
		for _, port := range sp.AlwaysForward {
			n := strconv.Itoa(port)
			drop := w.Click("btn:forward-rule-remove:" + n)
			if drop.Clicked(gtx) {
				u.Sink().Push(core.RemoveForwardRule{SpaceID: sp.ID, Port: port})
			}
			name := ""
			if lp, ok := sp.ListsPort(port); ok {
				name = lp.Name
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.forwardRuleLine(gtx, "forward-rule:"+n, port, name, "", drop, "btn:forward-rule-remove:"+n)
			}), kit.Vspace(4))
		}
		for i, lp := range f.Sb.Ports {
			if slices.Contains(sp.AlwaysForward, lp.Port) {
				continue
			}
			n := strconv.Itoa(lp.Port)
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.forwardRuleLine(gtx, "port:"+n, lp.Port, lp.Name, "listed in "+file, &f.portDrops[i], "btn:port-remove:"+n)
			}), kit.Vspace(4))
		}
		if adding {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(90), gtx.Dp(90)
						return u.Field("field:port-number", "", &f.portNum, "3000", false)(gtx)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &f.addPort, "btn:port-add", "Add", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, w.Click("btn:forward-rule-adding"), "btn:forward-rule-cancel", "Cancel")
					}),
				)
			}))
		} else {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.rowButton(gtx, w.Click("btn:forward-rule-adding"), "btn:forward-rule-add", "Add…")
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	row := LookRow{ID: "sandbox.always-forward", Label: "Always forward", Indent: true, Control: control, Line: AlwaysForwardNote(sp.Name)}
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) }, "sandbox.ports", core.ForwardRulesKey)
}

func AlwaysForwardNote(space string) string {
	return "Automatically forwards listening ports from agent sandboxes in " + space +
		" to the same localhost port on this Mac. Only programs on this Mac can reach them."
}

func (u *SettingsView) forwardRuleLine(gtx layout.Context, id string, port int, name, kept string, drop *widget.Clickable, dropID string) layout.Dimensions {
	n := strconv.Itoa(port)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CautionBefore(gtx, id, func(gtx layout.Context) layout.Dimensions {
				return u.Area(id, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, n).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if name == "" {
								return layout.Dimensions{}
							}
							return u.Label(theme.FontUI, theme.TextSize, theme.Text, " · "+name).Layout(gtx)
						}),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, " → localhost:"+n).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if kept == "" {
								return layout.Dimensions{}
							}
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · "+kept).Layout(gtx)
						}),
					)
				})(gtx)
			})
		}),
		kit.Hspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, drop, dropID, "Remove") }),
	)
}

func addressesWords(sb core.Sandbox) string {
	var parts []string
	for _, e := range sb.Except {
		parts = append(parts, e.Address)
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

func (u *SettingsView) limitTotals(f *SandboxForm) (memMB, cpus int, name string) {
	if f.Sb.Type != core.SandboxVM {
		return u.engineTotals()
	}
	d := f.Sb.VM.WithDefaults()
	cpus = d.CPUs
	if cpus == core.VMCPUsMax {
		cpus = runtime.NumCPU()
	}
	return d.MemoryGB * 1024, cpus, "this space's VM"
}

func (u *SettingsView) limitsRows(p *SpacePage, f *SandboxForm) {
	totalMB, cpus, engine := u.limitTotals(f)
	l := &f.Sb.Limits
	memKey, cpusKey := "sandbox.limits.memory-mb", "sandbox.limits.cpus"
	if l.MemoryPct > 0 {
		memKey = "sandbox.limits.memory-percent"
	}
	if l.CPUsPct > 0 {
		cpusKey = "sandbox.limits.cpus-percent"
	}
	p.Row(uiview.SetRow{Key: memKey, Keys: []string{"sandbox.limits.memory-mb", "sandbox.limits.memory-percent"}, Id: "sandbox.limits.memory-mb", Label: "Memory",
		Help: memoryLine(*l, totalMB, engine),
		Control: func(gtx layout.Context) layout.Dimensions {
			return u.memoryControl(gtx, l, &f.memFocused, totalMB, engine)
		}})
	help := cpusLine(*l, cpus, engine)
	control := func(gtx layout.Context) layout.Dimensions { return u.cpusControl(gtx, l, cpus, engine) }
	var line layout.Widget
	if h, ok := cpuLimitRemEnv(u.State(), p.Sp, *l); ok {
		note := "On " + h.Name + " this limit isn't held yet: the machine doesn't let this account's programs limit CPU."
		line = func(gtx layout.Context) layout.Dimensions {
			c := u.Settings.Win.Sp.Click("btn:sandbox-cpus-fix-remenv")
			if c.Clicked(gtx) {
				u.Host.Sink().Push(core.OpenRemEnv{ID: h.ID})
			}
			dim := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, help)
			dim.MaxLines = 0
			amber := u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), note)
			amber.MaxLines = 0
			var rows []layout.FlexChild
			if help != "" {
				rows = append(rows, layout.Rigid(dim.Layout), kit.Vspace(4))
			}
			rows = append(rows,
				layout.Rigid(kit.LabelledBox("sandbox-cpus-remenv-note", amber.Layout)),
				kit.Vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.Host.SmallButton(gtx, c, "btn:sandbox-cpus-fix-remenv", "Fix on "+h.Name+"…", false)
				}))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}
	}
	p.Row(uiview.SetRow{Key: cpusKey, Keys: []string{"sandbox.limits.cpus", "sandbox.limits.cpus-percent"}, Id: "sandbox.limits.cpus", Label: "CPUs",
		Help: help, LineW: line, Control: control})
}

func memoryLine(l core.SandboxLimits, totalMB int, engine string) string {
	has := " of the " + gbWords(totalMB) + " " + kit.CmpOr(engine, "the engine") + " has"
	switch {
	case totalMB > 0 && l.MemoryPct == 0 && l.MemoryMB > totalMB:
		who := kit.CmpOr(engine, "the engine")
		return strings.ToUpper(who[:1]) + who[1:] + " has " + gbWords(totalMB) + ": each agent gets up to that limit before its container stops."
	case totalMB > 0 && l.MemoryPct > 0:
		return "Up to " + gbWords(totalMB*l.MemoryPct/100) + has + " per agent before its container stops."
	case totalMB > 0:
		return fmt.Sprintf("Up to %d%%", memMB(l, totalMB)*100/totalMB) + has + " per agent before its container stops."
	case l.MemoryPct > 0:
		return "Up to this share of the engine's memory per agent before its container stops."
	}
	return "Per agent; exceeding this stops the container."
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

func (u *SettingsView) memoryControl(gtx layout.Context, l *core.SandboxLimits, memFocused *bool, totalMB int, engine string) layout.Dimensions {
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
	ed := w.editor("limits-memory:value")
	ed.Filter = "0123456789."
	if focused := gtx.Focused(ed); focused != *memFocused {
		*memFocused = focused
		if focused {
			ed.SetCaret(ed.Len(), 0)
		}
	}
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			typedMemory(l, ed.Text(), inPct, totalMB)
		case widget.SubmitEvent:
			gtx.Execute(key.FocusCmd{})
		}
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
	if !gtx.Focused(ed) && ed.Text() != value {
		ed.SetText(value)
	}
	pctLine := "one value fits every Mac: " + kit.CmpOr(engine, "the engine") + " has " + gbWords(totalMB) + " here"
	if totalMB == 0 {
		pctLine = "a share needs the engine's size: start " + kit.CmpOr(engine, "your engine")
	}
	return flowOnLine(gtx, 8, 6,
		func(gtx layout.Context) layout.Dimensions {
			return u.stepperBox(gtx, w.Click("btn:limits-memory-less"), w.Click("btn:limits-memory-more"), "btn:limits-memory-less", "btn:limits-memory-more", kit.LabelledBox("limits-memory:is:"+value, u.stepperField("limits-memory:value", ed, value)))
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

func typedMemory(l *core.SandboxLimits, typed string, inPct bool, totalMB int) {
	v, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
	if err != nil || v <= 0 {
		return
	}
	if inPct {
		l.MemoryPct = min(100, max(pctStep, int(math.Round(v))))
		return
	}
	mb := max(memStepMB, int(math.Round(v*1024)))
	if totalMB > 0 {
		mb = min(mb, totalMB)
	}
	l.MemoryMB = mb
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
					return u.moreLink(gtx, c, "btn:runs-on-mac", uiview.SpaceTabName(uiview.SpaceTabScripts))
				},
			)
		}}
	return kit.LabelledBox("space-scripts", func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) })(gtx)
}

func remEnvNetworkWords(s *core.State, sp core.Space, sb core.Sandbox) string {
	parts := sb.NetNeedsParts()
	var held, refused, none, all []string
	for _, wt := range sp.Worktrees {
		h, ok := s.RemEnv(wt.RemEnv)
		if !ok || slices.Contains(all, h.Name) {
			continue
		}
		all = append(all, h.Name)
		switch {
		case parts && h.Revision < core.RemEnvNetPartsSince:
			refused = append(refused, h.Name)
		case h.Revision >= core.RemEnvNetworkSince:
			held = append(held, h.Name)
		default:
			none = append(none, h.Name)
		}
	}
	if len(all) == 0 || sb.Net() == core.NetHost {
		return ""
	}
	if !sb.NoNetworkOnRemEnv() {
		return " On " + strings.Join(all, " and ") + ", agents use Docker's own network rather than the machine's addresses."
	}
	out := ""
	if len(held) > 0 {
		p, _ := sb.NetParts()
		out += remEnvHeldWords(p.Normal(), held)
	}
	if len(refused) > 0 {
		on := strings.Join(refused, " and ")
		out += fmt.Sprintf(" On %s, agents don't start with this network: it requires bento's server %d there, an update in Settings › Remote Environments.", on, core.RemEnvNetPartsSince)
	}
	if len(none) > 0 {
		on := strings.Join(none, " and ")
		out += " On " + on + fmt.Sprintf(", agents run without network access (requires bento's server %d on %s; the model still responds).", core.RemEnvNetworkSince, on)
	}
	return out
}

func remEnvHeldWords(p core.NetParts, on []string) string {
	var reach []string
	switch p.Internet {
	case core.InternetEveryPort:
		reach = append(reach, "the internet")
	case core.InternetHTTPS:
		reach = append(reach, "HTTPS to the internet")
	}
	if p.Local {
		reach = append(reach, "the local network")
	}
	reach = append(reach, "Let through entries")
	where := strings.Join(on, " and ")
	out := " On " + where + ": " + core.AndList(reach) + " only, excluding " + remEnvOwnAddresses(on)
	if p.MacPorts {
		out += "; " + sandbox.MacPortsBox + " opens nothing there"
	}
	return out + "; programs that don't use a proxy reach nothing."
}

func remEnvOwnAddresses(on []string) string {
	if len(on) == 1 {
		return on[0] + "'s own addresses"
	}
	return "each machine's own addresses"
}

func remEnvHostWords(s *core.State, sp core.Space, sb core.Sandbox) string {
	var all []string
	for i := range sp.Worktrees {
		if h, ok := s.RemEnv(sp.Worktrees[i].RemEnv); ok && !slices.Contains(all, h.Name) {
			all = append(all, h.Name)
		}
	}
	if len(all) == 0 && sb.Net() == core.NetHost {
		for i := range s.Settings.RemEnvs {
			if h := &s.Settings.RemEnvs[i]; h.Setup.State == core.SetupDone {
				all = append(all, h.Name)
			}
		}
	}
	if len(all) == 0 {
		return ""
	}
	return " On " + strings.Join(all, " and ") + ", Docker's own network instead: the internet and whatever that network reaches, excluding " + remEnvOwnAddresses(all) + "."
}

func cpuLimitRemEnv(s *core.State, sp core.Space, l core.SandboxLimits) (core.RemEnv, bool) {
	if l.CPUs == 0 && l.CPUsPct == 0 {
		return core.RemEnv{}, false
	}
	for _, wt := range sp.Worktrees {
		if h, ok := s.RemEnv(wt.RemEnv); ok && !remenv.CPULimitHolds(h.Facts, h.Docker) {
			return h, true
		}
	}
	return core.RemEnv{}, false
}

func (u *SettingsView) skillLinksRow(gtx layout.Context, p *SpacePage, f *SandboxForm) {
	cfg, known := u.macConfig(f)
	if f.chooseLinks.Clicked(gtx) {
		f.Confirm = skillLinksConfirm(cfg, known)
	}
	links, chosen := u.State().Sandboxing.SkillLinksOf(f.spaceID)
	if f.takeLinks {
		links, chosen = f.skillLinks, true
	}
	help := SkillLinksWords(links, chosen, cfg.Home)
	if !chosen && !f.takeLinks && u.State().Sandboxing.SkillLinksFromAStart(f.spaceID) {
		help = "None out of the skills folders: the ones an earlier bento took at a start aren't kept. Choose them again."
	}
	p.Row(uiview.SetRow{Id: "sandbox.skill-links", Label: "Links", Indent: true, NoTag: true,
		Help: help, Caution: !chosen,
		Control: u.smallButton(&f.chooseLinks, "sandbox-skill-links", sandbox.SkillsChooseLabel)})
}

func SkillLinksWords(links []core.SkillLink, chosen bool, home string) string {
	switch {
	case !chosen:
		return "None out of the skills folders until you choose them: agents read only what is inside the skills folders."
	case len(links) == 0:
		return "None out of the skills folders. A link made later is left out."
	}
	var names []string
	for _, l := range links {
		names = append(names, tildeIn(home, l.Path)+" → "+tildeIn(home, l.To))
	}
	return "Read-only where they lead: " + strings.Join(names, "; ") + ". A link made later, or led elsewhere, is left out."
}

var netLevels = []core.NetInternet{core.InternetEveryPort, core.InternetHTTPS, core.InternetListed}

type networkParts struct {
	run    sandbox.NetRun
	asked  core.NetParts
	set    func(core.NetParts)
	grey   bool
	hostOn bool
	report sandbox.NetFilterReport
	fault  *core.NetFault
	works  bool
	level  layout.Widget
}

func (u *SettingsView) networkPartsOf(f *SandboxForm, run sandbox.NetRun, grey bool) networkParts {
	n := networkParts{run: run, asked: run.Asked.Normal(), grey: grey, hostOn: run.Parts.Host}
	if f.Sb.Type == core.SandboxMac && n.asked.Host {
		n.asked = run.Parts
	}
	n.set = func(p core.NetParts) { u.chooseNetwork(f, p.Mode()) }
	n.report = u.netFilter(f)
	n.fault = n.report.Fault
	if grey {
		n.fault = nil
	}
	n.works = n.fault == nil || !sandbox.NeedsNetFilter(f.Sb)
	var whys, labels, ids []string
	on := -1
	for i, l := range netLevels {
		labels = append(labels, sandbox.LevelName(l))
		ids = append(ids, string(l))
		if l == run.Parts.Internet {
			on = i
		}
		why := ""
		if n.fault != nil && l != core.InternetEveryPort {
			why = netLevelsOff
		}
		whys = append(whys, why)
	}
	n.level = func(gtx layout.Context) layout.Dimensions {
		return u.sbTrackOrPopUp(gtx, "sandbox-network", labels, ids, whys, nil, on, grey || n.hostOn, func(i int) {
			next := n.asked
			next.Internet = netLevels[i]
			n.set(next)
		})
	}
	return n
}

func (u *SettingsView) networkLines(gtx layout.Context, f *SandboxForm, n networkParts, help, hostHelp string) layout.Dimensions {
	run, asked, set, hostOn, fault := n.run, n.asked, n.set, n.hostOn, n.fault
	var children []layout.FlexChild
	if n.works {
		children = append(children, layout.Rigid(u.Area("setting-line:sandbox.network", u.NoteColour(help, theme.TextDim))))
	}
	if fault != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.netFaultInRow(gtx, f, n.report, n.works, run.Parts)
		}))
	}
	children = append(children, kit.Vspace(4))
	note := func(id, words string, caution bool) {
		ink := theme.TextDim
		if caution {
			ink = theme.Caution
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: netSwitchIn}.Layout(gtx, u.Area(id, u.NoteColour(words, ink)))
		}), kit.Vspace(2))
	}
	part := func(id, words string, on, greyed bool, flip func(bool)) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.netSwitch(gtx, "sandbox-network-box:"+id, words, on, n.grey || greyed, flip)
		}))
	}
	together := func(v bool) {
		next := asked
		next.MacPorts, next.Local = v, v
		if v {
			next.Internet = core.InternetEveryPort
		}
		set(next)
	}
	part("mac-ports", sandbox.MacPortsBox, run.Parts.MacPorts, hostOn, func(v bool) {
		if fault != nil {
			together(v)
			return
		}
		next := asked
		next.MacPorts = v
		set(next)
	})
	part("local-network", sandbox.LocalBox, run.Parts.Local, hostOn || run.LocalFixed != "", func(v bool) {
		if fault != nil {
			together(v)
			return
		}
		next := asked
		next.Local = v
		set(next)
	})
	if fault != nil && !hostOn {
		note("sandbox-network-together", "These two go together until the filter works.", false)
	}
	if run.LocalFixed != "" {
		note("sandbox-network-local-why", run.LocalFixed, true)
	}
	if run.HostBox {
		part("host", sandbox.HostBox, hostOn, false, func(v bool) {
			next := asked
			next.Host = v
			set(next)
		})
		note("sandbox-network-host-help", hostHelp, false)
	}
	if run.Warn != "" && !n.grey {
		children = append(children, kit.Vspace(4), layout.Rigid(u.Area("sandbox-network-warn", u.NoteColour(run.Warn, theme.Caution))))
	}
	if run.OlderBento && !n.grey {
		children = append(children, kit.Vspace(4), layout.Rigid(u.Area("sandbox-network-older", u.NoteColour(sandbox.OlderBentoLine, theme.TextDim))))
	}
	if run.Parts.Internet != core.InternetListed || hostOn {
		children = append(children, kit.Vspace(4), layout.Rigid(u.Area("sandbox-network-always", u.NoteColour(sandbox.AlwaysLine, theme.TextDim))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const netSwitchIn unit.Dp = 40

func (u *SettingsView) netSwitch(gtx layout.Context, id, words string, on, greyed bool, flip func(bool)) layout.Dimensions {
	state, ink := ":off", theme.Text
	if on {
		state = ":on"
	}
	sw := func(gtx layout.Context) layout.Dimensions { return u.switchOf(gtx, id, on, flip) }
	if greyed {
		ink = theme.TextFaint
		sw = u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return u.GreyedStop(gtx, id, func(gtx layout.Context) layout.Dimensions {
				return u.switchOf(gtx.Disabled(), id+":greyed", on, func(bool) {})
			})
		})
	}
	return kit.LabelledBox(id+state, func(gtx layout.Context) layout.Dimensions {
		return inMiddle(gtx, gtx.Dp(LookLine), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := sw(gtx)
					d.Size.X = max(d.Size.X, gtx.Dp(netSwitchIn))
					return d
				}),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, ink, words).Layout),
			)
		})
	})(gtx)
}

func (u *SettingsView) foldedLine(id, text string) layout.Widget {
	first, _, more := strings.Cut(text, ". ")
	if !more || len(text) < 200 {
		return u.Area("setting-line:"+id, u.NoteColour(text, theme.TextDim))
	}
	return func(gtx layout.Context) layout.Dimensions {
		btn := "btn:line-more:" + id
		open := u.Settings.Win.Sp.Toggle(gtx, btn)
		said, word := first+".", "More"
		if open {
			said, word = text, "Less"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("setting-line:"+id, u.NoteColour(said, theme.TextDim))),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkWith(gtx, u.Settings.Win.Sp.Click(btn), btn, word, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
			}),
		)
	}
}
