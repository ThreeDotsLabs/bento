package settingsview

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ownAppFields struct {
	id, secret                                  widget.Editor
	seeded                                      string
	newSecret                                   bool
	port                                        int
	howOpen, howSet                             bool
	changing                                    bool
	copied                                      time.Time
	copyErr                                     time.Time
	how, newSec, copyBack, copyErrBack, usePort widget.Clickable
	change, keep, remove, cancel                widget.Clickable
	links                                       [6]widget.Clickable
	file                                        googleFileOf
}

func (u *SettingsView) ownAppOf(key string, ask mcp.AppAsk) *ownAppFields {
	v := &u.Mcpv
	if v.apps == nil {
		v.apps = map[string]*ownAppFields{}
	}
	f, ok := v.apps[key]
	if !ok {
		f = &ownAppFields{}
		f.id.SingleLine = true
		f.secret.SingleLine, f.secret.Mask = true, '•'
		v.apps[key] = f
	}
	if f.id.Text() == f.seeded && ask.ClientID != f.seeded {
		f.id.SetText(ask.ClientID)
		f.seeded = ask.ClientID
	}
	return f
}

func (u *SettingsView) forgetOwnApp(key string) { delete(u.Mcpv.apps, key) }

func (f *ownAppFields) app() mcp.App {
	if f == nil {
		return mcp.App{}
	}
	return mcp.App{ClientID: strings.TrimSpace(f.id.Text()), Secret: strings.TrimSpace(f.secret.Text()), Port: f.port}
}

func (f *ownAppFields) empty() bool {
	return strings.TrimSpace(f.id.Text()) == "" && f.secret.Len() == 0
}

func (u *SettingsView) appAsk(url string) mcp.AppAsk {
	if u.McpSrc == nil || url == "" {
		return mcp.AppAsk{}
	}
	return u.McpSrc.MCPSignInApp(url)
}

func (u *SettingsView) signInWithApp(c *uiview.SignInControls, run uiview.SignInView, url string, f *ownAppFields) {
	now := u.Now()
	if run.Busy || c.Deaf(now) || u.McpSrc == nil {
		return
	}
	if run.Waits {
		u.SignInPress(c, run, now)
		return
	}
	u.McpSrc.SignInMCPWith(url, f.app())
	u.WakeAt(now)
}

func ownAppSignInLabel(ask mcp.AppAsk) string {
	if ask.Google {
		return "Sign In with Google…"
	}
	return uiview.SignInLabel
}

func ownAppPort(ask mcp.AppAsk, f *ownAppFields) int {
	if f != nil && f.port != 0 {
		return f.port
	}
	return ask.Port
}

func ShortClientID(id string) string {
	if base, ok := strings.CutSuffix(id, mcp.GoogleClientSuffix); ok && len(base) > 15 {
		return base[:15] + "…" + strings.TrimPrefix(mcp.GoogleClientSuffix, ".")
	}
	if len(id) > 28 {
		return id[:24] + "…"
	}
	return id
}

func ownAppFromWords(ask mcp.AppAsk) string {
	var parts []string
	switch {
	case ask.Changed:
		parts = append(parts, "changed in bento, ~/.claude.json has another")
	case ask.From == mcp.AppFromConfig:
		parts = append(parts, "from ~/.claude.json")
	case ask.From == mcp.AppFromSandbox:
		parts = append(parts, "added by the agent in the sandbox")
	}
	if ask.Secret && ask.SecretFrom == mcp.AppFromSandbox {
		parts = append(parts, "secret seen by the agent")
	}
	return strings.Join(parts, " · ")
}

func (u *SettingsView) LineField(gtx layout.Context, ed *widget.Editor, id, hint string, mono, hintMono, bad bool) layout.Dimensions {
	u.TextField(ed, uiview.AreaPane)
	border := theme.BorderLight
	switch {
	case bad:
		border = SbRed()
	case gtx.Source.Focused(ed):
		border = theme.Accent
	}
	face := theme.FontUI
	if mono {
		face = theme.FontMono
	}
	return u.Area(id+":box", func(gtx layout.Context) layout.Dimensions {
		return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			if ed.Len() == 0 && hint != "" {
				g := gtx
				g.Constraints.Min = image.Point{}
				hface := theme.FontUI
				if hintMono {
					hface = theme.FontMono
				}
				l := u.Label(hface, theme.TextSizeNote, theme.TextFaint, hint)
				l.MaxLines, l.Truncator = 1, "…"
				u.Area(id+":hint", l.Layout)(g)
			}
			es := material.Editor(u.Th.Theme, ed, "")
			es.Font, es.TextSize, es.Color, es.SelectionColor = face, theme.TextSizeNote, theme.Text, theme.TextSelection
			return u.Area(id, es.Layout)(gtx)
		})
	})(gtx)
}

