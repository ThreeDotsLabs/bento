package windowview

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type pastBentoState struct {
	dismiss, add, restart widget.Clickable
}

func pastBentoShown(pane core.Pane) bool {
	return pane.Kind == core.PaneShell && pane.PastBento != nil
}

type pastBentoPrimary uint8

const (
	pastBentoNone pastBentoPrimary = iota
	pastBentoAdd
	pastBentoRestart
)

func primaryOf(b core.PastBento) pastBentoPrimary {
	switch {
	case b.Fixable() && b.AddErr == "":
		return pastBentoAdd
	case b.CanRestart && b.RestartErr == "":
		return pastBentoRestart
	}
	return pastBentoNone
}

func (v *TermPane) pastBentoPress(u *WindowView, pane core.ID) bool {
	_, _, p, ok := u.State().Pane(pane)
	if !ok || !pastBentoShown(p) {
		return false
	}
	switch primaryOf(*p.PastBento) {
	case pastBentoAdd:
		u.Sink().Push(core.AddPastBentoLine{PaneID: pane})
	case pastBentoRestart:
		u.Sink().Push(core.RestartPastBento{PaneID: pane})
	default:
		return false
	}
	return true
}

func (v *TermPane) PastBentoBar(u *WindowView, gtx layout.Context, pane core.Pane) layout.Dimensions {
	if !pastBentoShown(pane) {
		return layout.Dimensions{}
	}
	b := *pane.PastBento
	st := v.State(pane.ID)
	r := &st.PastBento
	id := string(pane.ID)
	if r.dismiss.Clicked(gtx) {
		u.Sink().Push(core.DismissPastBento{PaneID: pane.ID})
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	}
	if r.add.Clicked(gtx) {
		u.Sink().Push(core.AddPastBentoLine{PaneID: pane.ID})
	}
	if r.restart.Clicked(gtx) {
		u.Sink().Push(core.RestartPastBento{PaneID: pane.ID})
	}

	para := func(c color.NRGBA, s string) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeNote, c, s)
		l.MaxLines = 0
		return l.Layout
	}
	text := func(s string) layout.Widget { return para(theme.Text, s) }
	dimText := func(s string) layout.Widget { return para(theme.TextDim, s) }
	var rows []layout.FlexChild
	gap := func() { rows = append(rows, kit.Vspace(8)) }
	add := func(w layout.Widget) {
		if len(rows) > 0 {
			gap()
		}
		rows = append(rows, layout.Rigid(w))
	}

	add(func(gtx layout.Context) layout.Dimensions {
		dot, title, note := theme.StatusColor(core.Interrupted), fmt.Sprintf("This %s runs past bento", b.Program), "· so it has no account through bento, no /login, no card on the Overview"
		if b.Program != "claude" {
			note = "· so it has no account through bento, no card on the Overview"
		}
		if b.AddedLine > 0 {
			dot, title, note = theme.StatusColor(core.Done), fmt.Sprintf("Added to %s, line %d", b.Cause.FixFile, b.AddedLine), fmt.Sprintf("· this %s still runs past bento until it restarts", b.Program)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(8)
				kit.FillEllipse(gtx, image.Rect(0, 0, d, d), dot)
				return layout.Dimensions{Size: image.Pt(d, d)}
			}),
			kit.Hspace(8),
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, title).Layout),
			kit.Hspace(6),
			layout.Flexed(1, dimText(note)),
		)
	})

	if b.AddedLine == 0 {
		add(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(text(pastBentoWhy(b)))}
			if b.Cause.Kind == core.PastBentoPath || b.Cause.Kind == core.PastBentoUnknown {
				children = append(children, kit.Vspace(2), layout.Rigid(dimText(pastBentoHooks)))
			}
			if b.Cause.Text != "" {
				children = append(children, kit.Vspace(4), layout.Rigid(v.codeLine(u, fmt.Sprintf("%s:%d", b.Cause.File, b.Cause.Line), b.Cause.Text, false)))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
		if b.Fixable() {
			add(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(dimText("Add This Line writes, at the end of "+b.Cause.FixFile+":")),
					kit.Vspace(4),
					layout.Rigid(v.codeLine(u, fmt.Sprintf("%s:%d", b.Cause.FixFile, b.Cause.FixLine), b.Cause.FixText, true)),
				)
			})
		}
	}

	note := pastBentoNote(b)
	add(func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Flexed(1, para(noteInk(b), note))}
		children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &r.dismiss, "btn:pastbento-dismiss:"+id, "Not Now", false)
		}))
		hint := "  " + u.Km().Hint(keymap.TerminalRerun)
		switch primaryOf(b) {
		case pastBentoAdd:
			text := "Add This Line to " + b.Cause.FixFile
			if b.Adding {
				text, hint = "Adding…", ""
			}
			children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if b.Adding {
					gtx = gtx.Disabled()
				}
				return u.Button(gtx, &r.add, "btn:pastbento-add:"+id, text+hint, true)
			}))
		case pastBentoRestart:
			text := "Restart Through bento"
			if b.Restarting {
				text, hint = "Restarting…", ""
			}
			children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if b.Restarting {
					gtx = gtx.Disabled()
				}
				return u.Button(gtx, &r.restart, "btn:pastbento-restart:"+id, text+hint, true)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})

	return u.Area("pastbento:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
				kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Min.X, 1), theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			},
		)
	})(gtx)
}

