package settingsview

import (
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type newSpaceAgentState struct {
	command   string
	line, why string
	face      string
	install   string
}

const (
	newSpacePickAgent       = "Pick the agent this space runs"
	newSpaceAgentMissing    = "Pick an agent this Mac has"
	newSpaceAgentLooking    = "Looking for agents on this Mac…"
	newSpaceInstallOrDocker = "Install an agent or use Docker"
	newSpaceInstallFirst    = "Install an agent first"
)

const BringsAgentHint = "bento downloads it"

func (u *SettingsView) newSpaceAgentStart(f *AgentForm, teamFile bool, sb core.SandboxType) newSpaceAgentState {
	s := u.State()
	pick := s.NewSpaceAgentNow()
	mine := s.AgentWordName(pick.Word)
	installed := func(command string) (bool, bool) {
		if sb.BringsAgent() {
			return true, true
		}
		word := agentWordOf(s, command)
		fd, known := s.FoundAgentOf(word)
		return fd.Installed(), known
	}
	if f.Cfg.CommandFrom == spaceconfig.LayerLocal {
		cmd := f.Cfg.Agent.Command
		return newSpaceAgentState{command: cmd, face: agentFace(s, cmd), line: "From " + spacefile.LocalName + ", your own file."}
	}
	if teamFile {
		team := strings.TrimSpace(f.Cfg.Project.Command)
		if team == "" {
			team = spaceconfig.DefaultCommand
		}
		teamName := s.AgentTypeName(s.AgentTypeOf(team))
		here, known := installed(team)
		switch {
		case here || !known:
			line := "From " + spacefile.SharedName + "."
			if w := agentWordOf(s, team); w != team {
				line = "From " + spacefile.SharedName + ": " + team + ", which runs " + teamName + "."
			}
			return newSpaceAgentState{command: team, face: agentFace(s, team), line: line}
		case pick.Known():
			if mineHere, _ := installed(pick.Word); mineHere {
				return newSpaceAgentState{command: pick.Word, face: mine,
					line: spacefile.SharedName + " says " + teamName + ", which isn't on this Mac. " + mine + " goes in " + spacefile.LocalName + ", your own file; the team's stays as it is."}
			}
		}
		word := agentWordOf(s, team)
		line := "From " + spacefile.SharedName + ". " + core.NotOnThisMacSentence + " Pick another agent."
		if core.AgentInstallLine(word) != "" {
			line = "From " + spacefile.SharedName + ". Pick another agent, or install " + teamName + "."
		}
		return newSpaceAgentState{command: team, face: teamName, line: line, why: newSpaceAgentMissing, install: offerInstall(word)}
	}
	switch pick.Why {
	case core.AgentPickLooking:
		return newSpaceAgentState{face: "Looking…", line: newSpaceAgentLooking, why: newSpaceAgentLooking}
	case core.AgentPickNone:
		var here []string
		for _, fd := range s.AgentsFound {
			if fd.Installed() {
				here = append(here, s.AgentWordName(fd.Word))
			}
		}
		line := "No agent on this Mac yet: install Claude Code or Codex. Your pick is also the " + core.NewSpaceAgentLabel + "."
		if sb.BringsAgent() && len(here) == 0 {
			line = "No agent on this Mac: " + sb.Name() + " runs the one you pick, downloaded by bento. Your pick is also the " + core.NewSpaceAgentLabel + "."
		}
		if len(here) > 0 {
			line = "This Mac has " + joinAnd(here) + ". Your pick is also the " + core.NewSpaceAgentLabel + "."
		}
		if len(here) == 0 && !sb.BringsAgent() && s.AgentsFoundKnown {
			first := string(core.BuiltInAgents[0])
			return newSpaceAgentState{command: first, face: s.AgentWordName(first), why: newSpaceAgentMissing, install: offerInstall(first)}
		}
		return newSpaceAgentState{face: "Pick an agent", line: line, why: newSpacePickAgent}
	}
	line := core.NewSpaceAgentLabel + ", from Settings › Accounts."
	if pick.Why == core.AgentPickLone {
		line = "The only agent on this Mac, the " + core.NewSpaceAgentLabel + " while nobody picks one."
	}
	if here, known := installed(pick.Word); known && !here {
		if offerInstall(pick.Word) != "" {
			line += " Pick another, or install it."
		} else {
			line += " " + core.NotOnThisMacSentence + " Pick another agent."
		}
		return newSpaceAgentState{command: pick.Word, face: mine, line: line, why: newSpaceAgentMissing, install: offerInstall(pick.Word)}
	}
	if missing := s.MissingAgents(); len(missing) > 0 && !sb.BringsAgent() {
		line += " " + strings.Join(missing, ", ") + ": " + core.NotOnThisMac + "."
	}
	return newSpaceAgentState{command: pick.Word, face: mine, line: line}
}

func agentWordOf(s *core.State, command string) string {
	for _, c := range s.AgentCandidates() {
		if c.Word == strings.TrimSpace(command) {
			return c.Word
		}
	}
	for _, word := range strings.Fields(command) {
		for _, t := range s.Settings.AgentTypes {
			if t.Command != "" && word == t.Command {
				return t.Command
			}
		}
	}
	return core.AgentKindOf(command).Name()
}

func agentFace(s *core.State, command string) string {
	for _, c := range s.AgentCandidates() {
		if c.Word == strings.TrimSpace(command) {
			return c.Name
		}
	}
	return command
}

func (u *SettingsView) followNewSpaceAgent(d SettingsDialog) newSpaceAgentState {
	dr, f, sb := d.Draft(), d.Agent(), d.Sandbox().Sb.Type
	st := u.newSpaceAgentStart(f, dr.teamFile, sb)
	if dr.agentPicked {
		cmd := strings.TrimSpace(f.Cmd.Text())
		st.command, st.face, st.why = cmd, agentFace(u.State(), cmd), ""
		st.install = ""
		word := agentWordOf(u.State(), cmd)
		if fd, known := u.State().FoundAgentOf(word); known && !fd.Installed() && !sb.BringsAgent() {
			st.why, st.install, st.line = newSpaceAgentMissing, offerInstall(word), ""
			if st.install == "" {
				st.line = core.NotOnThisMacSentence + " Pick another agent."
			}
		} else if dr.agentRan != "" {
			st.line = "The agent that last ran in this folder."
		}
		return u.withInstall(st)
	}
	key := f.root + "\x00" + st.command + "\x00" + st.why + "\x00" + string(sb)
	if dr.agentStart != key {
		dr.agentStart = key
		u.setDraftAgent(f, st.command)
	}
	return u.withInstall(st)
}

func offerInstall(word string) string {
	if core.AgentInstallLine(word) == "" {
		return ""
	}
	return word
}

func (u *SettingsView) withInstall(st newSpaceAgentState) newSpaceAgentState {
	s := u.State()
	if st.install == "" {
		word := agentWordOf(s, st.command)
		in, ok := s.AgentInstallOf(word)
		fd, _ := s.FoundAgentOf(word)
		if ok && in.End == core.AgentInstalled && fd.Installed() && st.why == "" {
			where := filepath.Dir(fd.Path)
			if home := u.Home(); home != "" {
				where = uiview.TildeUI(home, where)
			}
			name := s.AgentWordName(word)
			if v := versionWord(fd.Version); v != "" {
				name += " " + v
			}
			st.line = "Installed: " + name + " in " + where + ". Your pick is also the " + core.NewSpaceAgentLabel + "."
		}
		return st
	}
	name := s.AgentWordName(st.install)
	if in, ok := s.AgentInstallOf(st.install); ok && in.Running {
		st.face, st.why = core.InstallingAgent(name), core.InstallWaits(name)
		return st
	}
	if _, ok := u.dockerForAgent(); ok {
		st.why = newSpaceInstallOrDocker
	} else {
		st.why = newSpaceInstallFirst
	}
	return st
}

func (u *SettingsView) dockerForAgent() (why string, ok bool) {
	if u.Sandbox() == nil || !sandbox.OnThisOS(core.SandboxDocker) {
		return "", false
	}
	det, known := u.Sandbox().SandboxDetection()
	if !known || len(det.Engines) == 0 {
		return "", false
	}
	if selectable, status, _ := u.TypeState(core.SandboxDocker); !selectable {
		return status, true
	}
	if !u.SandboxTypeOffered(core.SandboxDocker, "") {
		return "Beta is off", true
	}
	return "", true
}

func (dr *NewSpaceDraft) pickAgent() { dr.agentPicked, dr.agentRan = true, "" }

func (dr *NewSpaceDraft) agentIsPicked() bool { return dr.agentPicked && dr.agentRan == "" }

func (dr *NewSpaceDraft) asksAgent() bool { return dr.more || dr.agentIsPicked() }

func (u *SettingsView) setDraftAgent(f *AgentForm, command string) {
	if command == "" {
		command = f.Cfg.Agent.Command
	}
	f.Cmd.SetText(command)
	f.Cmd.SetCaret(f.Cmd.Len(), f.Cmd.Len())
	if command != f.Cfg.Agent.Command {
		f.Shared.Value = false
	}
}

const agentInstallRoom = 73

func (u *SettingsView) draftAgentRow(d SettingsDialog, st newSpaceAgentState) (control, line layout.Widget) {
	dr := d.Draft()
	control = func(gtx layout.Context) layout.Dimensions {
		dr.agentMenu.Corner = lookFieldRadius
		dr.agentMenu.Area.Activation = pointer.ButtonPrimary
		dr.agentMenu.Area.AbsolutePosition = true
		dr.agentMenu.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return dr.agentMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("new-space-agent", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, theme.BorderLight, st.face)
			})(gtx)
		}, func() []menus.MenuItem { return u.draftAgentItems(d, st) })
	}
	ink := theme.TextDim
	if st.why != "" && st.why != newSpaceAgentLooking {
		ink = StateWaits()
	}
	text := u.Area("setting-line:new-space-agent", u.NoteColour(st.line, ink))
	line = func(gtx layout.Context) layout.Dimensions {
		if st.install == "" {
			return dr.agentRoom.layout(gtx, st.why == newSpaceAgentLooking, agentInstallRoom, text)
		}
		var kids []layout.FlexChild
		if st.line != "" {
			kids = append(kids, layout.Rigid(text), kit.Vspace(6))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.agentInstallBlock(gtx, d, st.install) }))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}
	return control, line
}

