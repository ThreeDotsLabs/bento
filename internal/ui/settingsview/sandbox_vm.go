package settingsview

import (
	"fmt"
	"runtime"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type vmForm struct {
	stopBtn widget.Clickable
	growNow widget.Clickable
	asked   bool
}

const (
	vmDiskStepGB   = 10
	vmStopStepMin  = 5
	vmMemoryStepGB = 1
)

func stepVM(vm core.SandboxVMSettings, what string, less bool, macCPUs int) core.SandboxVMSettings {
	d := vm.WithDefaults()
	by := func(cur, step, def int) int {
		if less {
			cur = max(step, cur-step)
		} else {
			cur += step
		}
		if cur == def {
			return 0
		}
		return cur
	}
	switch what {
	case "cpus":
		cur := d.CPUs
		switch {
		case cur == core.VMCPUsMax && less:
			cur = max(1, macCPUs)
		case cur == core.VMCPUsMax:
		case less:
			cur = max(1, cur-1)
		case macCPUs > 0 && cur >= macCPUs:
			cur = core.VMCPUsMax
		default:
			cur++
		}
		if cur == core.DefaultVMCPUs {
			cur = 0
		}
		vm.CPUs = cur
	case "memory":
		vm.MemoryGB = by(d.MemoryGB, vmMemoryStepGB, core.DefaultVMMemoryGB)
	case "disk":
		vm.DiskGB = by(d.DiskGB, vmDiskStepGB, core.DefaultVMDiskGB)
	case "stop":
		vm.StopAfterMin = by(d.StopAfterMin, vmStopStepMin, core.DefaultVMStopAfterMin)
	}
	return vm
}

func vmCPUsWords(n int) string {
	if n == core.VMCPUsMax {
		return "max"
	}
	return kit.Plural(n, "CPU", "CPUs")
}

func (u *SettingsView) vmOf(spaceID core.ID) (sandbox.VMInfo, bool) {
	if u.Sandbox() == nil {
		return sandbox.VMInfo{}, false
	}
	vms, _ := u.Sandbox().SandboxVMs()
	for _, v := range vms {
		if v.SpaceID == spaceID && spaceID != "" {
			return v, true
		}
	}
	return sandbox.VMInfo{}, false
}

func vmStateText(v sandbox.VMInfo, ok bool) string {
	switch {
	case !ok:
		return "Not made yet: the first start makes it (about a minute)"
	case v.Running():
		return "Running" + diskText(v)
	case v.Status == "Stopped":
		return "Stopped: its memory is back on your Mac" + diskText(v)
	}
	return v.Status + diskText(v)
}

func diskText(v sandbox.VMInfo) string {
	if v.DiskBytes <= 0 {
		return ""
	}
	return " · its disk takes " + bytesText(v.DiskBytes)
}

func (u *SettingsView) stepper(gtx layout.Context, lessID, moreID, valueID, value string) layout.Dimensions {
	w := &u.Settings.Win.Sp
	return u.stepperBox(gtx, w.Click(lessID), w.Click(moreID), lessID, moreID, u.Area(valueID, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, value).Layout))
}

