package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

type remEnvFiles struct {
	files.FS
	dir  *remEnvDir
	link func() remenv.Link

	clients  *remEnvClients
	askedGit func(remEnv core.ID)

	mu            sync.Mutex
	noRun, noMany map[core.ID]bool
}

var (
	_ files.FS             = (*remEnvFiles)(nil)
	_ gitcmd.Elsewhere     = (*remEnvFiles)(nil)
	_ gitcmd.RunsElsewhere = (*remEnvFiles)(nil)
	_ files.ManyReader     = (*remEnvFiles)(nil)
)

func newRemEnvFiles(fsys files.FS, link func() remenv.Link) *remEnvFiles {
	dir := &remEnvDir{}
	return &remEnvFiles{FS: fsys, dir: dir, link: link, clients: &remEnvClients{link: link, dir: dir}}
}

type remEnvDir struct {
	mu      sync.Mutex
	remEnvs map[core.ID]core.RemEnv
}

func (d *remEnvDir) get(id core.ID) (core.RemEnv, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	h, ok := d.remEnvs[id]
	return h, ok
}

func (d *remEnvDir) set(list []core.RemEnv) {
	m := make(map[core.ID]core.RemEnv, len(list))
	for _, h := range list {
		m[h.ID] = h
	}
	d.mu.Lock()
	d.remEnvs = m
	d.mu.Unlock()
}

const fileCall = 30 * time.Second

func (r *remEnvFiles) on(name string) (remenv.API, string, bool, error) {
	id, remote, ok, err := remenv.RemEnvPathOf(name)
	if err != nil {
		return nil, "", true, err
	}
	if !ok {
		return nil, "", false, nil
	}
	h, known := r.dir.get(core.ID(id))
	if !known {
		return nil, "", true, fmt.Errorf("%s: %w: %w", name, remenv.ErrRemEnvGone, remenv.ErrLinkLost)
	}
	api, _, err := r.clients.use(h)
	if err != nil {
		return nil, "", true, fmt.Errorf("%s is on %s, which doesn't answer: %v: %w", name, h.Name, err, remenv.ErrLinkLost)
	}
	return api, remote, true, nil
}

func (r *remEnvFiles) RenamesIntoTrash(name string) bool {
	id, _, ok := remEnvSplit(name)
	if !ok {
		return false
	}
	h, known := r.dir.get(core.ID(id))
	return known && h.Revision >= remenvapi.SetAsideSince
}

func (r *remEnvFiles) drop(_ string, err error) error {
	return err
}

func callCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), fileCall)
}

func (r *remEnvFiles) ReadFile(name string) ([]byte, error) {
	api, remote, ok, err := r.on(name)
	if !ok {
		return r.FS.ReadFile(name)
	}
	if err != nil {
		return nil, err
	}
	ctx, cancel := callCtx()
	defer cancel()
	b, err := api.ReadFile(ctx, remote)
	return b, r.drop(name, err)
}

func (r *remEnvFiles) WriteFile(name string, data []byte, perm fs.FileMode) error {
	api, remote, ok, err := r.on(name)
	if !ok {
		return r.FS.WriteFile(name, data, perm)
	}
	if err != nil {
		return err
	}
	ctx, cancel := callCtx()
	defer cancel()
	return r.drop(name, api.WriteFile(ctx, remote, data, perm))
}

func (r *remEnvFiles) seedInto(ctx context.Context, name string, data []byte) error {
	api, remote, ok, err := r.on(name)
	if !ok {
		return r.FS.WriteFile(name, data, 0o600)
	}
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	return api.SeedInto(ctx, remote, bytes.NewReader(data), hex.EncodeToString(sum[:]), func(int64) {})
}

func (r *remEnvFiles) stat(name string, lstat bool) (fs.FileInfo, error) {
	api, remote, _, err := r.on(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := callCtx()
	defer cancel()
	fi, err := api.StatFile(ctx, remote, lstat)
	if err != nil {
		return nil, r.drop(name, err)
	}
	return remEnvInfo{fi, path.Base(name)}, nil
}

func (r *remEnvFiles) Stat(name string) (fs.FileInfo, error) {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.Stat(name)
	}
	return r.stat(name, false)
}

