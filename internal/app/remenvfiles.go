package app

import (
	"bytes"
	"cmp"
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
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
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

	token func(host string) string

	mu            sync.Mutex
	noRun, noMany map[core.ID]bool
	noPassword    map[string]bool
}

var (
	_ files.FS             = (*remEnvFiles)(nil)
	_ gitcmd.Elsewhere     = (*remEnvFiles)(nil)
	_ gitcmd.RunsElsewhere = (*remEnvFiles)(nil)
	_ files.ManyReader     = (*remEnvFiles)(nil)
	_ files.HeadReader     = (*remEnvFiles)(nil)
	_ gitcmd.TokenLender   = (*remEnvFiles)(nil)
)

func (r *remEnvFiles) LentToken(host string) string {
	if r.token == nil {
		return ""
	}
	return r.token(host)
}

func (r *remEnvFiles) NoPasswordFor(host string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.noPassword[host]
}

func (r *remEnvFiles) NoteNoPassword(host string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.noPassword == nil {
		r.noPassword = map[string]bool{}
	}
	r.noPassword[host] = true
}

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
	if errors.Is(err, errReachKnownDown) {
		return nil, "", true, fmt.Errorf("%s: %w: %w", name, err, remenv.ErrLinkLost)
	}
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

func (r *remEnvFiles) CommitsAs(dir string) (name, email string, ok bool) {
	if _, _, there := remEnvSplit(dir); !there {
		return "", "", false
	}
	name, email = r.macIdentity()
	return name, email, true
}

func (r *remEnvFiles) macIdentity() (name, email string) {
	out, _ := gitcmd.UserConfig(r.FS, "--global", "-z", "--get-regexp", `^user\.(name|email)$`)
	for rec := range strings.SplitSeq(out, "\x00") {
		switch key, value, _ := strings.Cut(rec, "\n"); key {
		case "user.name":
			name = strings.TrimSpace(value)
		case "user.email":
			email = strings.TrimSpace(value)
		}
	}
	return cmp.Or(r.Getenv("GIT_COMMITTER_NAME"), name), cmp.Or(r.Getenv("GIT_COMMITTER_EMAIL"), email)
}