func (u *SettingsView) vmRows(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	v := &f.vm
	if !v.asked && u.Sandbox() != nil {
		v.asked = true
		u.Sandbox().RefreshVMs()
	}
	macCPUs := runtime.NumCPU()
	w := &u.Settings.Win.Sp
	for _, what := range []string{"cpus", "memory", "disk", "stop"} {
		if w.Click("btn:vm-" + what + "-less").Clicked(gtx) {
			f.Sb.VM = stepVM(f.Sb.VM, what, true, macCPUs)
		}
		if w.Click("btn:vm-" + what + "-more").Clicked(gtx) {
			f.Sb.VM = stepVM(f.Sb.VM, what, false, macCPUs)
		}
	}
	info, made := u.vmOf(f.spaceID)
	if (v.stopBtn.Clicked(gtx) || v.growNow.Clicked(gtx)) && made && info.Running() {
		u.stopVM(f.spaceID)
	}
	d := f.Sb.VM.WithDefaults()
	cpusOf := fmt.Sprintf("of this Mac's %d", macCPUs)
	if d.CPUs == core.VMCPUsMax {
		cpusOf = fmt.Sprintf("every CPU of the Mac it runs on: %d here", macCPUs)
	}
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.vmStateRow(gtx, f, info, made) })
	limit := func(what, key, name, value, of string) {
		p.Row(uiview.SetRow{Key: "sandbox.vm." + key, Id: "vm-" + what, Label: name, LineW: u.Area("vm-"+what+":of", u.NoteColour(of, theme.TextDim)),
			Control: func(gtx layout.Context) layout.Dimensions {
				return u.stepper(gtx, "btn:vm-"+what+"-less", "btn:vm-"+what+"-more", "vm-"+what+":value", value)
			}})
	}
	limit("cpus", "cpus", "CPUs", vmCPUsWords(d.CPUs), uiview.UpperFirst(cpusOf)+".")
	limit("memory", "memory-gb", "Memory", fmt.Sprintf("%d GB", d.MemoryGB), "Taken as it is used, and back when the VM stops.")
	limit("disk", "disk-gb", "Disk", fmt.Sprintf("%d GB", d.DiskGB), "Grows as it is written, never shrinks.")
	if w := u.vmDiskChange(f, info, made); w != nil {
		p.InGroup(inGroupRow(w))
	}
	limit("stop", "stop-after-min", "Stops after", fmt.Sprintf("%d min", d.StopAfterMin), "From the space's last tab in it.")
}

func (u *SettingsView) vmStateRow(gtx layout.Context, f *SandboxForm, info sandbox.VMInfo, made bool) layout.Dimensions {
	t := Thing{ID: "vm", Name: "Lima VM", After: u.Area("vm-state", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, vmStateText(info, made)).Layout),
		Tile: u.IconMark("cube"),
		Line: "Runs this space's Docker sandbox in a VM of its own, with its own Docker daemon and mounted folders only. Mac file edits don't wake VM file watchers."}
	switch {
	case info.Busy != "":
		t.Actions = u.Area("vm-busy", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, info.Busy).Layout)
		t.More = func(gtx layout.Context) layout.Dimensions { return u.LoadLine(gtx, "vm-busy-wait", vmBusyLoad(info)) }
	case made && info.Running():
		t.Actions = u.smallButton(&f.vm.stopBtn, "btn:vm-stop", "Stop")
	}
	if info.Problem != "" {
		t.More = u.Area("vm-problem", u.NoteColour(info.Problem, theme.Danger))
	}
	return kit.LabelledBox("vm-panel", func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) })(gtx)
}

func (u *SettingsView) vmDiskChange(f *SandboxForm, info sandbox.VMInfo, made bool) layout.Widget {
	have, want := int(info.DiskSize>>30), f.Sb.VM.WithDefaults().DiskGB
	if !made || have <= 0 || want == have {
		return nil
	}
	if want < have {
		return u.Area("vm-disk-change", u.NoteColour(fmt.Sprintf("A disk never shrinks: this VM keeps %d GB. %d GB applies to a VM made from now on (Delete… on the Sandboxes page).", have, want), uiview.SbAmber()))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.Area("vm-disk-change", u.NoteColour(fmt.Sprintf("Grows from %d to %d GB at the VM's next start.", have, want), theme.Text))),
			kit.Hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !info.Running() || info.Busy != "" {
					return layout.Dimensions{}
				}
				return u.rowButton(gtx, &f.vm.growNow, "btn:vm-grow-now", "Stop Now and Grow")
			}),
		)
	}
}

func vmBusyLoad(vm sandbox.VMInfo) kit.Load {
	load := kit.Load{What: "Lima is at work on the VM", Op: "vm/other", Since: vm.BusySince}
	switch vm.Busy {
	case "Stopping…":
		load.What, load.Op = "Lima is giving the VM's free disk back and stopping it", "vm/stop"
	case "Cleaning up…":
		load.What, load.Op = "Lima is freeing the VM's disk", "vm/clean-up"
	case "Stopping the VM to grow its disk…":
		load.What, load.Op = "Lima is stopping the VM to grow its disk", "vm/stop"
	case "Deleting…":
		load.What, load.Op = "Lima is deleting the VM", "vm/delete"
	}
	return load
}