func (r *remEnvFiles) Lstat(name string) (fs.FileInfo, error) {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.Lstat(name)
	}
	return r.stat(name, true)
}

func (r *remEnvFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	api, remote, ok, err := r.on(name)
	if !ok {
		return r.FS.ReadDir(name)
	}
	if err != nil {
		return nil, err
	}
	ctx, cancel := callCtx()
	defer cancel()
	list, err := api.ListDir(ctx, remote)
	if err != nil {
		return nil, r.drop(name, err)
	}
	out := make([]fs.DirEntry, 0, len(list))
	for _, fi := range list {
		if !singleName(fi.Name) {
			continue
		}
		out = append(out, fs.FileInfoToDirEntry(remEnvInfo{fi, fi.Name}))
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}

func (r *remEnvFiles) Mkdir(name string, perm fs.FileMode) error {
	return r.MkdirAll(name, perm)
}

func (r *remEnvFiles) MkdirAll(name string, perm fs.FileMode) error {
	api, remote, ok, err := r.on(name)
	if !ok {
		return r.FS.MkdirAll(name, perm)
	}
	if err != nil {
		return err
	}
	ctx, cancel := callCtx()
	defer cancel()
	return r.drop(name, api.MakeDir(ctx, remote))
}

func (r *remEnvFiles) remove(name string, all bool) error {
	api, remote, _, err := r.on(name)
	if err != nil {
		return err
	}
	ctx, cancel := callCtx()
	defer cancel()
	err = api.RemoveFile(ctx, remote, all)
	if all && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return r.drop(name, err)
}

func (r *remEnvFiles) Remove(name string) error {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.Remove(name)
	}
	return r.remove(name, false)
}

func (r *remEnvFiles) RemoveAll(name string) error {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.RemoveAll(name)
	}
	return r.remove(name, true)
}

func (r *remEnvFiles) Rename(from, to string) error {
	for _, n := range []string{from, to} {
		if _, _, _, err := remenv.RemEnvPathOf(n); err != nil {
			return err
		}
	}
	fid, fremote, fok := remEnvSplit(from)
	tid, tremote, tok := remEnvSplit(to)
	if !fok && !tok {
		return r.FS.Rename(from, to)
	}
	if fid != tid || fok != tok {
		return fmt.Errorf("moving %s to %s: between machines a file is copied, not renamed: %w", from, to, errors.ErrUnsupported)
	}
	api, _, _, err := r.on(from)
	if err != nil {
		return err
	}
	ctx, cancel := callCtx()
	defer cancel()
	return r.drop(from, api.RenameFile(ctx, fremote, tremote))
}

func (r *remEnvFiles) Readlink(name string) (string, error) {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.Readlink(name)
	}
	fi, err := r.stat(name, true)
	if err != nil {
		return "", err
	}
	if t := fi.(remEnvInfo).f.LinkTarget; t != "" {
		return t, nil
	}
	return "", fmt.Errorf("%s is no link: %w", name, fs.ErrInvalid)
}

func (r *remEnvFiles) EvalSymlinks(name string) (string, error) {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.EvalSymlinks(name)
	}
	if _, err := r.Stat(name); err != nil {
		return "", err
	}
	return filepath.Clean(name), nil
}

func (r *remEnvFiles) Open(name string) (files.File, error) {
	return r.OpenFile(name, os.O_RDONLY, 0)
}

func (r *remEnvFiles) Create(name string) (files.File, error) {
	return r.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
}

