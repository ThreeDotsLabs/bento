package perf

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	VerdictLock       = "Waiting for a lock"
	VerdictGhostty    = "Inside libghostty"
	VerdictBusy       = "Busy computing"
	VerdictWaiting    = "Waiting for a program or the disk"
	VerdictStopped    = "bento stopped as a whole"
	VerdictMacBusy    = "The Mac was busy"
	VerdictGPU        = "Drawing on the GPU"
	VerdictUnclear    = "Unclear"
	VerdictNoCore     = "Not given a core"
	VerdictMemory     = "Waiting for memory"
	VerdictDocker     = "Waiting for Docker"
	VerdictMainThread = "The main thread stopped answering"
	VerdictDrawable   = "Waiting for macOS to take the frame"
	VerdictCompositor = "Waiting for the compositor to take the frame"
)

var Verdicts = []string{
	VerdictLock, VerdictGhostty, VerdictBusy, VerdictWaiting, VerdictStopped,
	VerdictMacBusy, VerdictGPU, VerdictUnclear, VerdictNoCore, VerdictMemory,
	VerdictDocker, VerdictMainThread, VerdictDrawable, VerdictCompositor,
}

const ScreenUnfocused = "window not focused"

const (
	moduleMarker     = "bento/"
	ghosttyMarker    = "libghostty"
	ghosttyType      = "(*Ghostty)"
	stoppedThreshold = 250 * time.Millisecond
	notRunningBelow  = 50.0
	pagesMatter      = 1000
)