const pastBentoHooks = "(bento's hooks aren't on a claude started from that path, so this tab, its row in Agents and its Overview card won't show what it does: no working, no waiting for you, no asks.)"

func pastBentoWhy(b core.PastBento) string {
	c := b.Cause
	switch c.Kind {
	case core.PastBentoPath:
		return fmt.Sprintf("Why: a %s started in this tab read %s without bento. This line of it puts %s first on PATH, so %s is %s, not bento's, which sits after it.", b.Shell, c.File, c.Dir, b.Program, c.Program)
	case core.PastBentoAlias:
		return fmt.Sprintf("Why: %s here is an alias of yours, so it runs %s straight, not bento's:", b.Program, c.Program)
	case core.PastBentoFullPath:
		return fmt.Sprintf("Why: this command names %s by its path, so it runs straight, not bento's.", c.Program)
	}
	return fmt.Sprintf("Why: bento couldn't find what runs this %s ahead of bento's: no alias of %s and no line putting its folder first on PATH in %s.", b.Program, b.Program, strings.Join(c.Looked, ", "))
}

func pastBentoNote(b core.PastBento) string {
	switch {
	case b.RestartErr != "":
		return b.RestartErr
	case b.AddErr != "":
		return b.AddErr
	case primaryOf(b) == pastBentoAdd:
		return "Outside bento it does nothing: only bento's tabs set $BENTO_TYPED_DIR. It counts from the next shell you open; this " + b.Program + " keeps running as it is."
	}
	var lead string
	switch {
	case b.Cause.Kind == core.PastBentoAlias:
		lead = "Run command " + b.Program + ", or drop the alias, for bento's agent."
	case b.Cause.Kind == core.PastBentoFullPath:
		lead = "Run " + b.Program + " by its name for bento's agent."
	case b.Cause.FixPresent && b.AddedLine == 0:
		lead = fmt.Sprintf("%s has bento's line already, line %d: a shell that reads it in a bento tab puts bento's %s first.", b.Cause.FixFile, b.Cause.FixLine, b.Program)
	}
	if primaryOf(b) == pastBentoRestart {
		restart := "Restart Through bento stops this " + b.Program + " and goes on with its conversation in a claude tab beside this one, as bento's agent. A reply it is writing right now is cut off."
		if lead == "" {
			return restart
		}
		return lead + " " + restart
	}
	why := "bento can't restart it for you: quit it and start " + b.Program + " again in a new shell tab to go on as bento's agent."
	if b.Program == "claude" {
		why = "bento can't restart it for you here, where a new tab runs this space's own agent: quit it and start claude again in a new shell tab to go on as bento's agent."
	}
	if lead == "" {
		return why
	}
	return lead + " " + why
}

func noteInk(b core.PastBento) color.NRGBA {
	if b.RestartErr != "" || b.AddErr != "" {
		return theme.Text
	}
	return theme.TextDim
}

func (v *TermPane) codeLine(u *WindowView, place, line string, added bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ink := theme.Text
		if added {
			ink = theme.StatusColor(core.Done)
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Bg, gtx.Dp(theme.Radius))
				u.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(theme.Radius), 1, theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.TextFaint, place).Layout),
						kit.Hspace(12),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontMono, theme.TextSizeNote, ink, line)
							l.MaxLines, l.WrapPolicy = 0, text.WrapGraphemes
							return l.Layout(gtx)
						}),
					)
				})
			},
		)
	}
}
