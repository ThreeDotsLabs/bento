package settingsview

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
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

const (
	reviewFactLabel  unit.Dp = 104
	reviewFactNarrow unit.Dp = 320
)

func (u *SettingsView) reviewFact(name string, value layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if gtx.Constraints.Max.X < gtx.Dp(reviewFactNarrow) {
				return stacked(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout, value)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(reviewFactLabel)
					return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, name).Layout(gtx)
				}),
				layout.Flexed(1, value),
			)
		})
	})
}

func (u *SettingsView) reviewText(ink kit.Colour, s string) layout.Widget {
	l := u.Label(theme.FontUI, theme.TextSize, ink, s)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l.Layout
}

func (u *SettingsView) reviewCode(s string) layout.Widget {
	l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, s)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l.Layout
}

func (u *SettingsView) reviewOver(value layout.Widget, line string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		first := value(gtx)
		st := op.Offset(image.Pt(0, first.Size.Y)).Push(gtx.Ops)
		under := u.NoteColour(line, theme.TextDim)(gtx)
		st.Pop()
		size := image.Pt(max(first.Size.X, under.Size.X), first.Size.Y+under.Size.Y)
		return layout.Dimensions{Size: size, Baseline: first.Baseline + under.Size.Y}
	}
}

func reviewBeside(gtx layout.Context, gap unit.Dp, a, b layout.Widget) layout.Dimensions {
	free := gtx
	free.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	da := a(free)
	ca := m.Stop()
	m = op.Record(gtx.Ops)
	db := b(free)
	cb := m.Stop()
	at := image.Pt(da.Size.X+gtx.Dp(gap), (da.Size.Y-da.Baseline)-(db.Size.Y-db.Baseline))
	size := image.Pt(at.X+db.Size.X, max(da.Size.Y, at.Y+db.Size.Y))
	if size.X > gtx.Constraints.Max.X {
		at = image.Pt(0, da.Size.Y)
		size = image.Pt(max(da.Size.X, db.Size.X), da.Size.Y+db.Size.Y)
	}
	ca.Add(gtx.Ops)
	st := op.Offset(at).Push(gtx.Ops)
	cb.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: size, Baseline: size.Y - (da.Size.Y - da.Baseline)}
}

func (u *SettingsView) ServerFacts(gtx layout.Context, x core.MCPServerUse, worktree core.ID, signIn *widget.Clickable, prefix string, f mcp.ServerFacts, known bool) layout.Dimensions {
	var children []layout.FlexChild
	if x.URL != "" {
		address := u.reviewCode(mcp.ShownAddress(mcp.Source(x.Source), x.URL))
		if mcpLocal(x.Source, x.URL) {
			address = u.reviewOver(address, "A service on your Mac.")
		}
		children = append(children, u.reviewFact("Connects to", address))
	} else {
		children = append(children, u.reviewFact("Runs", u.reviewOver(u.reviewCode(x.Command), "Beside the agent, as you.")))
	}
	children = append(children, u.reviewFact("Sends", func(gtx layout.Context) layout.Dimensions {
		return u.reviewSends(gtx, x, signIn, prefix)
	}))
	if who := u.reviewWriter(gtx, x, worktree, f, known); who != nil {
		children = append(children, u.reviewFact("Written by", who))
	}
	if known && f.Allowed {
		children = append(children, kit.Vspace(4), layout.Rigid(u.NoteColour("You allowed "+x.Name+" in plain Claude in this folder. Claude keeps only the name, so bento asks about this definition.", theme.TextDim)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) reviewWriter(gtx layout.Context, x core.MCPServerUse, worktree core.ID, f mcp.ServerFacts, known bool) layout.Widget {
	wt, _ := u.State().Worktree(worktree)
	_, above := mcpFileShown(u.Home(), x.File, wt.Path)
	by, at, written := u.ServerWritten(worktree, x, f, known)
	switch {
	case !known:
		return u.reviewText(theme.TextDim, "Reading its file…")
	case written:
		return u.reviewOver(u.reviewText(uiview.SbAmber(), by+", "+uiview.Ago(gtx.Now, at)+", not committed"), "What an agent wrote is never for the whole space.")
	case above:
		return u.reviewText(uiview.SbAmber(), "Not known: its file is in no commit of the repository")
	case !f.Committed:
		return u.reviewText(uiview.SbAmber(), "Not known: it isn't committed in "+wt.DisplayName())
	case f.Commit == "":
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return reviewBeside(gtx, 4, u.reviewText(theme.Text, uiview.JoinNonEmpty(", ", f.Author, uiview.Ago(gtx.Now, f.At), "in")), u.reviewCode(f.Commit))
	}
}

func (u *SettingsView) reviewSends(gtx layout.Context, x core.MCPServerUse, signIn *widget.Clickable, prefix string) layout.Dimensions {
	switch {
	case x.URL == "" && x.Sends == "":
		return u.reviewText(theme.Text, "Whatever its command reads, which bento can't hold")(gtx)
	case x.URL == "":
		return u.reviewOver(u.reviewVariables(x.Sends), "And whatever its command reads, which bento can't hold.")(gtx)
	case x.Sends != "":
		return u.reviewVariables(x.Sends)(gtx)
	case mcpLocal(x.Source, x.URL):
		return u.reviewText(theme.Text, "Nothing from bento. The service signs you in itself.")(gtx)
	}
	run := u.SignInViewOf(x.URL, x.Name, gtx.Now)
	if c, ok := u.McpCredential(x.URL); ok && c.Kind == mcp.KeptSignIn || run.Done() {
		return u.reviewText(theme.Text, x.Name+"'s sign-in, held by bento. You are signed in.")(gtx)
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
		return reviewBeside(gtx, theme.Pad, u.reviewText(theme.Text, x.Name+"'s sign-in, held by bento"), func(gtx layout.Context) layout.Dimensions {
			return u.SignInMain(gtx, signIn, ctl, id, run, uiview.SignInLink)
		})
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
}

func (u *SettingsView) reviewVariables(sends string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var lines []layout.FlexChild
		for _, part := range strings.Split(sends, " · ") {
			code, words := sentVariable(part)
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if words == "" {
					return u.reviewCode(code)(gtx)
				}
				return reviewBeside(gtx, 6, u.reviewCode(code), u.reviewText(theme.TextDim, words))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
}

func sentVariable(part string) (code, words string) {
	for _, sep := range []string{": ", "="} {
		if name, value, ok := strings.Cut(part, sep); ok && strings.HasPrefix(value, "a value written in") {
			return name, value
		}
	}
	if name, where, ok := strings.Cut(part, " in its "); ok {
		return name, "in its " + where
	}
	return part, ""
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
