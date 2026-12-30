package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type remoteFiles interface {
	ListDir(ctx context.Context, path string) ([]remenv.FileInfo, error)
	ReadFileAt(ctx context.Context, path string, offset int64) ([]byte, int64, error)
	WriteFile(ctx context.Context, path string, data []byte, mode fs.FileMode) error
	MakeDir(ctx context.Context, path string) error
	StatFile(ctx context.Context, path string, lstat bool) (remenv.FileInfo, error)
	RenameFile(ctx context.Context, from, to string) error
}

type remoteFilesWhole interface {
	remoteFiles
	SeedInto(ctx context.Context, path string, bundle io.Reader, sum string, sent func(int64)) error
}

const memoryFileCap = 1 << 20

const memoryFiles = 200

func readRemote(ctx context.Context, api remoteFiles, p string) ([]byte, error) {
	var out []byte
	for {
		data, total, err := api.ReadFileAt(ctx, p, int64(len(out)))
		if err != nil {
			return nil, err
		}
		heardFrom(ctx)
		out = append(out, data...)
		if len(data) == 0 || int64(len(out)) >= total {
			return out, nil
		}
	}
}

func keptName(name, from string, n int) string {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext) + ".from-" + safePart(from)
	if n > 1 {
		base += "-" + strconv.Itoa(n)
	}
	return base + ext
}

func safePart(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 || r == ':' {
			return '-'
		}
		return r
	}, s)
}

func (a *App) mergeMemoryFromRemEnv(ctx context.Context, api remoteFiles, dir string, m *macFolder, mac, from string) error {
	_, err := a.mergeMemoryOver(ctx, api, dir, m, mac, from, nil)
	return err
}

func (a *App) mergeMemoryOver(ctx context.Context, api remoteFiles, dir string, m *macFolder, mac, from string, ours map[string][32]byte) (map[string][32]byte, error) {
	wrote := map[string][32]byte{}
	list, err := api.ListDir(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return wrote, nil
	}
	if err != nil {
		return wrote, err
	}
	n := 0
	for _, fi := range list {
		if !fi.Mode.IsRegular() || !remEnvFileName.MatchString(fi.Name) || fi.Size > memoryFileCap {
			continue
		}
		if n++; n > memoryFiles {
			return wrote, nil
		}
		data, err := readRemote(ctx, api, path.Join(dir, fi.Name))
		if err != nil {
			return wrote, err
		}
		if err := m.MkdirAll(mac); err != nil {
			return wrote, err
		}
		p, err := addMemoryFileOver(m, mac, fi.Name, from, data, ours)
		if err != nil {
			return wrote, err
		}
		if p != "" {
			wrote[p] = sha256.Sum256(data)
		}
	}
	return wrote, nil
}

func addMemoryFile(m *macFolder, dir, name, from string, data []byte) error {
	_, err := addMemoryFileOver(m, dir, name, from, data, nil)
	return err
}

func addMemoryFileOver(m *macFolder, dir, name, from string, data []byte, ours map[string][32]byte) (string, error) {
	p := filepath.Join(dir, name)
	for n := 0; n < 100; n++ {
		if n > 0 {
			p = filepath.Join(dir, keptName(name, from, n))
		}
		have, err := m.ReadFile(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return p, m.WriteFile(p, data)
		case err != nil:
			return "", err
		case bytes.Equal(have, data):
			return "", nil
		}
		if sum, ok := ours[p]; ok && sum == sha256.Sum256(have) {
			return p, m.WriteFile(p, data)
		}
	}
	return "", errors.New("too many copies of " + name + " in " + dir)
}

