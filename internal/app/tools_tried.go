package app

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ulikunitz/xz"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/toolread"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const triedAt = "/opt/tried"

const tryTimeout = 45 * time.Second

func tryPlatform() tools.Platform {
	if runtime.GOARCH == "amd64" {
		return tools.LinuxX64
	}
	return tools.LinuxArm64
}

type tryOn struct {
	start *sandboxStart
}

func (a *App) tryOnOf(spaceID core.ID) tryOn {
	sp, _ := a.State.Space(spaceID)
	return tryOn{start: &sandboxStart{sp: startSpace(sp), sb: sp.Sandbox, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}}
}

func (a *App) tryTool(ctx context.Context, on tryOn, req toolread.OwnFilesRequest, file, name string, out *toolread.OwnFilesRead) {
	if on.start == nil || on.start.sb.Type == core.SandboxMac {
		out.TriedErr = "not tried: the Mac sandbox would run it on your Mac; bento tries a file only in a container"
		return
	}
	ctx, cancel := context.WithTimeout(ctx, tryTimeout)
	defer cancel()
	s := *on.start
	s.sb.Type = core.SandboxDocker
	eng, _, err := a.sandboxEngine(ctx, &s)
	if err != nil {
		out.TriedErr = triedNoEngine(err)
		return
	}
	img := bentoImage()
	if ok, err := eng.ImageExists(ctx, img); err != nil || !ok {
		out.TriedErr = "not tried: bento's image isn't built on this Mac yet; an agent's first start in Docker builds it"
		return
	}
	dir, err := a.Files.MkdirTemp(filepath.Join(a.sandboxCache(), "tools"), "tried-*")
	if err != nil {
		out.TriedErr = triedNoScratch(err)
		return
	}
	defer func() { _ = a.Files.RemoveAll(dir) }()
	cmd, err := unpackTried(a.Files, file, name, dir, req)
	if err != nil {
		out.TriedErr = "not tried: " + unpackWords(name, err)
		return
	}
	script := `out=$(timeout 15 "$1" --version 2>&1); c=$?
if [ $c -ne 0 ]; then h=$(timeout 15 "$1" --help 2>&1); if [ $? -eq 0 ]; then printf 'help\n%s\n' "$h"; exit 0; fi; printf '%s\n' "$out"; exit $c; fi
printf 'version\n%s\n' "$out"`
	code, answer, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: img, Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{script, "tried", path.Join(triedAt, cmd)},
		Mounts:  []sandbox.Mount{{Kind: sandbox.Bind, Source: dir, Target: triedAt, ReadOnly: true, Why: "the tool being tried, unpacked"}},
		Labels:  map[string]string{sandbox.LabelManaged: "true"},
		Network: "none",
	})
	word := path.Base(cmd)
	switch {
	case err != nil:
		out.TriedErr = triedNoRun(err)
	case code == 0:
		how, rest, _ := strings.Cut(answer, "\n")
		flag := "--version"
		if how == "help" {
			flag = "--help"
		}
		out.Tried = word + " " + flag + " → " + answerHead(rest)
	case code == 124 && strings.TrimSpace(answer) == "":
		out.TriedErr = word + " --version and --help ran past 15 s and said nothing: it may be waiting for input"
	default:
		out.TriedErr = sandboxSaid(word+" --version failed.", word, answer, exitStatus(code))
		out.TriedMissing = missingLibrary(answer)
		if out.TriedMissing != "" {
			out.TriedPackage, out.TriedWhy = a.libraryPackage(out.TriedMissing)
		}
	}
}

func triedNoEngine(err error) string {
	return sentenceThen("not tried: no Docker engine to try it in.", err)
}

func triedNoScratch(err error) string {
	return fileFailed(oswords.Say("not tried: bento couldn't make a scratch folder on this Mac"), err).Error()
}

func triedNoRun(err error) string {
	return sentenceThen("not tried: the container didn't run.", sandboxSaidErr("docker", err))
}

func answerHead(s string) string {
	if l := said.Lines(s); len(l) > 0 {
		return strings.TrimSpace(l[0])
	}
	return "(nothing)"
}

func unpackWords(name string, err error) string {
	switch {
	case errors.Is(err, gzip.ErrHeader), errors.Is(err, gzip.ErrChecksum):
		return "the download isn't a gzip file, as " + path.Base(name) + " says it is"
	case errors.Is(err, zip.ErrFormat):
		return "the download isn't a zip file, as " + path.Base(name) + " says it is"
	}
	return said.Of(err)
}

var loaderRe = regexp.MustCompile(`error while loading shared libraries: ([^:\s]+): cannot open shared object file`)