func (u *SettingsView) draftAgentItems(d SettingsDialog, st newSpaceAgentState) []menus.MenuItem {
	dr, f, s, sb := d.Draft(), d.Agent(), u.State(), d.Sandbox().Sb.Type
	var items []menus.MenuItem
	cmd := strings.TrimSpace(f.Cmd.Text())
	if st.command != "" && agentFace(s, st.command) == st.command {
		items = append(items, menus.MenuItem{Id: "new-space-agent:files", Label: st.command, Hint: "runs " + s.AgentTypeName(s.AgentTypeOf(st.command)), Radio: true, Ticked: cmd == st.command,
			Action: func() { dr.pickAgent(); u.setDraftAgent(f, st.command) }})
	}
	for _, c := range s.AgentCandidates() {
		fd, known := s.FoundAgentOf(c.Word)
		hint, off := "", false
		switch {
		case known && !fd.Installed() && sb.BringsAgent():
			hint = BringsAgentHint
		case known && !fd.Installed():
			hint, off = core.NotOnThisMac, core.AgentInstallLine(c.Word) == ""
		case strings.TrimSpace(fd.Version) != "":
			hint = strings.TrimSpace(versionWord(fd.Version))
		}
		if !c.BuiltIn && !off {
			hint = strings.TrimSpace(hint + " · your agent type")
		}
		items = append(items, menus.MenuItem{Id: "new-space-agent:" + c.Word, Label: c.Name, Hint: strings.TrimPrefix(hint, "· "), Radio: true, Disabled: off,
			Ticked: (st.why == "" || dr.agentPicked) && cmd == c.Word,
			Action: func() { dr.pickAgent(); u.setDraftAgent(f, c.Word) }})
	}
	return items
}

