package settingsview

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	sbSizeCol     unit.Dp = 80
	sbButtonCol   unit.Dp = 120
	sbPartIn      unit.Dp = 18
	sbDiskNameMax unit.Dp = 280
)

func (u *SettingsView) diskRow(id, name string, what layout.Widget, size string, buttons layout.Widget) layout.Widget {
	return u.diskRowIn(id, name, 0, what, size, buttons)
}

func (u *SettingsView) diskPart(id, name string, what layout.Widget, size string, buttons layout.Widget) layout.Widget {
	return u.diskRowIn(id, name, sbPartIn, what, size, buttons)
}

func (u *SettingsView) diskRowIn(id, name string, in unit.Dp, what layout.Widget, size string, buttons layout.Widget) layout.Widget {
	nameCol := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		w := min(max(u.SbxPage.diskNameW+gtx.Dp(12), gtx.Dp(sbNameCol)), gtx.Dp(sbDiskNameMax), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return layout.Inset{Left: in, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
			l.MaxLines = 1
			d := u.firstLineInMiddle(gtx, theme.FontUIMedium, theme.TextSize, u.Area("disk-name:"+id, l.Layout))
			d.Size.X = gtx.Constraints.Max.X
			return d
		})
	})
	sizeCol := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(sbSizeCol)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, size)
		l.Alignment = text.End
		return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSizeNote, u.Area("disk-size:"+id, func(gtx layout.Context) layout.Dimensions {
			d := l.Layout(gtx)
			d.Size.X = w
			return d
		}))
	})
	buttonCol := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(sbButtonCol)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, max(w, gtx.Constraints.Max.X)
		return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
			kit.Hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if buttons == nil {
					return layout.Dimensions{}
				}
				return buttons(gtx)
			}))
	})
	whatW := func(gtx layout.Context) layout.Dimensions {
		if what == nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSizeNote, what)
		})
	}
	return kit.LabelledBox("disk-row:"+id, func(gtx layout.Context) layout.Dimensions {
		nameW := min(max(u.SbxPage.diskNameW+gtx.Dp(12), gtx.Dp(sbNameCol)), gtx.Dp(sbDiskNameMax))
		if gtx.Constraints.Max.X < nameW+gtx.Dp(sbSizeCol+sbButtonCol+200) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
							l.MaxLines = 1
							return u.firstLineInMiddle(gtx, theme.FontUIMedium, theme.TextSize, u.Area("disk-name:"+id, l.Layout))
						}),
						sizeCol, buttonCol)
				}),
				layout.Rigid(whatW))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			nameCol, layout.Flexed(1, whatW), sizeCol, buttonCol)
	})
}

func (u *SettingsView) dimWords(id, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
		l.MaxLines = 0
		if id == "" {
			return l.Layout(gtx)
		}
		return u.Area(id, l.Layout)(gtx)
	}
}

func smallButtons(bs ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var cs []layout.FlexChild
		for i, b := range bs {
			if b == nil {
				continue
			}
			if i > 0 && len(cs) > 0 {
				cs = append(cs, kit.Hspace(6))
			}
			cs = append(cs, layout.Rigid(b))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, cs...)
	}
}

func (u *SettingsView) diskRows(gtx layout.Context, v *SandboxesView) []layout.Widget {
	if u.Sandbox() == nil {
		return nil
	}
	names := []string{"bento's image", "Docker", "Unused in Docker"}
	vms, _ := u.Sandbox().SandboxVMs()
	for _, vm := range vms {
		names = append(names, u.vmRowName(vm))
	}
	v.diskNameW = 0
	for _, n := range names {
		in := 0
		if n == "bento's image" || n == "Unused in Docker" {
			in = gtx.Dp(sbPartIn)
		}
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
		v.diskNameW = max(v.diskNameW, in+u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, n).Layout(g).Size.X)
		m.Stop()
	}
	out := u.imageDiskRows(gtx, &v.disk)
	return append(out, u.vmDiskRows(gtx, v)...)
}

