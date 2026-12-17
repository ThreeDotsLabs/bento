package main

import (
	"bufio"
	"fmt"
	"gioui.org/app"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/demo/live"
)

type frameTracer struct {
	dir     string
	log     *bufio.Writer
	start   time.Time
	last    time.Time
	own     time.Duration
	shownN  uint64
	shownAt float64

	gpu        *headless.Window
	gpuSize    image.Point
	shot       time.Time
	step       int
	n          int
	saving     sync.WaitGroup
	maxGap     time.Duration
	every      time.Duration
	noPictures bool
	only       map[string]bool
	frames     int
	closed     bool
	failure    string
	failed     bool
}

const (
	pictureEvery = 250 * time.Millisecond
	stepSettle   = 120 * time.Millisecond
)

func newFrameTracer(dir string) (*frameTracer, error) {
	if err := macFiles.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := macFiles.Create(filepath.Join(dir, "frames.log"))
	if err != nil {
		return nil, err
	}
	return &frameTracer{dir: dir, log: bufio.NewWriter(f), step: -1, every: pictureEvery}, nil
}

type frameInfo struct {
	at            time.Time
	size          image.Point
	scale         float32
	booting       bool
	work          time.Duration
	layout, after time.Duration
	submit        time.Duration
	times         app.FrameTimes
	dropped       bool
	panics        int
	trace         live.Trace
}

func (t *frameTracer) frame(f frameInfo, ops *op.Ops) {
	began := time.Now()
	if t.start.IsZero() {
		t.start, t.last = f.at, f.at
	}
	gap := f.at.Sub(t.last)
	t.last = f.at
	tr := f.trace
	var b strings.Builder
	fmt.Fprintf(&b, "t=%.3f gap=%.1f own=%.1f work=%.1f lay=%.1f after=%.1f submit=%.1f gpu=%.1f drawable=%.1f size=%dx%d scale=%.2f", f.at.Sub(t.start).Seconds(), ms(gap), ms(t.own), ms(f.work), ms(f.layout), ms(f.after), ms(f.submit), ms(f.times.GPU), ms(f.times.Target), f.size.X, f.size.Y, f.scale)
	shown, next := app.Shown(t.shownN)
	t.shownN = next
	if len(shown) > 0 {
		b.WriteString(" shown=")
		for i, at := range shown {
			if i > 0 {
				b.WriteByte(',')
			}
			switch {
			case at == 0:
				b.WriteByte('x')
			case t.shownAt == 0:
				b.WriteByte('-')
			default:
				fmt.Fprintf(&b, "%.1f", (at-t.shownAt)*1000)
			}
			if at != 0 {
				t.shownAt = at
			}
		}
	}
	switch {
	case f.booting:
		b.WriteString(" screen=booting")
	case tr.Playing:
		fmt.Fprintf(&b, " screen=demo step=%d/%d kind=%s scene=%.4f n=%d waiting=%t hint=%t shot=%d cam=%.4f,%.2f,%.2f pull=%.3f exit=%t mode=%d area=%s", tr.Step, tr.Steps, tr.Kind, tr.Scene.Seconds(), tr.SceneN, tr.Waiting, tr.Hint, tr.Shot, tr.CamZ, tr.CamX, tr.CamY, tr.Pull, tr.Exiting, tr.Mode, rectText(tr.Area))
		if tr.HandShown {
			fmt.Fprintf(&b, " hand=%d,%d", tr.Hand.X, tr.Hand.Y)
		}
		if tr.Unfocused {
			b.WriteString(" window=unfocused")
		}
		if tr.Press != "" {
			fmt.Fprintf(&b, " press=%q", tr.Press)
		}
		if tr.Key != "" {
			fmt.Fprintf(&b, " key=%q", tr.Key)
		}
		if tr.Began != "" {
			fmt.Fprintf(&b, " began=%q", tr.Began)
		}
		for _, c := range tr.Sound {
			fmt.Fprintf(&b, " sound=%q", c)
		}
		if tr.SoundOff {
			b.WriteString(" sound-off")
		}
		if tr.EndOut {
			b.WriteString(" end-out")
		}
	case tr.First:
		b.WriteString(" screen=first")
	default:
		b.WriteString(" screen=user")
	}
	if f.dropped {
		b.WriteString(" DROPPED")
	}
	if f.panics > 0 {
		fmt.Fprintf(&b, " PANICS=%d", f.panics)
	}
	if tr.PausedBy != "" && tr.Mode != 0 {
		fmt.Fprintf(&b, " pausedby=%q", tr.PausedBy)
	}
	if tr.Title {
		b.WriteString(" title=true")
	}
	if tr.Err != nil {
		fmt.Fprintf(&b, " err=%q", tr.Err.Error())
	}

	step := -1
	if tr.Playing {
		step = tr.Step
	}
	if step != t.step {
		t.step = step
		t.shot = f.at.Add(stepSettle - t.every)
	}
	var pictures []string
	if tr.Err != nil && !t.failed {
		t.failed = true
		pictures = append(pictures, fmt.Sprintf("%04d-failed", t.n))
		t.n++
	}
	if f.at.Sub(t.shot) >= t.every && !tr.Title && (t.only == nil || t.only[tr.Kind]) {
		pictures = append(pictures, fmt.Sprintf("%04d-%s", t.n, stepName(tr)))
		t.n++
		t.shot = f.at
	}
	for _, p := range pictures {
		fmt.Fprintf(&b, " pic=%s", p)
	}
	b.WriteString("\n")
	_, _ = t.log.WriteString(b.String())
	_ = t.log.Flush()
	t.frames++
	if own := gap - t.own; tr.Playing && own > t.maxGap {
		t.maxGap = own
	}
	for _, p := range pictures {
		t.picture(ops, f.size, p)
	}
	t.own = time.Since(began)
}

func rectText(r image.Rectangle) string {
	return fmt.Sprintf("%d,%d,%d,%d", r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func stepName(tr live.Trace) string {
	switch {
	case tr.Playing && tr.Exiting:
		return fmt.Sprintf("s%02d-%s-out", tr.Step, tr.Kind)
	case tr.Playing:
		return fmt.Sprintf("s%02d-%s", tr.Step, tr.Kind)
	case tr.First:
		return "first"
	}
	return "user"
}

func (t *frameTracer) picture(ops *op.Ops, size image.Point, name string) {
	if t.noPictures {
		return
	}
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	if t.gpu == nil || t.gpuSize != size {
		if t.gpu != nil {
			t.gpu.Release()
		}
		w, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.failure = err.Error()
			t.gpu = nil
			return
		}
		t.gpu, t.gpuSize = w, size
	}
	if err := t.gpu.Frame(ops); err != nil {
		t.failure = err.Error()
		return
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := t.gpu.Screenshot(img); err != nil {
		t.failure = err.Error()
		return
	}
	path := filepath.Join(t.dir, name+".png")
	t.saving.Add(1)
	crash.Go("writing a frame's picture", func() {
		defer t.saving.Done()
		f, err := macFiles.Create(path)
		if err != nil {
			return
		}
		defer f.Close()
		_ = png.Encode(f, img)
	})
}

func (t *frameTracer) close() {
	if t.closed {
		return
	}
	t.closed = true
	t.saving.Wait()
	fmt.Fprintf(t.log, "end frames=%d maxgap=%.1f", t.frames, ms(t.maxGap))
	if t.failure != "" {
		fmt.Fprintf(t.log, " picture-failure=%q", t.failure)
	}
	t.log.WriteString("\n")
	_ = t.log.Flush()
	if t.gpu != nil {
		t.gpu.Release()
	}
}