func (u *SettingsView) agentInstallBlock(gtx layout.Context, d SettingsDialog, word string) layout.Dimensions {
	dr, s := d.Draft(), u.State()
	u.NoteAgentInstallDrawn(word)
	name := s.AgentWordName(word)
	in, ran := s.AgentInstallOf(word)
	other, busy := s.AgentInstallRunning()
	if dr.installGo.Clicked(gtx) && !busy {
		u.Sink().Push(core.InstallAgent{Word: word, From: core.AgentInstallFromNewSpace})
	}
	if dr.installCheck.Clicked(gtx) {
		u.RefreshInstalledAgents()
	}
	dockerWhy, docker := u.dockerForAgent()
	if dr.useDocker.Clicked(gtx) && docker && dockerWhy == "" {
		dr.pickAgent()
		u.setDraftAgent(d.Agent(), word)
		u.pickDraftCard(d, core.SandboxDocker)
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.UseDockerForAgent++ })
	}
	note := func(id, text string, ink color.NRGBA) layout.FlexChild {
		return layout.Rigid(u.Area(id, u.NoteColour(text, ink)))
	}
	button := func(label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			if busy && other.Word != word {
				why := core.InstallWaits(s.AgentWordName(other.Word))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallDisabledButton(gtx, "btn:new-space-install", label, why)
					}),
					kit.Hspace(10),
					layout.Flexed(1, u.Area("new-space-install-waits", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, why).Layout)),
				)
			}
			return u.SmallButton(gtx, &dr.installGo, "btn:new-space-install", label, true)
		})
	}
	installLine := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return u.InstallLine(gtx, &dr.installCopy, "new-space-install-line", core.AgentInstallLine(word))
	})
	output := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.InstallOutput(gtx, &dr.installCopyOutput, "new-space-install-output", in.Output)
	})
	var kids []layout.FlexChild
	switch {
	case ran && in.Running:
		kids = append(kids, output)
	case ran && in.End == core.AgentInstallFailed:
		kids = append(kids, note("new-space-install-why", in.Why, theme.Danger), kit.Vspace(8), button("Try Again"))
		if docker {
			kids = append(kids, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.useDockerLine(gtx, dr, dockerWhy)
			}))
			docker = false
		}
		kids = append(kids, kit.Vspace(12), installLine)
		if strings.TrimSpace(in.Output) != "" {
			kids = append(kids, kit.Vspace(8), output)
		}
	case ran && in.End == core.AgentInstallNotFound:
		kids = append(kids, note("new-space-install-why", in.Why, uiview.SbAmber()), kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.SmallButton(gtx, &dr.installCheck, "btn:new-space-install-check", "Check Again", false)
			}))
	default:
		kids = append(kids, note("new-space-install-why", core.NotOnThisMacSentence+" Install runs:", theme.TextDim), kit.Vspace(4),
			installLine, kit.Vspace(6), button("Install "+name))
	}
	if docker && !(ran && in.Running) {
		kids = append(kids, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.useDockerLine(gtx, dr, dockerWhy)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (u *SettingsView) useDockerLine(gtx layout.Context, dr *NewSpaceDraft, why string) layout.Dimensions {
	button := u.smallButton(&dr.useDocker, "btn:new-space-use-docker", "Use Docker")
	if why != "" {
		button = func(gtx layout.Context) layout.Dimensions {
			return u.disabledRowButton(gtx, "btn:new-space-use-docker", "Use Docker")
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Or run it in Docker, where bento downloads it:").Layout),
				kit.Hspace(8),
				layout.Rigid(button),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4}.Layout(gtx, u.Area("new-space-use-docker:why", u.NoteColour(uiview.UpperFirst(why)+".", theme.TextDim)))
		}),
	)
}

