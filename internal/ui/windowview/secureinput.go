package windowview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	secureBadge      = 26
	secureBadgeInset = 10
	secureBadgeLock  = 14
	secureMarginLock = 8
)

type secureTag struct {
	badge, margin widget.Clickable
	open          bool
	turnOff       widget.Clickable
}

func (v *TermPane) TakeKeysPane() core.ID {
	id := v.keysPane
	v.keysPane = ""
	return id
}

func secureShown(st *core.State, pane core.Pane, focused, supported bool) (badge, margin bool) {
	if !focused {
		return false, false
	}
	if !supported {
		return false, pane.PasswordPrompt
	}
	held := st.SecureInput.Held
	return held, held && pane.PasswordPrompt
}

func (v *TermPane) secureMarks(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, snap term.Snapshot, size image.Point, inset int, focused bool) {
	if focused {
		v.keysPane = pane.ID
	}
	s := &st.secure
	badge, margin := secureShown(u.State(), pane, focused, !u.NoSecureInput)
	if !badge && !margin {
		s.open = false
		return
	}
	if s.badge.Clicked(gtx) || s.margin.Clicked(gtx) {
		s.open = !s.open
	}
	if s.turnOff.Clicked(gtx) {
		s.open = false
		u.Sink().Push(core.TurnOffSecureInput{})
	}
	if badge {
		side := gtx.Dp(secureBadge)
		at := image.Pt(size.X-gtx.Dp(secureBadgeInset)-side, gtx.Dp(secureBadgeInset))
		func() {
			defer op.Offset(at).Push(gtx.Ops).Pop()
			v.secureBadge(u, gtx, s, side)
			if s.open {
				v.securePopover(u, gtx, s, pane, image.Pt(side, side), kit.TipBelowEnd)
			}
		}()
	}
	if margin && snap.CursorRow >= 0 && snap.ScrollOffset == 0 {
		px := gtx.Dp(secureMarginLock)
		x := max((inset-px)/2, 0)
		y := inset + snap.CursorRow*v.CellH + (v.CellH-px)/2
		func() {
			defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
			gtx := gtx
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			u.NoTabStop(&s.margin)
			s.margin.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				kit.SemanticArea(gtx, "secure-margin:"+string(pane.ID))
				return kit.DrawIcon(gtx, u.Icons().Lock, lockInk(s.margin.Hovered() || s.open))
			})
			if s.open && !badge {
				v.securePopover(u, gtx, s, pane, image.Pt(px, px), kit.TipRight)
			}
		}()
	}
}

func (v *TermPane) secureBadge(u *WindowView, gtx layout.Context, s *secureTag, side int) {
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	u.NoTabStop(&s.badge)
	s.badge.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		r := image.Rectangle{Max: image.Pt(side, side)}
		kit.FillRoundRectAt(gtx, r, kit.OnFill(), kit.ControlCorner(gtx, side))
		cs := clip.Rect(r).Push(gtx.Ops)
		kit.SemanticArea(gtx, "secure-badge")
		cs.Pop()
		lock := gtx.Dp(secureBadgeLock)
		defer op.Offset(image.Pt((side-lock)/2, (side-lock)/2)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(lock, lock))
		kit.DrawIcon(gtx, u.Icons().Lock, lockInk(s.badge.Hovered() || s.open))
		return layout.Dimensions{Size: r.Max}
	})
}

func (v *TermPane) securePopover(u *WindowView, gtx layout.Context, s *secureTag, pane core.Pane, anchor image.Point, place kit.TooltipPlace) {
	words := core.SecureInputSentence(core.PromptProgram(pane))
	if u.NoSecureInput {
		words = core.PasswordAskedSentence(core.PromptProgram(pane))
	} else if !pane.PasswordPrompt {
		words = "Secure Keyboard Entry is on: other apps on this Mac can't read what you type in bento while it is in front."
	}
	held := u.State().SecureInput.Held
	u.TooltipBox(gtx, "secure-popover", anchor, place, 300, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, words)
				l.MaxLines = 8
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !held {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &s.turnOff, "secure-turn-off", "Turn Off", false)
				})
			}),
		)
	})
}

const (
	SecureHiddenWords = "Typing hidden from other apps"
	SecureEntryWords  = "Secure Keyboard Entry"
	SecureAskingWords = "Asking for a password"
)

func SecureWords(st *core.State, p core.Pane, supported bool) string {
	if !supported {
		if p.PasswordPrompt && st.SecureInput.KeysIn == p.ID {
			return SecureAskingWords
		}
		return ""
	}
	if !st.SecureInput.Held {
		return ""
	}
	switch {
	case p.PasswordPrompt && st.Settings.SecureKeyboardEntry:
		return SecureHiddenWords + " · " + SecureEntryWords
	case p.PasswordPrompt:
		return SecureHiddenWords
	case st.Settings.SecureKeyboardEntry:
		return SecureEntryWords
	}
	return ""
}

func lockInk(over bool) color.NRGBA {
	if over {
		return kit.InkOver(theme.Accent)
	}
	return theme.Accent
}
