package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func diskColor(used, size int64) color.NRGBA {
	switch {
	case size <= 0:
		return theme.Accent
	case used*100 >= size*95:
		return SbRed()
	case used*100 >= size*90:
		return uiview.SbAmber()
	}
	return theme.Accent
}

func (u *SettingsView) diskMeter(id string, used, size int64, width unit.Dp) layout.Widget {
	col := diskColor(used, size)
	return func(gtx layout.Context) layout.Dimensions {
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w, h := gtx.Dp(width), gtx.Dp(5)
					kit.FillRoundRectAt(gtx, image.Rect(0, 0, w, h), theme.Border, h/2)
					if size > 0 {
						fw := int(int64(w) * min(used, size) / size)
						kit.FillRoundRectAt(gtx, image.Rect(0, 0, fw, h), col, h/2)
					}
					return layout.Dimensions{Size: image.Pt(w, h)}
				}),
				kit.Hspace(8),
				layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, map[bool]color.NRGBA{true: col, false: theme.TextDim}[col != theme.Accent], fillText(used, size)).Layout),
			)
		})(gtx)
	}
}

func fillText(used, size int64) string {
	return fmt.Sprintf("%s of %s", strings.TrimSuffix(gb(used), " GB"), gb(size))
}

func gb(n int64) string { return fmt.Sprintf("%.0f GB", float64(n)/1e9) }

func proposedDisk(have int) int { return (have*2 + 19) / 20 * 20 }

func (u *SettingsView) vmDiskFix(gtx layout.Context, f *uiview.DiskFix, sp core.Space, pane core.Pane) []layout.FlexChild {
	have := sp.Sandbox.VM.WithDefaults().DiskGB
	if !f.Sized {
		f.Sized = true
		f.Size.SingleLine = true
		f.Size.SetText(strconv.Itoa(proposedDisk(have)))
	}
	vmInfo, _ := u.vmOf(sp.ID)
	busy := vmInfo.Busy
	if f.Grow.Clicked(gtx) && u.Sandbox() != nil && busy == "" {
		n, err := strconv.Atoi(strings.TrimSpace(f.Size.Text()))
		switch {
		case err != nil:
			f.Err = "The size is a number of GB."
		default:
			f.Err = ""
			if err := u.Sandbox().GrowVM(pane.ID, n); err != nil {
				f.Err = err.Error()
			}
		}
	}
	if f.Clean.Clicked(gtx) && busy == "" {
		f.Asking = true
	}
	if f.CleanNo.Clicked(gtx) {
		f.Asking = false
	}
	if f.CleanOK.Clicked(gtx) && u.Sandbox() != nil {
		f.Asking = false
		u.Sandbox().CleanVM(sp.ID, pane.ID)
	}
	var d sandbox.VMDisk
	var read bool
	if u.Sandbox() != nil {
		d, read = u.Sandbox().VMDisk(sp.ID)
	}
	var rows []layout.FlexChild
	row := func(w layout.Widget) { rows = append(rows, layout.Rigid(w), kit.Vspace(8)) }
	child := func(c layout.FlexChild) { rows = append(rows, c, kit.Vspace(8)) }
	row(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, sp.Name+"'s VM").Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !read {
					return layout.Dimensions{}
				}
				return u.diskMeter("vm-disk-meter", d.Used, d.Size, 220)(gtx)
			}),
		)
	})
	if read && d.HasSummary {
		s := d.Summary
		part := func(name, text string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(120), gtx.Dp(120)
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout(gtx)
					}),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text).Layout),
				)
			})
		}
		row(func(gtx layout.Context) layout.Dimensions {
			return u.Area("vm-disk-parts", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					part("Images", fmt.Sprintf("%s · %s not used by any container", gb(s.Images.Size), gb(s.Images.Reclaimable))),
					part("Volumes", fmt.Sprintf("%s · %s not used", gb(s.Volumes.Size), gb(s.Volumes.Reclaimable))),
					part("Build cache", gb(s.BuildCache.Size)),
					part("Containers", fmt.Sprintf("%s · %d running, %d stopped", gb(s.Containers.Size), s.Containers.Active, s.Containers.Count-s.Containers.Active)),
				)
			})(gtx)
		})
	}
	row(uiview.HairlineW)
	row(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Grow the disk to").Layout),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(56), gtx.Dp(56)
				return u.Field("field:vm-grow", "", &f.Size, "", busy != "")(gtx)
			}),
			kit.Hspace(4),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "GB").Layout),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if busy != "" {
					return u.Area("vm-disk-busy", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, busy).Layout)(gtx)
				}
				return u.Button(gtx, &f.Grow, "btn:vm-grow", "Grow and Try Again", true)
			}),
		)
	})
	others := 0
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.ID != pane.ID && p.Sandbox.Type == core.SandboxVM && p.Sandbox.Phase == core.PhaseRunning {
					others++
				}
			}
		}
	}
	stops := "Stops this space's VM, grows the disk, starts it again and tries this start again."
	if others > 0 {
		stops = fmt.Sprintf("Stops this space's VM (its %d other %s stop too and resume after), grows the disk, starts it again and tries this start again.", others, kit.Plural(others, "tab", "tabs"))
	}
	child(u.Para("vm-grow-note", theme.TextDim, stops+" The file on your Mac takes only what is written; a disk can grow, never shrink. Disk under This space's VM, in Space Settings › Sandbox, is set to the same."))
	if f.Err != "" {
		child(u.Para("vm-grow-problem", SbRed(), f.Err))
	}
	if vmInfo.Problem != "" {
		child(u.Para("vm-disk-problem", SbRed(), vmInfo.Problem))
	}
	row(uiview.HairlineW)
	if f.Asking {
		row(u.cleanupConfirm("vm-clean", d, read, &f.CleanOK, &f.CleanNo))
	} else {
		row(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Or free space in it").Layout),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if busy != "" {
						return layout.Dimensions{}
					}
					return u.Button(gtx, &f.Clean, "btn:vm-clean", "Clean Up…", false)
				}),
			)
		})
		child(u.Para("vm-clean-note", theme.TextDim, "Removes what nothing uses: stopped containers, images and volumes no container uses, the build cache. Doesn't stop the VM; running containers stay."))
	}
	return []layout.FlexChild{kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.LabelledBox("vm-disk-fix", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})(gtx)
			})
		})
	})}
}

