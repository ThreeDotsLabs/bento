package settingsview

import (
	"io"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const spaceAgentRowID = "agent.agent"

func SpaceAgentFace(s *core.State, command string) (string, bool) {
	command = strings.TrimSpace(command)
	word := agentWordOf(s, command)
	name := s.AgentWordName(word)
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return name, true
	}
	if !agentNamedIn(s, command) {
		return command, false
	}
	if programOf(fields[0]) == programOf(word) || command == word {
		return name, true
	}
	return name + ", through " + command, true
}

func agentNamedIn(s *core.State, command string) bool {
	if k := core.AgentKindOf(command); k != core.AgentClaude {
		return true
	}
	for _, w := range strings.Fields(command) {
		p := programOf(w)
		if core.BuiltInAgentWord(p) {
			return true
		}
		for _, t := range s.Settings.AgentTypes {
			if t.Command != "" && p == t.Command {
				return true
			}
		}
	}
	return false
}

func unknownProgramOf(command string) string {
	fields := strings.Fields(command)
	if i := slices.Index(fields, "--"); i >= 0 {
		for j := len(fields) - 1; j >= i; j-- {
			if fields[j] == "--" {
				fields = fields[j+1:]
				break
			}
		}
		for _, w := range fields {
			if !strings.HasPrefix(w, "-") {
				return programOf(w)
			}
		}
		return "this command"
	}
	for _, w := range fields {
		p := programOf(w)
		switch {
		case strings.HasPrefix(w, "-"), strings.Contains(w, "=") && !strings.Contains(w, "/"), prefixWords[p]:
			continue
		case wrapperWords[p]:
			return "this command"
		}
		return p
	}
	return "this command"
}

var (
	prefixWords  = map[string]bool{"env": true, "nice": true, "nohup": true, "time": true, "exec": true, "sudo": true, "caffeinate": true, "npx": true, "bunx": true, "pnpx": true, "uvx": true}
	wrapperWords = map[string]bool{"op": true, "doppler": true, "infisical": true, "aws-vault": true, "dotenvx": true, "direnv": true, "mise": true, "wt": true}
)

func programOf(word string) string {
	return filepath.Base(strings.Trim(word, `"'`))
}

func SpaceAgentItems(s *core.State, command string, sb core.SandboxType, pick func(word string), add func()) []menus.MenuItem {
	on := ""
	if agentNamedIn(s, command) {
		on = agentWordOf(s, command)
	}
	var builtIn, yours []menus.MenuItem
	for _, c := range s.AgentCandidates() {
		hint := ""
		if fd, known := s.FoundAgentOf(c.Word); known && !fd.Installed() {
			hint = core.NotOnThisMac
			if sb.BringsAgent() {
				hint = BringsAgentHint
			}
		} else if !c.BuiltIn {
			hint = "your agent type"
			if k := s.AgentWordKind(c.Word); k.BuiltIn() {
				hint += " · runs " + k.Display()
			}
		}
		it := menus.MenuItem{Id: "space-agent:" + c.Word, Label: c.Name, Hint: hint, Radio: true, Ticked: on == c.Word,
			Action: func() { pick(c.Word) }}
		if c.BuiltIn {
			builtIn = append(builtIn, it)
		} else {
			yours = append(yours, it)
		}
	}
	items := builtIn
	if len(yours) > 0 {
		items = append(append(items, menus.Separator()), yours...)
	}
	return append(items, menus.Separator(), menus.MenuItem{Id: "space-agent:add", Label: "Add an Agent…", Action: add})
}

func (u *SettingsView) pickSpaceAgent(d SettingsDialog, word string) {
	f, s := d.Agent(), u.State()
	if cmd := kit.CmpOr(f.Values().Command, spaceconfig.DefaultCommand); agentNamedIn(s, cmd) && agentWordOf(s, cmd) == word {
		return
	}
	f.Cmd.SetText(word)
	f.Cmd.SetCaret(f.Cmd.Len(), f.Cmd.Len())
	if name := f.AccountName(); name != "" {
		if _, ok := s.AccountNamed(f.SpaceID, s.AgentTypeOf(word), name); !ok {
			f.accountPick = ""
		}
	}
	if f.SpaceID == core.DraftSpaceID {
		d.Draft().agentPicked = true
	}
}

