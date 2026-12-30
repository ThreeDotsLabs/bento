package settingsview

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) compareSheet(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	sp, saved := u.State().Space(f.spaceID)
	var run isolation.Run
	if u.Sandbox() != nil && saved {
		run = u.Sandbox().SandboxVerifyRun(sp.ID)
	}
	running := run.State == isolation.Running
	if verify, stop := f.compareVerify.Pressed(gtx, running); u.Sandbox() != nil && saved && sp.Sandbox.On() {
		if verify {
			u.Sandbox().VerifySandbox(sp.ID)
		}
		if stop {
			u.Sandbox().StopVerifySandbox(sp.ID)
		}
	}
	staged := f.edited() || f.staged != nil && f.staged()
	if f.comparePage.Clicked(gtx) && saved && !staged {
		u.CloseDialog()
		u.OpenSandboxes(sp.ID)
		return layout.Dimensions{}
	}
	children := []layout.FlexChild{
		layout.Rigid(u.compareOverview),
		kit.Vspace(8),
		u.Para("speed-summary", theme.TextDim, u.SpeedSummary()),
	}
	if saved && sp.Sandbox.On() {
		children = append(children, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Isolation of "+sp.Name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.compareVerify.Layout(u.Kit, gtx, "btn:verify", verifyLabel(run), true, running)
				}),
			)
		}), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.verifyResults(gtx, sp, run, &f.compareIso) }))
	}
	if saved {
		children = append(children, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if staged {
				return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Measure, Disk and what runs now are on the Sandboxes page: apply or cancel these changes to go there.").Layout(gtx)
			}
			return u.Link(gtx, &f.comparePage, "btn:compare-page", "Measure, Disk and what runs now: the Sandboxes page…")
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

type compareRow struct {
	name     string
	words    []string
	full     []string
	red, dim []bool
}

func (r compareRow) folds() bool {
	return slices.ContainsFunc(r.full, func(s string) bool { return s != "" })
}

type compareState struct {
	press map[string]*widget.Clickable
	open  map[string]bool
}

func (u *SettingsView) compareOverview(gtx layout.Context) layout.Dimensions {
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.compareHeads),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.compareRows(gtx) }),
		)
	})
}

func (u *SettingsView) OpenSandboxCompare() {
	u.SetDialog(u.NewDialog(uiview.DialogSandboxCompare, ""))
}

func (u *SettingsView) SandboxCompareBody(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(640))
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.compareHeads),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := &u.SbxPage.cmpList
				l.Axis = layout.Vertical
				return u.OverlayList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions { return u.compareRows(gtx) })
			}),
		)
	})
}

func compareCols() []Col {
	cols := []Col{{W: 176}}
	for _, t := range sandbox.KindsOnThisOS() {
		cols = append(cols, Col{Head: t.Name(), Flex: 1})
	}
	return cols
}

func (u *SettingsView) compareHeads(gtx layout.Context) layout.Dimensions {
	return u.Area("sandbox-compare:heads", func(gtx layout.Context) layout.Dimensions { return u.tableHeads(gtx, compareCols()) })(gtx)
}

func (u *SettingsView) compareList() []compareRow {
	kinds := sandbox.KindsOnThisOS()
	here := compareRow{name: "On this Mac"}
	works, wont := compareRow{name: "What works"}, compareRow{name: "What won't"}
	for _, t := range kinds {
		word, off := "Ready", false
		if ok, why, _ := u.TypeState(t); t == core.SandboxNone {
			word = "Always"
		} else if !ok {
			word, off = uiview.UpperFirst(why), true
		}
		here.words, here.full = append(here.words, word), append(here.full, "")
		here.red, here.dim = append(here.red, false), append(here.dim, off)
		w := sandbox.WordsOf(t)
		works.full, wont.full = append(works.full, strings.Join(w.Works, "\n")), append(wont.full, strings.Join(w.WontWork, "\n"))
	}
	rows := []compareRow{here}
	for _, o := range sandbox.SettingsRows {
		r := compareRow{name: o.Name()}
		for _, t := range kinds {
			c := sandbox.Availability(t, o)
			r.words, r.full = append(r.words, sandbox.Short(t, o)), append(r.full, uiview.UpperFirst(c.Text)+".")
			r.red = append(r.red, sandbox.Exposes(t, o))
			r.dim = append(r.dim, c.Avail == sandbox.NotAvailable && t != core.SandboxNone)
		}
		rows = append(rows, r)
	}
	return append(rows, works, wont)
}

