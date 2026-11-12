package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	signInLabel       = "Sign In…"
	openAgainLabel    = "Open Again"
	copyLinkLabel     = "Copy Link"
	cancelSignInLabel = "Cancel Sign-In"
	signInTip         = "Opens the browser; the sign-in is kept in the Keychain as \"bento MCP\", never given to the agent."
	openAgainTip      = "The same sign-in page opens again in your browser: no new sign-in starts."
	copyLinkTip       = "Paste it into another browser on this Mac: the sign-in comes back to bento on this Mac only."
	cancelSignInTip   = "The wait ends: nothing is kept."
)

type signInLook uint8

const (
	signInPill signInLook = iota
	signInSmall
	signInLink
)

type signInView struct {
	url, name      string
	run            mcp.SignInRun
	words, detail  string
	ink, detailInk colour
	loading        bool
	main           string
	busy           bool
	waits          bool
	link           string
	where          string
	whereInk       colour
	openFailed     bool
	clockLine      string
}

func (v signInView) over() bool {
	return v.run.Step != mcp.SignInNone && v.run.Step != mcp.SignInDone
}

func (v signInView) narrow() signInView {
	if v.run.Step == mcp.SignInWaiting {
		v.words, v.detail, v.detailInk = "Waiting for the browser", v.clockLine, theme.TextDim
	}
	return v
}

func (v signInView) done() bool { return v.run.Step == mcp.SignInDone }

func (u *UI) signInViewOf(url, name string, now time.Time) signInView {
	var run mcp.SignInRun
	if u.mcpSrc != nil {
		run = u.mcpSrc.MCPSignIn(url)
	}
	name = cmpOr(name, cmpOr(run.Name, hostOf(url)))
	v := signInView{url: url, name: name, run: run, main: signInLabel, ink: theme.Text, detailInk: theme.TextDim}
	switch run.Step {
	case mcp.SignInFinding:
		v.words, v.ink, v.loading, v.busy, v.waits = "Finding "+name+"'s sign-in page…", theme.TextDim, true, true, true
	case mcp.SignInWaiting:
		opened := run.Opened
		if opened.IsZero() {
			opened = run.Started
		}
		v.words, v.loading, v.waits, v.link, v.main = "Waiting for the browser · "+clock(now.Sub(opened)), true, true, run.Link, openAgainLabel
		v.where, v.whereInk = name+"'s sign-in page opened in "+cmpOr(run.Browser, "your browser"), theme.TextDim
		if run.OpenErr != "" {
			v.where, v.whereInk, v.openFailed = run.OpenErr, sbAmber(), true
		}
		v.detail, v.detailInk = v.where, v.whereInk
		v.clockLine = cmpOr(run.Host, hostOf(url)) + " · " + clock(now.Sub(opened))
		u.wakeAt(opened.Add(now.Sub(opened).Truncate(time.Second) + time.Second))
	case mcp.SignInFailed:
		v.words, v.ink = "The sign-in didn't finish: "+lowerFirst(run.Err), sbRed()
	case mcp.SignInTimedOut:
		v.words, v.ink = run.Err, sbAmber()
	case mcp.SignInCancelled:
		v.words, v.ink = run.Err, theme.TextDim
	}
	return v
}

func (u *UI) mcpCredential(url string) (mcp.CredentialInfo, bool) {
	if u.mcpSrc == nil {
		return mcp.CredentialInfo{}, false
	}
	return u.mcpSrc.MCPCredential(url)
}

func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

type signInControls struct {
	copy, cancel widget.Clickable
	copied       time.Time
	shown        string
	swapped      time.Time
}

func (u *UI) signInControlsOf(key string) *signInControls {
	v := &u.mcpv
	if v.signIns == nil {
		v.signIns = map[string]*signInControls{}
	}
	c, ok := v.signIns[key]
	if !ok {
		c = &signInControls{}
		v.signIns[key] = c
	}
	return c
}

func (c *signInControls) note(now time.Time, label string) {
	if label != c.shown {
		if c.shown != "" {
			c.swapped = now
		}
		c.shown = label
	}
}