func (u *SettingsView) ownAppNote(id, text string, ink kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
		l.MaxLines = 0
		return layout.Inset{Top: 3}.Layout(gtx, u.Area(id, l.Layout))
	}
}

func (u *SettingsView) ownAppIDCell(pre, host string, ask mcp.AppAsk, f *ownAppFields) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		hint := "Paste it from where you made the app"
		if ask.Google {
			hint = "Paste it from Google Cloud › Clients"
		}
		bad := ask.Field == "id" && ask.Why != ""
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LineField(gtx, &f.id, "field:mcp-app-id:"+pre+host, hint, true, false, bad)
		})}
		if bad {
			children = append(children, layout.Rigid(u.ownAppNote("mcp-app-id-why:"+pre+host, ask.Why, SbRed())))
			children = append(children, u.refusedFileLine(pre, host, f)...)
		}
		switch {
		case ask.Changed:
			children = append(children, layout.Rigid(u.ownAppNote("mcp-app-id-from:"+pre+host, "Changed in bento: ~/.claude.json has another.", theme.TextDim)))
		case ask.From == mcp.AppFromConfig && strings.TrimSpace(f.id.Text()) == ask.ClientID:
			children = append(children, layout.Rigid(u.ownAppNote("mcp-app-id-from:"+pre+host, "From ~/.claude.json (claude mcp add).", theme.TextDim)))
		case ask.From == mcp.AppFromSandbox && strings.TrimSpace(f.id.Text()) == ask.ClientID:
			children = append(children, layout.Rigid(u.ownAppNote("mcp-app-id-from:"+pre+host, "Added by the agent in the sandbox.", theme.TextDim)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func ownAppSecretWords(ask mcp.AppAsk) (string, kit.Colour) {
	switch ask.SecretFrom {
	case mcp.AppFromSandbox:
		return "From the sandbox: the agent saw it", uiview.SbAmber()
	case mcp.AppFromConfig:
		return "From Claude Code (Keychain)", theme.Text
	}
	return "Kept in the Keychain", theme.Text
}

func (u *SettingsView) ownAppSecretCell(pre, host, who string, ask mcp.AppAsk, f *ownAppFields) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if f.newSec.Clicked(gtx) {
			f.newSecret = true
			gtx.Execute(key.FocusCmd{Tag: &f.secret})
		}
		bad := ask.Field == "secret" && ask.Why != ""
		if ask.Secret && !f.newSecret && !bad {
			words, ink := ownAppSecretWords(ask)
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Area("mcp-app-secret-from:"+pre+host, u.Label(theme.FontUI, theme.TextSizeNote, ink, words).Layout)),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.dimLink(gtx, &f.newSec, "btn:mcp-app-new-secret:"+pre+host, "Type a New One…")
					}),
				)
			})
		}
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LineField(gtx, &f.secret, "field:mcp-app-secret:"+pre+host, u.secretsKept("Kept in the Keychain, never given to "+who), false, false, bad)
		})}
		if bad {
			children = append(children, layout.Rigid(u.ownAppNote("mcp-app-secret-why:"+pre+host, ask.Why, SbRed())))
			children = append(children, u.refusedFileLine(pre, host, f)...)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) ownAppBackCell(pre, host string, ask mcp.AppAsk, f *ownAppFields) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		port := ownAppPort(ask, f)
		bad := ask.Field == "port" && ask.Why != "" && f.port == 0
		if f.copyBack.Clicked(gtx) && port != 0 {
			u.SetPendingCopy(mcp.RedirectURL(port))
			f.copied = gtx.Now
			u.WakeAt(gtx.Now)
		}
		if f.usePort.Clicked(gtx) && ask.Port != 0 {
			f.port = ask.Port + 1
		}
		if port == 0 {
			return u.ownAppNote("mcp-app-back:"+pre+host, "bento picks a port at the first sign-in and keeps it, so the address stays the same. A Desktop app client needs no address.", theme.TextDim)(gtx)
		}
		where := "Add it to your app's redirect addresses."
		if ask.Google {
			where = "Add it in Google Cloud › Clients › your client › Authorized redirect URIs."
		}
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					border := theme.BorderLight
					if bad {
						border = SbRed()
					}
					return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
						return u.Area("mcp-app-back:"+pre+host, u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, mcp.RedirectURL(port)).Layout)(gtx)
					})
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &f.copyBack, "btn:mcp-app-copy:"+pre+host, u.copiedWords(f.copied, gtx.Now), false)
				}),
			)
		})}
		if bad {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.ownAppNote("mcp-app-port-why:"+pre+host, ask.Why, SbRed())),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &f.usePort, "btn:mcp-app-port:"+pre+host, "Use Port "+strconv.Itoa(ask.Port+1), false)
						})
					}),
				)
			}))
		}
		children = append(children, layout.Rigid(u.ownAppNote("mcp-app-back-where:"+pre+host, where+"\nA Desktop app client needs no address.", theme.TextDim)))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) copiedWords(at, now time.Time) string {
	if !at.IsZero() && now.Sub(at) < 2*time.Second {
		u.WakeAt(at.Add(2 * time.Second))
		return "Copied"
	}
	return "Copy"
}

