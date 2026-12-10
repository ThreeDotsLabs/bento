package app

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func contextTar(fsys files.FS, dir string) (io.Reader, string, error) {
	var files []string
	err := fsys.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && info.Name() == ".git" {
			return filepath.SkipDir
		}
		if info.Mode().IsRegular() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("reading the build folder %s: %w", dir, err)
	}
	sort.Strings(files)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	h := sha256.New()
	const limit = 64 << 20
	total := int64(0)
	for _, p := range files {
		info, err := fsys.Stat(p)
		if err != nil {
			return nil, "", err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := fsys.ReadFile(p)
		if err != nil {
			return nil, "", err
		}
		total += int64(len(b))
		if total <= limit {
			h.Write([]byte(rel + "\x00"))
			h.Write(b)
		} else {
			fmt.Fprintf(h, "%s\x00%d\x00%d\n", rel, info.Size(), info.ModTime().UnixNano())
		}
		if err := tw.WriteHeader(&tar.Header{Name: filepath.ToSlash(rel), Mode: int64(info.Mode().Perm()), Size: int64(len(b)), ModTime: info.ModTime()}); err != nil {
			return nil, "", err
		}
		if _, err := tw.Write(b); err != nil {
			return nil, "", err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, "", err
	}
	return &buf, hex.EncodeToString(h.Sum(nil))[:16], nil
}

func (a *App) planText(sp core.Space, wt core.Worktree) string {
	if p, ok := a.sbx.plans[wt.ID]; ok {
		return p.Text()
	}
	return "Start an agent in this worktree to see the exact container bento asks for."
}

const firewallBuilt = true

const noLAN = "The rules of No local network weren't put in place."

func (a *App) installFirewall(ctx context.Context, eng sandbox.Engine, id, img string, fw sandbox.Firewall, f sandbox.Facts, watch string) error {
	args := []string{"firewall", "--bento-port", strconv.Itoa(fw.BentoPort)}
	for _, e := range fw.Exceptions {
		args = append(args, "--except", e)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	run := sandbox.OneShot{
		Image: img, User: "0:0", Entrypoint: []string{sandbox.Helper}, Cmd: args,
		Mounts:  []sandbox.Mount{sandbox.HelperMount(f.HelperVolume)},
		Network: "container:" + id, CapAdd: []string{"NET_ADMIN"},
		Labels: map[string]string{sandbox.LabelOwner: f.InstallID, sandbox.LabelSpace: string(f.SpaceID), sandbox.LabelPane: string(f.PaneID), sandbox.LabelKind: sandbox.KindFirewall},
	}
	if watch == "" {
		code, out, err := eng.RunOnce(ctx, run)
		if err != nil {
			return failedThen(noLAN, sandboxSaidErr("docker", err))
		}
		if code != 0 {
			return errors.New(noLAN + " " + helperExit(code, out))
		}
		return nil
	}
	run.Cmd = append(run.Cmd, "--watch", watch)
	sidecar, err := eng.RunDetached(ctx, run)
	if err != nil {
		return failedThen(noLAN, sandboxSaidErr("docker", err))
	}
	for {
		out, _ := eng.Logs(ctx, sidecar)
		if strings.Contains(out, firewallInstalled) {
			return nil
		}
		st, err := eng.Inspect(ctx, sidecar)
		if err != nil || !st.Running {
			out, _ = eng.Logs(ctx, sidecar)
			_ = eng.Remove(context.WithoutCancel(ctx), sidecar)
			if err != nil {
				return failedThen(noLAN, sandboxSaidErr("docker", err))
			}
			return errors.New(noLAN + " " + helperExit(st.ExitCode, out))
		}
		select {
		case <-ctx.Done():
			_ = eng.Remove(context.WithoutCancel(ctx), sidecar)
			return errors.New("The rules of No local network weren't put in place within a minute.")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

const firewallInstalled = "bento-firewall: installed:"
