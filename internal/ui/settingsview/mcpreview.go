package settingsview

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) ServerFactsOf(space, worktree core.ID, x core.MCPServerUse) (mcp.ServerFacts, bool) {
	if u.McpSrc == nil {
		return mcp.ServerFacts{}, false
	}
	f, ok := u.McpSrc.MCPServerFacts(worktree, x.Name, x.Hash)
	if !ok {
		u.McpSrc.ReadMCPServerFacts(space, worktree, x)
	}
	return f, ok
}

func (u *SettingsView) ServerWritten(worktree core.ID, x core.MCPServerUse, f mcp.ServerFacts, known bool) (string, time.Time, bool) {
	if !known || f.Committed {
		return "", time.Time{}, false
	}
	by, at := u.mcpWrittenBy(worktree)
	return by, at, by != ""
}

func mcpLocal[S ~string](src S, url string) bool {
	return mcp.OnLocalhost(mcp.ShownAddress(mcp.Source(src), url))
}

func (u *SettingsView) ServerFacts(gtx layout.Context, x core.MCPServerUse, worktree core.ID, signIn *widget.Clickable, prefix string, f mcp.ServerFacts, known bool) layout.Dimensions {
	wt, _ := u.State().Worktree(worktree)
	line := func(head string, body layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(80)
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, head).Layout(gtx)
					}),
					layout.Flexed(1, body),
				)
			})
		})
	}
	text := func(ink kit.Colour, s string) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
		l.MaxLines = 3
		return l.Layout
	}
	file, above := mcpFileShown(u.Home(), x.File, wt.Path)
	from := func(gtx layout.Context) layout.Dimensions {
		by, at, written := u.ServerWritten(worktree, x, f, known)
		switch {
		case !known:
			return text(theme.TextDim, "reading where it came from…")(gtx)
		case written:
			return text(uiview.SbAmber(), "Written by "+by+" "+uiview.Ago(gtx.Now, at)+": not committed. A server an agent wrote never starts by itself.")(gtx)
		case above:
			return text(uiview.SbAmber(), file+": in no commit of the repository")(gtx)
		case !f.Committed:
			return text(uiview.SbAmber(), file+", not committed: written in "+wt.DisplayName())(gtx)
		case f.Commit != "":
			return text(theme.Text, file+", added in "+f.Commit+" by "+f.Author+", "+uiview.Ago(gtx.Now, f.At))(gtx)
		}
		return text(theme.Text, file)(gtx)
	}
	talks := "runs beside the agent, as you: " + x.Command
	if x.URL != "" {
		talks = mcp.ShownAddress(mcp.Source(x.Source), x.URL)
		if mcpLocal(x.Source, x.URL) {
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
			case x.URL == "":
				return text(theme.Text, uiview.JoinNonEmpty(" · ", x.Sends, "what its command reads: bento can't hold it"))(gtx)
			case x.Sends != "":
				return text(theme.Text, x.Sends)(gtx)
			case mcpLocal(x.Source, x.URL):
				return text(theme.Text, "nothing bento keeps · the service signs you in itself")(gtx)
			}
			run := u.SignInViewOf(x.URL, x.Name, gtx.Now)
			if c, ok := u.McpCredential(x.URL); ok && c.Kind == mcp.KeptSignIn || run.Done() {
				return text(theme.Text, "your sign-in to it, held by bento · signed in")(gtx)
			}
			ctl := u.SignInControlsOf(prefix + ":" + x.URL)
			if signIn.Clicked(gtx) {
				u.SignInPress(ctl, run, gtx.Now)
			}
			u.SignInExtras(gtx, ctl, run)
			id := "btn:" + prefix + "-sign-in:" + x.Name
			if run.Main == uiview.OpenAgainLabel {
				id = "btn:" + prefix + "-open-again:" + x.Name
			}
			head := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(text(theme.Text, "your sign-in to it, held by bento")),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SignInMain(gtx, signIn, ctl, id, run, uiview.SignInLink)
					}),
				)
			}
			if !run.Over() {
				return head(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(head),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SignInState(gtx, prefix+"-sign-in:"+x.Name+":status", run)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SignInLinks(gtx, ctl, prefix+"-", x.Name, run, false)
				}),
			)
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) agentNames(panes []core.ID) string {
	var out []string
	for _, id := range panes {
		_, wt, _, ok := u.State().Pane(id)
		if !ok {
			continue
		}
		out = append(out, kit.CmpOr(u.PaneAgentName(core.Pane{ID: id}), "agent")+" · "+wt.DisplayName())
	}
	return strings.Join(out, ", ")
}