func (c *signInControls) deaf(now time.Time) bool {
	return !c.swapped.IsZero() && now.Sub(c.swapped) < noticeSwapGuard
}

func (u *UI) signInPress(c *signInControls, v signInView, now time.Time) {
	if v.busy || c.deaf(now) || u.mcpSrc == nil {
		return
	}
	u.mcpSrc.SignInMCP(v.url)
	u.wakeAt(now)
}

func (u *UI) signInExtras(gtx layout.Context, c *signInControls, v signInView) {
	if c.copy.Clicked(gtx) && v.link != "" {
		u.pendingCopy, c.copied = v.link, gtx.Now
		u.wakeAt(gtx.Now)
	}
	if c.cancel.Clicked(gtx) && u.mcpSrc != nil && v.waits {
		u.mcpSrc.CancelMCPSignIn(v.url)
		u.wakeAt(gtx.Now)
	}
}

func (u *UI) copyLinkWords(c *signInControls, now time.Time) string {
	if !c.copied.IsZero() && now.Sub(c.copied) < 2*time.Second {
		u.wakeAt(c.copied.Add(2 * time.Second))
		return "Copied"
	}
	return copyLinkLabel
}

func (u *UI) signInState(gtx layout.Context, id string, v signInView) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeNote, v.ink, v.words)
		l.MaxLines = 2
		w := u.area(id, l.Layout)
		if !v.loading {
			return w(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.spinnerSmall(theme.TextDim)),
			hspace(6),
			layout.Flexed(1, w),
		)
	}
	if v.detail == "" {
		return words(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(words),
		layout.Rigid(u.area(id+":detail", u.noteColour(v.detail, v.detailInk))),
	)
}

func (u *UI) signInMain(gtx layout.Context, b *widget.Clickable, c *signInControls, id string, v signInView, look signInLook) layout.Dimensions {
	c.note(gtx.Now, v.main)
	tip := signInTip
	if v.main == openAgainLabel {
		tip = openAgainTip
	}
	draw := func(gtx layout.Context) layout.Dimensions {
		switch look {
		case signInPill:
			if v.busy {
				return u.nowButtonBusy(gtx, b, id, v.main)
			}
			return u.nowButton(gtx, b, id, v.main)
		case signInSmall:
			if v.busy {
				return u.smallBusyButton(gtx, b, id, v.main)
			}
			return u.smallButton(gtx, b, id, v.main, false)
		}
		if v.busy {
			return u.busyLink(gtx, b, id, v.main, true)
		}
		return u.linkSized(gtx, b, id, v.main, theme.TextSizeNote)
	}
	if v.busy {
		return draw(gtx)
	}
	return u.tipped(gtx, "tooltip:"+id, tip, draw)
}

func (u *UI) signInLinks(gtx layout.Context, c *signInControls, prefix, key string, v signInView, sentence bool) layout.Dimensions {
	if !v.waits {
		return layout.Dimensions{}
	}
	var parts []layout.FlexChild
	if sentence && v.where != "" {
		words, ink := v.where+". Not the browser you use for "+v.name+"? Copy the link and paste it there, on this Mac.", theme.TextDim
		if v.openFailed {
			words, ink = v.where, v.whereInk
		}
		parts = append(parts, layout.Flexed(1, u.area("btn:"+prefix+"sign-in-where:"+key, u.noteColour(words, ink))), hspace(theme.Pad))
	}
	if v.link != "" {
		id := "btn:" + prefix + "copy-link:" + key
		words := u.copyLinkWords(c, gtx.Now)
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.tipped(gtx, "tooltip:"+id, copyLinkTip, func(gtx layout.Context) layout.Dimensions {
				return u.quietLink(gtx, &c.copy, id, words)
			})
		}), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "  ·  ").Layout))
	}
	id := "btn:" + prefix + "cancel-sign-in:" + key
	parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.tipped(gtx, "tooltip:"+id, cancelSignInTip, func(gtx layout.Context) layout.Dimensions {
			return u.quietLink(gtx, &c.cancel, id, cancelSignInLabel)
		})
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
}
