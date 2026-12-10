package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/noio"
)

var ErrOutside = errors.New("outside this world's root")

type Rooted struct {
	root, real string
	home       string
	env        map[string]string
	Outside    func(op, path string)
}

var _ FS = (*Rooted)(nil)

func NewRooted(root string, env map[string]string) (*Rooted, error) {
	noio.Check("files")
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("files: the root %q is not absolute", root)
	}
	root = filepath.Clean(root)
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("files: the root %s: %w", root, err)
	}
	r := &Rooted{root: root, real: real, home: filepath.Join(root, "home")}
	for _, d := range []string{r.home, filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	r.env = map[string]string{
		"HOME":   r.home,
		"TMPDIR": filepath.Join(root, "tmp"),
		"PATH":   "/usr/bin:/bin:/usr/sbin:/sbin",
		"SHELL":  "/bin/sh",
		"LANG":   "en_US.UTF-8",
		"USER":   "you",
	}
	for k, v := range env {
		r.env[k] = v
	}
	return r, nil
}

func (r *Rooted) Root() string { return r.root }

func (r *Rooted) path(op, name string) (string, error) {
	noio.Check("files")
	p := name
	if !filepath.IsAbs(p) {
		wd, _ := r.Getwd()
		p = filepath.Join(wd, p)
	}
	p = filepath.Clean(p)
	if r.inside(p) {
		return p, nil
	}
	if r.Outside != nil {
		r.Outside(op, name)
	}
	return "", &fs.PathError{Op: op, Path: name, Err: ErrOutside}
}

func (r *Rooted) inside(p string) bool {
	var rel string
	switch {
	case under(p, r.root):
		rel = strings.TrimPrefix(p, r.root)
	case under(p, r.real):
		rel = strings.TrimPrefix(p, r.real)
	default:
		return false
	}
	cur := r.real
	for part := range strings.SplitSeq(strings.Trim(rel, string(filepath.Separator)), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		next := filepath.Join(cur, part)
		st, err := os.Lstat(next)
		if err != nil {
			return true
		}
		if st.Mode()&fs.ModeSymlink == 0 {
			cur = next
			continue
		}
		resolved, err := filepath.EvalSymlinks(next)
		if err != nil || !under(resolved, r.real) && !under(resolved, r.root) {
			return false
		}
		cur = resolved
	}
	return true
}

