package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

type frameView interface {
	Layout(layout.Context) layout.Dimensions
	Recover()
	LayoutBroken(layout.Context, crash.Report) layout.Dimensions
	LayoutBrokenPlain(layout.Context, string) layout.Dimensions
}

func drawFrame(rec *crash.Recorder, view frameView, newCtx func() layout.Context) layout.Context {
	gtx := newCtx()
	first, ok := rec.Catch("drawing the window", func() { view.Layout(gtx) })
	if ok {
		return gtx
	}
	rec.Notify(first)
	rec.Guard("closing what was open", view.Recover)
	gtx = newCtx()
	if rec.Guard("drawing the window again", func() { view.Layout(gtx) }) {
		return gtx
	}
	return drawBroken(rec, view, first, newCtx)
}

func drawBroken(rec *crash.Recorder, view frameView, first crash.Report, newCtx func() layout.Context) layout.Context {
	gtx := newCtx()
	if rec.Guard("drawing the error", func() { view.LayoutBroken(gtx, first) }) {
		return gtx
	}
	gtx = newCtx()
	if !rec.Guard("drawing the error in one line", func() { view.LayoutBrokenPlain(gtx, rec.Path()) }) {
		gtx = newCtx()
	}
	return gtx
}

type droppedFrames struct {
	rec *crash.Recorder

	mu        sync.Mutex
	run       int
	first     crash.Report
	drops, at uint64
	broken    bool
}

func newDroppedFrames(rec *crash.Recorder) *droppedFrames {
	return &droppedFrames{rec: rec}
}

func (d *droppedFrames) dropped(v any, stack []byte) {
	rep := d.rec.Record("rendering the window", v, stack)
	d.rec.Notify(rep)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.drops++
	d.run++
	if d.run == 1 {
		d.first = rep
	}
}

func (d *droppedFrames) count() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.drops
}

func (d *droppedFrames) draw(view frameView, newCtx func() layout.Context) layout.Context {
	d.mu.Lock()
	run, first := d.run, d.first
	d.at, d.broken = d.drops, run == 2
	d.mu.Unlock()
	switch run {
	case 1:
		d.rec.Guard("closing what was open", view.Recover)
	case 2:
		return drawBroken(d.rec, view, first, newCtx)
	}
	return drawFrame(d.rec, view, newCtx)
}

func (d *droppedFrames) shown() (again bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.drops != d.at:
		return d.run <= 2
	case d.broken:
		d.run = 3
	default:
		d.run = 0
	}
	return false
}

func crashLog() string {
	home, err := macFiles.UserHomeDir()
	if err != nil {
		return filepath.Join(macFiles.TempDir(), "bento-crash.log")
	}
	return osdirs.Log(home, "crash.log")
}

func fatalLog() string {
	return filepath.Join(filepath.Dir(crashLog()), "fatal.log")
}

func recordFatalErrors(path, build string) error {
	if err := macFiles.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := macFiles.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "%s bento started, %s, pid %d\n", time.Now().Format(time.RFC3339), build, os.Getpid()); err != nil {
		return err
	}
	of, ok := f.(*os.File)
	if !ok {
		return fmt.Errorf("the crash log %s is not a file of the Mac", path)
	}
	return debug.SetCrashOutput(of, debug.CrashOptions{})
}

func crashNotice(r crash.Report, logPath, report string) core.AddNotice {
	return core.AddNotice{Notice: core.Notice{
		Title:   "bento recovered from an error",
		Body:    fmt.Sprintf("While %s: %s. bento kept running; the details are in %s.", r.Where, r.What(), logPath),
		Actions: ui.CrashActions(report),
		Failure: &core.FeedbackFailure{Kind: core.FailureRecovered, Sentence: "bento recovered from an error", Crash: report, Crashed: "A part of bento"},
	}}
}
