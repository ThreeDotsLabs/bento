package ui

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ownSignIn struct {
	open          bool
	name, scheme  widget.Editor
	pick          string
	kind          core.SecretSourceKind
	secret, value widget.Editor
}

var signInKinds = []struct {
	kind  core.SecretSourceKind
	words string
}{
	{core.SourceCommand, "a command on your Mac"},
	{core.SourceKeychain, "the Keychain"},
	{core.SourceEnv, "a variable"},
}

func toolSecrets(sb core.Sandbox) []core.Secret {
	var out []core.Secret
	for _, s := range sb.Secrets {
		if s.Delivery == core.DeliverTools {
			out = append(out, s)
		}
	}
	return out
}

func signInVariable(tool string) string {
	var b strings.Builder
	for _, r := range tool {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
		case r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.TrimLeft(b.String(), "_0123456789") + "_DOWNLOAD_TOKEN"
}

func (u *UI) ownSignInRows(gtx layout.Context, p *spacePage, o *ownSheet, addr string, status int, version string, urls map[tools.Platform]string, body []layout.Widget) ([]layout.Widget, string, []layout.Widget) {
	w := &u.settings.win.sp
	f := &p.d.sandbox
	si := &o.signIn
	host := hostOfURL(addr)
	body = append(body, u.area("own-needs-sign-in", u.says(host+" answered "+strconv.Itoa(status)+": this file needs a sign-in.", sbRed())))
	send := w.click("btn:own-send-header")
	if send.Clicked(gtx) && !si.open {
		si.open = true
		for _, e := range []*widget.Editor{&si.name, &si.scheme, &si.secret, &si.value} {
			e.SingleLine = true
		}
		si.name.SetText("Authorization")
		si.scheme.SetText("Bearer")
		si.secret.SetText(signInVariable(strings.TrimSpace(o.name.Text())))
		if have := toolSecrets(f.sb); len(have) > 0 {
			si.pick = have[0].Name
		} else {
			si.kind = core.SourceCommand
		}
	}
	nameRow := u.panelRow("name", "Name", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		return u.githubField(gtx, "field:own-name", &o.name, "the tool's name under tools:")
	})
	if !si.open {
		body = append(body, nameRow, u.panelRow("sign-in", "Sign-in", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "none yet · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, send, "btn:own-send-header", "Send a Header…")
				}),
			)
		}))
		return body, "", nil
	}
	for _, s := range toolSecrets(f.sb) {
		if w.click("btn:own-secret:" + s.Name).Clicked(gtx) {
			si.pick, si.kind = s.Name, ""
		}
	}
	for _, k := range signInKinds {
		if w.click("btn:own-secret-kind:" + string(k.kind)).Clicked(gtx) {
			si.pick, si.kind = "", k.kind
		}
	}
	approve := w.click("btn:own-secret-approve")
	value := strings.TrimSpace(si.value.Text())
	if approve.Clicked(gtx) && si.kind == core.SourceCommand && value != "" {
		f.grant(core.GrantCommand, value)
	}
	sec, why := u.signInSecret(f, si)
	tool := strings.TrimSpace(o.name.Text())
	if tool == "" {
		why = "Name the tool first."
	}
	download := w.click("btn:own-download-signed")
	if download.Clicked(gtx) && why == "" {
		var approved []string
		for _, src := range sec.Sources {
			if src.Kind == core.SourceCommand && u.granted(f, core.GrantCommand, src.Value) {
				approved = append(approved, src.Value)
			}
		}
		src := addr
		if pt, ok := tools.FindPattern(addr); ok {
			src = pt.Text
		}
		header := strings.TrimSpace(si.name.Text()) + ": " + strings.TrimSpace(si.scheme.Text())
		o.req = &OwnFilesRequest{Space: p.sp.ID, Name: tool, Version: version, URLs: urls,
			Own: core.OwnTool{Source: src, SignIn: sec.Name, Header: header}, Secret: &sec, Approved: approved}
		o.newSecret = nil
		if si.pick == "" {
			s := sec
			o.newSecret = &s
		}
		o.step = 2
		return body, "", nil
	}
	body = append(body, nameRow,
		u.panelRow("header", "Header", func(gtx layout.Context) layout.Dimensions {
			field := func(id string, ed *widget.Editor, hint string, dp int) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(dp)))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.githubField(gtx, id, ed, hint)
				})
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				field("field:own-header-name", &si.name, "Authorization", 180),
				hspace(8),
				field("field:own-header-scheme", &si.scheme, "Bearer (or none)", 120),
				hspace(8),
				layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, "‹secret›").Layout),
			)
		}),
		u.panelRow("secret", "The secret from", u.signInChoices(f, si)),
	)
	if si.pick == "" {
		hint := map[core.SecretSourceKind]string{
			core.SourceCommand:  "gcloud auth print-access-token",
			core.SourceKeychain: "the Keychain item bento keeps it in",
			core.SourceEnv:      "the variable on your Mac",
		}[si.kind]
		label := map[core.SecretSourceKind]string{core.SourceCommand: "Command", core.SourceKeychain: "Keychain item", core.SourceEnv: "Variable"}[si.kind]
		lines := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return u.githubField(gtx, "field:own-secret-value", &si.value, hint)
		}}
		if si.kind == core.SourceCommand && value != "" {
			lines = append(lines, func(gtx layout.Context) layout.Dimensions {
				if u.granted(f, core.GrantCommand, value) {
					return u.area("own-secret-approved", u.says("Approved on this Mac, for exactly this text.", sbGreen()))(gtx)
				}
				return u.link(gtx, approve, "btn:own-secret-approve", "Approve on this Mac")
			})
		}
		body = append(body, u.panelRow("secret-value", label, lines...),
			u.panelRow("secret-name", "Kept as", func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(300))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.githubField(gtx, "field:own-secret-name", &si.secret, signInVariable(tool))
			}, u.says("a secret of "+p.sp.Name+"'s, in Sandbox › Secrets, for bento's downloads only", theme.TextDim)))
	}
	body = append(body, u.panelRow("allows", "Allows", u.area("own-sign-in-allows", u.says(core.SignInAllows(sec, host, tool, p.sp.Name), theme.TextDim))))
	if why != "" {
		body = append(body, u.area("own-sign-in-why", u.says(why, sbAmber())))
	}
	return body, "", []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		if why != "" {
			return u.disabledButton(gtx, "btn:own-download-signed", "Download and Check", upperFirst(why))
		}
		return u.button(gtx, download, "btn:own-download-signed", "Download and Check", true)
	}}
}

