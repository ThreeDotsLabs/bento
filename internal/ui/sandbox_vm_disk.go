package ui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type diskFix struct {
	grow, clean, cleanOK, cleanNo, cont widget.Clickable
	size                                widget.Editor
	sized, asking                       bool
	err                                 string
}

func diskColor(used, size int64) color.NRGBA {
	switch {
	case size <= 0:
		return theme.Accent
	case used*100 >= size*95:
		return sbRed()
	case used*100 >= size*90:
		return sbAmber()
	}
	return theme.Accent
}

func (u *UI) diskMeter(id string, used, size int64, width unit.Dp) layout.Widget {
	col := diskColor(used, size)
	return func(gtx layout.Context) layout.Dimensions {
		return u.area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w, h := gtx.Dp(width), gtx.Dp(5)
					fillRoundRectAt(gtx, image.Rect(0, 0, w, h), theme.Border, h/2)
					if size > 0 {
						fw := int(int64(w) * min(used, size) / size)
						fillRoundRectAt(gtx, image.Rect(0, 0, fw, h), col, h/2)
					}
					return layout.Dimensions{Size: image.Pt(w, h)}
				}),
				hspace(8),
				layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, map[bool]color.NRGBA{true: col, false: theme.TextDim}[col != theme.Accent], fillText(used, size)).Layout),
			)
		})(gtx)
	}
}

func fillText(used, size int64) string {
	return fmt.Sprintf("%s of %s", strings.TrimSuffix(gb(used), " GB"), gb(size))
}

func gb(n int64) string { return fmt.Sprintf("%.0f GB", float64(n)/1e9) }

func proposedDisk(have int) int { return (have*2 + 19) / 20 * 20 }

func (u *UI) vmDiskFix(gtx layout.Context, f *diskFix, sp core.Space, pane core.Pane) []layout.FlexChild {
	have := sp.Sandbox.VM.WithDefaults().DiskGB
	if !f.sized {
		f.sized = true
		f.size.SingleLine = true
		f.size.SetText(strconv.Itoa(proposedDisk(have)))
	}
	vmInfo, _ := u.vmOf(sp.ID)
	busy := vmInfo.Busy
	if f.grow.Clicked(gtx) && u.sandbox != nil && busy == "" {
		n, err := strconv.Atoi(strings.TrimSpace(f.size.Text()))
		switch {
		case err != nil:
			f.err = "The size is a number of GB."
		default:
			f.err = ""
			if err := u.sandbox.GrowVM(pane.ID, n); err != nil {
				f.err = err.Error()
			}
		}
	}
	if f.clean.Clicked(gtx) && busy == "" {
		f.asking = true
	}
	if f.cleanNo.Clicked(gtx) {
		f.asking = false
	}
	if f.cleanOK.Clicked(gtx) && u.sandbox != nil {
		f.asking = false
		u.sandbox.CleanVM(sp.ID, pane.ID)
	}
	var d sandbox.VMDisk
	var read bool
	if u.sandbox != nil {
		d, read = u.sandbox.VMDisk(sp.ID)
	}
	var rows []layout.FlexChild
	row := func(w layout.Widget) { rows = append(rows, layout.Rigid(w), vspace(8)) }
	child := func(c layout.FlexChild) { rows = append(rows, c, vspace(8)) }
	row(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, sp.Name+"'s VM").Layout),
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
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout(gtx)
					}),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text).Layout),
				)
			})
		}
		row(func(gtx layout.Context) layout.Dimensions {
			return u.area("vm-disk-parts", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					part("Images", fmt.Sprintf("%s · %s not used by any container", gb(s.Images.Size), gb(s.Images.Reclaimable))),
					part("Volumes", fmt.Sprintf("%s · %s not used", gb(s.Volumes.Size), gb(s.Volumes.Reclaimable))),
					part("Build cache", gb(s.BuildCache.Size)),
					part("Containers", fmt.Sprintf("%s · %d running, %d stopped", gb(s.Containers.Size), s.Containers.Active, s.Containers.Count-s.Containers.Active)),
				)
			})(gtx)
		})
	}
	row(hairlineW)
	row(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Grow the disk to").Layout),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(56), gtx.Dp(56)
				return u.field("field:vm-grow", "", &f.size, "", busy != "")(gtx)
			}),
			hspace(4),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "GB").Layout),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if busy != "" {
					return u.area("vm-disk-busy", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, busy).Layout)(gtx)
				}
				return u.button(gtx, &f.grow, "btn:vm-grow", "Grow and Try Again", true)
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
		stops = fmt.Sprintf("Stops this space's VM (its %d other %s stop too and resume after), grows the disk, starts it again and tries this start again.", others, plural(others, "tab", "tabs"))
	}
	child(u.para("vm-grow-note", theme.TextDim, stops+" The file on your Mac takes only what is written; a disk can grow, never shrink. Disk under This space's VM, in Space Settings › Sandbox, is set to the same."))
	if f.err != "" {
		child(u.para("vm-grow-problem", sbRed(), f.err))
	}
	if vmInfo.Problem != "" {
		child(u.para("vm-disk-problem", sbRed(), vmInfo.Problem))
	}
	row(hairlineW)
	if f.asking {
		row(u.cleanupConfirm("vm-clean", d, read, &f.cleanOK, &f.cleanNo))
	} else {
		row(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Or free space in it").Layout),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if busy != "" {
						return layout.Dimensions{}
					}
					return u.button(gtx, &f.clean, "btn:vm-clean", "Clean Up…", false)
				}),
			)
		})
		child(u.para("vm-clean-note", theme.TextDim, "Removes what nothing uses: stopped containers, images and volumes no container uses, the build cache. Doesn't stop the VM; running containers stay."))
	}
	return []layout.FlexChild{vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return labelledBox("vm-disk-fix", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})(gtx)
			})
		})
	})}
}

func (u *UI) cleanupConfirm(id string, d sandbox.VMDisk, read bool, ok, no *widget.Clickable) layout.Widget {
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
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what).Layout(gtx)
					}),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, gb(n)).Layout),
				)
			}), vspace(3))
		}
		switch {
		case !read || !d.HasSummary:
			rows = append(rows, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading what the VM holds…").Layout), vspace(6))
		default:
			s := d.Summary
			line(fmt.Sprintf("%d stopped %s", s.Containers.Count-s.Containers.Active, plural(int(s.Containers.Count-s.Containers.Active), "container", "containers")), s.Containers.Reclaimable)
			line("Images no container uses", s.Images.Reclaimable)
			line("Volumes no container uses", s.Volumes.Reclaimable)
			line("Build cache", s.BuildCache.Reclaimable)
			rows = append(rows, vspace(4), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Frees about "+gb(s.Reclaimable())).Layout), vspace(4))
			if s.Containers.Active > 0 {
				rows = append(rows, u.para(id+"-running", theme.TextDim, fmt.Sprintf("%d %s still run, with what they use: bento doesn't stop them, as it can't know whether one is still in use.", s.Containers.Active, plural(int(s.Containers.Active), "container", "containers"))), vspace(6))
			}
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.confirmRow(gtx, no, "btn:"+id+"-cancel", ok, "btn:"+id+"-ok", "Clean Up", read && d.HasSummary)
		}))
		return labelledBox(id+"-ask", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	}
}

func hairlineW(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(1)
	paint.FillShape(gtx.Ops, theme.Border, clip.Rect(image.Rect(0, 0, gtx.Constraints.Max.X, h)).Op())
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}
