package settingsview

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type googleFileOf struct {
	path               widget.Editor
	use, other, chosen widget.Clickable
	console            widget.Clickable
	refusedConsole     widget.Clickable
	from               mcp.GoogleClient
	dropTag            int
	dragOver           bool
}

func (f *ownAppFields) useGoogleClient(c mcp.GoogleClient) {
	f.id.SetText(c.ClientID)
	f.secret.SetText(c.Secret)
	f.newSecret = true
	f.file.from = c
}

func (u *SettingsView) googleFileCell(pre, host string, ask mcp.AppAsk, f *ownAppFields) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.McpSrc == nil {
			return layout.Dimensions{}
		}
		dropKey := "mcp-app-file:" + pre + host
		if p, ok := u.TakeFinderDrop(dropKey); ok {
			f.file.path.SetText(uiview.TildeUI(u.Home(), p))
			f.file.dragOver = false
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &f.file.dropTag, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok {
				f.file.dragOver = u.FinderOverField(dropKey, e.Kind != pointer.Leave && e.Kind != pointer.Cancel)
			}
		}
		g := u.McpSrc.MCPGoogleClients(f.file.path.Text())
		id := strings.TrimSpace(f.id.Text())
		if id == "" {
			id = ask.ClientID
		}
		mine, n := g.For(id)
		other, hasOther := g.Other(id)
		if f.file.use.Clicked(gtx) && n > 0 {
			f.useGoogleClient(mine)
		}
		if f.file.other.Clicked(gtx) && hasOther {
			f.useGoogleClient(other)
		}
		if f.file.chosen.Clicked(gtx) && g.Chosen.Err == "" && g.Chosen.ClientID != "" {
			f.useGoogleClient(g.Chosen)
		}
		if f.file.console.Clicked(gtx) {
			if pulls := u.Pulls(); pulls != nil {
				pulls.OpenURL(googleClientPage(id))
			}
		}
		u.WakeAt(gtx.Now.Add(time.Second))
		var children []layout.FlexChild
		line := func(lid, words string, ink kit.Colour, c *widget.Clickable, bid, label string) {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeNote, ink, words)
							l.MaxLines = 0
							return u.Area(lid, l.Layout)(gtx)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if c == nil {
								return layout.Dimensions{}
							}
							return u.SmallButton(gtx, c, bid, label, false)
						}),
					)
				})
			}))
		}
		switch {
		case n > 0:
			words := "Found " + shortFileName(mine.Name) + " in Downloads · " + "saved " + uiview.AgoWords(u.Now().Sub(mine.Mod))
			if n > 1 {
				words += " · the newest of " + strconv.Itoa(n)
			}
			line("mcp-app-file-found:"+pre+host, words, theme.Text, &f.file.use, "btn:mcp-app-file-use:"+pre+host, "Use It")
		case hasOther:
			line("mcp-app-file-other:"+pre+host, "Found "+shortFileName(other.Name)+" in Downloads: another client, "+ShortClientID(other.ClientID), theme.Text,
				&f.file.other, "btn:mcp-app-file-other:"+pre+host, "Use Its Client ID and Secret")
		}
		if c := g.Chosen; c.Path != "" {
			switch {
			case c.Err != "":
				line("mcp-app-file-bad:"+pre+host, shortFileName(c.Name)+": "+c.Err+".", SbRed(), nil, "", "")
			case c.ClientID != "":
				line("mcp-app-file-chosen:"+pre+host, shortFileName(c.Name)+" holds "+ShortClientID(c.ClientID), theme.Text, &f.file.chosen, "btn:mcp-app-file-chosen:"+pre+host, "Use It")
			}
		}
		hint := "~/Downloads/client_secret_….json, or drop it here"
		if f.file.dragOver {
			hint = "Let go to use this file"
		}
		field := u.PathFieldLabelled("field:mcp-app-file:"+pre+host, "", &f.file.path, hint,
			uiview.PathOpts{Kind: filepick.File, Title: "Google client's JSON (Clients › your client › Download JSON)", Button: "Use This File"})
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				m := op.Record(gtx.Ops)
				d := field(gtx)
				call := m.Stop()
				area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
				event.Op(gtx.Ops, &f.file.dropTag)
				call.Add(gtx.Ops)
				area.Pop()
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.dimLink(gtx, &f.file.console, "link:mcp-app-console:"+pre+host, "Open the Client in Google Cloud ↗")
				})
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func googleClientPage(id string) string {
	if strings.HasSuffix(id, mcp.GoogleClientSuffix) {
		return mcp.GoogleClientsPage + "/" + id
	}
	return mcp.GoogleClientsPage
}

func shortFileName(name string) string {
	if r := []rune(name); len(r) > 36 {
		return string(r[:24]) + "…" + string(r[len(r)-10:])
	}
	return name
}
