package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type World interface {
	FS
	Root() string
}

type Memory struct {
	root, home string
	env        map[string]string
	Outside    func(op, path string)
	Now        func() time.Time

	*memStore
}

type memStore struct {
	mu    sync.Mutex
	nodes map[string]*memNode
	kids  map[string]map[string]bool
	temp  int
}

var _ World = (*Memory)(nil)

type memNode struct {
	mode   fs.FileMode
	data   []byte
	target string
	mtime  time.Time
}

func NewMemory(root string, env map[string]string) (*Memory, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("files: the root %q is not absolute", root)
	}
	root = filepath.Clean(root)
	m := &Memory{root: root, home: filepath.Join(root, "home"), memStore: &memStore{nodes: map[string]*memNode{}, kids: map[string]map[string]bool{}}}
	m.nodes[root] = &memNode{mode: fs.ModeDir | 0o755}
	for _, d := range []string{m.home, filepath.Join(root, "tmp")} {
		if err := m.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	m.env = map[string]string{
		"HOME":   m.home,
		"TMPDIR": filepath.Join(root, "tmp"),
		"PATH":   "/usr/bin:/bin:/usr/sbin:/sbin",
		"SHELL":  "/bin/sh",
		"LANG":   "en_US.UTF-8",
		"USER":   "you",
	}
	for k, v := range env {
		m.env[k] = v
	}
	return m, nil
}

func (m *Memory) Root() string { return m.root }

func (m *Memory) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
}

func (m *Memory) abs(op, name string) (string, error) {
	p := name
	if !filepath.IsAbs(p) {
		wd, _ := m.Getwd()
		p = filepath.Join(wd, p)
	}
	p = filepath.Clean(p)
	if under(p, m.root) {
		return p, nil
	}
	if m.Outside != nil {
		m.Outside(op, name)
	}
	return "", &fs.PathError{Op: op, Path: name, Err: ErrOutside}
}

func (m *Memory) resolve(op, p string, last bool) (string, error) {
	for range 40 {
		parts := strings.Split(strings.TrimPrefix(p, m.root), string(filepath.Separator))
		cur := m.root
		changed := false
		for i, part := range parts {
			if part == "" {
				continue
			}
			next := filepath.Join(cur, part)
			n, ok := m.nodes[next]
			if !ok || n.mode&fs.ModeSymlink == 0 || (i == len(parts)-1 && !last) {
				cur = next
				continue
			}
			t := n.target
			if !filepath.IsAbs(t) {
				t = filepath.Join(cur, t)
			}
			rest := filepath.Join(parts[i+1:]...)
			p = filepath.Clean(filepath.Join(t, rest))
			if !under(p, m.root) {
				if m.Outside != nil {
					m.Outside(op, p)
				}
				return "", &fs.PathError{Op: op, Path: p, Err: ErrOutside}
			}
			changed = true
			break
		}
		if !changed {
			return cur, nil
		}
	}
	return "", &fs.PathError{Op: op, Path: p, Err: errors.New("too many levels of symbolic links")}
}

