package ui

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/secureinput"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) secureStatus(gtx layout.Context, words string) layout.Dimensions {
	if words == "" {
		return layout.Dimensions{}
	}
	tip := "Other apps on this Mac can't read your keys while bento is in front."
	if tab, ok := u.state.ActiveTab(); ok && tab.Active().PasswordPrompt {
		tip = core.SecureInputSentence(core.PromptProgram(tab.Active()))
		if u.NoSecureInput {
			tip = "This terminal is asking for a password."
		}
	}
	return u.TextTip(gtx, "status:secure", tip, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelBox(gtx, "status:secure", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.IconStatus)
					gtx.Constraints = layout.Exact(image.Pt(px, px))
					return kit.DrawIcon(gtx, u.Icons().Lock, theme.Accent)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, words)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		})
	})
}

func (u *UI) SetSecureInputSupported(on bool) { u.NoSecureInput = !on }

func (u *UI) SecureInputHere() bool { return !u.NoSecureInput }

func (u *UI) noSecureInputToTurnOff() core.Notice {
	switch holder := u.state.SecureInput.Holder; {
	case u.NoSecureInput:
		return core.Notice{Title: "No secure input here", Body: secureinput.Why, Info: true}
	case holder != "":
		return core.Notice{Title: "Secure input isn't bento's to turn off", Body: "It is on now, held by " + holder + ": it ends there.", Info: true}
	}
	return core.Notice{Title: "Secure input is off", Body: "bento isn't holding it now: there is nothing to turn off.", Info: true}
}