const gmailHost = "gmailmcp.googleapis.com"

const (
	googleLibrary  = "https://console.cloud.google.com/apis/library/"
	googleClients  = "https://console.cloud.google.com/auth/clients/create"
	googleAudience = "https://console.cloud.google.com/auth/audience"
)

type howStep []howPart

type howPart struct {
	words, link string
}

func ownAppSteps(host, name string, google bool) []howStep {
	if !google {
		return []howStep{
			{{words: "Make an OAuth app (a client) where you manage " + name + "'s account"}},
			{{words: "Add the address above to its redirect addresses"}},
			{{words: "Copy the Client ID and Secret here"}},
		}
	}
	api := howStep{{words: "Turn on " + host + " ›", link: googleLibrary + host}, {words: " in your project"}}
	if host == gmailHost {
		api = howStep{{words: "Turn on the Gmail MCP API ›", link: googleLibrary + gmailHost}, {words: " and "}, {words: "the Gmail API ›", link: googleLibrary + "gmail.googleapis.com"}, {words: " in your project"}}
	}
	return []howStep{
		api,
		{{words: "Clients › Create Client ›", link: googleClients}, {words: " Web application (or Desktop app)"}},
		{{words: "Web application: add the address above to Authorized redirect URIs"}},
		{{words: "Audience › Test users ›", link: googleAudience}, {words: " add the address you sign in with"}},
		{{words: "Copy the Client ID and Secret here. On \"Google hasn't verified this app\": Advanced › Go to ‹your app›"}},
	}
}