func (m *Memory) lookup(op, name string, follow bool) (string, *memNode, error) {
	p, err := m.abs(op, name)
	if err != nil {
		return "", nil, err
	}
	p, err = m.resolve(op, p, follow)
	if err != nil {
		return "", nil, err
	}
	n, ok := m.nodes[p]
	if !ok {
		return p, nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return p, n, nil
}

func (m *Memory) parent(op, name, p string) error {
	d, ok := m.nodes[filepath.Dir(p)]
	if !ok {
		return &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	if !d.mode.IsDir() {
		return &fs.PathError{Op: op, Path: name, Err: errors.New("not a directory")}
	}
	return nil
}

func (m *Memory) put(p string, n *memNode) {
	m.nodes[p] = n
	dir := filepath.Dir(p)
	if m.kids[dir] == nil {
		m.kids[dir] = map[string]bool{}
	}
	m.kids[dir][filepath.Base(p)] = true
}

func (m *Memory) drop(p string) {
	for k := range m.kids[p] {
		m.drop(filepath.Join(p, k))
	}
	delete(m.kids, p)
	delete(m.nodes, p)
	if k := m.kids[filepath.Dir(p)]; k != nil {
		delete(k, filepath.Base(p))
	}
}

func (m *Memory) ReadFile(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, n, err := m.lookup("read", name, true)
	if err != nil {
		return nil, err
	}
	if n.mode.IsDir() {
		return nil, &fs.PathError{Op: "read", Path: name, Err: errors.New("is a directory")}
	}
	return append([]byte(nil), n.data...), nil
}

func (m *Memory) WriteFile(name string, data []byte, perm fs.FileMode) error {
	f, err := m.OpenFile(name, O_WRONLY|O_CREATE|O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err1 := f.Close(); err == nil {
		err = err1
	}
	return err
}

const (
	O_RDONLY = os.O_RDONLY
	O_WRONLY = os.O_WRONLY
	O_RDWR   = os.O_RDWR
	O_APPEND = os.O_APPEND
	O_CREATE = os.O_CREATE
	O_TRUNC  = os.O_TRUNC
	O_EXCL   = os.O_EXCL
)

func (m *Memory) Open(name string) (File, error) { return m.OpenFile(name, O_RDONLY, 0) }

func (m *Memory) Create(name string) (File, error) {
	return m.OpenFile(name, O_RDWR|O_CREATE|O_TRUNC, 0o666)
}

func (m *Memory) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, n, err := m.lookup("open", name, true)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	case err != nil:
		if flag&O_CREATE == 0 {
			return nil, err
		}
		if err := m.parent("open", name, p); err != nil {
			return nil, err
		}
		n = &memNode{mode: perm.Perm(), mtime: m.now()}
		m.put(p, n)
	case flag&(O_CREATE|O_EXCL) == O_CREATE|O_EXCL:
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrExist}
	case n.mode.IsDir() && flag&(O_WRONLY|O_RDWR) != 0:
		return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("is a directory")}
	}
	if flag&O_TRUNC != 0 && !n.mode.IsDir() {
		n.data = nil
		n.mtime = m.now()
	}
	return &memFile{m: m, n: n, name: name, path: p, flag: flag}, nil
}

func (m *Memory) OpenRoot(name string) (Root, error) {
	m.mu.Lock()
	p, n, err := m.lookup("openroot", name, true)
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if !n.mode.IsDir() {
		return nil, &fs.PathError{Op: "openroot", Path: name, Err: errors.New("not a directory")}
	}
	return memRoot{m: m, dir: p}, nil
}

func (m *Memory) Stat(name string) (fs.FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, n, err := m.lookup("stat", name, true)
	if err != nil {
		return nil, err
	}
	return m.info(p, n), nil
}

func (m *Memory) Lstat(name string) (fs.FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, n, err := m.lookup("lstat", name, false)
	if err != nil {
		return nil, err
	}
	return m.info(p, n), nil
}

func (m *Memory) info(p string, n *memNode) fs.FileInfo {
	size := int64(len(n.data))
	if n.mode&fs.ModeSymlink != 0 {
		size = int64(len(n.target))
	}
	return memInfo{name: filepath.Base(p), size: size, mode: n.mode, mtime: n.mtime}
}

func (m *Memory) ReadDir(name string) ([]fs.DirEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, n, err := m.lookup("readdir", name, true)
	if err != nil {
		return nil, err
	}
	if !n.mode.IsDir() {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	return m.entries(p), nil
}

func (m *Memory) entries(p string) []fs.DirEntry {
	names := make([]string, 0, len(m.kids[p]))
	for k := range m.kids[p] {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]fs.DirEntry, 0, len(names))
	for _, k := range names {
		c := filepath.Join(p, k)
		out = append(out, fs.FileInfoToDirEntry(m.info(c, m.nodes[c])))
	}
	return out
}

