package ui

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) serverFactsOf(space, worktree core.ID, x core.MCPServerUse) (mcp.ServerFacts, bool) {
	if u.mcpSrc == nil {
		return mcp.ServerFacts{}, false
	}
	f, ok := u.mcpSrc.MCPServerFacts(worktree, x.Name, x.Hash)
	if !ok {
		u.mcpSrc.ReadMCPServerFacts(space, worktree, x)
	}
	return f, ok
}

func (u *UI) serverWritten(worktree core.ID, x core.MCPServerUse, f mcp.ServerFacts, known bool) (string, time.Time, bool) {
	if !known || f.Committed {
		return "", time.Time{}, false
	}
	by, at := u.mcpWrittenBy(worktree)
	return by, at, by != ""
}

func mcpLocal(url string) bool {
	url = mcp.Shown(url)
	for _, h := range []string{"//localhost", "//127.0.0.1", "//[::1]"} {
		if strings.Contains(url, h) {
			return true
		}
	}
	return false
}

func (u *UI) serverFacts(gtx layout.Context, x core.MCPServerUse, worktree core.ID, signIn *widget.Clickable, prefix string, f mcp.ServerFacts, known bool) layout.Dimensions {
	wt, _ := u.state.Worktree(worktree)
	line := func(head string, body layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(80)
						return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, head).Layout(gtx)
					}),
					layout.Flexed(1, body),
				)
			})
		})
	}
	text := func(ink colour, s string) layout.Widget {
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, s)
		l.MaxLines = 3
		return l.Layout
	}
	from := func(gtx layout.Context) layout.Dimensions {
		by, at, written := u.serverWritten(worktree, x, f, known)
		switch {
		case !known:
			return text(theme.TextDim, "reading where it came from…")(gtx)
		case written:
			return text(sbAmber(), "Written by "+by+" "+ago(gtx.Now, at)+": not committed. A server an agent wrote never starts by itself.")(gtx)
		case !f.Committed:
			return text(sbAmber(), ".mcp.json, not committed: written in "+wt.DisplayName())(gtx)
		case f.Commit != "":
			return text(theme.Text, ".mcp.json, added in "+f.Commit+" by "+f.Author+", "+ago(gtx.Now, f.At))(gtx)
		}
		return text(theme.Text, ".mcp.json")(gtx)
	}
	talks := "runs beside the agent, as you: " + x.Command
	if x.URL != "" {
		talks = mcp.Shown(x.URL)
		if mcpLocal(x.URL) {
			talks += " · a service on your Mac"
		}
	}
	children := []layout.FlexChild{line("From", from)}
	if known && f.Allowed {
		children = append(children, line("Hint", text(theme.TextDim, "You allowed "+x.Name+" in plain Claude for this folder. Plain Claude keeps only a name, so it isn't your word on this definition.")))
	}
	children = append(children,
		line("Talks to", text(theme.Text, talks)),
		line("Sends", func(gtx layout.Context) layout.Dimensions {
			switch {
			case x.Sends != "":
				return text(theme.Text, x.Sends)(gtx)
			case x.URL == "":
				return text(theme.Text, "what its command reads: bento can't hold it")(gtx)
			case mcpLocal(x.URL):
				return text(theme.Text, "nothing bento keeps · the service signs you in itself")(gtx)
			}
			run := u.signInViewOf(x.URL, x.Name, gtx.Now)
			if c, ok := u.mcpCredential(x.URL); ok && c.Kind == mcp.KeptSignIn || run.done() {
				return text(theme.Text, "your sign-in to it, held by bento · signed in")(gtx)
			}
			ctl := u.signInControlsOf(prefix + ":" + x.URL)
			if signIn.Clicked(gtx) {
				u.signInPress(ctl, run, gtx.Now)
			}
			u.signInExtras(gtx, ctl, run)
			id := "btn:" + prefix + "-sign-in:" + x.Name
			if run.main == openAgainLabel {
				id = "btn:" + prefix + "-open-again:" + x.Name
			}
			head := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(text(theme.Text, "your sign-in to it, held by bento")),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.signInMain(gtx, signIn, ctl, id, run, signInLink)
					}),
				)
			}
			if !run.over() {
				return head(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(head),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.signInState(gtx, prefix+"-sign-in:"+x.Name+":status", run)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.signInLinks(gtx, ctl, prefix+"-", x.Name, run, false)
				}),
			)
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) agentNames(panes []core.ID) string {
	var out []string
	for _, id := range panes {
		_, wt, _, ok := u.state.Pane(id)
		if !ok {
			continue
		}
		out = append(out, cmpOr(u.paneAgentName(core.Pane{ID: id}), "agent")+" · "+wt.DisplayName())
	}
	return strings.Join(out, ", ")
}
