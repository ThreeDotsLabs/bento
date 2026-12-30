package files

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/noio"
)

type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
	Open(name string) (File, error)
	OpenRoot(name string) (Root, error)
	OpenFile(name string, flag int, perm fs.FileMode) (File, error)
	Create(name string) (File, error)
	Stat(name string) (fs.FileInfo, error)
	Lstat(name string) (fs.FileInfo, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Mkdir(name string, perm fs.FileMode) error
	MkdirAll(name string, perm fs.FileMode) error
	Remove(name string) error
	RemoveAll(name string) error
	Rename(from, to string) error
	Symlink(target, link string) error
	Link(oldname, newname string) error
	Readlink(name string) (string, error)
	Chmod(name string, mode fs.FileMode) error
	Chtimes(name string, atime, mtime time.Time) error
	CreateTemp(dir, pattern string) (File, error)
	MkdirTemp(dir, pattern string) (string, error)
	TempDir() string
	WalkDir(root string, fn fs.WalkDirFunc) error
	Walk(root string, fn filepath.WalkFunc) error
	EvalSymlinks(name string) (string, error)
	Glob(pattern string) ([]string, error)

	UserHomeDir() (string, error)
	UserCacheDir() (string, error)
	UserConfigDir() (string, error)
	Getenv(key string) string
	LookupEnv(key string) (string, bool)
	Environ() []string
	Getwd() (string, error)
}

type File interface {
	io.Reader
	io.Writer
	io.Closer
	io.Seeker
	io.ReaderAt
	io.WriterAt
	Name() string
	Stat() (fs.FileInfo, error)
	ReadDir(n int) ([]fs.DirEntry, error)
	Readdirnames(n int) ([]string, error)
	Sync() error
	Chmod(mode fs.FileMode) error
	Truncate(size int64) error
	WriteString(s string) (int, error)
}

type Root interface {
	Open(name string) (File, error)
	OpenFile(name string, flag int, perm fs.FileMode) (File, error)
	Lstat(name string) (fs.FileInfo, error)
	MkdirAll(name string, perm fs.FileMode) error
	Symlink(target, link string) error
	Rename(from, to string) error
	Remove(name string) error
	FS() fs.FS
	Close() error
}

type osRoot struct{ *os.Root }

func (r osRoot) Open(name string) (File, error) {
	f, err := r.Root.Open(name)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (r osRoot) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	return fileOf(r.Root.OpenFile(name, flag, perm))
}

func (r osRoot) Symlink(target, link string) error { return r.Root.Symlink(target, link) }

func fileOf(f *os.File, err error) (File, error) {
	if err != nil {
		return nil, err
	}
	return f, nil
}

type OS struct{}

var _ FS = OS{}

func (OS) ReadFile(name string) ([]byte, error) {
	noio.Check("files")
	return os.ReadFile(name)
}
func (OS) WriteFile(name string, d []byte, p fs.FileMode) error {
	noio.Check("files")
	return os.WriteFile(name, d, p)
}
func (OS) Open(name string) (File, error) {
	noio.Check("files")
	return fileOf(os.Open(name))
}
func (OS) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	noio.Check("files")
	return fileOf(os.OpenFile(name, flag, perm))
}
func (OS) OpenRoot(name string) (Root, error) {
	noio.Check("files")
	r, err := os.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return osRoot{r}, nil
}
func (OS) Create(name string) (File, error) {
	noio.Check("files")
	return fileOf(os.Create(name))
}
func (OS) Stat(name string) (fs.FileInfo, error) {
	noio.Check("files")
	return os.Stat(name)
}
func (OS) Lstat(name string) (fs.FileInfo, error) {
	noio.Check("files")
	return os.Lstat(name)
}
func (OS) ReadDir(name string) ([]fs.DirEntry, error) {
	noio.Check("files")
	return os.ReadDir(name)
}
func (OS) Mkdir(name string, perm fs.FileMode) error {
	noio.Check("files")
	return os.Mkdir(name, perm)
}
func (OS) MkdirAll(name string, perm fs.FileMode) error {
	noio.Check("files")
	return os.MkdirAll(name, perm)
}
func (OS) Remove(name string) error {
	noio.Check("files")
	return os.Remove(name)
}
func (OS) RemoveAll(name string) error {
	noio.Check("files")
	return os.RemoveAll(name)
}
func (OS) Rename(from, to string) error {
	noio.Check("files")
	return os.Rename(from, to)
}
func (OS) Symlink(target, link string) error {
	noio.Check("files")
	return os.Symlink(target, link)
}
func (OS) Link(oldname, newname string) error {
	noio.Check("files")
	return os.Link(oldname, newname)
}
func (OS) Readlink(name string) (string, error) {
	noio.Check("files")
	return os.Readlink(name)
}
func (OS) Chmod(name string, mode fs.FileMode) error {
	noio.Check("files")
	return os.Chmod(name, mode)
}
func (OS) Chtimes(name string, a, m time.Time) error {
	noio.Check("files")
	return os.Chtimes(name, a, m)
}
func (OS) CreateTemp(dir, pattern string) (File, error) {
	noio.Check("files")
	return fileOf(os.CreateTemp(dir, pattern))
}
func (OS) MkdirTemp(dir, pattern string) (string, error) {
	noio.Check("files")
	return os.MkdirTemp(dir, pattern)
}
func (OS) TempDir() string {
	noio.Check("files")
	return os.TempDir()
}
func (OS) WalkDir(root string, fn fs.WalkDirFunc) error {
	noio.Check("files")
	return filepath.WalkDir(root, fn)
}
func (OS) Walk(root string, fn filepath.WalkFunc) error {
	noio.Check("files")
	return filepath.Walk(root, fn)
}
func (OS) EvalSymlinks(name string) (string, error) {
	noio.Check("files")
	return filepath.EvalSymlinks(name)
}
func (OS) Glob(pattern string) ([]string, error) {
	noio.Check("files")
	return filepath.Glob(pattern)
}
func (OS) UserHomeDir() (string, error) {
	noio.Check("files")
	return os.UserHomeDir()
}
func (OS) UserCacheDir() (string, error) {
	noio.Check("files")
	return os.UserCacheDir()
}
func (OS) UserConfigDir() (string, error) {
	noio.Check("files")
	return os.UserConfigDir()
}
func (OS) Getenv(key string) string {
	noio.Check("files")
	return os.Getenv(key)
}
func (OS) LookupEnv(key string) (string, bool) {
	noio.Check("files")
	return os.LookupEnv(key)
}
func (OS) Environ() []string {
	noio.Check("files")
	return os.Environ()
}
func (OS) Getwd() (string, error) {
	noio.Check("files")
	return os.Getwd()
}

func Abs(fsys FS, path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	wd, err := fsys.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, path), nil
}

type ManyReader interface {
	ReadMany(names []string, maxSize int64) (reads []Read, ok bool)
}

type HeadReader interface {
	ReadHeads(names []string, most int64) (reads []Read, ok bool)
}

type Read struct {
	Name     string
	Data     []byte
	Info     fs.FileInfo
	Err      error
	TooLarge bool
}
