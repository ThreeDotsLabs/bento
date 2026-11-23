package fswatch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type inotify struct {
	w    *Watcher
	fd   int
	wake [2]int

	mu    sync.Mutex
	dirs  map[int]string
	wds   map[string]int
	roots []string
	full  bool
	gone  chan struct{}
}

const inotifyMask = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_CLOSE_WRITE |
	unix.IN_ATTRIB | unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF |
	unix.IN_DONT_FOLLOW | unix.IN_EXCL_UNLINK

func newBackend(w *Watcher) (backend, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	in := &inotify{w: w, fd: fd, dirs: map[int]string{}, wds: map[string]int{}, gone: make(chan struct{})}
	if err := unix.Pipe2(in.wake[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	crash.Go("fswatch inotify", in.read)
	return in, nil
}

func (in *inotify) setRoots(roots []string) error {
	in.mu.Lock()
	defer in.mu.Unlock()
	keep := map[string]bool{}
	for _, r := range roots {
		if _, err := os.Lstat(r); err != nil {
			return err
		}
		in.addTree(r, keep, nil)
	}
	for dir, wd := range in.wds {
		if !keep[dir] {
			_, _ = unix.InotifyRmWatch(in.fd, uint32(wd))
			delete(in.wds, dir)
			delete(in.dirs, wd)
		}
	}
	in.roots = append([]string(nil), roots...)
	return nil
}

func (in *inotify) addTree(dir string, keep map[string]bool, created *[]Event) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != dir && in.w.opts.Ignore(p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if created != nil && p != dir {
			op := Create
			if d.IsDir() {
				op |= IsDir
			}
			*created = append(*created, Event{Path: p, Op: op})
		}
		if !d.IsDir() {
			return nil
		}
		if keep != nil {
			keep[p] = true
		}
		if _, ok := in.wds[p]; ok {
			return nil
		}
		wd, err := unix.InotifyAddWatch(in.fd, p, inotifyMask|unix.IN_ONLYDIR)
		if err != nil {
			if errors.Is(err, unix.ENOSPC) {
				in.full = true
				return fs.SkipAll
			}
			return nil
		}
		in.wds[p], in.dirs[wd] = wd, p
		return nil
	})
}

func (in *inotify) close() {
	_, _ = unix.Write(in.wake[1], []byte{0})
	<-in.gone
	_ = unix.Close(in.fd)
	_ = unix.Close(in.wake[0])
	_ = unix.Close(in.wake[1])
}

func (in *inotify) read() {
	defer close(in.gone)
	buf := make([]byte, 64<<10)
	fds := []unix.PollFd{{Fd: int32(in.fd), Events: unix.POLLIN}, {Fd: int32(in.wake[0]), Events: unix.POLLIN}}
	for {
		if _, err := unix.Poll(fds, -1); err != nil && !errors.Is(err, unix.EINTR) {
			return
		}
		if fds[1].Revents != 0 {
			return
		}
		for {
			n, err := unix.Read(in.fd, buf)
			if n <= 0 || err != nil {
				break
			}
			in.w.push(in.parse(buf[:n]))
		}
	}
}

func (in *inotify) parse(b []byte) []Event {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []Event
	for len(b) >= unix.SizeofInotifyEvent {
		raw := (*unix.InotifyEvent)(unsafe.Pointer(&b[0]))
		size := unix.SizeofInotifyEvent + int(raw.Len)
		if size > len(b) {
			break
		}
		name := strings.TrimRight(string(b[unix.SizeofInotifyEvent:size]), "\x00")
		b = b[size:]
		mask := raw.Mask
		if mask&unix.IN_Q_OVERFLOW != 0 {
			out = append(out, in.rescanAll()...)
			continue
		}
		dir, ok := in.dirs[int(raw.Wd)]
		if !ok {
			continue
		}
		if mask&unix.IN_IGNORED != 0 {
			delete(in.dirs, int(raw.Wd))
			if in.wds[dir] == int(raw.Wd) {
				delete(in.wds, dir)
			}
			continue
		}
		if mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF) != 0 {
			if in.isRoot(dir) {
				out = append(out, Event{Path: dir, Op: MustRescan})
			}
			continue
		}
		path := dir
		if name != "" {
			path = filepath.Join(dir, name)
		}
		op := opOfInotify(mask)
		if op == 0 {
			continue
		}
		out = append(out, Event{Path: path, Op: op})
		if op&IsDir != 0 && mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 && !in.w.opts.Ignore(path) {
			in.addTree(path, nil, &out)
		}
	}
	if in.full {
		in.full = false
		out = append(out, in.rescanAll()...)
	}
	return out
}

func (in *inotify) isRoot(dir string) bool {
	for _, r := range in.roots {
		if r == dir {
			return true
		}
	}
	return false
}

func (in *inotify) rescanAll() []Event {
	out := make([]Event, 0, len(in.roots))
	for _, r := range in.roots {
		out = append(out, Event{Path: r, Op: MustRescan})
	}
	return out
}

func opOfInotify(m uint32) Op {
	var op Op
	if m&unix.IN_CREATE != 0 {
		op |= Create
	}
	if m&unix.IN_DELETE != 0 {
		op |= Remove
	}
	if m&(unix.IN_MODIFY|unix.IN_CLOSE_WRITE|unix.IN_ATTRIB) != 0 {
		op |= Modify
	}
	if m&(unix.IN_MOVED_FROM|unix.IN_MOVED_TO) != 0 {
		op |= Rename
	}
	if op != 0 && m&unix.IN_ISDIR != 0 {
		op |= IsDir
	}
	return op
}
