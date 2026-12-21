package settingsview

import (
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type newSpaceAgentState struct {
	command   string
	line, why string
	face      string
}

const (
	newSpacePickAgent    = "Pick the agent this space runs"
	newSpaceAgentMissing = "Pick an agent this Mac has"
	newSpaceAgentLooking = "Looking for agents on this Mac…"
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
		install := core.AgentInstallLine(agentWordOf(s, team))
		line := "From " + spacefile.SharedName + ". Pick another agent"
		if install != "" {
			line += ", or install " + teamName + ": " + install
		}
		return newSpaceAgentState{command: team, face: teamName + " — " + core.NotOnThisMac, line: line + ".", why: newSpaceAgentMissing}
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
		return newSpaceAgentState{face: "Pick an agent", line: line, why: newSpacePickAgent}
	}
	line := core.NewSpaceAgentLabel + ", from Settings › Accounts."
	if pick.Why == core.AgentPickLone {
		line = "The only agent on this Mac, the " + core.NewSpaceAgentLabel + " while nobody picks one."
	}
	if here, known := installed(pick.Word); known && !here {
		line += " " + mine + " isn't on this Mac any more: pick another, or install it"
		if install := core.AgentInstallLine(pick.Word); install != "" {
			line += " (" + install + ")"
		}
		return newSpaceAgentState{command: pick.Word, face: mine + " — " + core.NotOnThisMac, line: line + ".", why: newSpaceAgentMissing}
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
		if fd, known := u.State().FoundAgentOf(agentWordOf(u.State(), cmd)); known && !fd.Installed() && !sb.BringsAgent() {
			st.face, st.why = st.face+" — "+core.NotOnThisMac, newSpaceAgentMissing
		}
		return st
	}
	key := f.root + "\x00" + st.command + "\x00" + st.why + "\x00" + string(sb)
	if dr.agentStart != key {
		dr.agentStart = key
		u.setDraftAgent(f, st.command)
	}
	return st
}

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

func (u *SettingsView) draftAgentRow(d SettingsDialog, st newSpaceAgentState) (control, line layout.Widget) {
	dr, f, s, sb := d.Draft(), d.Agent(), u.State(), d.Sandbox().Sb.Type
	control = func(gtx layout.Context) layout.Dimensions {
		dr.agentMenu.Corner = lookFieldRadius
		dr.agentMenu.Area.Activation = pointer.ButtonPrimary
		dr.agentMenu.Area.AbsolutePosition = true
		dr.agentMenu.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return dr.agentMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if st.why != "" {
				border = theme.Accent
			}
			return u.Area("new-space-agent", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, border, st.face)
			})(gtx)
		}, func() []menus.MenuItem {
			var items []menus.MenuItem
			cmd := strings.TrimSpace(f.Cmd.Text())
			if st.command != "" && agentFace(s, st.command) == st.command {
				items = append(items, menus.MenuItem{Id: "new-space-agent:files", Label: st.command, Hint: "runs " + s.AgentTypeName(s.AgentTypeOf(st.command)), Radio: true, Ticked: cmd == st.command,
					Action: func() { dr.agentPicked = true; u.setDraftAgent(f, st.command) }})
			}
			for _, c := range s.AgentCandidates() {
				fd, known := s.FoundAgentOf(c.Word)
				hint, off := "", false
				switch {
				case known && !fd.Installed() && sb.BringsAgent():
					hint = BringsAgentHint
				case known && !fd.Installed():
					hint, off = core.NotOnThisMac, true
				case strings.TrimSpace(fd.Version) != "":
					hint = strings.TrimSpace(versionWord(fd.Version))
				}
				if !c.BuiltIn && !off {
					hint = strings.TrimSpace(hint + " · your agent type")
				}
				items = append(items, menus.MenuItem{Id: "new-space-agent:" + c.Word, Label: c.Name, Hint: strings.TrimPrefix(hint, "· "), Radio: true, Disabled: off,
					Ticked: (st.why == "" || dr.agentPicked) && cmd == c.Word,
					Action: func() { dr.agentPicked = true; u.setDraftAgent(f, c.Word) }})
			}
			return items
		})
	}
	line = u.Area("setting-line:new-space-agent", u.NoteColour(st.line, theme.TextDim))
	return control, line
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
	if strings.TrimSpace(s.Settings.NewSpaceAgent) != "" {
		return nil
	}
	word := agentWordOf(s, d.Agent().Values().Command)
	if fd, _ := s.FoundAgentOf(word); !fd.Installed() && !d.Sandbox().Sb.Type.BringsAgent() {
		return nil
	}
	return core.SetNewSpaceAgent{Word: word}
}

func (u *SettingsView) noAgentAccount() (control, line layout.Widget) {
	control = func(gtx layout.Context) layout.Dimensions {
		return u.Area("space-account", func(gtx layout.Context) layout.Dimensions {
			return u.lookField(gtx, theme.Border, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(220)
				return u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "—").Layout(gtx)
			})
		})(gtx)
	}
	line = u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "The agent's accounts, once you pick it above.").Layout
	return control, line
}
