package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type heldState struct {
	once, always, plain, plainSpace widget.Clickable
	files                           []widget.Clickable
}

type heldAnswer struct {
	c         *widget.Clickable
	answer    core.ScriptAnswer
	id, label string
	words     string
}

func heldAnswers(st *heldState, space string) []heldAnswer {
	return []heldAnswer{
		{&st.once, core.RunOnce, "btn:held-once:", "Run Once",
			"This tab runs this exact text as you, on your Mac, this once: the next tab asks again."},
		{&st.always, core.RunAlways, "btn:held-always:", "Always for " + space,
			"Every agent tab in " + space + " runs this exact text as you, on your Mac, until you take it back in Settings › " + space + " › Runs on your Mac. A changed text asks again."},
		{&st.plain, core.DontRun, "btn:held-plain:", "Start Plain claude",
			"This tab starts claude as bento starts it. The space's command doesn't run; the next tab asks again."},
		{&st.plainSpace, core.DontAskAgain, "btn:held-plain-space:", "Plain claude in " + space,
			"Your agent tabs in " + space + " start plain claude from now on, for you alone (" + spacefile.Mine.Rel() + " gets agent: command: claude), until you change it in Settings › " + space + " › Agent."},
	}
}

func (v *termPane) heldCommand(u *UI, gtx layout.Context, st *termTag, pane core.Pane) layout.Dimensions {
	sp, wt, _, _ := u.state.Pane(pane.ID)
	answers := heldAnswers(&st.heldBar, sp.Name)
	for _, b := range answers {
		if b.c.Clicked(gtx) {
			u.sink.Push(core.StartHeldAgent{PaneID: pane.ID, Answer: b.answer})
		}
	}
	files := core.CommandFiles(pane.HeldCommand)
	for len(st.heldBar.files) < len(files) {
		st.heldBar.files = append(st.heldBar.files, widget.Clickable{})
	}
	for i, f := range files {
		if st.heldBar.files[i].Clicked(gtx) {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: f, Pin: true})
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := image.Pt(gtx.Dp(8), gtx.Dp(8))
					fillRoundRect(gtx, sz, theme.StatusColor(core.Blocked), sz.X/2)
					return layout.Dimensions{Size: sz}
				}),
				hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, sp.Name+"'s agent command wants to run on your Mac")
					l.MaxLines = 0
					return u.area("held-command:title", l.Layout)(gtx)
				}),
			)
		}),
		vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, "From agent.command in "+spacefile.Project.Rel()+". It runs as you, with your files and keys: no sandbox holds it. Nothing has run.")
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(theme.Radius))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontMono, theme.TextSizeMono, theme.Text, pane.HeldCommand)
						l.MaxLines = 0
						return u.area("held-command:command", l.Layout)(gtx)
					})
				})
		}),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var links []layout.FlexChild
			for i, f := range files {
				i, f := i, f
				if i > 0 {
					links = append(links, hspace(12))
				}
				links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &st.heldBar.files[i], "held-command:file:"+f, "Open "+pathBase(f))
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, links...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if sp.UnseenWhy == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Held here because "+sp.UnseenWhy+".")
				l.MaxLines = 0
				return u.area("held-command:why", l.Layout)(gtx)
			})
		}),
		vspace(14),
	}
	id := string(pane.ID)
	for i, b := range answers {
		if i > 0 {
			children = append(children, vspace(8))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = min(gtx.Dp(200), gtx.Constraints.Max.X)
					return u.button(gtx, b.c, b.id+id, b.label, false)
				}),
				hspace(12),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, b.words)
					l.MaxLines = 0
					return u.area("held-command:means:"+b.id+id, l.Layout)(gtx)
				}),
			)
		}))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}
