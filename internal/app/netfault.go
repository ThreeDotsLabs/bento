package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

const netCheckTimeout = 30 * time.Second

type netLimitsFailed struct {
	fault core.NetFault
	words string
	err   error
}

func (e netLimitsFailed) Error() string { return e.words }
func (e netLimitsFailed) Unwrap() error { return e.err }

func netFaultIn(err error) *core.NetFault {
	var f netLimitsFailed
	if errors.As(err, &f) {
		return &f.fault
	}
	return nil
}

func (a *App) netLimitsWent(s *sandboxStart, info detect.Engine, notFound []string, err error) error {
	var failed rulesFailed
	if err != nil && !errors.As(err, &failed) {
		return err
	}
	if err == nil {
		a.post(func() {
			a.noteNetFilter(s.sb.Type, info, nil, false)
			_, _, p, ok := a.State.Pane(s.paneID)
			if !ok || a.sbx.gen[s.paneID] != s.gen || len(notFound) == 0 {
				return
			}
			ps := p.Sandbox
			ps.NotFound = notFound
			a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
		})
		return nil
	}
	fault := a.netFaultOf(failed, s.sb.Type, info, s.det)
	if fault.CantFilter() {
		a.post(func() { a.noteNetFilter(s.sb.Type, info, &fault, false) })
	}
	words := fault.Words(s.sp.Name, s.sb.Net())
	if _, ok := fault.FixWords(); !ok && fault.Said != "" {
		words += " " + fault.Said
	}
	return netLimitsFailed{fault: fault, words: words, err: err}
}

func (a *App) netFaultOf(e rulesFailed, t core.SandboxType, info detect.Engine, det detect.Detection) core.NetFault {
	f := core.NetFault{Why: e.why, Said: e.said, Engine: info.Name, VM: t == core.SandboxVM, MacSandbox: det.Mac.Available}
	if f.CantFilter() && !f.VM {
		f.Fix = netFix(a.Files, info)
	}
	return f
}

func netFix(fsys files.FS, info detect.Engine) core.NetFix {
	ownLinux := !info.NativeLinux || info.Name == "Docker Desktop"
	if ownLinux {
		if info.Name == "" || info.Name == "Docker" {
			return core.NetFixUnknown
		}
		return core.NetFixEngine
	}
	if !strings.HasPrefix(info.Endpoint, "unix://") {
		return core.NetFixUnknown
	}
	release, err := fsys.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return core.NetFixUnknown
	}
	const modules = "/lib/modules"
	running := filepath.Join(modules, strings.TrimSpace(string(release)))
	if _, err := fsys.Stat(running); err != nil {
		if others, err := fsys.ReadDir(modules); err == nil && len(others) > 0 {
			return core.NetFixRestart
		}
		return core.NetFixUnknown
	}
	if _, err := fsys.Stat("/sys/module/nf_tables"); err == nil {
		return core.NetFixUnknown
	}
	if found, err := fsys.Glob(filepath.Join(running, "kernel/net/netfilter/nf_tables.ko*")); err == nil && len(found) > 0 {
		return core.NetFixLoad
	}
	builtin, err := fsys.ReadFile(filepath.Join(running, "modules.builtin"))
	if err != nil || strings.Contains(string(builtin), "/nf_tables.ko") {
		return core.NetFixUnknown
	}
	return core.NetFixKernel
}

func countNetFault(err error, f *core.NetFault) error {
	if f == nil {
		return err
	}
	return analytics.WrapFailure(err, netFaultCounters[f.Why])
}

var netFaultCounters = map[core.NetFaultWhy]func(*reportpb.Usage){
	core.NetNoFilter:     func(u *reportpb.Usage) { u.Sandboxes.StartFailed.NetworkFilterMissing++ },
	core.NetFilterSilent: func(u *reportpb.Usage) { u.Sandboxes.StartFailed.NetworkFilterSilent++ },
	core.NetRulesRefused: func(u *reportpb.Usage) { u.Sandboxes.StartFailed.NetworkLimitsRefused++ },
}

func netFilterKey(e detect.Engine) string { return e.Endpoint + " " + e.Version }

func (a *App) noteNetFilter(t core.SandboxType, info detect.Engine, fault *core.NetFault, asked bool) {
	if t != core.SandboxDocker {
		return
	}
	if a.sbx.netFilter == nil {
		a.sbx.netFilter = map[string]sandbox.NetFilterReport{}
	}
	key := netFilterKey(info)
	was := a.sbx.netFilter[key]
	a.sbx.netFilter[key] = sandbox.NetFilterReport{At: a.now(), Fault: fault, Again: asked && was.Fault != nil && fault != nil}
}

func (a *App) NetFilter() sandbox.NetFilterReport {
	e, ok := a.gpuEngine()
	if !ok {
		return sandbox.NetFilterReport{}
	}
	if a.Sandbox.Engine == nil && !e.Running {
		return sandbox.NetFilterReport{}
	}
	r := a.sbx.netFilter[netFilterKey(e)]
	r.Checking = a.sbx.netChecking[netFilterKey(e)]
	return r
}

func (a *App) CheckNetFilter(asked bool) {
	e, ok := a.gpuEngine()
	if !ok || !a.firewallReady() {
		return
	}
	key := netFilterKey(e)
	if a.sbx.netChecking[key] {
		return
	}
	if a.sbx.netChecking == nil {
		a.sbx.netChecking = map[string]bool{}
	}
	a.sbx.netChecking[key] = true
	s := &sandboxStart{sb: core.Sandbox{Type: core.SandboxDocker}, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
	a.background(func() {
		var info detect.Engine
		var fault *core.NetFault
		known := false
		defer a.post(func() {
			delete(a.sbx.netChecking, key)
			if known {
				a.noteNetFilter(core.SandboxDocker, info, fault, asked)
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), netCheckTimeout)
		defer cancel()
		eng, found, err := a.sandboxEngine(ctx, s)
		if err != nil {
			return
		}
		info = found
		if there, err := eng.ImageExists(ctx, image.Tag()); err != nil || !there {
			return
		}
		helper, err := a.ensureHelper(ctx, eng, info.Arch, image.Tag(), s.settings.InstallID)
		if err != nil {
			return
		}
		code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
			Image: image.Tag(), User: "0:0", Entrypoint: []string{sandbox.Helper}, Cmd: []string{"firewall", "--check"},
			Mounts: []sandbox.Mount{sandbox.HelperMount(helper.volume)}, CapAdd: []string{"NET_ADMIN"},
			Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID, sandbox.LabelKind: "network-check"},
		})
		switch why := rulesWhy(code); {
		case err != nil:
		case code == 0:
			known = true
		case why != core.NetRulesRefused:
			f := a.netFaultOf(rulesFailed{why: why, said: helperExit(code, out)}, core.SandboxDocker, info, s.det)
			known, fault = true, &f
		}
	})
}