func (r *remEnvFiles) OpenFile(name string, flag int, perm fs.FileMode) (files.File, error) {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.OpenFile(name, flag, perm)
	}
	fi, err := r.Stat(name)
	switch {
	case err == nil && fi.IsDir():
		list, err := r.ReadDir(name)
		if err != nil {
			return nil, err
		}
		return &remEnvFile{fsys: r, name: name, info: fi, dir: list}, nil
	case err != nil && (!errors.Is(err, fs.ErrNotExist) || flag&os.O_CREATE == 0):
		return nil, err
	}
	f := &remEnvFile{fsys: r, name: name, info: fi, write: flag&(os.O_WRONLY|os.O_RDWR) != 0, perm: perm}
	if err == nil && flag&os.O_TRUNC == 0 {
		b, err := r.ReadFile(name)
		if err != nil {
			return nil, err
		}
		f.data = b
	}
	if flag&os.O_APPEND != 0 {
		f.off = int64(len(f.data))
	}
	if f.write && err != nil {
		if werr := r.WriteFile(name, nil, perm); werr != nil {
			return nil, werr
		}
	}
	return f, nil
}

func (r *remEnvFiles) WalkDir(root string, fn fs.WalkDirFunc) error {
	if _, _, ok := remEnvSplit(root); !ok {
		return r.FS.WalkDir(root, fn)
	}
	return fs.WalkDir(remEnvFS{r}, strings.TrimPrefix(filepath.Clean(root), "/"), func(p string, d fs.DirEntry, err error) error {
		return fn("/"+p, d, err)
	})
}

func (r *remEnvFiles) Walk(root string, fn filepath.WalkFunc) error {
	if _, _, ok := remEnvSplit(root); !ok {
		return r.FS.Walk(root, fn)
	}
	return r.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fn(p, nil, err)
		}
		fi, ierr := d.Info()
		if ierr != nil {
			return fn(p, nil, ierr)
		}
		return fn(p, fi, nil)
	})
}