func (m *Memory) Mkdir(name string, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, _, err := m.lookup("mkdir", name, false)
	if err == nil {
		return &fs.PathError{Op: "mkdir", Path: name, Err: fs.ErrExist}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := m.parent("mkdir", name, p); err != nil {
		return err
	}
	m.put(p, &memNode{mode: fs.ModeDir | perm.Perm(), mtime: m.now()})
	return nil
}

func (m *Memory) MkdirAll(name string, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, err := m.abs("mkdir", name)
	if err != nil {
		return err
	}
	return m.mkdirAll(name, p, perm)
}

func (m *Memory) mkdirAll(name, p string, perm fs.FileMode) error {
	p, err := m.resolve("mkdir", p, true)
	if err != nil {
		return err
	}
	if n, ok := m.nodes[p]; ok {
		if n.mode.IsDir() {
			return nil
		}
		return &fs.PathError{Op: "mkdir", Path: name, Err: errors.New("not a directory")}
	}
	if err := m.mkdirAll(name, filepath.Dir(p), perm); err != nil {
		return err
	}
	m.put(p, &memNode{mode: fs.ModeDir | perm.Perm(), mtime: m.now()})
	return nil
}

func (m *Memory) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, n, err := m.lookup("remove", name, false)
	if err != nil {
		return err
	}
	if n.mode.IsDir() && len(m.kids[p]) > 0 {
		return &fs.PathError{Op: "remove", Path: name, Err: errors.New("directory not empty")}
	}
	if p == m.root {
		return &fs.PathError{Op: "remove", Path: name, Err: errors.New("the root stays")}
	}
	m.drop(p)
	return nil
}

func (m *Memory) RemoveAll(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, err := m.abs("removeall", name)
	if err != nil {
		return err
	}
	if p, err = m.resolve("removeall", p, false); err != nil {
		return err
	}
	if p == m.root {
		for k := range m.kids[p] {
			m.drop(filepath.Join(p, k))
		}
		return nil
	}
	m.drop(p)
	return nil
}

func (m *Memory) Rename(from, to string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	pf, n, err := m.lookup("rename", from, false)
	if err != nil {
		return err
	}
	pt, old, err := m.lookup("rename", to, false)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if pf == pt {
		return nil
	}
	if err := m.parent("rename", to, pt); err != nil {
		return err
	}
	if under(pt, pf) {
		return &fs.PathError{Op: "rename", Path: to, Err: errors.New("invalid argument")}
	}
	if old != nil {
		switch {
		case old.mode.IsDir():
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EEXIST}
		case n.mode.IsDir():
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.ENOTDIR}
		}
		m.drop(pt)
	}
	m.move(pf, pt)
	return nil
}

func (m *Memory) move(pf, pt string) {
	n := m.nodes[pf]
	kids := m.kids[pf]
	delete(m.nodes, pf)
	delete(m.kids, pf)
	if k := m.kids[filepath.Dir(pf)]; k != nil {
		delete(k, filepath.Base(pf))
	}
	m.put(pt, n)
	for k := range kids {
		m.move(filepath.Join(pf, k), filepath.Join(pt, k))
	}
}