func under(p, root string) bool {
	return p == root || strings.HasPrefix(p, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}

func (r *Rooted) ReadFile(name string) ([]byte, error) {
	p, err := r.path("read", name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func (r *Rooted) WriteFile(name string, d []byte, perm fs.FileMode) error {
	p, err := r.path("write", name)
	if err != nil {
		return err
	}
	return os.WriteFile(p, d, perm)
}

func (r *Rooted) Open(name string) (File, error) {
	p, err := r.path("open", name)
	if err != nil {
		return nil, err
	}
	return fileOf(os.Open(p))
}

func (r *Rooted) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	p, err := r.path("open", name)
	if err != nil {
		return nil, err
	}
	return fileOf(os.OpenFile(p, flag, perm))
}

func (r *Rooted) OpenRoot(name string) (Root, error) {
	p, err := r.path("openroot", name)
	if err != nil {
		return nil, err
	}
	return OS{}.OpenRoot(p)
}

func (r *Rooted) Create(name string) (File, error) {
	p, err := r.path("create", name)
	if err != nil {
		return nil, err
	}
	return fileOf(os.Create(p))
}

func (r *Rooted) Stat(name string) (fs.FileInfo, error) {
	p, err := r.path("stat", name)
	if err != nil {
		return nil, err
	}
	return os.Stat(p)
}

func (r *Rooted) Lstat(name string) (fs.FileInfo, error) {
	p, err := r.path("lstat", name)
	if err != nil {
		return nil, err
	}
	return os.Lstat(p)
}

func (r *Rooted) ReadDir(name string) ([]fs.DirEntry, error) {
	p, err := r.path("readdir", name)
	if err != nil {
		return nil, err
	}
	return os.ReadDir(p)
}

func (r *Rooted) Mkdir(name string, perm fs.FileMode) error {
	p, err := r.path("mkdir", name)
	if err != nil {
		return err
	}
	return os.Mkdir(p, perm)
}

func (r *Rooted) MkdirAll(name string, perm fs.FileMode) error {
	p, err := r.path("mkdir", name)
	if err != nil {
		return err
	}
	return os.MkdirAll(p, perm)
}

func (r *Rooted) Remove(name string) error {
	p, err := r.path("remove", name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func (r *Rooted) RemoveAll(name string) error {
	p, err := r.path("remove", name)
	if err != nil {
		return err
	}
	return os.RemoveAll(p)
}

func (r *Rooted) Rename(from, to string) error {
	f, err := r.path("rename", from)
	if err != nil {
		return err
	}
	t, err := r.path("rename", to)
	if err != nil {
		return err
	}
	return os.Rename(f, t)
}

func (r *Rooted) Symlink(target, link string) error {
	l, err := r.path("symlink", link)
	if err != nil {
		return err
	}
	t := target
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(l), t)
	}
	if _, err := r.path("symlink", t); err != nil {
		return err
	}
	return os.Symlink(target, l)
}

func (r *Rooted) Link(oldname, newname string) error {
	o, err := r.path("link", oldname)
	if err != nil {
		return err
	}
	n, err := r.path("link", newname)
	if err != nil {
		return err
	}
	return os.Link(o, n)
}

func (r *Rooted) Readlink(name string) (string, error) {
	p, err := r.path("readlink", name)
	if err != nil {
		return "", err
	}
	return os.Readlink(p)
}

func (r *Rooted) Chmod(name string, mode fs.FileMode) error {
	p, err := r.path("chmod", name)
	if err != nil {
		return err
	}
	return os.Chmod(p, mode)
}

func (r *Rooted) Chtimes(name string, a, m time.Time) error {
	p, err := r.path("chtimes", name)
	if err != nil {
		return err
	}
	return os.Chtimes(p, a, m)
}

func (r *Rooted) CreateTemp(dir, pattern string) (File, error) {
	if dir == "" {
		dir = r.TempDir()
	}
	p, err := r.path("createtemp", dir)
	if err != nil {
		return nil, err
	}
	return fileOf(os.CreateTemp(p, pattern))
}

func (r *Rooted) MkdirTemp(dir, pattern string) (string, error) {
	if dir == "" {
		dir = r.TempDir()
	}
	p, err := r.path("mkdirtemp", dir)
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(p, pattern)
}

func (r *Rooted) TempDir() string { return r.env["TMPDIR"] }

func (r *Rooted) WalkDir(root string, fn fs.WalkDirFunc) error {
	p, err := r.path("walk", root)
	if err != nil {
		return fn(root, nil, err)
	}
	return filepath.WalkDir(p, fn)
}

func (r *Rooted) Walk(root string, fn filepath.WalkFunc) error {
	p, err := r.path("walk", root)
	if err != nil {
		return fn(root, nil, err)
	}
	return filepath.Walk(p, fn)
}

func (r *Rooted) EvalSymlinks(name string) (string, error) {
	p, err := r.path("evalsymlinks", name)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

func (r *Rooted) Glob(pattern string) ([]string, error) {
	head := pattern
	if i := strings.IndexAny(head, "*?["); i >= 0 {
		head = filepath.Dir(head[:i] + "x")
	}
	if _, err := r.path("glob", head); err != nil {
		return nil, err
	}
	return filepath.Glob(pattern)
}

func (r *Rooted) UserHomeDir() (string, error) { return r.home, nil }
func (r *Rooted) UserCacheDir() (string, error) {
	return filepath.Join(r.home, "Library", "Caches"), nil
}
func (r *Rooted) UserConfigDir() (string, error) {
	return filepath.Join(r.home, "Library", "Application Support"), nil
}
func (r *Rooted) Getenv(key string) string { return r.env[key] }
func (r *Rooted) LookupEnv(key string) (string, bool) {
	v, ok := r.env[key]
	return v, ok
}

func (r *Rooted) Environ() []string {
	out := make([]string, 0, len(r.env))
	for k, v := range r.env {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

func (r *Rooted) Getwd() (string, error) {
	if wd := r.env["PWD"]; wd != "" && filepath.IsAbs(wd) && r.inside(filepath.Clean(wd)) {
		return filepath.Clean(wd), nil
	}
	return r.home, nil
}