func (u *SettingsView) ownAppHow(pre, host, name string, ask mcp.AppAsk, f *ownAppFields) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		open := f.empty() && !ask.Secret
		if f.howSet {
			open = f.howOpen
		}
		if f.how.Clicked(gtx) {
			open, f.howOpen, f.howSet = !open, !open, true
		}
		title := "How to get them"
		if ask.Google {
			title += " (Google)"
		}
		mark := u.Icons().Collapsed
		if open {
			mark = u.Icons().Expanded
		}
		head := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, mark, theme.IconChevron, theme.TextDim)
				}),
				kit.Hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkWith(gtx, &f.how, "btn:mcp-app-how:"+pre+host, title, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
				}),
			)
		}
		if !open {
			return head(gtx)
		}
		steps := ownAppSteps(host, name, ask.Google)
		children := []layout.FlexChild{layout.Rigid(head)}
		n := 0
		for i, step := range steps {
			parts := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strconv.Itoa(i+1)+".  ").Layout)}
			for j, p := range step {
				switch {
				case p.link != "" && n < len(f.links):
					c, link, id := &f.links[n], p.link, "link:mcp-app-how:"+pre+host+":"+strconv.Itoa(n)
					n++
					if c.Clicked(gtx) {
						if pulls := u.Pulls(); pulls != nil {
							pulls.OpenURL(link)
						}
					}
					parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkWith(gtx, c, id, p.words, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
					}))
				case j == len(step)-1:
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, p.words)
					l.MaxLines = 0
					parts = append(parts, layout.Flexed(1, l.Layout))
				default:
					parts = append(parts, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, p.words).Layout))
				}
			}
			children = append(children, kit.Vspace(4), layout.Rigid(u.Area("mcp-app-how-step:"+pre+host+":"+strconv.Itoa(i+1), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
			})))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) OwnAppRows(url, name, who string, ask mcp.AppAsk, f *ownAppFields) []asksheet.Row {
	host := HostOf(url)
	rows := []asksheet.Row{
		{ID: "client-id", Kind: "Client ID", Field: u.ownAppIDCell("", host, ask, f)},
		{ID: "client-secret", Kind: "Client Secret", Field: u.ownAppSecretCell("", host, who, ask, f)},
		{ID: "way-back", Kind: "Redirect address", Field: u.ownAppBackCell("", host, ask, f)},
	}
	if ask.Google {
		rows = append(rows, asksheet.Row{ID: "client-file", Kind: "From a file", Field: u.googleFileCell("", host, ask, f)})
	}
	return append(rows, asksheet.Row{ID: "how", Field: u.ownAppHow("", host, name, ask, f)})
}

func (u *SettingsView) GoogleErrorRows(url string, ask mcp.AppAsk, f *ownAppFields) []asksheet.Row {
	host := HostOf(url)
	return []asksheet.Row{{ID: "google-errors", Field: func(gtx layout.Context) layout.Dimensions {
		port := ownAppPort(ask, f)
		if f.copyErrBack.Clicked(gtx) && port != 0 {
			u.SetPendingCopy(mcp.RedirectURL(port))
			f.copyErr = gtx.Now
			u.WakeAt(gtx.Now)
		}
		line := func(id, words string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, words)
				l.MaxLines = 0
				return layout.Inset{Top: 3}.Layout(gtx, u.Area(id, l.Layout))
			})
		}
		mismatch := "· redirect_uri_mismatch: add the address in Clients › your client › Authorized redirect URIs"
		children := []layout.FlexChild{layout.Rigid(u.Area("mcp-app-errors:"+host, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "Google shows an error?").Layout))}
		if port != 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "· redirect_uri_mismatch: add "+mcp.RedirectURL(port)+" to the client")
						l.MaxLines = 0
						return layout.Inset{Top: 3}.Layout(gtx, u.Area("mcp-app-error-mismatch:"+host, l.Layout))
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &f.copyErrBack, "btn:mcp-app-copy-back:"+host, u.copiedWords(f.copyErr, gtx.Now), false)
					}),
				)
			}))
		} else {
			children = append(children, line("mcp-app-error-mismatch:"+host, mismatch))
		}
		children = append(children,
			line("mcp-app-error-blocked:"+host, "· Access blocked: add your address in Audience › Test users"),
			line("mcp-app-error-client:"+host, invalidClientWords(f)),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}}}
}

func (u *SettingsView) ownAppFormRow(label string, w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(ownAppKindW)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
					return layout.Inset{Top: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout)
				}),
				layout.Flexed(1, w),
			)
		})
	})
}

const ownAppKindW unit.Dp = 112