func (r *remEnvFiles) identity() []string {
	return gitcmd.IdentityEnv(r.macIdentity())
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

func (h remEnvRoot) in(op, name string) (string, error) {
	if !filepath.IsLocal(name) {
		return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	return filepath.Join(h.dir, name), nil
}

func (h remEnvRoot) OpenFile(name string, flag int, perm fs.FileMode) (files.File, error) {
	p, err := h.in("open", name)
	if err != nil {
		return nil, err
	}
	return h.r.OpenFile(p, flag, perm)
}

func (h remEnvRoot) Lstat(name string) (fs.FileInfo, error) {
	p, err := h.in("lstat", name)
	if err != nil {
		return nil, err
	}
	return h.r.Lstat(p)
}

func (h remEnvRoot) MkdirAll(name string, perm fs.FileMode) error {
	p, err := h.in("mkdir", name)
	if err != nil {
		return err
	}
	return h.r.MkdirAll(p, perm)
}

func (h remEnvRoot) Symlink(target, link string) error {
	p, err := h.in("symlink", link)
	if err != nil {
		return err
	}
	return h.r.Symlink(target, p)
}

func (h remEnvRoot) Rename(from, to string) error {
	f, err := h.in("rename", from)
	if err != nil {
		return err
	}
	t, err := h.in("rename", to)
	if err != nil {
		return err
	}
	return h.r.Rename(f, t)
}

func (h remEnvRoot) Remove(name string) error {
	p, err := h.in("remove", name)
	if err != nil {
		return err
	}
	info, err := h.r.Lstat(p)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return h.r.Remove(p)
	}
	return h.RemoveAllNoFollow(name)
}

func (h remEnvRoot) FS() fs.FS {
	sub, _ := fs.Sub(remEnvFS{h.r}, strings.TrimPrefix(h.dir, "/"))
	return sub
}
func (h remEnvRoot) Close() error { return nil }

func (h remEnvRoot) Fenced(deny ...string) (files.Root, error) {
	f := remEnvFenced{remEnvRoot: h}
	for _, d := range deny {
		if fi, err := h.r.Lstat(d); err == nil {
			f.deny = append(f.deny, fi)
		}
		if _, there, ok, err := h.r.on(d); ok && err == nil {
			f.denyThere = append(f.denyThere, there)
		}
	}
	return f, nil
}

type remEnvFenced struct {
	remEnvRoot
	deny      []fs.FileInfo
	denyThere []string
}

func (f remEnvFenced) call(c remenv.FencedCall) (remenv.FencedResult, error) {
	api, there, _, err := f.r.on(f.dir)
	if err != nil {
		return remenv.FencedResult{}, err
	}
	c.Dir, c.Deny = there, f.denyThere
	ctx, cancel := callCtx()
	defer cancel()
	res, err := api.Fenced(ctx, c)
	return res, f.r.drop(filepath.Join(f.dir, c.Name), err)
}

func (f remEnvFenced) older(op, name string) error {
	where := "its remote environment"
	if id, _, ok := remEnvSplit(f.dir); ok {
		if h, known := f.r.dir.get(core.ID(id)); known {
			where = h.Name
		}
	}
	return &fs.PathError{Op: op, Path: filepath.Join(f.dir, name), Err: fmt.Errorf("bento's server on %s is older: it can't write in a worktree without following a link an agent may have put there, so bento writes nothing there until it is updated to revision %d (Update in Settings › Remote Environments): %w: %w", where, remenvapi.FencedSince, remenv.ErrNoFenced, files.ErrFenced)}
}

func (f remEnvFenced) info(fi remenv.FileInfo, name string) fs.FileInfo {
	if fi.Name == "" {
		fi.Name = filepath.Base(name)
	}
	return remEnvInfo{f: fi, name: fi.Name}
}

type lastPart int

const (
	lastFolder lastPart = iota
	lastNoLink
	lastAny
)

func (f remEnvFenced) held(op, name string, last lastPart) error {
	if !filepath.IsLocal(name) {
		return &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	parts := strings.Split(filepath.Clean(name), string(filepath.Separator))
	if slices.ContainsFunc(parts, files.IsGitName) {
		return &fs.PathError{Op: op, Path: filepath.Join(f.dir, name), Err: files.ErrFenced}
	}
	at := f.dir
	for i, p := range parts {
		at = filepath.Join(at, p)
		fi, err := f.r.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		link := fi.Mode()&fs.ModeSymlink != 0
		if i == len(parts)-1 && last != lastFolder {
			if link && last == lastNoLink {
				return &fs.PathError{Op: op, Path: at, Err: files.ErrFenced}
			}
			return nil
		}
		if link || !fi.IsDir() {
			return &fs.PathError{Op: op, Path: at, Err: fmt.Errorf("a link or a file in a folder's place: %w", files.ErrFenced)}
		}
		for _, d := range f.deny {
			same, known := files.SameFile(fi, d)
			if !known {
				return &fs.PathError{Op: op, Path: at, Err: fmt.Errorf("the remote environment's server doesn't say which folder this is, so bento can't tell it from the git folder (update bento's server there): %w", files.ErrFenced)}
			}
			if same {
				return &fs.PathError{Op: op, Path: at, Err: files.ErrFenced}
			}
		}
	}
	return nil
}

func (f remEnvFenced) Open(name string) (files.File, error) {
	return f.OpenFile(name, os.O_RDONLY, 0)
}

func (f remEnvFenced) OpenFile(name string, flag int, perm fs.FileMode) (files.File, error) {
	full := filepath.Join(f.dir, name)
	write := flag&(os.O_WRONLY|os.O_RDWR) != 0
	res, err := f.call(remenv.FencedCall{Op: remenv.FencedRead, Name: name})
	if errors.Is(err, remenv.ErrNoFenced) {
		if write {
			return nil, f.older("open", name)
		}
		if err := f.held("open", name, lastNoLink); err != nil {
			return nil, err
		}
		return f.remEnvRoot.OpenFile(name, flag, perm)
	}
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case missing && (!write || flag&os.O_CREATE == 0):
		return nil, err
	case err == nil && flag&(os.O_CREATE|os.O_EXCL) == os.O_CREATE|os.O_EXCL:
		return nil, &fs.PathError{Op: "open", Path: full, Err: fs.ErrExist}
	case err != nil && !missing:
		return nil, err
	}
	file := &remEnvFile{fsys: f.r, name: full, write: write, perm: perm}
	if !missing {
		file.info = f.info(res.Info, name)
		if !write || flag&os.O_TRUNC == 0 {
			file.data = res.Data
		}
		file.perm = res.Info.Mode.Perm()
	}
	if write {
		file.save = func(data []byte, mode fs.FileMode) error {
			_, err := f.call(remenv.FencedCall{Op: remenv.FencedWrite, Name: name, Data: data, Mode: mode})
			return err
		}
		if flag&os.O_APPEND != 0 {
			file.off = int64(len(file.data))
		}
		if missing || flag&os.O_TRUNC != 0 {
			if err := file.save(nil, file.perm); err != nil {
				return nil, err
			}
		}
	}
	return file, nil
}

func (f remEnvFenced) Lstat(name string) (fs.FileInfo, error) {
	res, err := f.call(remenv.FencedCall{Op: remenv.FencedLstat, Name: name})
	if errors.Is(err, remenv.ErrNoFenced) {
		if err := f.held("lstat", name, lastAny); err != nil {
			return nil, err
		}
		return f.remEnvRoot.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	return f.info(res.Info, name), nil
}

func (f remEnvFenced) ReadDir(name string) ([]fs.DirEntry, error) {
	res, err := f.call(remenv.FencedCall{Op: remenv.FencedList, Name: name})
	if errors.Is(err, remenv.ErrNoFenced) {
		if err := f.held("readdir", name, lastFolder); err != nil {
			return nil, err
		}
		return fs.ReadDir(f.remEnvRoot.FS(), filepath.ToSlash(name))
	}
	if err != nil {
		return nil, err
	}
	out := make([]fs.DirEntry, 0, len(res.Entries))
	for _, e := range res.Entries {
		out = append(out, fs.FileInfoToDirEntry(remEnvInfo{f: e, name: e.Name}))
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}

func (f remEnvFenced) Readlink(name string) (string, error) {
	res, err := f.call(remenv.FencedCall{Op: remenv.FencedReadlink, Name: name})
	if errors.Is(err, remenv.ErrNoFenced) {
		if err := f.held("readlink", name, lastAny); err != nil {
			return "", err
		}
		return f.r.Readlink(filepath.Join(f.dir, name))
	}
	return res.Link, err
}

func (f remEnvFenced) write(op, name string, c remenv.FencedCall) error {
	_, err := f.call(c)
	if errors.Is(err, remenv.ErrNoFenced) {
		return f.older(op, name)
	}
	return err
}

func (f remEnvFenced) MkdirAll(name string, perm fs.FileMode) error {
	return f.write("mkdir", name, remenv.FencedCall{Op: remenv.FencedMkdir, Name: name})
}

func (f remEnvFenced) Symlink(target, link string) error {
	return f.write("symlink", link, remenv.FencedCall{Op: remenv.FencedSymlink, Name: link, To: target})
}

func (f remEnvFenced) Rename(from, to string) error {
	return f.write("rename", from, remenv.FencedCall{Op: remenv.FencedRename, Name: from, To: to})
}

func (f remEnvFenced) Remove(name string) error {
	return f.write("remove", name, remenv.FencedCall{Op: remenv.FencedRemove, Name: name})
}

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
	save  func([]byte, fs.FileMode) error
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
	if f.save != nil {
		return f.save(bytes.Clone(f.data), f.perm)
	}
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

const headsAtOnce = 32

func (r *remEnvFiles) ReadHeads(names []string, most int64) ([]files.Read, bool) {
	for _, n := range names {
		id, _, ok := remEnvSplit(n)
		if h, known := r.dir.get(core.ID(id)); !ok || !known || h.Revision < remenvapi.ReadPieceSince {
			return nil, false
		}
	}
	out := make([]files.Read, len(names))
	var next atomic.Int64
	var lost atomic.Pointer[error]
	var wg sync.WaitGroup
	for range min(headsAtOnce, len(names)) {
		wg.Add(1)
		crash.Go("reading the starts of files", func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(names) {
					return
				}
				out[i].Name = names[i]
				if err := lost.Load(); err != nil {
					out[i].Err = *err
					continue
				}
				if out[i].Data, out[i].Err = r.head(names[i], most); errors.Is(out[i].Err, remenv.ErrLinkLost) {
					lost.Store(&out[i].Err)
				}
			}
		})
	}
	wg.Wait()
	return out, true
}

func (r *remEnvFiles) head(name string, most int64) ([]byte, error) {
	api, remote, _, err := r.on(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := callCtx()
	defer cancel()
	data, _, err := api.ReadFilePiece(ctx, remote, 0, most)
	return data, r.drop(name, err)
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
