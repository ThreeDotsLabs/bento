package app

import (
	"context"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) macImageStart(caller core.ID, target core.Worktree) *sandboxStart {
	sp, _, p, ok := a.State.Pane(caller)
	if !ok {
		return nil
	}
	sb := a.paneSandbox(sp, p)
	if sb.Type != core.SandboxDocker {
		return nil
	}
	return &sandboxStart{sp: startSpace(sp), wt: target, sb: sb, settings: a.startSettings(caller),
		det: a.sbx.detection, detected: a.sbx.detected, engines: slices.Clone(a.State.Engines)}
}

func (a *App) macImageAhead(ctx context.Context, s *sandboxStart) (bool, error) {
	eng, info, err := a.sandboxEngine(ctx, s)
	if err != nil {
		return false, nil
	}
	ref, build, fp, err := a.sandboxImage(s, expandPath(a.Files, s.sp.Path))
	if err != nil {
		return false, err
	}
	if len(sandbox.Ungranted(s.sb, s.sp, fp, s.settings, sandboxAllowed(s.sp, s.settings))) > 0 {
		return false, nil
	}
	quiet := func(func(*core.PaneSandbox)) {}
	a.freshArgs(ctx, s, build, quiet)
	if err := a.ensureImage(ctx, eng, ref, build, fp, quiet); err != nil {
		return false, err
	}
	var helper helperPlace
	var helperErr error
	filled := make(chan struct{})
	crash.Go("move-ahead-helper", func() {
		defer close(filled)
		helper, helperErr = a.ensureHelper(ctx, eng, info.Arch, ref, s.settings.InstallID)
	})
	img := ref
	if tag, layer := packagesLayer(s.sb, ref); layer != nil {
		if err := a.ensureImage(ctx, eng, tag, layer, "", quiet); err != nil {
			<-filled
			return false, err
		}
		img = tag
	}
	<-filled
	if helperErr != nil {
		return false, helperErr
	}
	if _, err := a.imageUser(ctx, eng, img, s.sb.Image.User, helper, s.settings.InstallID); err != nil {
		return false, err
	}
	if len(s.sb.Toolchains) > 0 {
		if _, _, _, err := a.engineTools(ctx, s, eng, img, info.Arch, quiet); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *sandboxStart) checked(a *App, what, ref string, there bool) {
	if s.forkFrom == "" {
		return
	}
	outcome := "built again: " + ref
	if there {
		outcome = "same: This Mac's engine has " + ref
	}
	a.moveCheckedBy(s.paneID, s.forkFrom)(what+" on This Mac", outcome)
}