func (u *SettingsView) spaceAgentControl(d SettingsDialog, face string, unread bool) layout.Widget {
	f, s := d.Agent(), u.State()
	return func(gtx layout.Context) layout.Dimensions {
		if unread {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.Area("space-agent-pick", func(gtx layout.Context) layout.Dimensions {
				return u.lookField(gtx, theme.Border, func(gtx layout.Context) layout.Dimensions {
					return u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, face).Layout(gtx)
				})
			})(gtx)
		}
		f.agentMenu.Corner = lookFieldRadius
		f.agentMenu.Area.Activation = pointer.ButtonPrimary
		f.agentMenu.Area.AbsolutePosition = true
		f.agentMenu.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return f.agentMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("space-agent-pick", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, theme.BorderLight, face)
			})(gtx)
		}, func() []menus.MenuItem {
			return SpaceAgentItems(s, f.Values().Command, d.Sandbox().Sb.Type, func(word string) { u.pickSpaceAgent(d, word) }, func() {
				u.StackDialog(func() {
					u.OpenSettingsAt(uiview.PageAccounts)
					u.openAgentTypes()
				})
			})
		})
	}
}

func (u *SettingsView) spaceAgentLine(d SettingsDialog, sp core.Space, command string) layout.Widget {
	f, s := d.Agent(), u.State()
	command = strings.TrimSpace(command)
	word := agentWordOf(s, command)
	kind := s.AgentTypeOf(command)
	name := s.AgentWordName(word)
	return func(gtx layout.Context) layout.Dimensions {
		if f.agentAdd.Clicked(gtx) {
			u.StackDialog(func() {
				u.OpenSettingsAt(uiview.PageAccounts)
				u.openAgentTypes()
			})
		}
		install := core.AgentInstallLine(word)
		if f.agentCopy.Clicked(gtx) && install != "" {
			gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(install))})
		}
		if !agentNamedIn(s, command) {
			return flowMiddle(gtx, 6, 2,
				u.Area("setting-line:agent.agent", u.NoteColour("bento doesn't know "+unknownProgramOf(command)+": it starts it as "+s.AgentTypeName(kind)+", with Claude Code's flags.", theme.TextDim)),
				func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &f.agentAdd, "btn:space-agent-add-it", "Add It as an Agent…")
				},
			)
		}
		if fd, known := s.FoundAgentOf(word); known && !fd.Installed() && !d.Sandbox().Sb.Type.BringsAgent() {
			rows := []layout.FlexChild{layout.Rigid(u.Area("setting-line:agent.agent", u.NoteColour(name+" isn't on this Mac: "+sp.Name+"'s agent tabs won't start.", theme.Danger)))}
			if install != "" {
				rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Area("space-agent:install", u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, install).Layout)),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.QuietLink(gtx, &f.agentCopy, "btn:space-agent-copy-install", "Copy")
						}),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}
		if sp.Sandbox.On() && !uiview.SandboxAgentSupported(kind.Name(), sp.Sandbox.Type) {
			return u.Area("setting-line:agent.agent", u.NoteColour(uiview.NotInSandbox(s.AgentTypeName(kind), kind.Name(), sp.Sandbox.Type)+". "+sp.Name+"'s agent tabs won't start while it runs in "+sp.Sandbox.Type.Name()+". Pick No sandbox in Sandbox, or open "+s.AgentTypeName(kind)+" with "+u.Hint(keymap.NewTab)+" › Agent with…", theme.TextDim))(gtx)
		}
		return u.Area("setting-line:agent.agent", u.NoteColour("New tabs in "+sp.Name+" run it.", theme.TextDim))(gtx)
	}
}
