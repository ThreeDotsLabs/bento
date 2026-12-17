package runtimes

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

func DotNetRoot(env server.Env, mac string) (string, error) {
	fsys := env.Files
	from := append([]string{mac}, otherDotNets(env, mac)...)
	for _, g := range Installed(fsys, env.DataDir) {
		if g.Kind == server.DotNet {
			from = append(from, dirOf(env.DataDir, g.Runtime))
		}
	}
	if len(from) == 1 || env.DataDir == "" {
		return mac, nil
	}
	root := filepath.Join(Dir(env.DataDir), "dotnet-root")
	if err := fsys.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	if err := copyDotNet(fsys, filepath.Join(mac, "dotnet"), filepath.Join(root, "dotnet")); err != nil {
		return "", err
	}
	for _, p := range []string{"sdk", "host/fxr", "shared/*", "packs/*", "sdk-manifests", "templates"} {
		if err := linkVersions(fsys, root, p, from); err != nil {
			return "", err
		}
	}
	return root, nil
}

func otherDotNets(env server.Env, mac string) []string {
	places := []string{"/usr/local/share/dotnet", "/usr/share/dotnet", "/usr/lib/dotnet"}
	if env.Home != "" {
		places = append(places, filepath.Join(env.Home, ".dotnet"), filepath.Join(env.Home, ".local", "share", "mise", "dotnet-root"))
	}
	var out []string
	for _, p := range places {
		if sdks, _ := env.Files.Glob(filepath.Join(p, "sdk", "*")); len(sdks) > 0 && p != mac {
			out = append(out, p)
		}
	}
	return out
}

func linkVersions(fsys files.FS, root, p string, from []string) error {
	old, _ := fsys.Glob(filepath.Join(root, p, "*"))
	for _, l := range old {
		if _, err := fsys.Stat(l); err != nil {
			_ = fsys.Remove(l)
		}
	}
	for _, src := range from {
		entries, _ := fsys.Glob(filepath.Join(src, p, "*"))
		for _, e := range entries {
			rel, err := filepath.Rel(src, e)
			if err != nil {
				return err
			}
			link := filepath.Join(root, rel)
			if _, err := fsys.Lstat(link); err == nil {
				continue
			}
			if err := fsys.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				return err
			}
			if err := fsys.Symlink(e, link); err != nil {
				return fmt.Errorf("linking %s: %w", rel, err)
			}
		}
	}
	return nil
}

func copyDotNet(fsys files.FS, from, to string) error {
	src, err := fsys.Stat(from)
	if err != nil {
		return err
	}
	if dst, err := fsys.Stat(to); err == nil && dst.Size() == src.Size() && !dst.ModTime().Before(src.ModTime()) {
		return nil
	}
	in, err := fsys.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	part := to + ".part"
	out, err := fsys.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return fsys.Rename(part, to)
}