func (r *remEnvFiles) Glob(pattern string) ([]string, error) {
	if _, _, ok := remEnvSplit(filepath.Dir(pattern)); !ok {
		return r.FS.Glob(pattern)
	}
	dir := filepath.Dir(pattern)
	list, err := r.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	var out []string
	for _, e := range list {
		if ok, _ := filepath.Match(filepath.Base(pattern), e.Name()); ok {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

func (r *remEnvFiles) unsupported(op, name string) error {
	return &fs.PathError{Op: op, Path: name, Err: fmt.Errorf("not on a remote environment's files: %w", errors.ErrUnsupported)}
}

func (r *remEnvFiles) Chmod(name string, mode fs.FileMode) error {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.Chmod(name, mode)
	}
	b, err := r.ReadFile(name)
	if err != nil {
		return err
	}
	return r.WriteFile(name, b, mode)
}

func (r *remEnvFiles) Chtimes(name string, atime, mtime time.Time) error {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.Chtimes(name, atime, mtime)
	}
	return r.unsupported("chtimes", name)
}

func (r *remEnvFiles) Symlink(target, link string) error {
	if _, _, ok := remEnvSplit(link); !ok {
		return r.FS.Symlink(target, link)
	}
	return r.unsupported("symlink", link)
}

func (r *remEnvFiles) Link(oldname, newname string) error {
	if _, _, ok := remEnvSplit(newname); !ok {
		return r.FS.Link(oldname, newname)
	}
	return r.unsupported("link", newname)
}

func (r *remEnvFiles) OpenRoot(name string) (files.Root, error) {
	if _, _, ok := remEnvSplit(name); !ok {
		return r.FS.OpenRoot(name)
	}
	return remEnvRoot{r, filepath.Clean(name)}, nil
}

func (r *remEnvFiles) CreateTemp(dir, pattern string) (files.File, error) {
	if _, _, ok := remEnvSplit(dir); !ok {
		return r.FS.CreateTemp(dir, pattern)
	}
	return nil, r.unsupported("createtemp", dir)
}

func (r *remEnvFiles) MkdirTemp(dir, pattern string) (string, error) {
	if _, _, ok := remEnvSplit(dir); !ok {
		return r.FS.MkdirTemp(dir, pattern)
	}
	return "", r.unsupported("mkdirtemp", dir)
}

func (r *remEnvFiles) Elsewhere(dir string, args, env []string, asked bool) (string, []string, []string, bool) {
	id, _, ok, err := remenv.RemEnvPathOf(dir)
	if err != nil {
		return "/usr/bin/false", nil, nil, true
	}
	if !ok {
		return "", nil, nil, false
	}
	h, known := r.dir.get(core.ID(id))
	l := r.link()
	if !known || l == nil {
		return "/usr/bin/false", nil, nil, true
	}
	if asked && r.askedGit != nil {
		r.askedGit(h.ID)
	}
	req := remenv.GitRequest{Dir: filepath.Clean(dir), Args: args, Env: remenv.GitEnv(env), Prefix: remenv.RemEnvPrefix(id), Asked: asked}
	if commits(args) {
		req.Env = append(req.Env, r.identity()...)
	}
	p, rargs, renv, err := l.GitArgv(h.Name, h.Target, h.Revision, req)
	if err != nil {
		return "/usr/bin/false", nil, nil, true
	}
	return p, rargs, renv, true
}

const gitCall = 10 * time.Minute

const maxGitStdin = 64 << 20

func (r *remEnvFiles) GitRunner(dir string) (spawn.Runner, bool) {
	id, _, ok := remEnvSplit(dir)
	if !ok {
		return nil, false
	}
	r.mu.Lock()
	no := r.noRun[core.ID(id)]
	r.mu.Unlock()
	if no {
		return nil, false
	}
	return remEnvGit{r}, true
}

func (r *remEnvFiles) GitPlace(dir string) (string, bool) {
	id, _, ok := remEnvSplit(dir)
	return id, ok
}

type remEnvGit struct{ r *remEnvFiles }

func (g remEnvGit) Output(ctx context.Context, c spawn.Cmd) (stdout, stderr []byte, err error) {
	return g.run(ctx, c, nil)
}

func (g remEnvGit) OutputTo(ctx context.Context, c spawn.Cmd, w io.Writer) ([]byte, error) {
	_, stderr, err := g.run(ctx, c, w)
	return stderr, err
}

func (g remEnvGit) run(ctx context.Context, c spawn.Cmd, w io.Writer) (stdout, stderr []byte, err error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, gitCall)
		defer cancel()
	}
	dir := filepath.Clean(c.Dir)
	api, _, _, err := g.r.on(dir)
	if err != nil {
		return nil, nil, err
	}
	var in []byte
	if c.Stdin != nil {
		if in, err = io.ReadAll(io.LimitReader(c.Stdin, maxGitStdin+1)); err != nil {
			return nil, nil, err
		}
		if len(in) > maxGitStdin {
			return nil, nil, errors.New("a git's standard input in a remote environment is at most 64 MiB")
		}
	}
	id, _, _ := remenv.SplitRemEnvPath(dir)
	req := remenv.GitRequest{Dir: dir, Args: c.Args, Env: remenv.GitEnv(c.Env), Prefix: remenv.RemEnvPrefix(id), Stdout: w}
	if commits(c.Args) {
		req.Env = append(req.Env, g.r.identity()...)
	}
	res, err := api.RunGit(ctx, req, in)
	if errors.Is(err, remenv.ErrNoGitRun) {
		g.r.mu.Lock()
		if g.r.noRun == nil {
			g.r.noRun = map[core.ID]bool{}
		}
		g.r.noRun[core.ID(id)] = true
		g.r.mu.Unlock()
		c.Runner = nil
		if in != nil {
			c.Stdin = bytes.NewReader(in)
		}
		out, errOut, err := gitcmd.Route(g.r, c).OutputContext(ctx)
		if w != nil && len(out) > 0 {
			if _, werr := w.Write(out); werr != nil && err == nil {
				err = werr
			}
			out = nil
		}
		return out, errOut, err
	}
	if err != nil {
		return nil, nil, g.r.drop(dir, err)
	}
	if res.Code != 0 {
		return res.Stdout, res.Stderr, &spawn.ExitError{Code: res.Code, Stderr: res.Stderr}
	}
	return res.Stdout, res.Stderr, nil
}

