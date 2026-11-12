package crash

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const KeepSame = 3

type Report struct {
	Where  string
	Value  string
	Origin string
	Stack  string
	At     time.Time
	Times  int
}

type Frame struct {
	Func string
	File string
}

func (r Report) Frames() []Frame {
	lines := strings.Split(r.Stack, "\n")
	start := 0
	for i, l := range lines {
		if strings.HasPrefix(l, "panic(") {
			start = i + 2
		}
	}
	var out []Frame
	for j := start; j+1 < len(lines); j += 2 {
		fn, at := lines[j], strings.TrimSpace(lines[j+1])
		if !strings.Contains(fn, "bento/") && !strings.HasPrefix(fn, "main.") || strings.Contains(fn, "/internal/crash.") {
			continue
		}
		out = append(out, frame(fn, at))
	}
	return out
}

func frame(fn, at string) Frame {
	if k := strings.LastIndex(fn, "("); k > 0 {
		fn = fn[:k]
	}
	fn = fn[strings.LastIndex(fn, "/")+1:]
	at, _, _ = strings.Cut(at, " ")
	return Frame{Func: fn, File: filepath.Base(at)}
}

func (r Report) Text(version, screen string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s\n", version, r.At.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "Panic while %s\n", r.Where)
	if screen != "" {
		fmt.Fprintf(&b, "On screen: %s\n", screen)
	}
	if r.Origin != "" {
		fmt.Fprintf(&b, "Started in: %s\n", r.Origin)
	}
	fmt.Fprintf(&b, "Said: %s\n", r.Value)
	fmt.Fprintf(&b, "Times: %d\n\n", r.Times)
	b.WriteString(r.Stack)
	return b.String()
}

func (r Report) What() string {
	if r.Origin == "" {
		return r.Value
	}
	return r.Value + ", first in " + r.Origin
}

func origin(stack string) string {
	lines := strings.Split(stack, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if !strings.HasPrefix(lines[i], "panic(") {
			continue
		}
		for j := i + 2; j+1 < len(lines); j += 2 {
			if strings.HasPrefix(lines[j], "runtime.") {
				continue
			}
			f := frame(lines[j], strings.TrimSpace(lines[j+1]))
			return f.Func + " (" + f.File + ")"
		}
	}
	return ""
}

type Recorder struct {
	mu      sync.Mutex
	fsys    files.FS
	path    string
	wake    func()
	pending []Report
	seen    map[string]int
	Now     func() time.Time
}

func New(fsys files.FS, path string) *Recorder {
	return &Recorder{fsys: fsys, path: path, seen: map[string]int{}}
}

func (r *Recorder) Configure(fsys files.FS, path string, wake func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fsys, r.path, r.wake = fsys, path, wake
}

func (r *Recorder) Guard(where string, f func()) bool {
	rep, ok := r.Catch(where, f)
	if !ok {
		r.Notify(rep)
	}
	return ok
}

func (r *Recorder) Catch(where string, f func()) (rep Report, ok bool) {
	defer func() {
		if v := recover(); v != nil {
			rep, ok = r.record(where, v, debug.Stack()), false
		}
	}()
	f()
	return Report{}, true
}

func (r *Recorder) Notify(rep Report) {
	if rep.Times != 1 {
		return
	}
	r.mu.Lock()
	r.pending = append(r.pending, rep)
	wake := r.wake
	r.mu.Unlock()
	if wake != nil {
		wake()
	}
}

func (r *Recorder) Record(where string, v any, stack []byte) Report {
	return r.record(where, v, stack)
}

func (r *Recorder) Recover(where string) {
	if v := recover(); v != nil {
		r.Notify(r.record(where, v, debug.Stack()))
	}
}

func (r *Recorder) Go(where string, f func()) {
	go r.Guard(where, f)
}

func (r *Recorder) Drain() []Report {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.pending
	r.pending = nil
	return out
}

func (r *Recorder) Path() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.path
}

func (r *Recorder) record(where string, v any, stack []byte) Report {
	at := time.Now
	if r.Now != nil {
		at = r.Now
	}
	rep := Report{Where: where, Value: fmt.Sprint(v), Origin: origin(string(stack)), Stack: string(stack), At: at()}
	key := where + "\x00" + rep.Value + "\x00" + rep.Origin
	r.mu.Lock()
	r.seen[key]++
	rep.Times = r.seen[key]
	fsys, path := r.fsys, r.path
	r.mu.Unlock()
	if rep.Times <= KeepSame {
		write(fsys, path, rep)
	}
	return rep
}

func write(fsys files.FS, path string, rep Report) {
	line := fmt.Sprintf("%s panic while %s: %s\n%s\n", rep.At.Format(time.RFC3339), rep.Where, rep.What(), rep.Stack)
	fmt.Fprint(os.Stderr, "bento recovered from a "+line)
	if path == "" || fsys == nil {
		return
	}
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "bento: the crash log: %v\n", err)
		return
	}
	f, err := fsys.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bento: the crash log: %v\n", err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		fmt.Fprintf(os.Stderr, "bento: the crash log: %v\n", err)
	}
}

var Default = New(nil, "")

func Guard(where string, f func()) bool { return Default.Guard(where, f) }

func Catch(where string, f func()) (Report, bool) { return Default.Catch(where, f) }

func Recover(where string) {
	if v := recover(); v != nil {
		Default.Notify(Default.record(where, v, debug.Stack()))
	}
}

func Go(where string, f func()) { Default.Go(where, f) }
