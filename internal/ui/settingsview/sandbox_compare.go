package settingsview

import (
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) compareSheet(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	sp, saved := u.State().Space(f.spaceID)
	if f.compareVerify.Clicked(gtx) && u.Sandbox() != nil && saved && sp.Sandbox.On() {
		u.Sandbox().VerifySandbox(sp.ID)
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
		var st probe.State
		if u.Sandbox() != nil {
			st = u.Sandbox().SandboxVerify(sp.ID)
		}
		children = append(children, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Isolation of "+sp.Name).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := "Verify"
					if !st.At.IsZero() {
						label = "Verify again"
					}
					return u.BusyButton(gtx, &f.compareVerify, "btn:verify", label, true, st.Running)
				}),
			)
		}), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.verifyResults(gtx, sp, st, nil, true) }))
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

func (u *SettingsView) compareGrid(gtx layout.Context, rows [][]string, colours func(r, c int) color.NRGBA) layout.Dimensions {
	var children []layout.FlexChild
	head := []string{""}
	for _, t := range sandbox.KindsOnThisOS() {
		head = append(head, t.Name())
	}
	all := append([][]string{head}, rows...)
	for r, row := range all {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var cells []layout.FlexChild
			for c, text := range row {
				weight := float32(1)
				if c == 0 {
					weight = 0.8
				}
				cells = append(cells, layout.Flexed(weight, func(gtx layout.Context) layout.Dimensions {
					font, col := theme.FontUI, theme.TextDim
					switch {
					case r == 0 || c == 0:
						font, col = theme.FontUIBold, theme.Text
					case colours != nil:
						col = colours(r-1, c-1)
					}
					return layout.Inset{Right: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(font, theme.TextSizeSmall, col, text)
						l.MaxLines = 0
						return l.Layout(gtx)
					})
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) compareOverview(gtx layout.Context) layout.Dimensions {
	return u.compareRows(gtx, true)
}

var compareShort = []sandbox.Option{sandbox.OptGit, sandbox.OptNetwork, sandbox.OptSecrets, sandbox.OptDocker}

func (u *SettingsView) compareRows(gtx layout.Context, all bool) layout.Dimensions {
	var rows [][]string
	var avail [][]sandbox.Avail
	here := []string{"On this Mac"}
	for _, t := range sandbox.KindsOnThisOS() {
		ok, why, _ := u.TypeState(t)
		switch {
		case t == core.SandboxNone:
			here = append(here, "always")
		case ok:
			here = append(here, "ready")
		default:
			here = append(here, why)
		}
	}
	rows = append(rows, here)
	avail = append(avail, nil)
	shown := sandbox.SettingsRows
	if !all {
		shown = compareShort
	}
	for _, o := range shown {
		row := []string{o.Name()}
		var as []sandbox.Avail
		for _, t := range sandbox.KindsOnThisOS() {
			c := sandbox.Availability(t, o)
			row = append(row, c.Text)
			as = append(as, c.Avail)
		}
		rows = append(rows, row)
		avail = append(avail, as)
	}
	works, wont := []string{"Works"}, []string{"Won't work"}
	for _, t := range sandbox.KindsOnThisOS() {
		w := sandbox.WordsOf(t)
		works = append(works, strings.Join(w.Works, "\n"))
		wont = append(wont, strings.Join(w.WontWork, "\n"))
	}
	if all {
		rows = append(rows, works, wont)
	}
	grid := u.Area("compare-overview", func(gtx layout.Context) layout.Dimensions {
		return u.compareGrid(gtx, rows, func(r, col int) color.NRGBA {
			if r < len(avail) && avail[r] != nil && avail[r][col] == sandbox.SafeByDefault {
				return uiview.SbGreen()
			}
			return theme.TextDim
		})
	})
	return grid(gtx)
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
