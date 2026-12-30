package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const MaxLenders = 3

const cloneStopWait = 10 * time.Second

type CloneRun struct {
	URL, Dir string
	Lenders  []string
	Out      io.Writer
	Refused  func(lender, why string)
}

type CloneResult struct {
	Err               error
	Cancelled         bool
	Lent              []string
	Refused           map[string]string
	Received, Objects int
	Left              bool
}

type lender struct{ checkout, common string }

func RunClone(fsys files.FS, ctx context.Context, c CloneRun) CloneResult {
	res := CloneResult{}
	var lenders []lender
	for _, dir := range c.Lenders {
		if len(lenders) == MaxLenders {
			break
		}
		common, err := CommonDir(fsys, dir)
		if err != nil {
			if res.Refused == nil {
				res.Refused = map[string]string{}
			}
			res.Refused[dir] = err.Error()
			if c.Refused != nil {
				c.Refused(dir, err.Error())
			}
			continue
		}
		if !hasLender(lenders, common) {
			lenders = append(lenders, lender{checkout: dir, common: common})
		}
	}
	args := []string{"clone", "--progress"}
	for _, l := range lenders {
		args = append(args, "--reference-if-able", l.common)
	}
	if len(lenders) > 0 {
		args = append(args, "--dissociate")
	}
	args = append(args, "--end-of-options", c.URL, c.Dir)
	var made os.FileInfo
	switch err := fsys.Mkdir(c.Dir, 0o755); {
	case err == nil:
		if made, err = fsys.Lstat(c.Dir); err != nil {
			res.Left = !errors.Is(err, fs.ErrNotExist)
			res.Err = fmt.Errorf("reading the folder %s made for the clone: %w", c.Dir, err)
			return res
		}
	case !errors.Is(err, fs.ErrExist):
		res.Err = fmt.Errorf("making the folder %s for the clone: %w", c.Dir, err)
		return res
	}
	tidy := func() {
		if made == nil {
			return
		}
		if now, err := fsys.Lstat(c.Dir); err == nil && os.SameFile(made, now) && onlyGits(fsys, c.Dir) {
			_ = fsys.RemoveAll(c.Dir)
		}
		_, serr := fsys.Lstat(c.Dir)
		res.Left = serr == nil
	}
	cmd := gitcmd.Fetch(fsys, filepath.Dir(c.Dir), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	w := &cloneWatch{lenders: lenders, told: c.Refused}
	var out io.Writer = w
	if c.Out != nil {
		out = io.MultiWriter(c.Out, w)
	}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		res.Err = err
		tidy()
		return res
	}
	done := make(chan struct{})
	crash.Go("cloning", func() {
		select {
		case <-ctx.Done():
			signalGroup(cmd, syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(cloneStopWait):
				signalGroup(cmd, syscall.SIGKILL)
			}
		case <-done:
		}
	})
	err := cmd.Wait()
	close(done)
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	w.flush()
	w.mu.Lock()
	res.Received = w.received
	refused, fatal := w.refused, w.fatal
	w.mu.Unlock()
	for _, l := range lenders {
		if why, ok := refused[l.common]; ok {
			if res.Refused == nil {
				res.Refused = map[string]string{}
			}
			res.Refused[l.checkout] = why
			continue
		}
		res.Lent = append(res.Lent, l.checkout)
	}
	if err == nil {
		res.Objects, _ = countObjects(fsys, c.Dir)
		return res
	}
	res.Err = err
	if fatal != "" {
		res.Err = errors.New(fatal)
		gitcmd.SawFailure(fsys, fatal)
	}
	if ctx.Err() != nil {
		res.Cancelled, res.Err = true, ctx.Err()
	}
	tidy()
	return res
}

func onlyGits(fsys files.FS, dir string) bool {
	if fi, err := fsys.Lstat(dir); err != nil || !fi.IsDir() {
		return false
	}
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() != ".git" || e.Type() != fs.ModeDir {
			return false
		}
	}
	return true
}

func hasLender(ls []lender, common string) bool {
	for _, l := range ls {
		if l.common == common {
			return true
		}
	}
	return false
}

func signalGroup(cmd *exec.Cmd, sig syscall.Signal) {
	if syscall.Kill(-cmd.Process.Pid, sig) != nil {
		_ = cmd.Process.Signal(sig)
	}
}

func CommonDir(fsys files.FS, dir string) (string, error) {
	out, err := gitcmd.Run(fsys, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", fmt.Errorf("%s is not a git repository", dir)
	}
	p := strings.TrimSpace(out)
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return filepath.Clean(p), nil
}

func countObjects(fsys files.FS, dir string) (int, error) {
	out, err := gitcmd.Run(fsys, dir, "count-objects", "-v")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ": ")
		if !ok || k != "count" && k != "in-pack" {
			continue
		}
		var c int
		if _, err := fmt.Sscan(v, &c); err == nil {
			n += c
		}
	}
	return n, nil
}

type cloneWatch struct {
	mu       sync.Mutex
	part     []byte
	received int
	refused  map[string]string
	fatal    string
	lenders  []lender
	told     func(lender, why string)
}

func (w *cloneWatch) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.part = append(w.part, b...)
	for {
		i := bytes.IndexAny(w.part, "\r\n")
		if i < 0 {
			return len(b), nil
		}
		w.line(string(w.part[:i]))
		w.part = w.part[i+1:]
	}
}

func (w *cloneWatch) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.part) > 0 {
		w.line(string(w.part))
		w.part = nil
	}
}

func (w *cloneWatch) line(s string) {
	s = strings.TrimSpace(s)
	if p, ok := ParsePushProgress(s); ok && p.Phase == "Receiving objects" {
		w.received = p.Total
		return
	}
	if path, why, ok := RefusedReference(s); ok {
		if w.refused == nil {
			w.refused = map[string]string{}
		}
		w.refused[path] = why
		for _, l := range w.lenders {
			if l.common == path && w.told != nil {
				w.told(l.checkout, why)
			}
		}
		return
	}
	if rest, ok := strings.CutPrefix(s, "fatal: "); ok {
		w.fatal = rest
	}
}

func RefusedReference(line string) (path, why string, ok bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "info: Could not add alternate for '")
	if !ok {
		return "", "", false
	}
	path, why, ok = strings.Cut(rest, "': ")
	if !ok {
		return "", "", false
	}
	if i := strings.LastIndex(why, "' "); i >= 0 {
		why = why[i+2:]
	}
	return path, strings.TrimSuffix(why, "."), true
}
