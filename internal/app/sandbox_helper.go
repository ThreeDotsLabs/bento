package app

import (
	"bytes"
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/cnf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/helperbin"
)

type helperPlace struct {
	dir    string
	volume string
	bin    []byte
}

func (a *App) ensureHelper(ctx context.Context, eng sandbox.Engine, arch, image, owner string) (helperPlace, error) {
	dir := a.Sandbox.HelperDir
	if dir == "" {
		var err error
		dir, err = once(&a.sbx.flight, "helper:"+arch, func() (string, error) {
			return helperbin.Install(a.Files, filepath.Join(a.sandboxCache(), "helper"), arch)
		})
		if err != nil {
			return helperPlace{}, helperNotInstalled(err)
		}
	}
	bin, err := a.Files.ReadFile(filepath.Join(dir, helperbin.Name))
	if err != nil {
		return helperPlace{}, fileFailed(oswords.Say("Bento couldn't read bento-agent on this Mac"), err)
	}
	h := helperPlace{dir: dir, volume: sandbox.HelperVolume(owner, arch, bin), bin: bin}
	_, err = once(&a.sbx.flight, engineKey(eng, "helper-volume:"+h.volume), func() (struct{}, error) {
		return struct{}{}, a.fillHelperVolume(ctx, eng, h, image, owner)
	})
	return h, err
}

func (a *App) fillHelperVolume(ctx context.Context, eng sandbox.Engine, h helperPlace, image, owner string) error {
	labels := map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: owner, sandbox.LabelKind: sandbox.KindHelper}
	created, err := eng.EnsureVolume(ctx, h.volume, labels)
	if err != nil {
		return failedThen("Bento couldn't make bento-agent's volume.", sandboxSaidErr("docker", err))
	}
	if !created {
		return nil
	}
	archive, err := helperbin.Archive(sandbox.VolumeArchiveDir, h.bin, cnf.Dir)
	if err == nil {
		err = sandboxSaidErr("docker", eng.WriteVolume(ctx, h.volume, image, bytes.NewReader(archive)))
	}
	if err != nil {
		_ = eng.RemoveVolume(context.WithoutCancel(ctx), h.volume)
		return failedThen("Bento couldn't put bento-agent into its volume.", err)
	}
	a.background(func() { removeOldHelpers(eng, owner, h.volume) })
	return nil
}

func (a *App) refillHelper(ctx context.Context, eng sandbox.Engine, h helperPlace, image, owner string) error {
	if err := eng.RemoveVolume(ctx, h.volume); err != nil {
		return failedThen("Bento couldn't remove bento-agent's volume to write it again.", sandboxSaidErr("docker", err))
	}
	_, err := once(&a.sbx.flight, engineKey(eng, "helper-volume:"+h.volume), func() (struct{}, error) {
		return struct{}{}, a.fillHelperVolume(ctx, eng, h, image, owner)
	})
	return err
}

func removeOldHelpers(eng sandbox.Engine, owner, current string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d, err := eng.DiskUsage(ctx)
	if err != nil {
		log.Printf("sandbox: listing old helper volumes: %v", err)
		return
	}
	for _, v := range d.Volumes {
		if v.Name == current || v.Labels[sandbox.LabelKind] != sandbox.KindHelper || v.Labels[sandbox.LabelOwner] != owner {
			continue
		}
		_ = eng.RemoveVolume(ctx, v.Name)
	}
}
