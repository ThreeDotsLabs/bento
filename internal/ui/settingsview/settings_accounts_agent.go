package settingsview

import (
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const newSpaceAgentHelp = "New spaces and the Concierge start on it."

type newSpaceAgentPick struct {
	menu  menus.Menu
	types widget.Clickable
}

func NewSpaceAgentFace(s *core.State) string {
	pick := s.NewSpaceAgentNow()
	switch {
	case pick.Known():
		return s.AgentWordName(pick.Word)
	case pick.Why == core.AgentPickLooking:
		return "Looking…"
	}
	return "Pick an agent"
}

func NewSpaceAgentMenu(s *core.State, ticked string, pick func(word string)) []menus.MenuItem {
	var items []menus.MenuItem
	for _, c := range s.AgentCandidates() {
		f, known := s.FoundAgentOf(c.Word)
		hint := ""
		switch {
		case known && !f.Installed():
			hint = core.NotOnThisMac
		case !c.BuiltIn:
			hint = "your agent type"
			if k := s.AgentWordKind(c.Word); k == core.AgentClaude || k == core.AgentCodex {
				hint += " · runs " + k.Display()
			}
		}
		items = append(items, menus.MenuItem{Id: "new-space-agent:" + c.Word, Label: c.Name, Hint: hint, Radio: true, Ticked: ticked == c.Word,
			Line: s.CodexDropsTools(c.Word), Caution: s.CodexDropsTools(c.Word) != "",
			Action: func() { pick(c.Word) }})
	}
	return items
}

func (u *SettingsView) newSpaceAgentRow(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc.agentPick
	if p.types.Clicked(gtx) {
		u.openAgentTypes()
	}
	st := u.State()
	pick := st.NewSpaceAgentNow()
	control := func(gtx layout.Context) layout.Dimensions {
		p.menu.Corner = lookFieldRadius
		p.menu.Area.Activation = pointer.ButtonPrimary
		p.menu.Area.AbsolutePosition = true
		p.menu.Width = 320
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return p.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if !pick.Known() && pick.Why != core.AgentPickLooking {
				border = theme.Accent
			}
			return u.Area("settings:new-space-agent", func(gtx layout.Context) layout.Dimensions {
				return u.widePopUpFace(gtx, border, NewSpaceAgentFace(st))
			})(gtx)
		}, func() []menus.MenuItem {
			return NewSpaceAgentMenu(st, pick.Word, func(word string) {
				if err := u.dispatchNow(core.SetNewSpaceAgent{Word: word}); err != nil {
					u.Settings.acc.err = err.Error()
				}
			})
		})
	}
	line := func(gtx layout.Context) layout.Dimensions {
		words := newSpaceAgentHelp
		if pick.Why == core.AgentPickLone {
			words += " Codex is " + core.LoneWords + "."
			words = strings.Replace(words, "Codex", st.AgentWordName(pick.Word), 1)
		}
		if missing := st.MissingAgents(); len(missing) > 0 {
			words += " " + strings.Join(missing, ", ") + ": " + core.NotOnThisMac + " ·"
		}
		drops := st.CodexDropsTools(pick.Word)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return flowMiddle(gtx, 6, 2,
					func(gtx layout.Context) layout.Dimensions {
						return u.Area("setting-line:new-space-agent", u.NoteColour(words, theme.TextDim))(gtx)
					},
					func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &p.types, "btn:new-space-agent-types", "Agent Types…")
					},
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if drops == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 2}.Layout(gtx, u.Area("setting-line:new-space-agent-tools", u.NoteColour(drops, theme.Caution)))
			}),
		)
	}
	return u.LookRowView(gtx, LookRow{ID: "new-space-agent", Label: core.NewSpaceAgentLabel, Control: control, LineW: line})
}
