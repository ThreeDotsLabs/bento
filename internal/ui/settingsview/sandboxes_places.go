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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SbPlaceGroup struct {
	ID, Name string
	When     string
	Again    *widget.Clickable
	AgainID  string
	Rows     []layout.Widget
}

func (u *SettingsView) placeHead(g SbPlaceGroup) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if g.When == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 10}.Layout(gtx, u.Area("sandboxes-place-checked:"+g.ID, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, g.When).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, g.Again, g.AgainID, "Check Again", false)
			}),
		)
	}
}

type SbRunner struct {
	ID           string
	Type         core.SandboxType
	Name         string
	Why, Path    string
	State, Under string
	Ink          color.NRGBA
	Faint        bool
}

func (u *SettingsView) SbRunnerRow(r SbRunner) layout.Widget {
	nameInk, whyInk, ink := theme.Text, theme.TextDim, r.Ink
	if r.Faint {
		nameInk, whyInk, ink = theme.TextFaint, theme.TextFaint, theme.TextFaint
	}
	return u.Area("runtime:"+r.ID, func(gtx layout.Context) layout.Dimensions {
		return u.sbRowView(gtx, sbRow{
			Mark: func(gtx layout.Context) layout.Dimensions { return u.sbTypeMark(gtx, r.Type, whyInk) },
			Words: func(gtx layout.Context) layout.Dimensions {
				rows := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, nameInk, r.Name).Layout)}
				if r.Why != "" {
					rows = append(rows, kit.Vspace(1), layout.Rigid(u.Area("runtime-why:"+r.ID, u.NoteColour(r.Why, whyInk))))
				}
				if r.Path != "" {
					rows = append(rows, kit.Vspace(1), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.cutPath(gtx, r.ID, r.Path, whyInk, gtx.Constraints.Max.X)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			},
			State: func(gtx layout.Context) layout.Dimensions {
				return u.StateWords(gtx, "runtime-state:"+r.ID, r.State, r.Under, ink)
			},
		})
	})
}

func (u *SettingsView) sbTypeMark(gtx layout.Context, t core.SandboxType, ink color.NRGBA) layout.Dimensions {
	px := gtx.Dp(thingTile)
	size := image.Pt(px, px)
	kit.FillRoundRect(gtx, size, theme.Mix(theme.Surface, theme.Text, 0.09), px/4)
	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, uiview.SbIcon(u.SbIcons().Types[t], ink, 16))
	return layout.Dimensions{Size: size}
}

func (u *SettingsView) cutPath(gtx layout.Context, id, path string, ink color.NRGBA, room int) layout.Dimensions {
	width := func(s string) int {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
		w := u.Label(theme.FontMono, theme.TextSizeNote, ink, s).Layout(g).Size.X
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
	return u.Area("runtime-path:"+id, u.Label(theme.FontMono, theme.TextSizeNote, ink, shown).Layout)(gtx)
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

func (u *SettingsView) macPlaceGroup(gtx layout.Context, v *SandboxesView) SbPlaceGroup {
	if v.again.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
	out := SbPlaceGroup{ID: "mac", Name: "This Mac", When: u.checkedAgo(), Again: &v.again, AgainID: "btn:sandbox-check-again"}
	row := func(r SbRunner) { out.Rows = append(out.Rows, u.SbRunnerRow(r)) }
	fine := StateFine()
	if u.Sandbox() == nil {
		row(SbRunner{ID: "none", Type: core.SandboxNone, Name: "No sandbox", State: "Ready", Ink: fine})
		return out
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		out.Rows = append(out.Rows, u.Area("sandboxes-looking", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Looking at what this Mac can run…").Layout))
		return out
	}
	mac := SbRunner{ID: "mac", Type: core.SandboxMac, Name: "Mac sandbox", Why: uiview.UpperFirst(det.Mac.Detail), State: "Not available", Ink: fine}
	switch {
	case !sandbox.OnThisOS(core.SandboxMac):
		mac.Why, mac.Faint = sandbox.MacOnlyWords, true
	case det.Mac.Available:
		if !sandbox.Implemented(core.SandboxMac) {
			mac.Why = "Not in this version yet"
		}
		mac.State = "Ready"
	}
	row(mac)
	if len(det.Engines) == 0 {
		row(SbRunner{ID: "docker", Type: core.SandboxDocker, Name: "Docker", Why: "To use Docker, install OrbStack or Docker Desktop.", State: "Not found", Ink: fine})
	}
	chosen, up := det.Engine(u.State().Sandboxing.Engine)
	down := fine
	if !up {
		down = SbRed()
	}
	for _, e := range det.Engines {
		r := SbRunner{ID: "docker:" + e.Name, Type: core.SandboxDocker, Name: e.Name, Path: strings.TrimPrefix(e.Endpoint, "unix://"), State: "Running", Under: e.Version, Ink: fine}
		switch {
		case e.TooOld:
			r.State, r.Under, r.Ink = "Too old", e.Version+", needs "+sandboxMinDesktop(), SbRed()
		case !e.Running && e.Err != "":
			r.State, r.Under, r.Ink = uiview.UpperFirst(e.Err), "", down
		case !e.Running:
			r.State, r.Under, r.Ink = "Not running", "", down
		}
		if e.Endpoint == chosen.Endpoint && e.Usable() {
			r.Why = "Used by bento"
		}
		row(r)
	}
	if det.Lima.Installed {
		row(SbRunner{ID: "vm", Type: core.SandboxVM, Name: "Private VM", Why: "One VM per space with its own Docker, only the space's folders inside.", State: "Ready", Under: "with Lima", Ink: fine})
	} else {
		row(SbRunner{ID: "vm", Type: core.SandboxVM, Name: "Private VM", Why: "One VM per space with its own Docker. To use it, brew install lima.", State: "Needs Lima", Ink: fine})
	}
	if det.AppleContainer.Installed {
		row(SbRunner{ID: "apple-container", Type: core.SandboxVM, Name: "Apple container", Why: "Docker can't run inside it.", State: "Not supported yet", Ink: fine})
	}
	return out
}
