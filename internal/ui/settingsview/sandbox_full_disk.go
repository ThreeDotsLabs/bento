package settingsview

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type fullDiskView struct {
	children []layout.FlexChild
	note     layout.FlexChild
	cleaned  bool
	words    sandbox.FullWords
	disk     sandbox.FullDisk
}

func (u *SettingsView) fullDiskPanel(gtx layout.Context, f *uiview.DiskFix, pane core.Pane) fullDiskView {
	var d sandbox.FullDisk
	if u.Sandbox() != nil {
		d, _ = u.Sandbox().FullDisk(pane.ID)
	}
	w := d.Words()
	busy := d.Cleaning
	if f.Clean.Clicked(gtx) && !busy {
		f.Asking = true
	}
	if f.CleanNo.Clicked(gtx) {
		f.Asking = false
	}
	if f.CleanOK.Clicked(gtx) && u.Sandbox() != nil && !d.Reading {
		f.Asking = false
		u.Sandbox().CleanFullDisk(pane.ID)
	}
	if f.Open.Clicked(gtx) && u.Sandbox() != nil && w.Open != "" {
		u.Sandbox().OpenEngine(w.Open)
	}
	if f.Copy.Clicked(gtx) && w.Command != "" {
		uiview.CopyText(gtx, w.Command)
	}
	v := fullDiskView{cleaned: d.Cleaned, words: w, disk: d}
	var rows []layout.FlexChild
	row := func(gap unit.Dp, w layout.Widget) { rows = append(rows, kit.Vspace(gap), layout.Rigid(w)) }
	title := w.Title
	if d.Cleaned {
		title = w.Cleaned
	}
	row(0, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, theme.Text, title)
		l.MaxLines = 0
		return u.Area("full-disk-title:"+string(pane.ID), l.Layout)(gtx)
	})
	if d.Read() {
		row(8, u.fullDiskBar("full-disk-meter:"+string(pane.ID), d.Used, d.Size, 320))
	}
	switch {
	case d.HasSummary && !d.Cleaned:
		row(8, u.fullDiskParts(pane.ID, d))
	case d.Reading:
		row(8, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading what Docker holds…").Layout)
	}
	if d.Cleaning {
		row(8, u.Area("full-disk-cleaning:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Removing what bento made and nothing uses…").Layout))
	}
	if d.Problem != "" {
		rows = append(rows, kit.Vspace(8), u.Para("full-disk-problem:"+string(pane.ID), SbRed(), d.Problem))
	}
	if f.Asking && !d.Cleaned {
		row(12, u.fullDiskAsk(pane.ID, f, d))
	}
	v.children = []layout.FlexChild{kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.LabelledBox("full-disk:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})(gtx)
		})
	})}
	note := w.Note
	if d.Cleaned {
		note = w.CleanedNote
	}
	v.note = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
		l.MaxLines = 0
		return u.Area("full-disk-note:"+string(pane.ID), l.Layout)(gtx)
	})
	return v
}

func (u *SettingsView) fullDiskButtons(v fullDiskView, f *uiview.DiskFix, add func(c *widget.Clickable, id, label string, primary bool), retry *widget.Clickable) {
	switch {
	case v.cleaned:
		add(retry, "btn:sandbox-retry", "Try Again", true)
	case !f.Asking && !v.disk.Cleaning:
		add(&f.Clean, "btn:full-disk-clean", "Clean Up and Try Again…", true)
	}
	if v.words.Open != "" {
		add(&f.Open, "btn:full-disk-open", "Open "+v.words.Open, false)
	}
	if v.words.Command != "" {
		add(&f.Copy, "btn:full-disk-copy", "Copy the Command", false)
	}
}

func (u *SettingsView) fullDiskBar(id string, used, size int64, width unit.Dp) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		w, h := gtx.Dp(width), gtx.Dp(5)
		kit.FillRoundRectAt(gtx, image.Rect(0, 0, w, h), theme.Border, h/2)
		fw := int(int64(w) * min(used, size) / size)
		kit.FillRoundRectAt(gtx, image.Rect(0, 0, fw, h), diskColor(used, size), h/2)
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}

func (u *SettingsView) fullDiskParts(paneID core.ID, d sandbox.FullDisk) layout.Widget {
	s := d.Summary
	part := func(name, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(120), gtx.Dp(120)
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout(gtx)
				}),
				layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, text).Layout),
			)
		})
	}
	var parts []layout.FlexChild
	if d.ImagesOnly {
		parts = append(parts, part("Images", diskSize(s.Images.Size)), part("Build cache", diskSize(s.BuildCache.Size)))
	} else {
		parts = append(parts,
			part("Images", fmt.Sprintf("%s · %s not used by any container", diskSize(s.Images.Size), diskSize(s.Images.Reclaimable))),
			part("Volumes", fmt.Sprintf("%s · %s not used", diskSize(s.Volumes.Size), diskSize(s.Volumes.Reclaimable))),
			part("Build cache", diskSize(s.BuildCache.Size)),
			part("Containers", fmt.Sprintf("%s · %d running, %d stopped", diskSize(s.Containers.Size), s.Containers.Active, s.Containers.Count-s.Containers.Active)),
		)
	}
	return u.Area("full-disk-parts:"+string(paneID), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})
}

func (u *SettingsView) fullDiskAsk(paneID core.ID, f *uiview.DiskFix, d sandbox.FullDisk) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		line := func(text string) {
			rows = append(rows, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout), kit.Vspace(3))
		}
		title, verb, ready := "", "Clean Up", d.Planned && !d.Reading
		r := d.Plan.Report
		stays := "Everything not made by bento stays."
		if d.Plan.Other != "" {
			stays = d.Plan.Other + " and everything else not made by bento stay."
		}
		switch {
		case !ready:
			title = "Remove what bento made and nothing uses?"
			line("Reading what bento made there…")
		case d.Place == sandbox.FullRemote:
			title = "Remove what bento made and nothing uses on " + d.Host + "?"
			line("bento's images no container uses")
			line("the tools' volumes no container uses")
			line("the build cache of bento's own Docker there")
		case d.Plan.Empty():
			title, ready = "Nothing bento made is unused here.", false
		default:
			size := d.Plan.Size()
			title = fmt.Sprintf("Remove what bento made and nothing uses (%s)?", diskSize(size))
			verb = "Clean Up " + diskSize(size)
			if n := len(r.OldImages); n > 0 {
				line(fmt.Sprintf("%s of bento's sandboxes, %s", kit.Plural(n, "image", "images"), diskSize(r.Size(r.OldImages, nil))))
			}
			if n := len(r.OldVolumes); n > 0 {
				line(fmt.Sprintf("%s of spaces you removed, %s", kit.Plural(n, "volume", "volumes"), diskSize(r.Size(nil, r.OldVolumes))))
			}
			if n := len(r.OldContainers); n > 0 {
				line(fmt.Sprintf("%d stopped bento %s", n, map[bool]string{true: "container", false: "containers"}[n == 1]))
			}
		}
		head := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout), kit.Vspace(6)}
		rows = append(head, rows...)
		rows = append(rows, kit.Vspace(3), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, stays).Layout), kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &f.CleanNo, "btn:full-disk-cancel", "Cancel", !ready)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !ready {
							return layout.Dimensions{}
						}
						return u.Button(gtx, &f.CleanOK, "btn:full-disk-ok", verb, true)
					}),
				)
			}))
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(480))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.Box(gtx, theme.BorderLight, theme.Surface, kit.LabelledBox("full-disk-ask:"+string(paneID), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}))
	}
}

func diskSize(n int64) string { return sandbox.SizeText(n) }