func commits(args []string) bool {
	for _, a := range args {
		switch a {
		case "commit", "commit-tree", "merge", "rebase", "cherry-pick", "revert", "am", "tag", "stash":
			return true
		}
	}
	return false
}

var (
	identityOnce sync.Once
	identityEnv  []string
)

func (r *remEnvFiles) identity() []string {
	identityOnce.Do(func() {
		name, _ := gitcmd.UserConfig(r.FS, "--global", "--get", "user.name")
		email, _ := gitcmd.UserConfig(r.FS, "--global", "--get", "user.email")
		name, email = strings.TrimSpace(name), strings.TrimSpace(email)
		if name != "" {
			identityEnv = append(identityEnv, "GIT_AUTHOR_NAME="+name, "GIT_COMMITTER_NAME="+name)
		}
		if email != "" {
			identityEnv = append(identityEnv, "GIT_AUTHOR_EMAIL="+email, "GIT_COMMITTER_EMAIL="+email)
		}
	})
	return identityEnv
}

type remEnvInfo struct {
	f    remenv.FileInfo
	name string
}

func (i remEnvInfo) Name() string       { return i.name }
func (i remEnvInfo) Size() int64        { return i.f.Size }
func (i remEnvInfo) Mode() fs.FileMode  { return i.f.Mode }
func (i remEnvInfo) ModTime() time.Time { return i.f.ModTime }
func (i remEnvInfo) IsDir() bool        { return i.f.Mode.IsDir() }
func (i remEnvInfo) Sys() any           { return nil }

func (i remEnvInfo) FileID() string { return i.f.ID }

type remEnvFS struct{ r *remEnvFiles }

func (h remEnvFS) Open(name string) (fs.File, error) { return h.r.Open("/" + name) }
func (h remEnvFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return h.r.ReadDir("/" + name)
}
func (h remEnvFS) Stat(name string) (fs.FileInfo, error) { return h.r.Stat("/" + name) }

type remEnvRoot struct {
	r   *remEnvFiles
	dir string
}

func (h remEnvRoot) Open(name string) (files.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return h.r.Open(filepath.Join(h.dir, name))
}
func (h remEnvRoot) FS() fs.FS {
	sub, _ := fs.Sub(remEnvFS{h.r}, strings.TrimPrefix(h.dir, "/"))
	return sub
}
func (h remEnvRoot) Close() error { return nil }

func (h remEnvRoot) RemoveAllNoFollow(rel string) error {
	api, remote, _, err := h.r.on(h.dir)
	if err != nil {
		return err
	}
	ctx, cancel := callCtx()
	defer cancel()
	return h.r.drop(filepath.Join(h.dir, rel), api.RemoveNoFollow(ctx, remote, rel))
}

type remEnvFile struct {
	fsys  *remEnvFiles
	name  string
	info  fs.FileInfo
	data  []byte
	off   int64
	write bool
	dirty bool
	perm  fs.FileMode
	dir   []fs.DirEntry
}

