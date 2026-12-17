package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const diskCheckTimeout = 30 * time.Second

func noSpace(problem string) bool {
	return strings.Contains(problem, "no space left on device")
}

func (a *App) VMDisk(spaceID core.ID) (sandbox.VMDisk, bool) {
	d, ok := a.sbx.vm.disk[spaceID]
	return d, ok
}

func (a *App) readVMDisk(ctx context.Context, s *sandboxStart, eng sandbox.Engine, summary bool) (sandbox.VMDisk, error) {
	l := a.lima(s.det)
	var d sandbox.VMDisk
	var err error
	if d.Used, d.Size, err = l.Fill(ctx, a.vmName(s.sp.ID)); err != nil {
		return d, failedThen("bento couldn't read how full the VM's disk is.", err)
	}
	if summary && eng != nil {
		if d.Summary, err = eng.DiskSummary(ctx); err != nil {
			return d, failedThen("bento couldn't read what the VM's Docker holds.", sandboxSaidErr("docker", err))
		}
		d.HasSummary = true
	}
	spaceID := s.sp.ID
	a.post(func() {
		if a.sbx.vm.disk == nil {
			a.sbx.vm.disk = map[core.ID]sandbox.VMDisk{}
		}
		a.sbx.vm.disk[spaceID] = d
	})
	return d, nil
}

func (a *App) vmDiskGate(ctx context.Context, s *sandboxStart, eng sandbox.Engine, update func(func(*core.PaneSandbox))) bool {
	if s.sb.Type != core.SandboxVM || s.diskOK {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, diskCheckTimeout)
	defer cancel()
	d, err := a.readVMDisk(ctx, s, eng, false)
	if err != nil || !d.Full() {
		return true
	}
	if d2, err := a.readVMDisk(ctx, s, eng, true); err == nil {
		d = d2
	}
	update(func(p *core.PaneSandbox) {
		p.Phase, p.Progress = core.PhaseBlocked, ""
		p.Problem = fmt.Sprintf("The VM's disk is %d%% full: %s of %s", d.Used*100/d.Size, gigabytesText(d.Used), gigabytesText(d.Size))
		p.VMDiskFull, p.VMDiskEarly = true, true
		endStep(p, a.now(), core.StepFailed)
	})
	return false
}

func (a *App) diskFailure(s *sandboxStart, eng sandbox.Engine, problem string, update func(func(*core.PaneSandbox))) {
	if s.sb.Type != core.SandboxVM || !noSpace(problem) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), diskCheckTimeout)
	defer cancel()
	d, err := a.readVMDisk(ctx, s, eng, true)
	update(func(p *core.PaneSandbox) {
		p.VMDiskFull = true
		if err == nil && d.Size > 0 {
			p.Problem = fmt.Sprintf("The VM's disk is full: %s of %s. %s", gigabytesText(d.Used), gigabytesText(d.Size), problem)
		}
	})
}

func (a *App) GrowVM(paneID core.ID, gb int) error {
	sp, _, _, ok := a.State.Pane(paneID)
	if !ok {
		return errors.New("the tab is gone")
	}
	have := sp.Sandbox.VM.WithDefaults().DiskGB
	if gb <= have {
		return fmt.Errorf("a disk can grow, never shrink: pick more than %d GB", have)
	}
	sb := sp.Sandbox
	sb.VM.DiskGB = gb
	a.apply(a.now(), core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: sb})
	spaceID := sp.ID
	a.stopVMThen(spaceID, "Stopping the VM to grow its disk…", func() { a.restartSpaceSandboxes(spaceID, paneID) })
	return nil
}

func (a *App) CleanVM(spaceID, paneID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	s := &sandboxStart{sp: startSpace(sp), sb: sp.Sandbox, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	l, name := a.lima(s.det), a.vmName(spaceID)
	a.vmAction(spaceID, "Cleaning up…", func(ctx context.Context) error {
		eng, _, err := a.vmDocker(ctx, l.Socket(name))
		if err != nil {
			return fmt.Errorf("reaching the VM's Docker: %w", err)
		}
		if _, err := eng.Prune(ctx); err != nil {
			return err
		}
		_, err = a.readVMDisk(ctx, s, eng, true)
		return err
	}, func() {
		if paneID != "" {
			a.restartSandboxPane(paneID)
		}
	})
}

func (a *App) ContinueVMFull(paneID core.ID) {
	if a.sbx.diskOK == nil {
		a.sbx.diskOK = map[core.ID]bool{}
	}
	a.sbx.diskOK[paneID] = true
	a.restartSandboxPane(paneID)
}

func (a *App) restartSpaceSandboxes(spaceID, first core.ID) {
	a.restartSandboxPane(first)
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.ID != first && p.Sandbox.Type == core.SandboxVM && !p.Sandbox.Unsandboxed && p.Sandbox.Phase != "" {
					a.restartSandboxPane(p.ID)
				}
			}
		}
	}
}

func (a *App) restartSandboxPane(paneID core.ID) {
	if _, _, _, ok := a.State.Pane(paneID); ok {
		a.apply(a.now(), core.RestartPane{PaneID: paneID})
	}
}

func (a *App) RefreshVMDisk(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || !a.limaThere(a.sbx.detection) {
		return
	}
	s := &sandboxStart{sp: startSpace(sp), sb: sp.Sandbox, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	sock := a.lima(s.det).Socket(a.vmName(spaceID))
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), diskCheckTimeout)
		defer cancel()
		eng, _, err := a.vmDocker(ctx, sock)
		if err == nil {
			_, err = a.readVMDisk(ctx, s, eng, true)
		}
		if err != nil {
			a.post(func() {
				if a.sbx.vm.problem == nil {
					a.sbx.vm.problem = map[core.ID]string{}
				}
				a.sbx.vm.problem[spaceID] = err.Error()
			})
		}
	})
}
