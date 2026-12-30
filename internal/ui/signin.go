package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SignInViewOf(url, name string, now time.Time) uiview.SignInView {
	var run mcp.SignInRun
	if u.McpSrc != nil {
		run = u.McpSrc.MCPSignIn(url)
	}
	name = kit.CmpOr(name, kit.CmpOr(run.Name, settingsview.HostOf(url)))
	v := uiview.SignInView{Url: url, Name: name, Run: run, Main: uiview.SignInLabel, Ink: theme.Text, DetailInk: theme.TextDim}
	switch run.Step {
	case mcp.SignInFinding:
		v.Words, v.Ink, v.Loading, v.Busy, v.Waits = "Finding "+name+"'s sign-in page…", theme.TextDim, true, true, true
		wait := core.StepWait{What: "bento is asking " + name + " for its sign-in page", Since: run.Started}
		if u.Usual != nil {
			wait.Typical = u.Usual.Typical(perf.ThisMac, mcp.SignInFindOp)
		}
		if said := core.WaitSaid(wait, now); said != "" {
			v.Words = said
			u.WakeAt(now.Add(time.Second - now.Sub(run.Started)%time.Second))
		} else if !run.Started.IsZero() {
			u.WakeAt(run.Started.Add(core.WaitShownAfter))
		}
	case mcp.SignInWaiting:
		opened := run.Opened
		if opened.IsZero() {
			opened = run.Started
		}
		v.Words, v.Loading, v.Waits, v.Link, v.Main = "Waiting for the browser · "+settingsview.Clock(now.Sub(opened)), true, true, run.Link, uiview.OpenAgainLabel
		v.Where, v.WhereInk = name+"'s sign-in page opened in "+kit.CmpOr(run.Browser, "your browser"), theme.TextDim
		if run.OpenErr != "" {
			v.Where, v.WhereInk, v.OpenFailed = run.OpenErr, uiview.SbAmber(), true
		}
		v.Detail, v.DetailInk = v.Where, v.WhereInk
		v.ClockLine = kit.CmpOr(run.Host, settingsview.HostOf(url)) + " · " + settingsview.Clock(now.Sub(opened))
		u.WakeAt(opened.Add(now.Sub(opened).Truncate(time.Second) + time.Second))
	case mcp.SignInFailed:
		v.Words, v.Ink = "The sign-in didn't finish: "+kit.LowerFirst(run.Err), settingsview.SbRed()
	case mcp.SignInTimedOut:
		v.Words, v.Ink = run.Err, uiview.SbAmber()
	case mcp.SignInCancelled:
		v.Words, v.Ink = run.Err, theme.TextDim
	}
	return v
}

func (u *UI) McpCredential(url string) (mcp.CredentialInfo, bool) {
	if u.McpSrc == nil {
		return mcp.CredentialInfo{}, false
	}
	return u.McpSrc.MCPCredential(url)
}

func (u *UI) SignInControlsOf(key string) *uiview.SignInControls {
	v := &u.Mcpv
	if v.SignIns == nil {
		v.SignIns = map[string]*uiview.SignInControls{}
	}
	c, ok := v.SignIns[key]
	if !ok {
		c = &uiview.SignInControls{}
		v.SignIns[key] = c
	}
	return c
}

func (u *UI) SignInPress(c *uiview.SignInControls, v uiview.SignInView, now time.Time) {
	if v.Busy || c.Deaf(now) || u.McpSrc == nil {
		return
	}
	u.McpSrc.SignInMCP(v.Url)
	u.WakeAt(now)
}

func (u *UI) SignInExtras(gtx layout.Context, c *uiview.SignInControls, v uiview.SignInView) {
	if c.Copy.Clicked(gtx) && v.Link != "" {
		u.pendingCopy, c.Copied = v.Link, gtx.Now
		u.WakeAt(gtx.Now)
	}
	if c.Cancel.Clicked(gtx) && u.McpSrc != nil && v.Waits {
		u.McpSrc.CancelMCPSignIn(v.Url)
		u.WakeAt(gtx.Now)
	}
}

func (u *UI) CopyLinkWords(c *uiview.SignInControls, now time.Time) string {
	if !c.Copied.IsZero() && now.Sub(c.Copied) < 2*time.Second {
		u.WakeAt(c.Copied.Add(2 * time.Second))
		return "Copied"
	}
	return uiview.CopyLinkLabel
}

func (u *UI) SignInState(gtx layout.Context, id string, v uiview.SignInView) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, v.Ink, v.Words)
		l.MaxLines = 2
		w := u.Area(id, l.Layout)
		if !v.Loading {
			return w(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.spinnerSmall(theme.TextDim)),
			kit.Hspace(6),
			layout.Flexed(1, w),
		)
	}
	if v.Detail == "" {
		return words(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(words),
		layout.Rigid(u.Area(id+":detail", u.NoteColour(v.Detail, v.DetailInk))),
	)
}

func (u *UI) SignInMain(gtx layout.Context, b *widget.Clickable, c *uiview.SignInControls, id string, v uiview.SignInView, look uiview.SignInLook) layout.Dimensions {
	c.Note(gtx.Now, v.Main)
	tip := uiview.SignInTip
	if v.Main == uiview.OpenAgainLabel {
		tip = uiview.OpenAgainTip
	}
	draw := func(gtx layout.Context) layout.Dimensions {
		switch look {
		case uiview.SignInPill:
			if v.Busy {
				return u.NowButtonBusy(gtx, b, id, v.Main)
			}
			return u.NowButton(gtx, b, id, v.Main)
		case uiview.SignInRow:
			if v.Busy {
				return u.busyFace(gtx, b, id, v.Main, false, kit.ButtonRegular)
			}
			return u.RowButton(gtx, b, id, v.Main)
		case uiview.SignInSmall:
			if v.Busy {
				return u.SmallBusyButton(gtx, b, id, v.Main)
			}
			return u.SmallButton(gtx, b, id, v.Main, false)
		}
		if v.Busy {
			return u.BusyLink(gtx, b, id, v.Main, true)
		}
		return u.LinkSized(gtx, b, id, v.Main, theme.TextSizeNote)
	}
	if v.Busy {
		return draw(gtx)
	}
	return u.Tipped(gtx, "tooltip:"+id, tip, draw)
}

func (u *UI) SignInLinks(gtx layout.Context, c *uiview.SignInControls, prefix, key string, v uiview.SignInView, sentence bool) layout.Dimensions {
	if !v.Waits {
		return layout.Dimensions{}
	}
	var parts []layout.FlexChild
	if sentence && v.Where != "" {
		words, ink := v.Where+". Not the browser you use for "+v.Name+"? Copy the link and paste it there, on this Mac.", theme.TextDim
		if v.OpenFailed {
			words, ink = v.Where, v.WhereInk
		}
		parts = append(parts, layout.Flexed(1, u.Area("btn:"+prefix+"sign-in-where:"+key, u.NoteColour(words, ink))), kit.Hspace(theme.Pad))
	}
	if v.Link != "" {
		id := "btn:" + prefix + "copy-link:" + key
		words := u.CopyLinkWords(c, gtx.Now)
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Tipped(gtx, "tooltip:"+id, uiview.CopyLinkTip, func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, &c.Copy, id, words)
			})
		}), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "  ·  ").Layout))
	}
	id := "btn:" + prefix + "cancel-sign-in:" + key
	parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tooltip:"+id, uiview.CancelSignInTip, func(gtx layout.Context) layout.Dimensions {
			return u.QuietLink(gtx, &c.Cancel, id, uiview.CancelSignInLabel)
		})
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
}
