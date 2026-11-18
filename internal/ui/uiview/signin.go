package uiview

import (
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	SignInLabel       = "Sign In…"
	OpenAgainLabel    = "Open Again"
	CopyLinkLabel     = "Copy Link"
	CancelSignInLabel = "Cancel Sign-In"
	SignInTip         = "Opens the browser; the sign-in is kept in the Keychain as \"bento MCP\", never given to the agent."
	OpenAgainTip      = "The same sign-in page opens again in your browser: no new sign-in starts."
	CopyLinkTip       = "Paste it into another browser on this Mac: the sign-in comes back to bento on this Mac only."
	CancelSignInTip   = "The wait ends: nothing is kept."
)

type SignInLook uint8

const (
	SignInPill SignInLook = iota
	SignInSmall
	SignInLink
)

type SignInView struct {
	Url, Name      string
	Run            mcp.SignInRun
	Words, Detail  string
	Ink, DetailInk kit.Colour
	Loading        bool
	Main           string
	Busy           bool
	Waits          bool
	Link           string
	Where          string
	WhereInk       kit.Colour
	OpenFailed     bool
	ClockLine      string
}

func (v SignInView) Over() bool {
	return v.Run.Step != mcp.SignInNone && v.Run.Step != mcp.SignInDone
}

func (v SignInView) Narrow() SignInView {
	if v.Run.Step == mcp.SignInWaiting {
		v.Words, v.Detail, v.DetailInk = "Waiting for the browser", v.ClockLine, theme.TextDim
	}
	return v
}

func (v SignInView) Done() bool { return v.Run.Step == mcp.SignInDone }

type SignInControls struct {
	Copy, Cancel widget.Clickable
	Copied       time.Time
	shown        string
	swapped      time.Time
}

func (c *SignInControls) Note(now time.Time, label string) {
	if label != c.shown {
		if c.shown != "" {
			c.swapped = now
		}
		c.shown = label
	}
}

func (c *SignInControls) Deaf(now time.Time) bool {
	return !c.swapped.IsZero() && now.Sub(c.swapped) < NoticeSwapGuard
}
