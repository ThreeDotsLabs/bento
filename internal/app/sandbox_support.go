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
	"io/fs"
	"net/netip"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
)

func contextTar(fsys files.FS, main, dir string) (io.Reader, string, error) {
	realMain := main
	if real, err := fsys.EvalSymlinks(main); err == nil {
		realMain = real
	}
	base, err := filepath.Rel(realMain, dir)
	if err != nil || !filepath.IsLocal(base) {
		realMain = main
		if base, err = filepath.Rel(main, dir); err != nil || !filepath.IsLocal(base) {
			return nil, "", fmt.Errorf("reading the build folder %s: it isn't inside %s", dir, main)
		}
	}
	or, err := fsys.OpenRoot(realMain)
	if err != nil {
		return nil, "", fmt.Errorf("reading the build folder %s: %w", dir, err)
	}
	root, err := files.Fence(or)
	if err != nil {
		or.Close()
		return nil, "", fmt.Errorf("reading the build folder %s: %w", dir, err)
	}
	defer root.Close()
	var names []string
	var walk func(rel string) error
	walk = func(rel string) error {
		entries, err := files.ReadDirIn(root, filepath.Join(base, rel))
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := filepath.Join(rel, e.Name())
			switch {
			case e.IsDir() && e.Name() == ".git":
			case e.IsDir():
				if err := walk(p); err != nil {
					return err
				}
			case e.Type().IsRegular():
				names = append(names, p)
			}
		}
		return nil
	}
	if err := walk("."); err != nil {
		return nil, "", fmt.Errorf("reading the build folder %s: %w", dir, err)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	h := sha256.New()
	const limit = 64 << 20
	total := int64(0)
	for _, rel := range names {
		info, b, err := readHeld(root, filepath.Join(base, rel))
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

const maxHeldFile = 1 << 30

func readHeld(r files.Root, name string) (fs.FileInfo, []byte, error) {
	f, err := r.Open(name)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, &fs.PathError{Op: "read", Path: name, Err: files.ErrFenced}
	}
	b, err := files.ReadAllMax(f, name, maxHeldFile)
	return info, b, err
}

func (a *App) planText(sp core.Space, wt core.Worktree) string {
	if p, ok := a.sbx.plans[wt.ID]; ok {
		return p.Text()
	}
	return "Start an agent in this worktree to see the exact container bento asks for."
}

const firewallBuilt = true

func noLAN(fw sandbox.Firewall) string {
	return "The rules of " + sandbox.NetworkName(fw.Mode) + " weren't put in place."
}

func (a *App) installFirewall(ctx context.Context, eng sandbox.Engine, id, img string, fw sandbox.Firewall, f sandbox.Facts, watch string) ([]string, error) {
	notFound, err := a.putFirewall(ctx, eng, id, img, fw, f, watch)
	return notFound, core.OnRow("sandbox.network", err)
}

type rulesFailed struct {
	why  core.NetFaultWhy
	said string
	err  error
}

func (e rulesFailed) Error() string { return e.err.Error() }
func (e rulesFailed) Unwrap() error { return e.err }

func rulesWhy(code int) core.NetFaultWhy {
	switch code {
	case sandbox.ExitNoFilter:
		return core.NetNoFilter
	case sandbox.ExitFilterSilent:
		return core.NetFilterSilent
	}
	return core.NetRulesRefused
}

func namesNotFound(out string) []string {
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), strings.TrimSpace(sandbox.FirewallNotFound)); ok {
			names = append(names, strings.TrimSpace(name))
		}
	}
	return names
}

func unreadAddress(addrs []string) string {
	anywhere := netip.MustParseAddr("192.0.2.1")
	for _, a := range addrs {
		if _, ok := netgate.ParseTarget(a, anywhere, func(string) ([]netip.Addr, error) { return []netip.Addr{anywhere}, nil }); !ok {
			return a
		}
	}
	return ""
}

func (a *App) putFirewall(ctx context.Context, eng sandbox.Engine, id, img string, fw sandbox.Firewall, f sandbox.Facts, watch string) ([]string, error) {
	if bad := unreadAddress(fw.Exceptions); bad != "" {
		return nil, fmt.Errorf("Let through has %q, which isn't an address bento can read.", bad)
	}
	args := fw.Args()
	noLAN := noLAN(fw)
	engineFailed := func(err error) error {
		said := sandboxSaidErr("docker", err)
		return rulesFailed{core.NetRulesRefused, strings.TrimSpace(sentenceThen("", said)), failedThen(noLAN, said)}
	}
	ended := func(code int, out string) error {
		said := helperExit(code, out)
		return rulesFailed{rulesWhy(code), said, errors.New(noLAN + " " + said)}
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
			return nil, engineFailed(err)
		}
		if code != 0 {
			return nil, ended(code, out)
		}
		return namesNotFound(out), nil
	}
	run.Cmd = append(run.Cmd, "--watch", watch)
	sidecar, err := eng.RunDetached(ctx, run)
	if err != nil {
		return nil, engineFailed(err)
	}
	for {
		out, logErr := eng.Logs(ctx, sidecar)
		if strings.Contains(out, sandbox.FirewallInstalled) {
			return namesNotFound(out), nil
		}
		st, err := eng.Inspect(ctx, sidecar)
		if err != nil || !st.Running {
			out, _ = eng.Logs(ctx, sidecar)
			_ = eng.Remove(context.WithoutCancel(ctx), sidecar)
			if err != nil && ctx.Err() == nil {
				return nil, engineFailed(err)
			}
			if err == nil {
				return nil, ended(st.ExitCode, out)
			}
		}
		select {
		case <-ctx.Done():
			_ = eng.Remove(context.WithoutCancel(ctx), sidecar)
			late := "The rules of " + sandbox.NetworkName(fw.Mode) + " weren't put in place within a minute."
			said := "bento-agent said nothing for a minute."
			switch why := helperSaid(out); {
			case logErr != nil && !errors.Is(logErr, context.DeadlineExceeded):
				said = strings.TrimSpace(sentenceThen("", sandboxSaidErr("docker", logErr)))
			case why != "":
				said = why
			}
			return nil, rulesFailed{core.NetRulesRefused, said, errors.New(late + " " + said)}
		case <-time.After(100 * time.Millisecond):
		}
	}
}
