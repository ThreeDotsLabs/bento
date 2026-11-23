package app

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/gpuprobe"
)

func (a *App) startGPU(ctx context.Context, s *sandboxStart, eng sandbox.Engine, info detect.Engine, image, helperVolume string) (sandbox.GPU, string) {
	if s.sb.Type == core.SandboxDocker && !info.NativeLinux {
		return sandbox.GPU{}, sandbox.GPUDockerOnMac
	}
	done := s.step("GPU")
	gpu, why, err := gpuprobe.Detect(ctx, eng, gpuprobe.Probe{
		Image: image, HelperVolume: helperVolume, Toolkit: info.NVIDIAToolkit,
		Labels: map[string]string{
			sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID,
			sandbox.LabelSpace: string(s.sp.ID), sandbox.LabelPane: string(s.paneID), sandbox.LabelKind: "gpu-probe",
		},
	})
	done(nil)
	if err != nil {
		why = err.Error()
	}
	report := sandbox.GPUReport{At: a.now(), Found: gpu, Why: why}
	t := s.sb.Type
	a.post(func() {
		if a.sbx.gpu == nil {
			a.sbx.gpu = map[core.SandboxType]sandbox.GPUReport{}
		}
		a.sbx.gpu[t] = report
	})
	return gpu, why
}

func (a *App) SandboxGPU(t core.SandboxType) sandbox.GPUReport {
	r := a.sbx.gpu[t]
	switch t {
	case core.SandboxDocker:
		if e, ok := a.gpuEngine(); ok && !e.NativeLinux {
			r.Unreachable = sandbox.GPUDockerOnMac
		}
	case core.SandboxVM:
		if !r.Found.Available() {
			r.Unreachable = sandbox.GPUVMOnMac
		}
	}
	return r
}

func (a *App) gpuEngine() (detect.Engine, bool) {
	if a.Sandbox.Engine != nil {
		return a.Sandbox.EngineInfo, true
	}
	return a.sbx.detection.Engine(a.State.Sandboxing.Engine)
}