func (m *Memory) Symlink(target, link string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, _, err := m.lookup("symlink", link, false)
	if err == nil {
		return &fs.PathError{Op: "symlink", Path: link, Err: fs.ErrExist}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := m.parent("symlink", link, p); err != nil {
		return err
	}
	to := target
	if !filepath.IsAbs(to) {
		to = filepath.Join(filepath.Dir(p), to)
	}
	if !under(filepath.Clean(to), m.root) {
		if m.Outside != nil {
			m.Outside("symlink", target)
		}
		return &fs.PathError{Op: "symlink", Path: target, Err: ErrOutside}
	}
	m.put(p, &memNode{mode: fs.ModeSymlink | 0o777, target: target, mtime: m.now()})
	return nil
}

func (m *Memory) Link(oldname, newname string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, n, err := m.lookup("link", oldname, false)
	if err != nil {
		return err
	}
	if n.mode.IsDir() {
		return &fs.PathError{Op: "link", Path: oldname, Err: errors.New("operation not permitted")}
	}
	p, _, err := m.lookup("link", newname, false)
	if err == nil {
		return &fs.PathError{Op: "link", Path: newname, Err: fs.ErrExist}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := m.parent("link", newname, p); err != nil {
		return err
	}
	m.put(p, &memNode{mode: n.mode, data: slices.Clone(n.data), target: n.target, mtime: n.mtime})
	return nil
}

func (m *Memory) Readlink(name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, n, err := m.lookup("readlink", name, false)
	if err != nil {
		return "", err
	}
	if n.mode&fs.ModeSymlink == 0 {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: errors.New("invalid argument")}
	}
	return n.target, nil
}

func (m *Memory) Chmod(name string, mode fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, n, err := m.lookup("chmod", name, true)
	if err != nil {
		return err
	}
	n.mode = n.mode.Type() | mode.Perm()
	return nil
}

func (m *Memory) Chtimes(name string, _, mtime time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, n, err := m.lookup("chtimes", name, true)
	if err != nil {
		return err
	}
	n.mtime = mtime
	return nil
}

func (m *Memory) tempName(pattern string) string {
	m.temp++
	r := strconv.Itoa(m.temp)
	if i := strings.LastIndex(pattern, "*"); i >= 0 {
		return pattern[:i] + r + pattern[i+1:]
	}
	return pattern + r
}

func (m *Memory) CreateTemp(dir, pattern string) (File, error) {
	if dir == "" {
		dir = m.TempDir()
	}
	for {
		m.mu.Lock()
		name := filepath.Join(dir, m.tempName(pattern))
		m.mu.Unlock()
		f, err := m.OpenFile(name, O_RDWR|O_CREATE|O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return f, err
	}
}

func (m *Memory) MkdirTemp(dir, pattern string) (string, error) {
	if dir == "" {
		dir = m.TempDir()
	}
	for {
		m.mu.Lock()
		name := filepath.Join(dir, m.tempName(pattern))
		m.mu.Unlock()
		err := m.Mkdir(name, 0o700)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return name, nil
	}
}

func (m *Memory) TempDir() string { return m.env["TMPDIR"] }

func (m *Memory) WalkDir(root string, fn fs.WalkDirFunc) error {
	info, err := m.Lstat(root)
	if err != nil {
		err = fn(root, nil, err)
	} else {
		err = m.walkDir(root, fs.FileInfoToDirEntry(info), fn)
	}
	if errors.Is(err, filepath.SkipDir) || errors.Is(err, filepath.SkipAll) {
		return nil
	}
	return err
}

func (m *Memory) walkDir(path string, d fs.DirEntry, fn fs.WalkDirFunc) error {
	if err := fn(path, d, nil); err != nil || !d.IsDir() {
		if errors.Is(err, filepath.SkipDir) && d.IsDir() {
			err = nil
		}
		return err
	}
	entries, err := m.ReadDir(path)
	if err != nil {
		if err = fn(path, d, err); err != nil {
			if errors.Is(err, filepath.SkipDir) && d.IsDir() {
				err = nil
			}
			return err
		}
	}
	for _, e := range entries {
		if err := m.walkDir(filepath.Join(path, e.Name()), e, fn); err != nil {
			if errors.Is(err, filepath.SkipDir) {
				break
			}
			return err
		}
	}
	return nil
}

func (m *Memory) Walk(root string, fn filepath.WalkFunc) error {
	return m.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fn(path, nil, err)
		}
		info, err := d.Info()
		return fn(path, info, err)
	})
}

func (m *Memory) EvalSymlinks(name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, _, err := m.lookup("evalsymlinks", name, true)
	if err != nil {
		return "", err
	}
	return p, nil
}

