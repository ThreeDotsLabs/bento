package settingsview

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) SbGroupRow(id, name, when, problem string, again *widget.Clickable, againID string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Area("sandboxes-place-group:"+id, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if problem == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 6}.Layout(gtx, u.Area("sandboxes-place-problem:"+id, u.Label(theme.FontUI, theme.TextSizeNote, SbRed(), problem+" ·").Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if when == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 10}.Layout(gtx, u.Area("sandboxes-place-checked:"+id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, when).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, again, againID, "Check Again", false)
			}),
		)
	}
}

func (u *SettingsView) SbPlaceRow(id string, t core.SandboxType, name, why, path, state string, ink color.NRGBA, faint bool) layout.Widget {
	nameInk, whyInk := theme.Text, theme.TextDim
	if faint {
		nameInk, whyInk, ink = theme.TextFaint, theme.TextFaint, theme.TextFaint
	}
	icon := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Right: 8}.Layout(gtx, uiview.SbIcon(u.SbIcons().Types[t], whyInk, 14))
	})
	stateW := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 1}.Layout(gtx, u.Area("runtime-state:"+id, u.Label(theme.FontUI, theme.TextSizeNote, ink, state).Layout))
	})
	words := func(gtx layout.Context) layout.Dimensions {
		return u.Area("runtime-why:"+id, func(gtx layout.Context) layout.Dimensions {
			return u.whyThenPath(gtx, id, why, path, whyInk)
		})(gtx)
	}
	return u.Area("runtime:"+id, func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(sbNameCol+sbSandboxCol+sbAgentsCol+sbLinesMin) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						icon,
						layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, nameInk, name).Layout),
						stateW)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if why == "" && path == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 2, Left: 22}.Layout(gtx, words)
				}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			icon,
			u.sbCol(sbNameCol-22, func(gtx layout.Context) layout.Dimensions {
				return u.Label(theme.FontUIMedium, theme.TextSize, nameInk, name).Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1, Right: 12}.Layout(gtx, words)
			}),
			stateW)
	})
}

func (u *SettingsView) whyThenPath(gtx layout.Context, id, why, path string, ink color.NRGBA) layout.Dimensions {
	sentence := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, why)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
	if path == "" {
		return sentence(gtx)
	}
	if why == "" {
		return u.cutPath(gtx, id, path, ink, gtx.Constraints.Max.X)
	}
	lead := u.Label(theme.FontUI, theme.TextSizeNote, ink, why+" · ")
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	w := lead.Layout(g).Size.X
	m.Stop()
	if room := gtx.Constraints.Max.X - w; room >= gtx.Dp(120) {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(lead.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.cutPath(gtx, id, path, ink, room) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(sentence),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.cutPath(gtx, id, path, ink, gtx.Constraints.Max.X)
		}))
}

func (u *SettingsView) cutPath(gtx layout.Context, id, path string, ink color.NRGBA, room int) layout.Dimensions {
	width := func(s string) int {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
		w := u.Label(theme.FontUI, theme.TextSizeNote, ink, s).Layout(g).Size.X
		m.Stop()
		return w
	}
	shown := path
	if width(path) > room {
		lo, hi := 0, len([]rune(path))
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if width(CutMiddle(path, mid)) <= room {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		shown = CutMiddle(path, max(lo, 3))
	}
	return u.Area("runtime-path:"+id, u.Label(theme.FontUI, theme.TextSizeNote, ink, shown).Layout)(gtx)
}

func CutMiddle(s string, n int) string {
	r := []rune(s)
	if len(r) <= n || n < 3 {
		return s
	}
	head := (n - 1) / 3
	tail := n - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

func (u *SettingsView) macPlaceRows(gtx layout.Context, v *SandboxesView) []layout.Widget {
	if v.again.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
	out := []layout.Widget{u.SbGroupRow("mac", "This Mac", u.checkedAgo(), "", &v.again, "btn:sandbox-check-again")}
	row := func(id string, t core.SandboxType, name, why, state string, ink color.NRGBA, faint bool) {
		out = append(out, u.SbPlaceRow(id, t, name, why, "", state, ink, faint))
	}
	if u.Sandbox() == nil {
		row("none", core.SandboxNone, "No sandbox", "", "Always available", theme.TextDim, false)
		return out
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		out = append(out, u.Area("sandboxes-looking", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Looking at what this Mac can run…").Layout))
		return out
	}
	switch {
	case !sandbox.OnThisOS(core.SandboxMac):
		row("mac", core.SandboxMac, "Mac sandbox", sandbox.MacOnlyWords, "Not available", theme.TextDim, true)
	case det.Mac.Available:
		detail := det.Mac.Detail
		if !sandbox.Implemented(core.SandboxMac) {
			detail = "not in this version yet"
		}
		row("mac", core.SandboxMac, "Mac sandbox", detail, "Available", theme.Text, false)
	default:
		row("mac", core.SandboxMac, "Mac sandbox", det.Mac.Detail, "Not available", theme.TextDim, false)
	}
	if len(det.Engines) == 0 {
		row("docker", core.SandboxDocker, "Docker", "install OrbStack or Docker Desktop", "Not found", theme.TextDim, false)
	}
	chosen, up := det.Engine(u.State().Sandboxing.Engine)
	down := theme.TextDim
	if !up {
		down = SbRed()
	}
	for _, e := range det.Engines {
		state, c := "Running · "+e.Version, theme.Text
		switch {
		case e.TooOld:
			state = "✕ Too old · needs " + sandboxMinDesktop()
		case !e.Running && e.Err != "":
			state, c = strings.ToUpper(e.Err[:1])+e.Err[1:], down
		case !e.Running:
			state, c = "Not running", down
		}
		why := ""
		if e.Endpoint == chosen.Endpoint && e.Usable() {
			why = "used by bento"
		}
		out = append(out, u.SbPlaceRow("docker:"+e.Name, core.SandboxDocker, e.Name, why, strings.TrimPrefix(e.Endpoint, "unix://"), state, c, false))
	}
	if det.Lima.Installed {
		row("vm", core.SandboxVM, "Private VM", "one VM per space with its own Docker, only the space's folders inside", "Ready · Lima", theme.Text, false)
	} else {
		row("vm", core.SandboxVM, "Private VM", "brew install lima: one VM per space with its own Docker", "Needs Lima", theme.TextDim, false)
	}
	if det.AppleContainer.Installed {
		row("apple-container", core.SandboxVM, "Apple container", "Docker can't run inside it", "Not supported yet", theme.TextDim, false)
	}
	return out
}
