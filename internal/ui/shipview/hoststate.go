package shipview

import (
	"image/color"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const hostCheckingAfter = 100 * time.Millisecond

type HostStateView struct {
	useGitLab, tryAgain, notSupported, change widget.Clickable
	changeMenu                                menus.Menu
}

func unreadable(st forge.HostState) bool { return st.Host != "" && !st.Kind.Supported() }

func (u *ShipView) hostStateOf(wt core.ID) forge.HostState {
	if u.Pulls() == nil {
		return forge.HostState{}
	}
	return u.Pulls().HostState(wt)
}

func HostStateHead(st forge.HostState) string {
	switch st.Kind {
	case forge.KindGitHubEnterprise:
		return st.Host + " is GitHub Enterprise"
	case forge.KindOther:
		return st.Host + " isn't GitHub or GitLab"
	}
	return "bento can't tell what " + st.Host + " is"
}

func hostStateBody(st forge.HostState) string {
	switch st.Kind {
	case forge.KindGitHubEnterprise:
		return "bento doesn't support GitHub Enterprise yet. Git commits and pushes still work."
	case forge.KindOther:
		return "bento reads pull requests on GitHub and GitLab. Git commits and pushes still work."
	}
	if st.ProbeErr != "" {
		return "Couldn't reach " + st.Host + " to check whether it's GitLab or GitHub."
	}
	return ""
}

const hostKindNotice = "host-kind"

func (u *ShipView) setHostKind(host string, kind core.ForgeKind) {
	was := u.State().Settings.HostKinds[host]
	if was == kind {
		return
	}
	u.Sink().Push(core.SetHostKind{Host: host, Kind: kind})
	u.Sink().Push(core.AddNotice{Notice: core.Notice{Kind: hostKindNotice, Info: true, Title: uiview.HostKindSaid(host, kind),
		Until:   u.Now().Add(uiview.HostKindUndoFor),
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.SetHostKind{Host: host, Kind: was}}}}})
}

func (u *ShipView) useAsGitLab(host string) {
	u.setHostKind(host, core.ForgeGitLab)
	for _, in := range u.Pulls().GitLabSignIns() {
		if in.Host == host && in.Auth.LoggedIn {
			return
		}
	}
	u.OpenGitLabSignIn(host)
}

func (u *ShipView) detectAgain(host string) {
	if _, set := u.State().Settings.HostKinds[host]; set {
		u.setHostKind(host, core.ForgeUnknown)
	}
	u.Pulls().RetryHostProbe(host)
}

func (v *HostStateView) Layout(u *ShipView, gtx layout.Context, place string, st forge.HostState) layout.Dimensions {
	if u.hostFaces == nil {
		u.hostFaces = map[string]forge.HostState{}
	}
	face := st
	if st.Probing {
		at := st.ProbingSince.Add(hostCheckingAfter)
		if u.Now().Before(at) {
			u.WakeAt(at)
			was, ok := u.hostFaces[st.Host]
			if !ok {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}
			face = was
		} else {
			return u.Area("host-state-checking:"+place, func(gtx layout.Context) layout.Dimensions {
				return u.LoadingHint(gtx, "Checking "+st.Host+"…", kit.Load{What: "bento is asking " + st.Host + " what it is", Op: "load/host-kind", Since: st.ProbingSince})
			})(gtx)
		}
	} else {
		u.hostFaces[st.Host] = st
	}
	host := face.Host
	if v.useGitLab.Clicked(gtx) {
		u.useAsGitLab(host)
	}
	if v.tryAgain.Clicked(gtx) {
		u.Pulls().RetryHostProbe(host)
	}
	if v.notSupported.Clicked(gtx) {
		u.setHostKind(host, core.ForgeOther)
	}
	said := func(s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: theme.Pad}.Layout(gtx, u.SaidTerm("host-state-error:"+place, s, 0))
		})
	}
	sentence := func(id, s string, ink color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, s)
			l.MaxLines, l.Alignment, l.WrapPolicy = 0, text.Middle, text.WrapWords
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area(id+":"+place, l.Layout))
		})
	}
	errLine := ""
	if face.Kind == forge.KindUnknown {
		errLine = face.ProbeErr
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
			return u.Area("host-state:"+place, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, HostStateHead(face))
						l.MaxLines, l.Alignment = 0, text.Middle
						return u.Area("host-state-head:"+place, l.Layout)(gtx)
					}),
					sentence("host-state-body", hostStateBody(face), theme.TextDim),
					said(errLine),
					kit.Vspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.buttons(u, gtx, place, face) }),
				)
			})(gtx)
		})
	})
}

func (v *HostStateView) buttons(u *ShipView, gtx layout.Context, place string, st forge.HostState) layout.Dimensions {
	button := func(c *widget.Clickable, id, label string, primary bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, c, id+place, label, primary)
		}
	}
	var ws []layout.Widget
	switch st.Kind {
	case forge.KindGitHubEnterprise:
		ws = append(ws, func(gtx layout.Context) layout.Dimensions { return v.changeButton(u, gtx, place, st) })
	case forge.KindOther:
		ws = append(ws, button(&v.useGitLab, "btn:host-use-gitlab:", "Use as GitLab", false))
	default:
		unreached := st.ProbeErr != ""
		ws = append(ws,
			button(&v.useGitLab, "btn:host-use-gitlab:", "Use as GitLab", !unreached),
			button(&v.tryAgain, "btn:host-try-again:", "Try Again", unreached),
			button(&v.notSupported, "btn:host-not-supported:", "Not Supported", false),
		)
	}
	return uiview.FlowRowMiddle(gtx, theme.PadSmall, theme.PadSmall, ws...)
}

func (v *HostStateView) changeButton(u *ShipView, gtx layout.Context, place string, st forge.HostState) layout.Dimensions {
	v.changeMenu.Area.Activation = pointer.ButtonPrimary
	host := st.Host
	items := func() []menus.MenuItem {
		return []menus.MenuItem{
			{Id: "host-change-use-gitlab", Label: "Use as GitLab", Caution: true, Line: uiview.GitLabLets(host), Action: func() { u.useAsGitLab(host) }},
			{Id: "host-change-detect-again", Label: "Detect Again", Action: func() { u.detectAgain(host) }},
			menus.Separator(),
			{Id: "host-change-gitlab-settings", Label: "GitLab Settings…", Action: func() { u.OpenSettingsAt(uiview.PageGitLab) }},
		}
	}
	return v.changeMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox("host-change:"+place+":more", func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.change, "btn:host-change:"+place, "Change…", false)
		})(gtx)
	}, items)
}

func (u *ShipView) hostAccountOff() []menus.MenuItem {
	return []menus.MenuItem{{Id: "gitlab-settings", Label: "GitLab Settings…", Action: func() { u.OpenSettingsAt(uiview.PageGitLab) }}}
}