func (u *SettingsView) imageDiskRows(gtx layout.Context, s *sandboxSettings) []layout.Widget {
	if s.rebuild.Clicked(gtx) && !u.HeldInProposal() {
		u.Sandbox().BuildSandboxImage()
	}
	if s.buildLog.Clicked(gtx) {
		s.logOpen = !s.logOpen
	}
	if s.clean.Clicked(gtx) {
		s.confirm = true
	}
	if s.cleanNo.Clicked(gtx) {
		s.confirm = false
	}
	if s.cleanOK.Clicked(gtx) {
		s.confirm = false
		if !u.HeldInProposal() {
			u.Sandbox().CleanSandbox()
		}
	}
	st := u.Sandbox().SandboxDisk()
	r := st.Report
	logButton := func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, &s.buildLog, "btn:sandbox-image-log", map[bool]string{false: "Show the Whole Log", true: "Hide the Log"}[s.logOpen], false)
	}
	var what layout.Widget
	var size string
	var buttons layout.Widget
	building := strings.HasPrefix(st.Doing, "Building")
	switch {
	case building:
		what = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.dimWords("sandbox-image", st.Doing+"…")),
				diskWaitLine(u, "sandbox-image-wait", st))
		}
		buttons = logButton
	case st.At.IsZero():
		what = u.dimWords("sandbox-image", "Looking at the engine…")
	case r.Built:
		what = u.wordsThenTag("sandbox-image", "Built "+builtAgo(r.Image.Created)+" on this Mac from bento's Dockerfile", firstTag(r.Image.Tags), theme.TextSizeNote, theme.TextDim, nil)
		size = bytesText(r.Image.Size)
		if st.Doing == "" {
			buttons = func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.rebuild, "btn:sandbox-image-build", "Rebuild", false)
			}
		}
	default:
		what = u.dimWords("sandbox-image", "Not built yet: the first sandboxed start builds it, or build it now.")
		if st.Doing == "" {
			buttons = func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.rebuild, "btn:sandbox-image-build", "Build Now", false)
			}
		}
	}
	failed := st.Problem != "" && st.BuildFailed && st.Doing == ""
	if failed {
		words := what
		what = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(words),
				kit.Vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.StepBefore(gtx, "sandbox-disk-problem", kit.StepFailed, u.Area("sandbox-disk-problem", u.Said(theme.TextSizeNote, theme.Text, st.Problem, "sandbox-disk-problem-said", 0)))
				}))
		}
		if st.Log != "" {
			rebuild := buttons
			buttons = smallButtons(logButton, rebuild)
		}
	}
	image := []layout.Widget{u.diskPart("image", "bento's image", what, size, buttons)}
	if s.logOpen && st.Log != "" {
		ended := st.Doing == ""
		o := uiview.Output{Text: st.Log, Failed: ended && st.BuildFailed, Ended: ended}
		if ended {
			o.Open = &core.OpenOutputTab{Name: "bento's image build", Text: st.Log}
		}
		image = append(image, func(gtx layout.Context) layout.Dimensions {
			return u.outputBox(gtx, "sandbox-image-log-text", o, &s.logOut)
		})
	}
	if st.At.IsZero() {
		return image
	}
	var counts []string
	count := func(n int, one, many string) {
		if n > 0 {
			counts = append(counts, kit.Plural(n, one, many))
		}
	}
	count(len(r.Images), "image", "images")
	count(len(r.Volumes), "volume", "volumes")
	count(len(r.Containers), "container", "containers")
	var out []layout.Widget
	if len(counts) > 0 {
		out = append(out, u.diskRow("docker", "Docker", u.dimWords("sandbox-disk", uiview.JoinAnd(counts)), bytesText(r.Size(r.Images, r.Volumes)), nil))
	}
	out = append(out, image...)
	switch unused := r.Unused(); {
	case st.Doing == "Cleaning up":
		out = append(out, u.diskPart("unused", "Unused in Docker", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.dimWords("sandbox-cleaning", "Cleaning up…")),
				diskWaitLine(u, "sandbox-cleaning-wait", st))
		}, "", nil))
	case unused == 0:
	case s.confirm:
		out = append(out, u.diskPart("unused", "Unused in Docker", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, cleanUpQuestion(r))
			l.MaxLines = 0
			return u.Area("sandbox-clean-ask", l.Layout)(gtx)
		}, "", func(gtx layout.Context) layout.Dimensions {
			return u.confirmRow(gtx, &s.cleanNo, "btn:sandbox-clean-no", &s.cleanOK, "btn:sandbox-clean-ok", "Clean Up", true)
		}))
	default:
		size := ""
		if n := r.Size(r.OldImages, r.OldVolumes); n > 0 {
			size = bytesText(n)
		}
		out = append(out, u.diskPart("unused", "Unused in Docker", u.dimWords("sandbox-unused", uiview.UpperFirst(uiview.JoinAnd(unusedParts(r)))), size, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &s.clean, "btn:sandbox-clean", "Clean Up…", false)
		}))
	}
	if st.Problem != "" && !st.BuildFailed {
		words := u.dimWords("sandbox-disk-problem", st.Problem)
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return u.StepBefore(gtx, "sandbox-disk-problem", kit.StepFailed, words)
		})
	}
	return out
}