func (m *Memory) Glob(pattern string) ([]string, error) {
	if _, err := filepath.Match(pattern, ""); err != nil {
		return nil, err
	}
	if !strings.ContainsAny(pattern, `*?[\`) {
		if _, err := m.Lstat(pattern); err != nil {
			return nil, nil
		}
		return []string{pattern}, nil
	}
	dir, file := filepath.Split(pattern)
	dir = filepath.Clean(dir)
	dirs := []string{dir}
	if strings.ContainsAny(dir, `*?[\`) {
		var err error
		if dirs, err = m.Glob(dir); err != nil {
			return nil, err
		}
	}
	var out []string
	for _, d := range dirs {
		entries, err := m.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if ok, _ := filepath.Match(file, e.Name()); ok {
				out = append(out, filepath.Join(d, e.Name()))
			}
		}
	}
	return out, nil
}

func (m *Memory) UserHomeDir() (string, error) { return m.home, nil }
func (m *Memory) UserCacheDir() (string, error) {
	return filepath.Join(m.home, "Library", "Caches"), nil
}
func (m *Memory) UserConfigDir() (string, error) {
	return filepath.Join(m.home, "Library", "Application Support"), nil
}
func (m *Memory) Getenv(key string) string { return m.env[key] }
func (m *Memory) LookupEnv(key string) (string, bool) {
	v, ok := m.env[key]
	return v, ok
}

func (m *Memory) Environ() []string {
	out := make([]string, 0, len(m.env))
	for k, v := range m.env {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

func (m *Memory) Getwd() (string, error) {
	if wd := m.env["PWD"]; wd != "" && filepath.IsAbs(wd) && under(filepath.Clean(wd), m.root) {
		return filepath.Clean(wd), nil
	}
	return m.home, nil
}

func (m *Memory) In(dir string, env []string) *Memory {
	e := make(map[string]string, len(m.env)+len(env)+1)
	for k, v := range m.env {
		e[k] = v
	}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			e[k] = v
		}
	}
	if dir != "" {
		e["PWD"] = dir
	}
	v := *m
	v.env = e
	if h := e["HOME"]; h != "" && filepath.IsAbs(h) {
		v.home = filepath.Clean(h)
	}
	return &v
}

type memInfo struct {
	name  string
	size  int64
	mode  fs.FileMode
	mtime time.Time
}

func (i memInfo) Name() string       { return i.name }
func (i memInfo) Size() int64        { return i.size }
func (i memInfo) Mode() fs.FileMode  { return i.mode }
func (i memInfo) ModTime() time.Time { return i.mtime }
func (i memInfo) IsDir() bool        { return i.mode.IsDir() }
func (i memInfo) Sys() any           { return nil }

type memFile struct {
	m      *Memory
	n      *memNode
	name   string
	path   string
	flag   int
	off    int64
	dirOff int
	closed bool
}

var _ File = (*memFile)(nil)

func (f *memFile) Name() string { return f.name }

func (f *memFile) check(op string, write bool) error {
	if f.closed {
		return &fs.PathError{Op: op, Path: f.name, Err: fs.ErrClosed}
	}
	if write && f.flag&(O_WRONLY|O_RDWR) == 0 {
		return &fs.PathError{Op: op, Path: f.name, Err: errors.New("bad file descriptor")}
	}
	if !write && f.flag&O_WRONLY != 0 {
		return &fs.PathError{Op: op, Path: f.name, Err: errors.New("bad file descriptor")}
	}
	return nil
}

func (f *memFile) Read(p []byte) (int, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if err := f.check("read", false); err != nil {
		return 0, err
	}
	if f.n.mode.IsDir() {
		return 0, &fs.PathError{Op: "read", Path: f.name, Err: errors.New("is a directory")}
	}
	if f.off >= int64(len(f.n.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.n.data[f.off:])
	f.off += int64(n)
	return n, nil
}

func (f *memFile) ReadAt(p []byte, off int64) (int, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if err := f.check("read", false); err != nil {
		return 0, err
	}
	if off >= int64(len(f.n.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.n.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (f *memFile) Write(p []byte) (int, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if err := f.check("write", true); err != nil {
		return 0, err
	}
	if f.flag&O_APPEND != 0 {
		f.off = int64(len(f.n.data))
	}
	n := f.writeAt(p, f.off)
	f.off += int64(n)
	return n, nil
}

func (f *memFile) writeAt(p []byte, off int64) int {
	end := off + int64(len(p))
	if end > int64(len(f.n.data)) {
		grown := make([]byte, end)
		copy(grown, f.n.data)
		f.n.data = grown
	}
	copy(f.n.data[off:], p)
	f.n.mtime = f.m.now()
	return len(p)
}

func (f *memFile) WriteAt(p []byte, off int64) (int, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if err := f.check("write", true); err != nil {
		return 0, err
	}
	return f.writeAt(p, off), nil
}

func (f *memFile) WriteString(s string) (int, error) { return f.Write([]byte(s)) }

func (f *memFile) Seek(offset int64, whence int) (int64, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += f.off
	case io.SeekEnd:
		offset += int64(len(f.n.data))
	}
	if offset < 0 {
		return 0, &fs.PathError{Op: "seek", Path: f.name, Err: errors.New("invalid argument")}
	}
	f.off = offset
	return offset, nil
}

func (f *memFile) Stat() (fs.FileInfo, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	return f.m.info(f.path, f.n), nil
}

func (f *memFile) ReadDir(n int) ([]fs.DirEntry, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if !f.n.mode.IsDir() {
		return nil, &fs.PathError{Op: "readdir", Path: f.name, Err: errors.New("not a directory")}
	}
	all := f.m.entries(f.path)
	rest := all[min(f.dirOff, len(all)):]
	if n <= 0 {
		f.dirOff = len(all)
		return rest, nil
	}
	if len(rest) == 0 {
		return nil, io.EOF
	}
	rest = rest[:min(n, len(rest))]
	f.dirOff += len(rest)
	return rest, nil
}

func (f *memFile) Readdirnames(n int) ([]string, error) {
	entries, err := f.ReadDir(n)
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, err
}

func (f *memFile) Sync() error { return nil }

func (f *memFile) Chmod(mode fs.FileMode) error {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	f.n.mode = f.n.mode.Type() | mode.Perm()
	return nil
}

func (f *memFile) Truncate(size int64) error {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if err := f.check("truncate", true); err != nil {
		return err
	}
	if size < int64(len(f.n.data)) {
		f.n.data = f.n.data[:size]
	} else {
		f.writeAt(make([]byte, size-int64(len(f.n.data))), int64(len(f.n.data)))
	}
	return nil
}

func (f *memFile) Close() error {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if f.closed {
		return &fs.PathError{Op: "close", Path: f.name, Err: fs.ErrClosed}
	}
	f.closed = true
	return nil
}

type memRoot struct {
	m   *Memory
	dir string
}

func (r memRoot) Open(name string) (File, error) {
	if !filepath.IsLocal(name) {
		return nil, &fs.PathError{Op: "openat", Path: name, Err: errors.New("path escapes from parent")}
	}
	p := filepath.Join(r.dir, name)
	r.m.mu.Lock()
	resolved, err := r.m.resolve("openat", p, true)
	r.m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if !under(resolved, r.dir) {
		return nil, &fs.PathError{Op: "openat", Path: name, Err: errors.New("path escapes from parent")}
	}
	return r.m.Open(p)
}

func (r memRoot) at(op, name string, last bool) (string, error) {
	if !filepath.IsLocal(name) {
		return "", &fs.PathError{Op: op, Path: name, Err: errors.New("path escapes from parent")}
	}
	p := filepath.Join(r.dir, name)
	r.m.mu.Lock()
	resolved, err := r.m.resolve(op, p, last)
	r.m.mu.Unlock()
	if err != nil {
		return "", err
	}
	if !under(resolved, r.dir) {
		return "", &fs.PathError{Op: op, Path: name, Err: errors.New("path escapes from parent")}
	}
	return p, nil
}

func (r memRoot) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	p, err := r.at("openat", name, true)
	if err != nil {
		return nil, err
	}
	return r.m.OpenFile(p, flag, perm)
}

func (r memRoot) Lstat(name string) (fs.FileInfo, error) {
	p, err := r.at("lstatat", name, false)
	if err != nil {
		return nil, err
	}
	return r.m.Lstat(p)
}

func (r memRoot) MkdirAll(name string, perm fs.FileMode) error {
	p, err := r.at("mkdirat", name, true)
	if err != nil {
		return err
	}
	return r.m.MkdirAll(p, perm)
}

func (r memRoot) Symlink(target, link string) error {
	p, err := r.at("symlinkat", link, false)
	if err != nil {
		return err
	}
	return r.m.Symlink(target, p)
}

func (r memRoot) Rename(from, to string) error {
	f, err := r.at("renameat", from, false)
	if err != nil {
		return err
	}
	t, err := r.at("renameat", to, false)
	if err != nil {
		return err
	}
	return r.m.Rename(f, t)
}

func (r memRoot) Remove(name string) error {
	p, err := r.at("unlinkat", name, false)
	if err != nil {
		return err
	}
	return r.m.Remove(p)
}

func (r memRoot) FS() fs.FS    { return memRootFS(r) }
func (r memRoot) Close() error { return nil }

type memRootFS memRoot

func (r memRootFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	f, err := memRoot(r).Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	return f.(*memFile), nil
}

func (r memRootFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	return r.m.ReadDir(filepath.Join(r.dir, filepath.FromSlash(name)))
}

func (r memRoot) Fenced(deny ...string) (Root, error) {
	return fencedMem{memRoot: r, deny: deny}, nil
}

type fencedMem struct {
	memRoot
	deny []string
}

func (r fencedMem) check(op, name string, plain bool) (string, error) {
	if !filepath.IsLocal(name) {
		return "", &fs.PathError{Op: op, Path: name, Err: errors.New("path escapes from parent")}
	}
	name = filepath.Clean(name)
	parts := strings.Split(name, string(filepath.Separator))
	at := r.dir
	for i, p := range parts {
		at = filepath.Join(at, p)
		if IsGitName(p) {
			return "", &fs.PathError{Op: op, Path: at, Err: ErrFenced}
		}
		for _, d := range r.deny {
			if at == filepath.Clean(d) || under(at, filepath.Clean(d)) {
				return "", &fs.PathError{Op: op, Path: at, Err: ErrFenced}
			}
		}
		info, err := r.m.Lstat(at)
		if err != nil {
			break
		}
		last := i == len(parts)-1
		if info.Mode()&fs.ModeSymlink != 0 && (!last || plain) {
			return "", &fs.PathError{Op: op, Path: at, Err: fmt.Errorf("a link: %w", ErrFenced)}
		}
		if last && plain && !info.Mode().IsRegular() {
			return "", &fs.PathError{Op: op, Path: at, Err: fmt.Errorf("not a plain file: %w", ErrFenced)}
		}
	}
	return filepath.Join(r.dir, name), nil
}

func (r fencedMem) Open(name string) (File, error) { return r.OpenFile(name, os.O_RDONLY, 0) }

func (r fencedMem) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	p, err := r.check("openat", name, true)
	if err != nil {
		return nil, err
	}
	return r.m.OpenFile(p, flag, perm)
}

func (r fencedMem) Lstat(name string) (fs.FileInfo, error) {
	p, err := r.check("lstatat", name, false)
	if err != nil {
		return nil, err
	}
	return r.m.Lstat(p)
}

func (r fencedMem) MkdirAll(name string, perm fs.FileMode) error {
	p, err := r.check("mkdirat", name, false)
	if err != nil {
		return err
	}
	if info, err := r.m.Lstat(p); err == nil && !info.IsDir() {
		return &fs.PathError{Op: "mkdirat", Path: p, Err: fmt.Errorf("not a folder: %w", ErrFenced)}
	}
	return r.m.MkdirAll(p, perm)
}

func (r fencedMem) Symlink(target, link string) error {
	p, err := r.check("symlinkat", link, false)
	if err != nil {
		return err
	}
	return r.m.Symlink(target, p)
}

func (r fencedMem) Rename(from, to string) error {
	f, err := r.check("renameat", from, false)
	if err != nil {
		return err
	}
	t, err := r.check("renameat", to, false)
	if err != nil {
		return err
	}
	return r.m.Rename(f, t)
}

func (r fencedMem) Remove(name string) error {
	p, err := r.check("unlinkat", name, false)
	if err != nil {
		return err
	}
	return r.m.Remove(p)
}
