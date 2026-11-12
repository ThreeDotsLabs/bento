package ui

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const rerunBoxLines = 6

type rerunState struct {
	box                 widget.Editor
	line                string
	run, dismiss, reset widget.Clickable
}

func rerunShown(pane core.Pane, t Terminal) bool {
	if pane.Kind != core.PaneShell || pane.Rerun.None() || t == nil {
		return false
	}
	_, exited := t.ExitCode()
	return !exited
}

func (v *termPane) rerun(gtx layout.Context, st *termTag, t Terminal) bool {
	_, _, pane, ok := v.u.state.Pane(v.paneOf(st))
	if !ok || !rerunShown(pane, t) || st.rerun.line != pane.Rerun.Line {
		return false
	}
	line := st.rerun.box.Text()
	if strings.TrimSpace(line) == "" {
		return false
	}
	t.ClearSelection()
	_ = t.Write([]byte(line + "\r"))
	v.u.sink.Push(core.DismissRerun{PaneID: pane.ID})
	gtx.Execute(key.FocusCmd{Tag: &st.tag})
	return true
}

func (v *termPane) typedAtPrompt(st *termTag) {
	if _, _, pane, ok := v.u.state.Pane(v.paneOf(st)); ok && !pane.Rerun.None() {
		v.u.sink.Push(core.DismissRerun{PaneID: pane.ID})
	}
}

func (v *termPane) inputLine(st *termTag, unsent bool) {
	st.lineTyped = unsent
	if v.paneOf(st) == core.CallerConcierge {
		if v.u.state.Concierge.Unsent != unsent {
			v.u.sink.Push(core.SetConciergeUnsent{Unsent: unsent})
		}
		return
	}
	_, _, pane, ok := v.u.state.Pane(v.paneOf(st))
	if !ok || pane.AgentID == "" {
		return
	}
	if ag, ok := v.u.state.Agent(pane.AgentID); ok && ag.Unsent != unsent {
		v.u.sink.Push(core.SetAgentUnsent{AgentID: ag.ID, Unsent: unsent})
	}
}

func (v *termPane) wroteToCaller(gtx layout.Context, st *termTag) {
	id := v.paneOf(st)
	card, ok := v.u.state.ProposalOf(id)
	if !ok || !(card.Open() && card.Waiting || card.State == core.CardRevising) {
		return
	}
	v.u.sink.Push(core.UserWroteToCaller{Caller: id, At: gtx.Now})
}

func (v *termPane) rerunInput(gtx layout.Context, st *termTag, pane core.Pane, t Terminal) {
	r := &st.rerun
	r.box.WrapPolicy = text.WrapGraphemes
	if r.line != pane.Rerun.Line {
		r.line = pane.Rerun.Line
		r.box.SetText(r.line)
	}
	if text := r.box.Text(); strings.ContainsAny(text, "\r\n") {
		r.box.SetText(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(text))
	}
	if r.reset.Clicked(gtx) {
		r.box.SetText(r.line)
	}
	if r.dismiss.Clicked(gtx) {
		v.u.sink.Push(core.DismissRerun{PaneID: pane.ID})
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
	}
	run := r.run.Clicked(gtx)
	chord := v.u.km().Chord(keymap.TerminalRerun)
	filters := chord.AppendFilters([]key.Filter{
		{Focus: &r.box, Name: key.NameReturn},
		{Focus: &r.box, Name: key.NameEnter},
		{Focus: &r.box, Name: key.NameEscape},
	})
	for i := range filters {
		filters[i].Focus = &r.box
	}
	for {
		ev, ok := gtx.Event(filtersOf(filters)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			gtx.Execute(key.FocusCmd{Tag: &st.tag})
			continue
		}
		run = true
	}
	if run {
		v.rerun(gtx, st, t)
	}
}

func filtersOf(in []key.Filter) []event.Filter {
	out := make([]event.Filter, len(in))
	for i, f := range in {
		out[i] = f
	}
	return out
}

func (v *termPane) rerunBar(u *UI, gtx layout.Context, pane core.Pane, t Terminal) layout.Dimensions {
	if !rerunShown(pane, t) {
		return u.mcpRestartBar(gtx, pane)
	}
	st := v.state(pane.ID)
	r := &st.rerun
	v.rerunInput(gtx, st, pane, t)
	id := string(pane.ID)
	edited := r.box.Text() != r.line
	head := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.restart, theme.IconInline, theme.Accent)
			}),
			hspace(6),
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "Was running here before the restart").Layout),
			hspace(6),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "· started "+clockTime(pane.Rerun.At, gtx.Now)+" · runs in").Layout),
			hspace(6),
			layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeNote, theme.Text, rerunDir(u, pane)).Layout),
		}
		if edited {
			children = append(children,
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.StatusColor(core.Working), "edited").Layout),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &r.reset, "btn:rerun-reset:"+id, "Reset")
				}),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	box := func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		if gtx.Source.Focused(&r.box) {
			border = theme.Accent
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Bg, gtx.Dp(theme.Radius))
				u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(theme.Radius), 1, border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(u.label(theme.FontMono, theme.TextSize, theme.TextFaint, "❯").Layout),
						hspace(8),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							gtx.Constraints.Min.Y = 0
							gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, rerunBoxLines*gtx.Sp(theme.TextSize)*3/2)
							u.textField(&r.box, areaPane)
							es := u.editor(&r.box, "")
							es.Font, es.TextSize, es.Color = theme.FontMono, theme.TextSize, theme.Text
							es.SelectionColor = theme.TextSelection
							return u.area("rerun:box:"+id, es.Layout)(gtx)
						}),
					)
				})
			},
		)
	}
	return u.area("rerun:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRect(gtx, gtx.Constraints.Min, theme.Surface)
				fillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Min.X, 1), theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 8, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(head),
						vspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
								layout.Flexed(1, box),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &r.run, "btn:rerun:"+id, "Run  "+u.km().Hint(keymap.TerminalRerun), true)
								}),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &r.dismiss, "btn:rerun-dismiss:"+id, "Dismiss", false)
								}),
							)
						}),
					)
				})
			},
		)
	})(gtx)
}

func rerunDir(u *UI, pane core.Pane) string {
	dir := pane.Cwd
	if dir == "" {
		if _, wt, _, ok := u.state.Pane(pane.ID); ok {
			dir = wt.Path
		}
	}
	if home := u.home(); home != "" {
		if rel, err := filepath.Rel(home, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			return filepath.Join("~", rel)
		}
	}
	return dir
}
