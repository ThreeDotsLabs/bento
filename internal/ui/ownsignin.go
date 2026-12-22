package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const signInTermHeight unit.Dp = 380

func ownSignInHead(v core.SignInView) (title, lead string, points [][2]string) {
	if v.RemEnv != "" {
		return "Sign in to " + v.Program + " for " + v.RemEnv,
			v.Program + " signs in on this Mac, in a folder of its own, and this Mac's " + v.Program + " sign-in stays as it is. Once it finishes, the sign-in goes to " + v.RemEnv + ".", nil
	}
	if v.SignOut {
		return "Sign out of " + v.Program + " on this Mac",
			"Pick the sign-in to remove on " + v.Program + "'s screen below. Its tabs and the Concierge stop using it.", nil
	}
	return "Sign in to " + v.Program + " on this Mac",
		v.Program + " signs in on its own screen below and keeps the sign-in on this Mac. Its tabs, the Concierge and " +
			strings.ToLower(v.Program) + " in your terminal use it.", nil
}

func ownSignInBody(v core.SignInView, cancel, startAgain signInButton, do func(func(SignIns)) func()) (SignInBody, bool) {
	done := signInButton{ID: "btn:sign-in-done", Label: "Done", Chord: keymap.Spell("⌘↩"), Primary: true, Do: do(SignIns.CloseSignInSheet)}
	switch v.State {
	case core.SignInWaiting:
		return SignInBody{Term: true, Live: v.Running, Buttons: []signInButton{cancel}}, true
	case core.SignInDone:
		if v.SignOut {
			line := v.Program + " has no sign-in left on this Mac."
			if len(v.Connected) > 0 {
				line = "Still signed in: " + andList(v.Connected) + "."
			}
			return SignInBody{Term: true, Title: "Signed out", Mark: markOK, Line: line, Buttons: []signInButton{done}}, true
		}
		if v.RemEnv != "" {
			return SignInBody{Term: true, Title: v.Program + " is signed in for " + v.RemEnv, Mark: markOK,
				Line: "Signed in as " + andList(v.Connected) + ". " + v.Program + " agents on " + v.RemEnv + " can use OpenCode Zen and Go now.", Buttons: []signInButton{done}}, true
		}
		works := v.Program + " tabs and the Concierge can use it now."
		if v.Concierge {
			works = "The Concierge starts now."
		}
		another := signInButton{ID: "btn:sign-in-another", Label: "Sign In to Another Provider…", Left: true, Do: do(SignIns.RetrySignIn)}
		return SignInBody{Term: true, Title: v.Program + " is signed in on this Mac", Mark: markOK,
			Line: "Connected to " + andList(v.Connected) + ". " + works, Buttons: []signInButton{another, done}}, true
	case core.SignInStopped:
		title, line, _ := strings.Cut(v.Why, " · ")
		b := SignInBody{Term: true, Mark: markBad, Title: title, Line: sentenceOf(line), Buttons: []signInButton{cancel, startAgain}}
		if v.Ending == core.EndedError {
			b.Title, b.Line = v.Program+"'s login ended with an error", "Its last lines are below, as "+v.Program+" printed them."
			if v.SignOut {
				b.Title = v.Program + "'s logout ended with an error"
			}
		}
		return b, true
	}
	return SignInBody{}, false
}

func sentenceOf(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func (u *UI) signInTermView(b SignInBody) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(signInTermHeight))
		gtx.Constraints = layout.Exact(size)
		defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(6)).Push(gtx.Ops).Pop()
		t := u.shells(core.SignInTermID)
		if t == nil {
			return layout.Dimensions{Size: size}
		}
		u.Term.ModalPane = core.SignInTermID
		dims := u.Area("sign-in:terminal", func(gtx layout.Context) layout.Dimensions {
			return u.Term.Layout(&u.WindowView, gtx, core.Pane{ID: core.SignInTermID, Kind: core.PaneShell}, t)
		})(gtx)
		if !b.Live {
			paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
		}
		return dims
	}
}

func (u *UI) signInTermLive() bool {
	if !u.signInSheetOpen() || u.signIns == nil {
		return false
	}
	v, ok := u.signIns.SignInSheet()
	return ok && v.Terminal && v.Running
}