func (a *App) sendSessionTree(ctx context.Context, api remoteFilesWhole, m *macFolder, mac, dir, from string) error {
	es, err := m.ReadDir(mac)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	there := map[string]int64{}
	if list, err := api.ListDir(ctx, dir); err == nil {
		for _, fi := range list {
			there[fi.Name] = fi.Size
		}
	}
	for _, e := range es {
		info, err := e.Info()
		switch {
		case err != nil || !remEnvFileName.MatchString(e.Name()):
			continue
		case info.IsDir():
			if err := a.sendSessionTree(ctx, api, m, filepath.Join(mac, e.Name()), path.Join(dir, e.Name()), from); err != nil {
				return err
			}
			continue
		case !info.Mode().IsRegular() || info.Size() > maxCopiedFile:
			continue
		}
		data, err := m.ReadFile(filepath.Join(mac, e.Name()))
		if err != nil {
			return err
		}
		to := e.Name()
		if size, ok := there[to]; ok {
			have, err := readRemote(ctx, api, path.Join(dir, to))
			switch {
			case err != nil:
				return err
			case bytes.Equal(have, data):
				continue
			case size < int64(len(data)) && bytes.HasPrefix(data, have):
			default:
				to = ""
				for k := 1; to == ""; k++ {
					name := keptName(e.Name(), from, k)
					if _, taken := there[name]; !taken {
						to = name
					}
				}
			}
		}
		if err := api.MakeDir(ctx, dir); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := writeRemoteWhole(ctx, api, path.Join(dir, to), data, nil); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) mergeMemoryToRemEnv(ctx context.Context, api remoteFiles, m *macFolder, mac, dir, from string) error {
	es, err := m.ReadDir(mac)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	there := map[string]bool{}
	if list, err := api.ListDir(ctx, dir); err == nil {
		for _, fi := range list {
			there[fi.Name] = true
		}
	}
	n := 0
	for _, e := range es {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || !remEnvFileName.MatchString(e.Name()) || info.Size() > memoryFileCap {
			continue
		}
		if n++; n > memoryFiles {
			return nil
		}
		data, err := m.ReadFile(filepath.Join(mac, e.Name()))
		if err != nil {
			return err
		}
		to := e.Name()
		for k := 1; there[to]; k++ {
			have, err := readRemote(ctx, api, path.Join(dir, to))
			if err == nil && bytes.Equal(have, data) {
				to = ""
				break
			}
			to = keptName(e.Name(), from, k)
		}
		if to == "" {
			continue
		}
		if err := api.MakeDir(ctx, dir); err != nil {
			return err
		}
		if err := api.WriteFile(ctx, path.Join(dir, to), data, 0o600); err != nil {
			return err
		}
		there[to] = true
	}
	return nil
}

const apartTail = 4 << 10

func (a *App) wentApart(ctx context.Context, api remoteFiles, m *macFolder, p, mac string, have, there int64) (bool, error) {
	overlap := min(have, there)
	n := min(overlap, apartTail)
	if n == 0 {
		return false, nil
	}
	f, err := m.Open(mac)
	if err != nil {
		return false, err
	}
	defer f.Close()
	ours := make([]byte, n)
	if _, err := f.ReadAt(ours, overlap-n); err != nil {
		return false, err
	}
	data, total, err := api.ReadFileAt(ctx, p, overlap-n)
	if err != nil {
		return false, err
	}
	if total < overlap {
		return true, nil
	}
	return !bytes.HasPrefix(data, ours), nil
}

func keptSuffix(from string) string { return ".from-" + safePart(from) + ".kept" }

func contentHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func (a *App) takeThereKeepMac(ctx context.Context, api remoteFiles, m *macFolder, p, mac, from string) error {
	ours, err := m.ReadFile(mac)
	if err != nil {
		return err
	}
	k := mac + "." + contentHash(ours) + ".kept"
	if _, err := m.Lstat(k); errors.Is(err, fs.ErrNotExist) {
		if err := m.WriteFile(k, ours); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	there, err := readRemote(ctx, api, p)
	if err != nil {
		return err
	}
	if err := m.WriteFile(mac, there); err != nil {
		return err
	}
	if a.MoveLog != nil {
		a.MoveLog.Record(MoveLogEntry{At: a.now(), Step: "conversation went apart", Outcome: "ok",
			FromPlace: from, FromPath: p, ToPlace: core.ThisMac, ToPath: mac, Kept: k})
	}
	return nil
}

func (a *App) keepApart(ctx context.Context, api remoteFiles, m *macFolder, p, mac, from string) error {
	k := mac + keptSuffix(from)
	data, err := readRemote(ctx, api, p)
	if err != nil {
		return err
	}
	if have, err := m.ReadFile(k); err == nil && contentHash(have) == contentHash(data) {
		return nil
	}
	return m.WriteFile(k, data)
}

func keepThereApart(ctx context.Context, api remoteFiles, p string, b []byte, place string) error {
	st, err := api.StatFile(ctx, p, true)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode.IsRegular() || st.Size == 0 {
		return nil
	}
	if st.Size <= int64(len(b)) {
		n := min(st.Size, apartTail)
		data, _, err := api.ReadFileAt(ctx, p, st.Size-n)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(data, b[st.Size-n:st.Size]) {
			return nil
		}
	}
	to, err := freeKeptName(ctx, api, p, place)
	if err != nil {
		return err
	}
	return api.RenameFile(ctx, p, to)
}

func freeKeptName(ctx context.Context, api remoteFiles, p, place string) (string, error) {
	for n := 1; ; n++ {
		to := p + keptSuffix(place)
		if n > 1 {
			to = p + ".from-" + safePart(place) + "." + strconv.Itoa(n) + ".kept"
		}
		_, err := api.StatFile(ctx, to, true)
		if errors.Is(err, fs.ErrNotExist) {
			return to, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func (a *App) bringMemoryFromRemEnv(ctx context.Context, h core.RemEnv, c remEnvCopy, dst string) error {
	if c.codex {
		return nil
	}
	home, err := a.macClaudeHome()
	if err != nil {
		return err
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return err
	}
	defer release()
	m, err := openMacFolder(a.Files, filepath.Join(home, "projects"))
	if err != nil {
		return err
	}
	defer m.Close()
	return a.mergeMemoryFromRemEnv(ctx, api, path.Join(c.cfg, "projects", c.folder, "memory"), m, filepath.Join(home, "projects", sandbox.ProjectDirName(dst), "memory"), h.Name)
}

func (a *App) sameThere(ctx context.Context, api remoteFiles, m *macFolder, p, mac string) (bool, error) {
	f, err := m.Open(mac)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var here []byte
	var at int64
	for {
		there, total, err := api.ReadFileAt(ctx, p, at)
		if err != nil {
			return false, err
		}
		heardFrom(ctx)
		if cap(here) < len(there) {
			here = make([]byte, len(there))
		}
		here = here[:len(there)]
		if _, err := io.ReadFull(f, here); errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		} else if err != nil {
			return false, err
		}
		if !bytes.Equal(there, here) {
			return false, nil
		}
		at += int64(len(there))
		if len(there) == 0 || at >= total {
			return macEnded(f)
		}
	}
}

func macEnded(f io.Reader) (bool, error) {
	var one [1]byte
	n, err := f.Read(one[:])
	if n > 0 {
		return false, nil
	}
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, err
}