func short(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

type Evidence struct {
	Stacks, Stacks2       string
	BentoCPU, MachineCPU  float64
	CPUMeasured           bool
	Pressure              string
	WatchdogLate          time.Duration
	PageIns, Decompressed uint64
	GC                    GCStat
	Cores                 int
	MainThread            bool
}

type Verdicted struct {
	Verdict string
	Where   string
	Detail  string
	Moved   bool
}

var frameMarkers = []string{
	moduleMarker + "internal/ui.(*UI).Layout",
	moduleMarker + "internal/app.(*App).Tick",
	moduleMarker + "cmd/bento.run",
}

var frameLoop = regexp.MustCompile(`(?m)^main\.run\(`)

var drawableMarkers = []string{
	"gioui.org/app._Cfunc_nextDrawable",
	"gioui.org/app._Cfunc_presentDrawable",
}

const eglSwapMarker = "gioui.org/internal/egl._Cfunc_eglSwapBuffers"

func withDrawable(main rawGoroutine) (where string, ok bool) {
	switch {
	case strings.Contains(main.body, drawableMarkers[0]):
		return "app.(*mtlContext).RenderTarget", true
	case strings.Contains(main.body, drawableMarkers[1]):
		return "app.(*mtlContext).Present", true
	}
	return "", false
}

const renderMarker = "gioui.org/gpu"

func Verdict(e Evidence) Verdicted {
	cores := e.Cores
	if cores <= 0 {
		cores = runtime.NumCPU()
	}
	find := frameGoroutine
	if e.MainThread {
		find = mainGoroutine
	}
	first := parseGoroutines(e.Stacks)
	frame, ok := find(first)
	out := Verdicted{Verdict: VerdictUnclear}
	if ok {
		out.Where = frame.where
		out.Detail = frame.state
	}
	if second, ok2 := find(parseGoroutines(e.Stacks2)); ok2 && ok {
		out.Moved = second.where != frame.where
	}

	switch {
	case e.WatchdogLate >= stoppedThreshold:
		out.Verdict = VerdictStopped
		out.Detail = fmt.Sprintf("nothing ran for %s: garbage collection, or macOS stopped the process", short(e.WatchdogLate))
		return out
	case e.Pressure == "critical" || e.MachineCPU-e.BentoCPU >= 85*float64(cores):
		out.Verdict = VerdictMacBusy
		out.Detail = fmt.Sprintf("the Mac was at %.0f%% of %d cores", e.MachineCPU, cores)
		if e.Pressure == "critical" {
			out.Detail += ", memory pressure critical"
		}
		return out
	case e.MainThread:
		out.Verdict = VerdictMainThread
		out.Detail = "no frame was being drawn; the main thread was not taking clicks, keys or work from bento"
		if ok {
			out.Detail = frame.state + ": " + out.Detail
		}
		return out
	case !ok:
		return out
	case frame.docker:
		out.Verdict = VerdictDocker
		out.Detail = fmt.Sprintf("%s: a call to the container engine on the window's goroutine", frame.state)
		return out
	}
	if main, ok := mainThread(first); ok && frame.where == "" {
		if where, ok := withDrawable(main); ok {
			out.Verdict, out.Where = VerdictDrawable, where
			out.Detail = "bento's frame was finished; the main thread waited for macOS to hand out a drawable or to take the drawn one"
			return out
		}
	}
	if where, detail, ok := rendering(first); ok && frame.where == "" {
		out.Verdict, out.Where, out.Detail = VerdictGPU, where, detail
		return out
	}

	inCode := frame.state == "running" || frame.state == "runnable" ||
		(frame.cgo && strings.Contains(frame.state, "syscall"))
	if inCode && e.CPUMeasured && e.BentoCPU < notRunningBelow {
		paged := fmt.Sprintf("%d pages back from the compressor, %d from disk", e.Decompressed, e.PageIns)
		out.Verdict = VerdictNoCore
		out.Detail = fmt.Sprintf("bento got %.0f%% of one core with the Mac at %.0f%% of %d; %s", e.BentoCPU, e.MachineCPU, cores, paged)
		if e.Decompressed+e.PageIns >= pagesMatter {
			out.Verdict = VerdictMemory
			out.Detail = fmt.Sprintf("%s, at %.0f%% of one core", paged, e.BentoCPU)
		}
		return out
	}

	switch {
	case isLock(frame.state):
		out.Verdict = VerdictLock
		if holder, ok := lockHolder(first, frame); ok {
			out.Detail = fmt.Sprintf("%s; probably held by %s", frame.state, holder)
		}
	case strings.Contains(frame.state, "syscall") && frame.swap:
		out.Verdict, out.Where = VerdictCompositor, "egl.(*Context).Present"
		out.Detail = "bento's frame was drawn; eglSwapBuffers waited for the compositor to give a buffer back, as it does for a window out of sight"
	case strings.Contains(frame.state, "syscall"):
		if frame.cgo {
			out.Verdict = VerdictGhostty
			out.Detail = "a cgo call into the terminal emulator"
		} else {
			out.Verdict = VerdictWaiting
			out.Detail = "in a syscall: a program, a pipe or a file"
		}
	case frame.state == "running" || frame.state == "runnable":
		out.Verdict = VerdictBusy
		out.Detail = fmt.Sprintf("running Go code at %.0f%% of one core", e.BentoCPU)
		switch {
		case e.GC.Cycles == 1:
			out.Detail += fmt.Sprintf("; a garbage collection ended in it (%.2f s of CPU)", e.GC.CPU.Seconds())
		case e.GC.Cycles > 1:
			out.Detail += fmt.Sprintf("; %d garbage collections ended in it (%.2f s of CPU)", e.GC.Cycles, e.GC.CPU.Seconds())
		}
		if out.Moved {
			out.Detail += "; it moved between the two stacks, so it was working, not stuck"
		}
	case strings.HasPrefix(frame.state, "chan "), strings.HasPrefix(frame.state, "select"), strings.Contains(frame.state, "IO wait"):
		out.Verdict = VerdictWaiting
		out.Detail = fmt.Sprintf("%s: waiting for something else to answer", frame.state)
	}
	return out
}

type goroutine struct {
	id      string
	state   string
	where   string
	pkg     string
	entry   string
	cgo     bool
	running bool
	docker  bool
	swap    bool
}

func frameGoroutine(dump []rawGoroutine) (goroutine, bool) {
	for _, g := range dump {
		if frameLoop.MatchString(g.body) {
			return summarise(g), true
		}
		for _, m := range frameMarkers {
			if strings.Contains(g.body, m) {
				return summarise(g), true
			}
		}
	}
	return goroutine{}, false
}

func mainThread(dump []rawGoroutine) (rawGoroutine, bool) {
	for _, g := range dump {
		if g.id == "1" {
			return g, true
		}
	}
	return rawGoroutine{}, false
}

func mainGoroutine(dump []rawGoroutine) (goroutine, bool) {
	g, ok := mainThread(dump)
	if !ok {
		return goroutine{}, false
	}
	return summarise(g), true
}

func rendering(dump []rawGoroutine) (where, detail string, ok bool) {
	for _, g := range dump {
		if !strings.Contains(g.body, renderMarker) {
			continue
		}
		var calls []string
		for line := range strings.SplitSeq(g.body, "\n") {
			if strings.HasPrefix(line, "\t") || !strings.HasPrefix(line, renderMarker) {
				continue
			}
			fn := line
			if i := strings.LastIndex(fn, "("); i > 0 {
				fn = fn[:i]
			}
			fn = strings.TrimPrefix(fn, "gioui.org/")
			fn = strings.TrimPrefix(fn, "gpu/internal/")
			calls = append(calls, fn)
			if where == "" && strings.HasPrefix(line, renderMarker+".") {
				where = fn
			}
		}
		if where == "" && len(calls) > 0 {
			where = calls[0]
		}
		if len(calls) > 3 {
			calls = calls[:3]
		}
		return where, "the main thread was in Gio's renderer: " + strings.Join(calls, " < "), where != ""
	}
	return "", "", false
}

func lockHolder(dump []rawGoroutine, frame goroutine) (string, bool) {
	if frame.pkg == "" {
		return "", false
	}
	for _, raw := range dump {
		g := summarise(raw)
		if g.id == frame.id || g.pkg != frame.pkg || !g.running {
			continue
		}
		where := g.where
		if g.cgo {
			where += " (cgo)"
		}
		if g.entry != "" && g.entry != g.where {
			where += ", in " + shortFunc(g.entry)
		}
		return where, true
	}
	return "", false
}

type rawGoroutine struct {
	id    string
	state string
	body  string
}

func parseGoroutines(dump string) []rawGoroutine {
	var out []rawGoroutine
	body := 0
	for pos := 0; pos < len(dump); {
		end, next := len(dump), len(dump)
		if i := strings.IndexByte(dump[pos:], '\n'); i >= 0 {
			end, next = pos+i, pos+i+1
		}
		if id, state, ok := goroutineHead(dump[pos:end]); ok {
			if n := len(out); n > 0 {
				out[n-1].body = dump[body:pos]
			}
			out = append(out, rawGoroutine{id: id, state: state})
			body = next
		}
		pos = next
	}
	if n := len(out); n > 0 {
		out[n-1].body = dump[body:]
	}
	return out
}

func goroutineHead(line string) (id, state string, ok bool) {
	rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "goroutine ")
	if !ok {
		return "", "", false
	}
	id, rest, ok = strings.Cut(rest, " [")
	if !ok || id == "" || strings.Trim(id, "0123456789") != "" {
		return "", "", false
	}
	state, ok = strings.CutSuffix(rest, "]:")
	if !ok || state == "" || strings.Contains(state, "]") {
		return "", "", false
	}
	return id, state, true
}