func versionWord(v string) string {
	for _, w := range strings.Fields(v) {
		if w[0] >= '0' && w[0] <= '9' {
			return w
		}
	}
	return ""
}

func (u *SettingsView) firstSpaceAgent(d SettingsDialog) core.Command {
	s := u.State()
	if !d.Draft().asksAgent() || strings.TrimSpace(s.Settings.NewSpaceAgent) != "" {
		return nil
	}
	word := agentWordOf(s, d.Agent().Values().Command)
	if fd, _ := s.FoundAgentOf(word); !fd.Installed() && !d.Sandbox().Sb.Type.BringsAgent() {
		return nil
	}
	return core.SetNewSpaceAgent{Word: word}
}

func (u *SettingsView) noAgentAccount(f *AgentForm, why string) (control, line layout.Widget) {
	control = func(gtx layout.Context) layout.Dimensions {
		return u.Area("space-account", func(gtx layout.Context) layout.Dimensions {
			return u.lookField(gtx, theme.Border, func(gtx layout.Context) layout.Dimensions {
				def, _ := u.State().DefaultAccount(u.State().AgentTypeOf(f.Values().Command))
				gtx.Constraints.Min.X = u.TextWidth(gtx, theme.FontUI, theme.TextSize, uiview.DefaultAccount+" · "+def.Name) + gtx.Dp(8+14)
				return u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "—").Layout(gtx)
			})
		})(gtx)
	}
	line = u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, why).Layout
	return control, line
}