func (u *SettingsView) compareRows(gtx layout.Context) layout.Dimensions {
	st := &u.SbxPage.compareRows
	if st.press == nil {
		st.press, st.open = map[string]*widget.Clickable{}, map[string]bool{}
	}
	cols := compareCols()
	var children []layout.FlexChild
	for _, r := range u.compareList() {
		press := st.press[r.name]
		if press == nil {
			press = new(widget.Clickable)
			st.press[r.name] = press
		}
		if press.Clicked(gtx) {
			st.open[r.name] = !st.open[r.name]
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, false) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !r.folds() {
					return u.Area("compare-row:"+r.name, func(gtx layout.Context) layout.Dimensions { return u.compareLine(gtx, cols, r, false) })(gtx)
				}
				return u.RingedRow(gtx, press, false, func(gtx layout.Context) layout.Dimensions {
					return press.Layout(gtx, kit.Labelled("compare-row:"+r.name, func(gtx layout.Context) layout.Dimensions {
						return u.compareLine(gtx, cols, r, st.open[r.name])
					}))
				})
			}))
	}
	return u.Area("compare-overview", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func (u *SettingsView) compareName(name string) layout.Widget {
	l := u.Label(theme.FontUI, theme.TextSize, theme.Text, name)
	l.MaxLines = 2
	return l.Layout
}

func (u *SettingsView) compareLine(gtx layout.Context, cols []Col, r compareRow, open bool) layout.Dimensions {
	line := func(gtx layout.Context) layout.Dimensions {
		return tableLine(gtx, cols, 34, nil, func(gtx layout.Context, i int) layout.Dimensions {
			if i == 0 {
				if !r.folds() {
					return layout.Inset{Left: theme.IconChevron + 6}.Layout(gtx, u.compareName(r.name))
				}
				icon := "caret-right"
				if open {
					icon = "caret-down"
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						px := gtx.Dp(theme.IconChevron)
						gtx.Constraints = layout.Exact(image.Pt(px, px))
						if kit.NamedIcon == nil || kit.NamedIcon(icon) == nil {
							return layout.Dimensions{Size: gtx.Constraints.Max}
						}
						return kit.DrawIcon(gtx, kit.NamedIcon(icon), theme.TextDim)
					}),
					kit.Hspace(6),
					layout.Flexed(1, u.compareName(r.name)),
				)
			}
			if i-1 >= len(r.words) {
				return layout.Dimensions{}
			}
			ink := theme.Text
			switch {
			case r.red[i-1]:
				ink = theme.Danger
			case r.dim[i-1]:
				ink = theme.TextDim
			}
			l := u.Label(theme.FontUI, theme.TextSize, ink, r.words[i-1])
			l.MaxLines = 2
			return l.Layout(gtx)
		})
	}
	if !open {
		return line(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 10, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				cells := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(cols[0].W), 0)}
				})}
				for _, text := range r.full {
					cells = append(cells, kit.Hspace(16), layout.Flexed(1, u.NoteColour(text, theme.TextDim)))
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
			})
		}),
	)
}

func (u *SettingsView) isolationSummary(spaceID core.ID) string {
	if u.Sandbox() == nil || spaceID == "" {
		return "Isolation is tested in a space's own sandbox."
	}
	st := u.Sandbox().SandboxVerify(spaceID)
	switch {
	case st.Running:
		return "Verifying this space's sandbox…"
	case st.At.IsZero():
		return "This space's sandbox isn't verified yet."
	case st.Problem != "":
		return "The last Verify didn't finish: " + st.Problem
	}
	return "Verified " + uiview.Ago(time.Now(), st.At) + ": " + st.Result.Sentence
}