func (u *SettingsView) cleanupConfirm(id string, d sandbox.VMDisk, read bool, ok, no *widget.Clickable) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		line := func(what string, n int64) {
			if n <= 0 {
				return
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(260), gtx.Dp(260)
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what).Layout(gtx)
					}),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, gb(n)).Layout),
				)
			}), kit.Vspace(3))
		}
		switch {
		case !read || !d.HasSummary:
			rows = append(rows, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading what the VM holds…").Layout), kit.Vspace(6))
		default:
			s := d.Summary
			line(fmt.Sprintf("%d stopped %s", s.Containers.Count-s.Containers.Active, kit.Plural(int(s.Containers.Count-s.Containers.Active), "container", "containers")), s.Containers.Reclaimable)
			line("Images no container uses", s.Images.Reclaimable)
			line("Volumes no container uses", s.Volumes.Reclaimable)
			line("Build cache", s.BuildCache.Reclaimable)
			rows = append(rows, kit.Vspace(4), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Frees about "+gb(s.Reclaimable())).Layout), kit.Vspace(4))
			if s.Containers.Active > 0 {
				rows = append(rows, u.Para(id+"-running", theme.TextDim, fmt.Sprintf("%d %s still run, with what they use: bento doesn't stop them, as it can't know whether one is still in use.", s.Containers.Active, kit.Plural(int(s.Containers.Active), "container", "containers"))), kit.Vspace(6))
			}
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.confirmRow(gtx, no, "btn:"+id+"-cancel", ok, "btn:"+id+"-ok", "Clean Up", read && d.HasSummary)
		}))
		return kit.LabelledBox(id+"-ask", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	}
}
