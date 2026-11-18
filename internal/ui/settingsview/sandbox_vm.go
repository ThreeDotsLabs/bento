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

func (u *SettingsView) vmPanel(gtx layout.Context, f *SandboxForm) layout.Dimensions {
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
	line := func(what, name, value, of string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(60)
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.stepper(gtx, "btn:vm-"+what+"-less", "btn:vm-"+what+"-more", "vm-"+what+":value", value)
					}),
					kit.Hspace(10),
					layout.Flexed(1, u.Area("vm-"+what+":of", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, of).Layout)),
				)
			})
		})
	}
	return kit.LabelledBox("vm-panel", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(uiview.SbIcon(u.SbIcons().Types[core.SandboxVM], theme.TextDim, 14)),
						kit.Hspace(8),
						layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "This space's VM").Layout),
						kit.Hspace(10),
						layout.Flexed(1, u.Area("vm-state", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, vmStateText(info, made)).Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							switch {
							case info.Busy != "":
								return u.Area("vm-busy", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, info.Busy).Layout)(gtx)
							case !made || !info.Running():
								return layout.Dimensions{}
							}
							return u.Button(gtx, &v.stopBtn, "btn:vm-stop", "Stop", false)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if info.Problem == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 6}.Layout(gtx, u.Area("vm-problem", u.Label(theme.FontUI, theme.TextSizeSmall, SbRed(), info.Problem).Layout))
				}),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								line("cpus", "CPUs", vmCPUsWords(d.CPUs), cpusOf),
								line("memory", "Memory", fmt.Sprintf("%d GB", d.MemoryGB), "taken as used, back when the VM stops"),
								line("disk", "Disk", fmt.Sprintf("%d GB", d.DiskGB), "grows as written, never shrinks"),
								line("stop", "Stops", fmt.Sprintf("%d min", d.StopAfterMin), "after the space's last tab in it"),
							)
						}),
						layout.Rigid(u.originTag(f, sandbox.OptVM)),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					have := int(info.DiskSize >> 30)
					want := f.Sb.VM.WithDefaults().DiskGB
					if !made || have <= 0 || want == have {
						return layout.Dimensions{}
					}
					if want < have {
						return layout.Inset{Top: 6}.Layout(gtx, u.Area("vm-disk-change", u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), fmt.Sprintf("A disk never shrinks: this VM keeps %d GB; %d GB applies to a VM made from now on (Delete… on the Sandboxes page).", have, want)).Layout))
					}
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Area("vm-disk-change", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, fmt.Sprintf("Grows from %d to %d GB at the VM's next start", have, want)).Layout)),
							kit.Hspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !info.Running() || info.Busy != "" {
									return layout.Dimensions{}
								}
								return u.Button(gtx, &v.growNow, "btn:vm-grow-now", "Stop Now and Grow", false)
							}),
						)
					})
				}),
				kit.Vspace(8),
				u.Para("vm-note", theme.TextDim, "The Docker sandbox below runs in a Lima VM of this space: the Docker setting gives the VM's own Docker, never your Mac's, and the VM sees only the folders the sandbox mounts. CPUs, memory and disk are ceilings, not reservations: an idle VM costs next to nothing, memory is taken as used and comes back when the VM stops, the disk file grows as written. CPUs go up to max, every CPU of the Mac the VM runs on, so the file says it for Macs of every size. A larger disk grows the VM at its next start; a disk never shrinks. Edits you make on the Mac don't wake file watchers inside the VM."),
			)
		})
	})(gtx)
}

func (u *SettingsView) vmsCard(gtx layout.Context, v *SandboxesView) layout.Dimensions {
	if u.Sandbox() == nil {
		return layout.Dimensions{}
	}
	if !v.vmsAsked {
		v.vmsAsked = true
		u.Sandbox().RefreshVMs()
	}
	vms, _ := u.Sandbox().SandboxVMs()
	if ok, _, _ := u.TypeState(core.SandboxVM); !ok && len(vms) == 0 {
		return layout.Dimensions{}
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
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.SbCard(gtx, "sandboxes-card:vms", "Private VMs", nil, func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			if len(vms) == 0 {
				rows = append(rows, u.Para("vms-none", theme.TextDim, "No VM yet: a space set to Private VM makes one at its first start."))
			}
			for i, vm := range vms {
				name := spaceName(vm.SpaceID, vm.Name)
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, kit.LabelledBox("vm-row:"+name, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(180), gtx.Dp(180)
								return u.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout(gtx)
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if !vm.Running() || vm.Used <= 0 || vm.FillSize <= 0 {
									return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, vmStateText(vm, true)).Layout(gtx)
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Running").Layout),
									kit.Hspace(10),
									layout.Rigid(u.diskMeter("vm-fill:"+name, vm.Used, vm.FillSize, 160)),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								switch {
								case vm.Busy != "":
									return u.Area("vm-busy:"+name, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, vm.Busy).Layout)(gtx)
								case vm.Running():
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.Button(gtx, &v.vmClean[i], "btn:vm-clean:"+name, "Clean Up…", false)
										}),
										kit.Hspace(6),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.Button(gtx, &v.vmStop[i], "btn:vm-stop:"+name, "Stop", false)
										}),
									)
								}
								return u.Button(gtx, &v.vmDelete[i], "btn:vm-delete:"+name, "Delete…", false)
							}),
						)
					}))
				}))
				if vm.Problem != "" {
					rows = append(rows, u.Para("vm-problem:"+name, SbRed(), vm.Problem))
				}
				if v.cleaning == vm.SpaceID {
					d, read := u.Sandbox().VMDisk(vm.SpaceID)
					rows = append(rows, kit.Vspace(6), layout.Rigid(u.cleanupConfirm("vm-card-clean", d, read, &v.cleanOK, &v.cleanNo)), kit.Vspace(6))
				}
			}
			if v.deleting != "" {
				var disk int64
				for _, vm := range vms {
					if vm.SpaceID == v.deleting {
						disk = vm.DiskBytes
					}
				}
				text := "Delete " + spaceName(v.deleting, "this space") + "'s VM"
				if disk > 0 {
					text += " and the " + bytesText(disk) + " its disk takes"
				}
				text += "? Its next start makes it again, in about a minute."
				rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.Area("vm-delete-ask", u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), text).Layout)),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.confirmRow(gtx, &v.deleteNo, "btn:vm-delete-no", &v.deleteOK, "btn:vm-delete-ok", "Delete", true)
						}),
					)
				}))
			}
			rows = append(rows, kit.Vspace(4), u.Para("", theme.TextDim, "A VM stops by itself once its space has had no sandboxed tab for a while; stopping gives its memory back, deleting frees its disk."))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})
}