func (u *UI) signInChoices(f *sandboxForm, si *ownSignIn) layout.Widget {
	w := &u.settings.win.sp
	return func(gtx layout.Context) layout.Dimensions {
		var chips []layout.FlexChild
		for _, s := range toolSecrets(f.sb) {
			id := "btn:own-secret:" + s.Name
			chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.chip(gtx, w.click(id), id, s.Name, si.pick == s.Name)
				})
			}))
		}
		for _, k := range signInKinds {
			id := "btn:own-secret-kind:" + string(k.kind)
			chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.chip(gtx, w.click(id), id, k.words, si.pick == "" && si.kind == k.kind)
				})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, chips...)
	}
}

func (u *UI) signInSecret(f *sandboxForm, si *ownSignIn) (core.Secret, string) {
	if strings.TrimSpace(si.name.Text()) == "" || strings.ContainsAny(si.name.Text(), ": ") {
		return core.Secret{}, "The header's name is one word, like Authorization or X-Api-Key."
	}
	if si.pick != "" {
		i := slices.IndexFunc(f.sb.Secrets, func(s core.Secret) bool { return s.Name == si.pick })
		if i < 0 {
			return core.Secret{}, si.pick + " isn't among " + "the space's secrets any more."
		}
		return f.sb.Secrets[i], ""
	}
	name, value := strings.TrimSpace(si.secret.Text()), strings.TrimSpace(si.value.Text())
	sec := core.Secret{Name: name, Delivery: core.DeliverTools, Sources: []core.SecretSource{{Kind: si.kind, Value: value}}}
	switch {
	case value == "":
		return sec, "Say where the value comes from."
	case !validName(name):
		return sec, "The secret's name is letters, digits and _."
	case slices.ContainsFunc(f.sb.Secrets, func(s core.Secret) bool { return s.Name == name }):
		return sec, name + " is a secret of the space's already: pick it, or name this one otherwise."
	case si.kind == core.SourceCommand && !u.granted(f, core.GrantCommand, value):
		return sec, "Approve the command on this Mac first: bento runs it as you, for exactly this text."
	}
	return sec, ""
}