func (f *remEnvFile) Name() string { return f.name }
func (f *remEnvFile) Read(p []byte) (int, error) {
	if f.off >= int64(len(f.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.data[f.off:])
	f.off += int64(n)
	return n, nil
}
func (f *remEnvFile) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(f.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
func (f *remEnvFile) Write(p []byte) (int, error) {
	n, err := f.WriteAt(p, f.off)
	f.off += int64(n)
	return n, err
}
func (f *remEnvFile) WriteString(s string) (int, error) { return f.Write([]byte(s)) }
func (f *remEnvFile) WriteAt(p []byte, off int64) (int, error) {
	if !f.write {
		return 0, &fs.PathError{Op: "write", Path: f.name, Err: fs.ErrPermission}
	}
	if end := off + int64(len(p)); end > int64(len(f.data)) {
		f.data = append(f.data, make([]byte, end-int64(len(f.data)))...)
	}
	copy(f.data[off:], p)
	f.dirty = true
	return len(p), nil
}
func (f *remEnvFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		f.off = offset
	case io.SeekCurrent:
		f.off += offset
	case io.SeekEnd:
		f.off = int64(len(f.data)) + offset
	}
	return f.off, nil
}
func (f *remEnvFile) Stat() (fs.FileInfo, error) {
	if f.info != nil {
		return f.info, nil
	}
	return f.fsys.Stat(f.name)
}
func (f *remEnvFile) ReadDir(n int) ([]fs.DirEntry, error) {
	list := f.dir
	if n > 0 && len(list) > n {
		list = list[:n]
	}
	f.dir = f.dir[len(list):]
	if n > 0 && len(list) == 0 {
		return nil, io.EOF
	}
	return list, nil
}
func (f *remEnvFile) Readdirnames(n int) ([]string, error) {
	list, err := f.ReadDir(n)
	names := make([]string, 0, len(list))
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names, err
}
func (f *remEnvFile) Sync() error {
	if !f.dirty {
		return nil
	}
	f.dirty = false
	return f.fsys.WriteFile(f.name, bytes.Clone(f.data), f.perm)
}
func (f *remEnvFile) Chmod(mode fs.FileMode) error {
	f.perm, f.dirty = mode, true
	return nil
}
func (f *remEnvFile) Truncate(size int64) error {
	if size < int64(len(f.data)) {
		f.data = f.data[:size]
	} else {
		f.data = append(f.data, make([]byte, size-int64(len(f.data)))...)
	}
	f.dirty = true
	return nil
}
func (f *remEnvFile) Close() error { return f.Sync() }

const manyChunk = 512

func (r *remEnvFiles) ReadMany(names []string, maxSize int64) ([]files.Read, bool) {
	if len(names) == 0 {
		return nil, false
	}
	first, _, ok := remenv.SplitRemEnvPath(filepath.Clean(names[0]))
	if !ok {
		return nil, false
	}
	remote := make([]string, len(names))
	for i, n := range names {
		id, p, ok := remEnvSplit(n)
		if !ok || id != first {
			return nil, false
		}
		remote[i] = p
	}
	r.mu.Lock()
	no := r.noMany[core.ID(first)]
	r.mu.Unlock()
	if no {
		return nil, false
	}
	out := make([]files.Read, len(names))
	failAll := func(from int, err error) {
		for i := from; i < len(names); i++ {
			out[i] = files.Read{Name: names[i], Err: err}
		}
	}
	api, _, _, err := r.on(names[0])
	if err != nil {
		failAll(0, err)
		return out, true
	}
	for at := 0; at < len(names); at += manyChunk {
		end := min(at+manyChunk, len(names))
		ctx, cancel := callCtx()
		got, err := api.ReadMany(ctx, remote[at:end], maxSize)
		cancel()
		if errors.Is(err, remenv.ErrNoReadMany) {
			r.mu.Lock()
			if r.noMany == nil {
				r.noMany = map[core.ID]bool{}
			}
			r.noMany[core.ID(first)] = true
			r.mu.Unlock()
			return nil, false
		}
		if err != nil {
			failAll(at, r.drop(names[0], err))
			return out, true
		}
		for i := at; i < end; i++ {
			f := got[i-at]
			out[i] = files.Read{Name: names[i], Data: f.Data, Err: f.Err, TooLarge: f.TooLarge}
			if f.Info.Name != "" {
				out[i].Info = remEnvInfo{f.Info, path.Base(names[i])}
			}
		}
	}
	return out, true
}

func (r *remEnvFiles) Reached(name string) bool {
	id, _, ok := remEnvSplit(name)
	return !ok || r.clients.open(core.ID(id))
}

func remEnvSplit(name string) (id, remote string, ok bool) {
	id, remote, ok, _ = remenv.RemEnvPathOf(name)
	return id, remote, ok
}

func singleName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\\\x00")
}
