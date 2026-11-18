package settingsview

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) defaultRow(id string, onDefault bool, def string, mono bool, from string, reset *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		dim := func(text string) layout.FlexChild {
			return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
		}
		value := func(text string) layout.FlexChild {
			if mono {
				return layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text).Layout)
			}
			return dim(text)
		}
		var children []layout.FlexChild
		state := "this-space"
		if onDefault {
			state = "default"
		}
		switch {
		case onDefault && from != "":
			children = append(children, dim("Default · from "+from))
		case onDefault:
			children = append(children, dim("Default · "), value(def))
		default:
			children = append(children, dim("This space · default is "), value(def), dim(" · "), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, reset, "link:reset-"+id+"-default", "Reset")
			}))
		}
		return u.Area("default-row:"+id+":"+state, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		})(gtx)
	}
}

func (u *SettingsView) inSandboxNote(f *AgentForm, command string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if f.sandbox == nil || !f.sandbox.On() {
			return layout.Dimensions{}
		}
		sb := *f.sandbox
		words, from := core.SandboxAgentCommand(sb, command)
		where := sb.Type.Name()
		if from == core.CommandFromSandboxing {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.Area("space-agent:sandbox-agent", u.NoteColour("In "+where+" it runs "+words+" instead: sandbox.agent in the space's file is over this Command.", uiview.SbAmber()))),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &f.useHere, "link:space-agent-use-here", "Run This Command There")
				}),
			)
		}
		command = strings.TrimSpace(command)
		if words == command || core.AgentKindOf(command) != core.AgentClaude {
			return layout.Dimensions{}
		}
		text := "In " + where + " it runs " + kit.CmpOr(words, "claude") + ": only claude is in the sandbox's image."
		return u.Area("space-agent:in-sandbox", u.NoteColour(text, theme.TextDim))(gtx)
	}
}