func summarise(raw rawGoroutine) goroutine {
	state, _, _ := strings.Cut(raw.state, ",")
	state = strings.TrimSpace(state)
	g := goroutine{id: raw.id, state: state}
	g.running = state == "running" || state == "runnable" || strings.Contains(state, "syscall")
	g.cgo = strings.Contains(raw.body, ghosttyMarker) || strings.Contains(raw.body, "_cgo_") ||
		strings.Contains(raw.body, ghosttyType)
	g.swap = strings.Contains(raw.body, eglSwapMarker)
	g.docker = strings.Contains(raw.body, moduleMarker+"internal/sandbox/docker") ||
		strings.Contains(raw.body, "github.com/moby/moby/client")
	for line := range strings.SplitSeq(raw.body, "\n") {
		if !strings.Contains(line, moduleMarker) || strings.HasPrefix(line, "\t") {
			continue
		}
		fn := strings.TrimSpace(line)
		if i := strings.LastIndex(fn, "("); i > 0 {
			fn = fn[:i]
		}
		if i := strings.Index(fn, moduleMarker); i >= 0 {
			fn = fn[i+len(moduleMarker):]
		}
		if g.where == "" {
			g.where = fn
			g.pkg = packageOf(fn)
		}
		g.entry = fn
	}
	return g
}

func shortFunc(fn string) string {
	if i := strings.LastIndex(fn, "."); i >= 0 {
		return fn[i+1:]
	}
	return fn
}

func packageOf(fn string) string {
	if i := strings.LastIndex(fn, "."); i > 0 {
		if j := strings.Index(fn[:i], ".("); j > 0 {
			return fn[:j]
		}
		return fn[:strings.Index(fn+".", ".")]
	}
	return fn
}

func isLock(state string) bool {
	return strings.Contains(state, "sync.Mutex.Lock") ||
		strings.Contains(state, "sync.RWMutex") ||
		strings.Contains(state, "semacquire") ||
		strings.Contains(state, "sync.WaitGroup.Wait")
}