func (u *SettingsView) OwnAppBlock(gtx layout.Context, pre, url, name string, ask mcp.AppAsk) layout.Dimensions {
	if !ask.Needed || u.McpSrc == nil {
		return layout.Dimensions{}
	}
	host := HostOf(url)
	f := u.ownAppOf(pre+url, ask)
	if f.change.Clicked(gtx) {
		f.changing = !f.changing
	}
	if f.cancel.Clicked(gtx) {
		u.forgetOwnApp(pre + url)
		return layout.Dimensions{}
	}
	if f.keep.Clicked(gtx) && strings.TrimSpace(f.id.Text()) != "" {
		u.McpSrc.KeepMCPApp(url, f.app())
		u.forgetOwnApp(pre + url)
		return layout.Dimensions{}
	}
	if f.remove.Clicked(gtx) {
		u.McpSrc.KeepMCPApp(url, mcp.App{})
		u.forgetOwnApp(pre + url)
		return layout.Dimensions{}
	}
	kind := "App"
	if ask.Google {
		kind = "Google app"
	}
	var children []layout.FlexChild
	if ask.ClientID != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			parts := []layout.FlexChild{
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, kind+" ").Layout),
				layout.Rigid(u.Area("mcp-app-line-id:"+pre+host, u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, ShortClientID(ask.ClientID)).Layout)),
			}
			if from := ownAppFromWords(ask); from != "" {
				parts = append(parts, layout.Rigid(u.Area("mcp-app-line-from:"+pre+host, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " "+from).Layout)))
			}
			if !f.changing {
				parts = append(parts, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.dimLink(gtx, &f.change, "btn:mcp-app-change:"+pre+host, "Change…")
					}))
			}
			return u.Area("mcp-app-line:"+pre+host, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
			})(gtx)
		}))
	}
	if words := ask.DirectWords(); words != "" {
		children = append(children, layout.Rigid(u.ownAppNote("mcp-app-direct:"+pre+host, words, theme.TextDim)))
	}
	if ask.ClientID == "" || f.changing {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
		children = append(children,
			u.ownAppFormRow("Client ID", u.ownAppIDCell(pre, host, ask, f)),
			u.ownAppFormRow("Client Secret", u.ownAppSecretCell(pre, host, "an agent", ask, f)),
			u.ownAppFormRow("Redirect address", u.ownAppBackCell(pre, host, ask, f)),
			kit.Vspace(6),
			layout.Rigid(u.ownAppHow(pre, host, name, ask, f)),
		)
		if ask.ClientID != "" {
			children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, &f.keep, "btn:mcp-app-keep:"+pre+host, "Keep")
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.dimLink(gtx, &f.remove, "btn:mcp-app-remove:"+pre+host, "Remove App")
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.dimLink(gtx, &f.cancel, "btn:mcp-app-cancel:"+pre+host, "Cancel")
					}),
				)
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) GoogleKeyLine(gtx layout.Context, key, pre, url string, c *widget.Clickable) layout.Dimensions {
	if !strings.HasPrefix(strings.TrimSpace(key), "ya29.") {
		return layout.Dimensions{}
	}
	host := HostOf(url)
	if c.Clicked(gtx) && u.McpSrc != nil {
		ask := u.appAsk(url)
		u.McpSrc.SignInMCPWith(url, u.ownAppOf(pre+url, ask).app())
		u.WakeAt(gtx.Now)
	}
	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.ownAppNote("mcp-app-google-key:"+pre+host, "This is a Google key: it lasts an hour. Sign In… keeps you signed in.", uiview.SbAmber())),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, c, "btn:mcp-app-key-sign-in:"+pre+host, uiview.SignInLabel, false)
			}),
		)
	})
}

func invalidClientWords(f *ownAppFields) string {
	if f == nil || f.file.from.Name == "" {
		return "· invalid_client: check the Client ID"
	}
	return "· invalid_client: the client in " + shortFileName(f.file.from.Name) + " (saved " + f.file.from.Mod.Format("Jan 2, 15:04") + ") was refused: open it in Google Cloud and download its JSON again"
}

func (u *SettingsView) refusedFileLine(pre, host string, f *ownAppFields) []layout.FlexChild {
	c := f.file.from
	if c.Name == "" {
		return nil
	}
	return []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if f.file.refusedConsole.Clicked(gtx) {
			if pulls := u.Pulls(); pulls != nil {
				pulls.OpenURL(googleClientPage(c.ClientID))
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.ownAppNote("mcp-app-file-refused:"+pre+host, "From "+shortFileName(c.Name)+", saved "+c.Mod.Format("Jan 2, 15:04")+".", SbRed())),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.dimLink(gtx, &f.file.refusedConsole, "link:mcp-app-console-refused:"+pre+host, "Open the Client in Google Cloud ↗")
				})
			}),
		)
	})}
}