func (u *SettingsView) vmDiskRows(gtx layout.Context, v *SandboxesView) []layout.Widget {
	vms, _ := u.Sandbox().SandboxVMs()
	if len(vms) == 0 {
		return nil
	}
	if len(v.vmStop) < len(vms) {
		v.vmStop = make([]widget.Clickable, len(vms))
		v.vmDelete = make([]widget.Clickable, len(vms))
		v.vmClean = make([]widget.Clickable, len(vms))
	}
	for i, vm := range vms {
		if v.vmStop[i].Clicked(gtx) {
			u.stopVM(vm.SpaceID)
		}
		if v.vmDelete[i].Clicked(gtx) {
			v.deleting = vm.SpaceID
		}
		if v.vmClean[i].Clicked(gtx) {
			v.cleaning = vm.SpaceID
			u.Sandbox().RefreshVMDisk(vm.SpaceID)
		}
	}
	if v.cleanOK.Clicked(gtx) && v.cleaning != "" && !u.HeldInProposal() {
		u.Sandbox().CleanVM(v.cleaning, "")
		v.cleaning = ""
	}
	if v.cleanNo.Clicked(gtx) {
		v.cleaning = ""
	}
	if v.deleteOK.Clicked(gtx) && v.deleting != "" && !u.HeldInProposal() {
		u.Sandbox().DeleteVM(v.deleting)
		v.deleting = ""
	}
	if v.deleteNo.Clicked(gtx) {
		v.deleting = ""
	}
	spaceName := func(id core.ID, fallback string) string {
		if sp, ok := u.State().Space(id); ok {
			return sp.Name
		}
		return fallback
	}
	var out []layout.Widget
	for i, vm := range vms {
		name := spaceName(vm.SpaceID, vm.Name)
		var load kit.Load
		if vm.Busy != "" {
			load = vmBusyLoad(vm)
		}
		what := func(gtx layout.Context) layout.Dimensions {
			if !vm.Running() || vm.Used <= 0 || vm.FillSize <= 0 {
				return u.dimWords("vm-state:"+name, vmDiskState(vm))(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.dimWords("vm-state:"+name, "Running")),
				kit.Hspace(10),
				layout.Rigid(u.diskMeter("vm-fill:"+name, vm.Used, vm.FillSize, 160)),
			)
		}
		size := ""
		if vm.DiskBytes > 0 {
			size = bytesText(vm.DiskBytes)
		}
		buttons := func(gtx layout.Context) layout.Dimensions {
			switch {
			case vm.Busy != "":
				return u.Area("vm-busy:"+name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, vm.Busy).Layout)(gtx)
			case vm.Running():
				return smallButtons(
					func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.vmStop[i], "btn:vm-stop:"+name, "Stop", false)
					},
					func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.vmClean[i], "btn:vm-clean:"+name, "Clean Up…", false)
					})(gtx)
			}
			return u.Button(gtx, &v.vmDelete[i], "btn:vm-delete:"+name, "Delete…", false)
		}
		row := kit.LabelledBox("vm-row:"+name, u.diskRow("vm:"+name, u.vmRowName(vm), what, size, buttons))
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return u.UnderLoad(gtx, "vm-row-wait:"+name, load, layout.Inset{Left: sbNameCol, Top: 3}, row)
		})
		if vm.Problem != "" {
			out = append(out, u.redWords("vm-problem:"+name, vm.Problem))
		}
		if v.cleaning == vm.SpaceID {
			d, read := u.Sandbox().VMDisk(vm.SpaceID)
			out = append(out, u.cleanupConfirm("vm-card-clean", d, read, &v.cleanOK, &v.cleanNo))
		}
		if v.deleting == vm.SpaceID {
			text := "Delete " + name + "'s VM"
			if vm.DiskBytes > 0 {
				text += " and the " + bytesText(vm.DiskBytes) + " its disk takes"
			}
			text += "? Its next start makes it again, in about a minute."
			out = append(out, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, uiview.SbAmber(), text)
						l.MaxLines = 0
						return u.Area("vm-delete-ask", l.Layout)(gtx)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.confirmRow(gtx, &v.deleteNo, "btn:vm-delete-no", &v.deleteOK, "btn:vm-delete-ok", "Delete", true)
					}),
				)
			})
		}
	}
	out = append(out, u.dimWords("vms-note", "A VM stops by itself once its space has had no sandboxed tab for a while. Stopping gives its memory back; Delete… frees its disk."))
	return out
}

func (u *SettingsView) vmRowName(vm sandbox.VMInfo) string {
	name := vm.Name
	if sp, ok := u.State().Space(vm.SpaceID); ok {
		name = sp.Name
	}
	return name + "'s Private VM"
}

func (u *SettingsView) redWords(id, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, SbRed(), words)
		l.MaxLines = 0
		return u.Area(id, l.Layout)(gtx)
	}
}

func vmDiskState(vm sandbox.VMInfo) string {
	switch {
	case vm.Running():
		return "Running"
	case vm.Status == "":
		return "Not made yet"
	}
	return vm.Status
}