func missingLibrary(out string) string {
	if m := loaderRe.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

func libraryCandidates(lib string) []string {
	base, ver, _ := strings.Cut(lib, ".so")
	ver = strings.TrimPrefix(ver, ".")
	ver, _, _ = strings.Cut(ver, ".")
	base = strings.ToLower(base)
	name := base
	if ver != "" {
		if c := base[len(base)-1]; c >= '0' && c <= '9' {
			name += "-"
		}
		name += ver
	}
	return []string{name, name + "t64"}
}

func (a *App) libraryPackage(lib string) (pkg, why string) {
	a.catalogue.mu.Lock()
	c := a.catalogue.loaded
	a.catalogue.mu.Unlock()
	if c == nil || c.Debian == nil {
		return "", "bento hasn't read Debian's package list yet (a search of Image and tools reads it), so it can't name the package that has " + lib
	}
	return pickLibraryPackage(lib, func(name string) bool {
		_, err := c.Debian.Lookup(name)
		return err == nil
	})
}

func pickLibraryPackage(lib string, has func(string) bool) (pkg, why string) {
	for _, name := range libraryCandidates(lib) {
		if has(name) {
			return name, "Debian names a library's package after it: " + name + " is " + lib + "'s by its name (bento reads Debian's package list, not which package holds which file)"
		}
	}
	return "", "Debian has no package named after " + lib + ", and bento can't look further: it reads Debian's package list, not the Contents index of which package holds which file"
}

func unpackTried(fsys files.FS, file, name, dir string, req toolread.OwnFilesRequest) (string, error) {
	f, err := fsys.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	cmd := req.Own.Bin
	if cmd == "" {
		cmd = req.Name
	}
	var links [][2]string
	put := func(p string, mode os.FileMode, r io.Reader) error {
		p = stripParts(p, req.Own.Strip)
		if p == "" {
			return nil
		}
		to, ok := insideDir(dir, p)
		if !ok {
			return fmt.Errorf("%s names a path outside its folder: bento doesn't unpack it", p)
		}
		if err := files.UnpackTo(fsys, dir, to); err != nil {
			return err
		}
		if err := fsys.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		w, err := fsys.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_EXCL, mode.Perm()|0o400)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r)
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		return err
	}
	readTar := func(r io.Reader) error {
		tr := tar.NewReader(r)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			switch h.Typeflag {
			case tar.TypeReg:
				if err := put(h.Name, os.FileMode(h.Mode), tr); err != nil {
					return err
				}
			case tar.TypeSymlink:
				links = append(links, [2]string{h.Name, h.Linkname})
			}
		}
	}
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		gz, err := gzip.NewReader(f)
		if err != nil {
			return "", err
		}
		err = readTar(gz)
		if err != nil {
			return "", err
		}
	case strings.HasSuffix(name, ".tar.xz"):
		xr, err := xz.NewReader(f)
		if err != nil {
			return "", err
		}
		if err := readTar(xr); err != nil {
			return "", err
		}
	case strings.HasSuffix(name, ".zip"):
		zr, err := zip.NewReader(f, st.Size())
		if err != nil {
			return "", err
		}
		for _, zf := range zr.File {
			if zf.FileInfo().IsDir() || zf.Mode()&os.ModeSymlink != 0 {
				continue
			}
			rc, err := zf.Open()
			if err != nil {
				return "", err
			}
			err = put(zf.Name, zf.Mode(), rc)
			rc.Close()
			if err != nil {
				return "", err
			}
		}
	case strings.HasSuffix(name, ".gz"):
		gz, err := gzip.NewReader(f)
		if err != nil {
			return "", err
		}
		return cmd, put(cmd, 0o755, gz)
	case strings.HasSuffix(name, ".xz"):
		xr, err := xz.NewReader(f)
		if err != nil {
			return "", err
		}
		return cmd, put(cmd, 0o755, xr)
	default:
		return cmd, put(cmd, 0o755, f)
	}
	for _, l := range links {
		p := stripParts(l[0], req.Own.Strip)
		if to, ok := insideDir(dir, p); ok && p != "" && files.UnpackTo(fsys, dir, to) == nil {
			_ = fsys.MkdirAll(filepath.Dir(to), 0o755)
			_ = fsys.Symlink(l[1], to)
		}
	}
	return triedCommand(fsys, dir, cmd, req.Own.BinPath)
}

func stripParts(p string, n int) string {
	p = strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(p, "./")), "/")
	for range n {
		_, rest, ok := strings.Cut(p, "/")
		if !ok {
			return ""
		}
		p = rest
	}
	return p
}

func insideDir(dir, p string) (string, bool) {
	to := filepath.Join(dir, filepath.FromSlash(p))
	rel, err := filepath.Rel(dir, to)
	return to, err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func triedCommand(fsys files.FS, dir, cmd, binPath string) (string, error) {
	var folders []string
	if binPath != "" {
		folders = []string{binPath}
	} else {
		folders = []string{"bin"}
		if top, err := fsys.ReadDir(dir); err == nil {
			for _, e := range top {
				if e.IsDir() {
					folders = append(folders, path.Join(e.Name(), "bin"))
				}
			}
		}
		folders = append(folders, ".")
	}
	for _, folder := range folders {
		entries, err := fsys.ReadDir(filepath.Join(dir, filepath.FromSlash(folder)))
		if err != nil {
			continue
		}
		var execs []string
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
				continue
			}
			execs = append(execs, e.Name())
		}
		if len(execs) == 0 {
			continue
		}
		pick := execs[0]
		if slices.Contains(execs, cmd) {
			pick = cmd
		}
		return path.Join(folder, pick), nil
	}
	return "", errors.New("no executable file at the top, in bin/ or in a folder's bin/: pick the command below, then download again")
}
